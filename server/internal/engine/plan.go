package engine

import (
	"fmt"
	"math"
	"strings"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/planner"
)

// Kinds whose scenes are made from the media itself. The rest come from the text.
var visualKinds = map[string]int{"flythrough": 8, "reel": 5, "promo": 4, "spotlight": 5}

// Apply puts the decision into the request: kind, size, style and brand.
func Apply(r planner.Request, d Decision) planner.Request {
	r.Kind = d.Kind
	if r.Format == "" && d.Format != "" {
		r.Format = d.Format
	}
	if d.Style != nil {
		r.Style = d.Style
	}
	if d.Brand != nil {
		r.Brand = *d.Brand
	}
	return r
}

// Plan builds the whole video with no AI. r should already have the decision applied.
// It returns the props and plain notes on what it chose.
func Plan(r planner.Request, media []Media) (map[string]any, []string) {
	mix := countMix(media)
	var notes []string
	limit, visual := visualKinds[r.Kind]
	if !visual || len(mix.Visuals)+mix.Clips == 0 {
		props := planner.Offline(r)
		notes = append(notes, "Scenes written from your text.")
		return withMusicTiming(props, mix, &notes), notes
	}

	// Title, subtitle, call to action and ranked lines from the text, if there is any.
	text := r
	text.Kind = "spotlight"
	off := planner.Offline(text)
	var lines []map[string]any
	if strings.TrimSpace(r.Corpus) != "" {
		if arr, ok := off["scenes"].([]map[string]any); ok {
			for _, sc := range arr {
				if _, hasImg := sc["image"]; hasImg {
					delete(sc, "image")
				}
				lines = append(lines, sc)
			}
		}
	}
	used := make([]bool, len(lines))
	pick := func(caption string) map[string]any {
		best, bestScore := -1, 0.3
		if caption != "" {
			for i, l := range lines {
				if used[i] {
					continue
				}
				s := similarity(caption, fmt.Sprint(l["headline"], " ", l["body"], " ", l["caption"]))
				if s > bestScore {
					best, bestScore = i, s
				}
			}
		}
		if best < 0 {
			for i := range lines {
				if !used[i] {
					best = i
					break
				}
			}
		}
		if best < 0 {
			return nil
		}
		used[best] = true
		return lines[best]
	}

	type item struct {
		m    Media
		clip bool
	}
	var items []item
	for _, v := range mix.Visuals {
		items = append(items, item{m: v})
	}
	for _, x := range media {
		if x.Kind == "video" {
			items = append(items, item{m: x, clip: true})
		}
	}
	if len(items) > limit {
		items = items[:limit]
		notes = append(notes, fmt.Sprintf("Used the first %d pictures and clips; a %s works best with up to %d.", limit, r.Kind, limit))
	}

	matched, fromNames := 0, 0
	scenes := []any{}
	for i, it := range items {
		sc := map[string]any{}
		line := pick(it.m.Caption)
		if line != nil {
			matched++
			sc["headline"] = line["headline"]
			if b, ok := line["body"]; ok && r.Kind != "promo" && r.Kind != "reel" {
				sc["body"] = b
			}
			if v, ok := line["voiceover"]; ok {
				sc["voiceover"] = v
			}
			if it.m.Caption != "" && r.Kind == "flythrough" && !strings.EqualFold(it.m.Caption, fmt.Sprint(line["headline"])) && len(strings.Fields(it.m.Caption)) <= 4 {
				sc["caption"] = it.m.Caption
			}
		} else if it.m.Caption != "" {
			sc["headline"] = it.m.Caption
			fromNames++
		} else if i == 0 {
			sc["headline"] = r.Brand.Name
		}
		if it.clip {
			sc["layout"] = "video"
			sc["video"] = "asset:" + it.m.Name
			if it.m.Seconds > 0 && mix.MusicSeconds == 0 {
				sc["seconds"] = round2(clamp(it.m.Seconds, 3, 8))
			}
			if sc["headline"] == nil {
				sc["headline"] = ""
			}
		} else {
			sc["layout"] = "screenshot"
			sc["image"] = "asset:" + it.m.Name
			device, camera := framing(it.m, i, r.Kind)
			if device != "" {
				sc["device"] = device
			}
			sc["camera"] = camera
			sc["focus"] = map[string]any{"x": round2(clamp(it.m.FocusX, 0.15, 0.85)), "y": round2(clamp(it.m.FocusY, 0.15, 0.85))}
		}
		scenes = append(scenes, sc)
	}
	// Spotlights and reels may add text-only scenes the pictures didn't use.
	if r.Kind == "spotlight" || r.Kind == "reel" {
		for i, l := range lines {
			if len(scenes) >= limit {
				break
			}
			if !used[i] {
				scenes = append(scenes, l)
			}
		}
	}
	switch {
	case matched > 0 && fromNames > 0:
		notes = append(notes, fmt.Sprintf("Matched %d pictures to lines of your text by their file names; %d use their file names as headlines.", matched, fromNames))
	case matched > 0:
		notes = append(notes, fmt.Sprintf("Matched %d pictures to lines of your text.", matched))
	case fromNames > 0:
		notes = append(notes, fmt.Sprintf("Headlines for %d pictures come from their file names.", fromNames))
	}
	notes = append(notes, "Scenes follow the order of the file names; the camera moves toward the busiest part of each picture.")

	m := map[string]any{"title": off["title"], "subtitle": off["subtitle"], "scenes": scenes}
	if c, ok := off["cta"]; ok {
		m["cta"] = c
	}
	props := planner.Normalise(m, r)
	return withMusicTiming(props, mix, &notes), notes
}

// framing picks a device frame and a camera move for a picture.
func framing(m Media, i int, kind string) (device, camera string) {
	switch m.Class {
	case ClassScreenTall:
		return "phone", "parallax"
	case ClassScreenDesk:
		device = "browser"
		if kind == "flythrough" && i%3 == 2 {
			device = "laptop"
		}
		if m.Spread > 0 && m.Spread <= 0.25 {
			return device, "zoom" // one busy area: push in on it
		}
		if kind == "flythrough" {
			return device, []string{"tilt", "pan", "orbit"}[i%3]
		}
		return device, "zoom"
	case ClassPhoto:
		return "", "zoom" // a slow push in, like a Ken Burns move
	}
	return "", "pan"
}

// withMusicTiming spreads the scenes over the music, so the video ends with the track.
func withMusicTiming(props map[string]any, mix Mix, notes *[]string) map[string]any {
	if mix.MusicSeconds <= 0 || props["kind"] == "audiogram" {
		return props
	}
	scenes, _ := props["scenes"].([]map[string]any)
	if len(scenes) == 0 {
		return props
	}
	total := clamp(mix.MusicSeconds, 8, 45)
	per := round2(clamp((total-5.5)/float64(len(scenes)), 2.5, 7))
	for _, sc := range scenes {
		if _, set := sc["seconds"]; !set {
			sc["seconds"] = per
		}
	}
	*notes = append(*notes, fmt.Sprintf("Each scene lasts about %.1f s so the video fits %s (%.0f s).", per, mix.MusicName, mix.MusicSeconds))
	return props
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
func round2(v float64) float64        { return math.Round(v*100) / 100 }

// NamesSource is source text for media-only projects: the product's name and the captions
// taken from file names. The guardrail needs some source text, and these are the owner's
// own words (the names they gave their files).
func NamesSource(product string, media []Media) string {
	var b strings.Builder
	b.WriteString(product + "\n\n")
	for _, m := range media {
		if m.Caption != "" {
			b.WriteString(m.Caption + "\n")
		}
	}
	return b.String()
}
