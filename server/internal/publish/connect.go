package publish

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// OAuth sign-in with the owner's own apps. The owner registers an app with
// each platform, adds <public address>/api/oauth/<provider>/callback as its
// redirect address, and pastes the app's id and secret into Integrations.

var (
	FacebookDialog = "https://www.facebook.com"
	GoogleAuth     = "https://accounts.google.com/o/oauth2/v2/auth"
	TikTokAuth     = "https://www.tiktok.com/v2/auth/authorize/"
)

var metaScopes = []string{
	"pages_show_list", "pages_read_engagement", "pages_manage_posts", "business_management",
	"instagram_basic", "instagram_content_publish",
}

// Providers lists the OAuth sign-ins.
var Providers = map[string]string{
	"meta":   "Facebook Pages and the Instagram accounts linked to them",
	"google": "YouTube channels",
	"tiktok": "TikTok accounts",
}

// StartURL is the platform's sign-in page.
func StartURL(provider string, apps store.Apps, redirect, state string) (string, error) {
	switch provider {
	case "meta":
		if apps.MetaAppID == "" || apps.MetaAppSecret == "" {
			return "", errors.New("add your Meta app id and secret in Integrations first")
		}
		q := url.Values{"client_id": {apps.MetaAppID}, "redirect_uri": {redirect}, "state": {state}, "response_type": {"code"}, "scope": {strings.Join(metaScopes, ",")}}
		return fmt.Sprintf("%s/%s/dialog/oauth?%s", FacebookDialog, GraphVersion, q.Encode()), nil
	case "google":
		if apps.GoogleClientID == "" || apps.GoogleClientSecret == "" {
			return "", errors.New("add your Google OAuth client id and secret in Integrations first")
		}
		q := url.Values{
			"client_id": {apps.GoogleClientID}, "redirect_uri": {redirect}, "state": {state}, "response_type": {"code"},
			"scope":       {"https://www.googleapis.com/auth/youtube.upload https://www.googleapis.com/auth/youtube.readonly"},
			"access_type": {"offline"}, "prompt": {"consent"}, "include_granted_scopes": {"true"},
		}
		return GoogleAuth + "?" + q.Encode(), nil
	case "tiktok":
		if apps.TikTokClientKey == "" || apps.TikTokClientSecret == "" {
			return "", errors.New("add your TikTok client key and secret in Integrations first")
		}
		q := url.Values{"client_key": {apps.TikTokClientKey}, "redirect_uri": {redirect}, "state": {state}, "response_type": {"code"}, "scope": {"user.info.basic,video.publish"}}
		return TikTokAuth + "?" + q.Encode(), nil
	}
	return "", fmt.Errorf("unknown provider %q", provider)
}

// Complete swaps the callback code for tokens and returns the accounts the
// sign-in gives access to. Tokens in the result are plain text.
func (p *Poster) Complete(ctx context.Context, provider string, apps store.Apps, redirect, code string) ([]store.Account, error) {
	switch provider {
	case "meta":
		return p.completeMeta(ctx, apps, redirect, code)
	case "google":
		return p.completeGoogle(ctx, apps, redirect, code)
	case "tiktok":
		return p.completeTikTok(ctx, apps, redirect, code)
	}
	return nil, fmt.Errorf("unknown provider %q", provider)
}

func (p *Poster) getJSON(ctx context.Context, u, bearer string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	return p.do(req, out)
}

