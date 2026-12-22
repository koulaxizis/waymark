package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/koulaxizis/waymark/app/internal/agent"
	"github.com/koulaxizis/waymark/app/internal/btlink"
	"github.com/koulaxizis/waymark/app/internal/files"
	"github.com/koulaxizis/waymark/app/internal/pres"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/rtc"
	"github.com/koulaxizis/waymark/app/internal/samples"
	"github.com/koulaxizis/waymark/app/internal/screen"
)

func (a *App) agentFolder() string {
	if a.cfg.Folder != "" {
		return a.cfg.Folder
	}
	return filepath.Join(exeDir(), "Waymark")
}

// btDoorOnce opens the Bluetooth door once per run.
var btDoorOnce sync.Once

func (a *App) startAgent() error {
	a.mu.Lock()
	folder, name := a.agentFolder(), a.cfg.Name
	a.mu.Unlock()
	store, err := files.New(folder)
	if err != nil {
		// Next to the exe may be read-only (e.g. a USB stick with write lock).
		home, _ := os.UserHomeDir()
		store, err = files.New(filepath.Join(home, "Waymark"))
		if err != nil {
			return err
		}
	}
	v := &viewer{app: a, state: proto.StatusIdle}
	openers := []pres.Opener{v.opener()}
	if runtime.GOOS == "windows" {
		openers = append(openers, pres.PowerPoint())
	}
	openers = append(openers,
		pres.Impress(filepath.Join(store.Root(), ".waymark", "libreoffice")),
		pres.SystemViewer())
	pm := pres.NewManager(openers...)
	ag := agent.New(name, Version, store, pm, &agentUI{app: a})
	ag.SetCapture(screen.Capture)
	ag.SetDisplays(screen.Displays)
	ag.SetBT(rtc.BTAddr)
	btDoorOnce.Do(func() {
		// The Android app's way in when no network and no relay reach this
		// laptop (0.2). No adapter, or Bluetooth off: no door, nothing shown.
		go func() {
			if ln, addr, err := btlink.Listen(); err == nil {
				rtc.OpenBTDoor(ln, addr.String())
				a.logf("Bluetooth open for the phone app at %s", addr)
			}
		}()
	})
	a.mu.Lock()
	ag.AllowScreen(!a.cfg.ScreenOff)
	a.mu.Unlock()
	a.mu.Lock()
	a.agent, a.viewer = ag, v
	a.prompt = make(chan promptAnswer, 1)
	a.mu.Unlock()
	a.logf("Agent ready, folder %s", store.Root())
	return nil
}

// agentUI forwards Agent callbacks to the window.
type agentUI struct{ app *App }

func (u *agentUI) Prompt(sas, peer string, role proto.Role) (proto.Role, bool) {
	a := u.app
	// Drop a stale answer.
	select {
	case <-a.prompt:
	default:
	}
	wr.WindowUnminimise(a.ctx)
	wr.WindowShow(a.ctx)
	a.emit("agent:prompt", map[string]any{"sas": sas, "name": peer, "role": role})
	select {
	case ans := <-a.prompt:
		a.emit("agent:prompt-done", nil)
		return ans.role, ans.ok
	case <-time.After(2 * time.Minute):
		a.emit("agent:prompt-done", nil)
		return "", false
	}
}

func (u *agentUI) State(s proto.State) {
	keepAwake(s.Status == proto.StatusShowing || s.Status == proto.StatusBlack)
	u.app.emit("agent:state", s)
}

func (u *agentUI) Event(e proto.Event) {
	if e.Kind == "pres.showing" {
		u.app.mu.Lock()
		v := u.app.viewer
		u.app.mu.Unlock()
		// Keep the Agent window off the projector while another app shows.
		if v == nil || !v.active() {
			wr.WindowMinimise(u.app.ctx)
		}
	}
	u.app.emit("agent:event", e)
}

func (u *agentUI) Log(format string, args ...any) { u.app.logf(format, args...) }

func (a *App) getAgent() (*agent.Agent, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.agent == nil {
		return nil, errors.New("the Agent is not running")
	}
	return a.agent, nil
}

// AgentConnect pairs with a Controller from the code the presenter typed.
// It returns when the link is up or pairing failed.
func (a *App) AgentConnect(code string) error {
	ag, err := a.getAgent()
	if err != nil {
		return err
	}
	return ag.Connect(code)
}

// AgentAnswer is the presenter's answer to a connection request.
func (a *App) AgentAnswer(accept bool, role proto.Role) {
	select {
	case a.prompt <- promptAnswer{ok: accept, role: role}:
	default:
	}
}

