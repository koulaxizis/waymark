package check

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// sandboxFonts points the user font list at a throwaway key and removes it
// after the test.
func sandboxFonts(t *testing.T) {
	old := userFontsKey
	userFontsKey = `Software\Waymark\TestFonts`
	t.Cleanup(func() {
		userFontsKey = old
		registry.DeleteKey(registry.CURRENT_USER, `Software\Waymark\TestFonts`)
		registry.DeleteKey(registry.CURRENT_USER, `Software\Waymark`)
	})
}

func installedFontPath(home, name string) string {
	return filepath.Join(home, "Microsoft", "Windows", "Fonts", name)
}
