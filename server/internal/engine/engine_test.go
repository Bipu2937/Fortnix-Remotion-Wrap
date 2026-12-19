package engine

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/planner"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A UI screenshot: a flat light page with a busy, colourful panel at (bx, by).
func screenshot(w, h int, bx, by float64, accent color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rnd := rand.New(rand.NewSource(1))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBA{246, 247, 250, 255}
			if y < h/14 {
				c = accent // a header bar in the brand colour
			}
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			if math.Abs(fx-bx) < 0.12 && math.Abs(fy-by) < 0.12 {
				v := uint8(rnd.Intn(200))
				c = color.NRGBA{v, uint8(255 - v), 120, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func logo(c color.NRGBA) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 400, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 400; x++ {
			dx, dy := float64(x-200), float64(y-200)
			if dx*dx+dy*dy < 120*120 {
				img.Set(x, y, c)
			}
		}
	}
	return img
}

func photo(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rnd := rand.New(rand.NewSource(2))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{uint8(x * 255 / w), uint8(rnd.Intn(255)), uint8(y * 255 / h), 255})
		}
	}
	return img
}

func wav(t *testing.T, path string, seconds float64) {
	t.Helper()
	rate, n := 8000, int(8000*seconds)
	var b bytes.Buffer
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	w(uint32(36 + n))
	b.WriteString("WAVEfmt ")
	w(uint32(16))
	w(uint16(1))
	w(uint16(1))
	w(uint32(rate))
	w(uint32(rate)) // byte rate: 8-bit mono
	w(uint16(1))
	w(uint16(8))
	b.WriteString("data")
	w(uint32(n))
	b.Write(make([]byte, n))
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assets(dir string) []store.Asset {
	var out []store.Asset
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		out = append(out, store.Asset{Name: e.Name(), Kind: store.AssetKind(e.Name())})
	}
	return out
}

