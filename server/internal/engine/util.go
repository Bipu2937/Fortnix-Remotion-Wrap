package engine

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// ---------- colour ----------

func toHex(r, g, b uint8) string { return fmt.Sprintf("#%02X%02X%02X", r, g, b) }

func parseHex(h string) (r, g, b float64, ok bool) {
	h = strings.TrimPrefix(h, "#")
	if len(h) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255, true
}

func colourDistance(a, b string) float64 {
	r1, g1, b1, _ := parseHex(a)
	r2, g2, b2, _ := parseHex(b)
	return 255 * math.Sqrt((r1-r2)*(r1-r2)+(g1-g2)*(g1-g2)+(b1-b2)*(b1-b2))
}

// hsv returns hue in degrees and saturation and value in 0..1.
func hsv(r, g, b float64) (h, s, v float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v = mx
	d := mx - mn
	if mx > 0 {
		s = d / mx
	}
	if d == 0 {
		return 0, s, v
	}
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, v
}

func hueOf(hex string) (h, s, v float64) {
	r, g, b, _ := parseHex(hex)
	return hsv(r, g, b)
}

// hsl builds a colour from hue (degrees), saturation and lightness (0..1).
func hsl(h, s, l float64) string {
	h = math.Mod(h+360, 360)
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	to := func(f float64) uint8 { return uint8(math.Round(math.Max(0, math.Min(1, f+m)) * 255)) }
	return toHex(to(r), to(g), to(b))
}

