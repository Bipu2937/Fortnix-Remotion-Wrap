package engine

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/planner"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// Decision is what the engine chose and why, in plain words for the video's log.
type Decision struct {
	Kind   string
	Format string         // "" keeps the kind's own size
	Style  map[string]any // nil keeps the owner's style
	Brand  *store.Brand   // nil keeps the owner's brand
	Notes  []string
}

// Mix counts what the media holds.
type Mix struct {
	Desk, Tall, Photo, Graphic, Logo, Clips, Audio, Lottie int
	MusicSeconds                                           float64
	Visuals                                                []Media // screenshots, photos and graphics, in upload order
	LogoMedia                                              *Media
	MusicName                                              string
}

func countMix(media []Media) Mix {
	var m Mix
	for i := range media {
		x := media[i]
		switch x.Kind {
		case "image":
			switch x.Class {
			case ClassLogo:
				m.Logo++
				if m.LogoMedia == nil {
					m.LogoMedia = &media[i]
				}
				continue
			case ClassScreenDesk:
				m.Desk++
			case ClassScreenTall:
				m.Tall++
			case ClassPhoto:
				m.Photo++
			default:
				m.Graphic++
			}
			m.Visuals = append(m.Visuals, x)
		case "video":
			m.Clips++
		case "audio":
			m.Audio++
			if m.MusicName == "" {
				m.MusicName, m.MusicSeconds = x.Name, x.Seconds
			}
		case "lottie":
			m.Lottie++
		}
	}
	return m
}

var (
	reChangelog = regexp.MustCompile(`(?mi)^#{1,3}\s*\[?v?\d+\.\d+|^#{2,4}\s*(added|fixed|improved|changed)\b`)
	reNumber    = regexp.MustCompile(`(?i)\d[\d,.]*\s*(%|percent|hours?|minutes?|x\b|times|users|customers|teams)|\$\s?\d`)
	reQuote     = regexp.MustCompile(`["\x{201C}][^"\x{201D}]{20,}["\x{201D}]\s*[-\x{2013}\x{2014}]\s*\S`)
)

// TextSignals are what the text alone suggests.
type TextSignals struct {
	Chars                         int
	Code, Changelog               bool
	NumberLines, Quotes, Commands int
}

func readText(corpus string) TextSignals {
	t := TextSignals{Chars: len(strings.TrimSpace(corpus))}
	t.Code = strings.Contains(corpus, "```")
	t.Changelog = reChangelog.MatchString(corpus)
	for _, l := range strings.Split(corpus, "\n") {
		if reNumber.MatchString(l) {
			t.NumberLines++
		}
		if strings.HasPrefix(strings.TrimSpace(l), "$ ") {
			t.Commands++
		}
	}
	t.Quotes = len(reQuote.FindAllString(corpus, -1))
	return t
}

// Decide picks the kind (when asked for "auto"), size, style and brand from the media and text.
// The owner's own choices always win: a size, a style preset or a brand they set stay.
func Decide(r planner.Request, media []Media) Decision {
	mix := countMix(media)
	text := readText(r.Corpus)
	d := Decision{Kind: r.Kind}
	visuals := len(mix.Visuals)

	if d.Kind == "" || d.Kind == "auto" {
		d.Kind, d.Notes = chooseKind(mix, text, visuals)
	}

	// Size: phone screenshots read best full height.
	if r.Format == "" && (d.Kind == "flythrough" || d.Kind == "spotlight") && mix.Tall > mix.Desk && mix.Tall > 0 {
		d.Format = "portrait"
		d.Notes = append(d.Notes, "Portrait size, because most screenshots are from a phone.")
	}

	// Brand: only when it is still the default Fortnix look.
	if b, note := pickBrand(r.Brand, mix); b != nil {
		d.Brand = b
		d.Notes = append(d.Notes, note)
	}

	// Style: only when the owner hasn't picked a preset.
	if r.Style == nil || r.Style["preset"] == nil || r.Style["preset"] == "" {
		st := map[string]any{}
		for k, v := range r.Style {
			st[k] = v
		}
		preset, why := pickPreset(mix, d.Brand, r.Brand)
		st["preset"] = preset
		d.Notes = append(d.Notes, fmt.Sprintf("Style %q, %s.", preset, why))
		if mix.Audio > 0 && d.Kind != "audiogram" {
			if _, set := st["beatSync"]; !set {
				st["beatSync"] = true
				d.Notes = append(d.Notes, "Cuts on the beat of "+mix.MusicName+".")
			}
		}
		if mix.Photo > visuals/2 && mix.Photo > 0 {
			if _, set := st["lightLeaks"]; !set {
				st["lightLeaks"] = true
			}
		}
		d.Style = st
	}
	return d
}

func chooseKind(mix Mix, t TextSignals, visuals int) (string, []string) {
	say := func(kind, why string) (string, []string) {
		return kind, []string{fmt.Sprintf("Video type %q: %s.", kind, why)}
	}
	switch {
	case visuals == 0 && mix.Clips == 0 && mix.Audio > 0 && t.Chars < 400:
		return say("audiogram", "there is music or a voice clip and no pictures")
	case t.Code || t.Commands >= 2:
		return say("demo", "your text has code or terminal commands")
	case t.Changelog && visuals <= 1:
		return say("release", "your text reads like a changelog")
	case mix.Tall >= 2 && mix.Tall >= mix.Desk:
		return say("reel", "most pictures are phone screenshots, which suit a vertical reel")
	case mix.Desk >= 3:
		return say("flythrough", fmt.Sprintf("there are %d desktop screenshots to fly through", mix.Desk))
	case visuals+mix.Clips >= 1:
		return say("promo", "a short ad fits a handful of pictures or clips")
	case t.Quotes >= 1 && t.NumberLines < 2:
		return say("quote", "your text has a customer quote")
	case t.NumberLines >= 2:
		return say("stats", "your text has several numbers worth counting up")
	case t.Chars == 0 && mix.Logo > 0:
		return say("logo", "there is only a logo")
	}
	return say("promo", "a short ad is the safest start")
}

