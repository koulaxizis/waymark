package check

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// ttf builds the smallest font file the check reads: a name table with
// one family name.
func ttf(family string) []byte {
	u := utf16.Encode([]rune(family))
	str := make([]byte, len(u)*2)
	for i, c := range u {
		binary.BigEndian.PutUint16(str[i*2:], c)
	}
	name := new(bytes.Buffer)
	for _, v := range []uint16{0, 1, 18, 3, 1, 0x409, 1, uint16(len(str)), 0} {
		binary.Write(name, binary.BigEndian, v)
	}
	name.Write(str)
	f := new(bytes.Buffer)
	binary.Write(f, binary.BigEndian, uint32(0x00010000))
	for _, v := range []uint16{1, 16, 0, 0} {
		binary.Write(f, binary.BigEndian, v)
	}
	f.WriteString("name")
	for _, v := range []uint32{0, 12 + 16, uint32(name.Len())} {
		binary.Write(f, binary.BigEndian, v)
	}
	f.Write(name.Bytes())
	return f.Bytes()
}

func box(typ string, body ...[]byte) []byte {
	b := bytes.Join(body, nil)
	out := make([]byte, 8, 8+len(b))
	binary.BigEndian.PutUint32(out, uint32(8+len(b)))
	copy(out[4:], typ)
	return append(out, b...)
}

// mp4 builds a file with one video track of the given codec and a sound track.
func mp4(codec string) []byte {
	entry := func(f string) []byte {
		e := make([]byte, 16)
		binary.BigEndian.PutUint32(e[4:], 1)
		binary.BigEndian.PutUint32(e[8:], 8)
		copy(e[12:], f)
		return e
	}
	trak := func(f string) []byte {
		return box("trak", box("mdia", box("minf", box("stbl", box("stsd", entry(f))))))
	}
	return append(box("ftyp", []byte("isom")), box("moov", trak("mp4a"), trak(codec))...)
}

func writeZip(t *testing.T, p string, files map[string]string, stored ...string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		for _, s := range stored {
			if s == name {
				h.Method = zip.Store
			}
		}
		w, _ := zw.CreateHeader(h)
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
}

const relsNS = `http://schemas.openxmlformats.org/officeDocument/2006/relationships/`

func samplePPTX(t *testing.T, dir string) string {
	p := filepath.Join(dir, "talk.pptx")
	writeZip(t, p, map[string]string{
		"ppt/presentation.xml": `<p:presentation><p:sldIdLst><p:sldId id="256" r:id="rId2"/><p:sldId id="257" r:id="rId3"/></p:sldIdLst>` +
			`<p:sldSz cx="12192000" cy="6858000"/><p:embeddedFontLst><p:embeddedFont><p:font typeface="Embedded Sans"/></p:embeddedFont></p:embeddedFontLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships><Relationship Id="rId3" Type="` + relsNS + `slide" Target="slides/slide2.xml"/>` +
			`<Relationship Id="rId2" Type="` + relsNS + `slide" Target="slides/slide1.xml"/></Relationships>`,
		"ppt/slides/slide1.xml": `<p:sld><a:latin typeface="Calibri"/><a:latin typeface="Missing Font"/><a:ea typeface=""/><a:latin typeface="+mn-lt"/><a:latin typeface="Embedded Sans"/></p:sld>`,
		"ppt/slides/slide2.xml": `<p:sld show="0" xmlns:p159="http://schemas.microsoft.com/office/powerpoint/2015/09/main"><p:transition><p159:morph/></p:transition><a:latin typeface="Nowhere Font"/></p:sld>`,
		"ppt/slides/_rels/slide2.xml.rels": `<Relationships>` +
			`<Relationship Id="rId1" Type="` + relsNS + `video" Target="file:///C:\Users\speaker\Videos\clip.mp4" TargetMode="External"/>` +
			`<Relationship Id="rId2" Type="http://schemas.microsoft.com/office/2007/relationships/media" Target="file:///C:\Users\speaker\Videos\clip.mp4" TargetMode="External"/>` +
			`<Relationship Id="rId3" Type="` + relsNS + `video" Target="../media/media1.mp4"/>` +
			`<Relationship Id="rId4" Type="` + relsNS + `video" Target="https://www.youtube.com/embed/x" TargetMode="External"/>` +
			`<Relationship Id="rId5" Type="` + relsNS + `oleObject" Target="file:///C:\data\numbers.xlsx" TargetMode="External"/>` +
			`</Relationships>`,
		"ppt/media/media1.mp4":              string(mp4("hvc1")),
		"ppt/theme/theme1.xml":              `<a:theme><a:majorFont><a:latin typeface="Calibri Light"/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/></a:minorFont></a:theme>`,
		"ppt/slideMasters/slideMaster1.xml": `<p:sldMaster><a:buFont typeface="Arial"/></p:sldMaster>`,
		"ppt/vbaProject.bin":                "x",
	}, "ppt/media/media1.mp4")
	return p
}

