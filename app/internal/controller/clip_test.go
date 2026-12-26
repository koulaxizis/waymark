package controller_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/agent"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/remote"
)

// The shared clipboard of full control (Proposal 19, idea 22): off by
// default, only with full control in full mode, text only, on a press.
func TestRemoteClipboard(t *testing.T) {
	a, c, _, id, aui := setup(t, proto.RoleOperator, "")
	inj := newFakeInj()
	a.SetInjector(func() (remote.Injector, error) { return inj, nil })
	old := agent.AskAgain
	agent.AskAgain = 0
	defer func() { agent.AskAgain = old }()
	gap := time.Duration(proto.ClipGapMs)*time.Millisecond + 50*time.Millisecond
	set := func(text string) error {
		time.Sleep(gap)
		_, err := c.Call(id, proto.CmdRemoteClipSet, proto.ClipArgs{Text: text})
		return err
	}
	get := func() (string, error) {
		time.Sleep(gap)
		raw, err := c.Call(id, proto.CmdRemoteClipGet, nil)
		var r proto.ClipArgs
		json.Unmarshal(raw, &r)
		return r.Text, err
	}

	if err := c.Take(id); err != nil {
		t.Fatal(err)
	}
	a.AllowRemote(true)
	// No session yet.
	if err := set("x"); codeOf(err) != proto.ErrNoGrant {
		t.Fatalf("set without a session: %v", err)
	}
	// View only: no clipboard.
	aui.mu.Lock()
	aui.answer = proto.RemoteView
	aui.mu.Unlock()
	if _, err := c.Call(id, proto.CmdRemoteAsk, nil); err != nil {
		t.Fatal(err)
	}
	if err := set("x"); codeOf(err) != proto.ErrNoGrant {
		t.Fatalf("set in view mode: %v", err)
	}
	if _, err := c.Call(id, proto.CmdRemoteEnd, nil); err != nil {
		t.Fatal(err)
	}
	aui.mu.Lock()
	aui.answer = proto.RemoteFull
	aui.mu.Unlock()
	if _, err := c.Call(id, proto.CmdRemoteAsk, nil); err != nil {
		t.Fatal(err)
	}
	// Full control, but the presenter has not shared the clipboard.
	if st := a.State(); st.ClipOK {
		t.Fatal("clipboard on by default")
	}
	if err := set("x"); codeOf(err) != proto.ErrClipOff {
		t.Fatalf("set while off: %v", err)
	}
	if _, err := get(); codeOf(err) != proto.ErrClipOff {
		t.Fatalf("get while off: %v", err)
	}
	a.AllowClip(true)
	if st := a.State(); !st.ClipOK {
		t.Fatal("state does not say the clipboard is shared")
	}

	// Greek, several lines and a tab pass as they are.
	text := "Καλημέρα\r\nδεύτερη γραμμή\twith a tab"
	if err := set(text); err != nil {
		t.Fatal(err)
	}
	aui.mu.Lock()
	got := aui.clip
	aui.mu.Unlock()
	if got != text {
		t.Fatalf("clipboard %q", got)
	}
	aui.mu.Lock()
	aui.clip = "από τον ομιλητή"
	aui.mu.Unlock()
	if s, err := get(); err != nil || s != "από τον ομιλητή" {
		t.Fatalf("get %q %v", s, err)
	}
	// The text is never in the log.
	aui.mu.Lock()
	for _, l := range aui.logs {
		if strings.Contains(l, "Καλημέρα") || strings.Contains(l, "ομιλητή") {
			t.Fatalf("clipboard text in the log: %q", l)
		}
	}
	aui.mu.Unlock()

	// Checked: empty, control characters, too big (JSON already turns
	// invalid UTF-8 into U+FFFD).
	for _, bad := range []string{"", "a\x00b", "bell\x07"} {
		if err := set(bad); codeOf(err) != proto.ErrBadRequest {
			t.Fatalf("set %q: %v", bad, err)
		}
	}
	if err := set(strings.Repeat("α", proto.ClipMaxBytes/2+1)); codeOf(err) != proto.ErrTooBig {
		t.Fatalf("set too big: %v", err)
	}
	aui.mu.Lock()
	aui.clip = strings.Repeat("x", proto.ClipMaxBytes+1)
	aui.mu.Unlock()
	if _, err := get(); codeOf(err) != proto.ErrTooBig {
		t.Fatalf("get too big: %v", err)
	}
	// Two commands at once: the second waits.
	time.Sleep(gap)
	c.Call(id, proto.CmdRemoteClipSet, proto.ClipArgs{Text: "one"})
	if _, err := c.Call(id, proto.CmdRemoteClipSet, proto.ClipArgs{Text: "two"}); codeOf(err) != proto.ErrBusy {
		t.Fatalf("second set at once: %v", err)
	}

	// Turning full control off turns the clipboard off with it.
	a.AllowRemote(false)
	if st := a.State(); st.ClipOK {
		t.Fatal("clipboard still shared with full control off")
	}
	if err := set("x"); codeOf(err) != proto.ErrNotHolder && codeOf(err) != proto.ErrNoGrant {
		t.Fatalf("set after full control off: %v", err)
	}
}

func TestSecretariatNoClipboard(t *testing.T) {
	a, c, _, id, _ := setup(t, proto.RoleSecretariat, "")
	a.AllowRemote(true)
	a.AllowClip(true)
	for _, cmd := range []string{proto.CmdRemoteClipSet, proto.CmdRemoteClipGet} {
		if _, err := c.Call(id, cmd, proto.ClipArgs{Text: "x"}); codeOf(err) != proto.ErrNotAllowed {
			t.Fatalf("%s by the secretariat: %v", cmd, err)
		}
	}
}
