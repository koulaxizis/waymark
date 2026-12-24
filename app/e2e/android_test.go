//go:build browser && emulator

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/agent"
	"github.com/koulaxizis/waymark/app/internal/files"
	"github.com/koulaxizis/waymark/app/internal/pres"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/rtc"
)

// TestAndroidApp drives the Android app (site.waymarked.app) in an emulator
// against a real Agent on this computer: the QR link opens the app, the
// app shows its return code, the Agent takes it, both show the same
// confirmation number, and Next moves the slide. The page in the app's
// WebView is reached over Chrome's DevTools protocol, which a debug APK
// opens. Needs adb with one emulator, and Node 22 or later:
//
//	go test -tags browser,emulator -run TestAndroidApp ./e2e
func TestAndroidApp(t *testing.T) {
	out := os.Getenv("WM_ANDROID_OUT")
	if out == "" {
		out = t.TempDir()
	}
	dir := t.TempDir()
	store, err := files.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "talk.pdf"), []byte("%PDF-1.4 fake"), 0o644)
	drv := &fakeDriver{state: proto.StatusOpen, slide: 1}
	pm := pres.NewManager(pres.Opener{Name: "viewer", Exts: []string{".pdf"}, Open: func(string) (pres.Driver, error) { return drv, nil }})
	u := &ui{t: t}
	ag := agent.New("Emulator test laptop", "0.0.0-test", store, pm, u)
	defer ag.Close()

	inv, err := rtc.NewInvite(ag.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer inv.Close()
	if !strings.Contains(inv.URL, "WM1.") {
		t.Fatalf("QR link without a payload: %s", inv.URL)
	}

	// The QR link, as the camera or a tap on the link would hand it over.
	adb(t, "shell", "pm", "grant", "site.waymarked.app", "android.permission.CAMERA")
	adb(t, "logcat", "-c")
	adb(t, "shell", "am", "start", "-W", "-a", "android.intent.action.VIEW",
		"-n", "site.waymarked.app/.MainActivity", "-d", "'"+inv.URL+"'")
	defer func() {
		shot(t, filepath.Join(out, "D2-app.png"))
		if t.Failed() {
			lc, _ := exec.Command("adb", "logcat", "-d", "-t", "400").CombinedOutput()
			os.WriteFile(filepath.Join(out, "D2-logcat.txt"), lc, 0o644)
		}
	}()

	// The WebView's DevTools socket, named after the app's process.
	var sock string
	re := regexp.MustCompile(`@(webview_devtools_remote_\d+)`)
	for i := 0; i < 60 && sock == ""; i++ {
		pid := strings.TrimSpace(adbOut(t, "shell", "pidof", "site.waymarked.app"))
		if pid != "" {
			for _, m := range re.FindAllStringSubmatch(adbOut(t, "shell", "cat", "/proc/net/unix"), -1) {
				if strings.HasSuffix(m[1], "_"+pid) {
					sock = m[1]
				}
			}
		}
		time.Sleep(time.Second)
	}
	if sock == "" {
		t.Fatal("the app opened no WebView DevTools socket (is this a debug APK?)")
	}
	adb(t, "forward", "tcp:9333", "localabstract:"+sock)
	defer exec.Command("adb", "forward", "--remove", "tcp:9333").Run()

	codeFile := filepath.Join(dir, "code.txt")
	cmd := exec.Command("node", "android.mjs", "http://127.0.0.1:9333", codeFile)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal("node:", err)
	}
	var code string
	for i := 0; i < 600 && code == ""; i++ {
		b, _ := os.ReadFile(codeFile)
		code = strings.TrimSpace(string(b))
		time.Sleep(100 * time.Millisecond)
	}
	if code == "" {
		cmd.Process.Kill()
		cmd.Wait()
		socks, _ := exec.Command("adb", "shell", "grep", "devtools", "/proc/net/unix").CombinedOutput()
		pid, _ := exec.Command("adb", "shell", "pidof", "site.waymarked.app").Output()
		t.Logf("DevTools sockets (app pid %s):\n%s", strings.TrimSpace(string(pid)), socks)
		if r, err := http.Get("http://127.0.0.1:9333/json/version"); err == nil {
			b, _ := io.ReadAll(r.Body)
			r.Body.Close()
			t.Logf("DevTools /json/version: %s", b)
		} else {
			t.Logf("DevTools /json/version: %v", err)
		}
		t.Fatalf("the app showed no return code\n%s\n%s", stdout.String(), stderr.String())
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
	case <-time.After(120 * time.Second):
		cmd.Process.Kill()
		err = <-done
	}
	t.Logf("app page:\n%s", stdout.String())
	if err != nil {
		t.Fatalf("page script: %v\n%s", err, stderr.String())
	}
	var res struct{ SAS, Slide, UA string }
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &res); err != nil {
		t.Fatalf("result: %v", err)
	}
	t.Logf("WebView: %s", res.UA)
	if res.SAS == "" || res.SAS != u.sas {
		t.Errorf("confirmation number: app %q, agent %q", res.SAS, u.sas)
	}
	if res.Slide != "2 / 5" {
		t.Errorf("slide after Next in the app: %q", res.Slide)
	}
	if st := drv.Status(); st.Slide != 2 {
		t.Errorf("slide on the Agent: %d", st.Slide)
	}
	if lc, _ := exec.Command("adb", "logcat", "-d", "-b", "crash").CombinedOutput(); bytes.Contains(lc, []byte("site.waymarked.app")) {
		t.Errorf("the app crashed:\n%s", lc)
	}
}

func adbOut(t *testing.T, args ...string) string {
	t.Helper()
	b, err := exec.Command("adb", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("adb %s: %v\n%s", strings.Join(args, " "), err, b)
	}
	return string(b)
}

func adb(t *testing.T, args ...string) { t.Helper(); adbOut(t, args...) }

func shot(t *testing.T, path string) {
	b, err := exec.Command("adb", "exec-out", "screencap", "-p").Output()
	if err != nil {
		t.Logf("screenshot: %v", err)
		return
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Log(fmt.Sprint("screenshot: ", err))
	}
}
