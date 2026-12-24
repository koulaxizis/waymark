package controller_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/agent"
	"github.com/koulaxizis/waymark/app/internal/code"
	"github.com/koulaxizis/waymark/app/internal/controller"
	"github.com/koulaxizis/waymark/app/internal/files"
	"github.com/koulaxizis/waymark/app/internal/pres"
	"github.com/koulaxizis/waymark/app/internal/proto"
)

// TestTwoProcesses pairs an Agent and a Controller that run as two separate
// processes on this computer, with the code the presenter would type: real
// sockets between processes, as on a venue laptop. The test binary starts
// itself again as the Agent (WM_TWOPROC_DIR set).
func TestTwoProcesses(t *testing.T) {
	if dir := os.Getenv("WM_TWOPROC_DIR"); dir != "" {
		twoProcAgent(t, dir)
		return
	}
	cui := &ctrlUI{}
	c, err := controller.New("Χειριστής", proto.RoleOperator, cui)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	cs := c.Codes()
	if len(cs) == 0 {
		t.Skip("no network interface")
	}
	// The 12-character code, the one the presenter types; the 16-character
	// one only where the short form cannot be made.
	typed := cs[0].Short
	if typed == "" {
		typed = cs[0].Long
	}
	if _, err := code.ParsePairCode(typed); err != nil {
		t.Fatalf("code %q: %v", typed, err)
	}
	t.Logf("code %s on %s (%s)", typed, cs[0].Iface, cs[0].Kind)

	dir := t.TempDir()
	folder := filepath.Join(dir, "agent")
	cmd := exec.Command(os.Args[0], "-test.run=^TestTwoProcesses$", "-test.v", "-test.count=1")
	cmd.Env = append(os.Environ(), "WM_TWOPROC_DIR="+dir, "WM_TWOPROC_CODE="+typed)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := filepath.Join(dir, "stop")
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer func() {
		os.WriteFile(stop, nil, 0o644)
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			cmd.Process.Kill()
			<-done
		}
		if t.Failed() {
			t.Logf("agent process:\n%s", out.String())
		}
	}()

	var id string
	for deadline := time.Now().Add(30 * time.Second); id == "" && time.Now().Before(deadline); {
		for _, ai := range c.Agents() {
			if ai.Online {
				id = ai.ID
			}
		}
		select {
		case err := <-done:
			done <- err
			t.Fatalf("the agent process ended early: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
	}
	if id == "" {
		t.Fatal("the agent process never showed up")
	}
	// The confirmation number is the same on both sides.
	var sas []byte
	for i := 0; i < 100 && len(sas) == 0; i++ {
		sas, _ = os.ReadFile(filepath.Join(dir, "sas.txt"))
		time.Sleep(50 * time.Millisecond)
	}
	cui.mu.Lock()
	mine := cui.sas
	cui.mu.Unlock()
	if mine == "" || mine != string(sas) {
		t.Fatalf("confirmation numbers differ: controller %q, agent %q", mine, sas)
	}

	// A file goes across and arrives whole.
	src := filepath.Join(t.TempDir(), "Ομιλία.pdf")
	body := bytes.Repeat([]byte("Waymark two-process test.\n"), 8000)
	os.WriteFile(src, body, 0o644)
	final, err := c.Upload(id, src, "Ομιλία.pdf")
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(folder, final)); !bytes.Equal(got, body) {
		t.Fatal("the file in the agent's folder differs")
	}
	// One slide command.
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
	if st.Slide != 2 || st.Slides != 5 || st.Status != proto.StatusShowing {
		t.Fatalf("state after Next: %+v", st)
	}

	os.WriteFile(stop, nil, 0o644)
	select {
	case err := <-done:
		if err != nil || !strings.Contains(out.String(), "PASS") {
			t.Fatalf("the agent process failed: %v\n%s", err, out.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the agent process did not stop")
	}
	done <- nil
}

// twoProcAgent is the Agent side of TestTwoProcesses, in its own process.
func twoProcAgent(t *testing.T, dir string) {
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "xdg"))
	store, err := files.New(filepath.Join(dir, "agent"))
	if err != nil {
		t.Fatal(err)
	}
	fd := &fakeDriver{n: 5, state: proto.StatusOpen}
	pm := pres.NewManager(pres.Opener{Name: "fake", Exts: []string{".pdf"}, Open: func(string) (pres.Driver, error) { return fd, nil }})
	aui := &agentUI{}
	a := agent.New("Αίθουσα Β", "test", store, pm, aui)
	defer a.Close()
	if err := a.Connect(os.Getenv("WM_TWOPROC_CODE")); err != nil {
		t.Fatalf("connect: %v", err)
	}
	aui.mu.Lock()
	sas := aui.sas
	aui.mu.Unlock()
	if err := os.WriteFile(filepath.Join(dir, "sas.txt"), []byte(sas), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("agent paired, confirmation %s", sas)
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "stop")); err == nil {
			return
		}
	}
	t.Fatal("never told to stop")
}
