//go:build !windows

package check

import (
	"os"
	"path/filepath"
	"runtime"
)

// Install copies a font file into this user's font folder. No admin rights:
// ~/Library/Fonts on macOS, ~/.local/share/fonts elsewhere. Applications
// that are open see it after they start again.
func Install(file string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".local", "share", "fonts")
	if runtime.GOOS == "darwin" {
		dir = filepath.Join(home, "Library", "Fonts")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return copyFile(file, filepath.Join(dir, filepath.Base(file)))
}
