package pres

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

func TestNaturalLess(t *testing.T) {
	names := []string{"slide10.jpg", "Slide2.png", "slide1.jpg", "b.jpg", "A.jpg", "slide02.jpg", "10.png", "9.png"}
	sort.Slice(names, func(i, j int) bool { return NaturalLess(names[i], names[j]) })
	want := []string{"9.png", "10.png", "A.jpg", "b.jpg", "slide1.jpg", "slide02.jpg", "Slide2.png", "slide10.jpg"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("got %v", names)
	}
}

func TestImageSet(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"10.jpg", "2.PNG", "1.webp", "notes.txt", ".hidden.jpg", "~$x.jpg", "clip.mp4"} {
		os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644)
	}
	os.Mkdir(filepath.Join(dir, "sub.jpg"), 0o755)
	got, err := ImageSet(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"1.webp", "2.PNG", "10.jpg"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

type mediaFake struct {
	fakeKeys
	got []proto.MediaArgs
}

func (m *mediaFake) Media(a proto.MediaArgs) error { m.got = append(m.got, a); return nil }

// fakeKeys is a Driver without media.
type fakeKeys struct{}

func (fakeKeys) Name() string     { return "fake" }
func (fakeKeys) Start(int) error  { return nil }
func (fakeKeys) Next() error      { return nil }
func (fakeKeys) Prev() error      { return nil }
func (fakeKeys) Goto(int) error   { return nil }
func (fakeKeys) Black(bool) error { return nil }
func (fakeKeys) End() error       { return nil }
func (fakeKeys) Close() error     { return nil }
func (fakeKeys) Status() Status   { return Status{State: proto.StatusOpen} }

func TestOpenFolderAndMedia(t *testing.T) {
	dir := t.TempDir()
	pics := filepath.Join(dir, "pics")
	os.Mkdir(pics, 0o755)
	video := filepath.Join(dir, "clip.mp4")
	os.WriteFile(video, []byte("x"), 0o644)
	md := &mediaFake{}
	var opened []string
	m := NewManager(
		Opener{Name: "slides", Exts: []string{".pdf"}, Open: func(p string) (Driver, error) { return fakeKeys{}, nil }},
		Opener{Name: "viewer", Exts: []string{".mp4"}, Dirs: true, Open: func(p string) (Driver, error) {
			opened = append(opened, p)
			return md, nil
		}},
	)
	if err := m.Open(pics, ""); err != nil {
		t.Fatalf("folder: %v", err)
	}
	if got := m.Apps(pics); !reflect.DeepEqual(got, []string{"viewer"}) {
		t.Fatalf("apps for a folder: %v", got)
	}
	if err := m.Open(video, ""); err != nil {
		t.Fatal(err)
	}
	if err := m.Media(proto.MediaArgs{Act: proto.MediaSkip, Sec: -10}); err != nil {
		t.Fatal(err)
	}
	if err := m.Media(proto.MediaArgs{Act: "jump"}); CodeOf(err) != proto.ErrBadRequest {
		t.Fatalf("unknown act: %v", err)
	}
	if err := m.Media(proto.MediaArgs{Act: proto.MediaVolume, Vol: 2}); CodeOf(err) != proto.ErrBadRequest {
		t.Fatalf("volume 2: %v", err)
	}
	if len(md.got) != 1 || md.got[0].Sec != -10 {
		t.Fatalf("media got %+v", md.got)
	}
	pdf := filepath.Join(dir, "a.pdf")
	os.WriteFile(pdf, []byte("x"), 0o644)
	m.Open(pdf, "")
	if err := m.Media(proto.MediaArgs{Act: proto.MediaPlay}); CodeOf(err) != proto.ErrUnsupported {
		t.Fatalf("media on slides: %v", err)
	}
	txt := filepath.Join(dir, "a.txt")
	os.WriteFile(txt, []byte("x"), 0o644)
	if err := m.Open(txt, ""); CodeOf(err) != proto.ErrFileType {
		t.Fatalf("txt: %v", err)
	}
	if len(opened) != 2 {
		t.Fatalf("opened %v", opened)
	}
}
