package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/ingest"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/pipeline"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/planner"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/publish"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// ---------------------------------------------------------------------------
// Video options. Keep in step with renderer/src/types.ts and styles.ts.

var (
	formats      = []string{"landscape", "portrait", "square", "feed"}
	presets      = []string{"fortnix", "minimal", "bold", "neon", "editorial", "sunset"}
	transitions  = []string{"none", "fade", "slide", "wipe", "flip", "cube", "clock", "iris", "push", "zoom", "glitch"}
	textMotions  = []string{"fade", "rise", "typewriter", "blur", "pop", "cascade", "highlight", "wave", "bounce", "glitch"}
	backgrounds  = []string{"aurora", "mesh", "particles", "waves", "grid", "dots", "solid", "image", "transparent"}
	cards        = []string{"glass", "solid", "outline", "none"}
	paces        = []string{"relaxed", "normal", "snappy"}
	grades       = []string{"none", "filmic", "warm", "cool", "mono", "vivid"}
	drifts       = []string{"static", "drift", "push"}
	titleEffects = []string{"none", "gradient", "extrude", "glow", "outline"}
	outputs      = []string{"mp4", "webm", "gif", "prores"}
	layouts      = []string{"auto", "headline", "feature", "screenshot", "stat", "chart", "quote", "steps", "kinetic", "terminal", "code", "video", "lottie", "audiogram", "logo", "lowerthird"}
	cameras      = []string{"none", "zoom", "pan", "tilt", "orbit", "parallax"}
	devices      = []string{"none", "browser", "laptop", "phone"}
)

func checkOutput(o string) error {
	if o != "" && !in(outputs, o) {
		return fmt.Errorf("output must be one of %s", strings.Join(outputs, ", "))
	}
	return nil
}

func in(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func checkVideoOptions(kind, format string, style map[string]any) error {
	if kind != "" && kind != "auto" { // "auto": the offline engine picks the kind from the media
		if _, ok := planner.Kinds[kind]; !ok {
			return fmt.Errorf("kind must be auto or one of %s", strings.Join(sortedKinds(), ", "))
		}
	}
	if format != "" && !in(formats, format) {
		return fmt.Errorf("format must be one of %s", strings.Join(formats, ", "))
	}
	enums := map[string][]string{"preset": presets, "transition": transitions, "text": textMotions, "background": backgrounds, "card": cards, "pace": paces,
		"grade": grades, "camera": drifts, "titleEffect": titleEffects}
	for k, v := range style {
		switch k {
		case "preset", "transition", "text", "background", "card", "pace", "grade", "camera", "titleEffect":
			sv, _ := v.(string)
			if sv != "" && !in(enums[k], sv) {
				return fmt.Errorf("style.%s must be one of %s", k, strings.Join(enums[k], ", "))
			}
		case "grain", "vignette":
			f, ok := v.(float64)
			if !ok || f < 0 || f > 1 {
				return fmt.Errorf("style.%s must be a number from 0 to 1", k)
			}
		case "uppercase", "progressBar", "watermark", "lightLeaks", "captions", "beatSync":
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("style.%s must be true or false", k)
			}
		case "headingFont":
			sv, _ := v.(string)
			if len(sv) > 120 || strings.ContainsAny(sv, ";{}<>") {
				return errors.New("style.headingFont must be a plain CSS font list")
			}
		case "backgroundImage":
			sv, _ := v.(string)
			if sv != "" && !strings.HasPrefix(sv, "asset:") && !strings.HasPrefix(sv, "https://") {
				return errors.New(`style.backgroundImage must be "asset:FILE" or an https address`)
			}
		default:
			return fmt.Errorf("unknown style option %q", k)
		}
	}
	return nil
}

