package check

import (
	"archive/zip"
	"bytes"
	"html"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

var (
	reTypeface = regexp.MustCompile(`<a:(?:latin|ea|cs|sym|buFont)\b[^>]*?\stypeface="([^"]*)"`)
	reEmbedded = regexp.MustCompile(`<p:embeddedFont>\s*<p:font\b[^>]*?\stypeface="([^"]*)"`)
	reSldSz    = regexp.MustCompile(`<p:sldSz\b[^>]*?\scx="(\d+)"[^>]*?\scy="(\d+)"`)
	reSldID    = regexp.MustCompile(`<p:sldId\b[^>]*?\sr:id="([^"]+)"`)
	reRel      = regexp.MustCompile(`<Relationship\b[^>]*>`)
	reAttr     = regexp.MustCompile(`(\w+)="([^"]*)"`)
	reHidden   = regexp.MustCompile(`<p:sld\b[^>]*?\sshow="(?:0|false)"`)
	reMajor    = regexp.MustCompile(`<a:(?:majorFont|minorFont)>\s*<a:latin\b[^>]*?\stypeface="([^"]*)"`)
)

// features of a newer PowerPoint, by the XML namespace that marks them.
var features = []struct{ name, mark string }{
	{"Morph", "http://schemas.microsoft.com/office/powerpoint/2015/09/main"},
	{"Zoom", "http://schemas.microsoft.com/office/powerpoint/2016/slidezoom"},
	{"Zoom", "http://schemas.microsoft.com/office/powerpoint/2016/sectionzoom"},
	{"Zoom", "http://schemas.microsoft.com/office/powerpoint/2016/summaryzoom"},
	{"3D", "http://schemas.microsoft.com/office/drawing/2017/model3d"},
}

type rel struct {
	id, typ, target string
	external        bool
}

func readRels(z *zip.Reader, name string) []rel {
	b := readZip(z, name, 4<<20)
	var out []rel
	for _, m := range reRel.FindAll(b, -1) {
		var r rel
		for _, a := range reAttr.FindAllSubmatch(m, -1) {
			v := html.UnescapeString(string(a[2]))
			switch string(a[1]) {
			case "Id":
				r.id = v
			case "Type":
				r.typ = v
			case "Target":
				r.target = v
			case "TargetMode":
				r.external = strings.EqualFold(v, "External")
			}
		}
		out = append(out, r)
	}
	return out
}

func relsOf(name string) string {
	return path.Join(path.Dir(name), "_rels", path.Base(name)+".rels")
}

func readZip(z *zip.Reader, name string, limit int64) []byte {
	for _, f := range z.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil
			}
			defer rc.Close()
			b, _ := io.ReadAll(io.LimitReader(rc, limit))
			return b
		}
	}
	return nil
}

// media is one video or sound the slides use.
type media struct {
	target   string
	external bool
	slides   []int
}

// slideInfo is what one pass over the slides gathers.
type slideInfo struct {
	order    []string // slide part names in show order
	fonts    map[string]string
	embedded map[string]bool
	hidden   []int
	feats    map[string][]int
	media    map[string]*media
	oleLinks map[string][]int
	ole      int
	cx, cy   int64
}

func addFonts(fonts map[string]string, b []byte) {
	for _, m := range reTypeface.FindAllSubmatch(b, -1) {
		addFont(fonts, string(m[1]))
	}
}

func addFont(fonts map[string]string, f string) {
	f = strings.TrimPrefix(strings.TrimSpace(html.UnescapeString(f)), "@")
	if f == "" || strings.HasPrefix(f, "+") {
		return // "+mj-lt" and the like point at the theme, read on its own
	}
	if _, ok := fonts[strings.ToLower(f)]; !ok {
		fonts[strings.ToLower(f)] = f
	}
}

