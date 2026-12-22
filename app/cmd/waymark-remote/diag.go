package main

import (
	"github.com/koulaxizis/waymark/app/internal/btlink"
	"github.com/koulaxizis/waymark/app/internal/diag"
	"github.com/koulaxizis/waymark/app/internal/pres"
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
