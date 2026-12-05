package rtc

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/relay"
	"github.com/koulaxizis/waymark/app/internal/secure"
)

// page is the browser side of the relay channel, as remote.js runs it.
type page struct {
	ws         *websocket.Conn
	send, recv interface {
		Seal(dst, nonce, plaintext, ad []byte) []byte
		Open(dst, nonce, ciphertext, ad []byte) ([]byte, error)
	}
	sctr, rctr uint64
}

// dialPage joins the room as a browser does: the key rides in a subprotocol.
func dialPage(t *testing.T, url, accessKey string, key []byte, id string, version byte) (*page, error) {
	t.Helper()
	d := websocket.Dialer{Subprotocols: []string{relay.Protocol, "k." + hex.EncodeToString([]byte(accessKey))}}
	ws, resp, err := d.Dial(url+"/r/"+relayRoom(key)+"?s=a", nil)
	if err != nil {
		return nil, err
	}
	if resp.Header.Get("Sec-Websocket-Protocol") != relay.Protocol {
		t.Fatalf("relay answered protocol %q", resp.Header.Get("Sec-Websocket-Protocol"))
	}
	nP := make([]byte, 16)
	rand.Read(nP)
	m1 := append(append(append([]byte("WMR1"), version), nP...), id...)
	if err := ws.WriteMessage(websocket.BinaryMessage, m1); err != nil {
		return nil, err
	}
	ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, m2, err := ws.ReadMessage()
	if err != nil {
		return nil, err
	}
	nA := m2[:16]
	if !secure.Equal(m2[16:], secure.MAC(key, []byte("wm-b-relay-agent"), nP, nA)) {
		t.Fatal("the Agent did not prove the key")
	}
	ws.WriteMessage(websocket.BinaryMessage, secure.MAC(key, []byte("wm-b-relay-page"), nP, nA))
	return &page{ws: ws,
		send: gcm(secure.MAC(key, []byte("wm-b-relay-p2a"), nP, nA)),
		recv: gcm(secure.MAC(key, []byte("wm-b-relay-a2p"), nP, nA))}, nil
}

func (p *page) write(b []byte) error {
	box := p.send.Seal(nil, ctrNonce(p.sctr), b, nil)
	p.sctr++
	return p.ws.WriteMessage(websocket.BinaryMessage, box)
}

func (p *page) read() ([]byte, error) {
	_, box, err := p.ws.ReadMessage()
	if err != nil {
		return nil, err
	}
	b, err := p.recv.Open(nil, ctrNonce(p.rctr), box, nil)
	p.rctr++
	return b, err
}

func newRelay(t *testing.T, accessKey string) (string, func()) {
	srv := httptest.NewServer(relay.Handler(accessKey))
	return "ws" + strings.TrimPrefix(srv.URL, "http"), srv.Close
}

func TestPageOverRelay(t *testing.T) {
	url, stop := newRelay(t, "secret key")
	defer stop()
	key := make([]byte, 32)
	rand.Read(key)
	cfg := relay.Config{URL: url, Key: "secret key", Room: relayRoom(key)}
	quit := make(chan struct{})
	defer close(quit)
	got := make(chan *RelayLink, 1)
	go func() {
		if rl, err := waitRelay(cfg, key, "page-1", quit); err == nil {
			got <- rl
		}
	}()
	var p *page
	var err error
	for i := 0; i < 50; i++ { // the Agent's socket may not be waiting yet
		if p, err = dialPage(t, url, "secret key", key, "page-1", byte(proto.Version)); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	var rl *RelayLink
	select {
	case rl = <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("the Agent never got the page")
	}
	defer rl.Close()
	if err := p.write([]byte(`{"t":"cmd","cmd":"ping"}`)); err != nil {
		t.Fatal(err)
	}
	rl.SetReadDeadline(time.Now().Add(5 * time.Second))
	b, err := rl.Recv()
	if err != nil || !bytes.Contains(b, []byte(`"ping"`)) {
		t.Fatalf("agent got %q, %v", b, err)
	}
	if err := rl.Send(map[string]string{"t": "ok"}); err != nil {
		t.Fatal(err)
	}
	b, err = p.read()
	if err != nil || string(b) != `{"t":"ok"}` {
		t.Fatalf("page got %q, %v", b, err)
	}
	// A replayed box ends the link: the counter has moved on.
	box := p.send.Seal(nil, ctrNonce(0), []byte(`{"t":"cmd","cmd":"pres.next"}`), nil)
	p.ws.WriteMessage(websocket.BinaryMessage, box)
	select {
	case <-rl.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("a replayed box was taken")
	}
}

func TestRelayRefusesWrongPage(t *testing.T) {
	url, stop := newRelay(t, "")
	defer stop()
	key, other := make([]byte, 32), make([]byte, 32)
	rand.Read(key)
	rand.Read(other)
	cfg := relay.Config{URL: url, Room: relayRoom(key)}
	quit := make(chan struct{})
	defer close(quit)
	got := make(chan *RelayLink, 1)
	go func() {
		if rl, err := waitRelay(cfg, key, "page-1", quit); err == nil {
			got <- rl
		}
	}()
	time.Sleep(200 * time.Millisecond)
	// Right room, wrong key: the page cannot check the Agent's proof, and
	// the Agent never accepts its own.
	d := websocket.Dialer{}
	ws, _, err := d.Dial(url+"/r/"+relayRoom(key)+"?s=a", nil)
	if err != nil {
		t.Fatal(err)
	}
	nP := make([]byte, 16)
	ws.WriteMessage(websocket.BinaryMessage, append(append([]byte("WMR1"), byte(proto.Version)), append(nP, "page-1"...)...))
	ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, m2, err := ws.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	ws.WriteMessage(websocket.BinaryMessage, secure.MAC(other, []byte("wm-b-relay-page"), nP, m2[:16]))
	select {
	case <-got:
		t.Fatal("a page without the key got in")
	case <-time.After(700 * time.Millisecond):
	}
}

func TestSetRelay(t *testing.T) {
	r := &Resume{key: make([]byte, 32)}
	r.SetRelay("relay.example.workers.dev", "k")
	c := r.relayCfg()
	if c == nil || c.URL != "wss://relay.example.workers.dev" || c.Room != relayRoom(r.key) {
		t.Fatalf("got %+v", c)
	}
	r.SetRelay("", "")
	if r.relayCfg() != nil {
		t.Fatal("an empty relay stays set")
	}
}