func cleanStyle(st map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range st {
		if s, ok := v.(string); ok && s == "" {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sortedKinds() []string {
	return []string{"flythrough", "reel", "spotlight", "release", "promo", "howto", "stats", "quote", "demo", "logo", "lowerthird", "audiogram"}
}

func (s *Server) options(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"kinds": planner.Kinds, "kindOrder": sortedKinds(), "formats": formats, "presets": presets, "transitions": transitions,
		"textMotions": textMotions, "backgrounds": backgrounds, "cards": cards, "paces": paces, "layouts": layouts,
		"cameras": cameras, "devices": devices, "grades": grades, "cameraDrifts": drifts, "titleEffects": titleEffects, "outputs": outputs,
		"platforms": publish.Platforms, "providers": publish.Providers, "events": store.Events,
	})
}

// ---------------------------------------------------------------------------
// Integrations overview (secrets masked)

func (s *Server) publicBase() string { return strings.TrimRight(s.run.Settings().PublicURL, "/") }

func (s *Server) getIntegrations(w http.ResponseWriter, r *http.Request) {
	in := s.st.Integrations()
	keys := []map[string]any{}
	for _, k := range in.APIKeys {
		keys = append(keys, map[string]any{"id": k.ID, "name": k.Name, "prefix": k.Prefix, "createdAt": k.CreatedAt, "lastUsed": k.LastUsed})
	}
	hooks := []map[string]any{}
	for _, h := range in.Webhooks {
		hooks = append(hooks, map[string]any{"id": h.ID, "url": h.URL, "events": h.Events, "active": h.Active, "createdAt": h.CreatedAt, "lastStatus": h.LastStatus, "lastAt": h.LastAt})
	}
	accts := []map[string]any{}
	for _, a := range in.Accounts {
		accts = append(accts, accountView(a))
	}
	base := s.publicBase()
	redirects := map[string]string{}
	for p := range publish.Providers {
		if base != "" {
			redirects[p] = base + "/api/oauth/" + p + "/callback"
		}
	}
	writeJSON(w, 200, map[string]any{
		"apiKeys": keys, "webhooks": hooks, "accounts": accts,
		"apps": map[string]any{
			"metaAppId": in.Apps.MetaAppID, "metaAppSecretSet": in.Apps.MetaAppSecret != "",
			"googleClientId": in.Apps.GoogleClientID, "googleClientSecretSet": in.Apps.GoogleClientSecret != "",
			"tiktokClientKey": in.Apps.TikTokClientKey, "tiktokClientSecretSet": in.Apps.TikTokClientSecret != "",
		},
		"publicUrl": base, "redirectUrls": redirects, "events": store.Events,
		"callbackSecret": in.CallbackSecret, "githubSecret": in.GitHubSecret,
		"githubHookPath": "/api/v1/hooks/github/{projectId}",
	})
}

func accountView(a store.Account) map[string]any {
	return map[string]any{
		"id": a.ID, "platform": a.Platform, "name": a.Name, "externalId": a.ExternalID, "tokenSet": a.Token != "",
		"refreshable": a.RefreshToken != "", "expiresAt": a.ExpiresAt, "options": a.Options, "autoPublish": a.AutoPublish, "createdAt": a.CreatedAt,
	}
}

func (s *Server) putApps(w http.ResponseWriter, r *http.Request) {
	var a store.Apps
	if err := decode(r, &a); err != nil {
		fail(w, 400, err.Error())
		return
	}
	for _, p := range []*string{&a.MetaAppID, &a.MetaAppSecret, &a.GoogleClientID, &a.GoogleClientSecret, &a.TikTokClientKey, &a.TikTokClientSecret} {
		*p = strings.TrimSpace(*p)
	}
	if err := s.st.SaveApps(a); err != nil {
		fail(w, 500, err.Error())
		return
	}
	s.getIntegrations(w, r)
}

func (s *Server) rotateGitHubSecret(w http.ResponseWriter, r *http.Request) {
	sec, err := s.st.RotateGitHubSecret()
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"githubSecret": sec})
}

// ---------------------------------------------------------------------------
// API keys

func (s *Server) createKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	_ = decode(r, &in)
	k, full, err := s.st.CreateAPIKey(in.Name)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"id": k.ID, "name": k.Name, "prefix": k.Prefix, "key": full,
		"note": "Copy this key now. Only a hash is kept, so it cannot be shown again."})
}

func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteAPIKey(r.PathValue("id")); err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------
// Webhooks

func checkHookURL(u string) error {
	pu, err := url.Parse(u)
	if err != nil || (pu.Scheme != "https" && pu.Scheme != "http") || pu.Host == "" {
		return errors.New("the webhook address must be an http or https URL")
	}
	return nil
}

