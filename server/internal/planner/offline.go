package planner

import (
	"regexp"
	"sort"
	"strings"
)

// Offline builds a plan without any AI, by lifting headings, sentences, list
// items and changelog entries straight out of the source text. The copy is
// plainer than a model's, but every word is the customer's own, so it passes
// the guardrail by construction. It is also the fallback when the AI backend
// fails three times.

var (
	reHeading  = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*$`)
	reBullet   = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+(.+)$`)
	reOrdered  = regexp.MustCompile(`^\s*\d+[.)]\s+`)
	reFigure   = regexp.MustCompile(`(?i)(?:[$€£]\s?)?\d[\d,]*(?:\.\d+)?\s?(?:%|x\b|k\b|\+)?(?:\s?(?:hours?|minutes?|days?|weeks?|months?|years?|staff|people|customers|businesses|shifts|users|teams|sites|venues|stores))?`)
	reQuoted   = regexp.MustCompile(`["\x{201c}]([^"\x{201d}]{12,240})["\x{201d}](?:\s*(?:[-\x{2013}\x{2014}]|,)\s*([A-Z][\w.,' -]{1,60}))?`)
	reVersion  = regexp.MustCompile(`(?i)^#{1,4}\s*\[?v?(\d+\.\d+(?:\.\d+)?(?:[-+][\w.]+)?)\]?\s*(?:[-–—:(]\s*)?(.*?)\)?\s*$`)
	reSection  = regexp.MustCompile(`(?i)^#{2,6}\s*(added|new|features?|changed|improved|improvements?|updated|enhancements?|fixed|fixes|bug ?fixes)\b`)
	reConvent  = regexp.MustCompile(`(?i)^(feat|feature|fix|perf|improve|refactor)(\([^)]*\))?!?:\s*(.+)$`)
	reDomain   = regexp.MustCompile(`(?i)\b(?:https?://)?((?:[a-z0-9-]+\.)+(?:com|au|app|io|dev|ai|net|org|co|nz|uk|tech|so|xyz)(?:\.[a-z]{2})?)\b`)
	reMdInline = regexp.MustCompile("[*_`]+|\\[([^\\]]*)\\]\\([^)]*\\)")
	reSentEnd  = regexp.MustCompile(`([.!?])\s+`)
	reWord     = regexp.MustCompile(`[A-Za-z][A-Za-z0-9'-]+`)
)

type line struct {
	text    string
	heading string // nearest heading above
	bullet  bool
	ordered bool // numbered list item
}

func clean(s string) string {
	s = reMdInline.ReplaceAllStringFunc(s, func(m string) string {
		if sm := reMdInline.FindStringSubmatch(m); sm != nil && sm[1] != "" {
			return sm[1]
		}
		return ""
	})
	return strings.Join(strings.Fields(s), " ")
}

func words(s string) int { return len(strings.Fields(s)) }

func hasEmoji(s string) bool {
	for _, r := range s {
		if r >= 0x1F000 || (r >= 0x2600 && r <= 0x27BF) {
			return true
		}
	}
	return false
}

