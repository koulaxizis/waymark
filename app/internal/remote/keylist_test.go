package remote

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TestKeysMatchController: the Controller's live view (live.js) sends only
// the key names this package knows, so the two lists must be the same.
func TestKeysMatchController(t *testing.T) {
	b, err := os.ReadFile("../../cmd/waymark-remote/frontend/live.js")
	if os.IsNotExist(err) {
		t.Skip("run from the source tree to compare with live.js")
	} else if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`const KEYS = new Set\("([^"]*)"`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no KEYS list in live.js")
	}
	js := strings.Fields(string(m[1]))
	var gos []string
	for k := range keys {
		gos = append(gos, k)
	}
	sort.Strings(js)
	sort.Strings(gos)
	if strings.Join(js, " ") != strings.Join(gos, " ") {
		t.Fatalf("live.js and keys.go differ:\njs %v\ngo %v", js, gos)
	}
}
