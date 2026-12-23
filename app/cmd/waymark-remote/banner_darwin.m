// The macOS notice window for full control (0.3): an always-on-top panel
// with who has control and a Stop button, and Ctrl+Option+Q. Called from
// banner_darwin.go.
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

void wm_show(const char *text, int n, const char *l0, const char *l1, const char *l2, int compact) {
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

void wm_set_text(const char *text) {
	NSString *t = [[NSString alloc] initWithUTF8String:text];
	dispatch_async(dispatch_get_main_queue(), ^{
		if (wmLabel) [wmLabel setStringValue:t];
		[t release];
	});
}

void wm_hide(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (wmPanel) [wmPanel orderOut:nil];
	});
}

static OSStatus wm_hot(EventHandlerCallRef next, EventRef ev, void *data) {
	wmBannerHotkey();
	return noErr;
}

void wm_hotkey(int on) {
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