// parse splits the corpus into headings, sentences and list items.
func parse(corpus string) (headings []string, sentences []line, bullets []line) {
	cur := ""
	inFence := false
	for _, raw := range strings.Split(corpus, "\n") {
		t := strings.TrimSpace(raw)
		if strings.HasPrefix(t, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if t == "" || hasEmoji(t) {
			continue
		}
		if m := reHeading.FindStringSubmatch(t); m != nil {
			h := clean(m[2])
			// The corpus labels each source with "### <title>"; long titles
			// (page titles with site names) make poor headlines.
			if words(h) >= 2 && words(h) <= 9 {
				headings = append(headings, h)
			}
			cur = h
			continue
		}
		if m := reBullet.FindStringSubmatch(t); m != nil {
			b := strings.TrimRight(clean(m[1]), ".;:")
			if words(b) >= 1 && words(b) <= 12 {
				bullets = append(bullets, line{text: b, heading: cur, bullet: true, ordered: reOrdered.MatchString(t)})
			}
			continue
		}
		para := clean(t)
		for _, s := range reSentEnd.Split(para+" ", -1) {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			n := words(s)
			if n >= 4 && n <= 26 {
				sentences = append(sentences, line{text: s, heading: cur})
			}
		}
	}
	return
}

func keywords(brief string) []string {
	var out []string
	for _, w := range reWord.FindAllString(strings.ToLower(brief), -1) {
		if len(w) > 3 {
			out = append(out, w)
		}
	}
	return out
}

func score(s string, kw []string) int {
	l := strings.ToLower(s)
	n := 0
	for _, k := range kw {
		if strings.Contains(l, k) {
			n += 3
		}
	}
	return n
}

// shortHeadline returns a headline lifted from the sentence itself.
func shortHeadline(s string) (string, bool) {
	s = strings.TrimRight(s, ".!")
	if words(s) <= 8 {
		return s, true
	}
	for _, sep := range []string{": ", " - ", " – ", ", ", "; "} {
		if i := strings.Index(s, sep); i > 0 {
			h := s[:i]
			if w := words(h); w >= 2 && w <= 8 {
				return h, false
			}
		}
	}
	f := strings.Fields(s)
	return strings.Join(f[:6], " "), false
}

func firstDomain(corpus string) string {
	if m := reDomain.FindStringSubmatch(corpus); m != nil {
		return strings.TrimPrefix(strings.ToLower(m[1]), "www.")
	}
	return ""
}

func Offline(r Request) map[string]any {
	headings, sentences, bullets := parse(r.Corpus)
	kw := keywords(r.Brief)

	title := r.Brand.Name
	if title == "" {
		title = r.ProjectName
	}
	// A short heading that names the product makes a better cover.
	for _, h := range headings {
		if words(h) <= 7 && strings.Contains(strings.ToLower(h), strings.ToLower(title)) {
			title = h
			break
		}
	}
	subtitle := ""
	for _, s := range sentences {
		if words(s.text) <= 12 {
			subtitle = strings.TrimRight(s.text, ".")
			break
		}
	}

	var images []string
	for _, a := range r.Assets {
		if a.Kind == "image" && !strings.HasPrefix(strings.ToLower(a.Name), "logo") {
			images = append(images, "asset:"+a.Name)
		}
	}

	m := map[string]any{"title": title, "subtitle": subtitle}
	if d := firstDomain(r.Corpus); d != "" {
		m["cta"] = map[string]any{"text": "Visit " + d, "url": d}
	} else {
		m["cta"] = map[string]any{"text": r.Brand.Name}
	}

	if r.Kind == "release" {
		rel, summary := parseChangelog(r.Corpus)
		if rel != nil {
			m["release"] = rel
			m["title"] = strings.TrimSpace(r.Brand.Name + " " + rel["version"].(string))
			if summary != "" {
				m["subtitle"] = summary
			}
		}
		m["scenes"] = []any{map[string]any{"headline": "What is new"}}
		return Normalise(m, r)
	}

	tagline := subtitle
	if r.Brand.Tagline != "" {
		tagline = r.Brand.Tagline
	}
	switch r.Kind {
	case "logo":
		sc := map[string]any{"layout": "logo", "headline": r.Brand.Name}
		if tagline != "" && words(tagline) <= 8 {
			sc["body"] = tagline
		}
		m["title"] = r.Brand.Name
		m["scenes"] = []any{sc}
		return Normalise(m, r)
	case "lowerthird":
		sc := map[string]any{"layout": "lowerthird", "headline": r.Brand.Name}
		if tagline != "" && words(tagline) <= 10 {
			sc["body"] = tagline
		}
		m["title"] = r.Brand.Name
		m["scenes"] = []any{sc}
		return Normalise(m, r)
	case "audiogram":
		sc := map[string]any{"layout": "audiogram", "headline": title}
		if subtitle != "" {
			sc["body"] = subtitle
		}
		m["scenes"] = []any{sc}
		return Normalise(m, r)
	case "demo":
		if sc := offlineDemo(r.Corpus); len(sc) > 0 {
			hook := map[string]any{"layout": "kinetic", "headline": title}
			if subtitle != "" && words(subtitle) <= 8 {
				hook["bullets"] = []any{subtitle}
			}
			m["scenes"] = append([]any{hook}, sc...)
			return Normalise(m, r)
		}
	case "stats":
		if sc := offlineStats(sentences); len(sc) > 0 {
			m["scenes"] = sc
			return Normalise(m, r)
		}
	case "quote":
		if sc := offlineQuotes(r.Corpus); len(sc) > 0 {
			m["scenes"] = sc
			return Normalise(m, r)
		}
	case "howto":
		if sc := offlineSteps(bullets); sc != nil {
			m["scenes"] = []any{sc}
			return Normalise(m, r)
		}
	}

	want := 4
	switch r.Kind {
	case "promo":
		want = 3
	case "flythrough":
		want = len(images)
		if want < 3 {
			want = 3
		}
		if want > 6 {
			want = 6
		}
	case "spotlight":
		want = 4
	}

	// Rank sentences: brief keywords first, then earlier in the text.
	type ranked struct {
		line
		i, s int
	}
	top := ""
	if len(headings) > 0 {
		top = headings[0]
	}
	rs := make([]ranked, len(sentences))
	for i, s := range sentences {
		sc := score(s.text, kw)
		// Sentences inside a section ("## Pricing") usually say something
		// specific; the intro under the product name is already the subtitle.
		if s.heading != "" && s.heading != top {
			sc++
		}
		rs[i] = ranked{s, i, sc}
	}
	sort.SliceStable(rs, func(a, b int) bool { return rs[a].s > rs[b].s })

	usedHead := map[string]bool{title: true}
	seen := map[string]bool{subtitle: true}
	var scenes []any
	for _, s := range rs {
		if len(scenes) >= want {
			break
		}
		if seen[s.text] {
			continue
		}
		seen[s.text] = true
		sc := map[string]any{}
		h, whole := shortHeadline(s.text)
		if s.heading != "" && !usedHead[s.heading] && words(s.heading) <= 8 {
			sc["headline"] = s.heading
			sc["body"] = s.text
			usedHead[s.heading] = true
		} else {
			sc["headline"] = h
			if !whole {
				sc["body"] = s.text
			}
		}
		if s.heading != "" && words(s.heading) <= 4 && s.heading != sc["headline"] {
			sc["caption"] = s.heading
		}
		var bl []any
		for _, b := range bullets {
			if b.heading == s.heading && words(b.text) <= 6 && len(bl) < 4 {
				bl = append(bl, b.text)
			}
		}
		if b, ok := sc["body"].(string); ok && b != "" {
			sc["voiceover"] = b
		} else {
			sc["voiceover"] = s.text
		}
		if r.Kind == "promo" {
			// Promo scenes are a few big words each.
			sc["headline"] = h
			delete(sc, "body")
			delete(sc, "caption")
		}
		if len(bl) > 0 && r.Kind != "flythrough" && r.Kind != "promo" {
			sc["bullets"] = bl
		}
		scenes = append(scenes, sc)
	}
	// Not enough sentences: fall back to list items.
	for _, b := range bullets {
		if len(scenes) >= want {
			break
		}
		if seen[b.text] {
			continue
		}
		seen[b.text] = true
		scenes = append(scenes, map[string]any{"headline": b.text})
	}
	for i, sc := range scenes {
		if len(images) > 0 && (r.Kind == "flythrough" || i < len(images)) {
			sc.(map[string]any)["image"] = images[i%len(images)]
		}
	}
	m["scenes"] = scenes
	return Normalise(m, r)
}

// parseChangelog reads the newest version block of a changelog.
func parseChangelog(corpus string) (map[string]any, string) {
	lines := strings.Split(corpus, "\n")
	start := -1
	var version, rest string
	for i, l := range lines {
		if m := reVersion.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			start, version, rest = i, m[1], strings.TrimSpace(m[2])
			break
		}
	}
	if start < 0 {
		return nil, ""
	}
	// Keep the version as the changelog writes it ("v1.4" or "1.4").
	if strings.HasPrefix(strings.ToLower(strings.TrimLeft(strings.TrimSpace(lines[start]), "#[ ")), "v") {
		version = "v" + version
	}
	section := "new"
	var items []any
	summary := ""
	for _, l := range lines[start+1:] {
		t := strings.TrimSpace(l)
		if reVersion.MatchString(t) {
			break
		}
		if m := reSection.FindStringSubmatch(t); m != nil {
			k := strings.ToLower(m[1])
			switch {
			case strings.HasPrefix(k, "fix") || strings.HasPrefix(k, "bug"):
				section = "fixed"
			case strings.HasPrefix(k, "add") || strings.HasPrefix(k, "new") || strings.HasPrefix(k, "feat"):
				section = "new"
			default:
				section = "improved"
			}
			continue
		}
		if m := reBullet.FindStringSubmatch(t); m != nil {
			txt := clean(m[1])
			typ := section
			if c := reConvent.FindStringSubmatch(txt); c != nil {
				switch strings.ToLower(c[1]) {
				case "fix":
					typ = "fixed"
				case "feat", "feature":
					typ = "new"
				default:
					typ = "improved"
				}
				txt = c[3]
			}
			txt = strings.TrimRight(txt, ".")
			if words(txt) > 10 {
				if h, _ := shortHeadline(txt); h != "" {
					txt = h
				}
			}
			if txt != "" && len(items) < 8 {
				items = append(items, map[string]any{"type": typ, "text": txt})
			}
			continue
		}
		if summary == "" && t != "" && !strings.HasPrefix(t, "#") && words(t) <= 14 {
			summary = strings.TrimRight(clean(t), ".")
		}
	}
	rel := map[string]any{"version": version, "items": items}
	if rest != "" {
		rel["date"] = strings.Trim(rest, "()[] -")
	}
	return rel, summary
}

