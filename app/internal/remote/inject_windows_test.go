package remote

import (
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDestroyWindow       = user32.NewProc("DestroyWindow")
	pSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pSetFocus            = user32.NewProc("SetFocus")
	pPeekMessageW        = user32.NewProc("PeekMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pGetWindowTextW      = user32.NewProc("GetWindowTextW")
	pGetWindowRect       = user32.NewProc("GetWindowRect")
)

func pump(d time.Duration) {
	var msg [48]byte
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		for {
			r, _, _ := pPeekMessageW.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 1)
			if r == 0 {
				break
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg[0])))
			pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg[0])))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func windowText(h uintptr) string {
	buf := make([]uint16, 512)
	pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

// TestWindowsInput types into a real edit box on the desktop of the
// account that runs the test, with SendInput, and reads the text back.
// On a desktop that cannot take input (a service, another user's desktop)
// it skips and says why.
func TestWindowsInput(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	inj, err := NewInjector()
	if err != nil {
		t.Fatal(err)
	}
	defer inj.Close()
	if err := inj.Probe(); err != nil {
		t.Skipf("this desktop takes no input: %v", err)
	}
	cls, _ := windows.UTF16PtrFromString("EDIT")
	const wsOverlapped, wsVisible, esAutoHScroll, wsExTopmost = 0x00CF0000, 0x10000000, 0x0080, 0x00000008
	h, _, _ := pCreateWindowExW.Call(wsExTopmost, uintptr(unsafe.Pointer(cls)), 0,
		wsOverlapped|wsVisible|esAutoHScroll, 200, 200, 700, 200, 0, 0, 0, 0)
	if h == 0 {
		t.Skip("no test window on this desktop")
	}
	defer pDestroyWindow.Call(h)
	pump(200 * time.Millisecond)
	// An Alt tap lets this process bring its window to the front.
	inj.Key("AltLeft", true)
	inj.Key("AltLeft", false)
	pSetForegroundWindow.Call(h)
	pSetFocus.Call(h)
	pump(200 * time.Millisecond)
	if fg, _, _ := pGetForegroundWindow.Call(); fg != h {
		t.Skip("the test window could not come to the front")
	}
	var r struct{ l, t, r, b int32 }
	pGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))

	s := NewSession("p", "test", "full", inj)
	const text = "Γειά σου, κόσμε 123!"
	b, _ := inj.Bounds(0)
	cx := (float64(r.l+r.r)/2 - float64(b.Min.X)) / float64(b.Dx()-1)
	cy := (float64(r.t+r.b)/2 - float64(b.Min.Y)) / float64(b.Dy()-1)
	if _, err := s.Apply(inArgs(ev{K: "move", X: cx, Y: cy}, ev{K: "down"}, ev{K: "up"}, ev{K: "text", Text: text})); err != nil {
		t.Fatal(err)
	}
	pump(500 * time.Millisecond)
	if got := windowText(h); got != text {
		t.Fatalf("typed %q, window has %q", text, got)
	}
	x, y, _ := inj.Cursor()
	if abs(x-int(r.l+r.r)/2) > 2 || abs(y-int(r.t+r.b)/2) > 2 {
		t.Fatalf("pointer at %d,%d, window centre %d,%d", x, y, (r.l+r.r)/2, (r.t+r.b)/2)
	}
	// Shortcuts: Home, Shift+End selects all, Delete empties the box.
	if _, err := s.Apply(inArgs(ev{K: "key", Code: "Home", Down: true}, ev{K: "key", Code: "Home"},
		ev{K: "key", Code: "ShiftLeft", Down: true}, ev{K: "key", Code: "End", Down: true}, ev{K: "key", Code: "End"},
		ev{K: "key", Code: "ShiftLeft"}, ev{K: "key", Code: "Delete", Down: true}, ev{K: "key", Code: "Delete"})); err != nil {
		t.Fatal(err)
	}
	pump(400 * time.Millisecond)
	if got := windowText(h); got != "" {
		t.Fatalf("after Shift+End, Delete the box has %q", got)
	}
	// A held key is let go at the end.
	s.Apply(inArgs(ev{K: "key", Code: "ShiftLeft", Down: true}))
	s.End()
	if st, _, _ := pGetAsyncKeyState.Call(0xA0); st&0x8000 != 0 {
		t.Fatal("Shift still down after End")
	}
}
