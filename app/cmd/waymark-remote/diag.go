package main

import (
	"fmt"
	"runtime"
	"time"

	"github.com/koulaxizis/waymark/app/internal/btlink"
	"github.com/koulaxizis/waymark/app/internal/diag"
	"github.com/koulaxizis/waymark/app/internal/pres"
	"github.com/koulaxizis/waymark/app/internal/remote"
	"github.com/koulaxizis/waymark/app/internal/screen"
)

// DiagResult is the diagnostics for Settings: the findings for the screen and
// the same as text to copy (Proposal 16, point 2). Nothing is sent anywhere.
type DiagResult struct {
	Report diag.Report `json:"report"`
	Text   string      `json:"text"`
}

// RunDiagnostics checks this computer for what Waymark needs.
func (a *App) RunDiagnostics() DiagResult {
	a.mu.Lock()
	in := diag.Input{
		Version:   Version,
		Mode:      a.cfg.Mode,
		Role:      string(a.cfg.Role),
		Relay:     a.cfg.RelayURL != "",
		Update:    a.cfg.UpdateAsked && a.cfg.UpdateCheck,
		ScreenOff: a.cfg.ScreenOff,
		RemoteOn:  a.cfg.RemoteOn,
	}
	if a.cfg.Mode == "agent" {
		in.Folder = a.agentFolder()
	}
	a.mu.Unlock()
	in.Impress = pres.HasImpress
	in.Displays = screen.Displays
	in.Bluetooth = func() error {
		l, _, err := btlink.Listen()
		if err != nil {
			return err
		}
		return l.Close()
	}
	r := diag.Run(in)
	return DiagResult{Report: r, Text: r.Text()}
}

// RunRemoteSelfTest checks full control on this computer (0.3): input API,
// pointer, keys and live picture. It moves the pointer for a moment and
// puts it back. The result is a report like the diagnostics, for copying.
func (a *App) RunRemoteSelfTest() DiagResult {
	r := diag.Report{When: time.Now().Format("2006-01-02 15:04:05 -0700")}
	r.Lines = append(r.Lines, diag.Line{ID: "app", Status: diag.Info, Detail: fmt.Sprintf("Waymark Remote %s, full control self-test, %s %s", Version, runtime.GOOS, runtime.GOARCH)})
	r.Lines = append(r.Lines, remote.SelfTest(remote.NewInjector, screen.Grab)...)
	return DiagResult{Report: r, Text: r.Text()}
}
