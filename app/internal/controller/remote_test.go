package controller_test

import (
	"encoding/json"
	"image"
	"image/color"
	"sync"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/agent"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/remote"
)

// fakeInj records what full control pressed.
type fakeInj struct {
	mu      sync.Mutex
	log     []string
	x, y    int
	local   time.Time
	closed  bool
	refuse  bool
	buttons map[int]bool
	keys    map[string]bool
}

func newFakeInj() *fakeInj { return &fakeInj{buttons: map[int]bool{}, keys: map[string]bool{}} }

func (f *fakeInj) add(s string) {
	f.mu.Lock()
	f.log = append(f.log, s)
	f.mu.Unlock()
}
func (f *fakeInj) Bounds(int) (image.Rectangle, error) { return image.Rect(100, 0, 1100, 500), nil }
func (f *fakeInj) Move(x, y int) error {
	f.mu.Lock()
	f.x, f.y = x, y
	f.mu.Unlock()
	f.add("move")
	return nil
}
func (f *fakeInj) Button(b int, down bool) error {
	f.mu.Lock()
	f.buttons[b] = down
	f.mu.Unlock()
	f.add("button")
	return nil
}
func (f *fakeInj) Wheel(dx, dy int) error { f.add("wheel"); return nil }
func (f *fakeInj) Key(code string, down bool) error {
	if f.refuse {
		return remote.ErrBlocked
	}
	f.mu.Lock()
	f.keys[code] = down
	f.mu.Unlock()
	f.add("key " + code)
	return nil
}
func (f *fakeInj) Text(s string) error { f.add("text " + s); return nil }
func (f *fakeInj) Cursor() (int, int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.x, f.y, true
}
func (f *fakeInj) LocalInput() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.local
}
func (f *fakeInj) Probe() error { return nil }
func (f *fakeInj) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func picture(w, h int, c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	return img
}

