package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework Carbon
#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#include <stdlib.h>

extern void wmBannerClick(int);
extern void wmBannerHotkey(void);

@interface WMNoticeTarget : NSObject
- (void)clicked:(id)sender;
@end

@implementation WMNoticeTarget
- (void)clicked:(id)sender { wmBannerClick((int)[sender tag]); }
@end

static NSPanel *wmPanel;
static NSTextField *wmLabel;
static NSButton *wmBtn[3];
static WMNoticeTarget *wmTarget;
static EventHotKeyRef wmHotRef;
static int wmHandler;

static void wm_build(void) {
	if (wmPanel) return;
	wmTarget = [WMNoticeTarget new];
	wmPanel = [[NSPanel alloc] initWithContentRect:NSMakeRect(0, 0, 640, 46)
		styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
		backing:NSBackingStoreBuffered defer:NO];
	[wmPanel setLevel:NSScreenSaverWindowLevel];
	[wmPanel setCollectionBehavior:NSWindowCollectionBehaviorCanJoinAllSpaces |
		NSWindowCollectionBehaviorFullScreenAuxiliary | NSWindowCollectionBehaviorStationary];
	[wmPanel setHidesOnDeactivate:NO];
	[wmPanel setFloatingPanel:YES];
	[wmPanel setBackgroundColor:[NSColor colorWithSRGBRed:0x1a/255.0 green:0x21/255.0 blue:0x20/255.0 alpha:1]];
	NSView *v = [wmPanel contentView];
	wmLabel = [NSTextField labelWithString:@""];
	[wmLabel setTextColor:[NSColor colorWithSRGBRed:0xf3/255.0 green:0xf6/255.0 blue:0xf5/255.0 alpha:1]];
	[wmLabel setLineBreakMode:NSLineBreakByTruncatingTail];
	[v addSubview:wmLabel];
	for (int i = 0; i < 3; i++) {
		wmBtn[i] = [NSButton buttonWithTitle:@"" target:wmTarget action:@selector(clicked:)];
		[wmBtn[i] setTag:i];
		[wmBtn[i] setBezelStyle:NSBezelStyleRounded];
		[v addSubview:wmBtn[i]];
	}
}

static void wm_show(const char *text, int n, const char *l0, const char *l1, const char *l2, int compact) {
	NSString *t = [[NSString alloc] initWithUTF8String:text];
	NSString *ls[3] = {
		[[NSString alloc] initWithUTF8String:l0],
		[[NSString alloc] initWithUTF8String:l1],
		[[NSString alloc] initWithUTF8String:l2],
	};
	NSString *a = ls[0], *b = ls[1], *c = ls[2];
	dispatch_async(dispatch_get_main_queue(), ^{
		wm_build();
		NSString *labels[3] = { a, b, c };
		CGFloat w = compact ? 300 : (n == 1 ? 470 : 640), h = 46, pad = 8;
		CGFloat bw = compact ? 90 : 110;
		NSScreen *s = [[NSScreen screens] firstObject];
		NSRect vf = s ? [s visibleFrame] : NSMakeRect(0, 0, 1280, 800);
		CGFloat x = compact ? NSMaxX(vf) - w - 6 : NSMinX(vf) + (vf.size.width - w) / 2;
		[wmPanel setFrame:NSMakeRect(x, NSMaxY(vf) - h - 6, w, h) display:YES];
		CGFloat lw = w - 2 * pad - n * (bw + pad);
		[wmLabel setStringValue:t];
		[wmLabel setFrame:NSMakeRect(pad, 13, lw, 20)];
		for (int i = 0; i < 3; i++) {
			[wmBtn[i] setTitle:labels[i]];
			[wmBtn[i] setFrame:NSMakeRect(pad + lw + pad + i * (bw + pad), 7, bw, 32)];
			[wmBtn[i] setHidden:(i >= n)];
		}
		[wmPanel orderFrontRegardless];
		[t release]; [a release]; [b release]; [c release];
	});
}

static void wm_set_text(const char *text) {
	NSString *t = [[NSString alloc] initWithUTF8String:text];
	dispatch_async(dispatch_get_main_queue(), ^{
		if (wmLabel) [wmLabel setStringValue:t];
		[t release];
	});
}

static void wm_hide(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (wmPanel) [wmPanel orderOut:nil];
	});
}

static OSStatus wm_hot(EventHandlerCallRef next, EventRef ev, void *data) {
	wmBannerHotkey();
	return noErr;
}

static void wm_hotkey(int on) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (on && !wmHotRef) {
			if (!wmHandler) {
				EventTypeSpec spec = { kEventClassKeyboard, kEventHotKeyPressed };
				InstallApplicationEventHandler(&wm_hot, 1, &spec, NULL, NULL);
				wmHandler = 1;
			}
			EventHotKeyID id = { 'WMRK', 1 };
			RegisterEventHotKey(kVK_ANSI_Q, controlKey | optionKey, id, GetApplicationEventTarget(), 0, &wmHotRef);
		} else if (!on && wmHotRef) {
			UnregisterEventHotKey(wmHotRef);
			wmHotRef = NULL;
		}
	});
}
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
