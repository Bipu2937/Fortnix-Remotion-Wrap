// Package publish posts a rendered video to an account the owner connected:
// a Facebook Page, an Instagram professional account, a YouTube channel, a
// TikTok account, or a webhook to an automation tool (Zapier, Make, n8n,
// Buffer...) that posts anywhere else.
//
// Every account uses the owner's own app credentials and tokens. Nothing here
// knows any platform secret of its own.
package publish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/hooks"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// Platforms the app can post to, with what each needs.
var Platforms = map[string]string{
	"facebook":  "Facebook Page: uploads the MP4 directly with the Page's access token.",
	"instagram": "Instagram professional account: Instagram downloads the MP4 from this server's public address, so a public HTTPS address is required.",
	"youtube":   "YouTube channel: resumable upload with your Google OAuth client.",
	"tiktok":    "TikTok account: TikTok pulls the MP4 from this server's public address, which must be on a domain verified in your TikTok app.",
	"webhook":   "Any other platform: sends the video link and caption to Zapier, Make, n8n, Buffer or your own code.",
}

// Endpoints are variables so tests can point them at a fake server.
var (
	GraphVersion = envOr("FNX_META_GRAPH_VERSION", "v26.0")
	GraphBase    = "https://graph.facebook.com"
	GraphVideo   = "https://graph-video.facebook.com"
	GoogleToken  = "https://oauth2.googleapis.com/token"
	YouTubeAPI   = "https://www.googleapis.com"
	TikTokAPI    = "https://open.tiktokapis.com"
	// How often and how long to wait for Instagram and TikTok to process a video.
	PollEvery = 15 * time.Second
	PollFor   = 10 * time.Minute
)

func envOr(k, d string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return d
}

// Media is the rendered video being posted.
type Media struct {
	VideoID   string
	Path      string // local MP4
	PublicURL string // signed link the platform can download, if the server has a public address
	Title     string
	Kind      string
	Format    string
	Duration  float64
}

type Result struct {
	ExternalID string
	URL        string
}

// Poster runs one publish. Store is used to save refreshed tokens.
type Poster struct {
	St     *store.Store
	Client *http.Client
}

func New(st *store.Store) *Poster {
	return &Poster{St: st, Client: &http.Client{Timeout: 30 * time.Minute}}
}

// Publish posts m to account a with caption.
func (p *Poster) Publish(ctx context.Context, a store.Account, m Media, caption string) (Result, error) {
	switch a.Platform {
	case "facebook":
		return p.facebook(ctx, a, m, caption)
	case "instagram":
		return p.instagram(ctx, a, m, caption)
	case "youtube":
		return p.youtube(ctx, a, m, caption)
	case "tiktok":
		return p.tiktok(ctx, a, m, caption)
	case "webhook":
		return p.webhook(ctx, a, m, caption)
	}
	return Result{}, fmt.Errorf("unknown platform %q", a.Platform)
}

// ---------------------------------------------------------------------------
// helpers

type apiError struct {
	Status int
	Body   string
}

func (e *apiError) Error() string {
	b := e.Body
	if len(b) > 400 {
		b = b[:400] + "..."
	}
	return fmt.Sprintf("HTTP %d: %s", e.Status, b)
}

func (p *Poster) do(req *http.Request, out any) error {
	res, err := p.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return &apiError{res.StatusCode, metaMessage(body)}
	}
	if out != nil && len(body) > 0 {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("unexpected reply: %s", truncate(string(body), 200))
		}
	}
	return nil
}

// metaMessage pulls error.message out of Graph and Google error bodies.
func metaMessage(body []byte) string {
	var e struct {
		Error any `json:"error"`
	}
	if json.Unmarshal(body, &e) == nil {
		switch v := e.Error.(type) {
		case map[string]any:
			if m, ok := v["message"].(string); ok && m != "" {
				return m
			}
		case string:
			if v != "" {
				return v
			}
		}
	}
	return truncate(string(body), 400)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// cut shortens s to at most n characters (not bytes).
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "\u2026"
}

