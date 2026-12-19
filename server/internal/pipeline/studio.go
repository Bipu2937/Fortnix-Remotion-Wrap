package pipeline

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/planner"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// The pre-production and QC steps a studio runs around the render:
// storyboard (one frame per part, like style frames and an animatic), a
// visual check of those frames by Claude, a fix loop that re-plans from the
// problems found, and a voice-over with word timings for captions.

// ---------------------------------------------------------------------------
// Storyboard

func (r *Runner) Storyboard(id string) error {
	v, err := r.st.Video(id)
	if err != nil {
		return err
	}
	if len(v.Plan) == 0 || v.Status == store.StatusPlanning {
		return errors.New("wait for the plan first")
	}
	if v.Storyboard != nil && v.Storyboard.Status == "rendering" {
		return errors.New("a storyboard is already being made")
	}
	_, err = r.st.UpdateVideo(id, func(v *store.Video) error {
		v.Storyboard = &store.Storyboard{Status: "rendering", Shots: []store.StoryboardShot{}, At: time.Now().UTC()}
		v.VisualCheck = nil
		return nil
	})
	if err != nil {
		return err
	}
	go r.runStoryboard(id)
	return nil
}

func (r *Runner) runStoryboard(id string) {
	v, err := r.st.Video(id)
	if err != nil {
		return
	}
	fail := func(err error) {
		r.st.LogVideo(id, "storyboard failed: %v", err)
		_, _ = r.st.UpdateVideo(id, func(v *store.Video) error {
			v.Storyboard.Status, v.Storyboard.Error = "failed", err.Error()
			return nil
		})
	}
	planPath, err := r.writePlan(v)
	if err != nil {
		fail(err)
		return
	}
	dir := filepath.Join(r.st.VideoDir(id), "storyboard")
	_ = os.RemoveAll(dir)
	args := append(r.renderArgs(v, planPath), "--storyboard", dir, "--scale", "0.5")
	ctx, cancel := context.WithTimeout(r.baseCtx(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.cfg.NodeBin, args...)
	cmd.Dir = r.cfg.RendererDir
	ownGroup(cmd)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	r.st.LogVideo(id, "making the storyboard")
	runErr := cmd.Run()
	for _, line := range strings.Split(out.String(), "\n") {
		var ev struct{ Event, Message string }
		if json.Unmarshal([]byte(line), &ev) == nil && ev.Event == "error" {
			fail(errors.New(ev.Message))
			return
		}
	}
	if runErr != nil {
		fail(fmt.Errorf("%v %s", runErr, strings.TrimSpace(errb.String())))
		return
	}
	var sb struct {
		Shots []store.StoryboardShot `json:"shots"`
	}
	b, err := os.ReadFile(filepath.Join(dir, "storyboard.json"))
	if err == nil {
		err = json.Unmarshal(b, &sb)
	}
	if err != nil {
		fail(err)
		return
	}
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error {
		v.Storyboard = &store.Storyboard{Status: "ready", Shots: sb.Shots, At: time.Now().UTC()}
		return nil
	})
	r.st.LogVideo(id, "storyboard ready: %d frames", len(sb.Shots))
	r.runVisualCheck(id)
}

// ---------------------------------------------------------------------------
// Visual check: Claude looks at the storyboard frames.

func (r *Runner) vision() planner.Vision {
	s := r.Settings()
	if s.Backend == "anthropic" && s.AnthropicAPIKey != "" {
		return &planner.Anthropic{APIKey: s.AnthropicAPIKey, Model: s.Model}
	}
	return nil
}

