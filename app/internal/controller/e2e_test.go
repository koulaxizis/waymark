package controller_test

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/agent"
	"github.com/koulaxizis/waymark/app/internal/code"
	"github.com/koulaxizis/waymark/app/internal/controller"
	"github.com/koulaxizis/waymark/app/internal/files"
	"github.com/koulaxizis/waymark/app/internal/pair"
	"github.com/koulaxizis/waymark/app/internal/pres"
	"github.com/koulaxizis/waymark/app/internal/proto"
)

// fakeDriver records commands and keeps a slide counter.
type fakeDriver struct {
	mu    sync.Mutex
	slide int
	n     int
	state string
}

func (f *fakeDriver) Name() string { return "fake" }
func (f *fakeDriver) Start(from int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state, f.slide = proto.StatusShowing, max(from, 1)
	return nil
}
func (f *fakeDriver) Next() error {
	f.mu.Lock()
	f.slide = min(f.slide+1, f.n)
	f.mu.Unlock()
	return nil
}
func (f *fakeDriver) Prev() error {
	f.mu.Lock()
	f.slide = max(f.slide-1, 1)
	f.mu.Unlock()
	return nil
}
func (f *fakeDriver) Goto(n int) error { f.mu.Lock(); f.slide = n; f.mu.Unlock(); return nil }
func (f *fakeDriver) Black(on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if on {
		f.state = proto.StatusBlack
	} else {
		f.state = proto.StatusShowing
	}
	return nil
}
func (f *fakeDriver) End() error   { f.mu.Lock(); f.state = proto.StatusOpen; f.mu.Unlock(); return nil }
func (f *fakeDriver) Close() error { return nil }
func (f *fakeDriver) Status() pres.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return pres.Status{Slide: f.slide, Slides: f.n, State: f.state}
}

// Preview draws nothing but numbers the notes, as PowerPoint would give them.
func (f *fakeDriver) Preview(n int) (proto.Preview, error) {
	return proto.Preview{Image: []byte("jpeg"), Mime: "image/jpeg", Notes: fmt.Sprintf("Σημειώσεις %d", n)}, nil
}

type agentUI struct {
	grant proto.Role
	mu    sync.Mutex
	sas   string
	evs   []proto.Event
	// Full control (0.3): the presenter's answer and the notice shown.
	answer string
	asked  int
	remote *proto.Remote
	shown  int
	// The shared clipboard (idea 22) and every log line.
	clip string
	logs []string
}

func (u *agentUI) ReadClipboard() (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.clip, nil
}

func (u *agentUI) WriteClipboard(s string) error {
	u.mu.Lock()
	u.clip = s
	u.mu.Unlock()
	return nil
}

func (u *agentUI) AskRemote(name string, role proto.Role) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.asked++
	return u.answer
}

func (u *agentUI) RemoteChanged(r *proto.Remote) {
	u.mu.Lock()
	u.remote = r
	u.shown++
	u.mu.Unlock()
}

func (u *agentUI) Prompt(sas, name string, role proto.Role) (proto.Role, bool) {
	u.mu.Lock()
	u.sas = sas
	u.mu.Unlock()
	if u.grant != "" {
		return u.grant, true
	}
	return role, true
}
func (u *agentUI) State(proto.State) {}
func (u *agentUI) Event(e proto.Event) {
	u.mu.Lock()
	u.evs = append(u.evs, e)
	u.mu.Unlock()
}
func (u *agentUI) Log(f string, a ...any) {
	u.mu.Lock()
	u.logs = append(u.logs, fmt.Sprintf(f, a...))
	u.mu.Unlock()
	if os.Getenv("WM_LOG") != "" {
		fmt.Printf("agent: "+f+"\n", a...)
	}
}

type ctrlUI struct {
	mu  sync.Mutex
	sas string
}

