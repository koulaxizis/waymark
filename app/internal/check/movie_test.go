package check

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// movieFile is mp4() with a tkhd of the given size in the video track.
func movieFile(codec string, w, h int) []byte {
	tkhd := make([]byte, 84) // version 0
	binary.BigEndian.PutUint32(tkhd[76:], uint32(w)<<16)
	binary.BigEndian.PutUint32(tkhd[80:], uint32(h)<<16)
	entry := make([]byte, 16)
	binary.BigEndian.PutUint32(entry[4:], 1)
	binary.BigEndian.PutUint32(entry[8:], 8)
	copy(entry[12:], codec)
	trak := box("trak", box("tkhd", tkhd), box("mdia", box("minf", box("stbl", box("stsd", entry)))))
	return append(box("ftyp", []byte("isom")), box("moov", trak)...)
}

func codes(c proto.Check) map[string]string {
	out := map[string]string{}
	for _, it := range c.Items {
		out[it.Code] = it.Level
	}
	return out
}

func TestMovies(t *testing.T) {
	dir := t.TempDir()
	put := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, b, 0o644)
		return p
	}
	win := Env{GOOS: "windows"}
	cases := []struct {
		name string
		data []byte
		want map[string]string
	}{
		{"talk.mp4", movieFile("avc1", 1920, 1080), map[string]string{CodeMovieOK: proto.CheckOK}},
		{"big.mp4", movieFile("avc1", 3840, 2160), map[string]string{CodeMovieOK: proto.CheckOK, CodeMovieBig: proto.CheckWarn}},
		{"phone.mp4", movieFile("hvc1", 1920, 1080), map[string]string{CodeMovieHEVC: proto.CheckWarn}},
		{"mac.mov", movieFile("apcn", 1920, 1080), map[string]string{CodeMovieSystem: proto.CheckInfo, CodeMovieProRes: proto.CheckBad}},
		{"clip.webm", []byte("\x1a\x45\xdf\xa3"), map[string]string{CodeMovieOK: proto.CheckOK}},
		{"old.avi", []byte("RIFF"), map[string]string{CodeMovieSystem: proto.CheckInfo}},
		{"odd.mp4", movieFile("vp09", 1280, 720), map[string]string{CodeMovieCodec: proto.CheckInfo}},
	}
	for _, c := range cases {
		p := put(c.name, c.data)
		r, err := Run(p, c.name, win)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got := codes(r)
		for code, level := range c.want {
			if got[code] != level {
				t.Errorf("%s: %s = %q, want %q (all %v)", c.name, code, got[code], level, got)
			}
		}
	}
	m := movieInfo(bytes.NewReader(movieFile("avc1", 3840, 2160)), int64(len(movieFile("avc1", 3840, 2160))))
	if m.w != 3840 || m.h != 2160 || len(m.codecs) != 1 {
		t.Fatalf("movieInfo %+v", m)
	}
}

func TestImages(t *testing.T) {
	dir := t.TempDir()
	var b bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(0, 0, color.White)
	png.Encode(&b, img)
	os.WriteFile(filepath.Join(dir, "1.png"), b.Bytes(), 0o644)
	os.WriteFile(filepath.Join(dir, "2.jpg"), []byte("not a jpeg"), 0o644)
	// A lossless WebP header of 640x480.
	webp := []byte("RIFF\x00\x00\x00\x00WEBPVP8L\x00\x00\x00\x00\x2f")
	bits := uint32(639) | uint32(479)<<14
	webp = append(webp, byte(bits), byte(bits>>8), byte(bits>>16), byte(bits>>24), 0, 0, 0, 0, 0)
	os.WriteFile(filepath.Join(dir, "3.webp"), webp, 0o644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644)
	if w, h, ok := imageSize(filepath.Join(dir, "3.webp")); !ok || w != 640 || h != 480 {
		t.Fatalf("webp %d %d %v", w, h, ok)
	}
	for _, p := range []string{dir, filepath.Join(dir, "1.png")} {
		r, err := Run(p, "pics", Env{})
		if err != nil {
			t.Fatal(err)
		}
		got := codes(r)
		if got[CodeImages] != proto.CheckOK || got[CodeImageBad] != proto.CheckBad {
			t.Fatalf("%s: %+v", p, r.Items)
		}
		if r.Items[0].Code != CodeImageBad {
			t.Fatalf("bad first: %+v", r.Items)
		}
	}
	empty := t.TempDir()
	r, _ := Run(empty, "empty", Env{})
	if codes(r)[CodeImages] != proto.CheckBad {
		t.Fatalf("empty folder: %+v", r.Items)
	}
}
