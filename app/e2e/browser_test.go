//go:build browser

// Package e2e runs the browser Controller (remote/ on the site) in headless
// Chromium against a real Agent over flow B. It needs Node and Playwright:
//
//	go test -tags browser ./e2e
package e2e

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/koulaxizis/waymark/app/internal/agent"
	"github.com/koulaxizis/waymark/app/internal/files"
	"github.com/koulaxizis/waymark/app/internal/pres"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/relay"
	"github.com/koulaxizis/waymark/app/internal/remote"
	"github.com/koulaxizis/waymark/app/internal/rtc"
)

type fakeDriver struct {
	mu    sync.Mutex
	slide int
	state string
	laser []proto.PointerArgs // what the laser did (Β3)
}

// Pointer keeps the laser moves.
func (f *fakeDriver) Pointer(a proto.PointerArgs) error {
	f.mu.Lock()
	f.laser = append(f.laser, a)
	f.mu.Unlock()
	return nil
}

func (f *fakeDriver) Name() string { return "viewer" }
func (f *fakeDriver) Start(from int) error {
	f.mu.Lock()
	f.state, f.slide = proto.StatusShowing, max(from, 1)
	f.mu.Unlock()
	return nil
}
func (f *fakeDriver) Next() error {
	f.mu.Lock()
	f.slide = min(f.slide+1, 5)
	f.mu.Unlock()
	return nil
}
func (f *fakeDriver) Prev() error {
	f.mu.Lock()
	f.slide = max(f.slide-1, 1)
	f.mu.Unlock()
	return nil
}
func (f *fakeDriver) Goto(n int) error {
	f.mu.Lock()
	f.slide = n
	f.mu.Unlock()
	return nil
}
func (f *fakeDriver) Black(on bool) error { return nil }
func (f *fakeDriver) End() error          { return nil }
func (f *fakeDriver) Close() error        { return nil }
func (f *fakeDriver) Status() pres.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return pres.Status{Slide: f.slide, Slides: 5, State: f.state}
}

// onePixel is a 1x1 PNG: the e2e checks the page shows what it gets.
var onePixel, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")

// Preview gives each slide the same picture and numbered notes.
func (f *fakeDriver) Preview(n int) (proto.Preview, error) {
	return proto.Preview{Image: onePixel, Mime: "image/png", Notes: fmt.Sprintf("Notes for slide %d", n)}, nil
}

type ui struct {
	t    *testing.T
	mu   sync.Mutex
	sas  string
	clip string // the laptop's clipboard (idea 22)
}

func (u *ui) ReadClipboard() (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.clip, nil
}

func (u *ui) WriteClipboard(s string) error {
	u.mu.Lock()
	u.clip = s
	u.mu.Unlock()
	return nil
}

func (u *ui) Prompt(sas, name string, role proto.Role) (proto.Role, bool) {
	u.mu.Lock()
	u.sas = sas
	u.mu.Unlock()
	u.t.Logf("prompt: %s as %s, SAS %s", name, role, sas)
	return role, true
}
func (u *ui) State(proto.State)                   {}
func (u *ui) AskRemote(string, proto.Role) string { return proto.RemoteFull }
func (u *ui) RemoteChanged(r *proto.Remote)       { u.t.Logf("remote: %+v", r) }

// rec stands in for the system input API and writes down what it is told.
type rec struct {
	mu   sync.Mutex
	log  []string
	x, y int
}

