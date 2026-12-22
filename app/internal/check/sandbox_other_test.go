//go:build !windows

package check

import (
	"path/filepath"
	"runtime"
	"testing"
)

func sandboxFonts(*testing.T) {}

func installedFontPath(home, name string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Fonts", name)
	}
	return filepath.Join(home, ".local", "share", "fonts", name)
}
