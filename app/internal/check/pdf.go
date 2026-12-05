package check

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"fmt"
	"html"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// ---- OpenDocument (Impress) ----

var reFontFace = regexp.MustCompile(`<style:font-face\b[^>]*?\ssvg:font-family="([^"]*)"`)

func checkODP(p string, env Env, r *report) {
	z, err := zip.OpenReader(p)
	if err != nil {
		r.add("read", proto.CheckBad, CodeUnreadable, "", "zip")
		return
	}
	defer z.Close()
	fonts := map[string]string{}
	for _, name := range []string{"content.xml", "styles.xml"} {
		for _, m := range reFontFace.FindAllSubmatch(readZip(&z.Reader, name, 32<<20), -1) {
			f := strings.Trim(html.UnescapeString(string(m[1])), `'" `)
			addFont(fonts, f)
		}
	}
	checkFonts(fonts, nil, env, r)
}

// ---- PDF ----
//
// A PDF is not parsed whole: the check reads the object bodies, inflating
// the compressed object streams, and looks at the font descriptors and the
// first page box. That is enough to say which fonts are not embedded.

var (
	reStream   = regexp.MustCompile(`(?s)<<((?:[^<>]|<<(?:[^<>]|<<[^<>]*>>)*>>)*)>>\s*stream\r?\n`)
	reFontName = regexp.MustCompile(`/FontName\s*/([^\s/\[\]<>()]+)`)
	reFontFile = regexp.MustCompile(`/FontFile[23]?\s`)
	reBaseFont = regexp.MustCompile(`/Subtype\s*/(?:Type1|TrueType|MMType1)\b[^>]*?/BaseFont\s*/([^\s/\[\]<>()]+)|/BaseFont\s*/([^\s/\[\]<>()]+)[^>]*?/Subtype\s*/(?:Type1|TrueType|MMType1)\b`)
	reMediaBox = regexp.MustCompile(`/MediaBox\s*\[\s*(-?[\d.]+)\s+(-?[\d.]+)\s+(-?[\d.]+)\s+(-?[\d.]+)\s*\]`)
	rePage     = regexp.MustCompile(`/Type\s*/Page\b[^s]`)
	reCount    = regexp.MustCompile(`/Type\s*/Pages\b[^>]*?/Count\s+(\d+)|/Count\s+(\d+)[^>]*?/Type\s*/Pages\b`)
)

// base14 are the fonts every PDF reader has.
var base14 = map[string]bool{"courier": true, "courier-bold": true, "courier-oblique": true, "courier-boldoblique": true,
	"helvetica": true, "helvetica-bold": true, "helvetica-oblique": true, "helvetica-boldoblique": true,
	"times-roman": true, "times-bold": true, "times-italic": true, "times-bolditalic": true, "symbol": true, "zapfdingbats": true}

// pdfText returns the file with the object streams inflated after it.
func pdfText(b []byte) []byte {
	out := append([]byte(nil), b...)
	for _, loc := range reStream.FindAllSubmatchIndex(b, -1) {
		dict := b[loc[2]:loc[3]]
		if !bytes.Contains(dict, []byte("/ObjStm")) || !bytes.Contains(dict, []byte("/FlateDecode")) {
			continue
		}
		start := loc[1]
		end := bytes.Index(b[start:], []byte("endstream"))
		if end < 0 {
			continue
		}
		zr, err := zlib.NewReader(bytes.NewReader(b[start : start+end]))
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(zr, 32<<20))
		zr.Close()
		out = append(out, '\n')
		out = append(out, data...)
	}
	return out
}

