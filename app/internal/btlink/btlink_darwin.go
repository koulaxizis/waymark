//go:build darwin && cgo

package btlink

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework IOBluetooth
#include <stdlib.h>

// In btlink_darwin.m: a preamble of a file with //export may only declare.
int wm_bt_ready(void);
int wm_bt_local(char *mac, int n);
int wm_bt_listen(int lh, int *channel);
void wm_bt_unlisten(int lh);
int wm_bt_dial(int h, const char *mac, int channel);
void wm_bt_write(int h, const void *p, int n);
void wm_bt_close(int h);
*/
import "C"

import (
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// macOS (0.3c, built but never run on a real Mac): IOBluetooth's RFCOMM
// channels. They call back on the main run loop, which the app runs; the
// Go side keeps what arrived in a buffer, so a slow reader never holds the
// main thread. Writes go out one MTU at a time and Write returns when the
// stack has taken all of it.
//
// A build without NSBluetoothAlwaysUsageDescription in its Info.plist
// (the test binaries, "go run") gets ErrUnsupported before touching
// IOBluetooth: macOS would end such a program.

// maxBuffered is how much may wait unread before the link is dropped.
const maxBuffered = 16 << 20

var (
	regMu     sync.Mutex
	nextH     = 1
	conns     = map[int]*mconn{}
	listeners = map[int]*mlistener{}
)

func newHandle() int {
	h := nextH
	nextH++
	return h
}

func localAddr() ([6]byte, error) {
	var buf [32]C.char
	if C.wm_bt_local(&buf[0], C.int(len(buf))) != 0 {
		return [6]byte{}, ErrUnsupported
	}
	a, err := ParseAddr(strings.ReplaceAll(C.GoString(&buf[0]), "-", ":") + "/1")
	if err != nil {
		return [6]byte{}, ErrUnsupported
	}
	return a.MAC, nil
}

func ready() bool { return C.wm_bt_ready() == 1 }

type mconn struct {
	h             int
	local, remote Addr

	mu     sync.Mutex
	in     []byte
	queued int64 // bytes handed to Write
	sent   int64 // bytes the stack took
	closed bool
	rd, wd time.Time
	rwake  chan struct{}
	wwake  chan struct{}
	opened chan int // the open's IOReturn, dialing only
}

func newConn(local, remote Addr) *mconn {
	c := &mconn{local: local, remote: remote, rwake: make(chan struct{}, 1), wwake: make(chan struct{}, 1), opened: make(chan int, 1)}
	regMu.Lock()
	c.h = newHandle()
	conns[c.h] = c
	regMu.Unlock()
	return c
}

func connOf(h C.int) *mconn {
	regMu.Lock()
	defer regMu.Unlock()
	return conns[int(h)]
}

func poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func wait(ch chan struct{}, dl time.Time) error {
	if dl.IsZero() {
		<-ch
		return nil
	}
	d := time.Until(dl)
	if d <= 0 {
		return timeoutError{}
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ch:
		return nil
	case <-t.C:
		return timeoutError{}
	}
}

func (c *mconn) Read(b []byte) (int, error) {
	for {
		c.mu.Lock()
		if len(c.in) > 0 {
			n := copy(b, c.in)
			c.in = c.in[n:]
			if len(c.in) == 0 {
				c.in = nil
			}
			c.mu.Unlock()
			return n, nil
		}
		if c.closed {
			c.mu.Unlock()
			return 0, io.EOF
		}
		dl := c.rd
		c.mu.Unlock()
		if err := wait(c.rwake, dl); err != nil {
			return 0, err
		}
	}
}

func (c *mconn) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return 0, net.ErrClosed
	}
	c.queued += int64(len(b))
	target := c.queued
	c.mu.Unlock()
	C.wm_bt_write(C.int(c.h), unsafe.Pointer(&b[0]), C.int(len(b))) // copies b at once
	for {
		c.mu.Lock()
		if c.sent >= target {
			c.mu.Unlock()
			return len(b), nil
		}
		if c.closed {
			c.mu.Unlock()
			return 0, io.ErrClosedPipe
		}
		dl := c.wd
		c.mu.Unlock()
		if err := wait(c.wwake, dl); err != nil {
			return 0, err
		}
	}
}

// gone marks the link closed on this side; true the first time.
func (c *mconn) gone() bool {
	c.mu.Lock()
	first := !c.closed
	c.closed = true
	c.mu.Unlock()
	regMu.Lock()
	delete(conns, c.h)
	regMu.Unlock()
	poke(c.rwake)
	poke(c.wwake)
	return first
}

