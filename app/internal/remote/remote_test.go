package remote

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

func solid(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{c}, image.Point{}, draw.Src)
	return img
}

// apply draws a Frame the way a Controller does.
func apply(t *testing.T, canvas *image.RGBA, f proto.Frame) *image.RGBA {
	t.Helper()
	if f.Key || canvas == nil {
		canvas = image.NewRGBA(image.Rect(0, 0, f.W, f.H))
	}
	for _, tl := range f.Tiles {
		img, err := jpeg.Decode(bytes.NewReader(tl.Image))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != tl.W || img.Bounds().Dy() != tl.H {
			t.Fatalf("tile %dx%d says %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), tl.W, tl.H)
		}
		draw.Draw(canvas, image.Rect(tl.X, tl.Y, tl.X+tl.W, tl.Y+tl.H), img, img.Bounds().Min, draw.Src)
	}
	return canvas
}

func TestEncoderTiles(t *testing.T) {
	var e Encoder
	scr := solid(300, 130, color.RGBA{200, 0, 0, 255})
	f, err := e.Next(scr, 0, 1, 0, 0)
	if err != nil || !f.Key || f.W != 300 || f.H != 130 || f.More {
		t.Fatalf("key %+v %v", f.Key, err)
	}
	// 300x130 in 64 px tiles: 3 rows, each one full-width strip.
	if len(f.Tiles) != 3 || f.Tiles[0].W != 300 || f.Tiles[2].H != 2 {
		t.Fatalf("strips %+v", f.Tiles)
	}
	canvas := apply(t, nil, f)
	same, _ := e.Next(scr, 0, 1, 0, f.Seq)
	if same.Key || len(same.Tiles) != 0 || same.Seq != f.Seq {
		t.Fatalf("unchanged screen sent tiles")
	}
	// Two changed squares far apart in one row: two strips.
	scr2 := solid(300, 130, color.RGBA{200, 0, 0, 255})
	green := &image.Uniform{color.RGBA{0, 255, 0, 255}}
	draw.Draw(scr2, image.Rect(2, 66, 18, 82), green, image.Point{}, draw.Src)
	draw.Draw(scr2, image.Rect(282, 66, 298, 82), green, image.Point{}, draw.Src)
	d, _ := e.Next(scr2, 0, 1, 0, f.Seq)
	if d.Key || len(d.Tiles) != 2 || d.Base != f.Seq || d.Seq != f.Seq+1 {
		t.Fatalf("diff %+v", d)
	}
	canvas = apply(t, canvas, d)
	r, g, _, _ := canvas.At(290, 74).RGBA()
	if g>>8 < 128 || r>>8 > 128 {
		t.Fatalf("pixel not updated: %d %d", r>>8, g>>8)
	}
	// A base the Encoder did not send: a fresh key frame.
	k, _ := e.Next(scr2, 0, 1, 0, 999)
	if !k.Key {
		t.Fatal("unknown base gave no key frame")
	}
	// Another display: a key frame too.
	o, _ := e.Next(scr2, 1, 2, 0, k.Seq)
	if !o.Key || o.Display != 1 || o.Displays != 2 {
		t.Fatal("new display gave no key frame")
	}
}

func TestEncoderBudget(t *testing.T) {
	e := Encoder{Budget: 1}
	scr := solid(200, 200, color.RGBA{1, 2, 3, 255})
	var canvas *image.RGBA
	f, _ := e.Next(scr, 0, 1, 0, 0)
	parts := 1
	canvas = apply(t, canvas, f)
	for f.More {
		f, _ = e.Next(scr, 0, 1, 0, f.Seq)
		canvas = apply(t, canvas, f)
		parts++
		if parts > 10 {
			t.Fatal("never finished")
		}
	}
	if parts != 4 { // one strip per frame, 4 rows of 64 px
		t.Fatalf("%d parts", parts)
	}
	r, g, b, _ := canvas.At(100, 199).RGBA()
	if r>>8 > 10 || g>>8 > 10 || b>>8 > 10 {
		t.Fatal("last strip missing")
	}
}

func TestEncoderScales(t *testing.T) {
	var e Encoder
	f, _ := e.Next(solid(3200, 1800, color.RGBA{}), 0, 1, 1280, 0)
	if f.W != 1280 || f.H != 720 {
		t.Fatalf("%dx%d", f.W, f.H)
	}
	f, _ = e.Next(solid(3200, 1800, color.RGBA{}), 0, 1, 99999, 0)
	if f.W != proto.ScreenMaxWidth {
		t.Fatalf("width %d", f.W)
	}
}

func TestValidate(t *testing.T) {
	good := proto.InputArgs{Events: []proto.InputEvent{
		{K: proto.InMove, X: 0, Y: 1}, {K: proto.InDown, B: 2}, {K: proto.InWheel, DY: -3},
		{K: proto.InKey, Code: "F5", Down: true}, {K: proto.InText, Text: "Καλημέρα\n"},
	}}
	if err := Validate(good); err != nil {
		t.Fatal(err)
	}
	many := proto.InputArgs{}
	for i := 0; i <= proto.InputMaxEvents; i++ {
		many.Events = append(many.Events, proto.InputEvent{K: proto.InWheel, DY: 1})
	}
	long := string(make([]rune, proto.InputMaxText+1))
	for _, bad := range []proto.InputArgs{
		{}, many, {Display: -1, Events: good.Events[:1]},
		{Events: []proto.InputEvent{{K: proto.InMove, X: -0.1}}},
		{Events: []proto.InputEvent{{K: proto.InDown, B: 3}}},
		{Events: []proto.InputEvent{{K: proto.InWheel, DX: 21}}},
		{Events: []proto.InputEvent{{K: proto.InKey, Code: "Power"}}},
		{Events: []proto.InputEvent{{K: proto.InText, Text: long}}},
		{Events: []proto.InputEvent{{K: proto.InText, Text: "\x00"}}},
		{Events: []proto.InputEvent{{K: proto.InText, Text: "\xff"}}},
		{Events: []proto.InputEvent{{K: "run"}}},
	} {
		if Validate(bad) == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

// FuzzInput: whatever a Controller sends, decoding and checking never
// panics, and what passes is inside the limits.
func FuzzInput(f *testing.F) {
	f.Add([]byte(`{"events":[{"k":"move","x":0.5,"y":0.5}]}`))
	f.Add([]byte(`{"events":[{"k":"text","text":"Γειά"}]}`))
	f.Add([]byte(`{"display":3,"events":[{"k":"key","code":"KeyA","down":true}]}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		var in proto.InputArgs
		if json.Unmarshal(b, &in) != nil {
			return
		}
		if Validate(in) != nil {
			return
		}
		if len(in.Events) > proto.InputMaxEvents {
			t.Fatal("too many events passed")
		}
		for _, e := range in.Events {
			if e.K == proto.InMove && (e.X < 0 || e.X > 1 || e.Y < 0 || e.Y > 1) {
				t.Fatal("position outside passed")
			}
			if e.K == proto.InKey && !KnownKey(e.Code) {
				t.Fatal("unknown key passed")
			}
		}
	})
}

// FuzzFrameArgs: a frame request never makes the Encoder panic.
func FuzzFrameArgs(f *testing.F) {
	f.Add([]byte(`{"display":0,"width":640,"base":0}`))
	f.Add([]byte(`{"width":-5,"base":18446744073709551615}`))
	scr := solid(130, 70, color.RGBA{9, 9, 9, 255})
	f.Fuzz(func(t *testing.T, b []byte) {
		var a proto.FrameArgs
		if json.Unmarshal(b, &a) != nil {
			return
		}
		var e Encoder
		fr, err := e.Next(scr, a.Display, 1, a.Width, a.Base)
		if err != nil || fr.W < 1 || fr.W > proto.ScreenMaxWidth {
			t.Fatalf("%+v %v", fr.W, err)
		}
	})
}

type ev = proto.InputEvent

func inArgs(es ...ev) proto.InputArgs { return proto.InputArgs{Events: es} }
