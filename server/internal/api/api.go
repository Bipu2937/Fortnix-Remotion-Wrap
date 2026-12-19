// Package api is the HTTP API used by the web app and the `fnx` CLI.
package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/ingest"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/pipeline"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/planner"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

const maxUpload = 200 << 20

type Server struct {
	st      *store.Store
	run     *pipeline.Runner
	token   string
	web     fs.FS
	version string

	mu     sync.Mutex
	states map[string]oauthState // OAuth sign-ins in progress
}

func New(st *store.Store, run *pipeline.Runner, token string, web fs.FS, version string) *Server {
	return &Server{st: st, run: run, token: token, web: web, version: version, states: map[string]oauthState{}}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func errCode(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "not found")
		return
	}
	fail(w, http.StatusBadRequest, err.Error())
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	if err := dec.Decode(v); err != nil {
		return errors.New("request body is not valid JSON")
	}
	return nil
}

// auth checks the optional admin token. File routes also accept ?token= so a
// <video> tag can load them.
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Routes that are public, or check their own signature or state.
		p := r.URL.Path
		if p == "/api/health" || strings.HasPrefix(p, "/api/oauth/") && strings.HasSuffix(p, "/callback") || strings.HasPrefix(p, "/api/v1/hooks/") {
			next.ServeHTTP(w, r)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if got == "" {
			got = r.Header.Get("X-Api-Key")
		}
		if got == "" && r.Method == http.MethodGet {
			got = r.URL.Query().Get("token")
		}
		// API keys always work. With no admin token set, the server is open
		// to anyone who can reach it (it listens on 127.0.0.1 by default).
		if got != "" && s.st.CheckAPIKey(got) {
			next.ServeHTTP(w, r)
			return
		}
		if s.token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1 {
			next.ServeHTTP(w, r)
			return
		}
		fail(w, http.StatusUnauthorized, "admin token or API key required")
	})
}

