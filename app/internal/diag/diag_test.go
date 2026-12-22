package diag

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestRunAndText(t *testing.T) {
	dir := t.TempDir()
	r := Run(Input{
		Version: "0.2.1", Mode: "agent", Folder: dir,
		Bluetooth: func() error { return errors.New("no adapter") },
		Displays:  func() [][2]int { return [][2]int{{1920, 1080}, {1280, 720}} },
		Impress:   func() bool { return false },
	})
	ids := map[string]Line{}
	for _, l := range r.Lines {
		if l.Status != OK && l.Status != Warn && l.Status != Fail && l.Status != Info {
			t.Fatalf("bad status %q", l.Status)
		}
		ids[l.ID] = l
	}
	for _, id := range []string{"app", "system", "account", "listen-tcp", "listen-udp", "pdf-viewer", "displays", "folder", "bluetooth", "relay", "update-check"} {
		if _, ok := ids[id]; !ok {
			t.Errorf("missing %s", id)
		}
	}
	if ids["folder"].Status != OK {
		t.Errorf("folder: %+v", ids["folder"])
	}
	txt := r.Text()
	if strings.Contains(txt, dir) {
		t.Error("the report names the folder")
	}
	if !strings.Contains(txt, "[OK] folder:") || !strings.Contains(txt, "2 displays: 1920x1080, 1280x720") {
		t.Errorf("text:\n%s", txt)
	}
}

func TestFolderNotWritable(t *testing.T) {
	r := Run(Input{Mode: "agent", Folder: "/proc/waymark-no"})
	for _, l := range r.Lines {
		if l.ID == "folder" && l.Status != Fail {
			t.Errorf("folder: %+v", l)
		}
		if strings.Contains(l.Detail, "/proc") {
			t.Errorf("path in report: %s", l.Detail)
		}
	}
}

// TestPrintHere prints the report of the machine the tests run on, for runs on
// real computers: WAYMARK_DIAG_PRINT=1 go test -v -run TestPrintHere ./internal/diag
func TestPrintHere(t *testing.T) {
	if os.Getenv("WAYMARK_DIAG_PRINT") == "" {
		t.Skip("set WAYMARK_DIAG_PRINT=1")
	}
	r := Run(Input{Version: "test", Mode: "agent", Folder: t.TempDir()})
	t.Log("\n" + r.Text())
}
