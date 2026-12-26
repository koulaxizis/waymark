package agent

import (
	"encoding/json"
	"image"
	"sync"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/files"
	"github.com/koulaxizis/waymark/app/internal/pres"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/remote"
)

type quietUI struct{}

func (quietUI) Prompt(string, string, proto.Role) (proto.Role, bool) { return "", false }
func (quietUI) State(proto.State)                                    {}
func (quietUI) Event(proto.Event)                                    {}
func (quietUI) Log(string, ...any)                                   {}
func (quietUI) AskRemote(string, proto.Role) string                  { return proto.RemoteFull }
func (quietUI) RemoteChanged(*proto.Remote)                          {}

// nullLink swallows what the Agent sends.
type nullLink struct {
	mu sync.Mutex
	n  int
}

func (l *nullLink) Send(v any) error {
	if _, err := json.Marshal(v); err != nil {
		panic(err)
	}
	l.mu.Lock()
	l.n++
	l.mu.Unlock()
	return nil
}
func (l *nullLink) Recv() ([]byte, error)           { select {} }
func (l *nullLink) SetReadDeadline(time.Time) error { return nil }
func (l *nullLink) Close() error                    { return nil }

// nullInj presses nothing.
type nullInj struct{}

func (nullInj) Bounds(int) (image.Rectangle, error) { return image.Rect(0, 0, 640, 360), nil }
func (nullInj) Move(int, int) error                 { return nil }
func (nullInj) Button(int, bool) error              { return nil }
func (nullInj) Wheel(int, int) error                { return nil }
func (nullInj) Key(string, bool) error              { return nil }
func (nullInj) Text(string) error                   { return nil }
func (nullInj) Cursor() (int, int, bool)            { return 1, 1, true }
func (nullInj) LocalInput() time.Time               { return time.Time{} }
func (nullInj) Probe() error                        { return nil }
func (nullInj) Close() error                        { return nil }

// FuzzHandle: whatever a paired Controller sends, in any role, the Agent
// answers or refuses and never panics; a secretariat never gets full
// control.
func FuzzHandle(f *testing.F) {
	store, err := files.New(f.TempDir())
	if err != nil {
		f.Fatal(err)
	}
	a := New("fuzz", "test", store, pres.NewManager(), quietUI{})
	defer a.Close()
	a.SetInjector(func() (remote.Injector, error) { return nullInj{}, nil })
	a.SetGrab(func(int) (image.Image, int, error) { return image.NewRGBA(image.Rect(0, 0, 64, 64)), 1, nil })
	a.AllowRemote(true)
	a.AllowClip(true)
	link := &nullLink{}
	roles := []proto.Role{proto.RoleSecretariat, proto.RoleOperator, proto.RoleSupervisor}
	for _, c := range []string{proto.CmdRemoteAsk, proto.CmdRemoteFrame, proto.CmdRemoteInput, proto.CmdRemoteEnd,
		proto.CmdControlTake, proto.CmdFileList, proto.CmdPresNext, proto.CmdScreenShot, "nope"} {
		f.Add(c, []byte(`{}`), uint8(1), uint64(0))
	}
	f.Add(proto.CmdRemoteInput, []byte(`{"events":[{"k":"text","text":"Γειά"}]}`), uint8(2), uint64(5))
	f.Add(proto.CmdRemoteFrame, []byte(`{"width":-1,"base":7,"display":99}`), uint8(1), uint64(0))
	f.Add(proto.CmdFileOffer, []byte(`{"path":"../../x","size":-1}`), uint8(0), uint64(0))
	f.Add(proto.CmdMsgSend, []byte(`{"text":"Ο ομιλητής ήρθε"}`), uint8(0), uint64(0))
	f.Add(proto.CmdRemoteClipSet, []byte(`{"text":"Γειά\r\nσου"}`), uint8(1), uint64(0))
	f.Add(proto.CmdRemoteClipGet, []byte(`{}`), uint8(2), uint64(0))
	f.Add(proto.CmdProgSet, []byte(`{"items":[{"time":"09:00","speaker":"A","file":"a.pdf","minutes":5}]}`), uint8(0), uint64(0))
	f.Add(proto.CmdPresSpeaker, []byte(`{"index":0}`), uint8(1), uint64(9))
	f.Add(proto.CmdPresPointer, []byte(`{"x":0.5,"y":2,"on":true}`), uint8(2), uint64(10))
	f.Fuzz(func(t *testing.T, cmd string, args []byte, role uint8, seq uint64) {
		r := roles[int(role)%len(roles)]
		p := &peer{info: proto.Peer{ID: "p" + string(r), Name: "fuzz", Role: r}, conn: link, stop: make(chan struct{})}
		a.mu.Lock()
		a.peers[p.info.ID] = p
		a.mu.Unlock()
		if r != proto.RoleSecretariat {
			a.handle(p, link, proto.Msg{V: 1, T: proto.TCmd, Cmd: proto.CmdControlTake})
		}
		m := proto.Msg{V: 1, T: proto.TCmd, ID: "x", Seq: seq, Cmd: cmd, Args: json.RawMessage(args)}
		if !json.Valid(args) {
			m.Args = nil
		}
		a.handle(p, link, m)
		if r == proto.RoleSecretariat {
			if st := a.State(); st.Remote != nil && st.Remote.By.ID == p.info.ID {
				t.Fatal("the secretariat got full control")
			}
		}
	})
}

