// Package hooks delivers signed event notifications to webhooks the owner
// registered, and to a video's own callbackUrl.
//
// Each request is a JSON POST with these headers:
//
//	X-Fnx-Event:     video.rendered
//	X-Fnx-Delivery:  dlv_...
//	X-Fnx-Signature: t=<unix seconds>,v1=<hex HMAC-SHA256 of "<t>.<body>">
//
// Delivery is retried after 10 s and 60 s when the receiver does not answer
// with a 2xx status.
package hooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// Event is the JSON body of every delivery.
type Event struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	CreatedAt time.Time      `json:"createdAt"`
	Data      map[string]any `json:"data"`
}

type Dispatcher struct {
	St     *store.Store
	Client *http.Client
	// Delays between attempts; tests shorten them.
	Retry []time.Duration
}

func New(st *store.Store) *Dispatcher {
	return &Dispatcher{St: st, Client: &http.Client{Timeout: 15 * time.Second}, Retry: []time.Duration{10 * time.Second, 60 * time.Second}}
}

// Sign returns the X-Fnx-Signature header value for body.
func Sign(secret string, t int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(m, "%d.", t)
	m.Write(body)
	return fmt.Sprintf("t=%d,v1=%s", t, hex.EncodeToString(m.Sum(nil)))
}

// Verify checks a signature header, allowing 5 minutes of clock skew.
func Verify(secret, header string, body []byte, now time.Time) bool {
	var t int64
	var v1 string
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			t, _ = strconv.ParseInt(v, 10, 64)
		case "v1":
			v1 = v
		}
	}
	if t == 0 || v1 == "" || now.Unix()-t > 300 || t-now.Unix() > 300 {
		return false
	}
	want := Sign(secret, t, body)
	return hmac.Equal([]byte(want), []byte(fmt.Sprintf("t=%d,v1=%s", t, v1)))
}

func wants(w store.Webhook, typ string) bool {
	if !w.Active {
		return false
	}
	if len(w.Events) == 0 {
		return true
	}
	for _, e := range w.Events {
		if e == typ || e == "*" {
			return true
		}
	}
	return false
}

// Emit sends an event to every matching webhook, and to callbackURL when set.
// It returns at once; deliveries run in the background.
func (d *Dispatcher) Emit(typ string, data map[string]any, callbackURL string) {
	ev := Event{ID: store.NewID("evt"), Type: typ, CreatedAt: time.Now().UTC(), Data: data}
	body, err := json.Marshal(ev)
	if err != nil {
		return
	}
	in := d.St.Integrations()
	for _, w := range in.Webhooks {
		if wants(w, typ) {
			w := w
			go d.deliver(w.URL, w.Secret, typ, body, func(status string) {
				now := time.Now().UTC()
				_ = d.St.UpdateWebhook(w.ID, func(x *store.Webhook) { x.LastStatus, x.LastAt = status, &now })
			})
		}
	}
	if callbackURL != "" {
		go d.deliver(callbackURL, in.CallbackSecret, typ, body, nil)
	}
}

// Send delivers once, synchronously, and reports the result (for "send a test").
func (d *Dispatcher) Send(ctx context.Context, url, secret, typ string, data map[string]any) (int, error) {
	ev := Event{ID: store.NewID("evt"), Type: typ, CreatedAt: time.Now().UTC(), Data: data}
	body, _ := json.Marshal(ev)
	return d.post(ctx, url, secret, typ, body)
}

func (d *Dispatcher) post(ctx context.Context, url, secret, typ string, body []byte) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "fortnix-wrap-webhooks/1")
	req.Header.Set("X-Fnx-Event", typ)
	req.Header.Set("X-Fnx-Delivery", store.NewID("dlv"))
	req.Header.Set("X-Fnx-Signature", Sign(secret, time.Now().Unix(), body))
	res, err := d.Client.Do(req)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}

func (d *Dispatcher) deliver(url, secret, typ string, body []byte, done func(string)) {
	var status string
	for attempt := 0; attempt <= len(d.Retry); attempt++ {
		if attempt > 0 {
			time.Sleep(d.Retry[attempt-1])
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		code, err := d.post(ctx, url, secret, typ, body)
		cancel()
		if err != nil {
			status = "error: " + err.Error()
		} else {
			status = strconv.Itoa(code)
			if code >= 200 && code < 300 {
				break
			}
		}
		if attempt == len(d.Retry) {
			log.Printf("webhook %s: %s gave up after %d attempts (%s)", typ, url, attempt+1, status)
		}
	}
	if done != nil {
		done(status)
	}
}
