//go:build windows

package check

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	gdi32           = windows.NewLazySystemDLL("gdi32.dll")
	user32          = windows.NewLazySystemDLL("user32.dll")
	addFontResource = gdi32.NewProc("AddFontResourceW")
	postMessage     = user32.NewProc("PostMessageW")
)

const (
	hwndBroadcast = 0xffff
	wmFontChange  = 0x001D
)

// Install installs a font for the current user only, the way Windows 10
// 1809 and later do it without admin rights: the file goes to
// %LOCALAPPDATA%\Microsoft\Windows\Fonts and a value under HKCU names it.
// PowerPoint sees it after it opens the file again.
// userFontsKey is where Windows lists the fonts of the current user; tests
// point it elsewhere so they never change the real profile.
var userFontsKey = `Software\Microsoft\Windows NT\CurrentVersion\Fonts`

func Install(file string) error {
	la := os.Getenv("LOCALAPPDATA")
	if la == "" {
		return os.ErrNotExist
	}
	dir := filepath.Join(la, "Microsoft", "Windows", "Fonts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dir, filepath.Base(file))
	if err := copyFile(file, dst); err != nil {
		return err
	}
	data, _ := os.ReadFile(dst)
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if fams := Families(data); len(fams) > 0 {
		name = fams[0]
	}
	kind := " (TrueType)"
	if strings.EqualFold(filepath.Ext(file), ".otf") {
		kind = " (OpenType)"
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, userFontsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetStringValue(name+kind, dst); err != nil {
		return err
	}
	p, _ := syscall.UTF16PtrFromString(dst)
	addFontResource.Call(uintptr(unsafe.Pointer(p)))
	postMessage.Call(hwndBroadcast, wmFontChange, 0, 0)
	return nil
}
