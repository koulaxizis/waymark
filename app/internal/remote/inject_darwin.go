//go:build darwin

package remote

/*
#cgo LDFLAGS: -framework ApplicationServices -framework CoreFoundation
#include <ApplicationServices/ApplicationServices.h>

static int wm_trusted(int prompt) {
	if (!prompt) return AXIsProcessTrusted();
	const void *keys[] = { kAXTrustedCheckOptionPrompt };
	const void *vals[] = { kCFBooleanTrue };
	CFDictionaryRef opts = CFDictionaryCreate(NULL, keys, vals, 1,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	int ok = AXIsProcessTrustedWithOptions(opts);
	CFRelease(opts);
	return ok;
}

static CGEventSourceRef wm_source(void) {
	return CGEventSourceCreate(kCGEventSourceStateHIDSystemState);
}

static void wm_mouse(CGEventSourceRef src, int type, double x, double y, int button, int clicks, unsigned long long flags) {
	CGEventRef e = CGEventCreateMouseEvent(src, (CGEventType)type, CGPointMake(x, y), (CGMouseButton)button);
	if (!e) return;
	if (clicks > 0) CGEventSetIntegerValueField(e, kCGMouseEventClickState, clicks);
	CGEventSetFlags(e, (CGEventFlags)flags);
	CGEventPost(kCGHIDEventTap, e);
	CFRelease(e);
}

static void wm_scroll(CGEventSourceRef src, int dy, int dx) {
	CGEventRef e = CGEventCreateScrollWheelEvent2(src, kCGScrollEventUnitLine, 2, dy, dx, 0);
	if (!e) return;
	CGEventPost(kCGHIDEventTap, e);
	CFRelease(e);
}

static void wm_key(CGEventSourceRef src, int code, int down, unsigned long long flags) {
	CGEventRef e = CGEventCreateKeyboardEvent(src, (CGKeyCode)code, down ? true : false);
	if (!e) return;
	CGEventSetFlags(e, (CGEventFlags)flags);
	CGEventPost(kCGHIDEventTap, e);
	CFRelease(e);
}

static void wm_unichar(CGEventSourceRef src, const UniChar *s, int n) {
	CGEventRef d = CGEventCreateKeyboardEvent(src, 0, true);
	CGEventRef u = CGEventCreateKeyboardEvent(src, 0, false);
	if (d && u) {
		CGEventSetFlags(d, 0);
		CGEventSetFlags(u, 0);
		CGEventKeyboardSetUnicodeString(d, n, s);
		CGEventKeyboardSetUnicodeString(u, n, s);
		CGEventPost(kCGHIDEventTap, d);
		CGEventPost(kCGHIDEventTap, u);
	}
	if (d) CFRelease(d);
	if (u) CFRelease(u);
}

static void wm_cursor(double *x, double *y) {
	CGEventRef e = CGEventCreate(NULL);
	CGPoint p = CGEventGetLocation(e);
	CFRelease(e);
	*x = p.x; *y = p.y;
}

static double wm_idle(void) {
	return CGEventSourceSecondsSinceLastEventType(kCGEventSourceStateHIDSystemState, kCGAnyInputEventType);
}

static int wm_keydown(int code) {
	return CGEventSourceKeyState(kCGEventSourceStateCombinedSessionState, (CGKeyCode)code);
}
*/
import "C"

import (
	"errors"
	"image"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/kbinani/screenshot"
)

// CGEvent types and flags.
const (
	cgLeftDown     = 1
	cgLeftUp       = 2
	cgRightDown    = 3
	cgRightUp      = 4
	cgMoved        = 5
	cgLeftDragged  = 6
	cgRightDragged = 7
	cgOtherDown    = 25
	cgOtherUp      = 26
	cgOtherDragged = 27

	flagShift   = 0x00020000
	flagControl = 0x00040000
	flagOption  = 0x00080000
	flagCommand = 0x00100000

	macF19 = 0x50
)

var modFlag = map[string]uint64{
	"ShiftLeft": flagShift, "ShiftRight": flagShift,
	"ControlLeft": flagControl, "ControlRight": flagControl,
	"AltLeft": flagOption, "AltRight": flagOption,
	"MetaLeft": flagCommand, "MetaRight": flagCommand,
}

type macInjector struct {
	mu      sync.Mutex
	src     C.CGEventSourceRef
	x, y    float64
	held    map[int]bool
	mods    map[string]bool
	lastAt  time.Time
	lastBtn int
	clicks  int
	sentAt  time.Time
}