func checkEvents(evs []string) error {
	for _, e := range evs {
		if e != "*" && !in(store.Events, e) {
			return fmt.Errorf("unknown event %q; events are %s", e, strings.Join(store.Events, ", "))
		}
	}
	return nil
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL    string   `json:"url"`
		Events []string `json:"events"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	in.URL = strings.TrimSpace(in.URL)
	if err := checkHookURL(in.URL); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := checkEvents(in.Events); err != nil {
		fail(w, 400, err.Error())
		return
	}
	h, secret, err := s.st.CreateWebhook(in.URL, in.Events)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	writeJSON(w, 201, map[string]any{"id": h.ID, "url": h.URL, "events": h.Events, "secret": secret,
		"note": "Use this secret to check the X-Fnx-Signature header. It is shown once."})
}

func (s *Server) patchWebhook(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Active *bool     `json:"active"`
		Events *[]string `json:"events"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if in.Events != nil {
		if err := checkEvents(*in.Events); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	err := s.st.UpdateWebhook(r.PathValue("id"), func(h *store.Webhook) {
		if in.Active != nil {
			h.Active = *in.Active
		}
		if in.Events != nil {
			h.Events = *in.Events
		}
	})
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteWebhook(r.PathValue("id")); err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) testWebhook(w http.ResponseWriter, r *http.Request) {
	for _, h := range s.st.Integrations().Webhooks {
		if h.ID == r.PathValue("id") {
			ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
			defer cancel()
			code, err := s.run.Hooks.Send(ctx, h.URL, h.Secret, "webhook.test", map[string]any{"message": "Test from Fortnix Wrap"})
			status := strconv.Itoa(code)
			if err != nil {
				status = "error: " + err.Error()
			}
			now := time.Now().UTC()
			_ = s.st.UpdateWebhook(h.ID, func(x *store.Webhook) { x.LastStatus, x.LastAt = status, &now })
			writeJSON(w, 200, map[string]any{"status": status, "ok": err == nil && code >= 200 && code < 300})
			return
		}
	}
	fail(w, 404, "not found")
}

// ---------------------------------------------------------------------------
// Accounts

func randomSecret(prefix string) string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// createAccount adds an account by hand: a webhook to an automation tool, or
// a platform account with a token the owner already has.
func (s *Server) createAccount(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Platform    string            `json:"platform"`
		Name        string            `json:"name"`
		ExternalID  string            `json:"externalId"`
		Token       string            `json:"token"`
		Options     map[string]string `json:"options"`
		AutoPublish bool              `json:"autoPublish"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if _, ok := publish.Platforms[in.Platform]; !ok {
		fail(w, 400, "platform must be facebook, instagram, youtube, tiktok or webhook")
		return
	}
	a := store.Account{Platform: in.Platform, Name: strings.TrimSpace(in.Name), ExternalID: strings.TrimSpace(in.ExternalID),
		Token: strings.TrimSpace(in.Token), Options: in.Options, AutoPublish: in.AutoPublish}
	secret := ""
	switch in.Platform {
	case "webhook":
		if err := checkHookURL(in.Options["url"]); err != nil {
			fail(w, 400, err.Error())
			return
		}
		secret = randomSecret("whsec_")
		a.Token = secret
	case "facebook", "instagram":
		if a.ExternalID == "" || a.Token == "" {
			fail(w, 400, "give the "+in.Platform+" id and an access token, or use Connect with Meta")
			return
		}
	case "youtube", "tiktok":
		if a.Token == "" {
			fail(w, 400, "give an access token, or use Connect")
			return
		}
	}
	if a.Name == "" {
		a.Name = in.Platform
	}
	saved, err := s.st.SaveAccount(a)
	if err != nil {
		fail(w, 500, err.Error())
		return
	}
	out := accountView(saved)
	if secret != "" {
		out["secret"] = secret
		out["note"] = "Requests to your webhook carry an X-Fnx-Signature header made with this secret. It is shown once."
	}
	writeJSON(w, 201, out)
}

func (s *Server) patchAccount(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name        *string            `json:"name"`
		AutoPublish *bool              `json:"autoPublish"`
		Options     *map[string]string `json:"options"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	err := s.st.UpdateAccount(r.PathValue("id"), func(a *store.Account) {
		if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
			a.Name = strings.TrimSpace(*in.Name)
		}
		if in.AutoPublish != nil {
			a.AutoPublish = *in.AutoPublish
		}
		if in.Options != nil {
			if a.Options == nil {
				a.Options = map[string]string{}
			}
			for k, v := range *in.Options {
				if k == "url" && a.Platform == "webhook" && checkHookURL(v) != nil {
					continue
				}
				a.Options[k] = v
			}
		}
	})
	if err != nil {
		errCode(w, err)
		return
	}
	a, _ := s.st.Account(r.PathValue("id"))
	writeJSON(w, 200, accountView(a))
}