func readSlides(z *zip.Reader) slideInfo {
	s := slideInfo{fonts: map[string]string{}, embedded: map[string]bool{}, feats: map[string][]int{},
		media: map[string]*media{}, oleLinks: map[string][]int{}}
	pres := readZip(z, "ppt/presentation.xml", 8<<20)
	if m := reSldSz.FindSubmatch(pres); m != nil {
		s.cx, _ = strconv.ParseInt(string(m[1]), 10, 64)
		s.cy, _ = strconv.ParseInt(string(m[2]), 10, 64)
	}
	for _, m := range reEmbedded.FindAllSubmatch(pres, -1) {
		s.embedded[strings.ToLower(html.UnescapeString(string(m[1])))] = true
	}
	byID := map[string]string{}
	for _, r := range readRels(z, "ppt/_rels/presentation.xml.rels") {
		byID[r.id] = path.Clean(path.Join("ppt", r.target))
	}
	for _, m := range reSldID.FindAllSubmatch(pres, -1) {
		if p, ok := byID[string(m[1])]; ok {
			s.order = append(s.order, p)
		}
	}
	for i, name := range s.order {
		n := i + 1
		b := readZip(z, name, 32<<20)
		if reHidden.Match(b) {
			s.hidden = append(s.hidden, n)
		}
		addFonts(s.fonts, b)
		seen := map[string]bool{}
		for _, f := range features {
			if !seen[f.name] && bytes.Contains(b, []byte(f.mark)) {
				seen[f.name] = true
				s.feats[f.name] = append(s.feats[f.name], n)
			}
		}
		for _, r := range readRels(z, relsOf(name)) {
			t := r.typ[strings.LastIndex(r.typ, "/")+1:]
			switch t {
			case "video", "audio", "media":
				key := r.target
				if !r.external {
					key = path.Clean(path.Join(path.Dir(name), r.target))
				}
				m := s.media[key]
				if m == nil {
					m = &media{target: key, external: r.external}
					s.media[key] = m
				}
				if len(m.slides) == 0 || m.slides[len(m.slides)-1] != n {
					m.slides = append(m.slides, n)
				}
			case "oleObject", "package":
				if r.external {
					s.oleLinks[r.target] = append(s.oleLinks[r.target], n)
				} else {
					s.ole++
				}
			}
		}
	}
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "ppt/slideMasters/") && strings.HasSuffix(f.Name, ".xml") {
			addFonts(s.fonts, readZip(z, f.Name, 8<<20))
		}
		if strings.HasPrefix(f.Name, "ppt/theme/") && strings.HasSuffix(f.Name, ".xml") {
			for _, m := range reMajor.FindAllSubmatch(readZip(z, f.Name, 8<<20), -1) {
				addFont(s.fonts, string(m[1]))
			}
		}
	}
	return s
}