func newTestAgent(t *testing.T, ui UI, grab func(int) (image.Image, int, error)) (*Agent, *peer, *nullLink) {
	t.Helper()
	store, err := files.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := New("t", "test", store, pres.NewManager(), ui)
	t.Cleanup(a.Close)
	a.SetInjector(func() (remote.Injector, error) { return nullInj{}, nil })
	a.SetGrab(grab)
	a.AllowRemote(true)
	link := &nullLink{}
	p := &peer{info: proto.Peer{ID: "op", Name: "op", Role: proto.RoleOperator}, conn: link, stop: make(chan struct{})}
	a.mu.Lock()
	a.peers[p.info.ID] = p
	a.mu.Unlock()
	a.handle(p, link, proto.Msg{V: 1, T: proto.TCmd, Cmd: proto.CmdControlTake})
	return a, p, link
}

// TestFrameFlood: a Controller that sends many picture requests at once
// gets one picture made and BUSY for the rest (security review, finding 1).
func TestFrameFlood(t *testing.T) {
	release := make(chan struct{})
	a, p, link := newTestAgent(t, quietUI{}, func(int) (image.Image, int, error) {
		<-release
		return image.NewRGBA(image.Rect(0, 0, 64, 64)), 1, nil
	})
	a.handle(p, link, proto.Msg{V: 1, T: proto.TCmd, ID: "a", Cmd: proto.CmdRemoteAsk})
	for i := 0; i < 100 && a.State().Remote == nil; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	busy := 0
	for i := 0; i < 500; i++ {
		r := a.handle(p, link, proto.Msg{V: 1, T: proto.TCmd, ID: "f", Cmd: proto.CmdRemoteFrame, Args: []byte(`{}`)})
		if r != nil && r.Code == proto.ErrBusy {
			busy++
		}
	}
	close(release)
	if busy != 499 {
		t.Fatalf("%d of 500 requests were refused, want 499", busy)
	}
	// Once the picture is sent, the next request is served again.
	time.Sleep(100 * time.Millisecond)
	if r := a.handle(p, link, proto.Msg{V: 1, T: proto.TCmd, ID: "g", Cmd: proto.CmdRemoteFrame, Args: []byte(`{}`)}); r != nil {
		t.Fatalf("after the picture: %+v", r)
	}
}

type noUI struct{ quietUI }

func (noUI) AskRemote(string, proto.Role) string { return "" }

// TestAskAgainWaits: after a No the same Controller cannot ask again at
// once (security review, finding 2).
func TestAskAgainWaits(t *testing.T) {
	a, p, link := newTestAgent(t, noUI{}, nil)
	a.handle(p, link, proto.Msg{V: 1, T: proto.TCmd, ID: "a", Cmd: proto.CmdRemoteAsk})
	time.Sleep(50 * time.Millisecond)
	r := a.handle(p, link, proto.Msg{V: 1, T: proto.TCmd, ID: "b", Cmd: proto.CmdRemoteAsk})
	if r == nil || r.Code != proto.ErrDenied {
		t.Fatalf("second ask right after a No: %+v", r)
	}
	a.mu.Lock()
	a.refused[p.info.ID] = time.Now().Add(-AskAgain)
	a.mu.Unlock()
	if r := a.handle(p, link, proto.Msg{V: 1, T: proto.TCmd, ID: "c", Cmd: proto.CmdRemoteAsk}); r != nil {
		t.Fatalf("ask after the wait: %+v", r)
	}
}

// TestNoPairingUnderFullControl: while someone has mouse and keys, a new
// pairing is refused without asking the presenter (finding 4).
func TestNoPairingUnderFullControl(t *testing.T) {
	a, p, link := newTestAgent(t, quietUI{}, nil)
	asked := 0
	prompt := a.PairingPrompt(func(string, string, proto.Role) (proto.Role, bool) { asked++; return proto.RoleOperator, true })
	if _, ok := prompt("1234", "phone", proto.RoleOperator); !ok || asked != 1 {
		t.Fatal("without full control the presenter must be asked")
	}
	a.handle(p, link, proto.Msg{V: 1, T: proto.TCmd, ID: "a", Cmd: proto.CmdRemoteAsk})
	for i := 0; i < 100 && a.State().Remote == nil; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if _, ok := prompt("1234", "phone", proto.RoleSupervisor); ok || asked != 1 {
		t.Fatal("a pairing went through during full control")
	}
	a.EndRemote(proto.RemoteEndReleased)
	if _, ok := prompt("1234", "phone", proto.RoleOperator); !ok || asked != 2 {
		t.Fatal("after full control ended the presenter must be asked again")
	}
}
