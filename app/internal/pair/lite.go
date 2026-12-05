package pair

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net"
	"strings"
	"time"

	"github.com/koulaxizis/waymark/app/internal/code"
	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/relay"
	"github.com/koulaxizis/waymark/app/internal/secure"
)

// Agent Lite (Waymark 0.2): a laptop where no exe may run opens
// waymarked.site/remote/lite/ in Chrome or Edge, and the page becomes an
// Agent that holds a folder and shows PDFs. A page cannot listen or open
// TCP, so it reaches this Controller over the relay first (Chris's choice
// of 2026-12-05), then over WebRTC when both are on one network.
//
// The Controller shows a Lite code of 16 characters (80 bits). Both sides
// stretch it with PBKDF2 into a relay room, where this Controller waits, and
// a key, which the two prove with fresh nonces:
//
//	page -> C   {t:"lite", v, name, n: nL}
//	C -> page   {t:"lite2", n: nC, mac: MAC(k, "lite-C", nL, nC), name, role}
//	page -> C   {t:"lite3", mac: MAC(k, "lite-A", nL, nC)}
//
// The pairing key is MAC(k, "lite-key", nL, nC). From there it is a pairing
// like any other: the same check number on both screens, the presenter
// accepts and grants a role, and later the page comes back with "resume"
// in this Controller's own room, which it learns from the address list.
// The relay sees the room and ciphertext; guessing the code from the room
// takes 2^80 PBKDF2 runs.

// LiteIter is the PBKDF2 work per guess, the same in remote/lite/lite.js.
const LiteIter = 200000

// LiteChars is the length of a Lite code.
const LiteChars = 16

// liteState is the Lite code now and what it stretches to.
type liteState struct {
	code string // canonical, no dashes
	room string
	key  []byte
}

// LiteStretch turns a code into its relay room and key.
func LiteStretch(canon string) (room string, key []byte) {
	r, _ := pbkdf2.Key(sha256.New, canon, []byte("waymark-lite-room"), LiteIter, 16)
	k, _ := pbkdf2.Key(sha256.New, canon, []byte("waymark-lite-key"), LiteIter, 32)
	return hex.EncodeToString(r), k
}

// LiteCanon reads a typed Lite code: dashes, spaces and Crockford look-alikes
// are fine. It returns "" when the code is not 16 characters.
func LiteCanon(s string) string {
	v, n, err := code.DecodeCode(s)
	if err != nil || n != LiteChars {
		return ""
	}
	return code.EncodeBits(v, LiteChars)
}

func newLite() *liteState {
	v := new(big.Int).SetBytes(secure.RandBytes(10))
	c := code.EncodeBits(v, LiteChars)
	room, key := LiteStretch(c)
	return &liteState{code: c, room: room, key: key}
}

// LiteCode is the code to type in Agent Lite, grouped, or "" while no relay
// is set: without one a page cannot reach this Controller.
func (l *Listener) LiteCode() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.relay == nil || l.lite == nil {
		return ""
	}
	return code.Group(l.lite.code)
}

// NewLiteCode replaces the Lite code, so the old one stops working.
func (l *Listener) NewLiteCode() {
	s := newLite()
	l.mu.Lock()
	l.lite = s
	l.liteFails = 0
	l.mu.Unlock()
	select {
	case l.liteKick <- struct{}{}:
	default:
	}
	if l.OnCode != nil {
		l.OnCode()
	}
}

// liteLoop keeps one socket waiting in the room of the Lite code now.
func (l *Listener) liteLoop() {
	backoff := time.Second
	for {
		l.mu.Lock()
		cfg, st := l.relay, l.lite
		l.mu.Unlock()
		if cfg == nil || st == nil {
			select {
			case <-l.done:
				return
			case <-l.liteKick:
			case <-l.relayKick2:
			}
			continue
		}
		c := *cfg
		c.Room = st.room
		stop := make(chan struct{})
		got := make(chan struct{})
		go func() {
			select {
			case <-l.done:
			case <-l.liteKick:
			case <-l.relayKick2:
			case <-got:
			}
			close(stop)
		}()
		conn, err := relay.Wait(c, stop)
		close(got)
		select {
		case <-l.done:
			if conn != nil {
				conn.Close()
			}
			return
		default:
		}
		if err != nil {
			select {
			case <-l.done:
				return
			case <-l.liteKick:
				backoff = time.Second
			case <-l.relayKick2:
				backoff = time.Second
			case <-time.After(backoff):
				backoff = min(backoff*2, 30*time.Second)
			}
			continue
		}
		backoff = time.Second
		go l.serveConn(conn)
	}
}

// Serve runs the handshake on a connection that came another way: the data
// channel of an Agent Lite that moved to WebRTC (rtc.AnswerLite).
func (l *Listener) Serve(c net.Conn) { go l.serveConn(c) }

func (l *Listener) pairLite(c net.Conn, h hello) (*Session, error) {
	if h.V != proto.Version {
		secure.WriteJSON(c, hello{T: "err", Code: proto.ErrVersion, Err: fmt.Sprintf("protocol %d, this Controller speaks %d", h.V, proto.Version)})
		return nil, fmt.Errorf("agent lite protocol %d", h.V)
	}
	l.mu.Lock()
	st := l.lite
	l.mu.Unlock()
	nL, err := secure.UnB64(h.N)
	if err != nil || len(nL) != 16 || st == nil {
		return nil, errors.New("lite: bad hello")
	}
	name := strings.TrimSpace(h.Name)
	if name == "" || len(name) > 80 {
		name = "Agent Lite"
	}
	nC := secure.RandBytes(16)
	if err := secure.WriteJSON(c, hello{T: "lite2", N: secure.B64(nC), MAC: secure.B64(secure.MAC(st.key, []byte("lite-C"), nL, nC)), Name: l.Name, Role: l.Role}); err != nil {
		return nil, err
	}
	var h3 hello
	if err := secure.ReadJSON(c, &h3); err != nil {
		return nil, l.liteFail(fmt.Errorf("lite: no key confirmation (wrong code?): %w", err))
	}
	mac, _ := secure.UnB64(h3.MAC)
	if h3.T != "lite3" || !secure.Equal(mac, secure.MAC(st.key, []byte("lite-A"), nL, nC)) {
		return nil, l.liteFail(errors.New("lite: wrong code"))
	}
	// The code is right: it is used up, whatever the presenter answers.
	l.NewLiteCode()
	return l.finishPair(c, secure.MAC(st.key, []byte("lite-key"), nL, nC), name)
}

func (l *Listener) liteFail(err error) error {
	l.mu.Lock()
	l.liteFails++
	n := l.liteFails
	l.mu.Unlock()
	if n >= MaxFails {
		l.NewLiteCode()
	}
	return err
}