func find(c proto.Check, id string) *proto.CheckItem {
	for i := range c.Items {
		if c.Items[i].ID == id {
			return &c.Items[i]
		}
	}
	return nil
}

func testEnv(dir string) Env {
	return Env{
		Fonts:    func() map[string]bool { return map[string]bool{"calibri": true, "calibri light": true, "arial": true} },
		Displays: func() [][2]int { return [][2]int{{1920, 1200}} },
		Folder:   dir,
		GOOS:     "windows",
	}
}

func TestPPTX(t *testing.T) {
	dir := t.TempDir()
	p := samplePPTX(t, dir)
	os.WriteFile(filepath.Join(dir, "MissingFont.ttf"), ttf("Missing Font"), 0o644)
	os.WriteFile(filepath.Join(dir, "clip.mp4"), mp4("avc1"), 0o644)
	c, err := Run(p, "talk.pptx", testEnv(dir))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ level, code, fix, args string }{
		"slides":             {proto.CheckOK, CodeSlides, "", "2|16:9"},
		"aspect":             {proto.CheckWarn, CodeAspect, "", "16:9|1920×1200 (16:10)"},
		"hidden":             {proto.CheckInfo, CodeHidden, "", "2"},
		"font:missing font":  {proto.CheckWarn, CodeFontMissing, proto.FixInstallFont, "Missing Font|MissingFont.ttf"},
		"font:nowhere font":  {proto.CheckWarn, CodeFontMissing, "", "Nowhere Font"},
		"font:embedded sans": {proto.CheckInfo, CodeFontEmbed, "", "Embedded Sans"},
		"fonts":              {proto.CheckOK, CodeFontsOK, "", "3"},
		`video:file:///C:\Users\speaker\Videos\clip.mp4`: {proto.CheckBad, CodeVideoMiss, proto.FixRelink, "clip.mp4|2|clip.mp4"},
		"video:ppt/media/media1.mp4":                     {proto.CheckWarn, CodeVideoHEVC, "", "media1.mp4|2"},
		"video:https://www.youtube.com/embed/x":          {proto.CheckWarn, CodeVideoOnline, "", "https://www.youtube.com/embed/x|2"},
		"feature:Morph":                                  {proto.CheckWarn, CodeNewFeature, "", "Morph|2"},
		"macros":                                         {proto.CheckWarn, CodeMacros, "", ""},
		`ole:file:///C:\data\numbers.xlsx`:               {proto.CheckWarn, CodeOLELinked, "", "numbers.xlsx|2"},
	}
	for id, w := range want {
		it := find(c, id)
		if it == nil {
			t.Errorf("no item %q in %+v", id, c.Items)
			continue
		}
		if it.Level != w.level || it.Code != w.code || it.Fix != w.fix || strings.Join(it.Args, "|") != w.args {
			t.Errorf("%s = %+v, want %+v", id, *it, w)
		}
	}
	if c.Items[0].Level != proto.CheckBad {
		t.Errorf("the worst goes first: %+v", c.Items[0])
	}

	// Relink writes a copy; the speaker's file stays as it was.
	before, _ := os.ReadFile(p)
	out, what, err := Fix(p, `video:file:///C:\Users\speaker\Videos\clip.mp4`, testEnv(dir))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(out) != "talk (Waymark).pptx" || what != "talk (Waymark).pptx" {
		t.Fatalf("copy = %s, %s", out, what)
	}
	if after, _ := os.ReadFile(p); !bytes.Equal(before, after) {
		t.Fatal("the speaker's file changed")
	}
	c2, _ := Run(out, "talk (Waymark).pptx", testEnv(dir))
	if it := find(c2, "video:clip.mp4"); it == nil || it.Code != CodeVideoOK {
		t.Fatalf("relinked video: %+v", c2.Items)
	}
	if find(c2, `video:file:///C:\Users\speaker\Videos\clip.mp4`) != nil {
		t.Fatal("old link still there")
	}
	// The embedded video came through the raw copy intact.
	if it := find(c2, "video:ppt/media/media1.mp4"); it == nil || it.Code != CodeVideoHEVC {
		t.Fatalf("embedded video after copy: %+v", it)
	}
	// Nothing left to relink: the fix says so.
	if _, _, err := Fix(out, "video:clip.mp4", testEnv(dir)); CodeOf(err) != proto.ErrStale {
		t.Fatalf("second fix: %v", err)
	}

	// Install copies the font into this user's folder.
	// HOME, LOCALAPPDATA and the Windows registry key all point at test
	// places, so a run on a real computer leaves its fonts as they are.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	sandboxFonts(t)
	if _, what, err := Fix(p, "font:missing font", testEnv(dir)); err != nil || what != "Missing Font" {
		t.Fatalf("install: %q %v", what, err)
	}
	if _, err := os.Stat(installedFontPath(home, "MissingFont.ttf")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Fix(p, "font:nowhere font", testEnv(dir)); CodeOf(err) != proto.ErrStale {
		t.Fatalf("fix with no file: %v", err)
	}
}

