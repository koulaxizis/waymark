package agent

import (
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// message passes a short message on to everyone connected (Β6, 0.3b). The
// Agent keeps no copy and does not log the text, only that one was sent.
func (a *Agent) message(p *peer, m proto.Msg) *proto.Msg {
	var args proto.MsgArgs
	if err := json.Unmarshal(m.Args, &args); err != nil {
		return fail(m, proto.ErrBadRequest, err.Error())
	}
	text, good := cleanMessage(args.Text)
	if !good {
		return fail(m, proto.ErrBadRequest, "a message has 1 to 500 characters of text")
	}
	now := time.Now()
	a.mu.Lock()
	kept := p.msgAt[:0]
	for _, t := range p.msgAt {
		if now.Sub(t) < time.Minute {
			kept = append(kept, t)
		}
	}
	p.msgAt = kept
	if len(p.msgAt) >= proto.MsgPerMinute {
		a.mu.Unlock()
		return fail(m, proto.ErrBusy, "too many messages in a minute; wait a little")
	}
	p.msgAt = append(p.msgAt, now)
	a.mu.Unlock()
	by := p.info
	ev := proto.Event{Kind: "msg", By: &by, Text: text, At: now.UnixMilli()}
	a.broadcast(proto.Msg{V: proto.Version, T: proto.TEvent, Data: mustJSON(ev)})
	return ok(m, map[string]int64{"at": ev.At})
}

// cleanMessage trims a message and checks it: valid UTF-8, 1 to MsgMaxText
// characters, no control characters but new lines.
func cleanMessage(s string) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	n := 0
	for _, r := range s {
		n++
		if r != '\n' && (unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Bidi_Control, r)) {
			return "", false
		}
	}
	if n == 0 || n > proto.MsgMaxText {
		return "", false
	}
	return s, true
}
