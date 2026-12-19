package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/hooks"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/pipeline"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

const corpus = `# Rosterly

Rostering and timesheets for cafes and small shops.

## Clock on from a phone

Staff clock on and off from their own phone. Timesheets fill themselves in from real clock-ons.

Managers using Rosterly spend 3 hours less on rosters each week.

Visit rosterly.example.com to see it.`

type env struct {
	t   *testing.T
	st  *store.Store
	run *pipeline.Runner
	srv *httptest.Server
}

func setup(t *testing.T) *env {
	t.Helper()
	fnx, _ := filepath.Abs("../../../cli/target/release/fnx")
	if _, err := os.Stat(fnx); err != nil {
		t.Skip("build cli/ first (cargo build --release): the guardrail binary is needed")
	}
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run := pipeline.New(pipeline.Config{FnxBin: fnx, EnvBackend: "offline", EnvPublic: "https://videos.example.com"}, st)
	run.Hooks.Retry = nil
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	run.Start(ctx)
	srv := httptest.NewServer(New(st, run, "", fstest.MapFS{"index.html": {Data: []byte("ok")}}, "test").Handler())
	t.Cleanup(srv.Close)
	return &env{t, st, run, srv}
}

func (e *env) call(method, path string, body any, out any) int {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if out != nil {
		_ = json.Unmarshal(b, out)
	}
	return res.StatusCode
}

