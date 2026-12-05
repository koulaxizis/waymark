package pres

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// drawer is a driver that can preview its slides and counts the drawings.
type drawer struct {
	plainDriver
	drawn int
}

type plainDriver struct{}

func (plainDriver) Name() string     { return "keys" }
func (plainDriver) Start(int) error  { return nil }
func (plainDriver) Next() error      { return nil }
func (plainDriver) Prev() error      { return nil }
func (plainDriver) Goto(int) error   { return nil }
func (plainDriver) Black(bool) error { return nil }
func (plainDriver) End() error       { return nil }
func (plainDriver) Close() error     { return nil }
func (plainDriver) Status() Status   { return Status{Slides: 3, State: proto.StatusOpen} }
func (d *drawer) Preview(n int) (proto.Preview, error) {
	d.drawn++
	return proto.Preview{Image: []byte{byte(n)}, Mime: "image/png", Notes: "notes"}, nil
}

func TestPreview(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "talk.pdf")
	os.WriteFile(f, []byte("%PDF"), 0o644)
	d := &drawer{}
	m := NewManager(Opener{Name: "d", Exts: []string{".pdf"}, Open: func(string) (Driver, error) { return d, nil }})
	if _, err := m.Preview(1); CodeOf(err) != proto.ErrBadRequest {
		t.Fatalf("no file open: %v", err)
	}
	if err := m.Open(f, "auto"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		p, err := m.Preview(2)
		if err != nil || p.Slide != 2 || p.Notes != "notes" || p.Image[0] != 2 {
			t.Fatalf("got %+v, %v", p, err)
		}
	}
	if d.drawn != 1 {
		t.Fatalf("slide 2 drawn %d times, want once", d.drawn)
	}
	if _, err := m.Preview(4); CodeOf(err) != proto.ErrBadRequest {
		t.Fatalf("slide past the end: %v", err)
	}
	if err := m.Open(f, "auto"); err != nil { // a new open forgets the old pictures
		t.Fatal(err)
	}
	m.Preview(2)
	if d.drawn != 2 {
		t.Fatalf("drawn %d, want a new drawing after open", d.drawn)
	}
	k := NewManager(Opener{Name: "k", Exts: []string{".pdf"}, Open: func(string) (Driver, error) { return plainDriver{}, nil }})
	k.Open(f, "auto")
	if _, err := k.Preview(1); CodeOf(err) != proto.ErrUnsupported {
		t.Fatalf("keystroke driver: %v", err)
	}
}