func (r *Runner) runVisualCheck(id string) {
	v, err := r.st.Video(id)
	if err != nil || v.Storyboard == nil || v.Storyboard.Status != "ready" {
		return
	}
	set := func(vc *store.VisualCheck) {
		vc.At = time.Now().UTC()
		if vc.Issues == nil {
			vc.Issues = []store.VisualIssue{}
		}
		_, _ = r.st.UpdateVideo(id, func(v *store.Video) error { v.VisualCheck = vc; return nil })
	}
	vis := r.vision()
	if vis == nil {
		set(&store.VisualCheck{OK: true, Skipped: true, Note: "The visual check needs Claude with an API key (Settings). Look over the storyboard yourself."})
		return
	}
	dir := filepath.Join(r.st.VideoDir(id), "storyboard")
	var labels []string
	var imgs [][]byte
	for _, s := range v.Storyboard.Shots {
		b, err := os.ReadFile(filepath.Join(dir, filepath.Base(s.File)))
		if err != nil {
			continue
		}
		labels = append(labels, s.Label)
		imgs = append(imgs, b)
	}
	format := v.Format
	if format == "" {
		format = "default for " + v.Kind
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	r.st.LogVideo(id, "Claude is checking the storyboard frames")
	vc, err := planner.VisualCheck(ctx, vis, labels, imgs, format)
	if err != nil {
		set(&store.VisualCheck{OK: false, Note: "The visual check could not run: " + err.Error()})
		return
	}
	set(vc)
	r.st.LogVideo(id, "visual check: %d problem(s)", len(vc.Issues))
}

// Fix re-plans the video from the visual check's problems, keeping the facts.
func (r *Runner) Fix(ctx context.Context, id string) error {
	v, err := r.st.Video(id)
	if err != nil {
		return err
	}
	if v.VisualCheck == nil || len(v.VisualCheck.Issues) == 0 {
		return errors.New("there are no visual problems to fix")
	}
	llm := r.llm()
	if llm == nil {
		return errors.New("fixing needs Claude (an API key or Claude Code) in Settings")
	}
	if v.Status == store.StatusQueued || v.Status == store.StatusRendering || v.Status == store.StatusPlanning {
		return errors.New("video is busy")
	}
	req, err := r.request(v)
	if err != nil {
		return err
	}
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error { v.Status = store.StatusPlanning; return nil })
	go func() {
		r.st.LogVideo(id, "re-planning to fix %d visual problem(s)", len(v.VisualCheck.Issues))
		feedback := planner.FixPrompt(v.VisualCheck, string(v.Plan))
		cctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		props, err := planner.PlanWithLLM(cctx, llm, req, feedback)
		if err != nil {
			r.fail(id, err)
			return
		}
		rep, err := r.Guard(props, req.Corpus, v.ProjectID, v.Kind)
		if err != nil {
			r.fail(id, err)
			return
		}
		r.store(cctx, id, props, rep, llm.Name()+" (visual fix)", req.Corpus, false)
		_, _ = r.st.UpdateVideo(id, func(v *store.Video) error { v.Storyboard, v.VisualCheck = nil, nil; return nil })
	}()
	return nil
}

// ---------------------------------------------------------------------------
// Voice-over: ElevenLabs text to speech with character timings, turned into
// word timings for captions. Uses the owner's own ElevenLabs key.

var ElevenLabsAPI = "https://api.elevenlabs.io"

