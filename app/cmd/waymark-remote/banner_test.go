package main

import "testing"

// TestNoticeShowsNameAsIs: the Windows notice must not treat "&" in a
// Controller's name as a mnemonic (security review, finding 3).
func TestNoticeShowsNameAsIs(t *testing.T) {
	if noticeLabelStyle&ssNoPrefix == 0 {
		t.Fatal("the notice label lacks SS_NOPREFIX")
	}
}
