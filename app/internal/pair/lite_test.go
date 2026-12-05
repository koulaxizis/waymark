package pair

import (
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/relay"
	"github.com/koulaxizis/waymark/app/internal/secure"
)

// litePage plays remote/lite/lite.js: it joins the room of a Lite code and
// runs the page end of the handshake, proving the code with macKey. It
// returns the link, the pairing key and the Controller's answer.
func litePage(t *testing.T, rc relay.Config, key []byte, macKey []byte) (net.Conn, []byte, hello) {
	t.Helper()
	// The relay turns a page away until the Controller waits in the room.
	var c net.Conn
	var h2 hello
	nL := secure.RandBytes(16)
	for i := 0; ; i++ {
		var err error
		c, err = relay.Dial(rc, "a", 5*time.Second)
		if err == nil {
			secure.WriteJSON(c, hello{T: "lite", V: proto.Version, Name: "Lite laptop", N: secure.B64(nL)})
			c.SetReadDeadline(time.Now().Add(10 * time.Second))
			if err = secure.ReadJSON(c, &h2); err == nil {
				break
			}
			c.Close()
		}
		if i == 50 {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	nC, _ := secure.UnB64(h2.N)
	mac, _ := secure.UnB64(h2.MAC)
	if h2.T != "lite2" || !secure.Equal(mac, secure.MAC(key, []byte("lite-C"), nL, nC)) {
		t.Fatalf("Controller did not prove the code: %+v", h2)
	}
	secure.WriteJSON(c, hello{T: "lite3", MAC: secure.B64(secure.MAC(macKey, []byte("lite-A"), nL, nC))})
	return c, secure.MAC(key, []byte("lite-key"), nL, nC), h2
}

func TestLitePairAndResume(t *testing.T) {
	srv := httptest.NewServer(relay.Handler("sesame"))
	defer srv.Close()
	l, err := Listen("Room A", proto.RoleOperator)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	sas := make(chan string, 1)
	l.OnSAS = func(s, name string) { sas <- s + " " + name }
	if l.LiteCode() != "" {
		t.Fatal("a Lite code without a relay")
	}
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	l.SetRelay(url, "sesame")
	code := l.LiteCode()
	if len(code) != 19 {
		t.Fatalf("Lite code %q", code)
	}
	canon := LiteCanon(strings.ToLower(code))
	if canon == "" || LiteCanon("ABCD") != "" {
		t.Fatal("LiteCanon")
	}
	room, key := LiteStretch(canon)
	rc := relay.Config{URL: url, Key: "sesame", Room: room}

	// A page that knows the code pairs.
	c, pk, h2 := litePage(t, rc, key, key)
	if h2.Name != "Room A" || h2.Role != proto.RoleOperator {
		t.Errorf("lite2 says %q as %q", h2.Name, h2.Role)
	}
	sc := secure.NewConn(c, secure.Derive(pk, "session", nil), true)
	if got := <-sas; got != secure.SAS(pk)+" Lite laptop" {
		t.Errorf("SAS %q", got)
	}
	sc.Send(confirmMsg{T: "confirm", ID: pairID(pk), Role: proto.RoleSecretariat})
	s, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != pairID(pk) || s.Role != proto.RoleSecretariat || s.AgentName != "Lite laptop" {
		t.Errorf("session %+v", s)
	}
	if l.LiteCode() == code {
		t.Error("the Lite code was not used up")
	}
	s.Conn.Send(proto.Msg{V: proto.Version, T: proto.TBye})
	if _, err := sc.Recv(); err != nil {
		t.Fatal(err)
	}
	c.Close()

	// It comes back in the Controller's own room, which the address list gives.
	ad := l.Addrs()
	if ad.Relay == nil || ad.Relay.Room == room {
		t.Fatalf("addrs relay %+v", ad.Relay)
	}
	rc2, err := relay.Dial(*ad.Relay, "a", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer rc2.Close()
	conn, err := resumeOn(&Pairing{ID: pairID(pk), Key: pk}, rc2)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := l.Accept()
	if err != nil || !s2.Resumed || s2.ID != s.ID {
		t.Fatalf("resume: %+v %v", s2, err)
	}
	s2.Conn.Send(proto.Msg{V: proto.Version, T: proto.TBye})
	if _, err := conn.Recv(); err != nil {
		t.Fatal(err)
	}
}

func TestLiteWrongKey(t *testing.T) {
	srv := httptest.NewServer(relay.Handler(""))
	defer srv.Close()
	l, err := Listen("Room A", proto.RoleOperator)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	l.SetRelay(url, "")
	code := l.LiteCode()
	room, key := LiteStretch(LiteCanon(code))
	// The room is right but the page cannot prove the key: no pairing, and
	// the code stays until MaxFails.
	c, _, _ := litePage(t, relay.Config{URL: url, Room: room}, key, []byte("not the key"))
	defer c.Close()
	if _, err := l.Accept(); err == nil || !strings.Contains(err.Error(), "wrong code") {
		t.Fatalf("accept: %v", err)
	}
	if l.LiteCode() != code {
		t.Error("one wrong try changed the code")
	}
}
