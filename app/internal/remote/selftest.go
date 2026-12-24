package remote

import (
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/koulaxizis/waymark/app/internal/diag"
)

// SelfTest checks full control on this computer for the diagnostics
// (Proposal 19, point 15): the input API opens, the pointer goes where it is
// told, a key no keyboard has (F24, F19 on a Mac) goes through, and the
// screen gives live pictures fast enough. It moves the pointer for a
// moment and puts it back. Like the rest of the report it holds no names.
func SelfTest(newInj func() (Injector, error), grab func(int) (image.Image, int, error)) []diag.Line {
	var out []diag.Line
	add := func(id, st, format string, args ...any) {
		out = append(out, diag.Line{ID: id, Status: st, Detail: fmt.Sprintf(format, args...)})
	}
	inj, err := newInj()
	switch {
	case errors.Is(err, ErrPermission):
		add("remote_input", diag.Fail, "macOS: allow Waymark Remote under Privacy & Security, Accessibility, then run this again")
	case errors.Is(err, ErrUnsupported):
		add("remote_input", diag.Fail, "no input API here (Linux Wayland or no display): the live picture works, mouse and keys do not")
	case err != nil:
		add("remote_input", diag.Fail, "the input API did not open: %v", err)
	default:
		add("remote_input", diag.OK, "the system input API is ready")
	}
	if inj != nil {
		defer inj.Close()
		x0, y0, okCur := inj.Cursor()
		b, err := inj.Bounds(0)
		if err != nil || !okCur {
			add("remote_pointer", diag.Fail, "the pointer cannot be read")
		} else {
			cx, cy := b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/3
			if cx == x0 && cy == y0 {
				cy++
			}
			err := inj.Move(cx, cy)
			time.Sleep(80 * time.Millisecond)
			x, y, _ := inj.Cursor()
			inj.Move(x0, y0)
			switch {
			case errors.Is(err, ErrBlocked):
				add("remote_pointer", diag.Fail, "the system refused to move the pointer (an administrator window, UAC or the lock screen in front)")
			case err != nil:
				add("remote_pointer", diag.Fail, "the pointer did not move: %v", err)
			case abs(x-cx) > 2 || abs(y-cy) > 2:
				add("remote_pointer", diag.Fail, "the pointer went to another place than asked (display scaling?)")
			default:
				add("remote_pointer", diag.OK, "the pointer goes where it is told, %dx%d main display", b.Dx(), b.Dy())
			}
		}
		if err := inj.Probe(); err != nil {
			add("remote_keys", diag.Fail, "a test key did not go through: %v", err)
		} else {
			add("remote_keys", diag.OK, "keys go through")
		}
	}
	if grab == nil {
		add("remote_live", diag.Fail, "no screen capture on this system")
		return out
	}
	var e Encoder
	var base uint64
	var kb int
	start := time.Now()
	n := 0
	for ; n < 10; n++ {
		img, count, err := grab(0)
		if err != nil {
			add("remote_live", diag.Fail, "the screen cannot be captured: %v", err)
			return out
		}
		f, err := e.Next(img, 0, count, 0, base)
		if err != nil {
			add("remote_live", diag.Fail, "the picture cannot be encoded: %v", err)
			return out
		}
		if n == 0 {
			for _, t := range f.Tiles {
				kb += len(t.Image)
			}
		}
		base = f.Seq
	}
	fps := float64(n) / time.Since(start).Seconds()
	st := diag.OK
	if fps < 8 {
		st = diag.Warn
	}
	add("remote_live", st, "%.0f pictures a second on this laptop, first picture %d KB", fps, kb/1024)
	return out
}
