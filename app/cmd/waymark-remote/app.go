package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/koulaxizis/waymark/app/internal/agent"
	"github.com/koulaxizis/waymark/app/internal/controller"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/relay"
	"github.com/koulaxizis/waymark/app/internal/rtc"
)

// Config is saved next to the exe as waymark-remote.json.
type Config struct {
	Mode        string     `json:"mode"` // "", "agent", "controller"
	Name        string     `json:"name"` // device or operator name
	Role        proto.Role `json:"role"` // controller role
	Lang        string     `json:"lang"` // el, en
	Theme       string     `json:"theme"`
	Folder      string     `json:"folder"`      // Agent folder; "" = Waymark next to the exe
	UpdateCheck bool       `json:"updateCheck"` // look for a new stable version at start
	// UpdateAsked: the user has answered the first-start question about the
	// update check (0.1.2). Until then the app sends nothing to GitHub.
	UpdateAsked bool   `json:"updateAsked"`
	App         string `json:"app"` // preferred application: auto, powerpoint, viewer, ...
	// RelayURL and RelayKey: the relay a Controller offers its Agents for
	// when they share no network (0.1.1). Off when RelayURL is empty.
	RelayURL string `json:"relayUrl"`
	RelayKey string `json:"relayKey"`
	// ScreenOff: the presenter does not let Controllers see this screen (0.2).
	ScreenOff bool `json:"screenOff"`
	// RemoteOn: Controllers may ask for full control (0.3). Off until the
	// presenter turns it on; each request is still answered on the notice.
	RemoteOn bool `json:"remoteOn"`
	// ClipOn: during full control the Controller may also send text to this
	// laptop's clipboard and copy it back (idea 22). Off until turned on.
	ClipOn bool `json:"clipOn"`
}

// App is bound to the frontend: every exported method is callable from JS.
type App struct {
	ctx context.Context

	mu   sync.Mutex
	cfg  Config
	path string

	agent  *agent.Agent
	viewer *viewer
	invite *rtc.Invite
	ctrl   *controller.Controller

	prompt chan promptAnswer

	// Full control (0.3): the answer of a question asked in the window,
	// the session shown on the notice, and whether a slide show is on.
	remoteAns func(int)
	remote    *proto.Remote
	showing   bool
}

type promptAnswer struct {
	ok   bool
	role proto.Role
}

func NewApp() *App {
	a := &App{path: filepath.Join(dataDir(), "waymark-remote.json")}
	a.cfg = Config{Lang: "el", Theme: "dark", App: "auto"}
	if b, err := os.ReadFile(a.path); err == nil {
		json.Unmarshal(b, &a.cfg)
	}
	if a.cfg.Name == "" {
		h, _ := os.Hostname()
		a.cfg.Name = h
	}
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	wr.OnFileDrop(ctx, a.onDrop)
	// The update check sends one request to GitHub (and with it the IP
	// address), so it runs only after the user said yes to it.
	if a.cfg.UpdateAsked && a.cfg.UpdateCheck {
		go a.checkUpdate()
	}
}

// AnswerUpdateQuestion stores the answer to the first-start question
// "Check for new versions?" and, on yes, checks once now.
func (a *App) AnswerUpdateQuestion(yes bool) error {
	a.mu.Lock()
	a.cfg.UpdateAsked, a.cfg.UpdateCheck = true, yes
	err := a.save()
	a.mu.Unlock()
	if yes {
		go a.checkUpdate()
	}
	return err
}

func (a *App) save() error {
	b, _ := json.MarshalIndent(a.cfg, "", "  ")
	// 0600: the file may hold the relay access key. Windows ignores the
	// mode; the Settings text tells the user to keep the folder private.
	if err := os.WriteFile(a.path, b, 0o600); err != nil {
		return err
	}
	return os.Chmod(a.path, 0o600) // also for a file an older version wrote as 0644
}

func (a *App) emit(name string, data any) {
	if a.ctx != nil {
		wr.EventsEmit(a.ctx, name, data)
	}
}

func (a *App) logf(format string, args ...any) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, args...)
	a.emit("log", line)
}

// Info is what the frontend needs at start.
type Info struct {
	Version string `json:"version"`
	OS      string `json:"os"`
	Config  Config `json:"config"`
	Running string `json:"running"` // mode in use this session
}

// GetInfo returns the version, the OS and the saved settings.
func (a *App) GetInfo() Info {
	a.mu.Lock()
	defer a.mu.Unlock()
	run := ""
	if a.agent != nil {
		run = "agent"
	} else if a.ctrl != nil {
		run = "controller"
	}
	return Info{Version: Version, OS: runtime.GOOS, Config: a.cfg, Running: run}
}

