package pres

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// MediaDriver is a Driver that plays a video (Proposal 17): play, pause,
// seek and volume from the Controller.
type MediaDriver interface {
	Media(a proto.MediaArgs) error
}

// Media drives the open video.
func (m *Manager) Media(a proto.MediaArgs) error {
	return m.do(func(d Driver) error {
		md, ok := d.(MediaDriver)
		if !ok {
			return Errf(proto.ErrUnsupported, "what is open is not a video")
		}
		switch a.Act {
		case proto.MediaPlay, proto.MediaPause, proto.MediaToggle, proto.MediaSeek,
			proto.MediaSkip, proto.MediaVolume, proto.MediaMute:
		default:
			return Errf(proto.ErrBadRequest, "unknown media action")
		}
		if a.Vol < 0 || a.Vol > 1 {
			return Errf(proto.ErrBadRequest, "the volume goes from 0 to 1")
		}
		return md.Media(a)
	})
}

// ImageSet lists the pictures in dir that a folder show shows, in the order
// people number them: "2.jpg" before "10.jpg", letters without case.
// Hidden files and Office lock files are left out; subfolders are not read.
func ImageSet(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "~$") {
			continue
		}
		if !e.Type().IsRegular() {
			continue
		}
		if proto.ImageExt[strings.ToLower(filepath.Ext(n))] {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return NaturalLess(out[i], out[j]) })
	return out, nil
}

// NaturalLess orders names with numbers by their value ("slide 2" before
// "slide 10") and letters without case.
func NaturalLess(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		ca, cb := ra[i], rb[j]
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			si := i
			for i < len(ra) && unicode.IsDigit(ra[i]) {
				i++
			}
			sj := j
			for j < len(rb) && unicode.IsDigit(rb[j]) {
				j++
			}
			na := strings.TrimLeft(string(ra[si:i]), "0")
			nb := strings.TrimLeft(string(rb[sj:j]), "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		la, lb := unicode.ToLower(ca), unicode.ToLower(cb)
		if la != lb {
			return la < lb
		}
		i++
		j++
	}
	if len(ra)-i != len(rb)-j {
		return len(ra)-i < len(rb)-j
	}
	return a < b
}

// SystemVideo opens a video the built-in player cannot play (.mov, .mkv,
// .avi, .wmv) in the system's player when the show starts, and sends it the
// Space key for play and pause. It cannot seek or read the time.
func SystemVideo() Opener {
	exts := []string{}
	for e := range proto.VideoExt {
		exts = append(exts, e)
	}
	sort.Strings(exts)
	return Opener{
		Name: "system",
		Exts: exts,
		Open: func(path string) (Driver, error) {
			if _, err := os.Stat(path); err != nil {
				return nil, Errf(proto.ErrNotFound, "the video is gone")
			}
			return &sysVideo{path: path, state: proto.StatusOpen}, nil
		},
	}
}

type sysVideo struct {
	mu      sync.Mutex
	path    string
	state   string
	started bool
	playing bool
}

func (v *sysVideo) Name() string { return "system" }

// Start opens the player only now, so the video does not play before the
// talk reaches it. Players start playing by themselves.
func (v *sysVideo) Start(int) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.started {
		if err := openDefault(v.path); err != nil {
			return Errf(proto.ErrAppNotFound, "no video player is set to open this file")
		}
		v.started = true
	} else if !v.playing {
		if err := sendKey(nil, KeySpace); err != nil {
			return err
		}
	}
	v.playing = true
	v.state = proto.StatusShowing
	return nil
}

func (v *sysVideo) Media(a proto.MediaArgs) error {
	v.mu.Lock()
	started, playing := v.started, v.playing
	v.mu.Unlock()
	if !started {
		return Errf(proto.ErrBadRequest, "the video has not started; press Start")
	}
	want := playing
	switch a.Act {
	case proto.MediaPlay:
		want = true
	case proto.MediaPause:
		want = false
	case proto.MediaToggle:
		want = !playing
	default:
		return Errf(proto.ErrUnsupported, "the system's player takes only play and pause; use .mp4 for the full controls")
	}
	if want == playing {
		return nil
	}
	if err := sendKey(nil, KeySpace); err != nil {
		return err
	}
	v.mu.Lock()
	v.playing = want
	v.mu.Unlock()
	return nil
}

func (v *sysVideo) Next() error { return v.Media(proto.MediaArgs{Act: proto.MediaToggle}) }
func (v *sysVideo) Prev() error { return v.Media(proto.MediaArgs{Act: proto.MediaToggle}) }
func (v *sysVideo) Goto(int) error {
	return Errf(proto.ErrUnsupported, "a video has no slides")
}
func (v *sysVideo) Black(bool) error {
	return Errf(proto.ErrUnsupported, "the system's player cannot black out; use .mp4 in the built-in player")
}
func (v *sysVideo) End() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.started && v.playing {
		sendKey(nil, KeySpace)
		v.playing = false
	}
	v.state = proto.StatusOpen
	return nil
}

// Close forgets the video. The player belongs to the system and stays open:
// the Agent closes only what it started itself.
func (v *sysVideo) Close() error { return v.End() }

func (v *sysVideo) Status() Status {
	v.mu.Lock()
	defer v.mu.Unlock()
	return Status{State: v.state, Kind: proto.KindVideo, Media: &proto.Media{Playing: v.playing}}
}

// PointerDriver shows a laser dot on the slide (Β3, 0.3b). Only the
// built-in viewer has one: PowerPoint and Impress keep their own pointer.
type PointerDriver interface {
	Pointer(a proto.PointerArgs) error
}

// Pointer moves the laser dot on what is showing.
func (m *Manager) Pointer(a proto.PointerArgs) error {
	if a.X < 0 || a.X > 1 || a.Y < 0 || a.Y > 1 || a.X != a.X || a.Y != a.Y {
		return Errf(proto.ErrBadRequest, "the pointer goes from 0 to 1 across the slide")
	}
	return m.do(func(d Driver) error {
		pd, ok := d.(PointerDriver)
		if !ok {
			return Errf(proto.ErrUnsupported, "the laser pointer works in Waymark's own viewer (PDF, pictures, video)")
		}
		return pd.Pointer(a)
	})
}