func TestRemoteFullControl(t *testing.T) {
	a, c, _, id, aui := setup(t, proto.RoleOperator, "")
	inj := newFakeInj()
	a.SetInjector(func() (remote.Injector, error) { return inj, nil })
	var mu sync.Mutex
	scr := picture(1000, 500, color.RGBA{10, 20, 30, 255})
	a.SetGrab(func(int) (image.Image, int, error) {
		mu.Lock()
		defer mu.Unlock()
		return scr, 1, nil
	})
	ask := func() error { _, err := c.Call(id, proto.CmdRemoteAsk, nil); return err }

	// Off by default.
	if err := ask(); codeOf(err) != proto.ErrNotHolder {
		t.Fatalf("ask without the key: %v", err)
	}
	if err := c.Take(id); err != nil {
		t.Fatal(err)
	}
	if err := ask(); codeOf(err) != proto.ErrRemoteOff {
		t.Fatalf("ask while off: %v", err)
	}
	a.AllowRemote(true)
	// The presenter says no.
	if err := ask(); codeOf(err) != proto.ErrDenied {
		t.Fatalf("refused: %v", err)
	}
	// Asking again at once is refused too, without asking the presenter.
	aui.mu.Lock()
	aui.answer = proto.RemoteFull
	aui.mu.Unlock()
	if err := ask(); codeOf(err) != proto.ErrDenied {
		t.Fatalf("ask right after a No: %v", err)
	}
	old := agent.AskAgain
	agent.AskAgain = 0
	defer func() { agent.AskAgain = old }()
	if _, err := c.Call(id, proto.CmdRemoteFrame, proto.FrameArgs{}); codeOf(err) != proto.ErrNoGrant {
		t.Fatalf("frame without a grant: %v", err)
	}
	raw, err := c.Call(id, proto.CmdRemoteAsk, nil)
	var r proto.Remote
	json.Unmarshal(raw, &r)
	if err != nil || r.Mode != proto.RemoteFull || r.By.ID != id {
		t.Fatalf("grant %+v %v", r, err)
	}
	aui.mu.Lock()
	shown := aui.remote != nil
	aui.mu.Unlock()
	if !shown {
		t.Fatal("no notice on the Agent")
	}
	if st := a.State(); st.Remote == nil || st.Remote.Mode != proto.RemoteFull || !st.RemoteOK {
		t.Fatalf("state %+v", st.Remote)
	}

	// A key frame, then nothing new, then only the tile that changed.
	frame := func(base uint64) proto.Frame {
		t.Helper()
		raw, err := c.Call(id, proto.CmdRemoteFrame, proto.FrameArgs{Width: 1000, Base: base})
		if err != nil {
			t.Fatal(err)
		}
		var f proto.Frame
		json.Unmarshal(raw, &f)
		return f
	}
	f := frame(0)
	if !f.Key || f.W != 1000 || f.H != 500 || len(f.Tiles) == 0 || f.Mode != proto.RemoteFull {
		t.Fatalf("key frame %+v", f.Key)
	}
	for f.More {
		f = frame(f.Seq)
	}
	f2 := frame(f.Seq)
	if f2.Key || len(f2.Tiles) != 0 || f2.Seq != f.Seq {
		t.Fatalf("still picture sent again: key %v tiles %d", f2.Key, len(f2.Tiles))
	}
	mu.Lock()
	ch := picture(1000, 500, color.RGBA{10, 20, 30, 255}).(*image.RGBA)
	ch.Set(130, 70, color.RGBA{255, 255, 255, 255})
	scr = ch
	mu.Unlock()
	f3 := frame(f2.Seq)
	if f3.Key || len(f3.Tiles) != 1 || f3.Tiles[0].X != 128 || f3.Tiles[0].Y != 64 {
		t.Fatalf("changed tile %+v", f3.Tiles)
	}

	// Mouse and keys reach the injector; the position is inside the display.
	in := proto.InputArgs{Events: []proto.InputEvent{
		{K: proto.InMove, X: 0.5, Y: 1},
		{K: proto.InDown, B: proto.BtnLeft}, {K: proto.InUp, B: proto.BtnLeft},
		{K: proto.InKey, Code: "ControlLeft", Down: true},
		{K: proto.InText, Text: "Γειά σου"},
	}}
	if _, err := c.Call(id, proto.CmdRemoteInput, in); err != nil {
		t.Fatal(err)
	}
	inj.mu.Lock()
	x, y, held := inj.x, inj.y, inj.keys["ControlLeft"]
	inj.mu.Unlock()
	if x != 600 || y != 499 || !held {
		t.Fatalf("pointer %d,%d ctrl %v", x, y, held)
	}
	// Bad input is refused whole.
	for _, bad := range []proto.InputEvent{{K: proto.InMove, X: 2}, {K: proto.InKey, Code: "PowerOff"}, {K: "exec"}, {K: proto.InText, Text: "a\x1bb"}} {
		if _, err := c.Call(id, proto.CmdRemoteInput, proto.InputArgs{Events: []proto.InputEvent{bad}}); codeOf(err) != proto.ErrBadRequest {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	// The presenter's own mouse pauses remote input.
	inj.mu.Lock()
	inj.local = time.Now()
	inj.mu.Unlock()
	raw, err = c.Call(id, proto.CmdRemoteInput, proto.InputArgs{Events: []proto.InputEvent{{K: proto.InKey, Code: "KeyA", Down: true}}})
	var pr struct{ Paused bool }
	json.Unmarshal(raw, &pr)
	inj.mu.Lock()
	pressed := inj.keys["KeyA"]
	inj.mu.Unlock()
	if err != nil || !pr.Paused || pressed {
		t.Fatalf("paused %v pressed %v err %v", pr.Paused, pressed, err)
	}

	// The presenter's Stop: held keys are let go, the Controller hears why.
	a.EndRemote(proto.RemoteEndPresenter)
	inj.mu.Lock()
	held, closed := inj.keys["ControlLeft"], inj.closed
	inj.mu.Unlock()
	if held || !closed {
		t.Fatalf("after stop ctrl held %v closed %v", held, closed)
	}
	if _, err := c.Call(id, proto.CmdRemoteInput, in); codeOf(err) != proto.ErrNoGrant {
		t.Fatalf("input after stop: %v", err)
	}
	if st := a.State(); st.Remote != nil {
		t.Fatal("still shown after stop")
	}
}

func TestRemoteViewOnlyAndRelease(t *testing.T) {
	a, c, _, id, aui := setup(t, proto.RoleSupervisor, "")
	inj := newFakeInj()
	a.SetInjector(func() (remote.Injector, error) { return inj, nil })
	a.SetGrab(func(int) (image.Image, int, error) { return picture(320, 200, color.RGBA{}), 2, nil })
	a.AllowRemote(true)
	aui.answer = proto.RemoteView
	if err := c.Take(id); err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(id, proto.CmdRemoteAsk, nil)
	var r proto.Remote
	json.Unmarshal(raw, &r)
	if err != nil || r.Mode != proto.RemoteView {
		t.Fatalf("view grant %+v %v", r, err)
	}
	if _, err := c.Call(id, proto.CmdRemoteFrame, proto.FrameArgs{}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call(id, proto.CmdRemoteInput, proto.InputArgs{Events: []proto.InputEvent{{K: proto.InWheel, DY: 1}}}); codeOf(err) != proto.ErrNoGrant {
		t.Fatalf("input in view mode: %v", err)
	}
	// Giving the key back ends it.
	if err := c.Release(id); err != nil {
		t.Fatal(err)
	}
	if st := a.State(); st.Remote != nil {
		t.Fatal("session outlived the key")
	}
}

func TestRemoteNoInputAPI(t *testing.T) {
	a, c, _, id, aui := setup(t, proto.RoleOperator, "")
	a.SetInjector(func() (remote.Injector, error) { return nil, remote.ErrPermission })
	a.AllowRemote(true)
	aui.answer = proto.RemoteFull
	c.Take(id)
	raw, err := c.Call(id, proto.CmdRemoteAsk, nil)
	var r proto.Remote
	json.Unmarshal(raw, &r)
	if err != nil || r.Mode != proto.RemoteView || r.Limit != proto.ErrPermission {
		t.Fatalf("grant without input API %+v %v", r, err)
	}
	// Turning full control off ends the session.
	a.AllowRemote(false)
	if st := a.State(); st.Remote != nil || st.RemoteOK {
		t.Fatalf("still on %+v", st)
	}
}

func TestSecretariatNoRemote(t *testing.T) {
	a, c, _, id, _ := setup(t, proto.RoleSecretariat, "")
	a.AllowRemote(true)
	for _, cmd := range []string{proto.CmdRemoteAsk, proto.CmdRemoteFrame, proto.CmdRemoteInput, proto.CmdRemoteEnd} {
		if _, err := c.Call(id, cmd, nil); codeOf(err) != proto.ErrNotAllowed {
			t.Fatalf("%s by the secretariat: %v", cmd, err)
		}
	}
}
