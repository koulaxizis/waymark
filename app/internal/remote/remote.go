// Package remote is full control of the Agent's laptop (Waymark Remote 0.3,
// Proposal 19): the live picture as tiles that changed, and the mouse and
// keys of one Controller, after the presenter allowed it.
//
// The Agent never runs a command for it: input goes through the system's own
// input API (SendInput on Windows, XTest on Linux X11, CGEvent on macOS), with
// the rights of the presenter's account and no more. Windows refuses input
// into windows that run as administrator, the UAC prompt and the lock screen;
// Linux Wayland sessions are not supported.
package remote

import (
	"errors"
	"image"
	"math"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// Errors of the input layer. The Agent sends them with a code the
// Controller turns into a sentence.
var (
	// ErrUnsupported: this system has no input API Waymark can use
	// (Wayland, no display).
	ErrUnsupported = errors.New("full control is not supported on this system")
	// ErrPermission: macOS needs Accessibility for Waymark, once.
	ErrPermission = errors.New("allow Waymark Remote under Privacy & Security, Accessibility")
	// ErrBlocked: the system refused the input, e.g. a window running as
	// administrator, the UAC prompt or the lock screen is in front.
	ErrBlocked = errors.New("the system refused the input: an administrator window, UAC or the lock screen is in front")
)

// Injector is the system's input API.
type Injector interface {
	// Bounds is where display n is on the desktop, in the coordinates Move
	// takes (the same the screen capture uses).
	Bounds(display int) (image.Rectangle, error)
	Move(x, y int) error
	Button(b int, down bool) error
	// Wheel scrolls by notches, down and right positive.
	Wheel(dx, dy int) error
	Key(code string, down bool) error
	Text(s string) error
	// Cursor is where the pointer is now.
	Cursor() (x, y int, ok bool)
	// LocalInput is when the presenter last used their own mouse or keys,
	// as far as the system tells (zero when it cannot).
	LocalInput() time.Time
	// Probe presses and releases a key no keyboard has, and checks the
	// system saw it: the self-test.
	Probe() error
	Close() error
}

// PauseFor is how long remote input waits after the presenter's own.
const PauseFor = time.Second

// Session is one Controller's full control: its mode, what it holds down,
// and the rate of its input.
type Session struct {
	PeerID string
	Name   string
	Mode   string // proto.RemoteFull or proto.RemoteView
	Since  time.Time
	// Limit is why a session allowed in full is view only (proto codes).
	Limit string

	inj Injector
	Enc Encoder

	mu      sync.Mutex
	buttons map[int]bool
	keysOn  map[string]bool
	local   time.Time // last local input seen
	setX    int       // where we last put the pointer
	setY    int
	set     bool
	moved   time.Time
	window  time.Time // start of the rate window
	count   int
	ended   bool
}

// NewSession starts a session over inj (nil for view only).
func NewSession(peerID, name, mode string, inj Injector) *Session {
	return &Session{PeerID: peerID, Name: name, Mode: mode, Since: time.Now(), inj: inj,
		buttons: map[int]bool{}, keysOn: map[string]bool{}}
}

// Remote is the session as the state shows it.
func (s *Session) Remote(by proto.Peer) *proto.Remote {
	return &proto.Remote{By: by, Mode: s.Mode, Since: s.Since.Unix(), Limit: s.Limit}
}

// Validate checks a batch before anything is pressed: known kinds and keys,
// coordinates inside the display, short text without control characters.
func Validate(in proto.InputArgs) error {
	if len(in.Events) == 0 || len(in.Events) > proto.InputMaxEvents {
		return errors.New("1 to 64 events")
	}
	if in.Display < 0 || in.Display > 16 {
		return errors.New("bad display")
	}
	for _, e := range in.Events {
		switch e.K {
		case proto.InMove:
			if !unit(e.X) || !unit(e.Y) {
				return errors.New("position outside the display")
			}
		case proto.InDown, proto.InUp:
			if e.B < proto.BtnLeft || e.B > proto.BtnRight {
				return errors.New("bad button")
			}
		case proto.InWheel:
			if e.DX < -20 || e.DX > 20 || e.DY < -20 || e.DY > 20 {
				return errors.New("wheel step too large")
			}
		case proto.InKey:
			if !KnownKey(e.Code) {
				return errors.New("unknown key")
			}
		case proto.InText:
			if !utf8.ValidString(e.Text) || utf8.RuneCountInString(e.Text) > proto.InputMaxText || e.Text == "" {
				return errors.New("bad text")
			}
			for _, r := range e.Text {
				if unicode.IsControl(r) && r != '\n' && r != '\t' {
					return errors.New("control characters in text")
				}
			}
		default:
			return errors.New("unknown event")
		}
	}
	return nil
}

func unit(v float64) bool { return !math.IsNaN(v) && v >= 0 && v <= 1 }

// ErrRate: more than InputPerSecond batches in a second.
var ErrRate = errors.New("too much input at once")

// ErrEnded: the session is over.
var ErrEnded = errors.New("full control ended")

// Apply runs a validated batch. While the presenter uses their own mouse or
// keys it presses nothing new; releases still go through, so nothing stays
// held. It reports whether input is paused.
func (s *Session) Apply(in proto.InputArgs) (paused bool, err error) {
	if err := Validate(in); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return false, ErrEnded
	}
	if s.Mode != proto.RemoteFull || s.inj == nil {
		return false, errNoGrant
	}
	now := time.Now()
	if now.Sub(s.window) >= time.Second {
		s.window, s.count = now, 0
	}
	s.count++
	if s.count > proto.InputPerSecond {
		return false, ErrRate
	}
	paused = s.pausedLocked(now)
	b, err := s.inj.Bounds(in.Display)
	if err != nil {
		return paused, err
	}
	for _, e := range in.Events {
		release := e.K == proto.InUp || (e.K == proto.InKey && !e.Down)
		if paused && !release {
			continue
		}
		if err := s.one(b, e); err != nil {
			return paused, err
		}
	}
	return paused, nil
}