func (r *rec) add(f string, a ...any) {
	r.mu.Lock()
	r.log = append(r.log, fmt.Sprintf(f, a...))
	r.mu.Unlock()
}
func (r *rec) Bounds(int) (image.Rectangle, error) { return image.Rect(0, 0, 1280, 720), nil }
func (r *rec) Move(x, y int) error {
	r.mu.Lock()
	r.x, r.y = x, y
	r.mu.Unlock()
	r.add("move %d %d", x, y)
	return nil
}
func (r *rec) Button(b int, down bool) error { r.add("button %d %v", b, down); return nil }
func (r *rec) Wheel(dx, dy int) error        { r.add("wheel %d %d", dx, dy); return nil }
func (r *rec) Key(code string, down bool) error {
	r.add("key %s %v", code, down)
	return nil
}
func (r *rec) Text(s string) error { r.add("text %s", s); return nil }
func (r *rec) Cursor() (int, int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.x, r.y, true
}
func (r *rec) LocalInput() time.Time { return time.Time{} }
func (r *rec) Probe() error          { return nil }
func (r *rec) Close() error          { return nil }
func (r *rec) all() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.log, "\n")
}

// desk is a 1280×720 "desktop": stripes the live view must draw.
func desk(int) (image.Image, int, error) {
	m := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for y := 0; y < 720; y++ {
		for x := 0; x < 1280; x++ {
			m.Set(x, y, color.RGBA{uint8(x / 5), uint8(y / 3), 120, 255})
		}
	}
	return m, 1, nil
}
func (u *ui) Event(proto.Event)              {}
func (u *ui) Log(format string, args ...any) { u.t.Logf("agent: "+format, args...) }

// resumer adapts rtc.Resume to agent.Resumer, as the app does.
type resumer struct{ r *rtc.Resume }

func (x resumer) Wait(stop <-chan struct{}) (agent.Link, error) {
	l, err := x.r.Wait(stop)
	if err != nil {
		return nil, err
	}
	return l, nil
}
func (x resumer) TryCode(c string) bool    { return x.r.TryCode(c) }
func (x resumer) Port() int                { return x.r.Port() }
func (x resumer) SetRelay(url, key string) { x.r.SetRelay(url, key) }