// AgentDisconnectAll closes every connection.
func (a *App) AgentDisconnectAll() {
	if ag, err := a.getAgent(); err == nil {
		ag.DisconnectAll()
	}
}

// AgentAllowScreen turns screen viewing on or off and keeps the choice.
func (a *App) AgentAllowScreen(on bool) {
	a.mu.Lock()
	a.cfg.ScreenOff = !on
	a.save()
	a.mu.Unlock()
	if ag, err := a.getAgent(); err == nil {
		ag.AllowScreen(on)
		if on {
			a.logf("screen viewing allowed")
		} else {
			a.logf("screen viewing turned off")
		}
	}
}

// AgentScreenAllowed reports the switch for the window.
func (a *App) AgentScreenAllowed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.cfg.ScreenOff
}

// AgentDisconnect closes one connection.
func (a *App) AgentDisconnect(id string) {
	if ag, err := a.getAgent(); err == nil {
		ag.Disconnect(id)
	}
}

// AgentState returns the current state.
func (a *App) AgentState() (proto.State, error) {
	ag, err := a.getAgent()
	if err != nil {
		return proto.State{}, err
	}
	return ag.State(), nil
}

// AgentFiles lists the Agent folder.
func (a *App) AgentFiles() ([]proto.Entry, error) {
	ag, err := a.getAgent()
	if err != nil {
		return nil, err
	}
	return ag.Store().List()
}

// AgentChooseFolder lets the presenter pick the folder. Only the Agent can
// change it, never a Controller. It applies at the next start.
func (a *App) AgentChooseFolder() (string, error) {
	d, err := wr.OpenDirectoryDialog(a.ctx, wr.OpenDialogOptions{Title: "Waymark"})
	if err != nil || d == "" {
		return "", err
	}
	a.mu.Lock()
	a.cfg.Folder = d
	err = a.save()
	a.mu.Unlock()
	return d, err
}

// AgentAddSamples puts the two sample presentations in the Agent folder for
// tests (Proposal 16, point 3) and returns how many it wrote. Files with the
// same name are left as they are.
func (a *App) AgentAddSamples() (int, error) {
	ag, err := a.getAgent()
	if err != nil {
		return 0, err
	}
	wrote, err := samples.CopyTo(ag.Store().Root())
	if len(wrote) > 0 {
		a.logf("samples added: %d", len(wrote))
	}
	return len(wrote), err
}

// AgentOpenFolder shows the folder in the file manager.
func (a *App) AgentOpenFolder() {
	ag, err := a.getAgent()
	if err != nil {
		return
	}
	root := ag.Store().Root()
	switch runtime.GOOS {
	case "windows":
		exec.Command("explorer", root).Start()
	case "darwin":
		exec.Command("open", root).Start()
	default:
		exec.Command("xdg-open", root).Start()
	}
}

// viewer is the built-in PDF viewer: pdf.js in this window, full screen on
// the projector. It knows the slide number and can jump and black out.
type viewer struct {
	app *App

	mu     sync.Mutex
	file   string
	slide  int
	slides int
	state  string
	shown  bool

	thumbs map[string]chan []byte // slide pictures the page is drawing, by request id
}

func (v *viewer) opener() pres.Opener {
	return pres.Opener{Name: "viewer", Exts: []string{".pdf"}, Open: v.open}
}

func (v *viewer) path() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.file
}

func (v *viewer) active() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.file != ""
}

func (v *viewer) open(path string) (pres.Driver, error) {
	v.mu.Lock()
	v.file, v.slide, v.slides, v.state, v.shown = path, 1, 0, proto.StatusOpen, false
	v.mu.Unlock()
	v.app.emit("viewer:open", map[string]any{"name": filepath.Base(path), "t": time.Now().UnixNano()})
	return v, nil
}

func (v *viewer) Name() string { return "viewer" }

func (v *viewer) Start(from int) error {
	v.mu.Lock()
	if from < 1 {
		from = v.slide
		if !v.shown || from < 1 {
			from = 1
		}
	}
	v.shown = true
	v.state = proto.StatusShowing
	v.mu.Unlock()
	moveToProjector("Waymark Remote")
	wr.WindowShow(v.app.ctx)
	wr.WindowUnminimise(v.app.ctx)
	wr.WindowFullscreen(v.app.ctx)
	v.app.emit("viewer:cmd", map[string]any{"cmd": "start", "slide": from})
	return nil
}

