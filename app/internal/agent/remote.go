package agent

import (
	"encoding/json"
	"errors"
	"image"
	"runtime"
	"time"

	"github.com/koulaxizis/waymark/app/internal/netif"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/remote"
)

// RemoteUI is what a window adds for full control (0.3). An Agent whose UI
// does not have it answers remote.ask with UNSUPPORTED.
type RemoteUI interface {
	// AskRemote asks the presenter, on top of every window, whether name
	// may have full control: proto.RemoteFull, proto.RemoteView, or ""
	// for no. It returns "" after proto.RemoteAskWait seconds.
	AskRemote(name string, role proto.Role) string
	// RemoteChanged shows or hides the always-on-top notice with its Stop
	// button and the Ctrl+Alt+Q key; nil hides it.
	RemoteChanged(r *proto.Remote)
}

// FrameGap is the least time between two live pictures: 25 a second.
const FrameGap = 40 * time.Millisecond

// AskAgain is how long a Controller waits after a No (or no answer) before
// it may ask again, so the presenter is not asked over and over.
var AskAgain = 15 * time.Second

// SetGrab sets how the Agent takes the live picture of full control.
func (a *Agent) SetGrab(f func(display int) (image.Image, int, error)) {
	a.mu.Lock()
	a.grab = f
	a.mu.Unlock()
}

// SetInjector replaces the system's input API (tests).
func (a *Agent) SetInjector(f func() (remote.Injector, error)) {
	a.mu.Lock()
	a.newInj = f
	a.mu.Unlock()
}

// AllowRemote turns requests for full control on or off. Off ends the
// session running now.
func (a *Agent) AllowRemote(on bool) {
	a.mu.Lock()
	a.remoteOn = on
	a.mu.Unlock()
	if !on {
		a.EndRemote(proto.RemoteEndOff)
	}
	a.changed()
}

// RemoteAllowed reports the switch.
func (a *Agent) RemoteAllowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.remoteOn
}

// EndRemote ends full control, for the presenter's Stop button and
// Ctrl+Alt+Q (why = proto.RemoteEndPresenter) and every other end.
func (a *Agent) EndRemote(why string) {
	a.mu.Lock()
	s := a.session
	a.session = nil
	var c Link
	if s != nil {
		if p := a.peers[s.PeerID]; p != nil {
			c = p.conn
		}
	}
	a.mu.Unlock()
	if s == nil {
		return
	}
	s.End()
	if inj := s.Injector(); inj != nil {
		inj.Close()
	}
	a.ui.Log("full control by %s ended after %s (%s)", s.Name, time.Since(s.Since).Round(time.Second), why)
	if ru, ok := a.ui.(RemoteUI); ok {
		ru.RemoteChanged(nil)
	}
	if c != nil {
		ev := proto.Event{Kind: "remote.ended", Why: why}
		c.Send(proto.Msg{V: proto.Version, T: proto.TEvent, Data: mustJSON(ev)})
	}
	a.changed()
}

// endRemoteOf ends the session when it belongs to peer id.
func (a *Agent) endRemoteOf(id, why string) {
	a.mu.Lock()
	mine := a.session != nil && a.session.PeerID == id
	a.mu.Unlock()
	if mine {
		a.EndRemote(why)
	}
}

func (a *Agent) mySession(p *peer) *remote.Session {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session != nil && a.session.PeerID == p.info.ID && !a.session.Ended() {
		return a.session
	}
	return nil
}