func (u *ctrlUI) Codes([]pair.Code) {}
func (u *ctrlUI) SAS(sas, _ string) {
	u.mu.Lock()
	u.sas = sas
	u.mu.Unlock()
}
func (u *ctrlUI) Agents([]controller.AgentInfo) {}
func (u *ctrlUI) Event(string, proto.Event)     {}
func (u *ctrlUI) Progress(controller.Progress)  {}
func (u *ctrlUI) Log(f string, a ...any) {
	if os.Getenv("WM_LOG") != "" {
		fmt.Printf("ctrl: "+f+"\n", a...)
	}
}

func loopCode(t *testing.T, c *controller.Controller, port int) string {
	t.Helper()
	// The codes carry LAN addresses; for the test, rebuild the long code for
	// 127.0.0.1 with the same secret by parsing one of them.
	cs := c.Codes()
	if len(cs) == 0 {
		t.Skip("no network interface")
	}
	p, err := code.ParsePairCode(cs[0].Long)
	if err != nil {
		t.Fatal(err)
	}
	return code.PairCode{IP: net.IPv4(127, 0, 0, 1), Port: port, Secret: p.Secret}.Long()
}

// fakeVideo is the built-in player as the Agent sees it.
type fakeVideo struct {
	fakeDriver
	m proto.Media
}

func (v *fakeVideo) Media(a proto.MediaArgs) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	switch a.Act {
	case proto.MediaToggle:
		v.m.Playing = !v.m.Playing
	case proto.MediaSkip:
		v.m.Pos += a.Sec
	case proto.MediaVolume:
		v.m.Vol = a.Vol
	}
	return nil
}

func (v *fakeVideo) Status() pres.Status {
	v.mu.Lock()
	defer v.mu.Unlock()
	m := v.m
	return pres.Status{State: v.state, Kind: proto.KindVideo, Media: &m}
}

// TestPicturesAndVideo opens a folder of pictures and a video, and drives the
// video (Proposal 17).
func TestPicturesAndVideo(t *testing.T) {
	_, c, _, id, _ := setup(t, proto.RoleOperator, "")
	if _, err := c.Call(id, proto.CmdFileMkdir, proto.PathArgs{Path: "Φωτογραφίες"}); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "clip.mp4")
	os.WriteFile(src, []byte("video"), 0o644)
	if _, err := c.Upload(id, src, "clip.mp4"); err != nil {
		t.Fatal(err)
	}
	if err := c.Take(id); err != nil {
		t.Fatal(err)
	}
	state := func() proto.State {
		raw, err := c.Call(id, proto.CmdStateGet, nil)
		if err != nil {
			t.Fatal(err)
		}
		var st proto.State
		json.Unmarshal(raw, &st)
		return st
	}
	// The Controller offers Check on a folder too (found on Windows 22/12).
	raw, err := c.Call(id, proto.CmdFileCheck, proto.CheckArgs{Path: "Φωτογραφίες"})
	var fres proto.Check
	if err != nil || json.Unmarshal(raw, &fres) != nil || len(fres.Items) == 0 {
		t.Fatalf("check a folder: %s %v", raw, err)
	}
	if _, err := c.Call(id, proto.CmdPresOpen, proto.OpenArgs{Path: "Φωτογραφίες"}); err != nil {
		t.Fatalf("open a folder: %v", err)
	}
	if st := state(); st.File != "Φωτογραφίες" || st.Kind != proto.KindSlides {
		t.Fatalf("folder state %+v", st)
	}
	if _, err := c.Call(id, proto.CmdPresMedia, proto.MediaArgs{Act: proto.MediaToggle}); codeOf(err) != proto.ErrUnsupported {
		t.Fatalf("media on pictures: %v", err)
	}
	if _, err := c.Call(id, proto.CmdPresOpen, proto.OpenArgs{Path: "clip.mp4"}); err != nil {
		t.Fatal(err)
	}
	for _, a := range []proto.MediaArgs{{Act: proto.MediaToggle}, {Act: proto.MediaSkip, Sec: 10}, {Act: proto.MediaVolume, Vol: 0.5}} {
		if _, err := c.Call(id, proto.CmdPresMedia, a); err != nil {
			t.Fatalf("%+v: %v", a, err)
		}
	}
	if st := state(); st.Kind != proto.KindVideo || st.Media == nil || !st.Media.Playing || st.Media.Pos != 10 || st.Media.Vol != 0.5 {
		t.Fatalf("video state %+v %+v", st, st.Media)
	}
	if _, err := c.Call(id, proto.CmdPresOpen, proto.OpenArgs{Path: "../etc"}); err == nil {
		t.Fatal("opened a folder outside the Agent folder")
	}
	if err := c.Release(id); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call(id, proto.CmdPresMedia, proto.MediaArgs{Act: proto.MediaToggle}); codeOf(err) != proto.ErrNotHolder {
		t.Fatalf("media without the key: %v", err)
	}
}