func (c *mconn) Close() error {
	if c.gone() {
		C.wm_bt_close(C.int(c.h))
	}
	return nil
}

func (c *mconn) LocalAddr() net.Addr  { return c.local }
func (c *mconn) RemoteAddr() net.Addr { return c.remote }
func (c *mconn) SetDeadline(t time.Time) error {
	c.SetReadDeadline(t)
	return c.SetWriteDeadline(t)
}
func (c *mconn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.rd = t
	c.mu.Unlock()
	poke(c.rwake)
	return nil
}
func (c *mconn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	c.wd = t
	c.mu.Unlock()
	poke(c.wwake)
	return nil
}

//export wmBtData
func wmBtData(h C.int, p unsafe.Pointer, n C.int) {
	c := connOf(h)
	if c == nil || n <= 0 {
		return
	}
	c.mu.Lock()
	over := len(c.in)+int(n) > maxBuffered
	if !over {
		c.in = append(c.in, C.GoBytes(p, n)...)
	}
	c.mu.Unlock()
	if over {
		c.Close() // nobody reads: drop the link rather than the memory
		return
	}
	poke(c.rwake)
}

//export wmBtSent
func wmBtSent(h C.int, n C.int) {
	if c := connOf(h); c != nil {
		c.mu.Lock()
		c.sent += int64(n)
		c.mu.Unlock()
		poke(c.wwake)
	}
}

//export wmBtOpened
func wmBtOpened(h C.int, status C.int) {
	if c := connOf(h); c != nil {
		select {
		case c.opened <- int(status):
		default:
		}
	}
}

//export wmBtClosed
func wmBtClosed(h C.int) {
	if c := connOf(h); c != nil {
		c.gone()
	}
}

func dial(a Addr, timeout time.Duration) (net.Conn, error) {
	if !ready() {
		return nil, ErrUnsupported
	}
	mac, err := localAddr()
	if err != nil {
		return nil, err
	}
	c := newConn(Addr{MAC: mac}, a)
	s := C.CString(fmt.Sprintf("%02x-%02x-%02x-%02x-%02x-%02x", a.MAC[0], a.MAC[1], a.MAC[2], a.MAC[3], a.MAC[4], a.MAC[5]))
	defer C.free(unsafe.Pointer(s))
	if r := C.wm_bt_dial(C.int(c.h), s, C.int(a.Channel)); r != 0 {
		c.gone()
		return nil, fmt.Errorf("Bluetooth: could not reach %s (IOReturn 0x%x)", a, uint32(r))
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case st := <-c.opened:
		if st != 0 {
			c.Close()
			return nil, fmt.Errorf("Bluetooth: the channel to %s did not open (IOReturn 0x%x)", a, uint32(st))
		}
		return c, nil
	case <-t.C:
		c.Close()
		return nil, timeoutError{}
	}
}

type mlistener struct {
	h      int
	addr   Addr
	accept chan *mconn
	done   chan struct{}
	once   sync.Once
}

func listen() (net.Listener, Addr, error) {
	if !ready() {
		return nil, Addr{}, ErrUnsupported
	}
	mac, err := localAddr()
	if err != nil {
		return nil, Addr{}, err
	}
	l := &mlistener{accept: make(chan *mconn, 8), done: make(chan struct{})}
	regMu.Lock()
	l.h = newHandle()
	listeners[l.h] = l
	regMu.Unlock()
	var ch C.int
	if C.wm_bt_listen(C.int(l.h), &ch) != 0 || ch < 1 || ch > 30 {
		regMu.Lock()
		delete(listeners, l.h)
		regMu.Unlock()
		return nil, Addr{}, ErrUnsupported
	}
	l.addr = Addr{MAC: mac, Channel: int(ch)}
	return l, l.addr, nil
}

//export wmBtAccept
func wmBtAccept(lh C.int) C.int {
	regMu.Lock()
	l := listeners[int(lh)]
	regMu.Unlock()
	if l == nil {
		return 0
	}
	c := newConn(l.addr, Addr{})
	select {
	case l.accept <- c:
		return C.int(c.h)
	default: // nobody accepts: refuse
		c.gone()
		return 0
	}
}

func (l *mlistener) Accept() (net.Conn, error) {
	select {
	case c := <-l.accept:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *mlistener) Close() error {
	l.once.Do(func() {
		close(l.done)
		regMu.Lock()
		delete(listeners, l.h)
		regMu.Unlock()
		C.wm_bt_unlisten(C.int(l.h))
	})
	return nil
}

func (l *mlistener) Addr() net.Addr { return l.addr }
