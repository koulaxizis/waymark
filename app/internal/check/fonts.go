package check

import (
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode/utf16"
)

// fontExts are the font files the check reads and can install.
var fontExts = map[string]bool{".ttf": true, ".otf": true, ".ttc": true}

// Families reads the family names in a font file: the family, the full name
// and the typographic family of each face (a .ttc holds several faces).
func Families(data []byte) []string {
	var offs []uint32
	if len(data) >= 12 && string(data[:4]) == "ttcf" {
		n := binary.BigEndian.Uint32(data[8:12])
		if n > 64 || len(data) < 12+int(n)*4 {
			return nil
		}
		for i := uint32(0); i < n; i++ {
			offs = append(offs, binary.BigEndian.Uint32(data[12+i*4:]))
		}
	} else {
		offs = []uint32{0}
	}
	seen := map[string]bool{}
	var out []string
	for _, off := range offs {
		for _, n := range faceNames(data, int(off)) {
			k := strings.ToLower(n)
			if n != "" && !seen[k] {
				seen[k] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// faceNames reads name IDs 1, 4 and 16 of the face at off.
func faceNames(data []byte, off int) []string {
	if off < 0 || len(data) < off+12 {
		return nil
	}
	tables := int(binary.BigEndian.Uint16(data[off+4:]))
	if len(data) < off+12+tables*16 {
		return nil
	}
	var name []byte
	for i := 0; i < tables; i++ {
		rec := data[off+12+i*16:]
		if string(rec[:4]) == "name" {
			o := int(binary.BigEndian.Uint32(rec[8:]))
			l := int(binary.BigEndian.Uint32(rec[12:]))
			if o < 0 || l < 6 || o+l > len(data) {
				return nil
			}
			name = data[o : o+l]
			break
		}
	}
	if name == nil {
		return nil
	}
	count := int(binary.BigEndian.Uint16(name[2:]))
	strs := int(binary.BigEndian.Uint16(name[4:]))
	if len(name) < 6+count*12 {
		return nil
	}
	var out []string
	for i := 0; i < count; i++ {
		rec := name[6+i*12:]
		platform := binary.BigEndian.Uint16(rec[0:])
		lang := binary.BigEndian.Uint16(rec[4:])
		id := binary.BigEndian.Uint16(rec[6:])
		l := int(binary.BigEndian.Uint16(rec[8:]))
		o := strs + int(binary.BigEndian.Uint16(rec[10:]))
		if id != 1 && id != 4 && id != 16 {
			continue
		}
		if o+l > len(name) {
			continue
		}
		b := name[o : o+l]
		switch {
		case platform == 3 || platform == 0: // UTF-16BE, every language: Office matches localised names too
			u := make([]uint16, len(b)/2)
			for j := range u {
				u[j] = binary.BigEndian.Uint16(b[j*2:])
			}
			out = append(out, string(utf16.Decode(u)))
		case platform == 1 && lang == 0: // Mac Roman, English: ASCII is enough here
			out = append(out, string(b))
		}
	}
	return out
}

// FontDirs are where this system keeps installed fonts.
func FontDirs() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		win := os.Getenv("WINDIR")
		if win == "" {
			win = `C:\Windows`
		}
		dirs := []string{filepath.Join(win, "Fonts")}
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			dirs = append(dirs, filepath.Join(la, "Microsoft", "Windows", "Fonts"))
		}
		return dirs
	case "darwin":
		return []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library", "Fonts")}
	}
	return []string{"/usr/share/fonts", "/usr/local/share/fonts", filepath.Join(home, ".local", "share", "fonts"), filepath.Join(home, ".fonts")}
}

// scanFonts maps each family name (lower case) to a font file under dirs.
// limit stops a walk through a huge folder.
func scanFonts(dirs []string, limit int) map[string]string {
	out := map[string]string{}
	n := 0
	for _, dir := range dirs {
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".waymark") {
					return fs.SkipDir
				}
				return nil
			}
			if !fontExts[strings.ToLower(filepath.Ext(p))] {
				return nil
			}
			if n++; n > limit {
				return fs.SkipAll
			}
			data, err := os.ReadFile(p)
			if err != nil || len(data) > 64<<20 {
				return nil
			}
			for _, f := range Families(data) {
				k := strings.ToLower(f)
				if _, ok := out[k]; !ok {
					out[k] = p
				}
			}
			return nil
		})
	}
	return out
}

var (
	sysMu    sync.Mutex
	sysFonts map[string]bool
)

// SystemFonts lists the installed families once; Forget reads them again.
func SystemFonts() map[string]bool {
	sysMu.Lock()
	defer sysMu.Unlock()
	if sysFonts == nil {
		sysFonts = map[string]bool{}
		for k := range scanFonts(FontDirs(), 20000) {
			sysFonts[k] = true
		}
	}
	return sysFonts
}

// Forget drops the list of installed fonts after an install.
func Forget() {
	sysMu.Lock()
	sysFonts = nil
	sysMu.Unlock()
}

// folderFonts maps the families of the font files in the shared folder.
func folderFonts(folder string) map[string]string {
	if folder == "" {
		return nil
	}
	return scanFonts([]string{folder}, 500)
}
