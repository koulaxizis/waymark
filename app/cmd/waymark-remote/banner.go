package main

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// The full-control notice (0.3, Proposal 19): a small window of its own,
// always on top of every other, even of the built-in viewer in full
// screen. It asks the presenter (Allow, View only, No, with a countdown),
// then stays while the session runs, with a Stop button; Ctrl+Alt+Q stops
// it too. Each system draws it natively (banner_windows.go, banner_linux.go,
// banner_darwin.go); without one the Agent window asks instead.

type bannerWords struct {
	ask, allow, view, no, full, watch, stop, key string
}

func bannerText(lang string) bannerWords {
	w := bannerWordsFor(lang)
	if runtime.GOOS == "darwin" {
		w.key = "Ctrl+Option+Q"
	}
	return w
}

func bannerWordsFor(lang string) bannerWords {
	if lang == "en" {
		return bannerWords{
			ask:   "%s asks for full control of this computer (%d s)",
			allow: "Allow", view: "View only", no: "No",
			full:  "Full control: %s",
			watch: "Live view: %s",
			stop:  "Stop", key: "Ctrl+Alt+Q",
		}
	}
	return bannerWords{
		ask:   "Ο/Η %s ζητά πλήρη έλεγχο αυτού του υπολογιστή (%d δευτ.)",
		allow: "Επιτρέπω", view: "Μόνο εικόνα", no: "Όχι",
		full:  "Πλήρης έλεγχος: %s",
		watch: "Ζωντανή εικόνα: %s",
		stop:  "Διακοπή", key: "Ctrl+Alt+Q",
	}
}

// Choices on the notice.
const (
	choiceAllow = 0
	choiceView  = 1
	choiceNo    = 2
)

// bannerUI is each system's notice window. show replaces what it shows:
// a line of text and buttons, click gets the index of the button pressed;
// compact puts it small in the top right corner, else at the top centre of
// the main display. hotkey turns Ctrl+Alt+Q on or off. All may be called
// from any goroutine.
type bannerUI interface {
	show(text string, buttons []string, compact bool, click func(i int)) error
	setText(text string)
	hide()
	hotkey(on bool, fire func()) error
}

// noticeLabelStyle is the Windows STATIC style of the notice's text:
// centred, cut with an ellipsis, and SS_NOPREFIX so an "&" in a
// Controller's name shows as itself and cannot hide part of the name.
const (
	ssNoPrefix       = 0x0080
	noticeLabelStyle = 0x0200 | 0x4000 | ssNoPrefix // SS_CENTERIMAGE | SS_ENDELLIPSIS | SS_NOPREFIX
)

var errNoBanner = errors.New("no notice window on this system")

// bannerAsk shows the question with a countdown and calls done once.
func bannerAsk(b bannerUI, line func(left int) string, labels [3]string, secs int, done func(int)) error {
	var once sync.Once
	stop := make(chan struct{})
	finish := func(c int) {
		once.Do(func() {
			close(stop)
			b.hide()
			done(c)
		})
	}
	if err := b.show(line(secs), labels[:], false, finish); err != nil {
		return err
	}
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for left := secs - 1; ; left-- {
			select {
			case <-stop:
				return
			case <-t.C:
			}
			if left <= 0 {
				finish(-1)
				return
			}
			b.setText(line(left))
		}
	}()
	return nil
}

// AskRemote asks on the notice, or in the Agent window when the notice
// cannot show.
func (u *agentUI) AskRemote(name string, role proto.Role) string {
	a := u.app
	a.mu.Lock()
	w := bannerText(a.cfg.Lang)
	a.mu.Unlock()
	ans := make(chan int, 1)
	done := func(c int) {
		select {
		case ans <- c:
		default:
		}
	}
	line := func(left int) string { return fmt.Sprintf(w.ask, name, left) }
	err := errNoBanner
	if b := nativeBanner(); b != nil {
		err = bannerAsk(b, line, [3]string{w.allow, w.view, w.no}, proto.RemoteAskWait, done)
	}
	if err != nil {
		// The Agent window asks (AgentRemoteAnswer).
		a.mu.Lock()
		a.remoteAns = done
		a.mu.Unlock()
		a.emit("agent:remote-ask", map[string]any{"name": name, "role": role, "secs": proto.RemoteAskWait})
		defer a.emit("agent:remote-ask-done", nil)
	}
	select {
	case c := <-ans:
		switch c {
		case choiceAllow:
			return proto.RemoteFull
		case choiceView:
			return proto.RemoteView
		}
	case <-time.After(time.Duration(proto.RemoteAskWait+2) * time.Second):
		if b := nativeBanner(); b != nil {
			b.hide()
		}
	}
	return ""
}