func (s *Server) Handler() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/health", s.health)
	api.HandleFunc("GET /api/settings", s.getSettings)
	api.HandleFunc("PUT /api/settings", s.putSettings)
	api.HandleFunc("GET /api/projects", s.listProjects)
	api.HandleFunc("POST /api/projects", s.createProject)
	api.HandleFunc("GET /api/projects/{id}", s.getProject)
	api.HandleFunc("PATCH /api/projects/{id}", s.patchProject)
	api.HandleFunc("DELETE /api/projects/{id}", s.deleteProject)
	api.HandleFunc("GET /api/projects/{id}/corpus", s.getCorpus)
	api.HandleFunc("POST /api/projects/{id}/sources", s.addSource)
	api.HandleFunc("GET /api/projects/{id}/sources/{sid}", s.getSource)
	api.HandleFunc("DELETE /api/projects/{id}/sources/{sid}", s.deleteSource)
	api.HandleFunc("POST /api/projects/{id}/assets", s.addAssets)
	api.HandleFunc("GET /api/projects/{id}/assets/{name}", s.getAsset)
	api.HandleFunc("DELETE /api/projects/{id}/assets/{name}", s.deleteAsset)
	api.HandleFunc("POST /api/projects/{id}/videos", s.createVideo)
	api.HandleFunc("GET /api/videos/{id}", s.getVideo)
	api.HandleFunc("PUT /api/videos/{id}/plan", s.putPlan)
	api.HandleFunc("PATCH /api/videos/{id}", s.patchVideo)
	api.HandleFunc("POST /api/videos/{id}/approve", s.approve)
	api.HandleFunc("POST /api/videos/{id}/render", s.render)
	api.HandleFunc("POST /api/videos/{id}/replan", s.replan)
	api.HandleFunc("DELETE /api/videos/{id}", s.deleteVideo)
	api.HandleFunc("GET /api/videos/{id}/file", s.videoFile)
	api.HandleFunc("GET /api/videos/{id}/thumb", s.videoThumb)
	api.HandleFunc("GET /api/videos/{id}/storyboard/{file}", s.storyboardFile)
	api.HandleFunc("POST /api/videos/{id}/storyboard", s.makeStoryboard)
	api.HandleFunc("POST /api/videos/{id}/fix", s.fixVideo)
	api.HandleFunc("POST /api/videos/{id}/voiceover", s.makeVoiceOver)
	api.HandleFunc("POST /api/videos/{id}/publish", s.publishVideo)
	api.HandleFunc("GET /api/videos/{id}/caption", s.defaultCaption)

	api.HandleFunc("GET /api/options", s.options)
	api.HandleFunc("GET /api/automations", s.listAutomations)
	api.HandleFunc("POST /api/automations", s.createAutomation)
	api.HandleFunc("GET /api/automations/{id}", s.getAutomation)
	api.HandleFunc("PATCH /api/automations/{id}", s.patchAutomation)
	api.HandleFunc("DELETE /api/automations/{id}", s.deleteAutomation)
	api.HandleFunc("POST /api/automations/{id}/run", s.runAutomation)
	api.HandleFunc("GET /api/guide/keys", s.keyGuide)
	api.HandleFunc("GET /api/integrations", s.getIntegrations)
	api.HandleFunc("PUT /api/integrations/apps", s.putApps)
	api.HandleFunc("POST /api/integrations/github-secret", s.rotateGitHubSecret)
	api.HandleFunc("POST /api/keys", s.createKey)
	api.HandleFunc("DELETE /api/keys/{id}", s.deleteKey)
	api.HandleFunc("POST /api/webhooks", s.createWebhook)
	api.HandleFunc("PATCH /api/webhooks/{id}", s.patchWebhook)
	api.HandleFunc("DELETE /api/webhooks/{id}", s.deleteWebhook)
	api.HandleFunc("POST /api/webhooks/{id}/test", s.testWebhook)
	api.HandleFunc("POST /api/accounts", s.createAccount)
	api.HandleFunc("PATCH /api/accounts/{id}", s.patchAccount)
	api.HandleFunc("DELETE /api/accounts/{id}", s.deleteAccount)
	api.HandleFunc("GET /api/oauth/{provider}/start", s.oauthStart)
	api.HandleFunc("GET /api/oauth/{provider}/callback", s.oauthCallback)

	// Automation API (stable, versioned).
	api.HandleFunc("POST /api/v1/videos", s.v1CreateVideo)
	api.HandleFunc("GET /api/v1/videos/{id}", s.v1GetVideo)
	api.HandleFunc("POST /api/v1/videos/{id}/approve", s.v1Approve)
	api.HandleFunc("POST /api/v1/videos/{id}/publish", s.publishVideo)
	api.HandleFunc("POST /api/v1/videos/{id}/storyboard", s.makeStoryboard)
	api.HandleFunc("POST /api/v1/videos/{id}/fix", s.fixVideo)
	api.HandleFunc("POST /api/v1/videos/{id}/voiceover", s.makeVoiceOver)
	api.HandleFunc("GET /api/v1/accounts", s.v1Accounts)
	api.HandleFunc("POST /api/v1/hooks/github/{project}", s.githubHook)

	mux := http.NewServeMux()
	mux.Handle("/api/", s.auth(api))
	mux.HandleFunc("GET /media/{file}", s.publicMedia)
	mux.Handle("/", s.static())
	return logRequests(securityHeaders(mux))
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if r.Method != http.MethodGet {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}

