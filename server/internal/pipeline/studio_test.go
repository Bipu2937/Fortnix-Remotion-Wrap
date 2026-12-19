package pipeline

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/planner"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

func TestWordsFromAlignment(t *testing.T) {
	chars := []string{"H", "i", " ", "t", "h", "e", "r", "e", "."}
	starts := []float64{0, .1, .2, .3, .4, .5, .6, .7, .8}
	ends := []float64{.1, .2, .3, .4, .5, .6, .7, .8, .9}
	w := wordsFromAlignment(chars, starts, ends)
	if len(w) != 2 || w[0].W != "Hi" || w[1].W != "there." || w[1].Start != .3 || w[1].End != .9 {
		t.Fatalf("%+v", w)
	}
}

func TestVoiceOverAddsNarration(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("xi-api-key") != "el-key" {
			t.Errorf("key header %q", r.Header.Get("xi-api-key"))
		}
		var in struct{ Text string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		var chars []string
		var st, en []float64
		for i, c := range in.Text {
			chars = append(chars, string(c))
			st = append(st, float64(i)*0.05)
			en = append(en, float64(i+1)*0.05)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"audio_base64": base64.StdEncoding.EncodeToString([]byte("mp3")),
			"alignment": map[string]any{"characters": chars, "character_start_times_seconds": st, "character_end_times_seconds": en}})
	}))
	defer fake.Close()
	ElevenLabsAPI = fake.URL
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSettings(store.Settings{ElevenLabsAPIKey: "el-key"}); err != nil {
		t.Fatal(err)
	}
	p, _ := st.CreateProject("x")
	v, _ := st.CreateVideo(p.ID, store.NewVideo{Kind: "reel"})
	_, _ = st.UpdateVideo(v.ID, func(v *store.Video) error {
		v.Status = store.StatusPlanned
		v.Plan = json.RawMessage(`{"title":"T","scenes":[{"headline":"H","voiceover":"Clock on from a phone."},{"headline":"No voice"}]}`)
		return nil
	})
	r := New(Config{}, st)
	if err := r.VoiceOver(v.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		if x, _ := st.Video(v.ID); x.VoiceOver.Status != "generating" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	x, _ := st.Video(v.ID)
	if x.VoiceOver.Status != "ready" {
		t.Fatalf("status %+v", x.VoiceOver)
	}
	var plan map[string]any
	_ = json.Unmarshal(x.Plan, &plan)
	sc := plan["scenes"].([]any)[0].(map[string]any)
	nar := sc["narration"].(map[string]any)
	if nar["audio"] != "video:vo-01.mp3" || len(nar["words"].([]any)) != 5 {
		t.Fatalf("narration %v", nar)
	}
	if _, err := os.Stat(filepath.Join(st.VideoDir(v.ID), "vo-01.mp3")); err != nil {
		t.Fatal(err)
	}
	// The narration survives a re-check while the text is the same, and goes when it changes.
	var props map[string]any
	_ = json.Unmarshal(x.Plan, &props)
	kept := planner.Normalise(props, planner.Request{Kind: "reel"})
	if _, ok := kept["scenes"].([]map[string]any)[0]["narration"]; !ok {
		t.Fatal("narration dropped for unchanged text")
	}
	props["scenes"].([]any)[0].(map[string]any)["voiceover"] = "Something else."
	changed := planner.Normalise(props, planner.Request{Kind: "reel"})
	if _, ok := changed["scenes"].([]map[string]any)[0]["narration"]; ok {
		t.Fatal("stale narration kept after the text changed")
	}
}

type fakeVision struct{ got int }

func (f *fakeVision) CompleteWithImages(ctx context.Context, system, user string, jpegs [][]byte) (string, error) {
	f.got = len(jpegs)
	return `{"ok": false, "issues": [{"frame": 2, "problem": "headline runs off the right edge", "fix": "shorten the headline"}]}`, nil
}

func TestVisualCheckParsesIssues(t *testing.T) {
	fv := &fakeVision{}
	vc, err := planner.VisualCheck(context.Background(), fv, []string{"Cover", "Scene 1: feature"}, [][]byte{{1}, {2}}, "portrait")
	if err != nil {
		t.Fatal(err)
	}
	if fv.got != 2 || vc.OK || len(vc.Issues) != 1 || vc.Issues[0].Label != "Scene 1: feature" {
		t.Fatalf("%+v", vc)
	}
}
