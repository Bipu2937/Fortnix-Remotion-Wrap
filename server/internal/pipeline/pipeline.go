// Package pipeline runs the two kinds of background work: planning (planner,
// then the Rust guardrail, then the second AI check) and rendering (the
// Remotion renderer, one at a time).
//
//	source text -> plan -> guardrail -> second check -> approval -> render
//
// A stage fails closed: a plan that does not pass cannot be approved, and an
// unapproved plan cannot be rendered.
package pipeline

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/engine"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/hooks"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/planner"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/publish"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

type Config struct {
	FnxBin      string // path to the Rust `fnx` binary
	RendererDir string // path to renderer/
	VoiceDir    string // path to voice/ (Kokoro text to speech)
	NodeBin     string
	Browser     string // optional Chrome Headless Shell path
	// Env fallbacks for settings.
	EnvAPIKey  string
	EnvBackend string
	EnvModel   string
	EnvPublic  string
}

type Runner struct {
	cfg    Config
	st     *store.Store
	render chan string
	plan   chan string
	Hooks  *hooks.Dispatcher
	Poster *publish.Poster
	// base ends when the server shuts down, so jobs started outside the queues stop too.
	base context.Context
}

func New(cfg Config, st *store.Store) *Runner {
	return &Runner{cfg: cfg, st: st, render: make(chan string, 256), plan: make(chan string, 256), Hooks: hooks.New(st), Poster: publish.New(st)}
}

// baseCtx is the server's lifetime, or Background before Start (tests).
func (r *Runner) baseCtx() context.Context {
	if r.base != nil {
		return r.base
	}
	return context.Background()
}

// Summary is the video as events and the automation API describe it.
func (r *Runner) Summary(v *store.Video) map[string]any {
	out := map[string]any{
		"id": v.ID, "projectId": v.ProjectID, "kind": v.Kind, "format": v.Format, "title": v.Title, "status": v.Status,
		"origin": v.Origin, "error": v.Error, "duration": v.Duration, "posts": v.Posts, "createdAt": v.CreatedAt,
	}
	if v.HasFile {
		out["downloadPath"] = "/api/videos/" + v.ID + "/file?download=1"
		if u := r.PublicVideoURL(v.ID); u != "" {
			out["publicUrl"] = u
		}
	}
	return out
}

func (r *Runner) emit(typ, id string, extra map[string]any) {
	v, err := r.st.Video(id)
	if err != nil {
		return
	}
	data := map[string]any{"video": r.Summary(v)}
	for k, x := range extra {
		data[k] = x
	}
	r.Hooks.Emit(typ, data, v.CallbackURL)
}

// PublicVideoURL is a signed link that works for 48 hours, or "" when the
// server has no public address.
func (r *Runner) PublicVideoURL(id string) string {
	base := strings.TrimRight(r.Settings().PublicURL, "/")
	if base == "" {
		return ""
	}
	exp := time.Now().Add(48 * time.Hour).Unix()
	return fmt.Sprintf("%s/media/%s.mp4?exp=%d&sig=%s", base, id, exp, r.st.SignURL(id, exp))
}

// Start launches the workers: two planners, one renderer (renders are heavy).
func (r *Runner) Start(ctx context.Context) {
	r.base = ctx
	r.StartAutomations(ctx)
	for i := 0; i < 2; i++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case id := <-r.plan:
					r.runPlan(ctx, id)
				}
			}
		}()
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case id := <-r.render:
				r.runRender(ctx, id)
			}
		}
	}()
}

// Settings merges stored settings with environment fallbacks.
func (r *Runner) Settings() store.Settings {
	s := r.st.Settings()
	if s.AnthropicAPIKey == "" {
		s.AnthropicAPIKey = r.cfg.EnvAPIKey
	}
	if s.Backend == "" {
		s.Backend = r.cfg.EnvBackend
	}
	if s.Backend == "" {
		if s.AnthropicAPIKey != "" {
			s.Backend = "anthropic"
		} else {
			s.Backend = "offline"
		}
	}
	if s.Model == "" {
		s.Model = r.cfg.EnvModel
	}
	if s.Model == "" {
		s.Model = "claude-opus-5-5"
	}
	if s.PublicURL == "" {
		s.PublicURL = strings.TrimRight(r.cfg.EnvPublic, "/")
	}
	if s.ElevenLabsAPIKey == "" {
		s.ElevenLabsAPIKey = strings.TrimSpace(os.Getenv("ELEVENLABS_API_KEY"))
	}
	return s
}