func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteAccount(r.PathValue("id")); err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) v1Accounts(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, a := range s.st.Integrations().Accounts {
		out = append(out, map[string]any{"id": a.ID, "platform": a.Platform, "name": a.Name, "autoPublish": a.AutoPublish})
	}
	writeJSON(w, 200, out)
}

// ---------------------------------------------------------------------------
// OAuth sign-in with the owner's own apps

type oauthState struct {
	provider string
	expires  time.Time
}

func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	base := s.publicBase()
	if base == "" {
		fail(w, 400, "set the public address in Settings first; the platform sends you back to it after you sign in")
		return
	}
	state := randomSecret("")
	redirect := base + "/api/oauth/" + provider + "/callback"
	u, err := publish.StartURL(provider, s.st.Integrations().Apps, redirect, state)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.mu.Lock()
	for k, v := range s.states {
		if time.Now().After(v.expires) {
			delete(s.states, k)
		}
	}
	s.states[state] = oauthState{provider: provider, expires: time.Now().Add(15 * time.Minute)}
	s.mu.Unlock()
	if r.URL.Query().Get("json") != "" {
		writeJSON(w, 200, map[string]string{"url": u})
		return
	}
	http.Redirect(w, r, u, http.StatusFound)
}

func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	base := s.publicBase()
	back := func(q string) { http.Redirect(w, r, base+"/#/integrations?"+q, http.StatusFound) }
	state := r.URL.Query().Get("state")
	s.mu.Lock()
	st, ok := s.states[state]
	delete(s.states, state)
	s.mu.Unlock()
	if !ok || st.provider != provider || time.Now().After(st.expires) {
		back("error=" + url.QueryEscape("The sign-in link expired or was not started here. Try Connect again."))
		return
	}
	if e := r.URL.Query().Get("error"); e != "" {
		back("error=" + url.QueryEscape("The platform said: "+e+" "+r.URL.Query().Get("error_description")))
		return
	}
	code := r.URL.Query().Get("code")
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	accts, err := s.run.Poster.Complete(ctx, provider, s.st.Integrations().Apps, base+"/api/oauth/"+provider+"/callback", code)
	if err != nil {
		back("error=" + url.QueryEscape(err.Error()))
		return
	}
	for _, a := range accts {
		if _, err := s.st.SaveAccount(a); err != nil {
			back("error=" + url.QueryEscape(err.Error()))
			return
		}
	}
	back("connected=" + strconv.Itoa(len(accts)))
}

// ---------------------------------------------------------------------------
// Publishing

