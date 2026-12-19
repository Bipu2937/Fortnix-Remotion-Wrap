package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Integrations holds API keys, outgoing webhooks, connected social accounts
// and the OAuth app credentials the owner registered with each platform.
// It lives in data/integrations.json (mode 0600). Tokens and secrets are
// encrypted with a key from FNX_SECRET_KEY, or data/secret.key when that is
// not set, so a copy of the JSON file alone does not leak them.
type Integrations struct {
	APIKeys  []APIKey  `json:"apiKeys"`
	Webhooks []Webhook `json:"webhooks"`
	Accounts []Account `json:"accounts"`
	Apps     Apps      `json:"apps"`
	// Signs callbacks sent to a video's callbackUrl.
	CallbackSecret string `json:"callbackSecret"`
	// Verifies GitHub release webhooks (X-Hub-Signature-256).
	GitHubSecret string `json:"githubSecret"`
}

type APIKey struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"` // first characters, to recognise it
	Hash      string     `json:"hash"`   // sha256 of the full key
	CreatedAt time.Time  `json:"createdAt"`
	LastUsed  *time.Time `json:"lastUsed,omitempty"`
}

// Events a webhook can subscribe to.
var Events = []string{
	"video.planned", "video.blocked", "video.failed", "video.approved",
	"video.rendered", "video.render_failed", "video.published", "video.publish_failed",
}