func postForm(ctx context.Context, u string, v url.Values) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(v.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req, nil
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func needPublic(m Media, platform string) error {
	if m.PublicURL == "" {
		return fmt.Errorf("%s downloads the video from this server, so set the public address (Settings, Public address) to an HTTPS address the internet can reach", platform)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Facebook Page

func (p *Poster) facebook(ctx context.Context, a store.Account, m Media, caption string) (Result, error) {
	if a.ExternalID == "" || a.Token == "" {
		return Result{}, errors.New("this Facebook Page has no id or access token; connect it again")
	}
	f, err := os.Open(m.Path)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		err := func() error {
			for k, v := range map[string]string{"access_token": a.Token, "description": caption, "title": cut(m.Title, 250)} {
				if err := mw.WriteField(k, v); err != nil {
					return err
				}
			}
			part, err := mw.CreateFormFile("source", filepath.Base(m.Path))
			if err != nil {
				return err
			}
			if _, err := io.Copy(part, f); err != nil {
				return err
			}
			return mw.Close()
		}()
		pw.CloseWithError(err)
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/%s/%s/videos", GraphVideo, GraphVersion, url.PathEscape(a.ExternalID)), pr)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	var out struct {
		ID string `json:"id"`
	}
	if err := p.do(req, &out); err != nil {
		return Result{}, fmt.Errorf("Facebook: %w", err)
	}
	return Result{ExternalID: out.ID, URL: "https://www.facebook.com/watch/?v=" + out.ID}, nil
}

// ---------------------------------------------------------------------------
// Instagram (Reels via the Instagram Graph API with Facebook Login)

func (p *Poster) instagram(ctx context.Context, a store.Account, m Media, caption string) (Result, error) {
	if err := needPublic(m, "Instagram"); err != nil {
		return Result{}, err
	}
	if a.ExternalID == "" || a.Token == "" {
		return Result{}, errors.New("this Instagram account has no id or access token; connect it again")
	}
	base := fmt.Sprintf("%s/%s", GraphBase, GraphVersion)
	v := url.Values{
		"media_type":    {"REELS"},
		"video_url":     {m.PublicURL},
		"caption":       {cut(caption, 2200)},
		"share_to_feed": {"true"},
		"access_token":  {a.Token},
	}
	req, err := postForm(ctx, fmt.Sprintf("%s/%s/media", base, url.PathEscape(a.ExternalID)), v)
	if err != nil {
		return Result{}, err
	}
	var container struct {
		ID string `json:"id"`
	}
	if err := p.do(req, &container); err != nil {
		return Result{}, fmt.Errorf("Instagram (create container): %w", err)
	}
	deadline := time.Now().Add(PollFor)
	for {
		if err := sleep(ctx, PollEvery); err != nil {
			return Result{}, err
		}
		q := url.Values{"fields": {"status_code,status"}, "access_token": {a.Token}}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/%s?%s", base, url.PathEscape(container.ID), q.Encode()), nil)
		var st struct {
			StatusCode string `json:"status_code"`
			Status     string `json:"status"`
		}
		if err := p.do(req, &st); err != nil {
			return Result{}, fmt.Errorf("Instagram (status): %w", err)
		}
		if st.StatusCode == "FINISHED" {
			break
		}
		if st.StatusCode == "ERROR" || st.StatusCode == "EXPIRED" {
			return Result{}, fmt.Errorf("Instagram could not process the video (%s %s)", st.StatusCode, st.Status)
		}
		if time.Now().After(deadline) {
			return Result{}, errors.New("Instagram took too long to process the video; try again later")
		}
	}
	req, err = postForm(ctx, fmt.Sprintf("%s/%s/media_publish", base, url.PathEscape(a.ExternalID)), url.Values{"creation_id": {container.ID}, "access_token": {a.Token}})
	if err != nil {
		return Result{}, err
	}
	var pub struct {
		ID string `json:"id"`
	}
	if err := p.do(req, &pub); err != nil {
		return Result{}, fmt.Errorf("Instagram (publish): %w", err)
	}
	res := Result{ExternalID: pub.ID}
	q := url.Values{"fields": {"permalink"}, "access_token": {a.Token}}
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/%s?%s", base, url.PathEscape(pub.ID), q.Encode()), nil); err == nil {
		var pl struct {
			Permalink string `json:"permalink"`
		}
		if p.do(req, &pl) == nil {
			res.URL = pl.Permalink
		}
	}
	return res, nil
}

// ---------------------------------------------------------------------------
// YouTube

func (p *Poster) googleAccess(ctx context.Context, a store.Account) (string, error) {
	if a.Token != "" && a.ExpiresAt != nil && time.Until(*a.ExpiresAt) > 2*time.Minute {
		return a.Token, nil
	}
	if a.RefreshToken == "" {
		if a.Token != "" && a.ExpiresAt == nil {
			return a.Token, nil
		}
		return "", errors.New("the YouTube sign-in has expired; connect the channel again")
	}
	apps := p.St.Integrations().Apps
	if apps.GoogleClientID == "" || apps.GoogleClientSecret == "" {
		return "", errors.New("add your Google OAuth client id and secret in Integrations first")
	}
	req, err := postForm(ctx, GoogleToken, url.Values{
		"client_id": {apps.GoogleClientID}, "client_secret": {apps.GoogleClientSecret},
		"refresh_token": {a.RefreshToken}, "grant_type": {"refresh_token"},
	})
	if err != nil {
		return "", err
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := p.do(req, &tok); err != nil {
		return "", fmt.Errorf("Google token refresh: %w", err)
	}
	exp := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	_ = p.St.UpdateAccount(a.ID, func(x *store.Account) { x.Token, x.ExpiresAt = tok.AccessToken, &exp })
	return tok.AccessToken, nil
}

func (p *Poster) youtube(ctx context.Context, a store.Account, m Media, caption string) (Result, error) {
	token, err := p.googleAccess(ctx, a)
	if err != nil {
		return Result{}, err
	}
	privacy := a.Options["privacy"]
	if privacy != "public" && privacy != "unlisted" && privacy != "private" {
		privacy = "public"
	}
	title := cut(strings.NewReplacer("<", "", ">", "").Replace(m.Title), 100)
	if title == "" {
		title = "Video"
	}
	meta, _ := json.Marshal(map[string]any{
		"snippet": map[string]any{"title": title, "description": cut(strings.NewReplacer("<", "", ">", "").Replace(caption), 5000), "categoryId": "28"},
		"status":  map[string]any{"privacyStatus": privacy, "selfDeclaredMadeForKids": false},
	})
	fi, err := os.Stat(m.Path)
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, YouTubeAPI+"/upload/youtube/v3/videos?uploadType=resumable&part=snippet,status", bytes.NewReader(meta))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("X-Upload-Content-Type", "video/mp4")
	req.Header.Set("X-Upload-Content-Length", strconv.FormatInt(fi.Size(), 10))
	res, err := p.Client.Do(req)
	if err != nil {
		return Result{}, err
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	res.Body.Close()
	if res.StatusCode != 200 {
		return Result{}, fmt.Errorf("YouTube (start upload): %w", &apiError{res.StatusCode, metaMessage(body)})
	}
	loc := res.Header.Get("Location")
	if loc == "" {
		return Result{}, errors.New("YouTube did not return an upload address")
	}
	f, err := os.Open(m.Path)
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	put, err := http.NewRequestWithContext(ctx, http.MethodPut, loc, f)
	if err != nil {
		return Result{}, err
	}
	put.ContentLength = fi.Size()
	put.Header.Set("Content-Type", "video/mp4")
	put.Header.Set("Authorization", "Bearer "+token)
	var out struct {
		ID string `json:"id"`
	}
	if err := p.do(put, &out); err != nil {
		return Result{}, fmt.Errorf("YouTube (upload): %w", err)
	}
	return Result{ExternalID: out.ID, URL: "https://www.youtube.com/watch?v=" + out.ID}, nil
}

// ---------------------------------------------------------------------------
// TikTok (Content Posting API, direct post, PULL_FROM_URL)

type tiktokEnvelope struct {
	Data  json.RawMessage `json:"data"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (p *Poster) tiktokCall(ctx context.Context, token, path string, body any, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, TikTokAPI+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	var env tiktokEnvelope
	if err := p.do(req, &env); err != nil {
		return err
	}
	if env.Error.Code != "" && env.Error.Code != "ok" {
		return fmt.Errorf("%s: %s", env.Error.Code, env.Error.Message)
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

func (p *Poster) tiktokAccess(ctx context.Context, a store.Account) (string, error) {
	if a.Token != "" && (a.ExpiresAt == nil || time.Until(*a.ExpiresAt) > 2*time.Minute) {
		return a.Token, nil
	}
	if a.RefreshToken == "" {
		return "", errors.New("the TikTok sign-in has expired; connect the account again")
	}
	apps := p.St.Integrations().Apps
	if apps.TikTokClientKey == "" || apps.TikTokClientSecret == "" {
		return "", errors.New("add your TikTok client key and secret in Integrations first")
	}
	req, err := postForm(ctx, TikTokAPI+"/v2/oauth/token/", url.Values{
		"client_key": {apps.TikTokClientKey}, "client_secret": {apps.TikTokClientSecret},
		"grant_type": {"refresh_token"}, "refresh_token": {a.RefreshToken},
	})
	if err != nil {
		return "", err
	}
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := p.do(req, &tok); err != nil {
		return "", fmt.Errorf("TikTok token refresh: %w", err)
	}
	if tok.AccessToken == "" {
		return "", errors.New("TikTok did not return a new access token; connect the account again")
	}
	exp := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	_ = p.St.UpdateAccount(a.ID, func(x *store.Account) {
		x.Token, x.ExpiresAt = tok.AccessToken, &exp
		if tok.RefreshToken != "" {
			x.RefreshToken = tok.RefreshToken
		}
	})
	return tok.AccessToken, nil
}

func (p *Poster) tiktok(ctx context.Context, a store.Account, m Media, caption string) (Result, error) {
	if err := needPublic(m, "TikTok"); err != nil {
		return Result{}, err
	}
	token, err := p.tiktokAccess(ctx, a)
	if err != nil {
		return Result{}, err
	}
	var info struct {
		PrivacyLevelOptions []string `json:"privacy_level_options"`
		CommentDisabled     bool     `json:"comment_disabled"`
		DuetDisabled        bool     `json:"duet_disabled"`
		StitchDisabled      bool     `json:"stitch_disabled"`
		MaxVideoSeconds     int      `json:"max_video_post_duration_sec"`
	}
	if err := p.tiktokCall(ctx, token, "/v2/post/publish/creator_info/query/", map[string]any{}, &info); err != nil {
		return Result{}, fmt.Errorf("TikTok (creator info): %w", err)
	}
	if info.MaxVideoSeconds > 0 && m.Duration > float64(info.MaxVideoSeconds) {
		return Result{}, fmt.Errorf("this TikTok account can post videos up to %d seconds; this one is %.0f", info.MaxVideoSeconds, m.Duration)
	}
	// Unaudited TikTok apps can only post privately, so SELF_ONLY is the default.
	privacy := a.Options["privacy"]
	if privacy == "" {
		privacy = "SELF_ONLY"
	}
	ok := false
	for _, o := range info.PrivacyLevelOptions {
		if o == privacy {
			ok = true
		}
	}
	if !ok && len(info.PrivacyLevelOptions) > 0 {
		return Result{}, fmt.Errorf("TikTok does not allow privacy %q for this account; it allows %s", privacy, strings.Join(info.PrivacyLevelOptions, ", "))
	}
	body := map[string]any{
		"post_info": map[string]any{
			"title":                    cut(caption, 2200),
			"privacy_level":            privacy,
			"disable_comment":          info.CommentDisabled,
			"disable_duet":             info.DuetDisabled,
			"disable_stitch":           info.StitchDisabled,
			"video_cover_timestamp_ms": 0,
			"is_aigc":                  a.Options["aiLabel"] != "false",
			"brand_organic_toggle":     a.Options["promotesOwnBusiness"] != "false",
		},
		"source_info": map[string]any{"source": "PULL_FROM_URL", "video_url": m.PublicURL},
	}
	var init struct {
		PublishID string `json:"publish_id"`
	}
	if err := p.tiktokCall(ctx, token, "/v2/post/publish/video/init/", body, &init); err != nil {
		return Result{}, fmt.Errorf("TikTok (start post): %w", err)
	}
	deadline := time.Now().Add(PollFor)
	for {
		if err := sleep(ctx, PollEvery); err != nil {
			return Result{}, err
		}
		var st struct {
			Status     string  `json:"status"`
			FailReason string  `json:"fail_reason"`
			PostIDs    []int64 `json:"publicaly_available_post_id"`
		}
		if err := p.tiktokCall(ctx, token, "/v2/post/publish/status/fetch/", map[string]any{"publish_id": init.PublishID}, &st); err != nil {
			return Result{}, fmt.Errorf("TikTok (status): %w", err)
		}
		switch st.Status {
		case "PUBLISH_COMPLETE":
			res := Result{ExternalID: init.PublishID}
			if len(st.PostIDs) > 0 {
				res.ExternalID = strconv.FormatInt(st.PostIDs[0], 10)
				res.URL = "https://www.tiktok.com/video/" + res.ExternalID
			}
			return res, nil
		case "SEND_TO_USER_INBOX":
			return Result{ExternalID: init.PublishID}, nil
		case "FAILED":
			return Result{}, fmt.Errorf("TikTok could not post the video: %s", st.FailReason)
		}
		if time.Now().After(deadline) {
			return Result{}, errors.New("TikTok took too long to process the video; check the TikTok app")
		}
	}
}

// ---------------------------------------------------------------------------
// Webhook to an automation tool

func (p *Poster) webhook(ctx context.Context, a store.Account, m Media, caption string) (Result, error) {
	target := a.Options["url"]
	if target == "" {
		return Result{}, errors.New("this webhook account has no address")
	}
	data := map[string]any{
		"video":    map[string]any{"id": m.VideoID, "title": m.Title, "kind": m.Kind, "format": m.Format, "duration": m.Duration, "url": m.PublicURL},
		"caption":  caption,
		"platform": a.Options["platform"],
		"account":  a.Name,
	}
	d := hooks.Dispatcher{Client: p.Client}
	code, err := d.Send(ctx, target, a.Token, "publish.request", data)
	if err != nil {
		return Result{}, fmt.Errorf("webhook: %w", err)
	}
	if code < 200 || code > 299 {
		return Result{}, fmt.Errorf("webhook answered HTTP %d", code)
	}
	return Result{ExternalID: "accepted"}, nil
}
