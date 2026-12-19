package publish

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

const publicURL = "https://videos.example.com/media/vid_1.mp4?sig=x"

func setup(t *testing.T, h http.HandlerFunc) (*Poster, Media) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	GraphBase, GraphVideo, GoogleToken, YouTubeAPI, TikTokAPI = srv.URL, srv.URL, srv.URL+"/token", srv.URL, srv.URL
	PollEvery, PollFor = 5*time.Millisecond, 2*time.Second
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "video.mp4")
	if err := os.WriteFile(path, []byte("fake mp4 bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	return New(st), Media{VideoID: "vid_1", Path: path, PublicURL: publicURL, Title: "Rosterly v1.4", Kind: "release", Duration: 20}
}

func TestFacebookUploadsFile(t *testing.T) {
	var gotFile, gotDesc string
	p, m := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/123/videos") {
			t.Errorf("path %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		f, _, _ := r.FormFile("source")
		b, _ := io.ReadAll(f)
		gotFile, gotDesc = string(b), r.FormValue("description")
		_, _ = w.Write([]byte(`{"id":"999"}`))
	})
	res, err := p.Publish(context.Background(), store.Account{Platform: "facebook", ExternalID: "123", Token: "page-token"}, m, "What is new")
	if err != nil {
		t.Fatal(err)
	}
	if res.ExternalID != "999" || gotFile != "fake mp4 bytes" || gotDesc != "What is new" {
		t.Fatalf("res=%v file=%q desc=%q", res, gotFile, gotDesc)
	}
}

