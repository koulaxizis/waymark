package check

import (
	"encoding/binary"
	"fmt"
	"image"
	_ "image/gif" // the pictures of a folder show
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/koulaxizis/waymark/app/internal/proto"
)

// videoCodecs reads the sample entries of the video tracks of an MP4 or
// QuickTime file: "avc1", "hvc1", "apcn" and so on. It walks the boxes
// moov > trak > mdia > minf > stbl > stsd and reads nothing else.
func videoCodecs(r io.ReaderAt, size int64) []string {
	var out []string
	var walk func(off, end int64, depth int)
	walk = func(off, end int64, depth int) {
		if depth > 8 {
			return
		}
		hdr := make([]byte, 16)
		for off+8 <= end {
			if _, err := r.ReadAt(hdr[:8], off); err != nil {
				return
			}
			l := int64(binary.BigEndian.Uint32(hdr[:4]))
			typ := string(hdr[4:8])
			body := off + 8
			switch l {
			case 0:
				l = end - off
			case 1:
				if _, err := r.ReadAt(hdr[8:16], off+8); err != nil {
					return
				}
				l = int64(binary.BigEndian.Uint64(hdr[8:16]))
				body = off + 16
			}
			if l < 8 || off+l > end {
				return
			}
			switch typ {
			case "moov", "trak", "mdia", "minf", "stbl":
				walk(body, off+l, depth+1)
			case "stsd":
				// version+flags (4), count (4), then the first entry: size (4), format (4).
				b := make([]byte, 16)
				if _, err := r.ReadAt(b, body); err == nil {
					f := string(b[12:16])
					if isVideo(f) {
						out = append(out, f)
					}
				}
			}
			off += l
		}
	}
	walk(0, size, 0)
	return out
}

// isVideo tells a video sample entry from a sound or text one.
func isVideo(f string) bool {
	switch f {
	case "mp4a", "sowt", "twos", "lpcm", "alac", "ac-3", "ec-3", "Opus", "fLaC", "ima4", ".mp3",
		"tx3g", "text", "tmcd", "c608", "wvtt", "mp4s":
		return false
	}
	return strings.TrimSpace(f) != ""
}

// codecClass sorts a video codec into what plays on this system.
func codecClass(f, goos string) (level, code string) {
	switch f {
	case "avc1", "avc3", "mp4v", "jpeg", "mjpa", "mjpb":
		return "", ""
	case "hvc1", "hev1":
		if goos == "windows" || goos == "linux" {
			// Windows needs the paid HEVC extension, many Linux setups lack it.
			return "warn", CodeVideoHEVC
		}
		return "", ""
	case "apcn", "apch", "apcs", "apco", "ap4h", "ap4x":
		if goos == "darwin" {
			return "", ""
		}
		return "bad", CodeVideoProRes
	}
	return "info", CodeVideoCodec
}

// mp4Like are the files whose codec the check reads.
var mp4Like = map[string]bool{".mp4": true, ".m4v": true, ".mov": true}

// checkMovie checks a video the Agent plays itself: whether the built-in
// player takes it, its codec, and a size a laptop may not play smoothly.
func checkMovie(path, ext string, env Env, r *report) {
	if !proto.BuiltinVideoExt[ext] {
		r.add("player", proto.CheckInfo, CodeMovieSystem, "", ext)
	}
	if ext == ".webm" {
		r.add("codec", proto.CheckOK, CodeMovieOK, "", "VP8/VP9")
		return
	}
	if !mp4Like[ext] {
		return // .mkv .avi .wmv: the system's player knows
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return
	}
	info := movieInfo(f, st.Size())
	switch {
	case len(info.codecs) == 0:
		r.add("codec", proto.CheckWarn, CodeUnreadable, "", "no video track found")
	default:
		c := info.codecs[0]
		switch c {
		case "avc1", "avc3":
			r.add("codec", proto.CheckOK, CodeMovieOK, "", "H.264")
		case "hvc1", "hev1":
			// The built-in player on Windows needs the HEVC extension, and
			// many Linux setups have no HEVC at all.
			if env.goos() == "darwin" {
				r.add("codec", proto.CheckOK, CodeMovieOK, "", "HEVC")
			} else {
				r.add("codec", proto.CheckWarn, CodeMovieHEVC, "")
			}
		case "apcn", "apch", "apcs", "apco", "ap4h", "ap4x":
			if env.goos() == "darwin" && !proto.BuiltinVideoExt[ext] {
				r.add("codec", proto.CheckOK, CodeMovieOK, "", "ProRes")
			} else {
				r.add("codec", proto.CheckBad, CodeMovieProRes, "")
			}
		default:
			r.add("codec", proto.CheckInfo, CodeMovieCodec, "", c)
		}
	}
	if info.w > 1920 || info.h > 1080 {
		r.add("resolution", proto.CheckWarn, CodeMovieBig, "", fmt.Sprintf("%d×%d", info.w, info.h))
	}
}