func TestOtherKinds(t *testing.T) {
	dir := t.TempDir()
	env := testEnv(dir)
	key := filepath.Join(dir, "a.key")
	os.WriteFile(key, []byte("x"), 0o644)
	c, _ := Run(key, "a.key", env)
	if it := find(c, "format"); it == nil || it.Code != CodeKeynote || it.Level != proto.CheckBad {
		t.Fatalf("keynote: %+v", c.Items)
	}
	env.GOOS = "darwin"
	c, _ = Run(key, "a.key", env)
	if it := find(c, "format"); it == nil || it.Code != CodeKeynoteMac {
		t.Fatalf("keynote on a Mac: %+v", c.Items)
	}
	odp := filepath.Join(dir, "a.odp")
	writeZip(t, odp, map[string]string{
		"content.xml": `<office:font-face-decls><style:font-face style:name="L" svg:font-family="'Liberation Sans'"/><style:font-face style:name="A" svg:font-family="Arial"/></office:font-face-decls>`,
	})
	c, _ = Run(odp, "a.odp", testEnv(dir))
	if it := find(c, "font:liberation sans"); it == nil || it.Code != CodeFontMissing {
		t.Fatalf("odp: %+v", c.Items)
	}
	txt := filepath.Join(dir, "a.txt")
	os.WriteFile(txt, nil, 0o644)
	if _, err := Run(txt, "a.txt", env); CodeOf(err) != proto.ErrFileType {
		t.Fatalf("txt: %v", err)
	}
	if _, err := Run(filepath.Join(dir, "gone.pptx"), "gone.pptx", env); CodeOf(err) != proto.ErrNotFound {
		t.Fatalf("gone: %v", err)
	}
	bad := filepath.Join(dir, "bad.pptx")
	os.WriteFile(bad, []byte("not a zip"), 0o644)
	c, _ = Run(bad, "bad.pptx", env)
	if it := find(c, "read"); it == nil || it.Level != proto.CheckBad {
		t.Fatalf("bad pptx: %+v", c.Items)
	}
}

