package rtc

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// The phone over Bluetooth (Waymark 0.2, Proposal 14 point 2): the Android
// app opens an RFCOMM stream to the Agent when no network and no relay
// reach it. The stream carries the same handshake and boxes as the relay
// (relaylink.go), each message with its length in front, so the phone needs
// nothing new but a socket. A browser cannot do this; the app can.
//
// The Agent opens one Bluetooth door for every paired page. Each page that
// is away waits at the door under its id; a stream whose first message names
// a waiting page and proves its key becomes that page's link.

// MaxBTMessage bounds one message on the Bluetooth stream.
const MaxBTMessage = 1 << 20

// frameConn turns a stream into messages: a 4-byte big-endian length, then
// the message.
type frameConn struct {
	net.Conn
	wmu sync.Mutex
}

func (f *frameConn) ReadMessage() ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(f.Conn, h[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(h[:])
	if n > MaxBTMessage {
		return nil, errors.New("message too long")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(f.Conn, b); err != nil {
		return nil, err
	}
	return b, nil
}

func (f *frameConn) Write(p []byte) (int, error) {
	if len(p) > MaxBTMessage {
		return 0, errors.New("message too long")
	}
	f.wmu.Lock()
	defer f.wmu.Unlock()
	b := make([]byte, 4+len(p))
	binary.BigEndian.PutUint32(b, uint32(len(p)))
	copy(b[4:], p)
	if _, err := f.Conn.Write(b); err != nil {
		return 0, err
	}
	return len(p), nil
}

// BTDoor accepts pages over Bluetooth.
type BTDoor struct {
	ln   net.Listener
	addr string
	mu   sync.Mutex
	wait map[string]*btWaiter
}

type btWaiter struct {
	key []byte
	ch  chan *RelayLink
}

var (
	btMu   sync.Mutex
	btDoor *BTDoor
)

// OpenBTDoor serves ln, whose address is addr ("MAC/channel"), for every
// Resume from now on.
func OpenBTDoor(ln net.Listener, addr string) *BTDoor {
	d := &BTDoor{ln: ln, addr: addr, wait: map[string]*btWaiter{}}
	go d.serve()
	btMu.Lock()
	btDoor = d
	btMu.Unlock()
	return d
}

func currentBT() *BTDoor {
	btMu.Lock()
	defer btMu.Unlock()
	return btDoor
}

// BTAddr is the address pages dial, "" without a door.
func BTAddr() string {
	if d := currentBT(); d != nil {
		return d.addr
	}
	return ""
}

// Close shuts the door.
func (d *BTDoor) Close() error {
	btMu.Lock()
	if btDoor == d {
		btDoor = nil
	}
	btMu.Unlock()
	return d.ln.Close()
}

func (d *BTDoor) serve() {
	for {
		c, err := d.ln.Accept()
		if err != nil {
			return
		}
		go d.greet(c)
	}
}

// greet runs the handshake for the page the stream names. A stream that
// names no waiting page, or cannot prove its key, is closed.
func (d *BTDoor) greet(c net.Conn) {
	fc := &frameConn{Conn: c}
	fc.SetReadDeadline(time.Now().Add(15 * time.Second))
	m1, err := fc.ReadMessage()
	if err != nil {
		c.Close()
		return
	}
	id := pageID(m1)
	d.mu.Lock()
	w := d.wait[id]
	d.mu.Unlock()
	if w == nil {
		c.Close()
		return
	}
	l, err := boxAccept(fc, m1, w.key, id, "bluetooth")
	if err != nil {
		c.Close()
		return
	}
	select {
	case w.ch <- l:
	default:
		l.Close() // the page already came back another way
	}
}

// expect lets page id in while it is away. The returned function ends that.
func (d *BTDoor) expect(id string, key []byte) (<-chan *RelayLink, func()) {
	w := &btWaiter{key: key, ch: make(chan *RelayLink, 1)}
	d.mu.Lock()
	d.wait[id] = w
	d.mu.Unlock()
	return w.ch, func() {
		d.mu.Lock()
		if d.wait[id] == w {
			delete(d.wait, id)
		}
		d.mu.Unlock()
		select {
		case l := <-w.ch:
			l.Close()
		default:
		}
	}
}
