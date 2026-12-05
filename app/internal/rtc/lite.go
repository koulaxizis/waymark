package rtc

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
)

// The direct way for Agent Lite (0.2): the page is on the relay and sends a
// WebRTC offer inside the encrypted channel; the Controller answers the same
// way. The offer and answer carry the DTLS fingerprints, so the channel that
// opens is the page's and no one else's. On it the page runs the usual
// "resume" handshake, and the Controller takes it like any other path.

// LiteOfferMax bounds the size of an offer.
const LiteOfferMax = 64 << 10

// AnswerLite answers an Agent Lite offer. When the page's data channel
// opens, serve gets it as a stream; the peer connection closes with it, or
// after open if nothing opens.
func AnswerLite(offer string, serve func(net.Conn), open time.Duration) (string, error) {
	if len(offer) == 0 || len(offer) > LiteOfferMax {
		return "", errors.New("bad offer")
	}
	se := baseSettings()
	// Chrome and Edge hide host addresses behind mDNS names unless the page
	// may use the camera, so the Controller must look those names up.
	se.SetICEMulticastDNSMode(ice.MulticastDNSModeQueryOnly)
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return "", err
	}
	opened := make(chan struct{})
	var once sync.Once
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		// Messages are taken from the start: the page sends its hello as
		// soon as the channel opens.
		c := newDCConn(pc, dc)
		dc.OnOpen(func() {
			once.Do(func() {
				close(opened)
				c.setLocal()
				serve(c)
			})
		})
	})
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			pc.Close()
		}
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		pc.Close()
		return "", err
	}
	ans, err := pc.CreateAnswer(nil)
	if err != nil {
		pc.Close()
		return "", err
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(ans); err != nil {
		pc.Close()
		return "", err
	}
	select {
	case <-gathered:
	case <-time.After(3 * time.Second):
	}
	go func() {
		select {
		case <-opened:
		case <-time.After(open):
			pc.Close()
		}
	}()
	return pc.LocalDescription().SDP, nil
}

// dcConn is a data channel as a byte stream: the secure framing on top
// does not care where messages begin and end.
type dcConn struct {
	pc    *webrtc.PeerConnection
	dc    *webrtc.DataChannel
	local net.Addr
	mu    sync.Mutex
	buf   []byte
	in    chan []byte
	done  chan struct{}
	once  sync.Once
	rdl   time.Time
	wake  chan struct{}
}

func newDCConn(pc *webrtc.PeerConnection, dc *webrtc.DataChannel) *dcConn {
	c := &dcConn{pc: pc, dc: dc, in: make(chan []byte, 256), done: make(chan struct{}), wake: make(chan struct{}, 1)}
	c.local = &net.UDPAddr{}
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		select {
		case c.in <- append([]byte(nil), m.Data...):
		case <-c.done:
		}
	})
	dc.OnClose(func() { c.Close() })
	return c
}

// setLocal takes the local address of the path ICE chose; pathOf on the
// Controller reads the kind of network from it.
func (c *dcConn) setLocal() {
	sp, err := c.pc.SCTP().Transport().ICETransport().GetSelectedCandidatePair()
	if err != nil || sp == nil {
		return
	}
	if ip := net.ParseIP(sp.Local.Address); ip != nil {
		c.mu.Lock()
		c.local = &net.TCPAddr{IP: ip, Port: int(sp.Local.Port)}
		c.mu.Unlock()
	}
}

func (c *dcConn) Read(p []byte) (int, error) {
	for {
		c.mu.Lock()
		if len(c.buf) > 0 {
			n := copy(p, c.buf)
			c.buf = c.buf[n:]
			c.mu.Unlock()
			return n, nil
		}
		dl := c.rdl
		c.mu.Unlock()
		var timer <-chan time.Time
		var t *time.Timer
		if !dl.IsZero() {
			d := time.Until(dl)
			if d <= 0 {
				return 0, ErrTimeout
			}
			t = time.NewTimer(d)
			timer = t.C
		}
		select {
		case b := <-c.in:
			if t != nil {
				t.Stop()
			}
			n := copy(p, b)
			if n < len(b) {
				c.mu.Lock()
				c.buf = append(c.buf, b[n:]...)
				c.mu.Unlock()
			}
			return n, nil
		case <-c.done:
			if t != nil {
				t.Stop()
			}
			return 0, io.EOF
		case <-c.wake:
			// The deadline changed: wait again with the new one.
			if t != nil {
				t.Stop()
			}
		case <-timer:
			return 0, ErrTimeout
		}
	}
}

func (c *dcConn) Write(p []byte) (int, error) {
	select {
	case <-c.done:
		return 0, net.ErrClosed
	default:
	}
	// Frames of up to 1 MB go in pieces the browser takes.
	for off := 0; off < len(p); off += 16 << 10 {
		end := min(off+16<<10, len(p))
		if err := c.dc.Send(p[off:end]); err != nil {
			c.Close()
			return off, err
		}
	}
	return len(p), nil
}

func (c *dcConn) Close() error {
	c.once.Do(func() {
		close(c.done)
		c.dc.Close()
		c.pc.Close()
	})
	return nil
}

func (c *dcConn) LocalAddr() net.Addr {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.local
}
func (c *dcConn) RemoteAddr() net.Addr { return &net.UDPAddr{} }
func (c *dcConn) SetDeadline(t time.Time) error {
	c.SetReadDeadline(t)
	return nil
}
func (c *dcConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.rdl = t
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
	return nil
}
func (c *dcConn) SetWriteDeadline(time.Time) error { return nil }
