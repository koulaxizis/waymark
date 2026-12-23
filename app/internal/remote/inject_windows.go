package remote

import (
	"errors"
	"image"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/kbinani/screenshot"
	"golang.org/x/sys/windows"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	pSendInput        = user32.NewProc("SendInput")
	pGetCursorPos     = user32.NewProc("GetCursorPos")
	pGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	pMapVirtualKeyW   = user32.NewProc("MapVirtualKeyW")
	pGetLastInputInfo = user32.NewProc("GetLastInputInfo")
	pGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	pSetDpiCtx        = user32.NewProc("SetProcessDpiAwarenessContext")
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	pGetTickCount     = kernel32.NewProc("GetTickCount")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseMove       = 0x0001
	mouseLeftDown   = 0x0002
	mouseLeftUp     = 0x0004
	mouseRightDown  = 0x0008
	mouseRightUp    = 0x0010
	mouseMiddleDown = 0x0020
	mouseMiddleUp   = 0x0040
	mouseWheel      = 0x0800
	mouseHWheel     = 0x1000
	mouseVirtual    = 0x4000
	mouseAbsolute   = 0x8000

	keyExtended = 0x0001
	keyUp       = 0x0002
	keyUnicode  = 0x0004

	wheelDelta = 120
	vkF24      = 0x87

	// extraTag marks the events Waymark sends (dwExtraInfo).
	extraTag = 0x574D524D
)

type mouseInput struct {
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	extra     uintptr
}

type keybdInput struct {
	vk, scan uint16
	flags    uint32
	time     uint32
	extra    uintptr
}

// The INPUT union: the mouse member is the largest.
type mInput struct {
	typ uint32
	mi  mouseInput
}

type kInput struct {
	typ uint32
	ki  keybdInput
	_   [unsafe.Sizeof(mouseInput{}) - unsafe.Sizeof(keybdInput{})]byte
}

type winInjector struct {
	mu     sync.Mutex
	sentAt uint32 // GetTickCount of our last SendInput
}

// NewInjector opens the system's input API.
func NewInjector() (Injector, error) {
	// Desktop coordinates in real pixels, as the capture uses, also in a
	// test binary without the app's manifest (-4: per monitor v2).
	if pSetDpiCtx.Find() == nil {
		pSetDpiCtx.Call(^uintptr(3))
	}
	return &winInjector{}, nil
}

func tick() uint32 {
	r, _, _ := pGetTickCount.Call()
	return uint32(r)
}

func (w *winInjector) send(p unsafe.Pointer, n int, size uintptr) error {
	r, _, err := pSendInput.Call(uintptr(n), uintptr(p), size)
	w.mu.Lock()
	w.sentAt = tick()
	w.mu.Unlock()
	if int(r) != n {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) || r == 0 {
			return ErrBlocked
		}
		return err
	}
	return nil
}

func (w *winInjector) mouse(m mouseInput) error {
	m.extra = extraTag
	in := mInput{typ: inputMouse, mi: m}
	return w.send(unsafe.Pointer(&in), 1, unsafe.Sizeof(in))
}

func (w *winInjector) keys(ks []keybdInput) error {
	if len(ks) == 0 {
		return nil
	}
	in := make([]kInput, len(ks))
	for i, k := range ks {
		k.extra = extraTag
		in[i] = kInput{typ: inputKeyboard, ki: k}
	}
	return w.send(unsafe.Pointer(&in[0]), len(in), unsafe.Sizeof(in[0]))
}

func (w *winInjector) Bounds(display int) (image.Rectangle, error) {
	if display < 0 || display >= screenshot.NumActiveDisplays() {
		return image.Rectangle{}, errors.New("no such display")
	}
	return screenshot.GetDisplayBounds(display), nil
}

func metric(i int) int32 {
	r, _, _ := pGetSystemMetrics.Call(uintptr(i))
	return int32(r)
}