// SaveSettings stores language, theme, name, update check and app choice.
func (a *App) SaveSettings(c Config) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Lang, a.cfg.Theme, a.cfg.UpdateCheck = c.Lang, c.Theme, c.UpdateCheck
	a.cfg.UpdateAsked = true // a choice in the settings is an answer too
	if c.App != "" {
		a.cfg.App = c.App
	}
	if n := strings.TrimSpace(c.Name); n != "" {
		a.cfg.Name = n
	}
	a.cfg.RelayURL, a.cfg.RelayKey = strings.TrimSpace(c.RelayURL), strings.TrimSpace(c.RelayKey)
	if a.cfg.RelayURL != "" && relay.CleanURL(a.cfg.RelayURL) == "" {
		return errors.New("the relay address is not a web address")
	}
	if a.ctrl != nil {
		a.ctrl.SetRelay(a.cfg.RelayURL, a.cfg.RelayKey)
	}
	return a.save()
}

// Start runs the chosen mode for this session and remembers it.
func (a *App) Start(mode string, role proto.Role, name string) error {
	a.mu.Lock()
	if a.agent != nil || a.ctrl != nil {
		a.mu.Unlock()
		return errors.New("already running; restart the app to change mode")
	}
	if n := strings.TrimSpace(name); n != "" {
		a.cfg.Name = n
	}
	a.cfg.Mode = mode
	a.mu.Unlock()
	var err error
	switch mode {
	case "agent":
		err = a.startAgent()
	case "controller":
		if !role.Valid() {
			return errors.New("choose a role")
		}
		a.mu.Lock()
		a.cfg.Role = role
		a.mu.Unlock()
		err = a.startController()
	default:
		return errors.New("unknown mode")
	}
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.save()
}

// ResetMode forgets the saved mode so the next start asks again.
func (a *App) ResetMode() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Mode = ""
	return a.save()
}

// OpenURL opens a link in the system browser (release notes, downloads).
func (a *App) OpenURL(u string) {
	if strings.HasPrefix(u, "https://github.com/koulaxizis/waymark/") || strings.HasPrefix(u, "https://waymarked.site/") {
		wr.BrowserOpenURL(a.ctx, u)
	}
}

// serveFile serves what the built-in viewer shows at /viewer/file: the PDF,
// the video, or picture ?i=N of a folder show (Proposal 17).
func (a *App) serveFile(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/viewer/file" {
		http.NotFound(w, r)
		return
	}
	a.mu.Lock()
	v := a.viewer
	a.mu.Unlock()
	if v == nil {
		http.NotFound(w, r)
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("i"))
	p := v.servePath(n)
	if p == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", viewerMime(p))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, p) // answers Range requests: the video can seek
}

// viewerMime is the type of a file the viewer shows. Fixed here so the
// system's own (possibly missing) MIME table does not matter.
func viewerMime(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".pdf":
		return "application/pdf"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	}
	return "application/octet-stream"
}

func (a *App) beforeClose() (prevent bool) {
	a.mu.Lock()
	ag, cfgFolder := a.agent, a.cfg.Folder
	lang := a.cfg.Lang
	a.mu.Unlock()
	if ag == nil {
		return false
	}
	hasProg := ag.HasProgramme()
	if cfgFolder != "" {
		// The presenter's own folder: its files stay, but the programme
		// holds speaker names, so offer to delete it (Proposal 14).
		if hasProg && a.askYes(lang,
			"Να σβηστεί το πρόγραμμα της εκδήλωσης (ονόματα και ώρες ομιλητών) από τον φάκελο του Agent;",
			"Delete the event programme (speaker names and times) from the Agent folder?") {
			ag.ClearProgramme()
		}
		return false
	}
	entries, _ := ag.Store().List()
	if len(entries) == 0 && !hasProg {
		return false
	}
	el, en := "Να σβηστούν τα αρχεία που πήρε το Agent από αυτόν τον υπολογιστή;", "Delete the files the Agent received from this computer?"
	if hasProg {
		el, en = "Να σβηστούν τα αρχεία που πήρε το Agent και το πρόγραμμα της εκδήλωσης από αυτόν τον υπολογιστή;", "Delete the files the Agent received and the event programme from this computer?"
	}
	if a.askYes(lang, el, en) {
		ag.Pres().Close()
		ag.Store().Clear() // the programme lives in the same folder
	}
	return false
}

// askYes asks a yes/no question in the app's language.
func (a *App) askYes(lang, el, en string) bool {
	msg := el
	if lang == "en" {
		msg = en
	}
	ans, err := wr.MessageDialog(a.ctx, wr.MessageDialogOptions{Type: wr.QuestionDialog, Title: "Waymark", Message: msg})
	return err == nil && (ans == "Yes" || ans == "Ναι")
}

func (a *App) shutdown() {
	a.mu.Lock()
	ag, c := a.agent, a.ctrl
	a.mu.Unlock()
	if ag != nil {
		ag.Close()
		a.AgentCloseInvite()
	}
	if c != nil {
		c.Close()
	}
	keepAwake(false)
}