func (s *Server) publishVideo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Accounts   []store.PublishRequest `json:"accounts"`
		AccountIDs []string               `json:"accountIds"`
		Caption    string                 `json:"caption"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	reqs := in.Accounts
	for _, id := range in.AccountIDs {
		reqs = append(reqs, store.PublishRequest{AccountID: id, Caption: in.Caption})
	}
	v, err := s.run.Publish(r.PathValue("id"), reqs)
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 202, s.run.Summary(v))
}

func (s *Server) defaultCaption(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.Video(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"caption": pipeline.DefaultCaption(v)})
}

// publicMedia serves a rendered MP4 on a signed, expiring link, so Instagram
// and TikTok can download it without the admin token.
func (s *Server) publicMedia(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(r.PathValue("file"), ".mp4")
	exp, _ := strconv.ParseInt(r.URL.Query().Get("exp"), 10, 64)
	if !strings.HasPrefix(id, "vid_") || s.st.CheckURLSig(id, exp, r.URL.Query().Get("sig")) != nil {
		http.Error(w, "link expired or not valid", http.StatusForbidden)
		return
	}
	f, err := os.Open(filepath.Join(s.st.VideoDir(id), "video.mp4"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, id+".mp4", st.ModTime(), f)
}

// ---------------------------------------------------------------------------
// Automation API v1

type v1Source struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	URL   string `json:"url"`
}

func (s *Server) v1CreateVideo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Project     string                 `json:"project"`
		ProjectName string                 `json:"projectName"`
		Brand       *store.Brand           `json:"brand"`
		Sources     []v1Source             `json:"sources"`
		Kind        string                 `json:"kind"`
		Brief       string                 `json:"brief"`
		Format      string                 `json:"format"`
		Style       map[string]any         `json:"style"`
		AutoApprove bool                   `json:"autoApprove"`
		Publish     []store.PublishRequest `json:"publish"`
		CallbackURL string                 `json:"callbackUrl"`
		Output      string                 `json:"output"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if in.Kind == "" {
		in.Kind = "reel"
	}
	if err := checkOutput(in.Output); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := checkVideoOptions(in.Kind, in.Format, in.Style); err != nil {
		fail(w, 400, err.Error())
		return
	}
	if in.CallbackURL != "" {
		if err := checkHookURL(in.CallbackURL); err != nil {
			fail(w, 400, "callbackUrl: "+err.Error())
			return
		}
	}
	for _, p := range in.Publish {
		if _, err := s.st.Account(p.AccountID); err != nil {
			fail(w, 400, "publish: account "+p.AccountID+" not found")
			return
		}
	}
	// Find or create the project.
	var p *store.Project
	if in.Project != "" {
		var err error
		if p, err = s.st.Project(in.Project); err != nil {
			errCode(w, err)
			return
		}
	} else {
		name := strings.TrimSpace(in.ProjectName)
		if name == "" {
			fail(w, 400, `give "project" (an id) or "projectName"`)
			return
		}
		for _, x := range s.st.Projects() {
			if strings.EqualFold(x.Name, name) {
				p = x
				break
			}
		}
		if p == nil {
			var err error
			if p, err = s.st.CreateProject(name); err != nil {
				errCode(w, err)
				return
			}
		}
	}
	if in.Brand != nil {
		if _, err := s.st.UpdateProject(p.ID, func(pp *store.Project) error { mergeBrand(&pp.Brand, *in.Brand); return nil }); err != nil {
			errCode(w, err)
			return
		}
	}
	for _, src := range in.Sources {
		switch {
		case strings.TrimSpace(src.URL) != "":
			title, text, err := ingest.FetchURL(r.Context(), src.URL)
			if err != nil {
				fail(w, 400, "source "+src.URL+": "+err.Error())
				return
			}
			if _, err := s.st.AddSource(p.ID, title, "url", src.URL, text); err != nil {
				errCode(w, err)
				return
			}
		case strings.TrimSpace(src.Text) != "":
			t := strings.TrimSpace(src.Title)
			if t == "" {
				t = "API notes"
			}
			if _, err := s.st.AddSource(p.ID, t, "text", "", src.Text); err != nil {
				errCode(w, err)
				return
			}
		}
	}
	v, err := s.st.CreateVideo(p.ID, store.NewVideo{Kind: in.Kind, Brief: strings.TrimSpace(in.Brief), Format: in.Format, Style: cleanStyle(in.Style),
		Origin: "api", AutoApprove: in.AutoApprove, AutoPublish: in.Publish, CallbackURL: in.CallbackURL, Output: in.Output})
	if err != nil {
		errCode(w, err)
		return
	}
	s.run.EnqueuePlan(v.ID)
	writeJSON(w, 202, s.run.Summary(v))
}

