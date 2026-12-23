package main

import (
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The notice on Windows: a plain Win32 tool window, top-most, that never
// takes the focus away from the presentation, with a label and up to three
// buttons. Its own thread runs its message loop.

var (
	bUser32           = windows.NewLazySystemDLL("user32.dll")
	bGdi32            = windows.NewLazySystemDLL("gdi32.dll")
	pRegisterClassExW = bUser32.NewProc("RegisterClassExW")
	pCreateWindowExW  = bUser32.NewProc("CreateWindowExW")
	pDefWindowProcW   = bUser32.NewProc("DefWindowProcW")
	pGetMessageW      = bUser32.NewProc("GetMessageW")
	pTranslateMessage = bUser32.NewProc("TranslateMessage")
	pDispatchMessageW = bUser32.NewProc("DispatchMessageW")
	pPostMessageW     = bUser32.NewProc("PostMessageW")
	pSendMessageW     = bUser32.NewProc("SendMessageW")
	pSetWindowTextW   = bUser32.NewProc("SetWindowTextW")
	pSetWindowPos     = bUser32.NewProc("SetWindowPos")
	pShowWindow       = bUser32.NewProc("ShowWindow")
	pMoveWindow       = bUser32.NewProc("MoveWindow")
	pSystemParamsInfo = bUser32.NewProc("SystemParametersInfoW")
	pGetDpiForWindow  = bUser32.NewProc("GetDpiForWindow")
	pRegisterHotKey   = bUser32.NewProc("RegisterHotKey")
	pUnregisterHotKey = bUser32.NewProc("UnregisterHotKey")
	pLoadCursorW      = bUser32.NewProc("LoadCursorW")
	pCreateSolidBrush = bGdi32.NewProc("CreateSolidBrush")
	pCreateFontW      = bGdi32.NewProc("CreateFontW")
	pDeleteObject     = bGdi32.NewProc("DeleteObject")
	pSetTextColor     = bGdi32.NewProc("SetTextColor")
	pSetBkColor       = bGdi32.NewProc("SetBkColor")
)

const (
	wmSetFont        = 0x0030
	wmCommand        = 0x0111
	wmHotkey         = 0x0312
	wmCtlColorStatic = 0x0138
	wmApp            = 0x8000
	wsPopup          = 0x80000000
	wsChild          = 0x40000000
	wsVisible        = 0x10000000
	wsBorder         = 0x00800000
	wsExTopmost      = 0x00000008
	wsExToolWindow   = 0x00000080
	wsExNoActivate   = 0x08000000
	ssCenterImage    = 0x0200
	ssEndEllipsis    = 0x4000
	swHide           = 0
	swShowNoActivate = 4
	swpNoActivate    = 0x0010
	swpShowWindow    = 0x0040
	modAlt           = 0x0001
	modControl       = 0x0002
	modNoRepeat      = 0x4000
	spiGetWorkArea   = 0x0030
	idLabel          = 10
	idButton         = 11 // and 12, 13
	hotkeyID         = 0x574D
	colorBg          = 0x0020211a // #1a2120 as 0x00BBGGRR
	colorText        = 0x00f5f6f3 // #f3f6f5
)

type winBanner struct {
	once    sync.Once
	initErr error
	hwnd    uintptr
	label   uintptr
	buttons [3]uintptr
	brush   uintptr
	font    uintptr

	mu      sync.Mutex
	queue   []func()
	click   func(int)
	fire    func()
	hotOn   bool
	nButton int
}

var theBanner = &winBanner{}

func nativeBanner() bannerUI { return theBanner }

func utf16(s string) uintptr {
	p, _ := windows.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

// start creates the window on its own locked thread, once.
func (b *winBanner) start() error {
	b.once.Do(func() {
		ready := make(chan error, 1)
		go b.loop(ready)
		b.initErr = <-ready
	})
	return b.initErr
}

func (b *winBanner) loop(ready chan<- error) {
	runtime.LockOSThread()
	cls := utf16("WaymarkRemoteNotice")
	b.brush, _, _ = pCreateSolidBrush.Call(colorBg)
	cursor, _, _ := pLoadCursorW.Call(0, 32512) // IDC_ARROW
	wc := struct {
		size, style            uint32
		proc                   uintptr
		clsExtra, wndExtra     int32
		inst, icon, cursor, bg uintptr
		menu, class            uintptr
		iconSm                 uintptr
	}{proc: windows.NewCallback(b.proc), cursor: cursor, bg: b.brush, class: cls}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		ready <- err
		return
	}
	b.hwnd, _, _ = pCreateWindowExW.Call(wsExTopmost|wsExToolWindow|wsExNoActivate, cls, utf16("Waymark Remote"),
		wsPopup|wsBorder, 0, 0, 10, 10, 0, 0, 0, 0)
	if b.hwnd == 0 {
		ready <- errors.New("cannot create the notice window")
		return
	}
	b.label, _, _ = pCreateWindowExW.Call(0, utf16("STATIC"), 0, wsChild|wsVisible|ssCenterImage|ssEndEllipsis,
		0, 0, 10, 10, b.hwnd, idLabel, 0, 0)
	for i := range b.buttons {
		b.buttons[i], _, _ = pCreateWindowExW.Call(0, utf16("BUTTON"), 0, wsChild, 0, 0, 10, 10, b.hwnd, uintptr(idButton+i), 0, 0)
	}
	ready <- nil
	var msg [48]byte
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg[0])))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg[0])))
	}
}

