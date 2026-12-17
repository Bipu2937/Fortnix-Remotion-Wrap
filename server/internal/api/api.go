// Package api is the HTTP API used by the web app and the `fnx` CLI.
package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
}

func New(st *store.Store, run *pipeline.Runner, token string, web fs.FS, version string) *Server {
	return &Server{st: st, run: run, token: token, web: web, version: version}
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
		if s.token == "" || r.URL.Path == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if got == "" && r.Method == http.MethodGet {
			got = r.URL.Query().Get("token")
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			fail(w, http.StatusUnauthorized, "admin token required")
			return
		}
		next.ServeHTTP(w, r)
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
	api.HandleFunc("POST /api/videos/{id}/approve", s.approve)
	api.HandleFunc("POST /api/videos/{id}/render", s.render)
	api.HandleFunc("POST /api/videos/{id}/replan", s.replan)
	api.HandleFunc("DELETE /api/videos/{id}", s.deleteVideo)
	api.HandleFunc("GET /api/videos/{id}/file", s.videoFile)
	api.HandleFunc("GET /api/videos/{id}/thumb", s.videoThumb)

	mux := http.NewServeMux()
	mux.Handle("/api/", s.auth(api))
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
				files.ServeHTTP(w, r)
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
	APIKeySet    bool   `json:"apiKeySet"`
	APIKeySource string `json:"apiKeySource"` // settings, env, none
	APIKeyHint   string `json:"apiKeyHint"`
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
		Disclosure: merged.Disclosure, APIKeySet: merged.AnthropicAPIKey != "", APIKeySource: src, APIKeyHint: hint}
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.view()) }

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Backend     *string `json:"backend"`
		Model       *string `json:"model"`
		ClaudePath  *string `json:"claudePath"`
		Autopilot   *bool   `json:"autopilot"`
		Disclosure  *string `json:"disclosure"`
		APIKey      *string `json:"apiKey"` // "" clears it
		ClearAPIKey bool    `json:"clearApiKey"`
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
		Name  *string      `json:"name"`
		Brand *store.Brand `json:"brand"`
		Rules *store.Rules `json:"rules"`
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
		Kind  string `json:"kind"`
		Brief string `json:"brief"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if _, ok := planner.Kinds[in.Kind]; !ok {
		fail(w, 400, "kind must be flythrough, reel, spotlight or release")
		return
	}
	v, err := s.st.CreateVideo(r.PathValue("id"), in.Kind, strings.TrimSpace(in.Brief))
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
	s.serveVideoFile(w, r, "video.mp4", "video/mp4")
}

func (s *Server) videoThumb(w http.ResponseWriter, r *http.Request) {
	s.serveVideoFile(w, r, "thumb.jpg", "image/jpeg")
}
