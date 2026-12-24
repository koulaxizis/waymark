//go:build darwin && cgo

// IOBluetooth side of the macOS link (btlink_darwin.go, 0.3c). Every
// IOBluetooth call runs on the main queue: channels report data, opens,
// writes and closes on the run loop they were made on, which in the app is
// the main one. Built in CI, never run on a real Mac.
#import <Foundation/Foundation.h>
#import <IOBluetooth/IOBluetooth.h>
#include <string.h>

extern void wmBtData(int h, void *p, int n);
extern void wmBtSent(int h, int n);
extern void wmBtOpened(int h, int status);
extern void wmBtClosed(int h);
extern int wmBtAccept(int lh);

// run does block on the main queue and waits at most 5 s: before the app's
// run loop turns, nothing would answer.
static BOOL run(dispatch_block_t block) {
	if ([NSThread isMainThread]) { block(); return YES; }
	dispatch_semaphore_t done = dispatch_semaphore_create(0);
	dispatch_async(dispatch_get_main_queue(), ^{ block(); dispatch_semaphore_signal(done); });
	return dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC)) == 0;
}

@interface WMBTChan : NSObject <IOBluetoothRFCOMMChannelDelegate>
@property int handle;
@property(strong) IOBluetoothRFCOMMChannel *channel;
@property(strong) NSMutableArray<NSData *> *queue;
@property(strong) NSData *inflight;
- (void)kick;
@end

@interface WMBTListener : NSObject
@property int handle;
@property(strong) IOBluetoothSDPServiceRecord *record;
@property(strong) IOBluetoothUserNotification *note;
@end

static NSMutableDictionary<NSNumber *, WMBTChan *> *chans;
static NSMutableDictionary<NSNumber *, WMBTListener *> *lists;

static void setup(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		chans = [NSMutableDictionary dictionary];
		lists = [NSMutableDictionary dictionary];
	});
}

@implementation WMBTChan
- (instancetype)init {
	if ((self = [super init])) _queue = [NSMutableArray array];
	return self;
}
- (void)kick {
	if (self.inflight || self.queue.count == 0 || !self.channel) return;
	self.inflight = self.queue[0];
	[self.queue removeObjectAtIndex:0];
	IOReturn r = [self.channel writeAsync:(void *)self.inflight.bytes length:(UInt16)self.inflight.length refcon:NULL];
	if (r != kIOReturnSuccess) {
		int h = self.handle;
		[chans removeObjectForKey:@(h)];
		[self.channel setDelegate:nil];
		[self.channel closeChannel];
		wmBtClosed(h);
	}
}
- (void)rfcommChannelData:(IOBluetoothRFCOMMChannel *)c data:(void *)p length:(size_t)n {
	if (n > 0) wmBtData(self.handle, p, (int)n);
}
- (void)rfcommChannelOpenComplete:(IOBluetoothRFCOMMChannel *)c status:(IOReturn)status {
	wmBtOpened(self.handle, (int)status);
}
- (void)rfcommChannelWriteComplete:(IOBluetoothRFCOMMChannel *)c refcon:(void *)refcon status:(IOReturn)status {
	int n = (int)self.inflight.length;
	self.inflight = nil;
	if (status != kIOReturnSuccess) {
		[self.channel closeChannel];
		return;
	}
	wmBtSent(self.handle, n);
	[self kick];
}
- (void)rfcommChannelClosed:(IOBluetoothRFCOMMChannel *)c {
	int h = self.handle;
	[chans removeObjectForKey:@(h)];
	wmBtClosed(h);
}
@end

@implementation WMBTListener
- (void)newChannel:(IOBluetoothUserNotification *)note channel:(IOBluetoothRFCOMMChannel *)ch {
	int h = wmBtAccept(self.handle);
	if (h == 0) { [ch closeChannel]; return; }
	WMBTChan *c = [WMBTChan new];
	c.handle = h;
	c.channel = ch;
	chans[@(h)] = c;
	[ch setDelegate:c];
}
@end

int wm_bt_ready(void) {
	// Without this text macOS ends a program that touches Bluetooth.
	if (![[NSBundle mainBundle] objectForInfoDictionaryKey:@"NSBluetoothAlwaysUsageDescription"]) return 0;
	__block int ok = 0;
	if (!run(^{
		IOBluetoothHostController *hc = [IOBluetoothHostController defaultController];
		ok = hc && [hc powerState] == kBluetoothHCIPowerStateON;
	})) return 0;
	return ok;
}

