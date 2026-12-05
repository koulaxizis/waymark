package rtc

import (
	"bytes"
	"crypto/rand"
	"net"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/secure"
)

// btPage is the Android app's side of the Bluetooth stream, as the app's
// Java bridge and remote.js run it together: framed messages, then the
// relay handshake and boxes.
type btPage struct {
	fc         *frameConn
	send, recv interface {
		Seal(dst, nonce, plaintext, ad []byte) []byte
		Open(dst, nonce, ciphertext, ad []byte) ([]byte, error)
	}
	sctr, rctr uint64
}

func dialBT(t *testing.T, addr string, key []byte, id string) (*btPage, error) {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	fc := &frameConn{Conn: c}
	nP := make([]byte, 16)
	rand.Read(nP)
	fc.Write(append(append(append([]byte("WMR1"), byte(proto.Version)), nP...), id...))
	fc.SetReadDeadline(time.Now().Add(5 * time.Second))
	m2, err := fc.ReadMessage()
	if err != nil {
		c.Close()
		return nil, err
	}
	nA := m2[:16]
	if !secure.Equal(m2[16:], secure.MAC(key, []byte("wm-b-relay-agent"), nP, nA)) {
		t.Fatal("the Agent did not prove the key")
	}
	fc.Write(secure.MAC(key, []byte("wm-b-relay-page"), nP, nA))
	fc.SetReadDeadline(time.Time{})
	return &btPage{fc: fc,
		send: gcm(secure.MAC(key, []byte("wm-b-relay-p2a"), nP, nA)),
		recv: gcm(secure.MAC(key, []byte("wm-b-relay-a2p"), nP, nA))}, nil
}

// A TCP socket stands in for RFCOMM: both are streams.
func openTestDoor(t *testing.T) *BTDoor {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	d := OpenBTDoor(ln, ln.Addr().String())
	t.Cleanup(func() { d.Close() })
	return d
}

func TestPageOverBluetooth(t *testing.T) {
	d := openTestDoor(t)
	if BTAddr() != d.addr {
		t.Fatalf("door address %q", BTAddr())
	}
	key := make([]byte, 32)
	rand.Read(key)
	ch, done := d.expect("page-1", key)
	defer done()
	p, err := dialBT(t, d.addr, key, "page-1")
	if err != nil {
		t.Fatal(err)
	}
	var l *RelayLink
	select {
	case l = <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("the Agent never got the page")
	}
	defer l.Close()
	if l.Kind() != "bluetooth" {
		t.Fatalf("kind %q", l.Kind())
	}
	p.fc.Write(p.send.Seal(nil, ctrNonce(p.sctr), []byte(`{"t":"cmd","cmd":"ping"}`), nil))
	p.sctr++
	l.SetReadDeadline(time.Now().Add(5 * time.Second))
	if b, err := l.Recv(); err != nil || !bytes.Contains(b, []byte("ping")) {
		t.Fatalf("agent got %q %v", b, err)
	}
	l.Send(map[string]string{"t": "ok"})
	box, err := p.fc.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if b, err := p.recv.Open(nil, ctrNonce(p.rctr), box, nil); err != nil || string(b) != `{"t":"ok"}` {
		t.Fatalf("page got %q %v", b, err)
	}
}

func TestBluetoothRefuses(t *testing.T) {
	d := openTestDoor(t)
	key := make([]byte, 32)
	rand.Read(key)
	// Nobody waits under this id.
	if _, err := dialBT(t, d.addr, key, "nobody"); err == nil {
		t.Fatal("a page nobody waits for got in")
	}
	// The right id with the wrong key cannot finish.
	ch, done := d.expect("page-2", key)
	defer done()
	other := make([]byte, 32)
	rand.Read(other)
	c, _ := net.Dial("tcp", d.addr)
	fc := &frameConn{Conn: c}
	nP := make([]byte, 16)
	fc.Write(append(append(append([]byte("WMR1"), byte(proto.Version)), nP...), "page-2"...))
	m2, err := fc.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	fc.Write(secure.MAC(other, []byte("wm-b-relay-page"), nP, m2[:16]))
	select {
	case <-ch:
		t.Fatal("a page without the key got in")
	case <-time.After(300 * time.Millisecond):
	}
	// A huge length is refused before it is read.
	c2, _ := net.Dial("tcp", d.addr)
	c2.Write([]byte{0xff, 0xff, 0xff, 0xff})
	c2.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := c2.Read(make([]byte, 1)); err == nil {
		t.Fatal("the door kept a stream with a huge message")
	}
}
