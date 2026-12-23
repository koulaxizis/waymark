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
	link := &nullLink{}
	roles := []proto.Role{proto.RoleSecretariat, proto.RoleOperator, proto.RoleSupervisor}
	for _, c := range []string{proto.CmdRemoteAsk, proto.CmdRemoteFrame, proto.CmdRemoteInput, proto.CmdRemoteEnd,
		proto.CmdControlTake, proto.CmdFileList, proto.CmdPresNext, proto.CmdScreenShot, "nope"} {
		f.Add(c, []byte(`{}`), uint8(1), uint64(0))
	}
	f.Add(proto.CmdRemoteInput, []byte(`{"events":[{"k":"text","text":"Γειά"}]}`), uint8(2), uint64(5))
	f.Add(proto.CmdRemoteFrame, []byte(`{"width":-1,"base":7,"display":99}`), uint8(1), uint64(0))
	f.Add(proto.CmdFileOffer, []byte(`{"path":"../../x","size":-1}`), uint8(0), uint64(0))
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