// offlineStats turns sentences that state a figure into counter scenes.
func offlineStats(sentences []line) []any {
	var out []any
	seen := map[string]bool{}
	for _, s := range sentences {
		if len(out) >= 4 {
			break
		}
		fig := strings.TrimSpace(reFigure.FindString(s.text))
		// Skip years and lone small numbers, which are rarely the point.
		if fig == "" || seen[fig] || (len(fig) == 4 && strings.HasPrefix(fig, "20")) || (len(fig) == 1 && !strings.ContainsAny(fig, "%$")) {
			continue
		}
		seen[fig] = true
		h := s.heading
		if h == "" || words(h) > 7 {
			h, _ = shortHeadline(s.text)
		}
		out = append(out, map[string]any{"layout": "stat", "headline": h, "stat": map[string]any{"value": fig, "label": strings.TrimRight(s.text, ".")}})
	}
	return out
}

// offlineQuotes lifts quoted sentences, with the speaker when one follows.
func offlineQuotes(corpus string) []any {
	var out []any
	for _, m := range reQuoted.FindAllStringSubmatch(corpus, -1) {
		if len(out) >= 3 {
			break
		}
		q := strings.TrimSpace(m[1])
		if words(q) < 3 || hasEmoji(q) {
			continue
		}
		quote := map[string]any{"text": q}
		if a := strings.TrimSpace(m[2]); a != "" && words(a) <= 8 {
			quote["author"] = strings.TrimRight(a, ".")
		}
		out = append(out, map[string]any{"layout": "quote", "headline": "In their words", "quote": quote})
	}
	return out
}