func (r *Runner) llm() planner.LLM {
	s := r.Settings()
	switch s.Backend {
	case "anthropic":
		return &planner.Anthropic{APIKey: s.AnthropicAPIKey, Model: s.Model}
	case "claude-cli":
		return &planner.ClaudeCLI{Path: s.ClaudePath}
	}
	return nil
}

func (r *Runner) EnqueuePlan(id string) { r.plan <- id }

func (r *Runner) EnqueueRender(id string) error {
	if _, err := r.st.UpdateVideo(id, func(v *store.Video) error {
		if v.Status != store.StatusApproved && v.Status != store.StatusRendered && v.Status != store.StatusRenderFailed {
			return fmt.Errorf("video is %s; only approved videos can be rendered", v.Status)
		}
		v.Status, v.Progress, v.Error = store.StatusQueued, 0, ""
		return nil
	}); err != nil {
		return err
	}
	r.render <- id
	return nil
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

func (r *Runner) request(v *store.Video) (planner.Request, error) {
	p, err := r.st.Project(v.ProjectID)
	if err != nil {
		return planner.Request{}, err
	}
	corpus, err := r.st.Corpus(p.ID)
	if err != nil {
		return planner.Request{}, err
	}
	return planner.Request{
		Kind: v.Kind, Brief: v.Brief, ProjectName: p.Name, Brand: p.Brand,
		Corpus: corpus, Assets: p.Assets, Disclosure: r.Settings().Disclosure,
		Format: v.Format, Style: v.Style,
	}, nil
}

func (r *Runner) runPlan(ctx context.Context, id string) {
	v, err := r.st.Video(id)
	if err != nil {
		return
	}
	req, err := r.request(v)
	if err != nil {
		r.fail(id, err)
		return
	}
	// The offline engine looks at the media first: it decides what the owner left open
	// (the kind when "auto", size, style, brand colours) for every planner, and builds the
	// whole video itself when no AI is set.
	media := engine.Analyse(r.st.AssetDir(v.ProjectID), req.Assets)
	if !r.hasOwnText(v.ProjectID) {
		if len(media) == 0 {
			r.fail(id, errors.New("add your website, some text, or your screenshots, clips, logo or music first"))
			return
		}
		if err := r.namesSource(v.ProjectID, req.ProjectName, media); err != nil {
			r.fail(id, err)
			return
		}
		if req, err = r.request(v); err != nil {
			r.fail(id, err)
			return
		}
	}
	d := engine.Decide(req, media)
	req = engine.Apply(req, d)
	r.applyDecision(id, v, d)
	llm := r.llm()
	var props map[string]any
	var report *GuardReport
	plannerName := "offline"
	if llm != nil {
		plannerName = llm.Name()
		feedback := ""
		for attempt := 1; attempt <= 3; attempt++ {
			r.st.LogVideo(id, "planning with %s (attempt %d)", llm.Name(), attempt)
			p, err := planner.PlanWithLLM(ctx, llm, req, feedback)
			if err != nil {
				r.st.LogVideo(id, "planner error: %v", err)
				feedback = ""
				continue
			}
			rep, err := r.Guard(p, req.Corpus, v.ProjectID, req.Kind)
			if err != nil {
				r.fail(id, err)
				return
			}
			props, report = p, rep
			if rep.OK {
				break
			}
			r.st.LogVideo(id, "guardrail found %d problem(s)", rep.Errors)
			feedback = rep.Summary()
		}
		if report == nil || !report.OK {
			r.st.LogVideo(id, "falling back to the offline planner (copy lifted from your source text)")
			plannerName = llm.Name() + " -> offline"
			props = nil
		}
	}
	if props == nil {
		r.st.LogVideo(id, "planning offline with the engine")
		var notes []string
		props, notes = engine.Plan(req, media)
		if plannerName == "offline" {
			plannerName = "offline engine"
		}
		_, _ = r.st.UpdateVideo(id, func(v *store.Video) error { v.Decisions = append(v.Decisions, notes...); return nil })
		report, err = r.Guard(props, req.Corpus, v.ProjectID, req.Kind)
		if err != nil {
			r.fail(id, err)
			return
		}
	}
	r.store(ctx, id, props, report, plannerName, req.Corpus, true)
}

// hasOwnText reports whether the owner gave any text (not just the engine's file-name source).
func (r *Runner) hasOwnText(projectID string) bool {
	p, err := r.st.Project(projectID)
	if err != nil {
		return false
	}
	for _, s := range p.Sources {
		if s.Kind != "auto" {
			return true
		}
	}
	return false
}

// namesSource replaces the engine's source text: the product name and the captions taken
// from file names, so a media-only project has text for the guardrail to check against.
func (r *Runner) namesSource(projectID, product string, media []engine.Media) error {
	p, err := r.st.Project(projectID)
	if err != nil {
		return err
	}
	for _, s := range p.Sources {
		if s.Kind == "auto" {
			_ = r.st.DeleteSource(projectID, s.ID)
		}
	}
	_, err = r.st.AddSource(projectID, "Your file names", "auto", "", engine.NamesSource(product, media))
	return err
}

// applyDecision records what the engine chose on the video (and the brand on the product,
// when it was still the default), so the owner sees it and can change it.
func (r *Runner) applyDecision(id string, v *store.Video, d engine.Decision) {
	if d.Brand != nil {
		_, _ = r.st.UpdateProject(v.ProjectID, func(p *store.Project) error { p.Brand = *d.Brand; return nil })
	}
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error {
		v.Kind = d.Kind
		if v.Format == "" && d.Format != "" {
			v.Format = d.Format
		}
		if d.Style != nil {
			v.Style = d.Style
		}
		v.Decisions = append([]string{}, d.Notes...)
		return nil
	})
	for _, n := range d.Notes {
		r.st.LogVideo(id, "%s", n)
	}
}

