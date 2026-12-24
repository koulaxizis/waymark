//go:build browser

package e2e

import (
	"os/exec"
	"strings"
	"testing"
)

// TestProgrammeCSV runs the page's CSV reader in node.
func TestProgrammeCSV(t *testing.T) {
	out, err := exec.Command("node", "csv.mjs").CombinedOutput()
	if _, missing := err.(*exec.Error); missing {
		t.Skip("node not available")
	}
	if err != nil || !strings.Contains(string(out), "csv done") || strings.Contains(string(out), "FAIL") {
		t.Fatalf("%v\n%s", err, out)
	}
}
