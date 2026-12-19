// Package store keeps projects, sources, assets and videos on disk as plain
// JSON and files, so a self-hoster can back up one folder and read it by hand.
//
//	data/
//	  settings.json
//	  projects/<id>/project.json
//	  projects/<id>/sources/<sourceID>.txt
//	  projects/<id>/assets/<file>
//	  videos/<id>/video.json, plan.json, video.mp4, thumb.jpg
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("not found")

type Brand struct {
	Name       string `json:"name"`
	Tagline    string `json:"tagline,omitempty"`
	Primary    string `json:"primary"`
	Accent     string `json:"accent"`
	Background string `json:"background"`
	Text       string `json:"text"`
	Logo       string `json:"logo,omitempty"`
	FontFamily string `json:"fontFamily,omitempty"`
}

// FortnixBrand is the default look for new projects.
func FortnixBrand(name string) Brand {
	return Brand{Name: name, Primary: "#14E0C8", Accent: "#8B5CF6", Background: "#0A0F24", Text: "#F5F7FF"}
}

type Rules struct {
	DenyTerms   []string `json:"deny_terms"`
	Competitors []string `json:"competitors"`
	AllowTerms  []string `json:"allow_terms"`
}

type Source struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Kind      string    `json:"kind"` // text, url, file
	URL       string    `json:"url,omitempty"`
	Chars     int       `json:"chars"`
	CreatedAt time.Time `json:"createdAt"`
}

type Asset struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // image, audio, video, other
	Size int64  `json:"size"`
}

type Project struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Brand   Brand    `json:"brand"`
	Rules   Rules    `json:"rules"`
	Sources []Source `json:"sources"`
	Assets  []Asset  `json:"assets"`
	// Defaults for new videos: output size and style (see renderer/src/types.ts).
	Defaults  VideoDefaults `json:"defaults"`
	CreatedAt time.Time     `json:"createdAt"`
	UpdatedAt time.Time     `json:"updatedAt"`
}

type VideoDefaults struct {
	Format string         `json:"format,omitempty"`
	Style  map[string]any `json:"style,omitempty"`
}

type AICheck struct {
	OK      bool     `json:"ok"`
	Skipped bool     `json:"skipped,omitempty"`
	Issues  []string `json:"issues"`
	Note    string   `json:"note,omitempty"`
}

// Video statuses.
const (
	StatusPlanning     = "planning"
	StatusPlanned      = "planned"  // checks passed, waiting for approval
	StatusBlocked      = "blocked"  // a check failed; edit the plan
	StatusFailed       = "failed"   // planner error
	StatusApproved     = "approved" // ready to render
	StatusQueued       = "queued"
	StatusRendering    = "rendering"
	StatusRendered     = "rendered"
	StatusRenderFailed = "render_failed"
)

type Video struct {
	ID         string          `json:"id"`
	ProjectID  string          `json:"projectId"`
	Kind       string          `json:"kind"`
	Brief      string          `json:"brief"`
	Title      string          `json:"title"`
	Status     string          `json:"status"`
	Plan       json.RawMessage `json:"plan,omitempty"` // the props object
	Guard      json.RawMessage `json:"guard,omitempty"`
	AICheck    *AICheck        `json:"aiCheck,omitempty"`
	Planner    string          `json:"planner"`
	Progress   float64         `json:"progress"`
	Error      string          `json:"error,omitempty"`
	Log        []string        `json:"log"`
	CorpusHash string          `json:"corpusHash,omitempty"`
	Duration   float64         `json:"duration,omitempty"`
	HasFile    bool            `json:"hasFile"`
	HasThumb   bool            `json:"hasThumb"`
	CreatedAt  time.Time       `json:"createdAt"`
	UpdatedAt  time.Time       `json:"updatedAt"`
	RenderedAt *time.Time      `json:"renderedAt,omitempty"`

	// Chosen by the owner (or the API caller), never by the planner.
	Format string         `json:"format,omitempty"`
	Style  map[string]any `json:"style,omitempty"`
	// web, api or github
	Origin string `json:"origin,omitempty"`
	// Automation: approve and render as soon as both checks pass.
	AutoApprove bool `json:"autoApprove,omitempty"`
	// Automation: publish to these accounts once rendered.
	AutoPublish []PublishRequest `json:"autoPublish,omitempty"`
	CallbackURL string           `json:"callbackUrl,omitempty"`
	Posts       []Post           `json:"posts"`

	// mp4 (default), webm, gif or prores.
	Output string `json:"output,omitempty"`
	// Storyboard: one frame per part, rendered before the full video.
	Storyboard  *Storyboard  `json:"storyboard,omitempty"`
	VisualCheck *VisualCheck `json:"visualCheck,omitempty"`
	// Voice-over generated for this video.
	VoiceOver *VoiceOver `json:"voiceOver,omitempty"`
	// What the offline engine decided on its own (kind, size, colours, style, timing), in plain words.
	Decisions []string `json:"decisions,omitempty"`
}