var errNoGrant = errors.New("view only")

// ErrNoGrant is returned by Apply for a view-only session.
func IsNoGrant(err error) bool { return errors.Is(err, errNoGrant) }

func (s *Session) one(b image.Rectangle, e proto.InputEvent) error {
	switch e.K {
	case proto.InMove:
		x := b.Min.X + int(math.Round(e.X*float64(b.Dx()-1)))
		y := b.Min.Y + int(math.Round(e.Y*float64(b.Dy()-1)))
		if err := s.inj.Move(x, y); err != nil {
			return err
		}
		s.setX, s.setY, s.set, s.moved = x, y, true, time.Now()
	case proto.InDown, proto.InUp:
		down := e.K == proto.InDown
		if !down && !s.buttons[e.B] {
			return nil // nothing to release
		}
		if err := s.inj.Button(e.B, down); err != nil {
			return err
		}
		if down {
			s.buttons[e.B] = true
		} else {
			delete(s.buttons, e.B)
		}
	case proto.InWheel:
		return s.inj.Wheel(e.DX, e.DY)
	case proto.InKey:
		if !e.Down && !s.keysOn[e.Code] {
			return nil
		}
		if err := s.inj.Key(e.Code, e.Down); err != nil {
			return err
		}
		if e.Down {
			s.keysOn[e.Code] = true
		} else {
			delete(s.keysOn, e.Code)
		}
	case proto.InText:
		return s.inj.Text(e.Text)
	}
	return nil
}

// Paused reports whether the presenter's own input holds remote input back.
func (s *Session) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pausedLocked(time.Now())
}

func (s *Session) pausedLocked(now time.Time) bool {
	if s.inj == nil || s.Mode != proto.RemoteFull {
		return false
	}
	// The pointer is not where we put it, and we did not just move it:
	// the presenter's own mouse moved it.
	if x, y, ok := s.inj.Cursor(); ok && s.set && now.Sub(s.moved) > 100*time.Millisecond {
		if abs(x-s.setX) > 3 || abs(y-s.setY) > 3 {
			s.local = now
			s.setX, s.setY = x, y
		}
	}
	if t := s.inj.LocalInput(); t.After(s.local) {
		s.local = t
	}
	return now.Sub(s.local) < PauseFor
}

// Cursor gives the pointer as a share of display d, or -1, -1 when it is
// on another display.
func (s *Session) Cursor(d image.Rectangle) (float64, float64) {
	if s.inj == nil {
		return -1, -1
	}
	x, y, ok := s.inj.Cursor()
	if !ok || !(image.Point{x, y}).In(d) || d.Dx() < 2 || d.Dy() < 2 {
		return -1, -1
	}
	return float64(x-d.Min.X) / float64(d.Dx()-1), float64(y-d.Min.Y) / float64(d.Dy()-1)
}

// Injector gives the session's input API (nil for view only).
func (s *Session) Injector() Injector { return s.inj }

// End releases every button and key the Controller holds and stops the
// session. It is safe to call more than once.
func (s *Session) End() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	s.ended = true
	s.releaseLocked()
}

// Release lets go of every button and key the Controller holds, e.g. when
// its link drops, so nothing stays pressed while it comes back.
func (s *Session) Release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.releaseLocked()
}

// Ended reports whether End ran.
func (s *Session) Ended() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended
}

func (s *Session) releaseLocked() {
	if s.inj == nil {
		return
	}
	for b := range s.buttons {
		s.inj.Button(b, false)
	}
	for k := range s.keysOn {
		s.inj.Key(k, false)
	}
	s.buttons, s.keysOn = map[int]bool{}, map[string]bool{}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