func (a *Agent) remoteAsk(p *peer, c Link, m proto.Msg) *proto.Msg {
	ru, hasUI := a.ui.(RemoteUI)
	a.mu.Lock()
	on, asking, newInj := a.remoteOn, a.asking, a.newInj
	cur := a.session
	a.mu.Unlock()
	switch {
	case !hasUI:
		return fail(m, proto.ErrUnsupported, "this Agent has no full control")
	case !on:
		return fail(m, proto.ErrRemoteOff, "the presenter has not allowed full control on this laptop")
	case cur != nil && cur.PeerID == p.info.ID:
		return ok(m, cur.Remote(p.info))
	case asking:
		return fail(m, proto.ErrBusy, "the presenter is answering another request")
	}
	a.mu.Lock()
	last, said := a.refused[p.info.ID]
	a.mu.Unlock()
	if said && time.Since(last) < AskAgain {
		return fail(m, proto.ErrDenied, "the presenter said no a moment ago; wait before asking again")
	}
	if cur != nil {
		a.EndRemote(proto.RemoteEndTaken)
	}
	a.mu.Lock()
	a.asking = true
	a.mu.Unlock()
	go func() {
		defer func() {
			a.mu.Lock()
			a.asking = false
			a.mu.Unlock()
		}()
		a.ui.Log("%s asks for full control", p.info.Name)
		mode := ru.AskRemote(p.info.Name, p.info.Role)
		if mode != proto.RemoteFull && mode != proto.RemoteView {
			a.ui.Log("full control for %s refused", p.info.Name)
			a.mu.Lock()
			a.refused[p.info.ID] = time.Now()
			a.mu.Unlock()
			c.Send(fail(m, proto.ErrDenied, "the presenter said no"))
			return
		}
		var inj remote.Injector
		limit := ""
		// The pointer is drawn from the injector in view mode too, except
		// on macOS, where it would ask for Accessibility for nothing.
		if newInj != nil && (mode == proto.RemoteFull || runtime.GOOS != "darwin") {
			var err error
			if inj, err = newInj(); err != nil {
				inj = nil
				if mode == proto.RemoteFull {
					mode, limit = proto.RemoteView, proto.ErrUnsupported
					if errors.Is(err, remote.ErrPermission) {
						limit = proto.ErrPermission
					}
				}
			}
		} else if mode == proto.RemoteFull {
			mode, limit = proto.RemoteView, proto.ErrUnsupported
		}
		s := remote.NewSession(p.info.ID, p.info.Name, mode, inj)
		s.Limit = limit
		a.mu.Lock()
		still := a.holder == p.info.ID && p.conn != nil && a.remoteOn && a.peers[p.info.ID] == p
		if still {
			a.session = s
		}
		a.mu.Unlock()
		if !still {
			if inj != nil {
				inj.Close()
			}
			c.Send(fail(m, proto.ErrNotHolder, "control changed while the presenter answered"))
			return
		}
		if mode == proto.RemoteFull {
			a.ui.Log("%s has full control", p.info.Name)
		} else {
			a.ui.Log("%s sees the screen live (view only)", p.info.Name)
		}
		r := s.Remote(p.info)
		ru.RemoteChanged(r)
		a.changed()
		c.Send(ok(m, r))
	}()
	return nil
}