func luminance(hex string) float64 {
	r, g, b, _ := parseHex(hex)
	lin := func(c float64) float64 {
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// ---------- captions from file names ----------

var (
	camelSplit = regexp.MustCompile(`([a-z])([A-Z])`)
	// Words in a file name that say nothing about the product.
	noiseWords = map[string]bool{
		"img": true, "image": true, "images": true, "screenshot": true, "screenshots": true, "screen": true, "shot": true,
		"scr": true, "capture": true, "photo": true, "pic": true, "dsc": true, "pxl": true, "final": true, "copy": true,
		"edited": true, "new": true, "old": true, "untitled": true, "export": true, "frame": true, "artboard": true,
		"mockup": true, "draft": true, "v": true, "version": true, "png": true, "jpg": true, "jpeg": true, "webp": true,
		"whatsapp": true, "signal": true, "telegram": true, "at": true, "am": true, "pm": true, "and": false,
		"logo": true, "icon": true, "clip": true, "video": true, "movie": true, "recording": true, "track": true, "audio": true,
	}
	months = map[string]bool{"jan": true, "feb": true, "mar": true, "apr": true, "may": true, "jun": true, "jul": true, "aug": true,
		"sep": true, "oct": true, "nov": true, "dec": true}
)

// CaptionFromName turns "02-roster-builder.png" into "Roster builder", and "IMG_32890.jpg" or
// "Screenshot_20261219_163127.png" into "" (they say nothing). Digits are always dropped, so a
// caption never carries a number the guardrail would have to find in the sources.
func CaptionFromName(name string) string {
	base := name
	for {
		ext := strings.LastIndex(base, ".")
		if ext <= 0 {
			break
		}
		base = base[:ext]
	}
	base = camelSplit.ReplaceAllString(base, "$1 $2")
	fields := strings.FieldsFunc(base, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var words []string
	for _, f := range fields {
		l := strings.ToLower(f)
		hasDigit := strings.IndexFunc(l, unicode.IsDigit) >= 0
		switch {
		case hasDigit, noiseWords[l], months[l]:
			continue
		case len(l) == 1 && !(l == "a" && len(words) > 0):
			continue // stray letters, but keep "a" inside a phrase ("clock on from a phone")
		case len(l) >= 12 && !strings.ContainsAny(l, "aeiou"): // hashes and ids
			continue
		}
		words = append(words, l)
	}
	if len(words) == 0 || len(words) > 7 {
		return ""
	}
	s := strings.Join(words, " ")
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---------- text matching ----------

var stopWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an the and or but of to in on for with from by at as is are was were be been it its this that
		these those your you our we they their them our my me i can will just more most all any each every into over than then so
		not no do does did have has had get gets use used using how what when where which who why one two up out about`) {
		stopWords[w] = true
	}
}

func tokens(s string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(f) < 3 || stopWords[f] {
			continue
		}
		f = strings.TrimSuffix(f, "s") // shifts ~ shift, rosters ~ roster
		out = append(out, f)
	}
	return out
}

// similarity is the share of a's words that b also uses.
func similarity(a, b string) float64 {
	ta, tb := tokens(a), tokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	set := map[string]bool{}
	for _, t := range tb {
		set[t] = true
	}
	hit := 0
	for _, t := range ta {
		if set[t] {
			hit++
		}
	}
	return float64(hit) / float64(len(ta))
}

// ---------- media lengths ----------

// mp4Seconds reads the movie header of an MP4, MOV or M4A file.
func mp4Seconds(path string) float64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	var walk func(start, end int64, depth int) float64
	walk = func(start, end int64, depth int) float64 {
		pos := start
		hdr := make([]byte, 16)
		for pos+8 <= end && depth < 4 {
			if _, err := f.ReadAt(hdr[:8], pos); err != nil {
				return 0
			}
			size := int64(binary.BigEndian.Uint32(hdr[:4]))
			typ := string(hdr[4:8])
			head := int64(8)
			if size == 1 {
				if _, err := f.ReadAt(hdr[8:16], pos+8); err != nil {
					return 0
				}
				size, head = int64(binary.BigEndian.Uint64(hdr[8:16])), 16
			} else if size == 0 {
				size = end - pos
			}
			if size < head || pos+size > end+8 {
				return 0
			}
			switch typ {
			case "moov":
				if s := walk(pos+head, pos+size, depth+1); s > 0 {
					return s
				}
			case "mvhd":
				b := make([]byte, 32)
				if _, err := f.ReadAt(b, pos+head); err != nil && err != io.EOF {
					return 0
				}
				if b[0] == 1 {
					ts := binary.BigEndian.Uint32(b[20:24])
					dur := binary.BigEndian.Uint64(b[24:32])
					if ts > 0 {
						return float64(dur) / float64(ts)
					}
				} else {
					ts := binary.BigEndian.Uint32(b[12:16])
					dur := binary.BigEndian.Uint32(b[16:20])
					if ts > 0 {
						return float64(dur) / float64(ts)
					}
				}
				return 0
			}
			pos += size
		}
		return 0
	}
	st, err := f.Stat()
	if err != nil {
		return 0
	}
	return walk(0, st.Size(), 0)
}

// audioSeconds reads WAV headers, MP3 frame headers and MP4 audio (M4A).
func audioSeconds(path string) float64 {
	lower := strings.ToLower(path)
	switch {
	case strings.HasSuffix(lower, ".wav"):
		return wavSeconds(path)
	case strings.HasSuffix(lower, ".mp3"):
		return mp3Seconds(path)
	case strings.HasSuffix(lower, ".m4a"):
		return mp4Seconds(path)
	}
	return 0
}

func wavSeconds(path string) float64 {
	b, err := readHead(path, 1<<16)
	if err != nil || len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return 0
	}
	var byteRate uint32
	for pos := 12; pos+8 <= len(b); {
		id := string(b[pos : pos+4])
		size := binary.LittleEndian.Uint32(b[pos+4 : pos+8])
		switch id {
		case "fmt ":
			if pos+16 <= len(b) {
				byteRate = binary.LittleEndian.Uint32(b[pos+16 : pos+20])
			}
		case "data":
			if byteRate > 0 {
				return float64(size) / float64(byteRate)
			}
			return 0
		}
		pos += 8 + int(size) + int(size%2)
	}
	return 0
}

var mp3Bitrates = []int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}

// mp3Seconds finds the first MPEG-1 Layer III frame and estimates the length from its
// bitrate. Variable-bitrate files with a Xing header use its frame count instead.
func mp3Seconds(path string) float64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	b, err := readHead(path, 1<<17)
	if err != nil {
		return 0
	}
	start := 0
	if len(b) > 10 && string(b[:3]) == "ID3" {
		start = 10 + int(b[6])<<21 | int(b[7])<<14 | int(b[8])<<7 | int(b[9])
	}
	for i := start; i+4 < len(b); i++ {
		if b[i] != 0xFF || b[i+1]&0xFE != 0xFA { // MPEG-1, Layer III
			continue
		}
		bi := int(b[i+2] >> 4)
		if bi == 0 || bi >= len(mp3Bitrates) {
			continue
		}
		if x := strings.Index(string(b[i:min(len(b), i+200)]), "Xing"); x >= 0 && i+x+12 <= len(b) {
			flags := binary.BigEndian.Uint32(b[i+x+4 : i+x+8])
			if flags&1 != 0 {
				frames := binary.BigEndian.Uint32(b[i+x+8 : i+x+12])
				return float64(frames) * 1152 / 44100
			}
		}
		return float64(st.Size()-int64(i)) * 8 / float64(mp3Bitrates[bi]*1000)
	}
	return 0
}

func readHead(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, n)
	k, err := io.ReadFull(f, b)
	if err != nil && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	return b[:k], nil
}
