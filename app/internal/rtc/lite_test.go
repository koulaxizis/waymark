package rtc

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// TestAnswerLite plays the Agent Lite page: it offers a data channel, takes
// the answer, and checks that bytes cross both ways as one stream.
func TestAnswerLite(t *testing.T) {
	se := baseSettings()
	pc, err := webrtc.NewAPI(webrtc.WithSettingEngine(se)).NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	dc, err := pc.CreateDataChannel("waymark", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan []byte, 16)
	dc.OnMessage(func(m webrtc.DataChannelMessage) { got <- m.Data })
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	g := webrtc.GatheringCompletePromise(pc)
	pc.SetLocalDescription(offer)
	<-g

	served := make(chan net.Conn, 1)
	if _, err := AnswerLite("", nil, time.Second); err == nil {
		t.Error("an empty offer was answered")
	}
	ans, err := AnswerLite(pc.LocalDescription().SDP, func(c net.Conn) { served <- c }, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: ans}); err != nil {
		t.Fatal(err)
	}
	opened := make(chan struct{})
	dc.OnOpen(func() {
		close(opened)
		dc.Send([]byte("hel"))
		dc.Send([]byte("lo"))
	})
	var c net.Conn
	select {
	case c = <-served:
	case <-time.After(10 * time.Second):
		t.Fatal("the data channel did not open")
	}
	<-opened
	defer c.Close()

	// A deadline set before a read must not end the read early.
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	b := make([]byte, 5)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "hello" {
		t.Fatalf("read %q %v", b, err)
	}
	c.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if _, err := c.Read(b); err == nil {
		t.Error("no timeout")
	}

	// A large write arrives whole, in pieces the browser takes.
	big := bytes.Repeat([]byte("waymark "), 8000)
	if _, err := c.Write(big); err != nil {
		t.Fatal(err)
	}
	var all []byte
	for len(all) < len(big) {
		select {
		case m := <-got:
			if len(m) > 16<<10 {
				t.Fatalf("piece of %d bytes", len(m))
			}
			all = append(all, m...)
		case <-time.After(5 * time.Second):
			t.Fatalf("got %d of %d bytes", len(all), len(big))
		}
	}
	if !bytes.Equal(all, big) {
		t.Error("write arrived changed")
	}
	if c.LocalAddr() == nil {
		t.Error("no local address")
	}
}