func setup(t *testing.T, role proto.Role, grant proto.Role) (*agent.Agent, *controller.Controller, *fakeDriver, string, *agentUI) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	store, err := files.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fd := &fakeDriver{n: 12, state: proto.StatusOpen}
	pm := pres.NewManager(pres.Opener{Name: "fake", Exts: []string{".pdf", ".pptx"}, Open: func(string) (pres.Driver, error) { return fd, nil }},
		pres.Opener{Name: "viewer", Exts: []string{".mp4"}, Dirs: true, Open: func(p string) (pres.Driver, error) {
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				return &fakeDriver{n: 3, state: proto.StatusOpen}, nil
			}
			return &fakeVideo{fakeDriver: fakeDriver{state: proto.StatusOpen}}, nil
		}})
	aui := &agentUI{grant: grant}
	a := agent.New("Αίθουσα Α", "test", store, pm, aui)
	cui := &ctrlUI{}
	c, err := controller.New("Χειριστής", role, cui)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close(); c.Close() })
	port := portOf(t, c)
	if err := a.Connect(loopCode(t, c, port)); err != nil {
		t.Fatal(err)
	}
	var id string
	deadline := time.Now().Add(3 * time.Second)
	for id == "" && time.Now().Before(deadline) {
		for _, ai := range c.Agents() {
			if ai.Online {
				id = ai.ID
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if id == "" {
		t.Fatal("agent never showed up")
	}
	cui.mu.Lock()
	aui.mu.Lock()
	if cui.sas == "" || cui.sas != aui.sas {
		t.Fatalf("SAS differ: %q %q", cui.sas, aui.sas)
	}
	aui.mu.Unlock()
	cui.mu.Unlock()
	return a, c, fd, id, aui
}

func portOf(t *testing.T, c *controller.Controller) int {
	cs := c.Codes()
	if len(cs) == 0 {
		t.Skip("no network interface")
	}
	p, _ := code.ParsePairCode(cs[0].Long)
	return p.Port
}

func codeOf(err error) string {
	var ce *controller.CallError
	if errors.As(err, &ce) {
		return ce.Code
	}
	return ""
}

func TestOperatorFlow(t *testing.T) {
	a, c, fd, id, aui := setup(t, proto.RoleOperator, "")
	// Upload a presentation, 200 KB, several chunks.
	src := filepath.Join(t.TempDir(), "Ομιλία.pptx")
	body := make([]byte, 200000)
	rand.Read(body)
	os.WriteFile(src, body, 0o644)
	final, err := c.Upload(id, src, "Συνεδρία 1/Ομιλία.pptx")
	if err != nil || final != "Συνεδρία 1/Ομιλία.pptx" {
		t.Fatalf("upload %q %v", final, err)
	}
	got, _ := os.ReadFile(filepath.Join(a.Store().Root(), "Συνεδρία 1", "Ομιλία.pptx"))
	if !bytes.Equal(got, body) {
		t.Fatal("uploaded content differs")
	}
	// Presentation commands need the key.
	if _, err := c.Call(id, proto.CmdPresOpen, proto.OpenArgs{Path: final}); codeOf(err) != proto.ErrNotHolder {
		t.Fatalf("open without key: %v", err)
	}
	if err := c.Take(id); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		cmd  string
		args any
	}{
		{proto.CmdPresOpen, proto.OpenArgs{Path: final}},
		{proto.CmdPresStart, nil},
		{proto.CmdPresNext, nil},
		{proto.CmdPresNext, nil},
		{proto.CmdPresPrev, nil},
		{proto.CmdPresGoto, proto.GotoArgs{Slide: 7}},
		{proto.CmdPresBlack, proto.BlackArgs{On: true}},
	} {
		if _, err := c.Call(id, step.cmd, step.args); err != nil {
			t.Fatalf("%s: %v", step.cmd, err)
		}
	}
	raw, err := c.Call(id, proto.CmdStateGet, nil)
	if err != nil {
		t.Fatal(err)
	}
	var st proto.State
	json.Unmarshal(raw, &st)
	if st.Slide != 7 || st.Slides != 12 || st.Status != proto.StatusBlack || st.File != final || st.Holder == nil {
		t.Fatalf("state %+v", st)
	}
	_ = fd
	// The next slide and its notes, while the show runs.
	raw, err = c.Call(id, proto.CmdSlidePreview, proto.SlideArgs{Slide: 8})
	var pv proto.Preview
	json.Unmarshal(raw, &pv)
	if err != nil || pv.Slide != 8 || pv.Notes != "Σημειώσεις 8" || string(pv.Image) != "jpeg" {
		t.Fatalf("preview %+v %v", pv, err)
	}
	if _, err := c.Call(id, proto.CmdSlidePreview, proto.SlideArgs{Slide: 13}); codeOf(err) != proto.ErrBadRequest {
		t.Fatalf("preview past the end: %v", err)
	}
	// The open file cannot be deleted.
	if _, err := c.Call(id, proto.CmdFileDelete, proto.PathArgs{Path: final}); codeOf(err) != proto.ErrInUse {
		t.Fatalf("delete in use: %v", err)
	}
	// Download it back and compare.
	dst := filepath.Join(t.TempDir(), "back.pptx")
	if err := c.Download(id, final, dst); err != nil {
		t.Fatal(err)
	}
	back, _ := os.ReadFile(dst)
	if !bytes.Equal(back, body) {
		t.Fatal("downloaded content differs")
	}
	// Listing shows the open file.
	raw, _ = c.Call(id, proto.CmdFileList, nil)
	var l []proto.Entry
	json.Unmarshal(raw, &l)
	if len(l) != 2 || !l[1].Open {
		t.Fatalf("list %+v", l)
	}
	aui.mu.Lock()
	if len(aui.evs) == 0 || aui.evs[0].Kind != "file.new" {
		t.Fatalf("events %+v", aui.evs)
	}
	aui.mu.Unlock()
}

func TestSecretariatLimits(t *testing.T) {
	_, c, _, id, _ := setup(t, proto.RoleSecretariat, "")
	if err := c.Take(id); codeOf(err) != proto.ErrNotAllowed {
		t.Fatalf("secretariat took control: %v", err)
	}
	if _, err := c.Call(id, proto.CmdPresNext, nil); codeOf(err) != proto.ErrNotAllowed {
		t.Fatalf("secretariat drove slides: %v", err)
	}
	if _, err := c.Call(id, proto.CmdSlidePreview, proto.SlideArgs{Slide: 1}); codeOf(err) != proto.ErrNotAllowed {
		t.Fatalf("secretariat saw slides: %v", err)
	}
	if _, err := c.Call(id, proto.CmdFileMkdir, proto.PathArgs{Path: "Αίθουσα Α/Δευτέρα"}); err != nil {
		t.Fatal(err)
	}
}

func TestAgentLowersRole(t *testing.T) {
	_, c, _, id, _ := setup(t, proto.RoleSupervisor, proto.RoleSecretariat)
	for _, ai := range c.Agents() {
		if ai.ID == id && ai.Role != proto.RoleSecretariat {
			t.Fatalf("role %s", ai.Role)
		}
	}
	if err := c.Take(id); codeOf(err) != proto.ErrNotAllowed {
		t.Fatalf("lowered role took control: %v", err)
	}
}

func TestDisconnectAll(t *testing.T) {
	a, c, _, id, _ := setup(t, proto.RoleOperator, "")
	a.DisconnectAll()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if len(c.Agents()) == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("controller still lists %v", c.Agents())
	_ = id
}

func TestScreen(t *testing.T) {
	a, c, _, id, _ := setup(t, proto.RoleOperator, "")
	if _, err := c.Call(id, proto.CmdScreenShot, proto.ScreenArgs{Width: 800}); codeOf(err) != proto.ErrUnsupported {
		t.Fatalf("no capture: %v", err)
	}
	a.SetCapture(func(display, width int) (proto.Screen, error) {
		return proto.Screen{Image: []byte("jpeg"), Mime: "image/jpeg", W: width, H: width * 9 / 16, Displays: 1}, nil
	})
	raw, err := c.Call(id, proto.CmdScreenShot, proto.ScreenArgs{Width: 800})
	var s proto.Screen
	json.Unmarshal(raw, &s)
	if err != nil || s.W != 800 || string(s.Image) != "jpeg" {
		t.Fatalf("shot %+v %v", s, err)
	}
	// The Agent shows who is watching.
	if st := a.State(); len(st.Watching) != 1 || st.Watching[0].ID != id {
		t.Fatalf("watching %+v", st.Watching)
	}
	// No more than 5 pictures a second.
	if _, err := c.Call(id, proto.CmdScreenShot, nil); codeOf(err) != proto.ErrBusy {
		t.Fatalf("second picture at once: %v", err)
	}
	// The presenter turns it off.
	a.AllowScreen(false)
	time.Sleep(250 * time.Millisecond)
	if _, err := c.Call(id, proto.CmdScreenShot, nil); codeOf(err) != proto.ErrScreenOff {
		t.Fatalf("screen off: %v", err)
	}
	if st := a.State(); len(st.Watching) != 0 {
		t.Fatalf("still watching after off: %+v", st.Watching)
	}
}

func TestSecretariatNoScreen(t *testing.T) {
	_, c, _, id, _ := setup(t, proto.RoleSecretariat, "")
	if _, err := c.Call(id, proto.CmdScreenShot, nil); codeOf(err) != proto.ErrNotAllowed {
		t.Fatalf("secretariat saw the screen: %v", err)
	}
}

func TestNewerVersion(t *testing.T) {
	_, c, _, id, _ := setup(t, proto.RoleOperator, "")
	src := filepath.Join(t.TempDir(), "talk.pptx")
	os.WriteFile(src, []byte("v1"), 0o644)
	first, err := c.Upload(id, src, "talk.pptx")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Take(id); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call(id, proto.CmdPresOpen, proto.OpenArgs{Path: first}); err != nil {
		t.Fatal(err)
	}
	// The secretariat sends a corrected copy under the same name.
	time.Sleep(1100 * time.Millisecond) // a newer modification time
	os.WriteFile(src, []byte("v2"), 0o644)
	second, err := c.Upload(id, src, "talk.pptx")
	if err != nil || second != "talk (2).pptx" {
		t.Fatalf("second %q %v", second, err)
	}
	raw, _ := c.Call(id, proto.CmdStateGet, nil)
	var st proto.State
	json.Unmarshal(raw, &st)
	if st.File != "talk.pptx" || st.FileNewer != "talk (2).pptx" {
		t.Fatalf("state file %q newer %q", st.File, st.FileNewer)
	}
	raw, _ = c.Call(id, proto.CmdFileList, nil)
	var l []proto.Entry
	json.Unmarshal(raw, &l)
	if len(l) != 2 || l[1].Path != "talk.pptx" || l[1].Newer != "talk (2).pptx" || !l[0].Latest {
		t.Fatalf("list %+v", l)
	}
}

// checkPPTX writes a deck whose slide 1 links a video that is not where the
// speaker left it.
func checkPPTX(t *testing.T, p string) {
	t.Helper()
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	ns := "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	for name, body := range map[string]string{
		"ppt/presentation.xml":             `<p:presentation><p:sldIdLst><p:sldId id="256" r:id="rId2"/></p:sldIdLst><p:sldSz cx="12192000" cy="6858000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels":  `<Relationships><Relationship Id="rId2" Type="` + ns + `slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":            `<p:sld><a:latin typeface="Arial"/></p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships><Relationship Id="rId1" Type="` + ns + `video" Target="file:///C:/Users/speaker/clip.mp4" TargetMode="External"/></Relationships>`,
	} {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
}

func TestCheck(t *testing.T) {
	_, c, _, id, _ := setup(t, proto.RoleOperator, "")
	dir := t.TempDir()
	src := filepath.Join(dir, "talk.pptx")
	checkPPTX(t, src)
	os.WriteFile(filepath.Join(dir, "clip.mp4"), []byte("video"), 0o644)
	deck, err := c.Upload(id, src, "talk.pptx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Upload(id, filepath.Join(dir, "clip.mp4"), "clip.mp4"); err != nil {
		t.Fatal(err)
	}
	raw, err := c.Call(id, proto.CmdFileCheck, proto.CheckArgs{Path: deck})
	var res proto.Check
	json.Unmarshal(raw, &res)
	if err != nil || res.Kind != "pptx" || len(res.Items) == 0 {
		t.Fatalf("check %+v %v", res, err)
	}
	video := res.Items[0]
	if video.Code != "VIDEO_MISSING" || video.Fix != proto.FixRelink {
		t.Fatalf("first item %+v", video)
	}
	raw, err = c.Call(id, proto.CmdFileFix, proto.CheckArgs{Path: deck, Item: video.ID})
	res = proto.Check{}
	json.Unmarshal(raw, &res)
	if err != nil || res.Path != "talk (Waymark).pptx" || res.Fixed != "talk (Waymark).pptx" {
		t.Fatalf("fix %+v %v", res, err)
	}
	for _, it := range res.Items {
		if it.Level == proto.CheckBad {
			t.Fatalf("still bad after the fix: %+v", it)
		}
	}
	if _, err := c.Call(id, proto.CmdFileCheck, proto.CheckArgs{Path: "../x.pptx"}); err == nil {
		t.Fatal("checked a file outside the folder")
	}
	// A video is checked too since 0.2.3 (Proposal 17): this one has no
	// video track, so the check says it cannot read it.
	var vres proto.Check
	if raw, err := c.Call(id, proto.CmdFileCheck, proto.CheckArgs{Path: "clip.mp4"}); err != nil {
		t.Fatalf("check a video: %v", err)
	} else if json.Unmarshal(raw, &vres); len(vres.Items) == 0 {
		t.Fatalf("video check: %s", raw)
	}
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
	if _, err := c.Upload(id, filepath.Join(dir, "notes.txt"), "notes.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call(id, proto.CmdFileCheck, proto.CheckArgs{Path: "notes.txt"}); codeOf(err) != proto.ErrFileType {
		t.Fatalf("checked a text file: %v", err)
	}
}

func TestSecretariatCheck(t *testing.T) {
	_, c, _, id, _ := setup(t, proto.RoleSecretariat, "")
	src := filepath.Join(t.TempDir(), "talk.pptx")
	checkPPTX(t, src)
	deck, err := c.Upload(id, src, "talk.pptx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Call(id, proto.CmdFileCheck, proto.CheckArgs{Path: deck}); err != nil {
		t.Fatalf("the secretariat sees the check: %v", err)
	}
	if _, err := c.Call(id, proto.CmdFileFix, proto.CheckArgs{Path: deck, Item: "video:x"}); codeOf(err) != proto.ErrNotAllowed {
		t.Fatalf("the secretariat fixed: %v", err)
	}
}
