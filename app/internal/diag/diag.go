// Package diag checks this computer for what Waymark Remote needs and writes
// a short report the user can copy and send (Proposal 16, point 2). It sends
// nothing anywhere, and the report holds no file names, addresses, keys or
// user names: only what kind of thing is there and whether it works.
package diag

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/koulaxizis/waymark/app/internal/files"
	"github.com/koulaxizis/waymark/app/internal/netif"
)

// Statuses. The UI shows each with an icon and a word, never colour alone.
const (
	OK   = "ok"
	Warn = "warn"
	Fail = "fail"
	Info = "info"
)

// Line is one finding.
type Line struct {
	ID     string `json:"id"`     // stable key, also the label in the text report
	Status string `json:"status"` // OK, Warn, Fail, Info
	Detail string `json:"detail"` // short, English, no personal data
}

// Report is the result of Run.
type Report struct {
	When  string `json:"when"` // local time, 24-hour clock
	Lines []Line `json:"lines"`
}

// Input is what the app knows and the checks cannot find out alone.
type Input struct {
	Version   string
	Mode      string // "agent", "controller", ""
	Role      string
	Folder    string // the Agent folder, checked for writing; not printed
	Relay     bool   // a relay address is set
	Update    bool   // the update check is on
	ScreenOff bool   // the presenter turned the screen view off
	RemoteOn  bool   // the presenter allows requests for full control (0.3)
	// Bluetooth reports whether a Bluetooth adapter answers; nil skips it.
	Bluetooth func() error
	// Displays returns the size of each display; nil skips it.
	Displays func() [][2]int
	// Impress reports whether LibreOffice is installed; nil skips it.
	Impress func() bool
}

// Run does every check. It takes a second or two at most.
func Run(in Input) Report {
	r := Report{When: time.Now().Format("2006-01-02 15:04:05 -0700")}
	add := func(id, st, format string, args ...any) {
		r.Lines = append(r.Lines, Line{ID: id, Status: st, Detail: fmt.Sprintf(format, args...)})
	}

	mode := in.Mode
	if mode == "" {
		mode = "not chosen"
	}
	if in.Role != "" && in.Mode == "controller" {
		mode += " (" + in.Role + ")"
	}
	add("app", Info, "Waymark Remote %s, %s", in.Version, mode)
	add("system", Info, "%s %s, %s", runtime.GOOS, runtime.GOARCH, osVersion())

	acct := account()
	switch {
	case acct.admin && !acct.elevated:
		add("account", OK, "administrator account, this app runs without admin rights (UAC)%s", acct.kind)
	case acct.admin:
		add("account", Info, "running as administrator%s", acct.kind)
	default:
		add("account", OK, "standard user, no admin rights%s", acct.kind)
	}

	// Networks: kinds and adapter names only, no addresses.
	ifs := netif.List()
	if len(ifs) == 0 {
		add("network", Fail, "no network is up (cable, Wi-Fi or phone)")
	}
	for _, f := range ifs {
		st, note := OK, ""
		if f.IP.IsLinkLocalUnicast() {
			st, note = Warn, ", no address from the router (169.254)"
		}
		add("network", st, "%s: %s%s", f.Kind, f.Name, note)
	}

	// The Controller listens for its Agents; WebRTC needs UDP.
	if l, err := net.Listen("tcp4", ":0"); err != nil {
		add("listen-tcp", Fail, "cannot open a TCP port: %v", short(err))
	} else {
		l.Close()
		add("listen-tcp", OK, "a TCP port opens")
	}
	if c, err := net.ListenPacket("udp4", ":0"); err != nil {
		add("listen-udp", Fail, "cannot open a UDP port: %v", short(err))
	} else {
		c.Close()
		add("listen-udp", OK, "a UDP port opens")
	}
	for _, f := range firewall() {
		r.Lines = append(r.Lines, f)
	}

	// Presentation programs.
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		if powerPoint() {
			add("powerpoint", OK, "PowerPoint is installed")
		} else {
			add("powerpoint", Warn, "PowerPoint not found: .pptx opens in LibreOffice or the system viewer")
		}
	}
	if in.Impress != nil {
		if in.Impress() {
			add("libreoffice", OK, "LibreOffice is installed")
		} else {
			add("libreoffice", Info, "LibreOffice not found")
		}
	}
	add("pdf-viewer", OK, "built-in PDF viewer")

	if in.Displays != nil {
		d := in.Displays()
		switch len(d) {
		case 0:
			add("displays", Warn, "no display found for the screen view")
		case 1:
			add("displays", Info, "1 display, %dx%d", d[0][0], d[0][1])
		default:
			var s []string
			for _, x := range d {
				s = append(s, fmt.Sprintf("%dx%d", x[0], x[1]))
			}
			add("displays", OK, "%d displays: %s", len(d), strings.Join(s, ", "))
		}
	}

	if in.Mode == "agent" {
		if in.Folder == "" {
			add("folder", Warn, "no Agent folder yet")
		} else if err := writable(in.Folder); err != nil {
			add("folder", Fail, "the Agent folder cannot be written: %v", short(err))
		} else {
			add("folder", OK, "the Agent folder can be written")
		}
		if in.Folder != "" {
			if svc := files.CloudSynced(in.Folder); svc != "" {
				add("folder-cloud", Warn, "the Agent folder is synced by %s: presentations would leave this computer; choose a folder outside it", svc)
			}
		}
		if in.ScreenOff {
			add("screen-view", Info, "the presenter turned the screen view off")
		}
		if in.RemoteOn {
			add("remote", Info, "requests for full control are allowed (asked each time)")
		} else {
			add("remote", Info, "full control is off; the self-test checks whether it would work")
		}
	}
	if d := fontDir(); d != "" {
		if err := writable(d); err != nil {
			add("fonts", Warn, "fonts cannot be installed for this user: %v", short(err))
		} else {
			add("fonts", OK, "fonts can be installed for this user")
		}
	}

	if in.Bluetooth != nil {
		if err := in.Bluetooth(); err != nil {
			add("bluetooth", Info, "no Bluetooth link: %v", short(err))
		} else {
			add("bluetooth", OK, "Bluetooth adapter answers")
		}
	}

	if in.Relay {
		add("relay", Info, "a relay is set")
	} else {
		add("relay", Info, "no relay set")
	}
	if in.Update {
		add("update-check", Info, "update check on")
	} else {
		add("update-check", Info, "update check off")
	}
	return r
}

// Text is the report as plain text, one finding per line.
func (r Report) Text() string {
	var b strings.Builder
	b.WriteString("Waymark Remote diagnostics, " + r.When + "\n")
	for _, l := range r.Lines {
		fmt.Fprintf(&b, "[%s] %s: %s\n", strings.ToUpper(l.Status), l.ID, l.Detail)
	}
	return b.String()
}

// writable creates and removes a small file in dir.
func writable(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".waymark-diag-*")
	if err != nil {
		return err
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}

// short keeps the last part of an error and drops any path in it.
func short(err error) string {
	s := err.Error()
	if pe, ok := err.(*os.PathError); ok {
		s = pe.Op + ": " + pe.Err.Error()
	}
	if i := strings.LastIndex(s, ": "); i >= 0 && len(s)-i < 80 {
		s = s[i+2:]
	}
	return s
}

type acctInfo struct {
	admin    bool   // the account is an administrator
	elevated bool   // this process runs with admin rights
	kind     string // ", Microsoft account" or ", local account" where known
}

func fontDirFrom(env, rel string) string {
	if d := os.Getenv(env); d != "" {
		return filepath.Join(d, rel)
	}
	return ""
}