int wm_bt_local(char *mac, int n) {
	__block NSString *s = nil;
	if (!run(^{ s = [[IOBluetoothHostController defaultController] addressAsString]; }) || !s) return -1;
	const char *u = [s UTF8String];
	if (!u || (int)strlen(u) >= n) return -1;
	strcpy(mac, u);
	return 0;
}

int wm_bt_listen(int lh, int *channel) {
	setup();
	__block int got = 0;
	if (!run(^{
		// A serial-port service record: macOS accepts an RFCOMM channel only
		// for a published record. It may give another channel than asked.
		for (int want = 9; want <= 30 && !got; want++) {
			NSDictionary *rec = @{
				@"0001 - ServiceClassIDList": @[[IOBluetoothSDPUUID uuid16:0x1101]],
				@"0004 - ProtocolDescriptorList": @[
					@[[IOBluetoothSDPUUID uuid16:0x0100]],
					@[[IOBluetoothSDPUUID uuid16:0x0003], @{@"DataElementType": @1, @"DataElementSize": @1, @"DataElementValue": @(want)}],
				],
				@"0100 - ServiceName*": @"Waymark",
			};
			IOBluetoothSDPServiceRecord *r = [IOBluetoothSDPServiceRecord publishedServiceRecordWithDictionary:rec];
			if (!r) continue;
			BluetoothRFCOMMChannelID cid = 0;
			if ([r getRFCOMMChannelID:&cid] != kIOReturnSuccess || cid < 1 || cid > 30) { [r removeServiceRecord]; continue; }
			WMBTListener *l = [WMBTListener new];
			l.handle = lh;
			l.record = r;
			l.note = [IOBluetoothRFCOMMChannel registerForChannelOpenNotifications:l selector:@selector(newChannel:channel:) withChannelID:cid direction:kIOBluetoothUserNotificationChannelDirectionIncoming];
			if (!l.note) { [r removeServiceRecord]; continue; }
			lists[@(lh)] = l;
			got = cid;
		}
	})) return -1;
	if (!got) return -1;
	*channel = got;
	return 0;
}

void wm_bt_unlisten(int lh) {
	dispatch_async(dispatch_get_main_queue(), ^{
		WMBTListener *l = lists[@(lh)];
		if (!l) return;
		[lists removeObjectForKey:@(lh)];
		[l.note unregister];
		[l.record removeServiceRecord];
	});
}

int wm_bt_dial(int h, const char *mac, int channel) {
	setup();
	NSString *addr = [NSString stringWithUTF8String:mac];
	__block int res = -1;
	if (!run(^{
		IOBluetoothDevice *dev = [IOBluetoothDevice deviceWithAddressString:addr];
		if (!dev) return;
		WMBTChan *c = [WMBTChan new];
		c.handle = h;
		chans[@(h)] = c;
		IOBluetoothRFCOMMChannel *__autoreleasing ch = nil;
		IOReturn r = [dev openRFCOMMChannelAsync:&ch withChannelID:(BluetoothRFCOMMChannelID)channel delegate:c];
		if (r != kIOReturnSuccess) { [chans removeObjectForKey:@(h)]; res = (int)r; return; }
		c.channel = ch;
		res = 0;
	})) return -1;
	return res;
}

void wm_bt_write(int h, const void *p, int n) {
	NSData *d = [NSData dataWithBytes:p length:(NSUInteger)n]; // p is the caller's: copy now
	dispatch_async(dispatch_get_main_queue(), ^{
		WMBTChan *c = chans[@(h)];
		if (!c || !c.channel) return;
		NSUInteger mtu = [c.channel getMTU];
		if (mtu == 0 || mtu > 0xFFFF) mtu = 127;
		for (NSUInteger off = 0; off < d.length; off += mtu) {
			NSUInteger len = MIN(mtu, d.length - off);
			[c.queue addObject:[d subdataWithRange:NSMakeRange(off, len)]];
		}
		[c kick];
	});
}

void wm_bt_close(int h) {
	dispatch_async(dispatch_get_main_queue(), ^{
		WMBTChan *c = chans[@(h)];
		if (!c) return;
		[chans removeObjectForKey:@(h)];
		[c.channel setDelegate:nil];
		[c.channel closeChannel];
	});
}