func (e *env) waitStatus(id string, want ...string) *store.Video {
	e.t.Helper()
	for i := 0; i < 200; i++ {
		v, _ := e.st.Video(id)
		for _, w := range want {
			if v.Status == w {
				return v
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	v, _ := e.st.Video(id)
	e.t.Fatalf("video stuck at %s (%s) %v", v.Status, v.Error, v.Log)
	return nil
}

func TestAutomationFlow(t *testing.T) {
	e := setup(t)
	// A webhook subscriber and a "post anywhere" automation account.
	events := make(chan string, 20)
	var posted struct {
		Data struct {
			Caption string         `json:"caption"`
			Video   map[string]any `json:"video"`
		} `json:"data"`
	}
	var hookSecret, accSecret string
	recv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		ev := r.Header.Get("X-Fnx-Event")
		if ev == "publish.request" {
			if !hooks.Verify(accSecret, r.Header.Get("X-Fnx-Signature"), b, time.Now()) {
				t.Error("publish request signature does not verify")
			}
			_ = json.Unmarshal(b, &posted)
		} else if !hooks.Verify(hookSecret, r.Header.Get("X-Fnx-Signature"), b, time.Now()) {
			t.Errorf("event %s signature does not verify", ev)
		}
		events <- ev
	}))
	defer recv.Close()

	var wh map[string]any
	if c := e.call("POST", "/api/webhooks", map[string]any{"url": recv.URL}, &wh); c != 201 {
		t.Fatalf("webhook create %d %v", c, wh)
	}
	hookSecret = wh["secret"].(string)
	var acc map[string]any
	if c := e.call("POST", "/api/accounts", map[string]any{"platform": "webhook", "name": "Zapier", "options": map[string]string{"url": recv.URL + "/zap"}}, &acc); c != 201 {
		t.Fatalf("account create %d %v", c, acc)
	}
	accSecret = acc["secret"].(string)

	// One call: sources in, plan out, approved automatically.
	var v map[string]any
	c := e.call("POST", "/api/v1/videos", map[string]any{
		"projectName": "Rosterly", "kind": "stats", "format": "square", "style": map[string]any{"preset": "neon", "progressBar": true},
		"sources": []map[string]string{{"title": "site", "text": corpus}}, "autoApprove": true,
	}, &v)
	if c != 202 {
		t.Fatalf("v1 create %d %v", c, v)
	}
	id := v["id"].(string)
	// Rendering needs Chrome, which tests do not have, so the auto-render ends in render_failed.
	// Wait for that end state: faking "rendered" any earlier races with the render job.
	vid := e.waitStatus(id, store.StatusRenderFailed)
	if vid.Format != "square" || vid.Style["preset"] != "neon" {
		t.Fatalf("format/style lost: %v %v", vid.Format, vid.Style)
	}
	var plan map[string]any
	_ = json.Unmarshal(vid.Plan, &plan)
	if plan["format"] != "square" || plan["kind"] != "stats" {
		t.Fatalf("plan missing kind/format: %v", plan)
	}

	// Pretend the render finished, then publish.
	if err := os.WriteFile(filepath.Join(e.st.VideoDir(id), "video.mp4"), []byte("mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = e.st.UpdateVideo(id, func(v *store.Video) error { v.Status, v.HasFile = store.StatusRendered, true; return nil })

	// A caption with a claim the sources do not make is refused.
	var errOut map[string]any
	if c := e.call("POST", "/api/videos/"+id+"/publish", map[string]any{"accountIds": []string{acc["id"].(string)}, "caption": "The best rostering app. Free trial."}, &errOut); c != 400 {
		t.Fatalf("bad caption should be refused, got %d %v", c, errOut)
	}
	if c := e.call("POST", "/api/v1/videos/"+id+"/publish", map[string]any{"accountIds": []string{acc["id"].(string)}}, nil); c != 202 {
		t.Fatalf("publish %d", c)
	}
	seen := map[string]bool{}
	deadline := time.After(5 * time.Second)
	for !seen["video.published"] {
		select {
		case ev := <-events:
			seen[ev] = true
		case <-deadline:
			t.Fatalf("events seen: %v", seen)
		}
	}
	if !seen["publish.request"] || !seen["video.planned"] && !seen["video.approved"] {
		t.Fatalf("events seen: %v", seen)
	}
	if !strings.Contains(posted.Data.Caption, "rosterly.example.com") {
		t.Fatalf("default caption should carry the call to action: %q", posted.Data.Caption)
	}
	if u, _ := posted.Data.Video["url"].(string); !strings.HasPrefix(u, "https://videos.example.com/media/"+id+".mp4?exp=") {
		t.Fatalf("public link missing: %v", posted.Data.Video)
	}
}

func TestPublicMediaNeedsValidSignature(t *testing.T) {
	e := setup(t)
	p, _ := e.st.CreateProject("x")
	v, _ := e.st.CreateVideo(p.ID, store.NewVideo{Kind: "reel"})
	_ = os.WriteFile(filepath.Join(e.st.VideoDir(v.ID), "video.mp4"), []byte("mp4data"), 0o644)
	good := e.run.PublicVideoURL(v.ID)
	path := strings.TrimPrefix(good, "https://videos.example.com")
	res, err := http.Get(e.srv.URL + path)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("signed link: %v %v", err, res.StatusCode)
	}
	res, _ = http.Get(e.srv.URL + strings.Replace(path, "sig=", "sig=0", 1))
	if res.StatusCode != 403 {
		t.Fatalf("bad signature should be refused, got %d", res.StatusCode)
	}
}

func TestGitHubReleaseHook(t *testing.T) {
	e := setup(t)
	p, _ := e.st.CreateProject("Rosterly")
	_, _ = e.st.AddSource(p.ID, "site", "text", "", corpus)
	body := []byte(`{"action":"published","release":{"tag_name":"v1.5","name":"Shift swaps","body":"- Added shift swap requests\n- Fixed the Sunday break length","html_url":"https://github.com/x/y/releases/v1.5"}}`)
	send := func(secret string) int {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/hooks/github/"+p.ID, bytes.NewReader(body))
		req.Header.Set("X-GitHub-Event", "release")
		req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode
	}
	if c := send("wrong"); c != 401 {
		t.Fatalf("wrong secret should be refused, got %d", c)
	}
	if c := send(e.st.Integrations().GitHubSecret); c != 202 {
		t.Fatalf("release hook %d", c)
	}
	vs := e.st.Videos(p.ID)
	if len(vs) != 1 || vs[0].Kind != "release" || vs[0].Origin != "github" {
		t.Fatalf("videos: %+v", vs)
	}
	v := e.waitStatus(vs[0].ID, store.StatusPlanned, store.StatusBlocked)
	if !strings.Contains(string(v.Plan), "v1.5") {
		t.Fatalf("release plan should name v1.5: %s", v.Plan)
	}
}

func TestOptionsAreValidated(t *testing.T) {
	e := setup(t)
	var out map[string]any
	if c := e.call("POST", "/api/v1/videos", map[string]any{"projectName": "x", "kind": "reel", "style": map[string]any{"transition": "explode"}}, &out); c != 400 {
		t.Fatalf("bad style should be refused, got %d", c)
	}
	if c := e.call("POST", "/api/v1/videos", map[string]any{"projectName": "x", "kind": "reel", "format": "cinema"}, &out); c != 400 {
		t.Fatalf("bad format should be refused, got %d", c)
	}
}