// static serves the embedded web app; unknown paths fall back to index.html.
func (s *Server) static() http.Handler {
	files := http.FileServer(http.FS(s.web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if _, err := fs.Stat(s.web, p); err == nil {
				if strings.HasPrefix(p, "previews/") {
					w.Header().Set("Cache-Control", "public, max-age=86400")
				}
				files.ServeHTTP(w, r)
				return
			}
			// A missing preview clip is a 404, not the app page, so the picker shows its label instead.
			if strings.HasPrefix(p, "previews/") {
				http.NotFound(w, r)
				return
			}
		}
		b, err := fs.ReadFile(s.web, "index.html")
		if err != nil {
			http.Error(w, "web app missing", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
	})
}

// ---- health & settings ----

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	st := s.run.Settings()
	writeJSON(w, 200, map[string]any{
		"ok": true, "version": s.version, "backend": st.Backend, "model": st.Model,
		"authRequired": s.token != "", "autopilot": st.Autopilot, "kinds": planner.Kinds,
	})
}

type settingsView struct {
	Backend      string `json:"backend"`
	Model        string `json:"model"`
	ClaudePath   string `json:"claudePath"`
	Autopilot    bool   `json:"autopilot"`
	Disclosure   string `json:"disclosure"`
	PublicURL    string `json:"publicUrl"`
	TokenSet     bool   `json:"adminTokenSet"`
	VoiceID      string `json:"voiceId"`
	TTSModel     string `json:"ttsModel"`
	VoiceKeySet  bool   `json:"elevenLabsKeySet"`
	APIKeySet    bool   `json:"apiKeySet"`
	APIKeySource string `json:"apiKeySource"` // settings, env, none
	APIKeyHint   string `json:"apiKeyHint"`
	// Voice-overs: the engine chosen ("" means automatic), the one that will speak, and Kokoro's state.
	VoiceEngine     string  `json:"voiceEngine"`
	VoiceEngineUsed string  `json:"voiceEngineInUse"`
	KokoroReady     bool    `json:"kokoroReady"`
	KokoroVoice     string  `json:"kokoroVoice"`
	KokoroSpeed     float64 `json:"kokoroSpeed"`
}

func (s *Server) view() settingsView {
	merged := s.run.Settings()
	stored := s.st.Settings()
	src := "none"
	if stored.AnthropicAPIKey != "" {
		src = "settings"
	} else if merged.AnthropicAPIKey != "" {
		src = "env"
	}
	hint := ""
	if k := merged.AnthropicAPIKey; len(k) > 8 {
		hint = k[:7] + "..." + k[len(k)-4:]
	}
	return settingsView{Backend: merged.Backend, Model: merged.Model, ClaudePath: merged.ClaudePath, Autopilot: merged.Autopilot,
		Disclosure: merged.Disclosure, PublicURL: merged.PublicURL, TokenSet: s.token != "", VoiceID: merged.VoiceID, TTSModel: merged.TTSModel,
		VoiceKeySet: merged.ElevenLabsAPIKey != "", APIKeySet: merged.AnthropicAPIKey != "", APIKeySource: src, APIKeyHint: hint,
		VoiceEngine: merged.VoiceEngine, VoiceEngineUsed: s.run.VoiceEngine(), KokoroReady: s.run.KokoroReady(), KokoroVoice: merged.KokoroVoice, KokoroSpeed: merged.KokoroSpeed}
}