func (w *winInjector) Move(x, y int) error {
	vx, vy, vw, vh := metric(76), metric(77), metric(78), metric(79)
	if vw < 2 || vh < 2 {
		return ErrUnsupported
	}
	nx := (int64(x) - int64(vx)) * 65535 / int64(vw-1)
	ny := (int64(y) - int64(vy)) * 65535 / int64(vh-1)
	return w.mouse(mouseInput{dx: int32(nx), dy: int32(ny), flags: mouseMove | mouseAbsolute | mouseVirtual})
}

func (w *winInjector) Button(b int, down bool) error {
	var f uint32
	switch b {
	case 0:
		f = mouseLeftDown
	case 1:
		f = mouseMiddleDown
	case 2:
		f = mouseRightDown
	default:
		return errors.New("bad button")
	}
	if !down {
		f <<= 1 // each UP flag is the DOWN flag shifted once
	}
	return w.mouse(mouseInput{flags: f})
}

func (w *winInjector) Wheel(dx, dy int) error {
	if dy != 0 {
		// Windows counts up (away from the user) as positive.
		if err := w.mouse(mouseInput{flags: mouseWheel, mouseData: uint32(int32(-dy * wheelDelta))}); err != nil {
			return err
		}
	}
	if dx != 0 {
		return w.mouse(mouseInput{flags: mouseHWheel, mouseData: uint32(int32(dx * wheelDelta))})
	}
	return nil
}

func vkInput(vk uint16, ext, down bool) keybdInput {
	scan, _, _ := pMapVirtualKeyW.Call(uintptr(vk), 0)
	k := keybdInput{vk: vk, scan: uint16(scan)}
	if ext {
		k.flags |= keyExtended
	}
	if !down {
		k.flags |= keyUp
	}
	return k
}

func (w *winInjector) Key(code string, down bool) error {
	k, ok := keys[code]
	if !ok {
		return errors.New("unknown key")
	}
	return w.keys([]keybdInput{vkInput(k.vk, k.ext, down)})
}

// Text types each character as itself (KEYEVENTF_UNICODE), so Greek or
// any other script arrives whatever the keyboard layout. Enter and Tab go
// as their keys.
func (w *winInjector) Text(s string) error {
	var ks []keybdInput
	for _, r := range s {
		switch r {
		case '\n':
			ks = append(ks, vkInput(0x0D, false, true), vkInput(0x0D, false, false))
			continue
		case '\t':
			ks = append(ks, vkInput(0x09, false, true), vkInput(0x09, false, false))
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			ks = append(ks, keybdInput{scan: u, flags: keyUnicode}, keybdInput{scan: u, flags: keyUnicode | keyUp})
		}
	}
	return w.keys(ks)
}

func (w *winInjector) Cursor() (int, int, bool) {
	var p struct{ x, y int32 }
	r, _, _ := pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return int(p.x), int(p.y), r != 0
}

func (w *winInjector) LocalInput() time.Time {
	li := struct{ size, time uint32 }{size: 8}
	if r, _, _ := pGetLastInputInfo.Call(uintptr(unsafe.Pointer(&li))); r == 0 {
		return time.Time{}
	}
	w.mu.Lock()
	sent := w.sentAt
	w.mu.Unlock()
	// The system counts our own events too: only input well after ours
	// is the presenter's.
	if sent != 0 && int32(li.time-sent) < 60 {
		return time.Time{}
	}
	return time.Now().Add(-time.Duration(tick()-li.time) * time.Millisecond)
}

func (w *winInjector) Probe() error {
	if err := w.keys([]keybdInput{vkInput(vkF24, false, true)}); err != nil {
		return err
	}
	time.Sleep(30 * time.Millisecond)
	st, _, _ := pGetAsyncKeyState.Call(vkF24)
	if err := w.keys([]keybdInput{vkInput(vkF24, false, false)}); err != nil {
		return err
	}
	if st&0x8000 == 0 {
		return ErrBlocked
	}
	return nil
}

func (w *winInjector) Close() error { return nil }
