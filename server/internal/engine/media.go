// Package engine is the offline brain: it looks at a product's media (screenshots, photos,
// logo, clips, music) and any text, and decides the whole video without AI: the kind, size,
// colours, style, scene order, captions, camera moves and timing.
//
// Everything here is plain Go and runs on a phone. It never invents a claim: captions come
// from the owner's text or file names, and the plan still goes through the guardrail.
package engine

import (
	"image"
	"image/color"
	_ "image/gif" // decoders for image.Decode
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// Image classes the engine tells apart.
const (
	ClassLogo       = "logo"
	ClassScreenDesk = "screenshot"       // a desktop or browser screenshot
	ClassScreenTall = "phone-screenshot" // a phone screenshot
	ClassPhoto      = "photo"
	ClassGraphic    = "graphic" // anything else: illustrations, banners
)

// Media is what the engine learned about one uploaded file.
type Media struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`            // image, video, audio, lottie, other
	Class   string `json:"class,omitempty"` // for images, one of the Class constants
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	Caption string `json:"caption,omitempty"` // from the file name, "" when the name says nothing
	// Colours, most common first, as #RRGGBB. Near-white, near-black and transparent pixels
	// are left out, so these are the colours that carry the brand or the UI's accents.
	Colours []string `json:"colours,omitempty"`
	// Brightness 0..1, Saturation 0..1 (of the whole image), Flat 0..1 (share of pixels that
	// match their neighbour: high for UI screenshots and logos, low for photos), Clear 0..1
	// (share of transparent pixels).
	Brightness float64 `json:"brightness,omitempty"`
	Saturation float64 `json:"saturation,omitempty"`
	Flat       float64 `json:"flat,omitempty"`
	Clear      float64 `json:"clear,omitempty"`
	// Focus is where the detail is (0..1 across and down). Spread is the share of the picture
	// that is busy (small means one area worth zooming into).
	FocusX float64 `json:"focusX,omitempty"`
	FocusY float64 `json:"focusY,omitempty"`
	Spread float64 `json:"spread,omitempty"`
	// Seconds, for clips and audio when the file says.
	Seconds float64 `json:"seconds,omitempty"`
}

// Analyse reads every asset of a project. Files it can't decode keep their kind and caption.
func Analyse(dir string, assets []store.Asset) []Media {
	out := make([]Media, 0, len(assets))
	for _, a := range assets {
		m := Media{Name: a.Name, Kind: a.Kind, Caption: CaptionFromName(a.Name)}
		path := filepath.Join(dir, a.Name)
		switch a.Kind {
		case "image":
			analyseImage(path, &m)
		case "video":
			m.Seconds = mp4Seconds(path)
		case "audio":
			m.Seconds = audioSeconds(path)
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool { return naturalLess(out[i].Name, out[j].Name) })
	return out
}

func analyseImage(path string, m *Media) {
	lower := strings.ToLower(m.Name)
	if strings.HasSuffix(lower, ".svg") {
		m.Class = ClassGraphic
		if isLogoName(lower) {
			m.Class = ClassLogo
		}
		return
	}
	f, err := os.Open(path)
	if err != nil {
		m.Class = classByName(lower)
		return
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil { // WebP and anything else the standard library can't read
		m.Class = classByName(lower)
		return
	}
	b := img.Bounds()
	m.Width, m.Height = b.Dx(), b.Dy()
	measure(img, m)
	m.Class = classify(lower, m)
}

func classByName(lower string) string {
	if isLogoName(lower) {
		return ClassLogo
	}
	if strings.Contains(lower, "screen") || strings.Contains(lower, "shot") {
		return ClassScreenDesk
	}
	return ClassGraphic
}

func isLogoName(lower string) bool {
	base := filepath.Base(lower)
	return strings.Contains(base, "logo") || strings.HasPrefix(base, "icon") || strings.Contains(base, "favicon") || strings.Contains(base, "brandmark")
}

// classify decides what an image is from its shape and pixels.
func classify(lower string, m *Media) string {
	if isLogoName(lower) {
		return ClassLogo
	}
	w, h := float64(m.Width), float64(m.Height)
	if w == 0 || h == 0 {
		return ClassGraphic
	}
	maxSide := math.Max(w, h)
	// Small, mostly transparent or flat with few colours: a logo or icon.
	if m.Clear > 0.15 && maxSide <= 1600 {
		return ClassLogo
	}
	if maxSide <= 640 && m.Flat > 0.8 && len(m.Colours) <= 3 && w/h > 0.5 && w/h < 4 {
		return ClassLogo
	}
	tall := h / w
	switch {
	case tall >= 1.6 && m.Flat >= 0.45:
		return ClassScreenTall
	case w/h >= 1.2 && w/h <= 2.6 && m.Flat >= 0.5:
		return ClassScreenDesk
	case m.Flat < 0.45 && m.Saturation > 0.08:
		return ClassPhoto
	case strings.Contains(lower, "screen"):
		if tall >= 1.4 {
			return ClassScreenTall
		}
		return ClassScreenDesk
	}
	return ClassGraphic
}

// measure samples about 160x160 points: colours, brightness, saturation, flatness,
// transparency and where the detail is.
func measure(img image.Image, m *Media) {
	b := img.Bounds()
	const n = 160
	sx := math.Max(1, float64(b.Dx())/n)
	sy := math.Max(1, float64(b.Dy())/n)
	cols, rows := int(float64(b.Dx())/sx), int(float64(b.Dy())/sy)
	if cols < 2 || rows < 2 {
		return
	}
	lum := make([]float64, cols*rows)
	sat := make([]float64, cols*rows)
	vals := make([]float64, cols*rows)
	alpha := make([]bool, cols*rows)
	bins := map[int]int{}
	var sumL, sumS float64
	var opaque, clear int
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+int(float64(x)*sx), b.Min.Y+int(float64(y)*sy))).(color.NRGBA)
			i := y*cols + x
			if c.A < 32 {
				clear++
				continue
			}
			alpha[i] = true
			opaque++
			r, g, bl := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
			l := 0.2126*r + 0.7152*g + 0.0722*bl
			lum[i] = l
			sumL += l
			_, s, v := hsv(r, g, bl)
			sumS += s
			sat[i], vals[i] = s, v
			// Brand-carrying colours only: skip near-white, near-black and greys.
			if s > 0.25 && v > 0.2 {
				bins[int(c.R>>4)<<8|int(c.G>>4)<<4|int(c.B>>4)]++
			}
		}
	}
	total := cols * rows
	m.Clear = float64(clear) / float64(total)
	if opaque == 0 {
		return
	}
	m.Brightness = sumL / float64(opaque)
	m.Saturation = sumS / float64(opaque)

	// Flatness and detail: compare each point with its right and lower neighbour.
	var flat, pairs int
	grad := make([]float64, total)
	for y := 0; y < rows-1; y++ {
		for x := 0; x < cols-1; x++ {
			i := y*cols + x
			if !alpha[i] || !alpha[i+1] || !alpha[i+cols] {
				continue
			}
			d := math.Abs(lum[i]-lum[i+1]) + math.Abs(lum[i]-lum[i+cols])
			pairs++
			if d < 0.02 {
				flat++
			}
			grad[i] = d
		}
	}
	if pairs > 0 {
		m.Flat = float64(flat) / float64(pairs)
	}
	// Where the detail is: split the picture into an 8x8 grid and score each cell by how much
	// colour it holds (the charts, buttons and photos people look at) times how much detail.
	// Window chrome, grey panels, flat colour bars and lines of plain text score low.
	const g = 8
	var colourful, edges [g * g]float64
	var counts [g * g]int
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			i := y*cols + x
			if !alpha[i] {
				continue
			}
			c := (y*g/rows)*g + x*g/cols
			colourful[c] += sat[i] * vals[i]
			edges[c] += grad[i]
			counts[c]++
		}
	}
	var maxEdge float64
	for i := range edges {
		if counts[i] > 0 {
			edges[i] /= float64(counts[i])
			colourful[i] /= float64(counts[i])
		}
		maxEdge = math.Max(maxEdge, edges[i])
	}
	var cells [g * g]float64
	for i := range cells {
		// Colour times detail: a flat coloured header bar or a plain grey panel loses to a
		// colourful area with something going on in it.
		e := 0.0
		if maxEdge > 0 {
			e = edges[i] / maxEdge
		}
		cells[i] = colourful[i] * (0.15 + e)
	}
	var hot float64
	for _, c := range cells {
		hot = math.Max(hot, c)
	}
	if hot > 0 {
		var wsum, wx, wy float64
		n := 0
		for i, c := range cells {
			if c < 0.6*hot {
				continue
			}
			n++
			wx += c * (float64(i%g) + 0.5) / g
			wy += c * (float64(i/g) + 0.5) / g
			wsum += c
		}
		m.FocusX, m.FocusY = wx/wsum, wy/wsum
		m.Spread = float64(n) / float64(g*g)
	} else {
		m.FocusX, m.FocusY, m.Spread = 0.5, 0.5, 1
	}

	// Colours: the biggest bins, merged when close.
	type bin struct{ key, n int }
	var bs []bin
	for k, v := range bins {
		bs = append(bs, bin{k, v})
	}
	sort.Slice(bs, func(i, j int) bool {
		if bs[i].n != bs[j].n {
			return bs[i].n > bs[j].n
		}
		return bs[i].key < bs[j].key
	})
	minShare := opaque / 200 // at least half a percent of the image
	for _, x := range bs {
		if x.n < minShare || len(m.Colours) >= 5 {
			break
		}
		r, g, bl := uint8(x.key>>8&15)*17, uint8(x.key>>4&15)*17, uint8(x.key&15)*17
		hex := toHex(r, g, bl)
		dup := false
		for _, c := range m.Colours {
			if colourDistance(c, hex) < 60 {
				dup = true
				break
			}
		}
		if !dup {
			m.Colours = append(m.Colours, hex)
		}
	}
}

// naturalLess sorts "shot-2" before "shot-10", so numbered uploads keep their order.
func naturalLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		da, db := leadingDigits(a), leadingDigits(b)
		if da != "" && db != "" {
			if len(strings.TrimLeft(da, "0")) != len(strings.TrimLeft(db, "0")) {
				return len(strings.TrimLeft(da, "0")) < len(strings.TrimLeft(db, "0"))
			}
			if da != db {
				return strings.TrimLeft(da, "0") < strings.TrimLeft(db, "0")
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func leadingDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}
