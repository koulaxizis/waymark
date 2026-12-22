//go:build !windows

package diag

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func osVersion() string {
	switch runtime.GOOS {
	case "darwin":
		if b, err := exec.Command("sw_vers", "-productVersion").Output(); err == nil {
			return "macOS " + strings.TrimSpace(string(b))
		}
	case "linux":
		if b, err := os.ReadFile("/etc/os-release"); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
					s := strings.Trim(v, `"`)
					if os.Getenv("WAYLAND_DISPLAY") != "" {
						s += ", Wayland (no keystrokes: use the built-in viewer)"
					} else if os.Getenv("DISPLAY") != "" {
						s += ", X11"
					}
					return s
				}
			}
		}
	}
	return "unknown version"
}

func account() acctInfo { r := os.Geteuid() == 0; return acctInfo{admin: r, elevated: r} }

func powerPoint() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	_, err := os.Stat("/Applications/Microsoft PowerPoint.app")
	return err == nil
}

func fontDir() string {
	switch runtime.GOOS {
	case "darwin":
		return fontDirFrom("HOME", "Library/Fonts")
	case "linux":
		return fontDirFrom("HOME", ".local/share/fonts")
	}
	return ""
}

func firewall() []Line { return nil }
