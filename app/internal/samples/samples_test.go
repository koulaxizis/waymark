package samples

import (
	"path/filepath"
	"testing"

	"github.com/koulaxizis/waymark/app/internal/check"
)

func TestCopyAndCheck(t *testing.T) {
	dir := t.TempDir()
	wrote, err := CopyTo(dir)
	if err != nil || len(wrote) != 2 {
		t.Fatalf("CopyTo: %v %v", wrote, err)
	}
	if again, _ := CopyTo(dir); len(again) != 0 {
		t.Fatalf("second copy overwrote %v", again)
	}
	env := check.Env{
		Fonts:    func() map[string]bool { return map[string]bool{"calibri": true, "arial": true} },
		Displays: func() [][2]int { return [][2]int{{1920, 1080}} },
		Folder:   dir,
		GOOS:     "windows",
	}
	want := map[string]map[string]bool{
		"Waymark sample.pptx": {check.CodeFontMissing: false, check.CodeHidden: false, check.CodeVideoOK: false},
		"Waymark sample.pdf":  {check.CodePages: false},
	}
	for name, codes := range want {
		r, err := check.Run(filepath.Join(dir, name), name, env)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, it := range r.Items {
			if _, ok := codes[it.Code]; ok {
				codes[it.Code] = true
			}
			if it.Code == check.CodeUnreadable {
				t.Errorf("%s unreadable: %+v", name, it)
			}
		}
		for c, seen := range codes {
			if !seen {
				t.Errorf("%s: no %s in %+v", name, c, r.Items)
			}
		}
	}
}
