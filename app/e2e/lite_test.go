//go:build browser

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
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

	"github.com/koulaxizis/waymark/app/internal/controller"
	"github.com/koulaxizis/waymark/app/internal/netif"
	"github.com/koulaxizis/waymark/app/internal/pair"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/relay"
)

type liteUI struct {
	mu   sync.Mutex
	sas  string
	news []string
	t    *testing.T
}

func (u *liteUI) Codes([]pair.Code) {}
func (u *liteUI) SAS(sas, name string) {
	u.mu.Lock()
	u.sas = sas
	u.mu.Unlock()
}
func (u *liteUI) Agents([]controller.AgentInfo) {}
func (u *liteUI) Event(_ string, ev proto.Event) {
	u.mu.Lock()
	u.news = append(u.news, ev.Kind+" "+ev.Path)
	u.mu.Unlock()
}
func (u *liteUI) Progress(controller.Progress) {}
func (u *liteUI) Log(f string, a ...any)       { u.t.Logf("controller: "+f, a...) }

// testPDF writes a PDF of n empty pages that pdf.js opens.
func testPDF(n int) []byte {
	var b bytes.Buffer
	var offs []int
	obj := func(s string) {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offs), s)
	}
	b.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	kids := make([]string, n)
	for i := range kids {
		kids[i] = fmt.Sprintf("%d 0 R", 3+i)
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n))
	for i := 0; i < n; i++ {
		obj("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 320 180] >>")
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, x)
	return b.Bytes()
}