func (a *Agent) remoteFrame(p *peer, c Link, m proto.Msg) *proto.Msg {
	var args proto.FrameArgs
	if err := json.Unmarshal(m.Args, &args); err != nil {
		return fail(m, proto.ErrBadRequest, err.Error())
	}
	s := a.mySession(p)
	if s == nil {
		return fail(m, proto.ErrNoGrant, "ask for full control first")
	}
	a.mu.Lock()
	grab := a.grab
	path := p.path.Kind
	a.mu.Unlock()
	if grab == nil {
		return fail(m, proto.ErrUnsupported, "this Agent cannot show its screen")
	}
	// One picture at a time for each Controller: more requests wait for
	// nothing and are told to come back, so a flood cannot pile up work.
	a.mu.Lock()
	if a.framing[p.info.ID] {
		a.mu.Unlock()
		return fail(m, proto.ErrBusy, "the last picture is still being made")
	}
	a.framing[p.info.ID] = true
	a.mu.Unlock()
	a.mu.Lock()
	seen, watched := a.shotAt[p.info.ID]
	a.shotAt[p.info.ID] = time.Now()
	a.mu.Unlock()
	if !watched || time.Since(seen) > WatchWindow {
		a.changed()
	}
	go func() {
		defer func() {
			a.mu.Lock()
			delete(a.framing, p.info.ID)
			a.mu.Unlock()
		}()
		a.shooting.Lock()
		defer a.shooting.Unlock()
		a.mu.Lock()
		wait := FrameGap - time.Since(a.frameAt)
		a.mu.Unlock()
		if wait > 0 {
			time.Sleep(wait)
		}
		a.mu.Lock()
		a.frameAt = time.Now()
		a.mu.Unlock()
		img, count, err := grab(args.Display)
		if err != nil {
			c.Send(fail(m, proto.ErrIO, err.Error()))
			return
		}
		s.Enc.Quality = 70
		if path == netif.Relay || path == netif.Cell || path == netif.Bluetooth {
			s.Enc.Quality = 45
		}
		f, err := s.Enc.Next(img, args.Display, count, args.Width, args.Base)
		if err != nil {
			c.Send(fail(m, proto.ErrIO, err.Error()))
			return
		}
		f.Mode = s.Mode
		f.Paused = s.Paused()
		f.CX, f.CY = -1, -1
		if inj := s.Injector(); inj != nil {
			if b, err := inj.Bounds(args.Display); err == nil {
				f.CX, f.CY = s.Cursor(b)
			}
		}
		c.Send(ok(m, f))
	}()
	return nil
}

func (a *Agent) remoteInput(p *peer, m proto.Msg) *proto.Msg {
	var args proto.InputArgs
	if err := json.Unmarshal(m.Args, &args); err != nil {
		return fail(m, proto.ErrBadRequest, err.Error())
	}
	s := a.mySession(p)
	if s == nil {
		return fail(m, proto.ErrNoGrant, "ask for full control first")
	}
	paused, err := s.Apply(args)
	switch {
	case err == nil:
		return ok(m, map[string]bool{"paused": paused})
	case remote.IsNoGrant(err), errors.Is(err, remote.ErrEnded):
		return fail(m, proto.ErrNoGrant, "the presenter allowed the picture only")
	case errors.Is(err, remote.ErrRate):
		return fail(m, proto.ErrBusy, err.Error())
	case errors.Is(err, remote.ErrBlocked):
		return fail(m, proto.ErrPermission, err.Error())
	}
	return fail(m, proto.ErrBadRequest, err.Error())
}

// remoteTick ends a session whose Controller has been gone HolderGrace,
// and lets go of what it held as soon as its link drops.
func (a *Agent) remoteTick() {
	a.mu.Lock()
	s := a.session
	var lost bool
	var since time.Time
	if s != nil {
		p := a.peers[s.PeerID]
		if p == nil {
			lost = true
		} else if p.conn == nil {
			since, lost = a.lostAt[s.PeerID], true
		}
	}
	a.mu.Unlock()
	if s == nil || !lost {
		return
	}
	s.Release()
	if since.IsZero() || time.Since(since) > HolderGrace {
		a.EndRemote(proto.RemoteEndLost)
	}
}

// PairingPrompt wraps the presenter's "accept this connection?" question:
// while someone has full control (mouse and keys), a new pairing is refused
// without asking, because that someone could answer the question on the
// presenter's screen themselves (security review, finding 4; Chris,
// 2026-12-23).
func (a *Agent) PairingPrompt(ask func(sas, peerName string, role proto.Role) (proto.Role, bool)) func(sas, peerName string, role proto.Role) (proto.Role, bool) {
	return func(sas, peerName string, role proto.Role) (proto.Role, bool) {
		if who := a.fullControlBy(); who != "" {
			a.ui.Log("new connection from %s refused: %s has full control; end it first", peerName, who)
			return "", false
		}
		return ask(sas, peerName, role)
	}
}

// fullControlBy names who has mouse and keys now, or "".
func (a *Agent) fullControlBy() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s := a.session; s != nil && !s.Ended() && s.Mode == proto.RemoteFull {
		return s.Name
	}
	return ""
}
