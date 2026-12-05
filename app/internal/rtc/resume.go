package rtc

import (
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/koulaxizis/waymark/app/internal/code"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/relay"
	"github.com/koulaxizis/waymark/app/internal/secure"
)

// ResumeLife is how long a paired page can come back without a new QR, the
// same as a pairing of flow A.
const ResumeLife = 24 * time.Hour

// Resume lets a paired page come back after its connection failed for good
// (Wi-Fi gone for over 30 s, a new address, a reload): the page rebuilds the
// offer from what it kept and the resume key it got at pairing, and the
// Agent waits on the same UDP port with the same certificate. No QR, no
// check number, no question to the presenter: the key proves it is the page
// that was accepted (Proposal 13).
//
// When this laptop's firewall drops the page's packets (a Windows "Public"
// network), the page shows a return code after a few tries; typed on the
// Agent it opens the way as at pairing.
type Resume struct {
	ID    string
	Until time.Time

	key   []byte
	cert  webrtc.Certificate
	fp    []byte
	port  int
	codes chan *net.UDPAddr
	mu    sync.Mutex

	relay *relay.Config // the page's relay, when it sent one (0.1.2)
	// next is a direct link that came while the page was on the relay: the
	// relay link is closed and the next Wait returns this one.
	next *Link
}

// SetRelay takes the relay the page uses when no network reaches the Agent.
// The room comes from the resume key, so the page does not send it.
func (r *Resume) SetRelay(url, key string) {
	c := &relay.Config{URL: relay.CleanURL(url), Key: key, Room: relayRoom(r.key)}
	r.mu.Lock()
	if c.Valid() {
		r.relay = c
	} else {
		r.relay = nil
	}
	r.mu.Unlock()
}

func (r *Resume) relayCfg() *relay.Config {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.relay == nil {
		return nil
	}
	c := *r.relay
	return &c
}

// Port is the UDP port the page comes back to.
func (r *Resume) Port() int { return r.port }

// TryCode takes a return code typed on the Agent. It reports whether the
// code belongs to this page; the waiting Wait then opens the way to it.
func (r *Resume) TryCode(s string) bool {
	ip, port, err := code.ParseReturnCode(r.key, s)
	if err != nil {
		return false
	}
	select {
	case r.codes <- &net.UDPAddr{IP: ip, Port: port}:
	default:
	}
	return true
}