type Webhook struct {
	ID         string     `json:"id"`
	URL        string     `json:"url"`
	Events     []string   `json:"events"` // empty means all
	Secret     string     `json:"secret"` // encrypted
	Active     bool       `json:"active"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastStatus string     `json:"lastStatus,omitempty"`
	LastAt     *time.Time `json:"lastAt,omitempty"`
}

// Account is one connected place to publish: a Facebook Page, an Instagram
// professional account, a YouTube channel, a TikTok account, or a webhook
// to an automation tool (Zapier, Make, n8n, Buffer...).
type Account struct {
	ID           string            `json:"id"`
	Platform     string            `json:"platform"` // facebook, instagram, youtube, tiktok, webhook
	Name         string            `json:"name"`
	ExternalID   string            `json:"externalId,omitempty"` // page id, IG user id, channel id, open_id
	Token        string            `json:"token,omitempty"`      // encrypted
	RefreshToken string            `json:"refreshToken,omitempty"`
	ExpiresAt    *time.Time        `json:"expiresAt,omitempty"`
	Options      map[string]string `json:"options,omitempty"` // privacy, url, etc.
	AutoPublish  bool              `json:"autoPublish"`
	CreatedAt    time.Time         `json:"createdAt"`
}

// Apps are the OAuth apps the owner registered with each platform.
type Apps struct {
	MetaAppID          string `json:"metaAppId,omitempty"`
	MetaAppSecret      string `json:"metaAppSecret,omitempty"` // encrypted
	GoogleClientID     string `json:"googleClientId,omitempty"`
	GoogleClientSecret string `json:"googleClientSecret,omitempty"` // encrypted
	TikTokClientKey    string `json:"tiktokClientKey,omitempty"`
	TikTokClientSecret string `json:"tiktokClientSecret,omitempty"` // encrypted
}

type integrationsStore struct {
	mu   sync.Mutex
	path string
	key  []byte
	data Integrations
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func loadKey(dir string) ([]byte, error) {
	if k := strings.TrimSpace(os.Getenv("FNX_SECRET_KEY")); k != "" {
		sum := sha256.Sum256([]byte(k))
		return sum[:], nil
	}
	path := filepath.Join(dir, "secret.key")
	if b, err := os.ReadFile(path); err == nil {
		raw, err := hex.DecodeString(strings.TrimSpace(string(b)))
		if err == nil && len(raw) == 32 {
			return raw, nil
		}
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(hex.EncodeToString(k)), 0o600); err != nil {
		return nil, err
	}
	return k, nil
}

func (s *Store) openIntegrations() error {
	key, err := loadKey(s.dir)
	if err != nil {
		return err
	}
	is := &integrationsStore{path: filepath.Join(s.dir, "integrations.json"), key: key}
	if b, err := os.ReadFile(is.path); err == nil {
		if err := json.Unmarshal(b, &is.data); err != nil {
			return err
		}
	}
	changed := false
	if is.data.CallbackSecret == "" {
		is.data.CallbackSecret, changed = is.seal(randomHex(24)), true
	}
	if is.data.GitHubSecret == "" {
		is.data.GitHubSecret, changed = is.seal(randomHex(20)), true
	}
	s.integ = is
	if changed {
		return is.save()
	}
	return nil
}

func (is *integrationsStore) save() error { return writeJSON(is.path, is.data, 0o600) }

// seal encrypts a secret for storage. Empty stays empty.
func (is *integrationsStore) seal(plain string) string {
	if plain == "" {
		return ""
	}
	block, _ := aes.NewCipher(is.key)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	return "enc:" + base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil))
}

func (is *integrationsStore) open(sealed string) string {
	if !strings.HasPrefix(sealed, "enc:") {
		return sealed
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(sealed, "enc:"))
	if err != nil {
		return ""
	}
	block, _ := aes.NewCipher(is.key)
	gcm, _ := cipher.NewGCM(block)
	if len(raw) < gcm.NonceSize() {
		return ""
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return ""
	}
	return string(plain)
}

// Integrations returns a copy with every secret decrypted. Callers must not
// send it to a browser as is; the API masks secrets.
func (s *Store) Integrations() Integrations {
	is := s.integ
	is.mu.Lock()
	defer is.mu.Unlock()
	d := cloneIntegrations(is.data)
	d.CallbackSecret = is.open(d.CallbackSecret)
	d.GitHubSecret = is.open(d.GitHubSecret)
	d.Apps.MetaAppSecret = is.open(d.Apps.MetaAppSecret)
	d.Apps.GoogleClientSecret = is.open(d.Apps.GoogleClientSecret)
	d.Apps.TikTokClientSecret = is.open(d.Apps.TikTokClientSecret)
	for i := range d.Webhooks {
		d.Webhooks[i].Secret = is.open(d.Webhooks[i].Secret)
	}
	for i := range d.Accounts {
		d.Accounts[i].Token = is.open(d.Accounts[i].Token)
		d.Accounts[i].RefreshToken = is.open(d.Accounts[i].RefreshToken)
	}
	return d
}

func cloneIntegrations(d Integrations) Integrations {
	out := d
	out.APIKeys = append([]APIKey(nil), d.APIKeys...)
	out.Webhooks = append([]Webhook(nil), d.Webhooks...)
	out.Accounts = make([]Account, len(d.Accounts))
	for i, a := range d.Accounts {
		a.Options = copyMap(a.Options)
		out.Accounts[i] = a
	}
	return out
}

func copyMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	o := make(map[string]string, len(m))
	for k, v := range m {
		o[k] = v
	}
	return o
}

func (s *Store) updateInteg(fn func(is *integrationsStore) error) error {
	is := s.integ
	is.mu.Lock()
	defer is.mu.Unlock()
	if err := fn(is); err != nil {
		return err
	}
	return is.save()
}

// ---- API keys ----

func hashKey(k string) string {
	sum := sha256.Sum256([]byte(k))
	return hex.EncodeToString(sum[:])
}

// CreateAPIKey returns the new key once; only its hash is stored.
func (s *Store) CreateAPIKey(name string) (APIKey, string, error) {
	full := "fnx_" + randomHex(24)
	k := APIKey{ID: NewID("key"), Name: strings.TrimSpace(name), Prefix: full[:10], Hash: hashKey(full), CreatedAt: time.Now().UTC()}
	if k.Name == "" {
		k.Name = "API key"
	}
	err := s.updateInteg(func(is *integrationsStore) error {
		is.data.APIKeys = append(is.data.APIKeys, k)
		return nil
	})
	return k, full, err
}

// CheckAPIKey reports whether k is a live API key, and records its use.
func (s *Store) CheckAPIKey(k string) bool {
	if !strings.HasPrefix(k, "fnx_") {
		return false
	}
	h := hashKey(k)
	is := s.integ
	is.mu.Lock()
	defer is.mu.Unlock()
	for i := range is.data.APIKeys {
		if hmac.Equal([]byte(is.data.APIKeys[i].Hash), []byte(h)) {
			now := time.Now().UTC()
			last := is.data.APIKeys[i].LastUsed
			is.data.APIKeys[i].LastUsed = &now
			if last == nil || now.Sub(*last) > time.Minute {
				_ = is.save()
			}
			return true
		}
	}
	return false
}

func (s *Store) DeleteAPIKey(id string) error {
	return s.updateInteg(func(is *integrationsStore) error {
		for i, k := range is.data.APIKeys {
			if k.ID == id {
				is.data.APIKeys = append(is.data.APIKeys[:i], is.data.APIKeys[i+1:]...)
				return nil
			}
		}
		return ErrNotFound
	})
}

// ---- webhooks ----

func (s *Store) CreateWebhook(url string, events []string) (Webhook, string, error) {
	secret := "whsec_" + randomHex(20)
	w := Webhook{ID: NewID("whk"), URL: url, Events: events, Active: true, CreatedAt: time.Now().UTC()}
	err := s.updateInteg(func(is *integrationsStore) error {
		stored := w
		stored.Secret = is.seal(secret)
		is.data.Webhooks = append(is.data.Webhooks, stored)
		return nil
	})
	return w, secret, err
}

func (s *Store) UpdateWebhook(id string, fn func(w *Webhook)) error {
	return s.updateInteg(func(is *integrationsStore) error {
		for i := range is.data.Webhooks {
			if is.data.Webhooks[i].ID == id {
				fn(&is.data.Webhooks[i])
				return nil
			}
		}
		return ErrNotFound
	})
}

func (s *Store) DeleteWebhook(id string) error {
	return s.updateInteg(func(is *integrationsStore) error {
		for i, w := range is.data.Webhooks {
			if w.ID == id {
				is.data.Webhooks = append(is.data.Webhooks[:i], is.data.Webhooks[i+1:]...)
				return nil
			}
		}
		return ErrNotFound
	})
}

// ---- accounts ----

// SaveAccount adds or replaces an account (matched by platform and external
// id when it has one). Token and RefreshToken are plain text here.
func (s *Store) SaveAccount(a Account) (Account, error) {
	err := s.updateInteg(func(is *integrationsStore) error {
		a.Token = is.seal(a.Token)
		a.RefreshToken = is.seal(a.RefreshToken)
		for i, x := range is.data.Accounts {
			if x.ID == a.ID || (a.ExternalID != "" && x.Platform == a.Platform && x.ExternalID == a.ExternalID) {
				a.ID, a.CreatedAt, a.AutoPublish = x.ID, x.CreatedAt, x.AutoPublish || a.AutoPublish
				if a.Options == nil {
					a.Options = x.Options
				}
				is.data.Accounts[i] = a
				return nil
			}
		}
		if a.ID == "" {
			a.ID = NewID("acc")
		}
		a.CreatedAt = time.Now().UTC()
		is.data.Accounts = append(is.data.Accounts, a)
		return nil
	})
	return a, err
}

func (s *Store) Account(id string) (Account, error) {
	for _, a := range s.Integrations().Accounts {
		if a.ID == id {
			return a, nil
		}
	}
	return Account{}, ErrNotFound
}

// UpdateAccount changes an account's non-secret fields, or its tokens when
// fn sets them (plain text).
func (s *Store) UpdateAccount(id string, fn func(a *Account)) error {
	return s.updateInteg(func(is *integrationsStore) error {
		for i := range is.data.Accounts {
			if is.data.Accounts[i].ID == id {
				a := is.data.Accounts[i]
				a.Token, a.RefreshToken = is.open(a.Token), is.open(a.RefreshToken)
				fn(&a)
				a.Token, a.RefreshToken = is.seal(a.Token), is.seal(a.RefreshToken)
				is.data.Accounts[i] = a
				return nil
			}
		}
		return ErrNotFound
	})
}

func (s *Store) DeleteAccount(id string) error {
	return s.updateInteg(func(is *integrationsStore) error {
		for i, a := range is.data.Accounts {
			if a.ID == id {
				is.data.Accounts = append(is.data.Accounts[:i], is.data.Accounts[i+1:]...)
				return nil
			}
		}
		return ErrNotFound
	})
}

// ---- apps ----

// SaveApps stores OAuth app credentials. Empty secrets keep the old value.
func (s *Store) SaveApps(a Apps) error {
	return s.updateInteg(func(is *integrationsStore) error {
		cur := is.data.Apps
		cur.MetaAppID, cur.GoogleClientID, cur.TikTokClientKey = a.MetaAppID, a.GoogleClientID, a.TikTokClientKey
		if a.MetaAppSecret != "" {
			cur.MetaAppSecret = is.seal(a.MetaAppSecret)
		}
		if a.GoogleClientSecret != "" {
			cur.GoogleClientSecret = is.seal(a.GoogleClientSecret)
		}
		if a.TikTokClientSecret != "" {
			cur.TikTokClientSecret = is.seal(a.TikTokClientSecret)
		}
		is.data.Apps = cur
		return nil
	})
}

// RotateGitHubSecret makes a new GitHub webhook secret and returns it.
func (s *Store) RotateGitHubSecret() (string, error) {
	sec := randomHex(20)
	err := s.updateInteg(func(is *integrationsStore) error {
		is.data.GitHubSecret = is.seal(sec)
		return nil
	})
	return sec, err
}

var errBadSig = errors.New("bad signature")

// SignURL makes an expiring signature for a public media link.
func (s *Store) SignURL(videoID string, expires int64) string {
	m := hmac.New(sha256.New, s.integ.key)
	m.Write([]byte(videoID + "|" + strconv.FormatInt(expires, 10)))
	return hex.EncodeToString(m.Sum(nil))[:40]
}

// CheckURLSig verifies a public media link.
func (s *Store) CheckURLSig(videoID string, expires int64, sig string) error {
	if time.Now().Unix() > expires {
		return errors.New("link expired")
	}
	if !hmac.Equal([]byte(s.SignURL(videoID, expires)), []byte(sig)) {
		return errBadSig
	}
	return nil
}