func (v *viewer) cmd(c string, arg any) error {
	v.mu.Lock()
	shown := v.shown
	v.mu.Unlock()
	if !shown {
		return pres.Errf(proto.ErrBadRequest, "the slide show is not running; press Start")
	}
	v.app.emit("viewer:cmd", map[string]any{"cmd": c, "slide": arg})
	return nil
}

func (v *viewer) Next() error { return v.cmd("next", nil) }
func (v *viewer) Prev() error { return v.cmd("prev", nil) }
func (v *viewer) Goto(n int) error {
	v.mu.Lock()
	total := v.slides
	v.mu.Unlock()
	if total > 0 && n > total {
		return pres.Errf(proto.ErrBadRequest, "the presentation has fewer slides")
	}
	return v.cmd("goto", n)
}

func (v *viewer) Black(on bool) error {
	if err := v.cmd("black", on); err != nil {
		return err
	}
	v.mu.Lock()
	if on {
		v.state = proto.StatusBlack
	} else {
		v.state = proto.StatusShowing
	}
	v.mu.Unlock()
	return nil
}

func (v *viewer) End() error {
	v.mu.Lock()
	v.shown = false
	v.state = proto.StatusOpen
	v.mu.Unlock()
	wr.WindowUnfullscreen(v.app.ctx)
	v.app.emit("viewer:cmd", map[string]any{"cmd": "end"})
	return nil
}

func (v *viewer) Close() error {
	v.mu.Lock()
	wasShown := v.shown
	v.file, v.shown, v.state, v.slide, v.slides = "", false, proto.StatusIdle, 0, 0
	v.mu.Unlock()
	if wasShown {
		wr.WindowUnfullscreen(v.app.ctx)
	}
	v.app.emit("viewer:cmd", map[string]any{"cmd": "close"})
	return nil
}

func (v *viewer) Status() pres.Status {
	v.mu.Lock()
	defer v.mu.Unlock()
	return pres.Status{Slide: v.slide, Slides: v.slides, State: v.state}
}

// ViewerReport is called by the page after each change in the viewer.
func (a *App) ViewerReport(slide, slides int) {
	a.mu.Lock()
	v, ag := a.viewer, a.agent
	a.mu.Unlock()
	if v == nil {
		return
	}
	v.mu.Lock()
	v.slide, v.slides = slide, slides
	v.mu.Unlock()
	if ag != nil {
		ag.Changed() // push n/N to the Controllers now
	}
}

// Preview asks the page to draw page n of the PDF small, for the
// Controller's next-slide picture. A PDF has no speaker notes.
func (v *viewer) Preview(n int) (proto.Preview, error) {
	id := fmt.Sprintf("%d-%d", n, time.Now().UnixNano())
	ch := make(chan []byte, 1)
	v.mu.Lock()
	if v.file == "" {
		v.mu.Unlock()
		return proto.Preview{}, pres.Errf(proto.ErrBadRequest, "no presentation is open")
	}
	if v.thumbs == nil {
		v.thumbs = map[string]chan []byte{}
	}
	v.thumbs[id] = ch
	v.mu.Unlock()
	defer func() {
		v.mu.Lock()
		delete(v.thumbs, id)
		v.mu.Unlock()
	}()
	v.app.emit("viewer:thumb", map[string]any{"id": id, "slide": n, "width": proto.PreviewWidth})
	select {
	case b := <-ch:
		if len(b) == 0 {
			return proto.Preview{}, pres.Errf(proto.ErrIO, "the viewer could not draw the slide")
		}
		return proto.Preview{Image: b, Mime: "image/jpeg"}, nil
	case <-time.After(10 * time.Second):
		return proto.Preview{}, pres.Errf(proto.ErrIO, "the viewer did not draw the slide in time")
	}
}

// ViewerThumb is the page handing back a slide it drew for Preview, as a
// JPEG data URL ("" when it could not).
func (a *App) ViewerThumb(id, dataURL string) {
	a.mu.Lock()
	v := a.viewer
	a.mu.Unlock()
	if v == nil {
		return
	}
	var b []byte
	if i := strings.Index(dataURL, ";base64,"); i > 0 && strings.HasPrefix(dataURL, "data:image/jpeg") {
		b, _ = base64.StdEncoding.DecodeString(dataURL[i+8:])
	}
	v.mu.Lock()
	ch := v.thumbs[id]
	v.mu.Unlock()
	if ch != nil {
		select {
		case ch <- b:
		default:
		}
	}
}

// ViewerLocalEnd is the presenter pressing Esc in the viewer.
func (a *App) ViewerLocalEnd() {
	a.mu.Lock()
	v := a.viewer
	a.mu.Unlock()
	if v != nil {
		v.End()
	}
}