func checkPPTX(p string, env Env, r *report) {
	f, err := os.Open(p)
	if err != nil {
		r.add("read", proto.CheckBad, CodeUnreadable, "", "open")
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	z, err := zip.NewReader(f, st.Size())
	if err != nil {
		r.add("read", proto.CheckBad, CodeUnreadable, "", "zip")
		return
	}
	s := readSlides(z)
	if len(s.order) == 0 {
		r.add("read", proto.CheckBad, CodeUnreadable, "", "slides")
		return
	}
	r.add("slides", proto.CheckOK, CodeSlides, "", strconv.Itoa(len(s.order)), ratio(s.cx, s.cy))
	aspect(s.cx, s.cy, env, r)
	if len(s.hidden) > 0 {
		r.add("hidden", proto.CheckInfo, CodeHidden, "", slideList(s.hidden))
	}
	checkFonts(s.fonts, s.embedded, env, r)
	checkMedia(p, z, f, s.media, env, r)
	var names []string
	for k := range s.feats {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		r.add("feature:"+k, proto.CheckWarn, CodeNewFeature, "", k, slideList(s.feats[k]))
	}
	for _, zf := range z.File {
		if zf.Name == "ppt/vbaProject.bin" {
			r.add("macros", proto.CheckWarn, CodeMacros, "")
		}
	}
	var links []string
	for k := range s.oleLinks {
		links = append(links, k)
	}
	sort.Strings(links)
	for _, k := range links {
		r.add("ole:"+k, proto.CheckWarn, CodeOLELinked, "", displayName(k), slideList(s.oleLinks[k]))
	}
	if s.ole > 0 {
		r.add("ole", proto.CheckInfo, CodeOLE, "", strconv.Itoa(s.ole))
	}
}

// checkFonts reports each font that is neither installed nor embedded, and
// offers to install it when a file of that family is in the shared folder.
func checkFonts(fonts map[string]string, embedded map[string]bool, env Env, r *report) {
	have := env.fonts()
	var keys []string
	for k := range fonts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var inFolder map[string]string
	okCount := 0
	for _, k := range keys {
		switch {
		case have[k]:
			okCount++
		case embedded[k]:
			r.add("font:"+k, proto.CheckInfo, CodeFontEmbed, "", fonts[k])
		default:
			if inFolder == nil {
				inFolder = folderFonts(env.Folder)
				if inFolder == nil {
					inFolder = map[string]string{}
				}
			}
			if file, ok := inFolder[k]; ok {
				r.add("font:"+k, proto.CheckWarn, CodeFontMissing, proto.FixInstallFont, fonts[k], filepath.Base(file))
			} else {
				r.add("font:"+k, proto.CheckWarn, CodeFontMissing, "", fonts[k])
			}
		}
	}
	if okCount > 0 {
		r.add("fonts", proto.CheckOK, CodeFontsOK, "", strconv.Itoa(okCount))
	}
}

// externalPath turns a linked target into a path on this laptop.
func externalPath(target, base string) string {
	t := target
	if strings.HasPrefix(strings.ToLower(t), "file:") {
		if u, err := url.Parse(t); err == nil && u.Path != "" {
			t = u.Path
			if len(t) > 2 && t[0] == '/' && t[2] == ':' {
				t = t[1:] // "/C:/x" on Windows
			}
		} else {
			t = strings.TrimPrefix(strings.TrimPrefix(t, "file:///"), "file://")
		}
	} else if u, err := url.PathUnescape(t); err == nil {
		t = u
	}
	t = filepath.FromSlash(strings.ReplaceAll(t, `\`, "/"))
	if !filepath.IsAbs(t) && !(len(t) > 1 && t[1] == ':') {
		t = filepath.Join(filepath.Dir(base), t)
	}
	return t
}

// displayName is the last part of a path or address, which people know.
func displayName(t string) string {
	t = strings.ReplaceAll(t, `\`, "/")
	if i := strings.LastIndex(t, "/"); i >= 0 && i < len(t)-1 {
		t = t[i+1:]
	}
	if u, err := url.PathUnescape(t); err == nil {
		t = u
	}
	return t
}

func isWeb(t string) bool {
	l := strings.ToLower(t)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// findInFolder looks for a file with this name (any case) in the folder.
func findInFolder(folder, name string) string {
	if folder == "" || name == "" {
		return ""
	}
	found, n := "", 0
	filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".waymark") {
				return fs.SkipDir
			}
			return nil
		}
		if n++; n > 5000 {
			return fs.SkipAll
		}
		if strings.EqualFold(d.Name(), name) {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	return found
}

func checkMedia(p string, z *zip.Reader, f *os.File, ms map[string]*media, env Env, r *report) {
	var keys []string
	for k := range ms {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		m := ms[k]
		id := "video:" + k
		slides := slideList(m.slides)
		name := displayName(k)
		var codecs []string
		switch {
		case m.external && isWeb(k):
			r.add(id, proto.CheckWarn, CodeVideoOnline, "", k, slides)
			continue
		case m.external:
			lp := externalPath(k, p)
			lf, err := os.Open(lp)
			if err != nil {
				if hit := findInFolder(env.Folder, name); hit != "" {
					r.add(id, proto.CheckBad, CodeVideoMiss, proto.FixRelink, name, slides, filepath.Base(hit))
				} else {
					r.add(id, proto.CheckBad, CodeVideoMiss, "", name, slides)
				}
				continue
			}
			if mp4Like[strings.ToLower(filepath.Ext(lp))] {
				st, _ := lf.Stat()
				codecs = videoCodecs(lf, st.Size())
			}
			lf.Close()
		default:
			if mp4Like[strings.ToLower(path.Ext(k))] {
				codecs = zipCodecs(z, f, k)
			}
		}
		level, code := "", ""
		codec := ""
		for _, c := range codecs {
			if l, cd := codecClass(c, env.goos()); cd != "" && (code == "" || l == proto.CheckBad) {
				level, code, codec = l, cd, c
			}
		}
		switch code {
		case "":
			r.add(id, proto.CheckOK, CodeVideoOK, "", name, slides)
		case CodeVideoCodec:
			r.add(id, level, code, "", name, codec, slides)
		default:
			r.add(id, level, code, "", name, slides)
		}
	}
}

// zipCodecs reads the codecs of a video inside the .pptx. A stored entry
// (the usual case for video) is read in place; a compressed one only when
// it is small.
func zipCodecs(z *zip.Reader, f *os.File, name string) []string {
	for _, zf := range z.File {
		if zf.Name != name {
			continue
		}
		if zf.Method == zip.Store {
			off, err := zf.DataOffset()
			if err != nil {
				return nil
			}
			return videoCodecs(io.NewSectionReader(f, off, int64(zf.UncompressedSize64)), int64(zf.UncompressedSize64))
		}
		if zf.UncompressedSize64 > 64<<20 {
			return nil
		}
		b := readZip(z, name, 64<<20)
		return videoCodecs(bytes.NewReader(b), int64(len(b)))
	}
	return nil
}
