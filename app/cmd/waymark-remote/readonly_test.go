package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestReadOnlyFolder: run from a folder this account may only read (a
// locked USB stick, a shared folder at a venue), the app keeps its settings
// in the user's config folder and the Agent folder in the home folder, and
// writes nothing next to the exe. The smoke workflow runs this test binary
// from such a folder as a Windows Standard user; elsewhere it skips.
func TestReadOnlyFolder(t *testing.T) {
	if os.Getenv("WM_SMOKE_READONLY") == "" {
		t.Skip("set WM_SMOKE_READONLY=1 and run the test binary from a read-only folder")
	}
	exe := exeDir()
	before := listDir(t, exe)
	if f, err := os.Create(filepath.Join(exe, ".waymark-smoke-probe")); err == nil {
		f.Close()
		os.Remove(filepath.Join(exe, ".waymark-smoke-probe"))
		t.Fatalf("%s can be written: the check needs a read-only folder", exe)
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := dataDir(), filepath.Join(cfg, "Waymark"); !samePath(got, want) {
		t.Fatalf("settings folder %s, want %s", got, want)
	}
	a := NewApp()
	if !samePath(filepath.Dir(a.path), filepath.Join(cfg, "Waymark")) {
		t.Fatalf("settings file %s", a.path)
	}
	if err := a.save(); err != nil {
		t.Fatalf("saving the settings: %v", err)
	}
	if err := a.startAgent(); err != nil {
		t.Fatalf("starting the Agent: %v", err)
	}
	ag, err := a.getAgent()
	if err != nil {
		t.Fatal(err)
	}
	defer ag.Close()
	home, _ := os.UserHomeDir()
	if got, want := ag.Store().Root(), filepath.Join(home, "Waymark"); !samePath(got, want) {
		t.Fatalf("Agent folder %s, want %s", got, want)
	}
	if after := listDir(t, exe); strings.Join(after, "|") != strings.Join(before, "|") {
		t.Fatalf("something was written next to the exe: before %v, after %v", before, after)
	}
	t.Logf("settings %s, Agent folder %s, nothing next to the exe", a.path, ag.Store().Root())
}

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func samePath(a, b string) bool {
	if r, err := filepath.EvalSymlinks(a); err == nil {
		a = r
	}
	if r, err := filepath.EvalSymlinks(b); err == nil {
		b = r
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
