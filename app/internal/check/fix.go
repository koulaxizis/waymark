package check

import (
	"archive/zip"
	"html"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// CopySuffix marks the copy a fix writes next to the speaker's file.
const CopySuffix = " (Waymark)"

// Fix applies the fix of one item of a fresh check of path. It returns the
// file to check again (the copy for a relink) and what it did: the font
// family installed, or the copy's name.
func Fix(path, item string, env Env) (string, string, error) {
	rel := filepath.Base(path)
	c, err := Run(path, rel, env)
	if err != nil {
		return "", "", err
	}
	var it *proto.CheckItem
	for i := range c.Items {
		if c.Items[i].ID == item {
			it = &c.Items[i]
		}
	}
	if it == nil || it.Fix == "" {
		return "", "", &Error{proto.ErrStale, "nothing to fix for that item now"}
	}
	switch it.Fix {
	case proto.FixInstallFont:
		file := folderFonts(env.Folder)[strings.TrimPrefix(item, "font:")]
		if file == "" {
			return "", "", &Error{proto.ErrNotFound, "the font file is no longer in the folder"}
		}
		if err := Install(file); err != nil {
			return "", "", &Error{proto.ErrIO, err.Error()}
		}
		Forget()
		return path, it.Args[0], nil
	case proto.FixRelink:
		out, err := relink(path, env)
		if err != nil {
			return "", "", err
		}
		return out, filepath.Base(out), nil
	}
	return "", "", &Error{proto.ErrBadRequest, "unknown fix"}
}

// CopyPath is where a fix writes the copy of path: "name (Waymark).pptx" in
// the same folder. A copy fixed again is written over.
func CopyPath(path string) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	if strings.HasSuffix(base, CopySuffix) {
		return path
	}
	return base + CopySuffix + ext
}

// relink writes the copy with each missing linked video pointed at the file
// of that name in the shared folder.
func relink(path string, env Env) (string, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return "", &Error{proto.ErrIO, err.Error()}
	}
	defer zr.Close()
	out := CopyPath(path)
	dir := filepath.Dir(out)
	tmp, err := os.CreateTemp(dir, ".waymark-fix-*")
	if err != nil {
		return "", &Error{proto.ErrIO, err.Error()}
	}
	defer os.Remove(tmp.Name())
	zw := zip.NewWriter(tmp)
	changed := 0
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "ppt/slides/_rels/") || !strings.HasSuffix(f.Name, ".rels") {
			if err := zw.Copy(f); err != nil {
				tmp.Close()
				return "", &Error{proto.ErrIO, err.Error()}
			}
			continue
		}
		b := readZip(&zr.Reader, f.Name, 4<<20)
		nb := reRel.ReplaceAllFunc(b, func(tag []byte) []byte {
			var target string
			ext := false
			for _, a := range reAttr.FindAllSubmatch(tag, -1) {
				switch string(a[1]) {
				case "Target":
					target = html.UnescapeString(string(a[2]))
				case "TargetMode":
					ext = strings.EqualFold(string(a[2]), "External")
				}
			}
			if !ext || target == "" || isWeb(target) {
				return tag
			}
			if _, err := os.Stat(externalPath(target, path)); err == nil {
				return tag
			}
			hit := findInFolder(env.Folder, displayName(target))
			if hit == "" {
				return tag
			}
			nt := hit
			if r, err := filepath.Rel(dir, hit); err == nil && !strings.HasPrefix(r, "..") {
				nt = filepath.ToSlash(r)
			} else {
				nt = "file:///" + strings.TrimPrefix(filepath.ToSlash(hit), "/")
			}
			changed++
			return []byte(strings.Replace(string(tag), `Target="`+html.EscapeString(target)+`"`, `Target="`+html.EscapeString(nt)+`"`, 1))
		})
		h := f.FileHeader
		h.Method = zip.Deflate
		w, err := zw.CreateHeader(&h)
		if err == nil {
			_, err = w.Write(nb)
		}
		if err != nil {
			tmp.Close()
			return "", &Error{proto.ErrIO, err.Error()}
		}
	}
	if err := zw.Close(); err != nil {
		tmp.Close()
		return "", &Error{proto.ErrIO, err.Error()}
	}
	if err := tmp.Close(); err != nil {
		return "", &Error{proto.ErrIO, err.Error()}
	}
	if changed == 0 {
		return "", &Error{proto.ErrStale, "no video to relink"}
	}
	zr.Close() // Windows renames over a file only when nobody holds it
	if err := os.Rename(tmp.Name(), out); err != nil {
		return "", &Error{proto.ErrIO, err.Error()}
	}
	return out, nil
}

// copyFile copies src to dst through a temporary file.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".waymark-tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