// offlineSteps uses the first numbered list as the steps of a how-to.
func offlineSteps(bullets []line) map[string]any {
	var steps []any
	heading := ""
	for _, b := range bullets {
		if !b.ordered {
			if len(steps) > 0 {
				break
			}
			continue
		}
		if len(steps) > 0 && b.heading != heading {
			break
		}
		heading = b.heading
		if len(steps) < 6 {
			steps = append(steps, b.text)
		}
	}
	if len(steps) < 2 {
		return nil
	}
	if heading == "" || words(heading) > 8 {
		heading = "How it works"
	}
	return map[string]any{"layout": "steps", "headline": heading, "bullets": steps}
}

var reFence = regexp.MustCompile("(?s)```([A-Za-z0-9_+-]*)[^\n]*\n(.*?)```")

// offlineDemo turns fenced code blocks into terminal and code scenes: shell
// blocks become typed terminal sessions, anything else a code walkthrough.
func offlineDemo(corpus string) []any {
	var out []any
	for _, m := range reFence.FindAllStringSubmatchIndex(corpus, -1) {
		if len(out) >= 4 {
			break
		}
		lang := strings.ToLower(corpus[m[2]:m[3]])
		body := strings.TrimRight(corpus[m[4]:m[5]], "\n ")
		if strings.TrimSpace(body) == "" {
			continue
		}
		h := headingBefore(corpus, m[0])
		if h == "" || words(h) > 8 {
			h = ""
		}
		shell := lang == "bash" || lang == "sh" || lang == "shell" || lang == "console" || lang == "zsh" || lang == "powershell" || lang == "cmd"
		if !shell && lang == "" && strings.HasPrefix(strings.TrimSpace(body), "$ ") {
			shell = true
		}
		if shell {
			var tl []any
			for _, l := range strings.Split(body, "\n") {
				l = strings.TrimRight(l, " ")
				if strings.TrimSpace(l) == "" || strings.HasPrefix(strings.TrimSpace(l), "#") {
					continue
				}
				if strings.HasPrefix(l, "$ ") || lang != "console" {
					tl = append(tl, map[string]any{"cmd": strings.TrimPrefix(l, "$ ")})
				} else if len(tl) > 0 {
					last := tl[len(tl)-1].(map[string]any)
					if o, ok := last["out"].(string); ok {
						last["out"] = o + "\n" + l
					} else {
						last["out"] = l
					}
				}
				if len(tl) >= 8 {
					break
				}
			}
			if len(tl) > 0 {
				if h == "" {
					h = "Get started"
				}
				out = append(out, map[string]any{"layout": "terminal", "headline": h, "terminal": map[string]any{"lines": tl}})
			}
			continue
		}
		if h == "" {
			h = "In your code"
		}
		code := map[string]any{"code": body}
		if lang != "" {
			code["language"] = lang
		}
		out = append(out, map[string]any{"layout": "code", "headline": h, "code": code})
	}
	return out
}

// headingBefore returns the last markdown heading above byte offset at.
func headingBefore(corpus string, at int) string {
	h := ""
	for _, l := range strings.Split(corpus[:at], "\n") {
		if hm := reHeading.FindStringSubmatch(strings.TrimSpace(l)); hm != nil {
			h = clean(hm[2])
		}
	}
	// The corpus labels each source with "### <file>"; a file name is not a headline.
	if strings.Contains(h, ".") && !strings.Contains(h, " ") {
		return ""
	}
	return h
}
