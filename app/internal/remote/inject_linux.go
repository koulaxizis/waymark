//go:build linux && !android

package remote

import (
	"errors"
	"image"
	"io"
	"log"
	"os"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
	"github.com/kbinani/screenshot"
)

// X11 event types for XTest.
const (
	xKeyPress      = 2
	xKeyRelease    = 3
	xButtonPress   = 4
	xButtonRelease = 5
	xMotion        = 6

	symShiftL = 0xffe1
	symF24    = 0xffd5
	maxSpare  = 16
)

type x11Injector struct {
	mu   sync.Mutex
	c    *xgb.Conn
	root xproto.Window
	min  xproto.Keycode
	per  int // keysyms per keycode
	syms []xproto.Keysym
	// spare keycodes with no symbol, which Text points at the characters
	// the layout lacks; used is the order they were last used in.
	spare []xproto.Keycode
	used  map[xproto.Keycode]xproto.Keysym
	order []xproto.Keycode
}

// Wayland reports a Wayland session: XTest there reaches X programs only.
func Wayland() bool {
	return os.Getenv("XDG_SESSION_TYPE") == "wayland" || (os.Getenv("WAYLAND_DISPLAY") != "" && os.Getenv("DISPLAY") == "")
}

// NewInjector opens the X display with the XTest extension.
func NewInjector() (Injector, error) {
	if Wayland() || os.Getenv("DISPLAY") == "" {
		return nil, ErrUnsupported
	}
	xgb.Logger = log.New(io.Discard, "", 0) // no .Xauthority is normal
	c, err := xgb.NewConn()
	if err != nil {
		return nil, ErrUnsupported
	}
	if err := xtest.Init(c); err != nil {
		c.Close()
		return nil, ErrUnsupported
	}
	setup := xproto.Setup(c)
	x := &x11Injector{c: c, root: setup.DefaultScreen(c).Root, min: setup.MinKeycode, used: map[xproto.Keycode]xproto.Keysym{}}
	n := int(setup.MaxKeycode) - int(setup.MinKeycode) + 1
	m, err := xproto.GetKeyboardMapping(c, setup.MinKeycode, byte(n)).Reply()
	if err != nil {
		c.Close()
		return nil, err
	}
	x.per, x.syms = int(m.KeysymsPerKeycode), m.Keysyms
	for i := 0; i < n && len(x.spare) < maxSpare; i++ {
		empty := true
		for j := 0; j < x.per; j++ {
			if x.syms[i*x.per+j] != 0 {
				empty = false
			}
		}
		// Keycodes below 9 are not real keys.
		if empty && int(x.min)+i > 8 {
			x.spare = append(x.spare, xproto.Keycode(int(x.min)+i))
		}
	}
	return x, nil
}

func (x *x11Injector) fake(typ, detail byte, rx, ry int16) error {
	return xtest.FakeInputChecked(x.c, typ, detail, 0, x.root, rx, ry, 0).Check()
}

func (x *x11Injector) sync() { xproto.GetInputFocus(x.c).Reply() }

func (x *x11Injector) Bounds(display int) (image.Rectangle, error) {
	if display < 0 || display >= screenshot.NumActiveDisplays() {
		return image.Rectangle{}, errors.New("no such display")
	}
	return screenshot.GetDisplayBounds(display), nil
}

func (x *x11Injector) Move(px, py int) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	err := x.fake(xMotion, 0, int16(px), int16(py))
	x.sync()
	return err
}

func (x *x11Injector) Button(b int, down bool) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	btn := [...]byte{1, 2, 3}[b]
	t := byte(xButtonRelease)
	if down {
		t = xButtonPress
	}
	err := x.fake(t, btn, 0, 0)
	x.sync()
	return err
}

// Wheel clicks buttons 4 and 5 (up, down) and 6 and 7 (left, right).
func (x *x11Injector) Wheel(dx, dy int) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	click := func(btn byte, n int) error {
		for ; n > 0; n-- {
			if err := x.fake(xButtonPress, btn, 0, 0); err != nil {
				return err
			}
			if err := x.fake(xButtonRelease, btn, 0, 0); err != nil {
				return err
			}
		}
		return nil
	}
	var err error
	switch {
	case dy > 0:
		err = click(5, dy)
	case dy < 0:
		err = click(4, -dy)
	}
	if err == nil && dx > 0 {
		err = click(7, dx)
	} else if err == nil && dx < 0 {
		err = click(6, -dx)
	}
	x.sync()
	return err
}

// find gives the keycode that types sym, and whether it needs Shift. Only
// a keycode whose second layout group, if any, gives the same symbol
// counts, so the result does not depend on the layout in use.
func (x *x11Injector) find(sym xproto.Keysym, strict bool) (xproto.Keycode, bool, bool) {
	for i := 0; i*x.per < len(x.syms); i++ {
		row := x.syms[i*x.per : (i+1)*x.per]
		for lvl := 0; lvl < 2 && lvl < len(row); lvl++ {
			if row[lvl] != sym {
				continue
			}
			if strict && len(row) > 2+lvl && row[2+lvl] != 0 && row[2+lvl] != sym {
				continue
			}
			return xproto.Keycode(int(x.min) + i), lvl == 1, true
		}
	}
	return 0, false, false
}