func (p *Poster) completeMeta(ctx context.Context, apps store.Apps, redirect, code string) ([]store.Account, error) {
	base := fmt.Sprintf("%s/%s", GraphBase, GraphVersion)
	var short struct {
		AccessToken string `json:"access_token"`
	}
	q := url.Values{"client_id": {apps.MetaAppID}, "client_secret": {apps.MetaAppSecret}, "redirect_uri": {redirect}, "code": {code}}
	if err := p.getJSON(ctx, base+"/oauth/access_token?"+q.Encode(), "", &short); err != nil {
		return nil, fmt.Errorf("Meta sign-in: %w", err)
	}
	// A long-lived user token makes Page tokens that do not expire.
	var long struct {
		AccessToken string `json:"access_token"`
	}
	q = url.Values{"grant_type": {"fb_exchange_token"}, "client_id": {apps.MetaAppID}, "client_secret": {apps.MetaAppSecret}, "fb_exchange_token": {short.AccessToken}}
	if err := p.getJSON(ctx, base+"/oauth/access_token?"+q.Encode(), "", &long); err != nil {
		return nil, fmt.Errorf("Meta long-lived token: %w", err)
	}
	var pages struct {
		Data []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			AccessToken string `json:"access_token"`
			IG          *struct {
				ID       string `json:"id"`
				Username string `json:"username"`
			} `json:"instagram_business_account"`
		} `json:"data"`
	}
	q = url.Values{"fields": {"id,name,access_token,instagram_business_account{id,username}"}, "limit": {"100"}, "access_token": {long.AccessToken}}
	if err := p.getJSON(ctx, base+"/me/accounts?"+q.Encode(), "", &pages); err != nil {
		return nil, fmt.Errorf("Meta pages: %w", err)
	}
	var out []store.Account
	for _, pg := range pages.Data {
		out = append(out, store.Account{Platform: "facebook", Name: pg.Name, ExternalID: pg.ID, Token: pg.AccessToken})
		if pg.IG != nil && pg.IG.ID != "" {
			name := pg.IG.Username
			if name == "" {
				name = pg.Name + " (Instagram)"
			}
			out = append(out, store.Account{Platform: "instagram", Name: "@" + strings.TrimPrefix(name, "@"), ExternalID: pg.IG.ID, Token: pg.AccessToken})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("this Facebook login manages no Pages; add a Page (and link Instagram to it) first")
	}
	return out, nil
}

func (p *Poster) completeGoogle(ctx context.Context, apps store.Apps, redirect, code string) ([]store.Account, error) {
	req, err := postForm(ctx, GoogleToken, url.Values{
		"code": {code}, "client_id": {apps.GoogleClientID}, "client_secret": {apps.GoogleClientSecret},
		"redirect_uri": {redirect}, "grant_type": {"authorization_code"},
	})
	if err != nil {
		return nil, err
	}
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := p.do(req, &tok); err != nil {
		return nil, fmt.Errorf("Google sign-in: %w", err)
	}
	var ch struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	if err := p.getJSON(ctx, YouTubeAPI+"/youtube/v3/channels?part=snippet&mine=true", tok.AccessToken, &ch); err != nil {
		return nil, fmt.Errorf("YouTube channel: %w", err)
	}
	if len(ch.Items) == 0 {
		return nil, errors.New("this Google account has no YouTube channel")
	}
	exp := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	return []store.Account{{Platform: "youtube", Name: ch.Items[0].Snippet.Title, ExternalID: ch.Items[0].ID,
		Token: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresAt: &exp, Options: map[string]string{"privacy": "public"}}}, nil
}

func (p *Poster) completeTikTok(ctx context.Context, apps store.Apps, redirect, code string) ([]store.Account, error) {
	req, err := postForm(ctx, TikTokAPI+"/v2/oauth/token/", url.Values{
		"client_key": {apps.TikTokClientKey}, "client_secret": {apps.TikTokClientSecret}, "code": {code},
		"grant_type": {"authorization_code"}, "redirect_uri": {redirect},
	})
	if err != nil {
		return nil, err
	}
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		OpenID       string `json:"open_id"`
		ExpiresIn    int    `json:"expires_in"`
		Error        string `json:"error"`
		Description  string `json:"error_description"`
	}
	if err := p.do(req, &tok); err != nil {
		return nil, fmt.Errorf("TikTok sign-in: %w", err)
	}
	if tok.AccessToken == "" {
		return nil, fmt.Errorf("TikTok sign-in: %s %s", tok.Error, tok.Description)
	}
	name := "TikTok account"
	var info struct {
		Data struct {
			User struct {
				DisplayName string `json:"display_name"`
			} `json:"user"`
		} `json:"data"`
	}
	if p.getJSON(ctx, TikTokAPI+"/v2/user/info/?fields=open_id,display_name", tok.AccessToken, &info) == nil && info.Data.User.DisplayName != "" {
		name = info.Data.User.DisplayName
	}
	exp := time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	return []store.Account{{Platform: "tiktok", Name: name, ExternalID: tok.OpenID, Token: tok.AccessToken, RefreshToken: tok.RefreshToken,
		ExpiresAt: &exp, Options: map[string]string{"privacy": "SELF_ONLY", "aiLabel": "true"}}}, nil
}