var kokoroVoiceRe = regexp.MustCompile(`^[a-z]{2}_[a-z]{2,20}$`)

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.view()) }

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Backend     *string  `json:"backend"`
		Model       *string  `json:"model"`
		ClaudePath  *string  `json:"claudePath"`
		Autopilot   *bool    `json:"autopilot"`
		Disclosure  *string  `json:"disclosure"`
		PublicURL   *string  `json:"publicUrl"`
		VoiceKey    *string  `json:"elevenLabsApiKey"`
		ClearVoice  bool     `json:"clearElevenLabsApiKey"`
		VoiceID     *string  `json:"voiceId"`
		TTSModel    *string  `json:"ttsModel"`
		VoiceEngine *string  `json:"voiceEngine"`
		KokoroVoice *string  `json:"kokoroVoice"`
		KokoroSpeed *float64 `json:"kokoroSpeed"`
		APIKey      *string  `json:"apiKey"` // "" clears it
		ClearAPIKey bool     `json:"clearApiKey"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	cur := s.st.Settings()
	if in.Backend != nil {
		switch *in.Backend {
		case "offline", "anthropic", "claude-cli":
			cur.Backend = *in.Backend
		default:
			fail(w, 400, "backend must be offline, anthropic or claude-cli")
			return
		}
	}
	if in.Model != nil {
		cur.Model = strings.TrimSpace(*in.Model)
	}
	if in.ClaudePath != nil {
		cur.ClaudePath = strings.TrimSpace(*in.ClaudePath)
	}
	if in.Autopilot != nil {
		cur.Autopilot = *in.Autopilot
	}
	if in.Disclosure != nil {
		cur.Disclosure = strings.TrimSpace(*in.Disclosure)
	}
	if in.VoiceKey != nil && strings.TrimSpace(*in.VoiceKey) != "" {
		cur.ElevenLabsAPIKey = strings.TrimSpace(*in.VoiceKey)
	}
	if in.ClearVoice {
		cur.ElevenLabsAPIKey = ""
	}
	if in.VoiceID != nil {
		cur.VoiceID = strings.TrimSpace(*in.VoiceID)
	}
	if in.TTSModel != nil {
		cur.TTSModel = strings.TrimSpace(*in.TTSModel)
	}
	if in.VoiceEngine != nil {
		switch *in.VoiceEngine {
		case "", "kokoro", "elevenlabs":
			cur.VoiceEngine = *in.VoiceEngine
		default:
			fail(w, 400, "voiceEngine must be kokoro, elevenlabs or empty for automatic")
			return
		}
	}
	if in.KokoroVoice != nil {
		v := strings.TrimSpace(*in.KokoroVoice)
		if v != "" && !kokoroVoiceRe.MatchString(v) {
			fail(w, 400, "Kokoro voice names look like af_heart or bm_george")
			return
		}
		cur.KokoroVoice = v
	}
	if in.KokoroSpeed != nil {
		if *in.KokoroSpeed != 0 && (*in.KokoroSpeed < 0.5 || *in.KokoroSpeed > 2) {
			fail(w, 400, "Kokoro speed must be between 0.5 and 2")
			return
		}
		cur.KokoroSpeed = *in.KokoroSpeed
	}
	if in.PublicURL != nil {
		u := strings.TrimRight(strings.TrimSpace(*in.PublicURL), "/")
		if u != "" {
			if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
				fail(w, 400, "the public address must start with https://")
				return
			}
			if s.token == "" {
				fail(w, 400, "set FNX_ADMIN_TOKEN and restart before giving this server a public address; without it anyone on the internet could use it")
				return
			}
		}
		cur.PublicURL = u
	}
	if in.APIKey != nil && strings.TrimSpace(*in.APIKey) != "" {
		k := strings.TrimSpace(*in.APIKey)
		if !strings.HasPrefix(k, "sk-ant-api") {
			fail(w, 400, "that does not look like an Anthropic API key (they start with sk-ant-api). Claude subscription sign-in tokens are not accepted here; see the README.")
			return
		}
		cur.AnthropicAPIKey = k
	}
	if in.ClearAPIKey {
		cur.AnthropicAPIKey = ""
	}
	if err := s.st.SaveSettings(cur); err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, s.view())
}

// ---- projects ----

type projectView struct {
	*store.Project
	Videos     []*store.Video `json:"videos"`
	VideoCount int            `json:"videoCount"`
	Chars      int            `json:"chars"`
}

func (s *Server) projectView(p *store.Project, withVideos bool) projectView {
	vs := s.st.Videos(p.ID)
	chars := 0
	for _, src := range p.Sources {
		chars += src.Chars
	}
	pv := projectView{Project: p, VideoCount: len(vs), Chars: chars}
	if withVideos {
		for _, v := range vs {
			v.Log = nil
		}
		pv.Videos = vs
	}
	return pv
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	out := []projectView{}
	for _, p := range s.st.Projects() {
		out = append(out, s.projectView(p, false))
	}
	writeJSON(w, 200, out)
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string       `json:"name"`
		Brand *store.Brand `json:"brand"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	p, err := s.st.CreateProject(in.Name)
	if err != nil {
		errCode(w, err)
		return
	}
	if in.Brand != nil {
		p, _ = s.st.UpdateProject(p.ID, func(p *store.Project) error { mergeBrand(&p.Brand, *in.Brand); return nil })
	}
	writeJSON(w, 201, s.projectView(p, true))
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.Project(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, s.projectView(p, true))
}

