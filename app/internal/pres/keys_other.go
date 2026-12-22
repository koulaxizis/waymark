//go:build !windows

package pres

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// sendKey presses one key in the presentation window: on macOS through
// System Events (needs the Accessibility permission once), on Linux X11
// through xdotool. Wayland does not let one app type into another; there
// the built-in PDF viewer is the way.
// pids holds the presentation program and its children; nil sends the key
// to the foreground window.
func sendKey(pids []int, k Key) error {
	if runtime.GOOS == "darwin" {
		return sendKeyMac(pids, k)
	}
	return sendKeyX11(pids, k)
}

var macCodes = map[Key]int{KeyRight: 124, KeyLeft: 123, KeyB: 11, KeyEsc: 53, KeyF5: 96, KeySpace: 49}

func sendKeyMac(pids []int, k Key) error {
	code, ok := macCodes[k]
	if !ok {
		return Errf(proto.ErrUnsupported, "unknown key")
	}
	script := fmt.Sprintf(`tell application "System Events" to key code %d`, code)
	if len(pids) > 0 {
		ids := make([]string, len(pids))
		for i, p := range pids {
			ids[i] = strconv.Itoa(p)
		}
		script = fmt.Sprintf(`tell application "System Events"
set ps to (every process whose unix id is in {%s})
if ps is {} then error "gone"
set frontmost of (item 1 of ps) to true
key code %d
end tell`, strings.Join(ids, ","), code)
	}
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		s := string(out)
		if strings.Contains(s, "gone") {
			return Errf(proto.ErrAppClosed, "the presentation window is gone")
		}
		if strings.Contains(s, "1002") || strings.Contains(s, "-25211") || strings.Contains(s, "-1719") || strings.Contains(s, "not allowed") {
			return Errf(proto.ErrPermission, "allow Waymark Remote in System Settings > Privacy & Security > Accessibility")
		}
		return Errf(proto.ErrIO, strings.TrimSpace(s))
	}
	return nil
}

var x11Keys = map[Key]string{KeyRight: "Right", KeyLeft: "Left", KeyB: "b", KeyEsc: "Escape", KeyF5: "F5", KeySpace: "space"}

func sendKeyX11(pids []int, k Key) error {
	if os.Getenv("DISPLAY") == "" {
		return Errf(proto.ErrUnsupported, "this desktop (Wayland) does not allow keystrokes; use the built-in viewer with a PDF")
	}
	name, ok := x11Keys[k]
	if !ok {
		return Errf(proto.ErrUnsupported, "unknown key")
	}
	xd, err := exec.LookPath("xdotool")
	if err != nil {
		return Errf(proto.ErrUnsupported, "install xdotool for keystrokes, or use the built-in viewer with a PDF")
	}
	args := []string{"key", "--clearmodifiers", name}
	if len(pids) > 0 {
		// The newest visible window of the program: during a show that is
		// the full-screen show, not the editor behind it.
		win := ""
		for _, p := range pids {
			out, _ := exec.Command(xd, "search", "--onlyvisible", "--pid", strconv.Itoa(p)).Output()
			if f := strings.Fields(string(out)); len(f) > 0 {
				win = f[len(f)-1]
			}
		}
		if win == "" {
			return Errf(proto.ErrAppClosed, "the presentation window is gone")
		}
		args = []string{"windowactivate", "--sync", win, "key", "--clearmodifiers", name}
	}
	if out, err := exec.Command(xd, args...).CombinedOutput(); err != nil {
		return Errf(proto.ErrIO, strings.TrimSpace(string(out)))
	}
	return nil
}

func openDefault(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", path).Start()
	}
	return exec.Command("xdg-open", path).Start()
}
