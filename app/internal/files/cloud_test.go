package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCloudSynced(t *testing.T) {
	base := t.TempDir()
	od := filepath.Join(base, "OneDrive - Contoso")
	os.MkdirAll(filepath.Join(od, "Desktop", "Waymark"), 0o755)
	t.Setenv("OneDrive", "")
	t.Setenv("OneDriveConsumer", "")
	t.Setenv("OneDriveCommercial", "")
	for _, c := range []struct{ dir, want string }{
		{filepath.Join(base, "plain", "Waymark"), ""},
		{filepath.Join(od, "Desktop", "Waymark"), "OneDrive"},
		{filepath.Join(base, "Dropbox", "Waymark"), "Dropbox"},
		{filepath.Join(base, "Google Drive", "My Drive", "Waymark"), "Google Drive"},
		{filepath.Join(base, "OneDriveSomething", "Waymark"), ""},
	} {
		if got := CloudSynced(c.dir); got != c.want {
			t.Errorf("%s: %q, want %q", c.dir, got, c.want)
		}
	}
	// The variable OneDrive sets, under any folder name.
	sync := filepath.Join(base, "Sync")
	os.MkdirAll(filepath.Join(sync, "Docs"), 0o755)
	t.Setenv("OneDrive", sync)
	if got := CloudSynced(filepath.Join(sync, "Docs", "Waymark")); got != "OneDrive" {
		t.Errorf("under %%OneDrive%%: %q", got)
	}
	if got := CloudSynced(filepath.Join(base, "Syncs")); got != "" {
		t.Errorf("a sibling with a longer name: %q", got)
	}
}
