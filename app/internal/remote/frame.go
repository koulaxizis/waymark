package remote

import (
	"bytes"
	"image"
	"image/draw"
	"image/jpeg"

	"github.com/koulaxizis/waymark/app/internal/proto"
	"github.com/koulaxizis/waymark/app/internal/screen"
)

// TileSize is the side of the squares the Encoder compares, in frame
// pixels. 64 keeps the JPEG blocks aligned and the list short.
const TileSize = 64

// FrameBudget bounds the JPEG bytes of one Frame: with base64 and JSON it
// stays well under the smallest message any path carries (a browser data
// channel, the relay). What does not fit goes in the next Frame (More).
const FrameBudget = 160 << 10

// Encoder turns pictures of one display into Frames that carry only what
// changed since the Controller's last frame. It is used by one session at
// a time and is not safe for concurrent use.
type Encoder struct {
	// Quality of the JPEG tiles, 1 to 100; 0 means 70.
	Quality int
	// Budget overrides FrameBudget when > 0 (tests).
	Budget int

	seq     uint64
	have    *image.RGBA // what the Controller shows after frame seq
	display int
}

// Reset forgets the Controller's picture: the next Frame is a key frame.
func (e *Encoder) Reset() {
	e.have = nil
}

// Next makes the Frame that brings a Controller showing frame base up to
// img. A base other than the last Frame sent (a lost answer, a new
// Controller, another display or size) gives a key frame.
func (e *Encoder) Next(img image.Image, display, displays, width int, base uint64) (proto.Frame, error) {
	if width <= 0 || width > proto.ScreenMaxWidth {
		width = proto.ScreenMaxWidth
	}
	cur := toRGBA(screen.Scale(img, width))
	b := cur.Bounds()
	key := e.have == nil || base == 0 || base != e.seq || display != e.display || e.have.Bounds() != b
	if key {
		e.have = image.NewRGBA(b) // the Controller clears to black
		e.display = display
	}
	f := proto.Frame{Base: base, Key: key, W: b.Dx(), H: b.Dy(), Display: display, Displays: displays}
	if key {
		f.Base = 0
	}
	budget := e.Budget
	if budget <= 0 {
		budget = FrameBudget
	}
	q := e.Quality
	if q <= 0 || q > 100 {
		q = 70
	}
	used := 0
	for _, r := range changed(e.have, cur, key) {
		if used >= budget {
			f.More = true
			break
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, cur.SubImage(r), &jpeg.Options{Quality: q}); err != nil {
			return proto.Frame{}, err
		}
		used += buf.Len()
		f.Tiles = append(f.Tiles, proto.Tile{X: r.Min.X, Y: r.Min.Y, W: r.Dx(), H: r.Dy(), Image: buf.Bytes()})
		draw.Draw(e.have, r, cur, r.Min, draw.Src)
	}
	if len(f.Tiles) > 0 || key {
		e.seq++
	}
	f.Seq = e.seq
	return f, nil
}

// changed lists the rectangles of cur that differ from have, tile by tile,
// with neighbouring changed tiles of a row joined into one strip. With all
// set, every tile counts as changed (a key frame).
func changed(have, cur *image.RGBA, all bool) []image.Rectangle {
	b := cur.Bounds()
	var out []image.Rectangle
	for y := b.Min.Y; y < b.Max.Y; y += TileSize {
		y1 := min(y+TileSize, b.Max.Y)
		start := -1
		for x := b.Min.X; x < b.Max.X; x += TileSize {
			x1 := min(x+TileSize, b.Max.X)
			diff := all || !same(have, cur, image.Rect(x, y, x1, y1))
			if diff && start < 0 {
				start = x
			}
			if !diff && start >= 0 {
				out = append(out, image.Rect(start, y, x, y1))
				start = -1
			}
		}
		if start >= 0 {
			out = append(out, image.Rect(start, y, b.Max.X, y1))
		}
	}
	return out
}

func same(a, b *image.RGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i, j := a.PixOffset(r.Min.X, y), b.PixOffset(r.Min.X, y)
		n := r.Dx() * 4
		if !bytes.Equal(a.Pix[i:i+n], b.Pix[j:j+n]) {
			return false
		}
	}
	return true
}

func toRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok && r.Bounds().Min == (image.Point{}) {
		return r
	}
	b := img.Bounds()
	r := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(r, r.Bounds(), img, b.Min, draw.Src)
	return r
}
