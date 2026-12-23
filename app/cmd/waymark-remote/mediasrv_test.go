package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMediaServer(t *testing.T) {
	f := filepath.Join(t.TempDir(), "talk.mp4")
	os.WriteFile(f, []byte("0123456789"), 0o644)
	var m mediaServer
	url, err := m.serve(f)
	if err != nil {
		t.Fatal(err)
	}
	get := func(u, host, rng string) (int, string) {
		req, _ := http.NewRequest("GET", u, nil)
		if host != "" {
			req.Host = host
		}
		if rng != "" {
			req.Header.Set("Range", rng)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("served to other origins")
		}
		b := make([]byte, 64)
		n, _ := res.Body.Read(b)
		return res.StatusCode, string(b[:n])
	}
	if c, body := get(url, "", "bytes=2-4"); c != http.StatusPartialContent || body != "234" {
		t.Fatalf("range: %d %q", c, body)
	}
	if c, _ := get(url, "evil.example:80", ""); c != http.StatusNotFound {
		t.Fatalf("other host name: %d", c)
	}
	base := url[:strings.LastIndex(url, "/v/")]
	if c, _ := get(base+"/v/0000/video.mp4", "", ""); c != http.StatusNotFound {
		t.Fatalf("wrong token: %d", c)
	}
	m.stop()
	if c, _ := get(url, "", ""); c != http.StatusNotFound {
		t.Fatalf("after stop: %d", c)
	}
}