type movie struct {
	codecs []string
	w, h   int // the largest video track, in pixels
}

// movieInfo reads the video codecs and the picture size of an MP4 or
// QuickTime file (moov > trak > tkhd and the stsd boxes).
func movieInfo(r io.ReaderAt, size int64) movie {
	m := movie{codecs: videoCodecs(r, size)}
	var walk func(off, end int64, depth int)
	walk = func(off, end int64, depth int) {
		if depth > 4 {
			return
		}
		hdr := make([]byte, 16)
		for off+8 <= end {
			if _, err := r.ReadAt(hdr[:8], off); err != nil {
				return
			}
			l := int64(binary.BigEndian.Uint32(hdr[:4]))
			typ := string(hdr[4:8])
			body := off + 8
			switch l {
			case 0:
				l = end - off
			case 1:
				if _, err := r.ReadAt(hdr[8:16], off+8); err != nil {
					return
				}
				l = int64(binary.BigEndian.Uint64(hdr[8:16]))
				body = off + 16
			}
			if l < 8 || off+l > end {
				return
			}
			switch typ {
			case "moov", "trak":
				walk(body, off+l, depth+1)
			case "tkhd":
				// version 0: 4+20 bytes, version 1: 4+32, then 8+8 reserved
				// and layer/volume, a 36-byte matrix, width and height (16.16).
				v := make([]byte, 1)
				if _, err := r.ReadAt(v, body); err == nil {
					at := body + 76
					if v[0] == 1 {
						at = body + 88
					}
					b := make([]byte, 8)
					if at+8 <= off+l {
						if _, err := r.ReadAt(b, at); err == nil {
							w := int(binary.BigEndian.Uint32(b[:4]) >> 16)
							h := int(binary.BigEndian.Uint32(b[4:]) >> 16)
							if w*h > m.w*m.h {
								m.w, m.h = w, h
							}
						}
					}
				}
			}
			off += l
		}
	}
	walk(0, size, 0)
	return m
}

// checkImages checks the pictures a folder show would show: the folder, or
// the folder of one picture.
func checkImages(path, rel string, isDir bool) proto.Check {
	dir := path
	if !isDir {
		dir = filepath.Dir(path)
	}
	c := proto.Check{Path: rel, Kind: "images"}
	r := &report{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		r.add("images", proto.CheckBad, CodeUnreadable, "", "the folder cannot be read")
		c.Items = r.items
		return c
	}
	var n int
	var bad, huge []string
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || !proto.ImageExt[strings.ToLower(filepath.Ext(name))] {
			continue
		}
		n++
		w, h, ok := imageSize(filepath.Join(dir, name))
		switch {
		case !ok:
			bad = append(bad, name)
		case w*h > 40_000_000:
			huge = append(huge, name)
		}
	}
	if n == 0 {
		r.add("images", proto.CheckBad, CodeImages, "", "0")
	} else {
		r.add("images", proto.CheckOK, CodeImages, "", strconv.Itoa(n))
	}
	if len(bad) > 0 {
		r.add("image-bad", proto.CheckBad, CodeImageBad, "", shortList(bad))
	}
	if len(huge) > 0 {
		r.add("image-huge", proto.CheckWarn, CodeImageHuge, "", shortList(huge))
	}
	c.Items = r.items
	sortItems(c.Items)
	return c
}

// shortList names up to five files and how many more.
func shortList(names []string) string {
	if len(names) <= 5 {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:5], ", ") + fmt.Sprintf(" (+%d)", len(names)-5)
}

// imageSize reads the size of a picture from its header, without decoding
// it: JPEG, PNG and GIF through the standard library, WebP by its chunks.
func imageSize(p string) (w, h int, ok bool) {
	f, err := os.Open(p)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	head := make([]byte, 30)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if n >= 30 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP" {
		switch string(head[12:16]) {
		case "VP8 ":
			return int(binary.LittleEndian.Uint16(head[26:28]) & 0x3fff), int(binary.LittleEndian.Uint16(head[28:30]) & 0x3fff), true
		case "VP8L":
			b := head[21:25] // 14 bits width-1, 14 bits height-1
			bits := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
			return 1 + int(bits&0x3fff), 1 + int(bits>>14&0x3fff), true
		case "VP8X":
			w := uint32(head[24]) | uint32(head[25])<<8 | uint32(head[26])<<16
			h := uint32(head[27]) | uint32(head[28])<<8 | uint32(head[29])<<16
			return 1 + int(w), 1 + int(h), true
		}
		return 0, 0, false
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, 0, false
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}