func validColour(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	for _, r := range c[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

func mergeBrand(dst *store.Brand, in store.Brand) {
	if v := strings.TrimSpace(in.Name); v != "" {
		dst.Name = v
	}
	dst.Tagline = strings.TrimSpace(in.Tagline)
	for _, pair := range []struct {
		dst *string
		v   string
	}{{&dst.Primary, in.Primary}, {&dst.Accent, in.Accent}, {&dst.Background, in.Background}, {&dst.Text, in.Text}} {
		if validColour(pair.v) {
			*pair.dst = pair.v
		}
	}
	dst.Logo = strings.TrimSpace(in.Logo)
	dst.FontFamily = strings.TrimSpace(in.FontFamily)
}

func (s *Server) patchProject(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     *string              `json:"name"`
		Brand    *store.Brand         `json:"brand"`
		Rules    *store.Rules         `json:"rules"`
		Defaults *store.VideoDefaults `json:"defaults"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	p, err := s.st.UpdateProject(r.PathValue("id"), func(p *store.Project) error {
		if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
			p.Name = strings.TrimSpace(*in.Name)
		}
		if in.Brand != nil {
			mergeBrand(&p.Brand, *in.Brand)
		}
		if in.Rules != nil {
			p.Rules = *in.Rules
		}
		if in.Defaults != nil {
			if err := checkVideoOptions("", in.Defaults.Format, in.Defaults.Style); err != nil {
				return err
			}
			p.Defaults = store.VideoDefaults{Format: in.Defaults.Format, Style: cleanStyle(in.Defaults.Style)}
		}
		return nil
	})
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, s.projectView(p, true))
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteProject(r.PathValue("id")); err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) getCorpus(w http.ResponseWriter, r *http.Request) {
	c, err := s.st.Corpus(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, c)
}

// ---- sources ----

func (s *Server) addSource(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind  string `json:"kind"`
		Title string `json:"title"`
		Text  string `json:"text"`
		URL   string `json:"url"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	id := r.PathValue("id")
	var src *store.Source
	var err error
	switch in.Kind {
	case "url":
		var title, text string
		title, text, err = ingest.FetchURL(r.Context(), in.URL)
		if err == nil {
			src, err = s.st.AddSource(id, title, "url", in.URL, text)
		}
	default:
		if strings.TrimSpace(in.Text) == "" {
			fail(w, 400, "text is empty")
			return
		}
		t := strings.TrimSpace(in.Title)
		if t == "" {
			t = "Notes"
		}
		src, err = s.st.AddSource(id, t, "text", "", in.Text)
	}
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 201, src)
}

func (s *Server) getSource(w http.ResponseWriter, r *http.Request) {
	t, err := s.st.SourceText(r.PathValue("id"), r.PathValue("sid"))
	if err != nil {
		errCode(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, t)
}

func (s *Server) deleteSource(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteSource(r.PathValue("id"), r.PathValue("sid")); err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- assets ----

type added struct {
	Name string `json:"name"`
	As   string `json:"as"` // "source" or "asset"
	ID   string `json:"id,omitempty"`
}

func (s *Server) saveUpload(projectID, name string, data []byte) (added, error) {
	safe, err := store.SafeName(name)
	if err != nil {
		return added{}, err
	}
	// A dotLottie file is a zip; keep its first animation as a Lottie JSON asset.
	if strings.EqualFold(filepath.Ext(safe), ".lottie") {
		js, err := ingest.DotLottieJSON(data)
		if err != nil {
			return added{}, fmt.Errorf("%s: %w", safe, err)
		}
		safe = strings.TrimSuffix(safe, filepath.Ext(safe)) + ".lottie.json"
		data = js
	}
	if ingest.IsText(safe) {
		text, err := ingest.FileToText(safe, data)
		if err != nil {
			return added{}, err
		}
		src, err := s.st.AddSource(projectID, safe, "file", "", text)
		if err != nil {
			return added{}, err
		}
		return added{Name: safe, As: "source", ID: src.ID}, nil
	}
	if store.AssetKind(safe) == "other" {
		return added{}, errors.New(safe + ": only text, image, audio and video files are accepted")
	}
	if _, err := s.st.AddAsset(projectID, safe, data); err != nil {
		return added{}, err
	}
	return added{Name: safe, As: "asset"}, nil
}

// addAssets takes multipart "file" fields (web app) or a raw body with
// ?name= (CLI). Text files become source text; media become assets.
func (s *Server) addAssets(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.Project(id); err != nil {
		errCode(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if name := r.URL.Query().Get("name"); name != "" {
		data, err := io.ReadAll(r.Body)
		if err != nil {
			fail(w, 413, "file too large (200 MB limit)")
			return
		}
		res, err := s.saveUpload(id, name, data)
		if err != nil {
			errCode(w, err)
			return
		}
		writeJSON(w, 201, res)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		fail(w, 400, "expected a multipart upload with file fields, or a raw body with ?name=")
		return
	}
	out := []added{}
	for _, fh := range r.MultipartForm.File["file"] {
		f, err := fh.Open()
		if err != nil {
			continue
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			continue
		}
		res, err := s.saveUpload(id, fh.Filename, data)
		if err != nil {
			errCode(w, err)
			return
		}
		out = append(out, res)
	}
	writeJSON(w, 201, out)
}

func (s *Server) getAsset(w http.ResponseWriter, r *http.Request) {
	name, err := store.SafeName(r.PathValue("name"))
	if err != nil {
		fail(w, 404, "not found")
		return
	}
	path := filepath.Join(s.st.AssetDir(r.PathValue("id")), name)
	if _, err := os.Stat(path); err != nil {
		fail(w, 404, "not found")
		return
	}
	if strings.EqualFold(filepath.Ext(name), ".svg") {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	}
	http.ServeFile(w, r, path)
}

func (s *Server) deleteAsset(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteAsset(r.PathValue("id"), r.PathValue("name")); err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- videos ----

func (s *Server) createVideo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind   string         `json:"kind"`
		Brief  string         `json:"brief"`
		Format string         `json:"format"`
		Style  map[string]any `json:"style"`
		Output string         `json:"output"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := checkVideoOptions(in.Kind, in.Format, in.Style); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := checkOutput(in.Output); err != nil {
		fail(w, 400, err.Error())
		return
	}
	v, err := s.st.CreateVideo(r.PathValue("id"), store.NewVideo{Kind: in.Kind, Brief: strings.TrimSpace(in.Brief), Format: in.Format, Style: cleanStyle(in.Style), Origin: "web", Output: in.Output})
	if err != nil {
		errCode(w, err)
		return
	}
	s.run.EnqueuePlan(v.ID)
	writeJSON(w, 201, v)
}

func (s *Server) getVideo(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.Video(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) putPlan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Props map[string]any `json:"props"`
	}
	if err := decode(r, &in); err != nil || in.Props == nil {
		fail(w, 400, "send {\"props\": {...}}")
		return
	}
	v, err := s.run.Replan(r.Context(), r.PathValue("id"), in.Props)
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, v)
}

// patchVideo changes a video's size and style. The plan is checked again,
// so an approved video goes back to waiting for approval.
func (s *Server) patchVideo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Format *string         `json:"format"`
		Style  *map[string]any `json:"style"`
		Output *string         `json:"output"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	f, st := "", map[string]any(nil)
	if in.Format != nil {
		f = *in.Format
	}
	if in.Style != nil {
		st = *in.Style
	}
	if err := checkVideoOptions("", f, st); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if in.Output != nil {
		if err := checkOutput(*in.Output); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	v, err := s.st.UpdateVideo(r.PathValue("id"), func(v *store.Video) error {
		if in.Output != nil {
			v.Output = *in.Output
		}
		if v.Status == store.StatusQueued || v.Status == store.StatusRendering || v.Status == store.StatusPlanning {
			return errors.New("video is busy")
		}
		if in.Format != nil {
			v.Format = f
		}
		if in.Style != nil {
			v.Style = cleanStyle(st)
		}
		return nil
	})
	if err != nil {
		errCode(w, err)
		return
	}
	if len(v.Plan) > 0 {
		var props map[string]any
		_ = json.Unmarshal(v.Plan, &props)
		if v, err = s.run.Replan(r.Context(), v.ID, props); err != nil {
			errCode(w, err)
			return
		}
	}
	writeJSON(w, 200, v)
}

func (s *Server) replan(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.UpdateVideo(r.PathValue("id"), func(v *store.Video) error {
		if v.Status == store.StatusQueued || v.Status == store.StatusRendering || v.Status == store.StatusPlanning {
			return errors.New("video is busy")
		}
		v.Status, v.Error, v.AICheck, v.Guard = store.StatusPlanning, "", nil, nil
		return nil
	})
	if err != nil {
		errCode(w, err)
		return
	}
	s.run.EnqueuePlan(v.ID)
	writeJSON(w, 200, v)
}

func (s *Server) approve(w http.ResponseWriter, r *http.Request) {
	v, err := s.run.Approve(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) render(w http.ResponseWriter, r *http.Request) {
	if err := s.run.EnqueueRender(r.PathValue("id")); err != nil {
		errCode(w, err)
		return
	}
	v, _ := s.st.Video(r.PathValue("id"))
	writeJSON(w, 202, v)
}

func (s *Server) deleteVideo(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.Video(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	if v.Status == store.StatusRendering {
		fail(w, 409, "wait for the render to finish")
		return
	}
	if err := s.st.DeleteVideo(v.ID); err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) serveVideoFile(w http.ResponseWriter, r *http.Request, name, ctype string) {
	v, err := s.st.Video(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	path := filepath.Join(s.st.VideoDir(v.ID), name)
	f, err := os.Open(path)
	if err != nil {
		fail(w, 404, "not rendered yet")
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	w.Header().Set("Content-Type", ctype)
	if r.URL.Query().Get("download") != "" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+v.Kind+"-"+v.ID+filepath.Ext(name)+`"`)
	}
	http.ServeContent(w, r, name, st.ModTime(), f)
}

func (s *Server) videoFile(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.Video(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	ext := store.OutputExt(v.Output)
	ctype := map[string]string{".mp4": "video/mp4", ".webm": "video/webm", ".gif": "image/gif", ".mov": "video/quicktime"}[ext]
	s.serveVideoFile(w, r, "video"+ext, ctype)
}

func (s *Server) storyboardFile(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("file"))
	if !strings.HasSuffix(name, ".jpg") {
		fail(w, 404, "not found")
		return
	}
	s.serveVideoFile(w, r, filepath.Join("storyboard", name), "image/jpeg")
}

func (s *Server) videoThumb(w http.ResponseWriter, r *http.Request) {
	s.serveVideoFile(w, r, "thumb.jpg", "image/jpeg")
}