func (b *winBanner) proc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmApp:
		b.mu.Lock()
		q := b.queue
		b.queue = nil
		b.mu.Unlock()
		for _, f := range q {
			f()
		}
		return 0
	case wmCommand:
		id := int(wp & 0xffff)
		if id >= idButton && id < idButton+3 {
			b.mu.Lock()
			click := b.click
			b.mu.Unlock()
			if click != nil {
				go click(id - idButton)
			}
		}
		return 0
	case wmHotkey:
		if wp == hotkeyID {
			b.mu.Lock()
			fire := b.fire
			b.mu.Unlock()
			if fire != nil {
				go fire()
			}
		}
		return 0
	case wmCtlColorStatic:
		pSetTextColor.Call(wp, colorText)
		pSetBkColor.Call(wp, colorBg)
		return b.brush
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

// run queues f for the window's thread.
func (b *winBanner) run(f func()) error {
	if err := b.start(); err != nil {
		return err
	}
	b.mu.Lock()
	b.queue = append(b.queue, f)
	b.mu.Unlock()
	pPostMessageW.Call(b.hwnd, wmApp, 0, 0)
	return nil
}

func (b *winBanner) show(text string, labels []string, compact bool, click func(int)) error {
	b.mu.Lock()
	b.click = click
	b.mu.Unlock()
	return b.run(func() {
		dpi, _, _ := pGetDpiForWindow.Call(b.hwnd)
		if dpi == 0 {
			dpi = 96
		}
		px := func(v int) int32 { return int32(v * int(dpi) / 96) }
		if b.font == 0 {
			b.font, _, _ = pCreateFontW.Call(uintptr(px(-15)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, utf16("Segoe UI"))
		}
		var wa struct{ l, t, r, b int32 }
		pSystemParamsInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
		btnW, h, pad := px(110), px(46), px(8)
		w := px(640)
		switch {
		case compact:
			w, btnW = px(300), px(90)
		case len(labels) == 1:
			w = px(470)
		}
		x, y := wa.l+(wa.r-wa.l-w)/2, wa.t+px(6)
		if compact {
			x = wa.r - w - px(6)
		}
		pSetWindowTextW.Call(b.label, utf16(text))
		pSendMessageW.Call(b.label, wmSetFont, b.font, 1)
		n := len(labels)
		labelW := w - 2*pad - int32(n)*(btnW+pad)
		pMoveWindow.Call(b.label, uintptr(pad), 0, uintptr(labelW), uintptr(h), 1)
		for i, bt := range b.buttons {
			if i < n {
				bx := pad + labelW + pad + int32(i)*(btnW+pad)
				pSetWindowTextW.Call(bt, utf16(labels[i]))
				pSendMessageW.Call(bt, wmSetFont, b.font, 1)
				pMoveWindow.Call(bt, uintptr(bx), uintptr(px(7)), uintptr(btnW), uintptr(h-px(14)), 1)
				pShowWindow.Call(bt, swShowNoActivate)
			} else {
				pShowWindow.Call(bt, swHide)
			}
		}
		b.nButton = n
		topmost := ^uintptr(0) // HWND_TOPMOST
		pSetWindowPos.Call(b.hwnd, topmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
	})
}

func (b *winBanner) setText(text string) {
	b.run(func() { pSetWindowTextW.Call(b.label, utf16(text)) })
}

func (b *winBanner) hide() {
	b.mu.Lock()
	b.click = nil
	b.mu.Unlock()
	b.run(func() { pShowWindow.Call(b.hwnd, swHide) })
}

func (b *winBanner) hotkey(on bool, fire func()) error {
	b.mu.Lock()
	b.fire = fire
	b.mu.Unlock()
	errc := make(chan error, 1)
	if err := b.run(func() {
		var err error
		switch {
		case on && !b.hotOn:
			if r, _, e := pRegisterHotKey.Call(b.hwnd, hotkeyID, modControl|modAlt|modNoRepeat, 'Q'); r == 0 {
				err = e
			} else {
				b.hotOn = true
			}
		case !on && b.hotOn:
			pUnregisterHotKey.Call(b.hwnd, hotkeyID)
			b.hotOn = false
		}
		errc <- err
	}); err != nil {
		return err
	}
	return <-errc
}
