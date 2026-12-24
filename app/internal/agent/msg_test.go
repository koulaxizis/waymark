package agent

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// recLink keeps the events the Agent sends.
type recLink struct {
	nullLink
	mu     sync.Mutex
	events []proto.Event
}

func (l *recLink) Send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var m proto.Msg
	json.Unmarshal(b, &m)
	if m.T == proto.TEvent {
		var ev proto.Event
		json.Unmarshal(m.Data, &ev)
		l.mu.Lock()
		l.events = append(l.events, ev)
		l.mu.Unlock()
	}
	return nil
}

func (l *recLink) msgs() []proto.Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []proto.Event
	for _, e := range l.events {
		if e.Kind == "msg" {
			out = append(out, e)
		}
	}
	return out
}

// TestMessages: a message from the secretariat reaches every Controller
// with who sent it; bad text and floods are refused.
func TestMessages(t *testing.T) {
	a, _, _ := newTestAgent(t, quietUI{}, nil)
	sec, op := &recLink{}, &recLink{}
	ps := &peer{info: proto.Peer{ID: "sec", Name: "Γραμματεία 1", Role: proto.RoleSecretariat}, conn: sec, stop: make(chan struct{})}
	po := &peer{info: proto.Peer{ID: "op2", Name: "Χειριστής", Role: proto.RoleOperator}, conn: op, stop: make(chan struct{})}
	a.mu.Lock()
	a.peers[ps.info.ID], a.peers[po.info.ID] = ps, po
	a.mu.Unlock()

	send := func(p *peer, l Link, text string) *proto.Msg {
		args, _ := json.Marshal(proto.MsgArgs{Text: text})
		return a.handle(p, l, proto.Msg{V: 1, T: proto.TCmd, ID: "m", Cmd: proto.CmdMsgSend, Args: args})
	}
	if r := send(ps, sec, "  Ο κ. Παπαδόπουλος έρχεται σε 5'\r\n"); r == nil || r.T != proto.TOK {
		t.Fatalf("send: %+v", r)
	}
	time.Sleep(20 * time.Millisecond)
	for _, l := range []*recLink{sec, op} {
		got := l.msgs()
		if len(got) != 1 || got[0].Text != "Ο κ. Παπαδόπουλος έρχεται σε 5'" || got[0].By == nil || got[0].By.Name != "Γραμματεία 1" || got[0].At == 0 {
			t.Fatalf("event: %+v", got)
		}
	}
	for _, bad := range []string{"", "   ", strings.Repeat("α", proto.MsgMaxText+1), "a\x00b", "a\u202eb"} {
		if r := send(ps, sec, bad); r == nil || r.Code != proto.ErrBadRequest {
			t.Fatalf("%q: %+v", bad, r)
		}
	}
	if r := send(ps, sec, "δύο\nγραμμές"); r == nil || r.T != proto.TOK {
		t.Fatalf("two lines: %+v", r)
	}
	busy := 0
	for i := 0; i < proto.MsgPerMinute+5; i++ {
		if r := send(po, op, "x"); r != nil && r.Code == proto.ErrBusy {
			busy++
		}
	}
	if busy != 5 {
		t.Fatalf("%d refused, want 5", busy)
	}
	// One Controller's flood does not stop another.
	if r := send(ps, sec, "ok"); r == nil || r.T != proto.TOK {
		t.Fatalf("after another's flood: %+v", r)
	}
}

// TestPointerNeedsHolder: only the holder moves the laser, and a driver
// without a laser says so.
func TestPointerNeedsHolder(t *testing.T) {
	a, p, link := newTestAgent(t, quietUI{}, nil)
	sec := &peer{info: proto.Peer{ID: "sec", Name: "s", Role: proto.RoleSecretariat}, conn: link, stop: make(chan struct{})}
	a.mu.Lock()
	a.peers[sec.info.ID] = sec
	a.mu.Unlock()
	m := proto.Msg{V: 1, T: proto.TCmd, ID: "l", Seq: 1, Cmd: proto.CmdPresPointer, Args: []byte(`{"x":0.5,"y":0.5,"on":true}`)}
	if r := a.handle(sec, link, m); r == nil || r.Code == "" {
		t.Fatalf("secretariat moved the laser: %+v", r)
	}
	m.Seq = 2
	if r := a.handle(p, link, m); r == nil || r.T == proto.TOK {
		t.Fatalf("laser with nothing showing: %+v", r)
	}
	m.Seq, m.Args = 3, []byte(`{"x":2,"y":0.5,"on":true}`)
	if r := a.handle(p, link, m); r == nil || r.Code != proto.ErrBadRequest {
		t.Fatalf("out of the slide: %+v", r)
	}
}
