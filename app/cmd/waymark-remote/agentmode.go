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
		pres.SystemViewer(),
		pres.SystemVideo())
	pm := pres.NewManager(openers...)
	ag := agent.New(name, Version, store, pm, &agentUI{app: a})
	ag.SetCapture(screen.Capture)
	ag.SetGrab(screen.Grab)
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
	ag.AllowRemote(a.cfg.RemoteOn)
	ag.AllowClip(a.cfg.ClipOn)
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
	u.app.remoteShowing(s.Status == proto.StatusShowing || s.Status == proto.StatusBlack)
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

// ReadClipboard and WriteClipboard are the shared clipboard of full control
// (idea 22): text only, through the window's own clipboard.
func (u *agentUI) ReadClipboard() (string, error) { return wr.ClipboardGetText(u.app.ctx) }

func (u *agentUI) WriteClipboard(text string) error { return wr.ClipboardSetText(u.app.ctx, text) }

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

// AgentFolderCloud names the cloud service that syncs the Agent folder, or
// "": the Agent screen then asks the presenter to choose another folder.
func (a *App) AgentFolderCloud() string {
	ag, err := a.getAgent()
	if err != nil {
		return ""
	}
	return files.CloudSynced(ag.Store().Root())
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

// viewer is the built-in viewer in this window, full screen on the
// projector: a PDF (pdf.js), the pictures of a folder one by one, or a video
// (Proposal 17). It knows the slide number and can jump and black out.
type viewer struct {
	app *App

	mu     sync.Mutex
	file   string
	kind   string   // proto.KindSlides, KindImages, KindVideo
	images []string // the pictures of a folder show, in order
	slide  int
	slides int
	state  string
	shown  bool
	media  proto.Media

	thumbs map[string]chan []byte // slide pictures the page is drawing, by request id
}

func (v *viewer) opener() pres.Opener {
	exts := []string{".pdf"}
	for e := range proto.ImageExt {
		exts = append(exts, e)
	}
	for e := range proto.BuiltinVideoExt {
		exts = append(exts, e)
	}
	return pres.Opener{Name: "viewer", Exts: exts, Dirs: true, Open: v.open}
}

func (v *viewer) path() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.file
}

// servePath is the file the page asks for: picture n of a folder show, or
// the open file.
func (v *viewer) servePath(n int) string {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.kind == proto.KindImages {
		if n < 1 || n > len(v.images) {
			return ""
		}
		return v.images[n-1]
	}
	return v.file
}

func (v *viewer) active() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.file != ""
}

func (v *viewer) open(path string) (pres.Driver, error) {
	kind, slide := proto.KindSlides, 1
	var images []string
	st, err := os.Stat(path)
	if err != nil {
		return nil, pres.Errf(proto.ErrNotFound, "the file is gone")
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case st.IsDir() || proto.ImageExt[ext]:
		// A folder shows its pictures; a picture shows its folder's,
		// from that one.
		dir, first := path, ""
		if !st.IsDir() {
			dir, first = filepath.Dir(path), filepath.Base(path)
		}
		names, err := pres.ImageSet(dir)
		if err != nil {
			return nil, pres.Errf(proto.ErrIO, "the folder cannot be read")
		}
		if len(names) == 0 {
			return nil, pres.Errf(proto.ErrFileType, "there are no pictures (.jpg .png .webp .gif) in this folder")
		}
		for i, n := range names {
			images = append(images, filepath.Join(dir, n))
			if n == first {
				slide = i + 1
			}
		}
		kind = proto.KindImages
	case proto.BuiltinVideoExt[ext]:
		kind = proto.KindVideo
	}
	src := ""
	if kind == proto.KindVideo {
		if src, err = media.serve(path); err != nil {
			return nil, pres.Errf(proto.ErrIO, "the video cannot be served to the player: "+err.Error())
		}
	} else {
		media.stop()
	}
	v.mu.Lock()
	v.file, v.kind, v.images = path, kind, images
	v.slide, v.slides, v.state, v.shown = slide, len(images), proto.StatusOpen, false
	v.media = proto.Media{Vol: 1, Full: true}
	v.mu.Unlock()
	v.app.emit("viewer:open", map[string]any{"name": filepath.Base(path), "t": time.Now().UnixNano(),
		"kind": kind, "slides": len(images), "slide": slide, "src": src})
	return v, nil
}