// Replan stores an edited plan and re-runs both checks.
func (r *Runner) Replan(ctx context.Context, id string, props map[string]any) (*store.Video, error) {
	v, err := r.st.Video(id)
	if err != nil {
		return nil, err
	}
	if v.Status == store.StatusQueued || v.Status == store.StatusRendering || v.Status == store.StatusPlanning {
		return nil, fmt.Errorf("video is %s; wait for it to finish", v.Status)
	}
	req, err := r.request(v)
	if err != nil {
		return nil, err
	}
	// The owner may edit copy, not the brand or file references.
	props = planner.Normalise(props, req)
	rep, err := r.Guard(props, req.Corpus, v.ProjectID, v.Kind)
	if err != nil {
		return nil, err
	}
	r.store(ctx, id, props, rep, v.Planner+" + edited", req.Corpus, false)
	return r.st.Video(id)
}

func (r *Runner) store(ctx context.Context, id string, props map[string]any, rep *GuardReport, plannerName, corpus string, fromPlanner bool) {
	raw, _ := json.Marshal(props)
	var generic map[string]any
	_ = json.Unmarshal(raw, &generic)
	var ai *store.AICheck
	if rep.OK {
		if llm := r.llm(); llm != nil {
			res, err := planner.Verify(ctx, llm, corpus, planner.Lines(generic))
			if err != nil {
				ai = &store.AICheck{OK: false, Issues: []string{}, Note: "second check could not run: " + err.Error()}
			} else {
				ai = res
			}
		} else {
			ai = &store.AICheck{OK: true, Skipped: true, Issues: []string{}, Note: "no AI backend set; only the code check ran"}
		}
	}
	guardRaw, _ := json.Marshal(rep)
	title, _ := generic["title"].(string)
	autopilot := r.Settings().Autopilot
	if cur, err := r.st.Video(id); err == nil && cur.AutoApprove {
		autopilot = true
	}
	v, err := r.st.UpdateVideo(id, func(v *store.Video) error {
		v.Plan, v.Guard, v.AICheck = raw, guardRaw, ai
		v.Title, v.Planner, v.CorpusHash = title, plannerName, hash(corpus)
		v.Error, v.Progress = "", 0
		switch {
		case !rep.OK:
			v.Status = store.StatusBlocked
		case ai != nil && !ai.OK:
			v.Status = store.StatusBlocked
		default:
			v.Status = store.StatusPlanned
		}
		if v.Status == store.StatusPlanned && autopilot && fromPlanner {
			v.Status = store.StatusApproved
		}
		return nil
	})
	if err != nil {
		log.Printf("saving plan %s: %v", id, err)
		return
	}
	r.st.LogVideo(id, "plan ready: %s", v.Status)
	switch v.Status {
	case store.StatusBlocked:
		r.emit("video.blocked", id, map[string]any{"guard": json.RawMessage(guardRaw), "aiCheck": ai})
	default:
		r.emit("video.planned", id, nil)
	}
	if v.Status == store.StatusApproved && autopilot && fromPlanner {
		r.st.LogVideo(id, "autopilot is on: rendering without waiting for approval")
		r.emit("video.approved", id, nil)
		_ = r.EnqueueRender(id)
	}
}

