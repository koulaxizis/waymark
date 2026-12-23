// Package check looks at a presentation on the laptop that will show it
// (Waymark 0.2, "built-in presentation check", no AI): what is missing here,
// not in general.
//
// It reads the file and never changes it. A fix works on what the check
// found in the shared folder: it installs a font for this user only, or it
// writes a copy "name (Waymark).pptx" with the videos relinked.
package check

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// Item codes. The Controller turns each one into a sentence.
const (
	CodeSize        = "SIZE"          // [MB]
	CodeSizeLarge   = "SIZE_LARGE"    // [MB]
	CodeSlides      = "SLIDES"        // [count, ratio]
	CodeAspect      = "ASPECT"        // [slide ratio, displays]
	CodeHidden      = "HIDDEN"        // [slides]
	CodeFontsOK     = "FONTS_OK"      // [count]
	CodeFontMissing = "FONT_MISSING"  // [font, file in folder?]
	CodeFontEmbed   = "FONT_EMBED"    // [font]
	CodeVideoOK     = "VIDEO_OK"      // [name, slides]
	CodeVideoMiss   = "VIDEO_MISSING" // [name, slides, found in folder?]
	CodeVideoOnline = "VIDEO_ONLINE"  // [address, slides]
	CodeVideoHEVC   = "VIDEO_HEVC"    // [name, slides]
	CodeVideoProRes = "VIDEO_PRORES"  // [name, slides]
	CodeVideoCodec  = "VIDEO_CODEC"   // [name, codec, slides]
	CodeNewFeature  = "NEW_FEATURE"   // [feature, slides]
	CodeMacros      = "MACROS"
	CodeOLELinked   = "OLE_LINKED"   // [target, slides]
	CodeOLE         = "OLE_EMBEDDED" // [count]
	CodeOldFormat   = "OLD_FORMAT"
	CodeKeynote     = "KEYNOTE"
	CodeKeynoteMac  = "KEYNOTE_MAC"
	CodePages       = "PAGES"    // [count, size]
	CodePDFFont     = "PDF_FONT" // [font]
	CodePDFFontsOK  = "PDF_FONTS_OK"
	CodeUnreadable  = "UNREADABLE" // [reason]

	// Pictures and videos the Agent shows itself (Proposal 17).
	CodeImages      = "IMAGES"       // [count]
	CodeImageBad    = "IMAGE_BAD"    // [names]
	CodeImageHuge   = "IMAGE_HUGE"   // [names]
	CodeMovieOK     = "MOVIE_OK"     // [codec]
	CodeMovieSystem = "MOVIE_SYSTEM" // [extension]
	CodeMovieHEVC   = "MOVIE_HEVC"
	CodeMovieProRes = "MOVIE_PRORES"
	CodeMovieCodec  = "MOVIE_CODEC" // [codec]
	CodeMovieBig    = "MOVIE_BIG"   // [width x height]
)

// LargeMB is the size from which a file is worth a word: it loads slowly.
const LargeMB = 300

// Env is what the check knows about this laptop.
type Env struct {
	// Fonts returns the installed font families, lower case.
	Fonts func() map[string]bool
	// Displays returns the size of each display, the main one first.
	Displays func() [][2]int
	// Folder is the shared folder: fonts and videos are looked for there.
	Folder string
	// GOOS is the system, runtime.GOOS when empty.
	GOOS string
}

func (e Env) goos() string {
	if e.GOOS != "" {
		return e.GOOS
	}
	return runtime.GOOS
}

func (e Env) fonts() map[string]bool {
	if e.Fonts == nil {
		return map[string]bool{}
	}
	return e.Fonts()
}

// Error is a check that could not start: the file is gone or of another type.
type Error struct{ Code, Msg string }

func (e *Error) Error() string { return e.Msg }

// CodeOf returns the protocol code of err.
func CodeOf(err error) string {
	if e, ok := err.(*Error); ok {
		return e.Code
	}
	return proto.ErrIO
}

// report gathers the items of one check.
type report struct{ items []proto.CheckItem }

func (r *report) add(id, level, code string, fix string, args ...string) {
	r.items = append(r.items, proto.CheckItem{ID: id, Level: level, Code: code, Args: args, Fix: fix})
}