func TestInstagramContainerFlow(t *testing.T) {
	polls := 0
	var steps []string
	p, m := setup(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		switch {
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/ig1/media"):
			if r.FormValue("media_type") != "REELS" || r.FormValue("video_url") != publicURL {
				t.Errorf("bad container request %v", r.Form)
			}
			steps = append(steps, "create")
			_, _ = w.Write([]byte(`{"id":"c1"}`))
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/c1"):
			polls++
			steps = append(steps, "poll")
			if polls < 2 {
				_, _ = w.Write([]byte(`{"status_code":"IN_PROGRESS"}`))
			} else {
				_, _ = w.Write([]byte(`{"status_code":"FINISHED"}`))
			}
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/ig1/media_publish"):
			if r.FormValue("creation_id") != "c1" {
				t.Errorf("creation_id %q", r.FormValue("creation_id"))
			}
			steps = append(steps, "publish")
			_, _ = w.Write([]byte(`{"id":"m1"}`))
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/m1"):
			_, _ = w.Write([]byte(`{"permalink":"https://www.instagram.com/reel/abc/"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	res, err := p.Publish(context.Background(), store.Account{Platform: "instagram", ExternalID: "ig1", Token: "t"}, m, "caption")
	if err != nil {
		t.Fatal(err)
	}
	if res.URL != "https://www.instagram.com/reel/abc/" || strings.Join(steps, ",") != "create,poll,poll,publish" {
		t.Fatalf("res=%v steps=%v", res, steps)
	}
}

func TestInstagramNeedsPublicAddress(t *testing.T) {
	p, m := setup(t, func(w http.ResponseWriter, r *http.Request) { t.Error("should not call the API") })
	m.PublicURL = ""
	if _, err := p.Publish(context.Background(), store.Account{Platform: "instagram", ExternalID: "ig1", Token: "t"}, m, "c"); err == nil || !strings.Contains(err.Error(), "public address") {
		t.Fatalf("want public address error, got %v", err)
	}
}

func TestTikTokPullFromURL(t *testing.T) {
	p, m := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tt" {
			t.Errorf("auth %q", r.Header.Get("Authorization"))
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/v2/post/publish/creator_info/query/":
			_, _ = w.Write([]byte(`{"data":{"privacy_level_options":["SELF_ONLY","PUBLIC_TO_EVERYONE"],"max_video_post_duration_sec":600},"error":{"code":"ok"}}`))
		case "/v2/post/publish/video/init/":
			src := body["source_info"].(map[string]any)
			post := body["post_info"].(map[string]any)
			if src["source"] != "PULL_FROM_URL" || src["video_url"] != publicURL || post["privacy_level"] != "SELF_ONLY" {
				t.Errorf("bad init %v", body)
			}
			_, _ = w.Write([]byte(`{"data":{"publish_id":"p1"},"error":{"code":"ok"}}`))
		case "/v2/post/publish/status/fetch/":
			_, _ = w.Write([]byte(`{"data":{"status":"PUBLISH_COMPLETE","publicaly_available_post_id":[7001]},"error":{"code":"ok"}}`))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	})
	res, err := p.Publish(context.Background(), store.Account{Platform: "tiktok", Token: "tt"}, m, "caption")
	if err != nil {
		t.Fatal(err)
	}
	if res.ExternalID != "7001" {
		t.Fatalf("res=%v", res)
	}
}

func TestYouTubeRefreshAndResumableUpload(t *testing.T) {
	var uploaded string
	p, m := setup(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			_ = r.ParseForm()
			if r.FormValue("grant_type") != "refresh_token" || r.FormValue("refresh_token") != "rt" {
				t.Errorf("bad refresh %v", r.Form)
			}
			_, _ = w.Write([]byte(`{"access_token":"at","expires_in":3600}`))
		case r.Method == "POST" && r.URL.Path == "/upload/youtube/v3/videos":
			if r.Header.Get("Authorization") != "Bearer at" {
				t.Errorf("auth %q", r.Header.Get("Authorization"))
			}
			w.Header().Set("Location", "http://"+r.Host+"/session/1")
			w.WriteHeader(200)
		case r.Method == "PUT" && r.URL.Path == "/session/1":
			b, _ := io.ReadAll(r.Body)
			uploaded = string(b)
			_, _ = w.Write([]byte(`{"id":"yt123"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	if err := p.St.SaveApps(store.Apps{GoogleClientID: "cid", GoogleClientSecret: "cs"}); err != nil {
		t.Fatal(err)
	}
	acc, _ := p.St.SaveAccount(store.Account{Platform: "youtube", Name: "Channel", RefreshToken: "rt"})
	acc, _ = p.St.Account(acc.ID)
	res, err := p.Publish(context.Background(), acc, m, "caption")
	if err != nil {
		t.Fatal(err)
	}
	if res.ExternalID != "yt123" || uploaded != "fake mp4 bytes" {
		t.Fatalf("res=%v uploaded=%q", res, uploaded)
	}
	if a, _ := p.St.Account(acc.ID); a.Token != "at" {
		t.Fatal("refreshed token was not saved")
	}
}

func TestMetaConnectFindsPagesAndInstagram(t *testing.T) {
	p, _ := setup(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/oauth/access_token") && r.URL.Query().Get("code") == "abc":
			_, _ = w.Write([]byte(`{"access_token":"short"}`))
		case strings.HasSuffix(r.URL.Path, "/oauth/access_token") && r.URL.Query().Get("fb_exchange_token") == "short":
			_, _ = w.Write([]byte(`{"access_token":"long"}`))
		case strings.HasSuffix(r.URL.Path, "/me/accounts") && r.URL.Query().Get("access_token") == "long":
			_, _ = w.Write([]byte(`{"data":[{"id":"p1","name":"Rosterly","access_token":"pt","instagram_business_account":{"id":"ig1","username":"rosterly"}}]}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.String())
		}
	})
	accs, err := p.Complete(context.Background(), "meta", store.Apps{MetaAppID: "a", MetaAppSecret: "s"}, "https://x/cb", "abc")
	if err != nil {
		t.Fatal(err)
	}
	if len(accs) != 2 || accs[0].Platform != "facebook" || accs[1].Platform != "instagram" || accs[1].ExternalID != "ig1" || accs[1].Token != "pt" {
		t.Fatalf("got %+v", accs)
	}
}
