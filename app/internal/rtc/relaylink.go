package rtc

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/relay"
	"github.com/koulaxizis/waymark/app/internal/secure"
)

// The phone over the relay (Waymark 0.1.2): when a paired page finds no way
// to the Agent on any network, it joins the Agent's relay room and the two
// run a small channel of their own over it, keyed from the resume key both
// got at pairing. The relay sees only ciphertext.
//
// The Agent waits in the room ("c"), the page joins ("a") and speaks first:
//
//	page  -> agent  "WMR1" | version | nP (16) | page id
//	agent -> page   nA (16) | MAC(rk, "wm-b-relay-agent", nP, nA)
//	page  -> agent  MAC(rk, "wm-b-relay-page", nP, nA)
//
// Then every message is one AES-256-GCM box, with the key of its direction,
// MAC(rk, "wm-b-relay-p2a" or "wm-b-relay-a2p", nP, nA), and a nonce that
// counts from 0, so a box cannot be replayed or reordered. Fresh nonces on
// both sides make every session's keys new.

// relayRoom is the room of one paired page, so neither side needs to send it.
func relayRoom(key []byte) string {
	return hex.EncodeToString(secure.MAC(key, []byte("wm-b-room"))[:16])
}

var relayMagic = []byte("WMR1")

// msgConn carries whole messages: a relay socket, or a Bluetooth stream
// with a length in front of each message (btdoor.go).
type msgConn interface {
	ReadMessage() ([]byte, error)
	Write(p []byte) (int, error)
	SetReadDeadline(t time.Time) error
	SetWriteDeadline(t time.Time) error
	Close() error
}

// RelayLink is the page's link over the relay, shaped like Link. The same
// boxes run over Bluetooth from the Android app (0.2); kind says which.
type RelayLink struct {
	conn     msgConn
	kind     string
	send     cipher.AEAD
	recv     cipher.AEAD
	wmu      sync.Mutex
	sctr     uint64
	in       chan []byte
	closed   chan struct{}
	once     sync.Once
	mu       sync.Mutex
	deadline time.Time
}

func gcm(k []byte) cipher.AEAD {
	b, _ := aes.NewCipher(k)
	g, _ := cipher.NewGCM(b)
	return g
}

func ctrNonce(n uint64) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint64(b[4:], n)
	return b
}

// relayAccept runs the Agent end of the handshake on a joined relay socket.
func relayAccept(c *relay.Conn, key []byte, id string) (*RelayLink, error) {
	c.SetReadDeadline(time.Now().Add(15 * time.Second))
	m1, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}
	return boxAccept(c, m1, key, id, "relay")
}

// pageID reads the page id from the page's first message, or "".
func pageID(m1 []byte) string {
	if len(m1) < 4+1+16 || !bytes.Equal(m1[:4], relayMagic) {
		return ""
	}
	return string(m1[21:])
}

// boxAccept runs the rest of the handshake after the page's first message.
func boxAccept(c msgConn, m1, key []byte, id, kind string) (*RelayLink, error) {
	if len(m1) < 4+1+16 || !bytes.Equal(m1[:4], relayMagic) {
		return nil, errors.New("not a Waymark page")
	}
	if int(m1[4]) != proto.Version {
		return nil, errors.New("page protocol differs")
	}
	nP := m1[5:21]
	if string(m1[21:]) != id {
		return nil, errors.New("not the paired page")
	}
	nA := make([]byte, 16)
	rand.Read(nA)
	if _, err := c.Write(append(append([]byte{}, nA...), secure.MAC(key, []byte("wm-b-relay-agent"), nP, nA)...)); err != nil {
		return nil, err
	}
	m3, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}
	if !secure.Equal(m3, secure.MAC(key, []byte("wm-b-relay-page"), nP, nA)) {
		return nil, errors.New("the page did not prove the key")
	}
	c.SetReadDeadline(time.Time{})
	l := &RelayLink{
		conn:   c,
		kind:   kind,
		send:   gcm(secure.MAC(key, []byte("wm-b-relay-a2p"), nP, nA)),
		recv:   gcm(secure.MAC(key, []byte("wm-b-relay-p2a"), nP, nA)),
		in:     make(chan []byte, 256),
		closed: make(chan struct{}),
	}
	go l.read()
	return l, nil
}

func (l *RelayLink) read() {
	defer l.shut()
	var rctr uint64
	for {
		box, err := l.conn.ReadMessage()
		if err != nil {
			return
		}
		b, err := l.recv.Open(nil, ctrNonce(rctr), box, nil)
		if err != nil {
			return // tampered, replayed or out of order: the link is over
		}
		rctr++
		select {
		case l.in <- b:
		case <-l.closed:
			return
		}
	}
}

func (l *RelayLink) shut() { l.once.Do(func() { close(l.closed) }) }

// Done is closed when the relay link is over.
func (l *RelayLink) Done() <-chan struct{} { return l.closed }

// Kind names the path for the Agent screen.
func (l *RelayLink) Kind() string { return l.kind }

// Send writes one JSON message in a box.
func (l *RelayLink) Send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	l.wmu.Lock()
	defer l.wmu.Unlock()
	select {
	case <-l.closed:
		return errors.New("link closed")
	default:
	}
	box := l.send.Seal(nil, ctrNonce(l.sctr), b, nil)
	l.sctr++
	l.conn.SetWriteDeadline(time.Now().Add(20 * time.Second))
	_, err = l.conn.Write(box)
	if err != nil {
		l.shut()
	}
	return err
}

// Recv returns the next message, or ErrTimeout after the read deadline.
func (l *RelayLink) Recv() ([]byte, error) {
	l.mu.Lock()
	d := l.deadline
	l.mu.Unlock()
	var timer <-chan time.Time
	if !d.IsZero() {
		t := time.NewTimer(time.Until(d))
		defer t.Stop()
		timer = t.C
	}
	select {
	case b := <-l.in:
		return b, nil
	case <-l.closed:
		return nil, errors.New("link closed")
	case <-timer:
		return nil, ErrTimeout
	}
}

func (l *RelayLink) SetReadDeadline(t time.Time) error {
	l.mu.Lock()
	l.deadline = t
	l.mu.Unlock()
	return nil
}

// Close ends the link and the socket.
func (l *RelayLink) Close() error {
	l.shut()
	return l.conn.Close()
}

// waitRelay holds a socket in the page's room until the page joins and
// proves its key, or stop closes. A failed try waits a little and tries
// again, so a relay that is down for a while does not spin.
func waitRelay(cfg relay.Config, key []byte, id string, stop <-chan struct{}) (*RelayLink, error) {
	for {
		c, err := relay.Wait(cfg, stop)
		if err == nil {
			if rl, herr := relayAccept(c.(*relay.Conn), key, id); herr == nil {
				return rl, nil
			}
			c.Close()
		}
		select {
		case <-stop:
			return nil, errors.New("stopped")
		case <-time.After(3 * time.Second):
		}
	}
}

// Conn is a page's link, over WebRTC (*Link) or the relay (*RelayLink).
type Conn interface {
	Send(any) error
	Recv() ([]byte, error)
	SetReadDeadline(time.Time) error
	Close() error
	Done() <-chan struct{}
	Kind() string
}

var (
	_ Conn = (*Link)(nil)
	_ Conn = (*RelayLink)(nil)
)
