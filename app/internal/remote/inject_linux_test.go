//go:build linux && !android

package remote

import (
	"os"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// TestX11Input drives a real X server (Xvfb in CI: xvfb-run go test) and
// checks every click, key and character arrives at a window, in order.
func TestX11Input(t *testing.T) {
	if os.Getenv("DISPLAY") == "" || Wayland() {
		t.Skip("no X display (run under xvfb-run)")
	}
	c, err := xgb.NewConn()
	if err != nil {
		t.Skip("cannot open the X display:", err)
	}
	defer c.Close()
	scr := xproto.Setup(c).DefaultScreen(c)
	win, _ := xproto.NewWindowId(c)
	mask := uint32(xproto.EventMaskKeyPress | xproto.EventMaskKeyRelease | xproto.EventMaskButtonPress |
		xproto.EventMaskButtonRelease | xproto.EventMaskPointerMotion)
	xproto.CreateWindow(c, scr.RootDepth, win, scr.Root, 0, 0, scr.WidthInPixels, scr.HeightInPixels, 0,
		xproto.WindowClassInputOutput, scr.RootVisual, xproto.CwEventMask, []uint32{mask})
	xproto.MapWindow(c, win)
	xproto.GetInputFocus(c).Reply()
	time.Sleep(100 * time.Millisecond)
	xproto.SetInputFocus(c, xproto.InputFocusPointerRoot, win, xproto.TimeCurrentTime)
	xproto.GetInputFocus(c).Reply()

	inj, err := NewInjector()
	if err != nil {
		t.Fatal(err)
	}
	defer inj.Close()
	if err := inj.Probe(); err != nil {
		t.Fatalf("probe: %v", err)
	}
	b, err := inj.Bounds(0)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSession("p", "test", "full", inj)
	const text = "Γειά σου, 1!"
	_, err = s.Apply(inArgs(
		ev{K: "move", X: 0.25, Y: 0.5},
		ev{K: "down", B: 0}, ev{K: "up", B: 0},
		ev{K: "down", B: 2}, ev{K: "up", B: 2},
		ev{K: "wheel", DY: 2},
		ev{K: "key", Code: "ControlLeft", Down: true}, ev{K: "key", Code: "KeyC", Down: true},
		ev{K: "key", Code: "KeyC"}, ev{K: "key", Code: "ControlLeft"},
		ev{K: "text", Text: text},
	))
	if err != nil {
		t.Fatal(err)
	}
	x, y, ok := inj.Cursor()
	wantX := b.Min.X + int(0.25*float64(b.Dx()-1)+0.5)
	if !ok || x != wantX || y != b.Min.Y+int(0.5*float64(b.Dy()-1)+0.5) {
		t.Fatalf("pointer at %d,%d want %d", x, y, wantX)
	}

	// Read what the window got.
	var buttons []byte
	var syms []xproto.Keysym
	m, err := xproto.GetKeyboardMapping(c, xproto.Setup(c).MinKeycode,
		byte(int(xproto.Setup(c).MaxKeycode)-int(xproto.Setup(c).MinKeycode)+1)).Reply()
	if err != nil {
		t.Fatal(err)
	}
	shift := false
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		e, xerr := c.PollForEvent()
		if e == nil && xerr == nil {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		switch e := e.(type) {
		case xproto.ButtonPressEvent:
			buttons = append(buttons, byte(e.Detail))
		case xproto.KeyPressEvent:
			row := m.Keysyms[(int(e.Detail)-int(xproto.Setup(c).MinKeycode))*int(m.KeysymsPerKeycode):]
			if row[0] == symShiftL {
				shift = true
				continue
			}
			sym := row[0]
			if sym == symF24 {
				continue // the probe
			}
			if shift && row[1] != 0 {
				sym = row[1]
			}
			syms = append(syms, sym)
		case xproto.KeyReleaseEvent:
			row := m.Keysyms[(int(e.Detail)-int(xproto.Setup(c).MinKeycode))*int(m.KeysymsPerKeycode):]
			if row[0] == symShiftL {
				shift = false
			}
		}
	}
	if string(buttons) != "\x01\x03\x05\x05" {
		t.Fatalf("buttons %v", buttons)
	}
	want := []xproto.Keysym{0xffe3, 0x63}
	for _, r := range text {
		want = append(want, runeSym(r))
	}
	if len(syms) != len(want) {
		t.Fatalf("keys %x want %x", syms, want)
	}
	for i := range want {
		if syms[i] != want[i] {
			t.Fatalf("key %d: %x want %x (all %x)", i, syms[i], want[i], syms)
		}
	}
	// Stopping lets go of a held key.
	s2 := NewSession("p", "test", "full", inj)
	if _, err := s2.Apply(inArgs(ev{K: "key", Code: "ShiftLeft", Down: true})); err != nil {
		t.Fatal(err)
	}
	s2.End()
	km, _ := xproto.QueryKeymap(c).Reply()
	for i, by := range km.Keys {
		if by != 0 {
			t.Fatalf("key still down after End: byte %d = %x", i, by)
		}
	}
}