func TestBrowserController(t *testing.T) {
	root, _ := filepath.Abs("../../remote")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(ln, http.FileServer(http.Dir(root)))
	rtc.PageURL = "http://" + ln.Addr().String() + "/"

	dir := t.TempDir()
	store, err := files.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "talk.pdf"), []byte("%PDF-1.4 fake"), 0o644)
	big := make([]byte, 300<<10+123)
	rand.Read(big)
	os.WriteFile(filepath.Join(dir, "big.bin"), big, 0o644)
	var drv *fakeDriver
	pm := pres.NewManager(pres.Opener{Name: "viewer", Exts: []string{".pdf"}, Open: func(string) (pres.Driver, error) {
		if drv == nil { // the programme opens talk.pdf again: keep where it is
			drv = &fakeDriver{state: proto.StatusOpen, slide: 1}
		}
		return drv, nil
	}})
	u := &ui{t: t}
	ag := agent.New("Test laptop", "0.1.0-test", store, pm, u)
	ag.SetCapture(func(display, width int) (proto.Screen, error) {
		return proto.Screen{Image: onePixel, Mime: "image/png", W: 1280, H: 720, Displays: 1}, nil
	})
	defer ag.Close()
	ag.SetBT(rtc.BTAddr)
	// Full control (0.3): the presenter allows it, the input is recorded.
	in := &rec{}
	ag.SetGrab(desk)
	ag.SetInjector(func() (remote.Injector, error) { return in, nil })
	ag.AllowRemote(true)
	ag.AllowClip(true)
	u.clip = "Από το laptop του ομιλητή"

	inv, err := rtc.NewInvite(ag.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer inv.Close()
	out := t.TempDir()
	codeFile := filepath.Join(out, "code.txt")
	upload := filepath.Join(out, "notes.txt")
	upData := bytes.Repeat([]byte("Waymark upload test line.\n"), 9000) // ~230 KB, several chunks
	os.WriteFile(upload, upData, 0o644)

	// A relay for the last step: the page loses every direct way and comes
	// back over it (0.1.2).
	rsrv := httptest.NewServer(relay.Handler("e2e key"))
	defer rsrv.Close()
	// A Bluetooth door for the very last step: a TCP socket stands in for
	// RFCOMM, and a WebSocket stands in for the Android app's bridge (0.2).
	bproxy := btProxy(t)
	defer bproxy.Close()
	cmd := exec.Command("node", "browser.mjs", inv.URL, codeFile, upload, out)
	cmd.Env = append(os.Environ(), "WM_RELAY_URL="+"ws"+strings.TrimPrefix(rsrv.URL, "http"), "WM_RELAY_KEY=e2e key",
		"WM_BT_PROXY="+"ws"+strings.TrimPrefix(bproxy.URL, "http"))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Skip("node not available:", err)
	}
	var code string
	for i := 0; i < 300 && code == ""; i++ {
		b, _ := os.ReadFile(codeFile)
		code = strings.TrimSpace(string(b))
		time.Sleep(100 * time.Millisecond)
	}
	if code == "" {
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatalf("page showed no return code\n%s\n%s", stdout.String(), stderr.String())
	}
	t.Logf("return code %s", code)
	acc, err := inv.Accept(code, u.Prompt)
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatalf("accept: %v\n%s\n%s", err, stdout.String(), stderr.String())
	}
	ag.Attach(acc.ID, acc.Name, acc.Role, acc.Link, resumer{acc.Resume})

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(150 * time.Second):
		cmd.Process.Kill()
		err = <-done
	}
	t.Logf("page:\n%s", stdout.String())
	if err != nil {
		t.Fatalf("page script: %v\n%s", err, stderr.String())
	}
	var res struct {
		SAS, Slide, Resumed, Relayed, DownloadSHA string
		Notes, RelayNotes, Timer, Screen, Check   string
		Bluetooth, Live, LiveEnd, Msg             string
		Ready, Speaker, TimerMin, Offline         string
		ClipGot                                   string
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &res); err != nil {
		t.Fatalf("result: %v", err)
	}
	if res.SAS != u.sas {
		t.Errorf("SAS: page %q, agent %q", res.SAS, u.sas)
	}
	if res.Slide != "2 / 5" {
		t.Errorf("slide after Next: %q", res.Slide)
	}
	if res.Resumed != "3 / 5" {
		t.Errorf("slide after a reload and Next: %q (the page did not come back)", res.Resumed)
	}
	if res.Notes != "Notes for slide 2" {
		t.Errorf("speaker notes: %q", res.Notes)
	}
	if res.RelayNotes != "Notes for slide 4" {
		t.Errorf("speaker notes over the relay: %q", res.RelayNotes)
	}
	if res.Timer == "" || res.Timer == "20:00" {
		t.Errorf("talk timer did not run: %q", res.Timer)
	}
	if res.Bluetooth != "5 / 5" {
		t.Errorf("over Bluetooth: %q", res.Bluetooth)
	}
	if res.Check != "2" { // size, fonts: the fake PDF has no pages to count
		t.Errorf("presentation check: %q items fine", res.Check)
	}
	if res.Screen != "1280×720" {
		t.Errorf("screen view: %q", res.Screen)
	}
	if !strings.Contains(res.Live, "×") {
		t.Errorf("live view: %q", res.Live)
	}
	// The shared clipboard went both ways.
	u.mu.Lock()
	clip := u.clip
	u.mu.Unlock()
	if clip != "Πρόχειρο του χειριστή\nδεύτερη γραμμή" {
		t.Errorf("clipboard on the laptop: %q", clip)
	}
	if res.ClipGot != "Από το laptop του ομιλητή" {
		t.Errorf("clipboard copied from the laptop: %q", res.ClipGot)
	}
	if res.LiveEnd == "" {
		t.Errorf("full control did not end on the page")
	}
	if res.Ready != "ok,missing" && res.Ready != "warn,missing" {
		t.Errorf("readiness: %q", res.Ready)
	}
	if !strings.Contains(res.Speaker, "Μαρία Π.") || !strings.Contains(res.Speaker, "Άνοιγμα; καλωσόρισμα") || res.TimerMin != "15" {
		t.Errorf("next speaker: %q, timer %q", res.Speaker, res.TimerMin)
	}
	if res.Offline == "" {
		t.Errorf("the page did not load without the network")
	}
	if res.Msg != "Ο επόμενος ομιλητής είναι έτοιμος" {
		t.Errorf("message: %q", res.Msg)
	}
	// The laser went on, moved left to right and went off.
	drv.mu.Lock()
	laser := append([]proto.PointerArgs(nil), drv.laser...)
	drv.mu.Unlock()
	t.Logf("laser: %+v", laser)
	if len(laser) < 2 || !laser[0].On || laser[0].X > 0.4 || laser[len(laser)-1].On {
		t.Errorf("laser moves: %+v", laser)
	} else {
		far := 0.0
		for _, l := range laser {
			if l.On {
				far = max(far, l.X)
			}
		}
		if far < laser[0].X+0.2 {
			t.Errorf("the laser did not move right: %+v", laser)
		}
	}
	got := in.all()
	t.Logf("input:\n%s", got)
	// Typed text arrives in one batch or one letter at a time, as the link
	// allows: join it.
	var typed strings.Builder
	for _, l := range strings.Split(got, "\n") {
		if t, ok := strings.CutPrefix(l, "text "); ok {
			typed.WriteString(t)
		}
	}
	if !strings.Contains(typed.String(), "Hi 1!") || !strings.Contains(typed.String(), "Γειά σου") {
		t.Errorf("typed text: %q", typed.String())
	}
	for _, want := range []string{"button 0 true", "button 0 false", "key ControlLeft true", "key KeyC true", "key KeyC false", "key ControlLeft false", "button 2 true"} {
		if !strings.Contains(got, want) {
			t.Errorf("the Agent never got %q", want)
		}
	}
	// The centre of the picture is the centre of the screen.
	if !strings.Contains(got, "move 640 360") || !strings.Contains(got, "move 320 180") {
		t.Errorf("the clicks did not land where the picture showed them")
	}
	if res.Relayed != "4 / 5" {
		t.Errorf("slide over the relay: %q (the page did not come back over it)", res.Relayed)
	}
	gotUp, err := os.ReadFile(filepath.Join(dir, "notes.txt"))
	if err != nil || !bytes.Equal(gotUp, upData) {
		t.Errorf("upload did not arrive intact (%v, %d bytes)", err, len(gotUp))
	}
	dl, err := os.ReadFile(filepath.Join(out, "big.bin"))
	if err != nil || !bytes.Equal(dl, big) {
		t.Errorf("download did not arrive intact (%v, %d bytes)", err, len(dl))
	}
}