type word struct {
	W     string  `json:"w"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// wordsFromAlignment groups character timings into words.
func wordsFromAlignment(chars []string, starts, ends []float64) []word {
	var out []word
	var cur strings.Builder
	var st, en float64
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, word{W: cur.String(), Start: st, End: en})
			cur.Reset()
		}
	}
	for i, c := range chars {
		if i >= len(starts) || i >= len(ends) {
			break
		}
		r := []rune(c)
		if len(r) == 0 || unicode.IsSpace(r[0]) {
			flush()
			continue
		}
		if cur.Len() == 0 {
			st = starts[i]
		}
		cur.WriteString(c)
		en = ends[i]
	}
	flush()
	return out
}

// KokoroReady says whether Kokoro (voice/ with its packages installed) is on this machine.
func (r *Runner) KokoroReady() bool {
	if r.cfg.VoiceDir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(r.cfg.VoiceDir, "node_modules", "kokoro-js", "package.json"))
	return err == nil
}

// VoiceEngine is who will speak a voice-over: "elevenlabs", "kokoro", or "" when neither is set up.
func (r *Runner) VoiceEngine() string {
	s := r.Settings()
	switch s.VoiceEngine {
	case "kokoro":
		return "kokoro"
	case "elevenlabs":
		return "elevenlabs"
	}
	if s.ElevenLabsAPIKey != "" {
		return "elevenlabs"
	}
	if r.KokoroReady() {
		return "kokoro"
	}
	return ""
}

func (r *Runner) VoiceOver(id string) error {
	s := r.Settings()
	engine := r.VoiceEngine()
	switch {
	case engine == "":
		return errors.New("no voice is set up: install Kokoro (free, runs on this machine: make voice, or termux/setup.sh --voice) or add an ElevenLabs key in Settings")
	case engine == "elevenlabs" && s.ElevenLabsAPIKey == "":
		return errors.New("add your ElevenLabs API key in Settings, or switch the voice to Kokoro")
	case engine == "kokoro" && !r.KokoroReady():
		return errors.New("Kokoro is not installed on this machine: run make voice (or termux/setup.sh --voice)")
	}
	v, err := r.st.Video(id)
	if err != nil {
		return err
	}
	if v.Status == store.StatusQueued || v.Status == store.StatusRendering || v.Status == store.StatusPlanning {
		return errors.New("video is busy")
	}
	var props map[string]any
	if err := json.Unmarshal(v.Plan, &props); err != nil {
		return errors.New("this video has no plan yet")
	}
	n := 0
	if scs, ok := props["scenes"].([]any); ok {
		for _, x := range scs {
			if sc, _ := x.(map[string]any); sc != nil && strings.TrimSpace(strOf(sc["voiceover"])) != "" {
				n++
			}
		}
	}
	if n == 0 {
		return errors.New("no scene has voice-over text; add it in the script first")
	}
	voiceName := s.VoiceID
	if engine == "kokoro" {
		voiceName = kokoroVoice(s)
	}
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error {
		v.VoiceOver = &store.VoiceOver{Status: "generating", Voice: voiceName, Engine: engine, Scenes: n, At: time.Now().UTC()}
		return nil
	})
	if engine == "kokoro" {
		go r.runKokoro(id, props, s)
	} else {
		go r.runVoiceOver(id, props, s)
	}
	return nil
}

func kokoroVoice(s store.Settings) string {
	if s.KokoroVoice != "" {
		return s.KokoroVoice
	}
	return "af_heart"
}

// runKokoro speaks every scene's voice-over with Kokoro on this machine. Kokoro gives no word
// timings, so captions spread each line over its audio by word length, pausing at punctuation.
func (r *Runner) runKokoro(id string, props map[string]any, s store.Settings) {
	fail := func(err error) {
		r.st.LogVideo(id, "voice-over failed: %v", err)
		_, _ = r.st.UpdateVideo(id, func(v *store.Video) error { v.VoiceOver.Status, v.VoiceOver.Error = "failed", err.Error(); return nil })
	}
	scs, _ := props["scenes"].([]any)
	type job struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	var jobs []job
	texts := map[string]string{}
	for i, x := range scs {
		sc, _ := x.(map[string]any)
		text := strings.TrimSpace(strOf(sc["voiceover"]))
		if sc == nil || text == "" {
			continue
		}
		jid := fmt.Sprintf("vo-%02d", i+1)
		jobs = append(jobs, job{ID: jid, Text: text})
		texts[jid] = text
	}
	dir := r.st.VideoDir(id)
	jobsFile := filepath.Join(dir, "voice-jobs.json")
	raw, _ := json.Marshal(jobs)
	if err := os.WriteFile(jobsFile, raw, 0o644); err != nil {
		fail(err)
		return
	}
	defer os.Remove(jobsFile)
	args := []string{filepath.Join(r.cfg.VoiceDir, "kokoro.mjs"), "--jobs", jobsFile, "--outdir", dir, "--voice", kokoroVoice(s)}
	if s.KokoroSpeed > 0 {
		args = append(args, "--speed", strconv.FormatFloat(s.KokoroSpeed, 'f', 2, 64))
	}
	ctx, cancel := context.WithTimeout(r.baseCtx(), 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.cfg.NodeBin, args...)
	cmd.Dir = r.cfg.VoiceDir
	ownGroup(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	seconds := map[string]float64{}
	var failMsg string
	for _, line := range strings.Split(string(out), "\n") {
		var ev struct {
			Event   string  `json:"event"`
			ID      string  `json:"id"`
			Seconds float64 `json:"seconds"`
			Message string  `json:"message"`
		}
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		switch ev.Event {
		case "loading":
			r.st.LogVideo(id, "loading Kokoro (the first time downloads the model, about 90 MB)")
		case "done":
			seconds[ev.ID] = ev.Seconds
		case "error":
			failMsg = ev.Message
		}
	}
	if failMsg == "" && err != nil {
		failMsg = strings.TrimSpace(truncate(stderr.String(), 600))
		if failMsg == "" {
			failMsg = err.Error()
		}
	}
	if failMsg != "" {
		fail(errors.New(failMsg))
		return
	}
	for i, x := range scs {
		sc, _ := x.(map[string]any)
		jid := fmt.Sprintf("vo-%02d", i+1)
		dur, ok := seconds[jid]
		if sc == nil || !ok {
			continue
		}
		sc["narration"] = map[string]any{"audio": "video:" + jid + ".wav", "words": spreadWords(texts[jid], dur), "duration": dur}
	}
	raw, _ = json.Marshal(props)
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error {
		v.Plan = raw
		v.VoiceOver.Status, v.VoiceOver.Error, v.VoiceOver.At = "ready", "", time.Now().UTC()
		v.Storyboard, v.VisualCheck = nil, nil
		return nil
	})
	r.st.LogVideo(id, "voice-over ready (Kokoro, %s)", kokoroVoice(s))
}

// spreadWords estimates word timings over an audio clip of the given length: each word gets
// time in proportion to its letters, and a comma or full stop adds a short pause after it.
func spreadWords(text string, seconds float64) []word {
	fields := strings.Fields(text)
	if len(fields) == 0 || seconds <= 0 {
		return nil
	}
	weights := make([]float64, len(fields))
	total := 0.0
	for i, f := range fields {
		w := float64(len([]rune(f))) + 1
		if strings.ContainsAny(f[len(f)-1:], ",;:") {
			w += 3
		} else if strings.ContainsAny(f[len(f)-1:], ".!?") {
			w += 5
		}
		weights[i] = w
		total += w
	}
	// Kokoro leaves a little silence at each end.
	lead, tail := 0.05*seconds, 0.04*seconds
	span := seconds - lead - tail
	out := make([]word, len(fields))
	at := lead
	for i, f := range fields {
		d := span * weights[i] / total
		out[i] = word{W: f, Start: round2(at), End: round2(at + d*0.85)}
		at += d
	}
	return out
}

func round2(x float64) float64 { return float64(int(x*100+0.5)) / 100 }

func strOf(v any) string { x, _ := v.(string); return x }

func (r *Runner) runVoiceOver(id string, props map[string]any, s store.Settings) {
	fail := func(err error) {
		r.st.LogVideo(id, "voice-over failed: %v", err)
		_, _ = r.st.UpdateVideo(id, func(v *store.Video) error { v.VoiceOver.Status, v.VoiceOver.Error = "failed", err.Error(); return nil })
	}
	voice := s.VoiceID
	if voice == "" {
		voice = "21m00Tcm4TlvDq8EAMDB" // ElevenLabs' default "Rachel" voice
	}
	model := s.TTSModel
	if model == "" {
		model = "eleven_multilingual_v2"
	}
	scs, _ := props["scenes"].([]any)
	client := &http.Client{Timeout: 2 * time.Minute}
	for i, x := range scs {
		sc, _ := x.(map[string]any)
		text := strings.TrimSpace(strOf(sc["voiceover"]))
		if sc == nil || text == "" {
			continue
		}
		body, _ := json.Marshal(map[string]any{"text": text, "model_id": model})
		req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/v1/text-to-speech/%s/with-timestamps?output_format=mp3_44100_128", ElevenLabsAPI, voice), bytes.NewReader(body))
		req.Header.Set("xi-api-key", s.ElevenLabsAPIKey)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			fail(err)
			return
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 50<<20))
		res.Body.Close()
		if res.StatusCode != 200 {
			fail(fmt.Errorf("ElevenLabs answered HTTP %d: %s", res.StatusCode, truncate(string(raw), 300)))
			return
		}
		var out struct {
			Audio     string `json:"audio_base64"`
			Alignment struct {
				Chars  []string  `json:"characters"`
				Starts []float64 `json:"character_start_times_seconds"`
				Ends   []float64 `json:"character_end_times_seconds"`
			} `json:"alignment"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			fail(err)
			return
		}
		audio, err := base64.StdEncoding.DecodeString(out.Audio)
		if err != nil || len(audio) == 0 {
			fail(errors.New("ElevenLabs returned no audio"))
			return
		}
		name := fmt.Sprintf("vo-%02d.mp3", i+1)
		if err := os.WriteFile(filepath.Join(r.st.VideoDir(id), name), audio, 0o644); err != nil {
			fail(err)
			return
		}
		words := wordsFromAlignment(out.Alignment.Chars, out.Alignment.Starts, out.Alignment.Ends)
		dur := 0.0
		if len(words) > 0 {
			dur = words[len(words)-1].End
		}
		sc["narration"] = map[string]any{"audio": "video:" + name, "words": words, "duration": dur}
	}
	raw, _ := json.Marshal(props)
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error {
		v.Plan = raw
		v.VoiceOver.Status, v.VoiceOver.Error, v.VoiceOver.At = "ready", "", time.Now().UTC()
		// Timings changed, so an older storyboard no longer matches.
		v.Storyboard, v.VisualCheck = nil, nil
		return nil
	})
	r.st.LogVideo(id, "voice-over ready")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