func TestCaptionFromName(t *testing.T) {
	cases := map[string]string{
		"02-roster-builder.png":              "Roster builder",
		"IMG_32890.jpg":                      "",
		"Screenshot_20261219_163127.png":     "",
		"clockOnFromPhone.png":               "Clock on from phone",
		"Screen Shot 2026-12-01 at 9.41.png": "",
		"logo.svg":                           "",
		"wage-cost-view_final_v2.png":        "Wage cost view",
		"a1b2c3d4e5f6g7h8i9.png":             "",
	}
	for in, want := range cases {
		if got := CaptionFromName(in); got != want {
			t.Errorf("CaptionFromName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNaturalOrder(t *testing.T) {
	if !naturalLess("shot-2.png", "shot-10.png") || naturalLess("shot-10.png", "shot-2.png") {
		t.Fatal("numbers in names should sort as numbers")
	}
}

// Media alone: three desktop screenshots, a logo and a track become a fly-through with the
// logo's colours, focus on the busy part of each screenshot, and scenes timed to the music.
func TestMediaOnlyFlythrough(t *testing.T) {
	dir := t.TempDir()
	red := color.NRGBA{220, 40, 50, 255}
	writePNG(t, filepath.Join(dir, "01-roster-builder.png"), screenshot(1600, 1000, 0.75, 0.7, red))
	writePNG(t, filepath.Join(dir, "02-wage-cost.png"), screenshot(1600, 1000, 0.3, 0.4, red))
	writePNG(t, filepath.Join(dir, "IMG_32890.png"), screenshot(1440, 900, 0.5, 0.5, red))
	writePNG(t, filepath.Join(dir, "logo.png"), logo(red))
	wav(t, filepath.Join(dir, "track.wav"), 20)

	media := Analyse(dir, assets(dir))
	byName := map[string]Media{}
	for _, m := range media {
		byName[m.Name] = m
	}
	if c := byName["01-roster-builder.png"].Class; c != ClassScreenDesk {
		t.Fatalf("screenshot classed as %q (%+v)", c, byName["01-roster-builder.png"])
	}
	if c := byName["logo.png"].Class; c != ClassLogo {
		t.Fatalf("logo classed as %q", c)
	}
	if s := byName["track.wav"].Seconds; math.Abs(s-20) > 0.01 {
		t.Fatalf("wav length %v", s)
	}
	if f := byName["01-roster-builder.png"]; f.FocusX < 0.6 || f.FocusY < 0.55 {
		t.Fatalf("focus should be near the busy panel at (0.75, 0.7), got (%.2f, %.2f)", f.FocusX, f.FocusY)
	}

	req := planner.Request{Kind: "auto", ProjectName: "Rosterly", Brand: store.FortnixBrand("Rosterly"), Assets: assets(dir),
		Corpus: NamesSource("Rosterly", media)}
	d := Decide(req, media)
	if d.Kind != "flythrough" {
		t.Fatalf("kind %q, want flythrough (%v)", d.Kind, d.Notes)
	}
	if d.Brand == nil || d.Brand.Logo != "asset:logo.png" {
		t.Fatalf("brand not taken from the logo: %+v", d.Brand)
	}
	if h, _, _ := hueOf(d.Brand.Primary); h > 20 && h < 340 {
		t.Fatalf("primary %s is not the logo's red", d.Brand.Primary)
	}
	if contrast(d.Brand.Primary, d.Brand.Background) < 4.5 || contrast(d.Brand.Text, d.Brand.Background) < 7 {
		t.Fatalf("palette not readable: %+v", d.Brand)
	}
	if d.Style["beatSync"] != true {
		t.Fatalf("music should turn on beat sync: %v", d.Style)
	}

	props, notes := Plan(Apply(req, d), media)
	scenes := props["scenes"].([]map[string]any)
	if len(scenes) != 3 {
		t.Fatalf("want 3 scenes, got %d: %v", len(scenes), scenes)
	}
	if scenes[0]["headline"] != "Roster builder" || scenes[0]["image"] != "asset:01-roster-builder.png" {
		t.Fatalf("first scene: %v", scenes[0])
	}
	if scenes[2]["headline"] != "" {
		t.Fatalf("a picture whose name says nothing gets no made-up headline: %v", scenes[2])
	}
	if _, ok := scenes[0]["focus"]; !ok {
		t.Fatal("focus point lost")
	}
	if sec, _ := scenes[0]["seconds"].(float64); sec < 2.5 || sec > 7 {
		t.Fatalf("scene length %v not fitted to the music", scenes[0]["seconds"])
	}
	if props["audio"] == nil || props["kind"] != "flythrough" {
		t.Fatalf("props: %v", props)
	}
	if len(notes) == 0 || len(d.Notes) == 0 {
		t.Fatal("the engine should say what it decided")
	}
}

// Phone screenshots become a vertical reel in phone frames; a photo set becomes a promo
// with the editorial look; music alone becomes an audiogram.
func TestKindChoices(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a-clock-on.png", "b-approve.png"} {
		writePNG(t, filepath.Join(dir, n), screenshot(540, 1170, 0.5, 0.5, color.NRGBA{20, 120, 220, 255}))
	}
	media := Analyse(dir, assets(dir))
	d := Decide(planner.Request{Kind: "auto", Brand: store.FortnixBrand("X"), Corpus: "X"}, media)
	if d.Kind != "reel" {
		t.Fatalf("phone screenshots: kind %q (%v) classes %v %v", d.Kind, d.Notes, media[0].Class, media[1].Class)
	}
	props, _ := Plan(Apply(planner.Request{Kind: "auto", Brand: store.FortnixBrand("X"), Corpus: "X", Assets: assets(dir)}, d), media)
	if sc := props["scenes"].([]map[string]any); sc[0]["device"] != "phone" {
		t.Fatalf("phone screenshot should sit in a phone frame: %v", sc[0])
	}

	dir2 := t.TempDir()
	writePNG(t, filepath.Join(dir2, "team.png"), photo(1200, 800))
	writePNG(t, filepath.Join(dir2, "cafe.png"), photo(1200, 800))
	m2 := Analyse(dir2, assets(dir2))
	if m2[0].Class != ClassPhoto {
		t.Fatalf("photo classed as %q (flat %.2f sat %.2f)", m2[0].Class, m2[0].Flat, m2[0].Saturation)
	}
	d2 := Decide(planner.Request{Kind: "auto", Brand: store.FortnixBrand("X"), Corpus: "X"}, m2)
	if d2.Kind != "promo" || d2.Style["preset"] != "editorial" {
		t.Fatalf("photos: %q %v", d2.Kind, d2.Style)
	}

	dir3 := t.TempDir()
	wav(t, filepath.Join(dir3, "episode.wav"), 30)
	m3 := Analyse(dir3, assets(dir3))
	if d3 := Decide(planner.Request{Kind: "auto", Brand: store.FortnixBrand("X")}, m3); d3.Kind != "audiogram" {
		t.Fatalf("audio only: %q", d3.Kind)
	}
}

// With text, pictures are matched to the line that talks about the same thing.
func TestMatchesPicturesToText(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "1-wage-cost.png"), screenshot(1600, 1000, 0.5, 0.5, color.NRGBA{20, 180, 160, 255}))
	writePNG(t, filepath.Join(dir, "2-clock-on.png"), screenshot(1600, 1000, 0.5, 0.5, color.NRGBA{20, 180, 160, 255}))
	media := Analyse(dir, assets(dir))
	corpus := "# Rosterly\n\nRostering for cafes.\n\n## Clock on from a phone\n\nStaff clock on and off from their own phone.\n\n## Wage cost\n\nSee the wage cost of the roster as you build it.\n"
	req := planner.Request{Kind: "promo", ProjectName: "Rosterly", Brand: store.FortnixBrand("Rosterly"), Assets: assets(dir), Corpus: corpus}
	props, _ := Plan(Apply(req, Decide(req, media)), media)
	sc := props["scenes"].([]map[string]any)
	if !strings.Contains(strings.ToLower(sc[0]["headline"].(string)), "wage") || !strings.Contains(strings.ToLower(sc[1]["headline"].(string)), "clock") {
		t.Fatalf("pictures not matched to their lines: %v / %v", sc[0], sc[1])
	}
}

func TestMP4Duration(t *testing.T) {
	var b bytes.Buffer
	box := func(typ string, body []byte) []byte {
		out := make([]byte, 8+len(body))
		binary.BigEndian.PutUint32(out, uint32(len(out)))
		copy(out[4:], typ)
		copy(out[8:], body)
		return out
	}
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:], 600)  // timescale
	binary.BigEndian.PutUint32(mvhd[16:], 4500) // duration: 7.5 s
	b.Write(box("ftyp", []byte("isom0000")))
	b.Write(box("moov", box("mvhd", mvhd)))
	path := filepath.Join(t.TempDir(), "clip.mp4")
	_ = os.WriteFile(path, b.Bytes(), 0o644)
	if s := mp4Seconds(path); math.Abs(s-7.5) > 0.001 {
		t.Fatalf("mp4 length %v", s)
	}
}
