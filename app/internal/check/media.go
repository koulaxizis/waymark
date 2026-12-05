package check

import (
	"encoding/binary"
	"io"
	"strings"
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
