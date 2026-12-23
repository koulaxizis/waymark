// Package screen takes a picture of a display for the Controller's Screen tab
// (Waymark Remote 0.2): a JPEG, scaled down, a few times a second. It needs
// no admin rights on Windows; macOS asks once for Screen Recording; Linux
// needs X11 (a Wayland session gives an error the Controller shows).
package screen

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"

	"github.com/kbinani/screenshot"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// Quality of the JPEG: text on slides stays readable at 1280 px.
const Quality = 60

// Capture takes display n (from 0) and scales it to at most width pixels.
func Capture(n, width int) (proto.Screen, error) {
	count := screenshot.NumActiveDisplays()
	if count == 0 {
		return proto.Screen{}, errors.New("no display to show")
	}
	if n < 0 || n >= count {
		n = 0
	}
	img, err := screenshot.CaptureDisplay(n)
	if err != nil {
		return proto.Screen{}, err
	}
	return Encode(img, width, n, count)
}

// Grab takes display n (from 0) at full size for the live picture of full
// control (0.3), and says how many displays there are.
func Grab(n int) (image.Image, int, error) {
	count := screenshot.NumActiveDisplays()
	if count == 0 {
		return nil, 0, errors.New("no display to show")
	}
	if n < 0 || n >= count {
		return nil, count, errors.New("no such display")
	}
	img, err := screenshot.CaptureDisplay(n)
	if err != nil {
		return nil, count, err
	}
	return img, count, nil
}

// Displays gives the size of each display, the main one first, for the
// presentation check: slides of another shape show with black bars.
func Displays() [][2]int {
	n := screenshot.NumActiveDisplays()
	out := make([][2]int, 0, n)
	for i := 0; i < n; i++ {
		b := screenshot.GetDisplayBounds(i)
		out = append(out, [2]int{b.Dx(), b.Dy()})
	}
	return out
}

// Encode scales img down to width and makes the JPEG.
func Encode(img image.Image, width, n, count int) (proto.Screen, error) {
	if width <= 0 || width > proto.ScreenMaxWidth {
		width = proto.ScreenMaxWidth
	}
	small := Scale(img, width)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, small, &jpeg.Options{Quality: Quality}); err != nil {
		return proto.Screen{}, err
	}
	b := small.Bounds()
	return proto.Screen{Image: buf.Bytes(), Mime: "image/jpeg", W: b.Dx(), H: b.Dy(), Display: n, Displays: count}, nil
}

// Scale shrinks img to at most width pixels wide by averaging boxes of
// pixels, which keeps thin text legible better than skipping pixels.
func Scale(img image.Image, width int) image.Image {
	src := img.Bounds()
	sw, sh := src.Dx(), src.Dy()
	if sw <= width || sw == 0 {
		return img
	}
	dw := width
	dh := sh * dw / sw
	if dh < 1 {
		dh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	rgba, _ := img.(*image.RGBA)
	for y := 0; y < dh; y++ {
		y0, y1 := y*sh/dh, (y+1)*sh/dh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < dw; x++ {
			x0, x1 := x*sw/dw, (x+1)*sw/dw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, n uint32
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					if rgba != nil {
						i := rgba.PixOffset(src.Min.X+xx, src.Min.Y+yy)
						r += uint32(rgba.Pix[i])
						g += uint32(rgba.Pix[i+1])
						b += uint32(rgba.Pix[i+2])
					} else {
						cr, cg, cb, _ := img.At(src.Min.X+xx, src.Min.Y+yy).RGBA()
						r += cr >> 8
						g += cg >> 8
						b += cb >> 8
					}
					n++
				}
			}
			o := dst.PixOffset(x, y)
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = uint8(r/n), uint8(g/n), uint8(b/n), 255
		}
	}
	return dst
}