func (r *Runner) fail(id string, err error) {
	r.st.LogVideo(id, "error: %v", err)
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error {
		v.Status, v.Error = store.StatusFailed, err.Error()
		return nil
	})
	r.emit("video.failed", id, nil)
}

// Approve marks a plan ready to render, only if both checks passed.
func (r *Runner) Approve(id string) (*store.Video, error) {
	p, err := r.st.Video(id)
	if err != nil {
		return nil, err
	}
	corpus, _ := r.st.Corpus(p.ProjectID)
	v, err := r.st.UpdateVideo(id, func(v *store.Video) error {
		if v.Status != store.StatusPlanned {
			return fmt.Errorf("video is %s; only a plan that passed both checks can be approved", v.Status)
		}
		if v.CorpusHash != hash(corpus) {
			return errors.New("the source text changed since this plan was checked; save the plan again to re-check it")
		}
		v.Status = store.StatusApproved
		v.Log = append(v.Log, time.Now().UTC().Format("15:04:05")+" approved")
		return nil
	})
	if err == nil {
		r.emit("video.approved", id, nil)
	}
	return v, err
}

// ---------------------------------------------------------------------------
// Guardrail (Rust)
// ---------------------------------------------------------------------------

type GuardIssue struct {
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Path     string `json:"path"`
	Text     string `json:"text"`
	Detail   string `json:"detail"`
}

type GuardReport struct {
	OK             bool         `json:"ok"`
	CheckedStrings int          `json:"checked_strings"`
	Errors         int          `json:"errors"`
	Warnings       int          `json:"warnings"`
	Issues         []GuardIssue `json:"issues"`
}

func (g *GuardReport) Summary() string {
	var b strings.Builder
	for _, i := range g.Issues {
		if i.Severity == "error" {
			fmt.Fprintf(&b, "- %s: %s (in %q)\n", i.Path, i.Detail, i.Text)
		}
	}
	return b.String()
}

// Guard runs `fnx guard` on a plan. The check lives in Rust so the server, the
// terminal and Claude Code all use the same code.
func (r *Runner) Guard(props map[string]any, corpus, projectID, kind string) (*GuardReport, error) {
	return r.guard(map[string]any{"kind": kind, "props": props}, corpus, projectID)
}

// GuardCaption checks a social caption against the project's sources.
func (r *Runner) GuardCaption(caption, projectID string) (*GuardReport, error) {
	corpus, err := r.st.Corpus(projectID)
	if err != nil {
		return nil, err
	}
	return r.guard(map[string]any{"caption": caption}, corpus, projectID)
}

func (r *Runner) guard(doc map[string]any, corpus, projectID string) (*GuardReport, error) {
	dir, err := os.MkdirTemp("", "fnx-guard-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	plan, _ := json.Marshal(doc)
	p, err := r.st.Project(projectID)
	if err != nil {
		return nil, err
	}
	rules, _ := json.Marshal(p.Rules)
	files := map[string][]byte{"plan.json": plan, "corpus.txt": []byte(corpus), "rules.json": rules}
	for n, b := range files {
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o600); err != nil {
			return nil, err
		}
	}
	cmd := exec.Command(r.cfg.FnxBin, "guard", "--json", "--plan", filepath.Join(dir, "plan.json"), "--corpus", filepath.Join(dir, "corpus.txt"), "--rules", filepath.Join(dir, "rules.json"))
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	runErr := cmd.Run()
	var rep GuardReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		if runErr != nil {
			return nil, fmt.Errorf("guardrail (%s) did not run: %v %s", r.cfg.FnxBin, runErr, strings.TrimSpace(errb.String()))
		}
		return nil, fmt.Errorf("guardrail output unreadable: %v", err)
	}
	if rep.Issues == nil {
		rep.Issues = []GuardIssue{}
	}
	return &rep, nil
}

// ---------------------------------------------------------------------------
// Rendering (Node + Remotion)
// ---------------------------------------------------------------------------