// TestAgentLite runs remote/lite/ in headless Chromium as an Agent: it pairs
// with a real Controller over a relay by the Lite code, takes a PDF, shows
// it, and moves to a direct WebRTC channel on its own (0.2).
func TestAgentLite(t *testing.T) {
	root, _ := filepath.Abs("../..")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(ln, http.FileServer(http.Dir(root)))
	rsrv := httptest.NewServer(relay.Handler("e2e key"))
	defer rsrv.Close()
	relayURL := "ws" + strings.TrimPrefix(rsrv.URL, "http")

	u := &liteUI{t: t}
	c, err := controller.New("Room A", proto.RoleOperator, u)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetRelay(relayURL, "e2e key")
	code := c.LiteCode()
	if code == "" {
		t.Fatal("no Lite code with a relay set")
	}

	out := t.TempDir()
	stop := filepath.Join(out, "stop")
	cmd := exec.Command("node", "lite.mjs", "http://"+ln.Addr().String()+"/remote/lite/", strings.ToLower(code), relayURL, "e2e key", out)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Skip("node not available:", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	fatal := func(f string, a ...any) {
		os.WriteFile(stop, nil, 0o644)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			cmd.Process.Kill()
		}
		t.Fatalf(f+"\npage:\n%s\n%s", append(a, stdout.String(), stderr.String())...)
	}

	// The page pairs and accepts with the number it shows.
	var id string
	for i := 0; i < 600 && id == ""; i++ {
		for _, a := range c.Agents() {
			if a.Online {
				id = a.ID
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if id == "" {
		fatal("the page did not pair")
	}
	// The page writes its number once it has accepted and has a folder.
	var sasPage []byte
	for i := 0; i < 300 && len(sasPage) == 0; i++ {
		sasPage, _ = os.ReadFile(filepath.Join(out, "sas.txt"))
		if len(sasPage) == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	u.mu.Lock()
	if strings.TrimSpace(string(sasPage)) != u.sas {
		t.Errorf("check number: page %q, Controller %q", sasPage, u.sas)
	}
	u.mu.Unlock()
	if c.LiteCode() == code {
		t.Error("the Lite code was not used up")
	}

	// Files: send a PDF, list it, take it back.
	pdf := testPDF(3)
	local := filepath.Join(out, "talk.pdf")
	os.WriteFile(local, pdf, 0o644)
	final, err := c.Upload(id, local, "talk.pdf")
	if err != nil || final != "talk.pdf" {
		fatal("upload: %q %v", final, err)
	}
	raw, err := c.Call(id, proto.CmdFileList, nil)
	if err != nil || !strings.Contains(string(raw), `"talk.pdf"`) {
		fatal("list: %s %v", raw, err)
	}
	if err := c.Download(id, "talk.pdf", filepath.Join(out, "back", "talk.pdf")); err != nil {
		fatal("download: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(out, "back", "talk.pdf")); !bytes.Equal(got, pdf) {
		t.Error("download did not come back intact")
	}

	// The show.
	if err := c.Take(id); err != nil {
		fatal("take: %v", err)
	}
	for _, step := range []struct {
		cmd  string
		args any
	}{{proto.CmdPresOpen, proto.OpenArgs{Path: "talk.pdf"}}, {proto.CmdPresStart, nil}, {proto.CmdPresNext, nil}} {
		if _, err := c.Call(id, step.cmd, step.args); err != nil {
			fatal("%s: %v", step.cmd, err)
		}
	}
	st := waitState(c, id, func(s *proto.State) bool { return s.Slide == 2 })
	if st == nil || st.Slides != 3 || st.Status != proto.StatusShowing || st.App != "viewer" {
		fatal("state after Next: %+v", st)
	}
	raw, err = c.Call(id, proto.CmdSlidePreview, proto.SlideArgs{Slide: 3})
	var pv proto.Preview
	json.Unmarshal(raw, &pv)
	if err != nil || len(pv.Image) < 100 || pv.Mime != "image/jpeg" {
		t.Errorf("preview: %d bytes %q %v", len(pv.Image), pv.Mime, err)
	}
	if _, err := c.Call(id, proto.CmdScreenShot, nil); err == nil || !strings.Contains(err.Error(), proto.ErrUnsupported) {
		t.Errorf("screen.shot on Lite: %v", err)
	}

	// On one network it moves off the relay by itself.
	direct := false
	for i := 0; i < 400 && !direct; i++ {
		for _, a := range c.Agents() {
			if a.ID == id && a.Online && a.Path != "" && a.Path != netif.Relay {
				direct = true
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !direct {
		fatal("the page stayed on the relay")
	}
	if _, err := c.Call(id, proto.CmdPresNext, nil); err != nil {
		fatal("next over the direct way: %v", err)
	}
	if st := waitState(c, id, func(s *proto.State) bool { return s.Slide == 3 }); st == nil {
		fatal("Next over the direct way did not arrive")
	}

	// Pictures and video (0.3b): a folder of pictures one by one, the
	// laser, then a webm with play and pause from the Controller.
	for i, name := range []string{"pics/10.png", "pics/2.png"} {
		local := filepath.Join(out, fmt.Sprintf("p%d.png", i))
		os.WriteFile(local, onePixel, 0o644)
		if _, err := c.Upload(id, local, name); err != nil {
			fatal("upload %s: %v", name, err)
		}
	}
	// The same picture sent again (as after an answer lost on a link that
	// dropped) finds the one already there: no "2 (2).png".
	if final, err := c.Upload(id, filepath.Join(out, "p1.png"), "pics/2.png"); err != nil || final != "pics/2.png" {
		fatal("upload pics/2.png again: %q %v", final, err)
	}
	for _, step := range []struct {
		cmd  string
		args any
	}{{proto.CmdPresOpen, proto.OpenArgs{Path: "pics"}}, {proto.CmdPresStart, nil}, {proto.CmdPresNext, nil},
		{proto.CmdPresPointer, proto.PointerArgs{X: 0.5, Y: 0.5, On: true}}} {
		if err := callFleeting(c, id, step.cmd, step.args); err != nil {
			fatal("%s: %v", step.cmd, err)
		}
	}
	if st := waitState(c, id, func(s *proto.State) bool { return s.Kind == proto.KindImages && s.Slide == 2 }); st == nil || st.Slides != 2 || st.File != "pics" {
		fatal("pictures: %+v", st)
	}
	clip, err := os.ReadFile("testdata/clip.webm")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(out, "clip.webm"), clip, 0o644)
	if _, err := c.Upload(id, filepath.Join(out, "clip.webm"), "clip.webm"); err != nil {
		fatal("upload clip: %v", err)
	}
	for _, step := range []struct {
		cmd  string
		args any
	}{{proto.CmdPresOpen, proto.OpenArgs{Path: "clip.webm"}}, {proto.CmdPresStart, nil}} {
		if _, err := c.Call(id, step.cmd, step.args); err != nil {
			fatal("%s: %v", step.cmd, err)
		}
	}
	st = waitState(c, id, func(s *proto.State) bool { return s.Kind == proto.KindVideo && s.Media != nil && s.Media.Dur > 1 })
	if st == nil {
		fatal("the video did not load on Lite")
	}
	if _, err := c.Call(id, proto.CmdPresMedia, proto.MediaArgs{Act: "pause"}); err != nil {
		fatal("pause: %v", err)
	}
	if st := waitState(c, id, func(s *proto.State) bool { return s.Media != nil && !s.Media.Playing }); st == nil {
		fatal("the video did not pause")
	}
	if _, err := c.Call(id, proto.CmdProgGet, nil); err != nil {
		t.Errorf("programme on Lite: %v", err)
	}

	os.WriteFile(stop, nil, 0o644)
	select {
	case err = <-done:
	case <-time.After(30 * time.Second):
		cmd.Process.Kill()
		err = <-done
	}
	t.Logf("page:\n%s", stdout.String())
	if err != nil {
		t.Fatalf("page script: %v\n%s", err, stderr.String())
	}
}

// callFleeting is c.Call that sends a pointer move once more when the link
// dropped under it: such commands are never sent again by the Controller
// (proto.Fleeting), and the CI network does drop and restore the Lite's
// direct channel now and then.
func callFleeting(c *controller.Controller, id, cmd string, args any) error {
	_, err := c.Call(id, cmd, args)
	for i := 0; i < 50 && err != nil && proto.Fleeting(cmd) && strings.Contains(err.Error(), "connection dropped"); i++ {
		time.Sleep(100 * time.Millisecond)
		_, err = c.Call(id, cmd, args)
	}
	return err
}

func waitState(c *controller.Controller, id string, f func(*proto.State) bool) *proto.State {
	for i := 0; i < 100; i++ {
		for _, a := range c.Agents() {
			if a.ID == id && a.State != nil && f(a.State) {
				return a.State
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}
