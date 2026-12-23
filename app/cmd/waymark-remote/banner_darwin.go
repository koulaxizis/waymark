package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework Carbon
#include <stdlib.h>

// The notice window lives in banner_darwin.m: a preamble of a file with
// //export may only declare, or the Objective-C class is defined twice.
void wm_show(const char *text, int n, const char *l0, const char *l1, const char *l2, int compact);
void wm_set_text(const char *text);
void wm_hide(void);
void wm_hotkey(int on);
*/
import "C"

import (
	"sync"
	"unsafe"
)

// The notice on macOS: a non-activating panel above every window and full
// screen space, so the presentation keeps the focus. Ctrl+Option+Q is a
// Carbon hot key, which needs no Accessibility permission.

type macBanner struct {
	mu    sync.Mutex
	click func(int)
	fire  func()
}

var theBanner = &macBanner{}

func nativeBanner() bannerUI { return theBanner }

//export wmBannerClick
func wmBannerClick(i C.int) {
	theBanner.mu.Lock()
	click := theBanner.click
	theBanner.mu.Unlock()
	if click != nil {
		go click(int(i))
	}
}

//export wmBannerHotkey
func wmBannerHotkey() {
	theBanner.mu.Lock()
	fire := theBanner.fire
	theBanner.mu.Unlock()
	if fire != nil {
		go fire()
	}
}

func (b *macBanner) show(text string, labels []string, compact bool, click func(int)) error {
	b.mu.Lock()
	b.click = click
	b.mu.Unlock()
	var ls [3]string
	copy(ls[:], labels)
	cs := []*C.char{C.CString(text), C.CString(ls[0]), C.CString(ls[1]), C.CString(ls[2])}
	defer func() {
		for _, c := range cs {
			C.free(unsafe.Pointer(c))
		}
	}()
	cp := C.int(0)
	if compact {
		cp = 1
	}
	C.wm_show(cs[0], C.int(len(labels)), cs[1], cs[2], cs[3], cp)
	return nil
}

func (b *macBanner) setText(text string) {
	c := C.CString(text)
	defer C.free(unsafe.Pointer(c))
	C.wm_set_text(c)
}

func (b *macBanner) hide() {
	b.mu.Lock()
	b.click = nil
	b.mu.Unlock()
	C.wm_hide()
}

func (b *macBanner) hotkey(on bool, fire func()) error {
	b.mu.Lock()
	b.fire = fire
	b.mu.Unlock()
	v := C.int(0)
	if on {
		v = 1
	}
	C.wm_hotkey(v)
	return nil
}
