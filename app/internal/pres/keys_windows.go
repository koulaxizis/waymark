package pres

import (
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

var (
	user32                       = windows.NewLazySystemDLL("user32.dll")
	procSendInput                = user32.NewProc("SendInput")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procBringWindowToTop         = user32.NewProc("BringWindowToTop")
	procAttachThreadInput        = user32.NewProc("AttachThreadInput")
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
	shell32                      = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteW            = shell32.NewProc("ShellExecuteW")
)

// keyboardInput is INPUT with a KEYBDINPUT, laid out for 64-bit Windows.
type keyboardInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
	_     [8]byte
}

const (
	inputKeyboard  = 1
	keyEventFKeyUp = 0x0002
	vkMenu         = 0x12
)

var vk = map[Key]uint16{KeyRight: 0x27, KeyLeft: 0x25, KeyB: 0x42, KeyEsc: 0x1B, KeyF5: 0x74, KeySpace: 0x20}

func press(code uint16, up bool) keyboardInput {
	in := keyboardInput{typ: inputKeyboard, vk: code}
	if up {
		in.flags = keyEventFKeyUp
	}
	return in
}

func sendInputs(ins []keyboardInput) error {
	n, _, err := procSendInput.Call(uintptr(len(ins)), uintptr(unsafe.Pointer(&ins[0])), unsafe.Sizeof(ins[0]))
	if int(n) != len(ins) {
		return Errf(proto.ErrPermission, "Windows refused the keystroke: "+err.Error())
	}
	return nil
}

// focus brings the topmost visible window of one of pids to the front.
// found: such a window exists; front: it is now the foreground window.
// Windows only lets a background process do that right after a key event,
// hence the Alt tap; when it still refuses, the input of the foreground
// thread is joined for a moment, as Windows allows.
func focus(pids []int) (found, front bool) {
	want := map[int]bool{}
	for _, p := range pids {
		want[p] = true
	}
	var target uintptr
	cb := syscall.NewCallback(func(h uintptr, _ uintptr) uintptr {
		var p uint32
		procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&p)))
		if want[int(p)] {
			if v, _, _ := procIsWindowVisible.Call(h); v != 0 {
				target = h
				return 0
			}
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	if target == 0 {
		return false, false
	}
	if fg, _, _ := procGetForegroundWindow.Call(); fg == target {
		return true, true
	}
	sendInputs([]keyboardInput{press(vkMenu, false), press(vkMenu, true)})
	procSetForegroundWindow.Call(target)
	time.Sleep(30 * time.Millisecond)
	if fg, _, _ := procGetForegroundWindow.Call(); fg == target {
		return true, true
	}
	fg, _, _ := procGetForegroundWindow.Call()
	fgThread, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
	me, _, _ := procGetCurrentThreadId.Call()
	if fgThread != 0 && fgThread != me {
		procAttachThreadInput.Call(me, fgThread, 1)
		procBringWindowToTop.Call(target)
		procSetForegroundWindow.Call(target)
		procAttachThreadInput.Call(me, fgThread, 0)
		time.Sleep(30 * time.Millisecond)
	}
	fg, _, _ = procGetForegroundWindow.Call()
	return true, fg == target
}

// sendKey presses one key in a window of pids (the program and its
// children), or in the foreground window when pids is nil. It never types
// into another program: with no window of pids it reports the show closed,
// and when Windows keeps the show behind, it says so.
func sendKey(pids []int, k Key) error {
	if len(pids) > 0 {
		found, front := focus(pids)
		if !found {
			return Errf(proto.ErrAppClosed, "the presentation window is gone")
		}
		if !front {
			return Errf(proto.ErrAppBehind, "Windows kept the presentation behind another window")
		}
	}
	c := vk[k]
	return sendInputs([]keyboardInput{press(c, false), press(c, true)})
}

func openDefault(path string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, 1)
	if r <= 32 {
		return syscall.Errno(r)
	}
	return nil
}