// point maps a spare keycode to sym, reusing one that already has it.
func (x *x11Injector) point(sym xproto.Keysym) (xproto.Keycode, error) {
	for kc, s := range x.used {
		if s == sym {
			x.touch(kc)
			return kc, nil
		}
	}
	if len(x.spare) == 0 {
		return 0, errors.New("no free key to type this character")
	}
	var kc xproto.Keycode
	if len(x.order) < len(x.spare) {
		kc = x.spare[len(x.order)]
	} else {
		kc = x.order[0]
	}
	row := make([]xproto.Keysym, x.per)
	for i := range row {
		row[i] = sym
	}
	if err := xproto.ChangeKeyboardMappingChecked(x.c, 1, kc, byte(x.per), row).Check(); err != nil {
		return 0, err
	}
	x.used[kc] = sym
	x.touch(kc)
	x.sync()
	time.Sleep(5 * time.Millisecond) // let programs read the new mapping
	return kc, nil
}

func (x *x11Injector) touch(kc xproto.Keycode) {
	for i, k := range x.order {
		if k == kc {
			x.order = append(x.order[:i], x.order[i+1:]...)
			break
		}
	}
	x.order = append(x.order, kc)
}

func (x *x11Injector) tap(kc xproto.Keycode, shift bool) error {
	var sk xproto.Keycode
	if shift {
		var ok bool
		if sk, _, ok = x.find(symShiftL, false); !ok {
			shift = false
		}
	}
	if shift {
		if err := x.fake(xKeyPress, byte(sk), 0, 0); err != nil {
			return err
		}
	}
	err := x.fake(xKeyPress, byte(kc), 0, 0)
	if err == nil {
		err = x.fake(xKeyRelease, byte(kc), 0, 0)
	}
	if shift {
		x.fake(xKeyRelease, byte(sk), 0, 0)
	}
	return err
}

func (x *x11Injector) Key(code string, down bool) error {
	k, ok := keys[code]
	if !ok {
		return errors.New("unknown key")
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	kc, _, found := x.find(xproto.Keysym(k.sym), false)
	if !found {
		var err error
		if kc, err = x.point(xproto.Keysym(k.sym)); err != nil {
			return err
		}
	}
	t := byte(xKeyRelease)
	if down {
		t = xKeyPress
	}
	err := x.fake(t, byte(kc), 0, 0)
	x.sync()
	return err
}

// keysym of a character: Latin-1 as itself, the rest as Unicode keysyms.
func runeSym(r rune) xproto.Keysym {
	switch r {
	case '\n':
		return 0xff0d
	case '\t':
		return 0xff09
	}
	if r >= 0x20 && r < 0x7f || r >= 0xa0 && r <= 0xff {
		return xproto.Keysym(r)
	}
	return xproto.Keysym(0x01000000 | r)
}

func (x *x11Injector) Text(s string) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, r := range s {
		sym := runeSym(r)
		kc, shift, ok := x.find(sym, true)
		if !ok {
			var err error
			if kc, err = x.point(sym); err != nil {
				return err
			}
			shift = false
		}
		if err := x.tap(kc, shift); err != nil {
			return err
		}
	}
	x.sync()
	return nil
}

func (x *x11Injector) Cursor() (int, int, bool) {
	r, err := xproto.QueryPointer(x.c, x.root).Reply()
	if err != nil {
		return 0, 0, false
	}
	return int(r.RootX), int(r.RootY), true
}

// LocalInput: X11 tells no difference between XTest and real input; the
// session watches the pointer instead.
func (x *x11Injector) LocalInput() time.Time { return time.Time{} }

func (x *x11Injector) Probe() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	kc, _, ok := x.find(symF24, false)
	if !ok {
		var err error
		if kc, err = x.point(symF24); err != nil {
			return err
		}
	}
	if err := x.fake(xKeyPress, byte(kc), 0, 0); err != nil {
		return err
	}
	x.sync()
	km, err := xproto.QueryKeymap(x.c).Reply()
	x.fake(xKeyRelease, byte(kc), 0, 0)
	x.sync()
	if err != nil {
		return err
	}
	if km.Keys[kc/8]&(1<<(kc%8)) == 0 {
		return ErrBlocked
	}
	return nil
}

// Close gives the spare keycodes back their empty mapping.
func (x *x11Injector) Close() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	for kc := range x.used {
		xproto.ChangeKeyboardMapping(x.c, 1, kc, byte(x.per), make([]xproto.Keysym, x.per))
	}
	x.used = map[xproto.Keycode]xproto.Keysym{}
	x.sync()
	x.c.Close()
	return nil
}
