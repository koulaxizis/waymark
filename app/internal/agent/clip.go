package agent

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// ClipboardUI is what a window adds for the shared clipboard (Proposal 19,
// idea 22). An Agent whose UI does not have it answers UNSUPPORTED.
type ClipboardUI interface {
	ReadClipboard() (string, error)
	WriteClipboard(text string) error
}

// AllowClip turns the shared clipboard on or off. It only works during a
// full-control session in full mode, so full control must be on as well.
func (a *Agent) AllowClip(on bool) {
	a.mu.Lock()
	a.clipOn = on
	a.mu.Unlock()
	a.changed()
}

// ClipAllowed reports the switch.
func (a *Agent) ClipAllowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.clipOn
}

// clip runs remote.clip.set and remote.clip.get. The text is never logged
// or kept: the log says only who used the clipboard and how much.
func (a *Agent) clip(p *peer, m proto.Msg) *proto.Msg {
	cu, hasUI := a.ui.(ClipboardUI)
	if !hasUI {
		return fail(m, proto.ErrUnsupported, "this Agent has no clipboard")
	}
	s := a.mySession(p)
	if s == nil || s.Mode != proto.RemoteFull {
		return fail(m, proto.ErrNoGrant, "the clipboard needs full control with mouse and keys")
	}
	a.mu.Lock()
	on := a.clipOn && a.remoteOn
	if !on {
		a.mu.Unlock()
		return fail(m, proto.ErrClipOff, "the presenter does not share the clipboard")
	}
	gap := time.Duration(proto.ClipGapMs) * time.Millisecond
	if !p.clipAt.IsZero() && time.Since(p.clipAt) < gap {
		a.mu.Unlock()
		return fail(m, proto.ErrBusy, "one clipboard command at a time; wait a moment")
	}
	p.clipAt = time.Now()
	a.mu.Unlock()

	if m.Cmd == proto.CmdRemoteClipGet {
		text, err := cu.ReadClipboard()
		if err != nil {
			return fail(m, proto.ErrIO, "the clipboard could not be read: "+err.Error())
		}
		if len(text) > proto.ClipMaxBytes {
			return fail(m, proto.ErrTooBig, "the clipboard holds more than 64 KB of text")
		}
		if !utf8.ValidString(text) {
			text = strings.ToValidUTF8(text, "\uFFFD")
		}
		a.ui.Log("%s copied the clipboard (%d characters)", p.info.Name, utf8.RuneCountInString(text))
		return ok(m, proto.ClipArgs{Text: text})
	}

	var args proto.ClipArgs
	if err := json.Unmarshal(m.Args, &args); err != nil {
		return fail(m, proto.ErrBadRequest, err.Error())
	}
	if len(args.Text) > proto.ClipMaxBytes {
		return fail(m, proto.ErrTooBig, "at most 64 KB of text")
	}
	text, good := cleanClip(args.Text)
	if !good {
		return fail(m, proto.ErrBadRequest, "the clipboard takes text only")
	}
	if err := cu.WriteClipboard(text); err != nil {
		return fail(m, proto.ErrIO, "the clipboard could not be written: "+err.Error())
	}
	a.ui.Log("%s put text on the clipboard (%d characters)", p.info.Name, utf8.RuneCountInString(text))
	return ok(m, nil)
}

// cleanClip checks text for the clipboard: valid UTF-8, not empty, and no
// control characters but tab and line ends.
func cleanClip(s string) (string, bool) {
	if s == "" || !utf8.ValidString(s) {
		return "", false
	}
	for _, r := range s {
		if (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0x7f {
			return "", false
		}
	}
	return s, true
}
