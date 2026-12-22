package diag

import (
	"fmt"
	"runtime"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func osVersion() string {
	maj, min, build := windows.RtlGetNtVersionNumbers()
	return fmt.Sprintf("Windows %d.%d build %d", maj, min, build)
}

func account() acctInfo {
	var a acctInfo
	tok := windows.GetCurrentProcessToken()
	if tok.IsElevated() {
		a.admin, a.elevated = true, true
	} else if sid, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid); err == nil {
		// A member of Administrators runs unelevated under UAC: still an admin account.
		if lt, err := tok.GetLinkedToken(); err == nil {
			if ok, err := lt.IsMember(sid); err == nil && ok {
				a.admin = true
			}
			lt.Close()
		}
	}
	// A Microsoft account leaves its identity under IdentityCRL. Only
	// whether it is there is read, never the name.
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\IdentityCRL\StoredIdentities`, registry.ENUMERATE_SUB_KEYS)
	if err == nil {
		names, _ := k.ReadSubKeyNames(1)
		k.Close()
		if len(names) > 0 {
			a.kind = ", Microsoft account"
		} else {
			a.kind = ", local account"
		}
	} else {
		a.kind = ", local account"
	}
	return a
}

func powerPoint() bool {
	k, err := registry.OpenKey(registry.CLASSES_ROOT, `PowerPoint.Application\CLSID`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

func fontDir() string { return fontDirFrom("LOCALAPPDATA", `Microsoft\Windows\Fonts`) }

const (
	fwDomain  = 1
	fwPrivate = 2
	fwPublic  = 4
)

// firewall reads Windows Defender Firewall through its COM API, which needs
// no admin rights to read.
func firewall() []Line {
	out := make(chan []Line, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		out <- firewallCOM()
	}()
	return <-out
}

func firewallCOM() []Line {
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if oe, ok := err.(*ole.OleError); !ok || oe.Code() != 1 {
			return []Line{{ID: "firewall", Status: Info, Detail: "could not read the firewall"}}
		}
	}
	defer ole.CoUninitialize()
	unk, err := oleutil.CreateObject("HNetCfg.FwPolicy2")
	if err != nil {
		return []Line{{ID: "firewall", Status: Info, Detail: "could not read the firewall"}}
	}
	defer unk.Release()
	p, err := unk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return []Line{{ID: "firewall", Status: Info, Detail: "could not read the firewall"}}
	}
	defer p.Release()
	v, err := oleutil.GetProperty(p, "CurrentProfileTypes")
	if err != nil {
		return []Line{{ID: "firewall", Status: Info, Detail: "could not read the firewall"}}
	}
	cur := int(v.Val)
	var lines []Line
	for _, pr := range []struct {
		bit  int
		name string
	}{{fwDomain, "domain"}, {fwPrivate, "private"}, {fwPublic, "public"}} {
		if cur&pr.bit == 0 {
			continue
		}
		on := boolProp(p, "FirewallEnabled", pr.bit)
		block := boolProp(p, "BlockAllInboundTraffic", pr.bit)
		switch {
		case on && block:
			lines = append(lines, Line{ID: "firewall", Status: Fail, Detail: pr.name + " network: firewall blocks all incoming connections; a Controller here cannot be reached"})
		case on && pr.bit == fwPublic:
			lines = append(lines, Line{ID: "firewall", Status: Warn, Detail: "public network: Windows may ask, or block, at the first connection; on a Controller choose Allow, or mark the network private"})
		case on:
			lines = append(lines, Line{ID: "firewall", Status: OK, Detail: pr.name + " network: firewall on"})
		default:
			lines = append(lines, Line{ID: "firewall", Status: Info, Detail: pr.name + " network: firewall off"})
		}
	}
	if len(lines) == 0 {
		lines = append(lines, Line{ID: "firewall", Status: Info, Detail: "no active firewall profile"})
	}
	return lines
}

func boolProp(p *ole.IDispatch, name string, profile int) bool {
	v, err := oleutil.GetProperty(p, name, profile)
	if err != nil {
		return false
	}
	defer v.Clear()
	b, _ := v.Value().(bool)
	return b
}