func isDefaultBrand(b store.Brand) bool {
	d := store.FortnixBrand(b.Name)
	return strings.EqualFold(b.Primary, d.Primary) && strings.EqualFold(b.Accent, d.Accent) &&
		strings.EqualFold(b.Background, d.Background) && strings.EqualFold(b.Text, d.Text)
}

// pickBrand takes the brand colours from the logo, or else from the screenshots' accent colours.
func pickBrand(cur store.Brand, mix Mix) (*store.Brand, string) {
	if !isDefaultBrand(cur) {
		if cur.Logo == "" && mix.LogoMedia != nil {
			b := cur
			b.Logo = "asset:" + mix.LogoMedia.Name
			return &b, "Using " + mix.LogoMedia.Name + " as the logo."
		}
		return nil, ""
	}
	var source string
	var cols []string
	if mix.LogoMedia != nil && len(mix.LogoMedia.Colours) > 0 {
		cols, source = mix.LogoMedia.Colours, mix.LogoMedia.Name
	} else {
		// The most saturated colours across the screenshots are usually the UI's accent.
		type c struct {
			hex string
			s   float64
		}
		var all []c
		for _, v := range mix.Visuals {
			if v.Class != ClassScreenDesk && v.Class != ClassScreenTall && v.Class != ClassGraphic {
				continue
			}
			for _, h := range v.Colours {
				_, s, val := hueOf(h)
				all = append(all, c{h, s * val})
			}
		}
		sort.SliceStable(all, func(i, j int) bool { return all[i].s > all[j].s })
		for _, x := range all {
			cols = append(cols, x.hex)
		}
		source = "your screenshots"
	}
	if len(cols) == 0 {
		if mix.LogoMedia != nil && cur.Logo == "" {
			b := cur
			b.Logo = "asset:" + mix.LogoMedia.Name
			return &b, "Using " + mix.LogoMedia.Name + " as the logo."
		}
		return nil, ""
	}
	// Primary: the most vivid colour. Accent: the next one with a clearly different hue,
	// or a split complement.
	sort.SliceStable(cols, func(i, j int) bool {
		_, si, vi := hueOf(cols[i])
		_, sj, vj := hueOf(cols[j])
		return si*vi > sj*vj
	})
	h1, s1, _ := hueOf(cols[0])
	accentHue := math.Mod(h1+150, 360)
	for _, c := range cols[1:] {
		h, s, v := hueOf(c)
		if dh := math.Min(math.Abs(h-h1), 360-math.Abs(h-h1)); dh >= 35 && s > 0.3 && v > 0.3 {
			accentHue = h
			break
		}
	}
	sat := math.Max(0.65, math.Min(0.95, s1))
	b := cur
	b.Background = hsl(h1, 0.4, 0.07)
	b.Text = hsl(h1, 0.3, 0.96)
	b.Primary = brightEnough(h1, sat, b.Background)
	b.Accent = brightEnough(accentHue, 0.75, b.Background)
	if b.Logo == "" && mix.LogoMedia != nil {
		b.Logo = "asset:" + mix.LogoMedia.Name
	}
	return &b, fmt.Sprintf("Brand colours %s and %s, taken from %s, on a dark background.", b.Primary, b.Accent, source)
}

// brightEnough lightens a colour until it stands out (3:1) on the background.
func brightEnough(h, s float64, bg string) string {
	for l := 0.5; l <= 0.86; l += 0.02 {
		if c := hsl(h, s, l); contrast(c, bg) >= 4.5 {
			return c
		}
	}
	return hsl(h, s, 0.8)
}

func pickPreset(mix Mix, newBrand *store.Brand, cur store.Brand) (string, string) {
	brand := cur
	if newBrand != nil {
		brand = *newBrand
	}
	var bright, sat float64
	n := 0
	for _, v := range mix.Visuals {
		if v.Width == 0 {
			continue
		}
		bright += v.Brightness
		sat += v.Saturation
		n++
	}
	if n > 0 {
		bright /= float64(n)
		sat /= float64(n)
	}
	h, s, _ := hueOf(brand.Primary)
	switch {
	case mix.Photo > 0 && mix.Photo >= len(mix.Visuals)/2:
		return "editorial", "a calm, filmic look for photos"
	case n > 0 && bright > 0.75 && sat < 0.15:
		return "minimal", "your screenshots are light and plain, so the frame stays out of the way"
	case (h < 50 || h > 330) && s > 0.4:
		return "sunset", "your brand colour is warm"
	case s > 0.6 && n > 0 && bright < 0.35:
		return "neon", "your screenshots are dark and your brand colour is vivid"
	case mix.Audio > 0 && mix.MusicSeconds > 0 && mix.MusicSeconds < 20:
		return "bold", "short music suits quick, punchy cuts"
	}
	return "fortnix", "the default look, which suits most software"
}