func (s *Server) v1GetVideo(w http.ResponseWriter, r *http.Request) {
	v, err := s.st.Video(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	out := s.run.Summary(v)
	out["guard"] = v.Guard
	out["aiCheck"] = v.AICheck
	out["plan"] = v.Plan
	out["progress"] = v.Progress
	writeJSON(w, 200, out)
}

func (s *Server) v1Approve(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Render bool `json:"render"`
	}
	_ = decode(r, &in)
	v, err := s.run.Approve(r.PathValue("id"))
	if err != nil {
		errCode(w, err)
		return
	}
	if in.Render {
		if err := s.run.EnqueueRender(v.ID); err != nil {
			errCode(w, err)
			return
		}
		v, _ = s.st.Video(v.ID)
	}
	writeJSON(w, 200, s.run.Summary(v))
}

// githubHook turns a published GitHub release into a release video plan.
// Add <public address>/api/v1/hooks/github/<projectId> as a webhook in the
// repository (content type application/json, the GitHub secret from
// Integrations, "Releases" events). Optional query: ?autoApprove=1&publish=acc_1,acc_2
func (s *Server) githubHook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		fail(w, 400, "could not read body")
		return
	}
	secret := s.st.Integrations().GitHubSecret
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(r.Header.Get("X-Hub-Signature-256"))) {
		fail(w, 401, "signature does not match the GitHub secret in Integrations")
		return
	}
	switch r.Header.Get("X-GitHub-Event") {
	case "ping":
		writeJSON(w, 200, map[string]string{"ok": "pong"})
		return
	case "release":
	default:
		writeJSON(w, 202, map[string]string{"ignored": "only release events make videos"})
		return
	}
	var ev struct {
		Action  string `json:"action"`
		Release struct {
			TagName    string `json:"tag_name"`
			Name       string `json:"name"`
			Body       string `json:"body"`
			Draft      bool   `json:"draft"`
			Prerelease bool   `json:"prerelease"`
			HTMLURL    string `json:"html_url"`
		} `json:"release"`
	}
	if err := json.Unmarshal(body, &ev); err != nil {
		fail(w, 400, "not a GitHub release payload")
		return
	}
	if ev.Action != "published" || ev.Release.Draft {
		writeJSON(w, 202, map[string]string{"ignored": "only published releases make videos"})
		return
	}
	p, err := s.st.Project(r.PathValue("project"))
	if err != nil {
		errCode(w, err)
		return
	}
	text := fmt.Sprintf("## %s %s\n\n%s\n", ev.Release.TagName, ev.Release.Name, ev.Release.Body)
	if _, err := s.st.AddSource(p.ID, "GitHub release "+ev.Release.TagName, "text", ev.Release.HTMLURL, text); err != nil {
		errCode(w, err)
		return
	}
	var pubs []store.PublishRequest
	for _, id := range strings.Split(r.URL.Query().Get("publish"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			if _, err := s.st.Account(id); err == nil {
				pubs = append(pubs, store.PublishRequest{AccountID: id})
			}
		}
	}
	v, err := s.st.CreateVideo(p.ID, store.NewVideo{Kind: "release", Brief: "release " + ev.Release.TagName, Origin: "github",
		AutoApprove: r.URL.Query().Get("autoApprove") == "1", AutoPublish: pubs})
	if err != nil {
		errCode(w, err)
		return
	}
	s.run.EnqueuePlan(v.ID)
	writeJSON(w, 202, s.run.Summary(v))
}

// ---------------------------------------------------------------------------
// Studio steps: storyboard, visual fix, voice-over

func (s *Server) makeStoryboard(w http.ResponseWriter, r *http.Request) {
	if err := s.run.Storyboard(r.PathValue("id")); err != nil {
		errCode(w, err)
		return
	}
	v, _ := s.st.Video(r.PathValue("id"))
	writeJSON(w, 202, v)
}

func (s *Server) fixVideo(w http.ResponseWriter, r *http.Request) {
	if err := s.run.Fix(r.Context(), r.PathValue("id")); err != nil {
		errCode(w, err)
		return
	}
	v, _ := s.st.Video(r.PathValue("id"))
	writeJSON(w, 202, v)
}

func (s *Server) makeVoiceOver(w http.ResponseWriter, r *http.Request) {
	if err := s.run.VoiceOver(r.PathValue("id")); err != nil {
		errCode(w, err)
		return
	}
	v, _ := s.st.Video(r.PathValue("id"))
	writeJSON(w, 202, v)
}