// NewInjector checks Accessibility (asking for it once) and opens an event
// source.
func NewInjector() (Injector, error) {
	if C.wm_trusted(0) == 0 {
		C.wm_trusted(1) // shows the system's own request once
		return nil, ErrPermission
	}
	m := &macInjector{src: C.wm_source(), held: map[int]bool{}, mods: map[string]bool{}}
	var x, y C.double
	C.wm_cursor(&x, &y)
	m.x, m.y = float64(x), float64(y)
	return m, nil
}

func (m *macInjector) flags() uint64 {
	var f uint64
	for k := range m.mods {
		f |= modFlag[k]
	}
	return f
}

func (m *macInjector) Bounds(display int) (image.Rectangle, error) {
	if display < 0 || display >= screenshot.NumActiveDisplays() {
		return image.Rectangle{}, errors.New("no such display")
	}
	return screenshot.GetDisplayBounds(display), nil
}

func (m *macInjector) Move(x, y int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.x, m.y = float64(x), float64(y)
	t, btn := cgMoved, 0
	switch {
	case m.held[0]:
		t = cgLeftDragged
	case m.held[2]:
		t, btn = cgRightDragged, 1
	case m.held[1]:
		t, btn = cgOtherDragged, 2
	}
	C.wm_mouse(m.src, C.int(t), C.double(m.x), C.double(m.y), C.int(btn), 0, C.ulonglong(m.flags()))
	m.sentAt = time.Now()
	return nil
}

func (m *macInjector) Button(b int, down bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var t, btn int
	switch b {
	case 0:
		t, btn = cgLeftDown, 0
	case 1:
		t, btn = cgOtherDown, 2
	case 2:
		t, btn = cgRightDown, 1
	default:
		return errors.New("bad button")
	}
	if down {
		// A double click is two downs close in time, counted by us.
		if b == m.lastBtn && time.Since(m.lastAt) < 500*time.Millisecond {
			m.clicks++
		} else {
			m.clicks = 1
		}
		m.lastBtn, m.lastAt = b, time.Now()
		m.held[b] = true
	} else {
		t++ // each up type follows its down type
		if b == 1 {
			t = cgOtherUp
		}
		delete(m.held, b)
	}
	C.wm_mouse(m.src, C.int(t), C.double(m.x), C.double(m.y), C.int(btn), C.int(m.clicks), C.ulonglong(m.flags()))
	m.sentAt = time.Now()
	return nil
}

func (m *macInjector) Wheel(dx, dy int) error {
	// macOS counts up as positive.
	C.wm_scroll(m.src, C.int(-dy), C.int(-dx))
	m.mu.Lock()
	m.sentAt = time.Now()
	m.mu.Unlock()
	return nil
}

func (m *macInjector) Key(code string, down bool) error {
	k, ok := keys[code]
	if !ok || k.mac < 0 {
		return errors.New("this key does not exist on a Mac")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, mod := modFlag[code]; mod {
		if down {
			m.mods[code] = true
		} else {
			delete(m.mods, code)
		}
	}
	C.wm_key(m.src, C.int(k.mac), boolInt(down), C.ulonglong(m.flags()))
	m.sentAt = time.Now()
	return nil
}

func boolInt(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

func (m *macInjector) Text(s string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range s {
		switch r {
		case '\n':
			C.wm_key(m.src, 0x24, 1, 0)
			C.wm_key(m.src, 0x24, 0, 0)
			continue
		case '\t':
			C.wm_key(m.src, 0x30, 1, 0)
			C.wm_key(m.src, 0x30, 0, 0)
			continue
		}
		u := utf16.Encode([]rune{r})
		C.wm_unichar(m.src, (*C.UniChar)(unsafe.Pointer(&u[0])), C.int(len(u)))
	}
	m.sentAt = time.Now()
	return nil
}

func (m *macInjector) Cursor() (int, int, bool) {
	var x, y C.double
	C.wm_cursor(&x, &y)
	return int(x), int(y), true
}

func (m *macInjector) LocalInput() time.Time {
	t := time.Now().Add(-time.Duration(float64(C.wm_idle()) * float64(time.Second)))
	m.mu.Lock()
	sent := m.sentAt
	m.mu.Unlock()
	if !sent.IsZero() && t.Sub(sent) < 60*time.Millisecond {
		return time.Time{} // our own event
	}
	return t
}

func (m *macInjector) Probe() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	C.wm_key(m.src, macF19, 1, 0)
	time.Sleep(30 * time.Millisecond)
	ok := C.wm_keydown(macF19) != 0
	C.wm_key(m.src, macF19, 0, 0)
	if !ok {
		return ErrBlocked
	}
	return nil
}

func (m *macInjector) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.src != nil {
		C.CFRelease(C.CFTypeRef(m.src))
		m.src = nil
	}
	return nil
}