type Storyboard struct {
	Status string           `json:"status"` // rendering, ready, failed
	Error  string           `json:"error,omitempty"`
	Shots  []StoryboardShot `json:"shots"`
	At     time.Time        `json:"at"`
}

type StoryboardShot struct {
	File    string  `json:"file"`
	Label   string  `json:"label"`
	Seconds float64 `json:"seconds"`
}

type VisualCheck struct {
	OK      bool          `json:"ok"`
	Skipped bool          `json:"skipped,omitempty"`
	Note    string        `json:"note,omitempty"`
	Issues  []VisualIssue `json:"issues"`
	At      time.Time     `json:"at"`
}

type VisualIssue struct {
	Frame   int    `json:"frame"`
	Label   string `json:"label"`
	Problem string `json:"problem"`
	Fix     string `json:"fix,omitempty"`
}

type VoiceOver struct {
	Status string    `json:"status"` // generating, ready, failed
	Error  string    `json:"error,omitempty"`
	Voice  string    `json:"voice,omitempty"`
	Engine string    `json:"engine,omitempty"` // kokoro or elevenlabs
	Scenes int       `json:"scenes"`
	At     time.Time `json:"at"`
}

// OutputExt is the file extension for an output type.
func OutputExt(output string) string {
	switch output {
	case "webm":
		return ".webm"
	case "gif":
		return ".gif"
	case "prores":
		return ".mov"
	}
	return ".mp4"
}

// NewVideo is what a caller asks for when making a video.
type NewVideo struct {
	Kind        string
	Brief       string
	Format      string
	Style       map[string]any
	Origin      string
	AutoApprove bool
	AutoPublish []PublishRequest
	CallbackURL string
	Output      string
}

type PublishRequest struct {
	AccountID string `json:"accountId"`
	Caption   string `json:"caption,omitempty"`
}

// Post statuses.
const (
	PostPending = "pending"
	PostPosting = "posting"
	PostPosted  = "posted"
	PostFailed  = "failed"
)

