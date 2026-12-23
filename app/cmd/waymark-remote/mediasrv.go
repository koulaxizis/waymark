package main

import (
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
)

// mediaServer serves the open video to this window's own player on the
// loopback address only. The system web view on Linux (WebKitGTK) cannot
// play a video from the app's own URL scheme, so the built-in player takes
// it from here on every system (Proposal 17). Each video gets a new random
// path; nothing else is served and nothing leaves this computer.
type mediaServer struct {
	mu   sync.Mutex
	ln   net.Listener
	path string // "/v/<token>/<name>"
	file string
}

var media mediaServer

// serve makes file the one video served and returns its address.
func (m *mediaServer) serve(file string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ln == nil {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
		m.ln = ln
		go http.Serve(ln, http.HandlerFunc(m.handle))
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	ext := ""
	if i := strings.LastIndexByte(file, '.'); i >= 0 {
		ext = strings.ToLower(file[i:])
	}
	m.path, m.file = "/v/"+hex.EncodeToString(b)+"/video"+ext, file
	return "http://" + m.ln.Addr().String() + m.path, nil
}

// host is the address the player uses ("127.0.0.1:port").
func (m *mediaServer) host() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ln == nil {
		return ""
	}
	return m.ln.Addr().String()
}

// stop stops serving the video (the listener stays for the next one).
func (m *mediaServer) stop() {
	m.mu.Lock()
	m.path, m.file = "", ""
	m.mu.Unlock()
}

func (m *mediaServer) handle(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	path, file := m.path, m.file
	m.mu.Unlock()
	// Only this window's player asks, by the loopback address itself: a
	// page that reached this port through another host name (DNS
	// rebinding) is turned away.
	if path == "" || r.URL.Path != path || (r.Method != http.MethodGet && r.Method != http.MethodHead) || r.Host != m.host() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", viewerMime(file))
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, file) // answers Range requests: the video can seek
}
