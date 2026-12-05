package screen

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestEncodeScales(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3200, 1800))
	for x := 0; x < 3200; x++ {
		c := color.RGBA{0, 0, 0, 255}
		if x%2 == 0 {
			c = color.RGBA{255, 255, 255, 255}
		}
		for y := 0; y < 1800; y++ {
			img.SetRGBA(x, y, c)
		}
	}
	s, err := Encode(img, 1600, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if s.W != 1600 || s.H != 900 || s.Display != 1 || s.Displays != 2 || s.Mime != "image/jpeg" {
		t.Fatalf("got %dx%d display %d/%d %s", s.W, s.H, s.Display, s.Displays, s.Mime)
	}
	back, err := jpeg.Decode(bytes.NewReader(s.Image))
	if err != nil {
		t.Fatal(err)
	}
	// Stripes one pixel wide average to grey, not to black or white.
	r, _, _, _ := back.At(800, 450).RGBA()
	if v := r >> 8; v < 100 || v > 160 {
		t.Fatalf("box average gave %d, want grey", v)
	}
	if s2, _ := Encode(img, 0, 0, 1); s2.W != 1600 {
		t.Fatalf("default width %d", s2.W)
	}
}

func TestSmallStaysAsIs(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	if Scale(img, 1280) != image.Image(img) {
		t.Fatal("a small screen was scaled")
	}
}