// Run checks the file at path (absolute). rel is the name the Controller
// knows it by.
func Run(path, rel string, env Env) (proto.Check, error) {
	st, err := os.Stat(path)
	if err != nil {
		return proto.Check{}, &Error{proto.ErrNotFound, "no such file"}
	}
	ext := strings.ToLower(filepath.Ext(path))
	if st.IsDir() || proto.ImageExt[ext] {
		return checkImages(path, rel, st.IsDir()), nil
	}
	if !proto.OpenableExt[ext] {
		return proto.Check{}, &Error{proto.ErrFileType, "the check reads presentations, PDF, pictures and videos"}
	}
	c := proto.Check{Path: rel, Kind: ext[1:]}
	r := &report{}
	mb := int(math.Round(float64(st.Size()) / (1 << 20)))
	switch {
	case mb >= LargeMB:
		r.add("size", proto.CheckWarn, CodeSizeLarge, "", strconv.Itoa(mb))
	case mb < 1:
		r.add("size", proto.CheckOK, CodeSize, "", "<1")
	default:
		r.add("size", proto.CheckOK, CodeSize, "", strconv.Itoa(mb))
	}
	switch ext {
	case ".pptx":
		checkPPTX(path, env, r)
	case ".odp":
		checkODP(path, env, r)
	case ".pdf":
		checkPDF(path, env, r)
	case ".ppt":
		r.add("format", proto.CheckInfo, CodeOldFormat, "")
	case ".mp4", ".m4v", ".webm", ".mov", ".mkv", ".avi", ".wmv":
		checkMovie(path, ext, env, r)
	case ".key":
		if env.goos() == "darwin" {
			r.add("format", proto.CheckInfo, CodeKeynoteMac, "")
		} else {
			r.add("format", proto.CheckBad, CodeKeynote, "")
		}
	}
	c.Items = r.items
	sortItems(c.Items)
	return c, nil
}

// sortItems puts what will not work first, then warnings, then the rest,
// keeping the order of the check within a level.
func sortItems(items []proto.CheckItem) {
	rank := map[string]int{proto.CheckBad: 0, proto.CheckWarn: 1, proto.CheckInfo: 2, proto.CheckOK: 3}
	sort.SliceStable(items, func(i, j int) bool { return rank[items[i].Level] < rank[items[j].Level] })
}

// slideList writes slide numbers short: "2, 5-7, 9".
func slideList(ns []int) string {
	if len(ns) == 0 {
		return ""
	}
	ns = append([]int(nil), ns...)
	sort.Ints(ns)
	var out []string
	for i := 0; i < len(ns); {
		j := i
		for j+1 < len(ns) && ns[j+1] <= ns[j]+1 {
			j++
		}
		if ns[i] == ns[j] {
			out = append(out, strconv.Itoa(ns[i]))
		} else {
			out = append(out, fmt.Sprintf("%d-%d", ns[i], ns[j]))
		}
		i = j + 1
	}
	return strings.Join(out, ", ")
}

// ratio names a width:height the way people say it.
func ratio(w, h int64) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	r := float64(w) / float64(h)
	for _, k := range []struct {
		name string
		v    float64
	}{{"16:9", 16.0 / 9}, {"16:10", 16.0 / 10}, {"4:3", 4.0 / 3}, {"3:2", 3.0 / 2}, {"5:4", 5.0 / 4}, {"21:9", 64.0 / 27}, {"1:1", 1}} {
		if math.Abs(r-k.v)/k.v < 0.02 {
			return k.name
		}
	}
	return strconv.FormatFloat(r, 'f', 2, 64) + ":1"
}

// aspect compares the slide size with the displays: a warning when no
// display has the same shape, so the slides would show with black bars.
func aspect(w, h int64, env Env, r *report) {
	if env.Displays == nil || w <= 0 || h <= 0 {
		return
	}
	ds := env.Displays()
	if len(ds) == 0 {
		return
	}
	want := float64(w) / float64(h)
	var names []string
	for _, d := range ds {
		if d[0] <= 0 || d[1] <= 0 {
			continue
		}
		got := float64(d[0]) / float64(d[1])
		if math.Abs(got-want)/want < 0.03 {
			return
		}
		names = append(names, fmt.Sprintf("%d×%d (%s)", d[0], d[1], ratio(int64(d[0]), int64(d[1]))))
	}
	if len(names) > 0 {
		r.add("aspect", proto.CheckWarn, CodeAspect, "", ratio(w, h), strings.Join(names, ", "))
	}
}