func checkPDF(p string, env Env, r *report) {
	st, err := os.Stat(p)
	if err != nil {
		r.add("read", proto.CheckBad, CodeUnreadable, "", "open")
		return
	}
	if st.Size() > 512<<20 {
		return // too big to read whole; the size item already says so
	}
	raw, err := os.ReadFile(p)
	if err != nil || !bytes.HasPrefix(bytes.TrimLeft(raw, "\x00\r\n\t "), []byte("%PDF")) {
		r.add("read", proto.CheckBad, CodeUnreadable, "", "pdf")
		return
	}
	b := pdfText(raw)
	pages := 0
	for _, m := range reCount.FindAllSubmatch(b, -1) {
		v := m[1]
		if len(v) == 0 {
			v = m[2]
		}
		if n, _ := strconv.Atoi(string(v)); n > pages {
			pages = n
		}
	}
	if pages == 0 {
		pages = len(rePage.FindAll(b, -1))
	}
	size := ""
	var w, h int64
	if m := reMediaBox.FindSubmatch(b); m != nil {
		x0, _ := strconv.ParseFloat(string(m[1]), 64)
		y0, _ := strconv.ParseFloat(string(m[2]), 64)
		x1, _ := strconv.ParseFloat(string(m[3]), 64)
		y1, _ := strconv.ParseFloat(string(m[4]), 64)
		w, h = int64((x1-x0)*100), int64((y1-y0)*100)
		size = fmt.Sprintf("%.0f×%.0f mm, %s", (x1-x0)*25.4/72, (y1-y0)*25.4/72, ratio(w, h))
	}
	if pages > 0 {
		r.add("pages", proto.CheckOK, CodePages, "", strconv.Itoa(pages), size)
	}
	aspect(w, h, env, r)

	// A font is embedded when its descriptor holds a font file.
	missing := map[string]bool{}
	embedded := map[string]bool{}
	for _, d := range descriptors(b) {
		if m := reFontName.FindSubmatch(d); m != nil {
			name := fontBase(string(m[1]))
			if reFontFile.Match(d) {
				embedded[name] = true
			} else {
				missing[name] = true
			}
		}
	}
	// Simple fonts with no descriptor at all are not embedded either.
	for _, m := range reBaseFont.FindAllSubmatch(b, -1) {
		v := m[1]
		if len(v) == 0 {
			v = m[2]
		}
		name := fontBase(string(v))
		if !embedded[name] && !base14[strings.ToLower(name)] {
			missing[name] = true
		}
	}
	var names []string
	for k := range missing {
		if !embedded[k] && !base14[strings.ToLower(k)] {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	have := env.fonts()
	for _, n := range names {
		fam := strings.ToLower(strings.SplitN(n, "-", 2)[0])
		level := proto.CheckWarn
		if have[strings.ToLower(n)] || have[fam] {
			level = proto.CheckInfo // the laptop has it, so this laptop shows it right
		}
		r.add("pdffont:"+strings.ToLower(n), level, CodePDFFont, "", n)
	}
	if len(names) == 0 {
		r.add("pdffonts", proto.CheckOK, CodePDFFontsOK, "")
	}
}

// descriptors returns each dictionary that names a font: from the "<<"
// before each /FontName to its matching ">>".
func descriptors(b []byte) [][]byte {
	var out [][]byte
	key := []byte("/FontName")
	for off := 0; ; {
		i := bytes.Index(b[off:], key)
		if i < 0 {
			return out
		}
		i += off
		off = i + len(key)
		start := bytes.LastIndex(b[:i], []byte("<<"))
		if start < 0 || i-start > 4096 {
			continue
		}
		depth := 0
		for j := start; j+1 < len(b) && j-start < 8192; j++ {
			if b[j] == '<' && b[j+1] == '<' {
				depth++
				j++
			} else if b[j] == '>' && b[j+1] == '>' {
				depth--
				j++
				if depth == 0 {
					out = append(out, b[start:j+1])
					break
				}
			}
		}
	}
}

// fontBase drops the "ABCDEF+" subset prefix and #20 escapes.
func fontBase(n string) string {
	if len(n) > 7 && n[6] == '+' && strings.ToUpper(n[:6]) == n[:6] {
		n = n[7:]
	}
	return strings.ReplaceAll(n, "#20", " ")
}