func TestPDF(t *testing.T) {
	var objstm bytes.Buffer
	zw := zlib.NewWriter(&objstm)
	zw.Write([]byte(`<</Type/FontDescriptor/FontName/ABCDEF+Roboto-Regular/Flags 32/FontFile2 9 0 R>>`))
	zw.Close()
	pdf := "%PDF-1.7\n" +
		"1 0 obj <</Type/Pages/Kids[2 0 R 3 0 R]/Count 2>> endobj\n" +
		"2 0 obj <</Type/Page/MediaBox[0 0 960 540]/Parent 1 0 R>> endobj\n" +
		"3 0 obj <</Type/Page/MediaBox[0 0 960 540]/Parent 1 0 R>> endobj\n" +
		"4 0 obj <</Type/Font/Subtype/TrueType/BaseFont/FancySerif/FontDescriptor 5 0 R>> endobj\n" +
		"5 0 obj <</Type/FontDescriptor/FontName/FancySerif/Flags 32>> endobj\n" +
		"6 0 obj <</Type/Font/Subtype/Type1/BaseFont/Helvetica>> endobj\n" +
		"7 0 obj <</Type/Font/Subtype/TrueType/BaseFont/ABCDEF+Roboto-Regular/FontDescriptor 8 0 R>> endobj\n" +
		"8 0 obj <</Type/ObjStm/N 1/First 0/Filter/FlateDecode/Length " + strconv.Itoa(objstm.Len()) + ">>stream\n" + objstm.String() + "\nendstream endobj\n" +
		"9 0 obj <</Type/Font/Subtype/TrueType/BaseFont/Arial>> endobj\n%%EOF\n"
	dir := t.TempDir()
	p := filepath.Join(dir, "a.pdf")
	os.WriteFile(p, []byte(pdf), 0o644)
	env := testEnv(dir)
	env.Displays = func() [][2]int { return [][2]int{{1920, 1080}} }
	c, err := Run(p, "a.pdf", env)
	if err != nil {
		t.Fatal(err)
	}
	if it := find(c, "pages"); it == nil || it.Args[0] != "2" || !strings.Contains(it.Args[1], "16:9") {
		t.Fatalf("pages: %+v", c.Items)
	}
	if find(c, "aspect") != nil {
		t.Fatal("16:9 on a 16:9 display is fine")
	}
	if it := find(c, "pdffont:fancyserif"); it == nil || it.Level != proto.CheckWarn {
		t.Fatalf("not embedded: %+v", c.Items)
	}
	if it := find(c, "pdffont:arial"); it == nil || it.Level != proto.CheckInfo {
		t.Fatalf("not embedded but installed: %+v", c.Items)
	}
	if find(c, "pdffont:roboto-regular") != nil || find(c, "pdffont:helvetica") != nil {
		t.Fatalf("embedded or standard fonts reported: %+v", c.Items)
	}
}

func TestHelpers(t *testing.T) {
	if got := slideList([]int{9, 2, 5, 6, 7}); got != "2, 5-7, 9" {
		t.Fatal(got)
	}
	if got := ratio(1024, 768); got != "4:3" {
		t.Fatal(got)
	}
	if fams := Families(ttf("Κάτι Greek")); len(fams) != 1 || fams[0] != "Κάτι Greek" {
		t.Fatal(fams)
	}
	if Families([]byte("junk")) != nil {
		t.Fatal("junk read as a font")
	}
	if got := CopyPath("/a/b (Waymark).pptx"); got != "/a/b (Waymark).pptx" {
		t.Fatal(got)
	}
}