// AgentRemoteAnswer is the presenter's answer in the Agent window: "full",
// "view" or "" for no.
func (a *App) AgentRemoteAnswer(mode string) {
	a.mu.Lock()
	done := a.remoteAns
	a.remoteAns = nil
	a.mu.Unlock()
	if done == nil {
		return
	}
	switch mode {
	case proto.RemoteFull:
		done(choiceAllow)
	case proto.RemoteView:
		done(choiceView)
	default:
		done(choiceNo)
	}
}

// RemoteChanged shows the running session on the notice and in the window.
func (u *agentUI) RemoteChanged(r *proto.Remote) {
	a := u.app
	a.mu.Lock()
	a.remote = r
	w := bannerText(a.cfg.Lang)
	a.mu.Unlock()
	a.emit("agent:remote", r)
	b := nativeBanner()
	if b == nil {
		return
	}
	if r == nil {
		b.hotkey(false, nil)
		b.hide()
		return
	}
	a.showBanner(b, r, w)
}

// showBanner draws the running session, small in a corner while a slide
// show is on, so the audience sees as little of it as possible.
func (a *App) showBanner(b bannerUI, r *proto.Remote, w bannerWords) {
	f := w.full
	if r.Mode == proto.RemoteView {
		f = w.watch
	}
	text := fmt.Sprintf(f, r.By.Name)
	a.mu.Lock()
	compact := a.showing
	a.mu.Unlock()
	if !compact {
		text += " · " + w.key
	}
	stop := func() {
		if ag, err := a.getAgent(); err == nil {
			ag.EndRemote(proto.RemoteEndPresenter)
		}
	}
	if err := b.show(text, []string{w.stop}, compact, func(int) { stop() }); err != nil {
		a.logf("full control notice: %v", err)
	}
	if err := b.hotkey(true, stop); err != nil {
		a.logf("Ctrl+Alt+Q is taken by another program: use the Stop button (%v)", err)
	}
}

// remoteShowing makes the notice small while a slide show is on.
func (a *App) remoteShowing(on bool) {
	a.mu.Lock()
	changed := a.showing != on
	a.showing = on
	r := a.remote
	w := bannerText(a.cfg.Lang)
	a.mu.Unlock()
	if !changed || r == nil {
		return
	}
	if b := nativeBanner(); b != nil {
		a.showBanner(b, r, w)
	}
}

// AgentEndRemote is the Stop button in the Agent window.
func (a *App) AgentEndRemote() {
	if ag, err := a.getAgent(); err == nil {
		ag.EndRemote(proto.RemoteEndPresenter)
	}
}

// AgentAllowRemote turns requests for full control on or off and keeps
// the choice. It starts off.
func (a *App) AgentAllowRemote(on bool) {
	a.mu.Lock()
	a.cfg.RemoteOn = on
	a.save()
	a.mu.Unlock()
	if ag, err := a.getAgent(); err == nil {
		ag.AllowRemote(on)
		if on {
			a.logf("requests for full control allowed")
		} else {
			a.logf("full control turned off")
		}
	}
}

// AgentAllowClip turns the shared clipboard of full control on or off and
// keeps the choice. It starts off.
func (a *App) AgentAllowClip(on bool) {
	a.mu.Lock()
	a.cfg.ClipOn = on
	a.save()
	a.mu.Unlock()
	if ag, err := a.getAgent(); err == nil {
		ag.AllowClip(on)
		if on {
			a.logf("shared clipboard allowed during full control")
		} else {
			a.logf("shared clipboard turned off")
		}
	}
}

// AgentClipAllowed reports the clipboard switch for the window.
func (a *App) AgentClipAllowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.ClipOn
}

// AgentRemoteAllowed reports the switch for the window.
func (a *App) AgentRemoteAllowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.RemoteOn
}