// btProxy opens the Agent's Bluetooth door on a TCP socket and serves a
// WebSocket that carries one stream to it: each binary message one framed
// message, as the Android app's BtLink does over RFCOMM.
func btProxy(t *testing.T) *httptest.Server {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	door := rtc.OpenBTDoor(ln, "AA:BB:CC:DD:EE:FF/5")
	t.Cleanup(func() { door.Close() })
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("addr") != "AA:BB:CC:DD:EE:FF/5" {
			http.Error(w, "wrong address", http.StatusBadRequest)
			return
		}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			ws.Close()
			return
		}
		go func() {
			defer c.Close()
			for {
				_, b, err := ws.ReadMessage()
				if err != nil {
					return
				}
				h := make([]byte, 4)
				binary.BigEndian.PutUint32(h, uint32(len(b)))
				if _, err := c.Write(append(h, b...)); err != nil {
					return
				}
			}
		}()
		defer ws.Close()
		for {
			h := make([]byte, 4)
			if _, err := io.ReadFull(c, h); err != nil {
				return
			}
			b := make([]byte, binary.BigEndian.Uint32(h))
			if _, err := io.ReadFull(c, b); err != nil {
				return
			}
			if ws.WriteMessage(websocket.BinaryMessage, b) != nil {
				return
			}
		}
	}))
}