func (r *Runner) runRender(ctx context.Context, id string) {
	v, err := r.st.Video(id)
	if err != nil || v.Status != store.StatusQueued {
		return
	}
	dir := r.st.VideoDir(id)
	planPath, err := r.writePlan(v)
	if err != nil {
		r.renderFail(id, err)
		return
	}
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error { v.Status = store.StatusRendering; return nil })
	r.st.LogVideo(id, "rendering %s", v.Kind)
	ext := store.OutputExt(v.Output)
	tmpOut := filepath.Join(dir, "video.partial"+ext)
	output := v.Output
	if output == "" {
		output = "mp4"
	}
	args := append(r.renderArgs(v, planPath), "--out", tmpOut, "--thumb", filepath.Join(dir, "thumb.jpg"), "--output", output)
	cctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(cctx, r.cfg.NodeBin, args...)
	cmd.Dir = r.cfg.RendererDir
	ownGroup(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		r.renderFail(id, err)
		return
	}
	started := time.Now()
	if err := cmd.Start(); err != nil {
		r.renderFail(id, fmt.Errorf("could not start node: %w", err))
		return
	}
	var failMsg string
	var seconds float64
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var ev struct {
			Event    string  `json:"event"`
			Progress float64 `json:"progress"`
			Message  string  `json:"message"`
			Seconds  float64 `json:"seconds"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		switch ev.Event {
		case "bundling":
			r.st.LogVideo(id, "bundling templates (first render only)")
		case "thumb":
			_, _ = r.st.UpdateVideo(id, func(v *store.Video) error { v.HasThumb = true; return nil })
		case "progress":
			_, _ = r.st.UpdateVideo(id, func(v *store.Video) error { v.Progress = ev.Progress; return nil })
		case "note":
			r.st.LogVideo(id, "%s", ev.Message)
		case "error":
			failMsg = ev.Message
		case "done":
			seconds = ev.Seconds
		}
	}
	waitErr := cmd.Wait()
	if failMsg == "" && waitErr != nil {
		failMsg = strings.TrimSpace(stderr.String())
		if failMsg == "" {
			failMsg = waitErr.Error()
		}
	}
	if failMsg != "" {
		if len(failMsg) > 1500 {
			failMsg = failMsg[:1500]
		}
		r.renderFail(id, errors.New(failMsg))
		return
	}
	// Remove earlier renders in other formats so the download is this one.
	for _, e := range []string{".mp4", ".webm", ".gif", ".mov"} {
		_ = os.Remove(filepath.Join(dir, "video"+e))
	}
	if err := os.Rename(tmpOut, filepath.Join(dir, "video"+ext)); err != nil {
		r.renderFail(id, err)
		return
	}
	now := time.Now().UTC()
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error {
		v.Status, v.Progress, v.HasFile, v.Duration, v.RenderedAt = store.StatusRendered, 1, true, seconds, &now
		return nil
	})
	r.st.LogVideo(id, "rendered %.1f s of video in %s", seconds, time.Since(started).Round(time.Second))
	r.emit("video.rendered", id, nil)
	r.autoPublish(id)
}

// writePlan saves the plan file the renderer reads.
func (r *Runner) writePlan(v *store.Video) (string, error) {
	planPath := filepath.Join(r.st.VideoDir(v.ID), "plan.json")
	plan, _ := json.Marshal(map[string]any{"kind": v.Kind, "props": json.RawMessage(v.Plan)})
	return planPath, os.WriteFile(planPath, plan, 0o644)
}

// renderArgs are the arguments every renderer call shares.
func (r *Runner) renderArgs(v *store.Video, planPath string) []string {
	args := []string{filepath.Join(r.cfg.RendererDir, "scripts", "render.mjs"), "--plan", planPath,
		"--assets", r.st.AssetDir(v.ProjectID), "--extra", r.st.VideoDir(v.ID)}
	if r.cfg.Browser != "" {
		args = append(args, "--browser", r.cfg.Browser)
	}
	return args
}

func (r *Runner) renderFail(id string, err error) {
	r.st.LogVideo(id, "render failed: %v", err)
	_, _ = r.st.UpdateVideo(id, func(v *store.Video) error {
		v.Status, v.Error = store.StatusRenderFailed, err.Error()
		return nil
	})
	r.emit("video.render_failed", id, nil)
}