// Wait blocks until the page is back, the resume time is over, or stop is
// closed, and returns the new link. With a relay set, or a Bluetooth door
// open, the page may come back over it too; it then moves to a direct link
// as soon as one opens.
func (r *Resume) Wait(stop <-chan struct{}) (Conn, error) {
	r.mu.Lock()
	if l := r.next; l != nil {
		r.next = nil
		r.mu.Unlock()
		select {
		case <-l.Done():
		default:
			return l, nil
		}
	} else {
		r.mu.Unlock()
	}
	// The relay and Bluetooth (0.2) bring the page back as a boxed link;
	// the first way that works wins.
	var relayed chan *RelayLink
	cfg, door := r.relayCfg(), currentBT()
	if cfg != nil || door != nil {
		relayed = make(chan *RelayLink, 1)
		rstop := make(chan struct{})
		defer close(rstop)
		if cfg != nil {
			go func() {
				if rl, err := waitRelay(*cfg, r.key, r.ID, rstop); err == nil {
					select {
					case relayed <- rl:
					case <-rstop:
						rl.Close()
					}
				}
			}()
		}
		if door != nil {
			btch, done := door.expect(r.ID, r.key)
			defer done()
			go func() {
				select {
				case l := <-btch:
					select {
					case relayed <- l:
					case <-rstop:
						l.Close()
					}
				case <-rstop:
				}
			}()
		}
	}
	for {
		if time.Now().After(r.Until) {
			return nil, errors.New("resume time over: the page needs a new QR")
		}
		select {
		case <-stop:
			return nil, errors.New("stopped")
		default:
		}
		l, rl, err := r.once(stop, relayed)
		if rl != nil {
			go r.watchDirect(rl)
			return rl, nil
		}
		if err == nil {
			return l, nil
		}
		select {
		case <-stop:
			return nil, errors.New("stopped")
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// watchDirect keeps waiting on the UDP port while the page is on the relay.
// A page that finds the Agent again on a network comes back directly: its
// link is kept for the next Wait and the relay link is closed, so the Agent
// sees one short drop, as when a cable comes back.
func (r *Resume) watchDirect(rl *RelayLink) {
	for {
		select {
		case <-rl.Done():
			return
		default:
		}
		if time.Now().After(r.Until) {
			return
		}
		l, _, err := r.once(rl.Done(), nil)
		if err != nil {
			continue
		}
		r.mu.Lock()
		old := r.next
		r.next = l
		r.mu.Unlock()
		if old != nil {
			old.Close()
		}
		rl.Close()
		return
	}
}

// once is one wait for the page on a fresh socket and connection. A page
// that comes in over the relay first wins instead.
func (r *Resume) once(stop <-chan struct{}, relayed <-chan *RelayLink) (*Link, *RelayLink, error) {
	udp, _, err := listenUDP(r.port)
	if err != nil {
		select {
		case <-stop:
			return nil, nil, err
		case rl := <-relayed:
			return nil, rl, nil
		case <-time.After(time.Second):
			return nil, nil, err
		}
	}
	ap, err := newAgentPC(udp, r.key, r.cert)
	if err != nil {
		udp.Close()
		return nil, nil, err
	}
	ok := false
	defer func() {
		if !ok {
			ap.close()
			udp.Close()
		}
	}()
	done := make(chan struct{})
	defer close(done)
	var sr sniffResult
	for got := false; !got; {
		select {
		case <-stop:
			return nil, nil, errors.New("stopped")
		case to := <-r.codes:
			go punchTo(udp, to, done)
		case sr = <-ap.sniff.found:
			got = true
		case rl := <-relayed:
			return nil, rl, nil
		case <-time.After(time.Minute):
			return nil, nil, errors.New("no page yet") // a fresh socket now and then
		}
	}
	link := newLink(ap, udp, sr.from)
	if err := ap.answer(sr); err != nil {
		return nil, nil, err
	}
	select {
	case <-link.opened:
	case <-time.After(15 * time.Second):
		return nil, nil, errors.New("the channel did not open")
	}
	link.SetReadDeadline(time.Now().Add(10 * time.Second))
	raw, err := link.Recv()
	if err != nil {
		return nil, nil, errors.New("no resume hello")
	}
	var h struct {
		T   string `json:"t"`
		V   int    `json:"v"`
		ID  string `json:"id"`
		FP  string `json:"fp"`
		MAC string `json:"mac"`
	}
	json.Unmarshal(raw, &h)
	pageFP, _ := secure.UnB64(h.FP)
	mac, _ := secure.UnB64(h.MAC)
	if h.T != "resume" || h.ID != r.ID || !secure.Equal(mac, secure.MAC(r.key, []byte("wm-b-resume"), pageFP, r.fp)) {
		return nil, nil, errors.New("not the paired page")
	}
	if !secure.Equal(ap.remoteFP(), pageFP) {
		return nil, nil, errors.New("the page's certificate does not match its hello")
	}
	if h.V != proto.Version {
		link.Send(map[string]any{"t": "err", "code": proto.ErrVersion, "err": "update the page"})
		return nil, nil, errors.New("page protocol differs")
	}
	if err := link.Send(map[string]any{"t": "resumed", "mac": secure.B64(secure.MAC(r.key, []byte("wm-b-resumed"), pageFP, r.fp))}); err != nil {
		return nil, nil, err
	}
	link.SetReadDeadline(time.Time{})
	ok = true
	return link, nil, nil
}

func punchTo(udp *net.UDPConn, to *net.UDPAddr, done <-chan struct{}) {
	t := time.NewTicker(300 * time.Millisecond)
	defer t.Stop()
	for i := 0; i < 300; i++ {
		udp.WriteTo(stunIndication(), to)
		select {
		case <-done:
			return
		case <-t.C:
		}
	}
}