func (v *viewer) Name() string { return "viewer" }

func (v *viewer) Start(from int) error {
	v.mu.Lock()
	if from < 1 {
		from = v.slide
		if !v.shown || from < 1 {
			from = 1
			if v.kind == proto.KindImages && v.slide > 1 && !v.shown {
				from = v.slide // the picture that was opened
			}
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
	total, kind := v.slides, v.kind
	v.mu.Unlock()
	if kind == proto.KindVideo {
		return pres.Errf(proto.ErrUnsupported, "a video has no slides")
	}
	if total > 0 && n > total {
		return pres.Errf(proto.ErrBadRequest, "the presentation has fewer slides")
	}
	return v.cmd("goto", n)
}

// Media plays, pauses, seeks or sets the volume of the video.
func (v *viewer) Media(a proto.MediaArgs) error {
	v.mu.Lock()
	kind, shown := v.kind, v.shown
	v.mu.Unlock()
	if kind != proto.KindVideo {
		return pres.Errf(proto.ErrUnsupported, "what is open is not a video")
	}
	if !shown {
		return pres.Errf(proto.ErrBadRequest, "the video is not showing; press Start")
	}
	v.app.emit("viewer:media", a)
	return nil
}

// Pointer shows the laser dot from the Controller on the slide (Β3).
func (v *viewer) Pointer(a proto.PointerArgs) error {
	v.mu.Lock()
	shown := v.shown
	v.mu.Unlock()
	if !shown {
		return pres.Errf(proto.ErrBadRequest, "the slide show is not running; press Start")
	}
	v.app.emit("viewer:pointer", a)
	return nil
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
	v.media.Playing = false
	v.mu.Unlock()
	wr.WindowUnfullscreen(v.app.ctx)
	v.app.emit("viewer:cmd", map[string]any{"cmd": "end"})
	return nil
}

func (v *viewer) Close() error {
	v.mu.Lock()
	wasShown := v.shown
	v.file, v.kind, v.images = "", "", nil
	v.shown, v.state, v.slide, v.slides = false, proto.StatusIdle, 0, 0
	media.stop()
	v.media = proto.Media{}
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
	st := pres.Status{Slide: v.slide, Slides: v.slides, State: v.state, Kind: v.kind}
	if v.kind == proto.KindVideo {
		st.Slide, st.Slides = 0, 0
		m := v.media
		st.Media = &m
	}
	return st
}

// ViewerMedia is the page reporting where the video is (at most once a
// second while it plays, and at once on play, pause, seek and volume).
func (a *App) ViewerMedia(pos, dur float64, playing bool, vol float64, muted bool) {
	a.mu.Lock()
	v, ag := a.viewer, a.agent
	a.mu.Unlock()
	if v == nil {
		return
	}
	v.mu.Lock()
	if v.kind != proto.KindVideo {
		v.mu.Unlock()
		return
	}
	v.media = proto.Media{Pos: pos, Dur: dur, Playing: playing, Vol: vol, Muted: muted, Full: true}
	v.mu.Unlock()
	if ag != nil {
		ag.Changed()
	}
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

// Preview asks the page to draw page n of the PDF, or picture n of a
// folder show, small, for the Controller's next-slide picture. Neither has
// speaker notes; a video has no slides to preview.
func (v *viewer) Preview(n int) (proto.Preview, error) {
	id := fmt.Sprintf("%d-%d", n, time.Now().UnixNano())
	ch := make(chan []byte, 1)
	v.mu.Lock()
	if v.file == "" {
		v.mu.Unlock()
		return proto.Preview{}, pres.Errf(proto.ErrBadRequest, "no presentation is open")
	}
	if v.kind == proto.KindVideo {
		v.mu.Unlock()
		return proto.Preview{}, pres.Errf(proto.ErrUnsupported, "a video has no slides")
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