// Post is one publication of a video to one connected account.
type Post struct {
	ID          string    `json:"id"`
	AccountID   string    `json:"accountId"`
	Platform    string    `json:"platform"`
	AccountName string    `json:"accountName"`
	Caption     string    `json:"caption"`
	Status      string    `json:"status"`
	ExternalID  string    `json:"externalId,omitempty"`
	URL         string    `json:"url,omitempty"`
	Error       string    `json:"error,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Settings struct {
	Backend         string `json:"backend"` // offline, anthropic, claude-cli
	AnthropicAPIKey string `json:"anthropicApiKey,omitempty"`
	Model           string `json:"model"`
	ClaudePath      string `json:"claudePath"`
	Autopilot       bool   `json:"autopilot"`
	Disclosure      string `json:"disclosure"`
	// PublicURL is how the internet reaches this server, e.g. https://videos.example.com.
	// Needed for Instagram, TikTok and OAuth sign-ins.
	PublicURL string `json:"publicUrl,omitempty"`
	// Text-to-speech for voice-overs, with the owner's own ElevenLabs key.
	ElevenLabsAPIKey string `json:"elevenLabsApiKey,omitempty"`
	VoiceID          string `json:"voiceId,omitempty"`
	TTSModel         string `json:"ttsModel,omitempty"`
	// VoiceEngine picks who speaks: "kokoro" (on this machine, free), "elevenlabs" (your key),
	// or empty for ElevenLabs when a key is set and Kokoro otherwise.
	VoiceEngine string  `json:"voiceEngine,omitempty"`
	KokoroVoice string  `json:"kokoroVoice,omitempty"`
	KokoroSpeed float64 `json:"kokoroSpeed,omitempty"`
}

type Store struct {
	dir      string
	mu       sync.RWMutex
	projects map[string]*Project
	videos   map[string]*Video
	settings Settings
	integ    *integrationsStore
	autoMu   sync.Mutex
}

func NewID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func Open(dir string) (*Store, error) {
	// Always absolute: these paths are handed to fnx and to the renderer, which run in other
	// folders (the renderer runs in renderer/), so a relative "data" would point elsewhere.
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	s := &Store{dir: dir, projects: map[string]*Project{}, videos: map[string]*Video{}}
	for _, d := range []string{"projects", "videos"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return nil, err
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		_ = json.Unmarshal(b, &s.settings)
	}
	pdirs, _ := os.ReadDir(filepath.Join(dir, "projects"))
	for _, d := range pdirs {
		var p Project
		if b, err := os.ReadFile(filepath.Join(dir, "projects", d.Name(), "project.json")); err == nil && json.Unmarshal(b, &p) == nil {
			s.projects[p.ID] = &p
		}
	}
	vdirs, _ := os.ReadDir(filepath.Join(dir, "videos"))
	for _, d := range vdirs {
		var v Video
		if b, err := os.ReadFile(filepath.Join(dir, "videos", d.Name(), "video.json")); err == nil && json.Unmarshal(b, &v) == nil {
			// Work that was running when the server stopped cannot resume.
			switch v.Status {
			case StatusPlanning:
				v.Status, v.Error = StatusFailed, "server restarted while planning; plan again"
			case StatusQueued, StatusRendering:
				v.Status, v.Error, v.Progress = StatusApproved, "server restarted while rendering; render again", 0
			}
			if v.Posts == nil {
				v.Posts = []Post{}
			}
			if v.Storyboard != nil && v.Storyboard.Status == "rendering" {
				v.Storyboard.Status, v.Storyboard.Error = "failed", "server restarted; make the storyboard again"
			}
			if v.VoiceOver != nil && v.VoiceOver.Status == "generating" {
				v.VoiceOver.Status, v.VoiceOver.Error = "failed", "server restarted; generate the voice-over again"
			}
			for i := range v.Posts {
				if v.Posts[i].Status == PostPosting || v.Posts[i].Status == PostPending {
					v.Posts[i].Status, v.Posts[i].Error = PostFailed, "server restarted while publishing; check the platform, then publish again"
				}
			}
			s.videos[v.ID] = &v
		}
	}
	if err := s.openIntegrations(); err != nil {
		return nil, fmt.Errorf("integrations: %w", err)
	}
	return s, nil
}

func (s *Store) Dir() string { return s.dir }

func writeJSON(path string, v any, mode os.FileMode) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ---- settings ----

func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Store) SaveSettings(st Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = st
	return writeJSON(filepath.Join(s.dir, "settings.json"), st, 0o600)
}

// ---- projects ----

func (s *Store) ProjectDir(id string) string { return filepath.Join(s.dir, "projects", id) }
func (s *Store) AssetDir(id string) string   { return filepath.Join(s.ProjectDir(id), "assets") }

func (s *Store) saveProject(p *Project) error {
	p.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(filepath.Join(s.ProjectDir(p.ID), "sources"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(s.AssetDir(p.ID), 0o755); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.ProjectDir(p.ID), "project.json"), p, 0o644)
}

func (s *Store) CreateProject(name string) (*Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("name is required")
	}
	now := time.Now().UTC()
	p := &Project{ID: NewID("prj"), Name: name, Brand: FortnixBrand(name), Rules: Rules{DenyTerms: []string{}, Competitors: []string{}, AllowTerms: []string{}}, Sources: []Source{}, Assets: []Asset{}, CreatedAt: now}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.saveProject(p); err != nil {
		return nil, err
	}
	s.projects[p.ID] = p
	return p, nil
}

func clone[T any](v *T) *T {
	b, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(b, &out)
	return &out
}

func (s *Store) Project(id string) (*Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.projects[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(p), nil
}

func (s *Store) Projects() []*Project {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Project, 0, len(s.projects))
	for _, p := range s.projects {
		out = append(out, clone(p))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

// UpdateProject applies fn to the stored project and saves it.
func (s *Store) UpdateProject(id string, fn func(p *Project) error) (*Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.projects[id]
	if !ok {
		return nil, ErrNotFound
	}
	next := clone(p)
	if err := fn(next); err != nil {
		return nil, err
	}
	if err := s.saveProject(next); err != nil {
		return nil, err
	}
	s.projects[id] = next
	return clone(next), nil
}

func (s *Store) DeleteProject(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.projects[id]; !ok {
		return ErrNotFound
	}
	for vid, v := range s.videos {
		if v.ProjectID == id {
			_ = os.RemoveAll(s.VideoDir(vid))
			delete(s.videos, vid)
		}
	}
	delete(s.projects, id)
	return os.RemoveAll(s.ProjectDir(id))
}

// AddSource stores source text for a project.
func (s *Store) AddSource(projectID, title, kind, url, text string) (*Source, error) {
	src := Source{ID: NewID("src"), Title: title, Kind: kind, URL: url, Chars: len([]rune(text)), CreatedAt: time.Now().UTC()}
	_, err := s.UpdateProject(projectID, func(p *Project) error {
		if err := os.MkdirAll(filepath.Join(s.ProjectDir(p.ID), "sources"), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(s.ProjectDir(p.ID), "sources", src.ID+".txt"), []byte(text), 0o644); err != nil {
			return err
		}
		p.Sources = append(p.Sources, src)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &src, nil
}

func (s *Store) SourceText(projectID, sourceID string) (string, error) {
	if strings.ContainsAny(sourceID, `/\.`) {
		return "", ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(s.ProjectDir(projectID), "sources", sourceID+".txt"))
	if err != nil {
		return "", ErrNotFound
	}
	return string(b), nil
}

func (s *Store) DeleteSource(projectID, sourceID string) error {
	_, err := s.UpdateProject(projectID, func(p *Project) error {
		out := p.Sources[:0]
		found := false
		for _, x := range p.Sources {
			if x.ID == sourceID {
				found = true
				continue
			}
			out = append(out, x)
		}
		if !found {
			return ErrNotFound
		}
		p.Sources = out
		_ = os.Remove(filepath.Join(s.ProjectDir(p.ID), "sources", sourceID+".txt"))
		return nil
	})
	return err
}

// Corpus joins every source of a project into the one text the planner and
// the guardrail may use. Each source is labelled with its title.
func (s *Store) Corpus(projectID string) (string, error) {
	p, err := s.Project(projectID)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, src := range p.Sources {
		t, err := s.SourceText(projectID, src.ID)
		if err != nil {
			continue
		}
		fmt.Fprintf(&b, "### %s\n%s\n\n", src.Title, strings.TrimSpace(t))
	}
	return b.String(), nil
}

// SafeName keeps a file name to one plain path element.
func SafeName(name string) (string, error) {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		case r == ' ':
			return '-'
		}
		return -1
	}, name)
	name = strings.TrimLeft(name, ".")
	if name == "" || len(name) > 120 {
		return "", errors.New("bad file name")
	}
	return name, nil
}

func AssetKind(name string) string {
	l := strings.ToLower(name)
	if strings.HasSuffix(l, ".lottie.json") {
		return "lottie"
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg":
		return "image"
	case ".mp3", ".wav", ".m4a", ".ogg":
		return "audio"
	case ".mp4", ".webm", ".mov":
		return "video"
	}
	return "other"
}

func (s *Store) AddAsset(projectID, name string, data []byte) (*Asset, error) {
	a := Asset{Name: name, Kind: AssetKind(name), Size: int64(len(data))}
	_, err := s.UpdateProject(projectID, func(p *Project) error {
		if err := os.WriteFile(filepath.Join(s.AssetDir(p.ID), name), data, 0o644); err != nil {
			return err
		}
		out := p.Assets[:0]
		for _, x := range p.Assets {
			if x.Name != name {
				out = append(out, x)
			}
		}
		p.Assets = append(out, a)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) DeleteAsset(projectID, name string) error {
	_, err := s.UpdateProject(projectID, func(p *Project) error {
		out := p.Assets[:0]
		found := false
		for _, x := range p.Assets {
			if x.Name == name {
				found = true
				continue
			}
			out = append(out, x)
		}
		if !found {
			return ErrNotFound
		}
		p.Assets = out
		return os.Remove(filepath.Join(s.AssetDir(p.ID), name))
	})
	return err
}

// ---- videos ----

func (s *Store) VideoDir(id string) string { return filepath.Join(s.dir, "videos", id) }

func (s *Store) saveVideo(v *Video) error {
	v.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(s.VideoDir(v.ID), 0o755); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.VideoDir(v.ID), "video.json"), v, 0o644)
}

func (s *Store) CreateVideo(projectID string, in NewVideo) (*Video, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.projects[projectID]
	if !ok {
		return nil, ErrNotFound
	}
	format, style := in.Format, in.Style
	if format == "" {
		format = p.Defaults.Format
	}
	if len(style) == 0 && len(p.Defaults.Style) > 0 {
		style = map[string]any{}
		for k, v := range p.Defaults.Style {
			style[k] = v
		}
	}
	origin := in.Origin
	if origin == "" {
		origin = "web"
	}
	v := &Video{ID: NewID("vid"), ProjectID: projectID, Kind: in.Kind, Brief: in.Brief, Status: StatusPlanning, Log: []string{}, Posts: []Post{},
		Format: format, Style: style, Origin: origin, AutoApprove: in.AutoApprove, AutoPublish: in.AutoPublish, CallbackURL: in.CallbackURL, Output: in.Output,
		CreatedAt: time.Now().UTC()}
	if err := s.saveVideo(v); err != nil {
		return nil, err
	}
	s.videos[v.ID] = v
	return clone(v), nil
}

func (s *Store) Video(id string) (*Video, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.videos[id]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(v), nil
}

func (s *Store) Videos(projectID string) []*Video {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []*Video{}
	for _, v := range s.videos {
		if projectID == "" || v.ProjectID == projectID {
			out = append(out, clone(v))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) UpdateVideo(id string, fn func(v *Video) error) (*Video, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.videos[id]
	if !ok {
		return nil, ErrNotFound
	}
	next := clone(v)
	if err := fn(next); err != nil {
		return nil, err
	}
	if err := s.saveVideo(next); err != nil {
		return nil, err
	}
	s.videos[id] = next
	return clone(next), nil
}

// LogVideo appends a timestamped line to a video's log.
func (s *Store) LogVideo(id, format string, args ...any) {
	_, _ = s.UpdateVideo(id, func(v *Video) error {
		v.Log = append(v.Log, time.Now().UTC().Format("15:04:05")+" "+fmt.Sprintf(format, args...))
		if len(v.Log) > 200 {
			v.Log = v.Log[len(v.Log)-200:]
		}
		return nil
	})
}

func (s *Store) DeleteVideo(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.videos[id]; !ok {
		return ErrNotFound
	}
	delete(s.videos, id)
	return os.RemoveAll(s.VideoDir(id))
}
