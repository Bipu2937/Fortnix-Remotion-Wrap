package hooks

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

func TestSignVerify(t *testing.T) {
	body := []byte(`{"a":1}`)
	now := time.Now()
	h := Sign("s3cret", now.Unix(), body)
	if !Verify("s3cret", h, body, now) {
		t.Fatal("valid signature rejected")
	}
	if Verify("other", h, body, now) || Verify("s3cret", h, []byte(`{"a":2}`), now) {
		t.Fatal("bad signature accepted")
	}
	if Verify("s3cret", h, body, now.Add(10*time.Minute)) {
		t.Fatal("old signature accepted")
	}
}

func TestDeliveryRetriesAndSigns(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var calls int32
	got := make(chan bool, 1)
	var secret string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		b, _ := io.ReadAll(r.Body)
		if n == 1 {
			w.WriteHeader(500)
			return
		}
		got <- Verify(secret, r.Header.Get("X-Fnx-Signature"), b, time.Now()) && r.Header.Get("X-Fnx-Event") == "video.rendered"
	}))
	defer srv.Close()
	_, secret, err = st.CreateWebhook(srv.URL, []string{"video.rendered"})
	if err != nil {
		t.Fatal(err)
	}
	d := New(st)
	d.Retry = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}
	d.Emit("video.planned", map[string]any{"id": "x"}, "") // not subscribed
	d.Emit("video.rendered", map[string]any{"id": "x"}, "")
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("signature or event header wrong")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no delivery")
	}
	// Wait for the delivery to record its result before the temp dir goes.
	for i := 0; i < 100; i++ {
		if w := st.Integrations().Webhooks[0]; w.LastStatus == "200" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("want 2 calls (one retry), got %d", calls)
	}
}
