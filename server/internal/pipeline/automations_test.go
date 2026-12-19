package pipeline

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

func TestNextRun(t *testing.T) {
	base := time.Date(2026, 12, 19, 10, 30, 0, 0, time.Local) // a Saturday
	d := NextRun(store.Trigger{Type: "daily", At: "09:00"}, base)
	if d == nil || d.Day() != 20 || d.Hour() != 9 {
		t.Fatalf("daily: %v", d)
	}
	d = NextRun(store.Trigger{Type: "daily", At: "11:15"}, base)
	if d == nil || d.Day() != 19 || d.Hour() != 11 || d.Minute() != 15 {
		t.Fatalf("daily later today: %v", d)
	}
	w := NextRun(store.Trigger{Type: "weekly", At: "08:00", Weekday: 1}, base)
	if w == nil || w.Weekday() != time.Monday || w.Day() != 21 {
		t.Fatalf("weekly: %v", w)
	}
	h := NextRun(store.Trigger{Type: "hours", Hours: 6}, base)
	if h == nil || h.Sub(base) != 6*time.Hour {
		t.Fatalf("hours: %v", h)
	}
	if NextRun(store.Trigger{Type: "folder", Folder: "/tmp"}, base) != nil {
		t.Fatal("folder has no schedule")
	}
	for _, bad := range []store.Trigger{{Type: "daily", At: "25:00"}, {Type: "weekly", At: "09:00", Weekday: 9}, {Type: "hours"}, {Type: "folder", Folder: "/no/such/dir"}, {Type: "x"}} {
		if CheckTrigger(bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

// A folder automation takes only files that arrive after it was made, once they stop changing.
func TestFolderAutomation(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{}, st)
	p, _ := st.CreateProject("Rosterly")
	dir := t.TempDir()
	old := filepath.Join(dir, "old.png")
	_ = os.WriteFile(old, []byte("png"), 0o644)
	a, err := st.CreateAutomation(&store.Automation{Name: "watch", ProjectID: p.ID, Enabled: true, Kind: "auto",
		Trigger: store.Trigger{Type: "folder", Folder: dir}, Seen: FolderFiles(dir)})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	r.tickAutomations(now)
	if got, _ := st.Automation(a.ID); len(got.Runs) != 0 {
		t.Fatal("ran for a file that was already there")
	}
	newFile := filepath.Join(dir, "02-new-screen.png")
	_ = os.WriteFile(newFile, []byte("png"), 0o644)
	r.tickAutomations(now) // still fresh: wait
	if got, _ := st.Automation(a.ID); len(got.Runs) != 0 {
		t.Fatal("took a file that may still be copying")
	}
	past := now.Add(-time.Minute)
	_ = os.Chtimes(newFile, past, past)
	// Drain the plan queue the run sends to.
	go func() { <-r.plan }()
	r.tickAutomations(now)
	got, _ := st.Automation(a.ID)
	if len(got.Runs) != 1 || got.Runs[0].VideoID == "" {
		t.Fatalf("runs: %+v", got.Runs)
	}
	pp, _ := st.Project(p.ID)
	if len(pp.Assets) != 1 || pp.Assets[0].Name != "02-new-screen.png" {
		t.Fatalf("assets: %+v", pp.Assets)
	}
	r.tickAutomations(now.Add(time.Minute))
	if got, _ := st.Automation(a.ID); len(got.Runs) != 1 {
		t.Fatal("ran twice for the same file")
	}
}

func TestSpreadWords(t *testing.T) {
	w := spreadWords("Rosters done, in minutes.", 3)
	if len(w) != 4 || w[0].Start <= 0 || w[3].End > 3 || w[1].End >= w[2].Start {
		t.Fatalf("%+v", w)
	}
}

// Kokoro voice-overs: the server runs voice/kokoro.mjs through node and puts the audio and
// estimated word timings on each scene. A stand-in "node" plays Kokoro here.
func TestKokoroVoiceOver(t *testing.T) {
	voiceDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(voiceDir, "node_modules", "kokoro-js"), 0o755)
	_ = os.WriteFile(filepath.Join(voiceDir, "node_modules", "kokoro-js", "package.json"), []byte("{}"), 0o644)
	fakeNode := filepath.Join(t.TempDir(), "node")
	script := `#!/bin/sh
out=""; while [ $# -gt 0 ]; do case "$1" in --outdir) out="$2"; shift;; esac; shift; done
printf 'RIFF' > "$out/vo-01.wav"
echo '{"event":"loading"}'
echo '{"event":"done","id":"vo-01","file":"x","seconds":2.5}'
`
	_ = os.WriteFile(fakeNode, []byte(script), 0o755)
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{VoiceDir: voiceDir, NodeBin: fakeNode}, st)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.base = ctx
	if r.VoiceEngine() != "kokoro" {
		t.Fatalf("engine %q", r.VoiceEngine())
	}
	p, _ := st.CreateProject("Rosterly")
	v, _ := st.CreateVideo(p.ID, store.NewVideo{Kind: "promo"})
	plan := []byte(`{"title":"Rosterly","scenes":[{"headline":"Rosters","voiceover":"Rosters in minutes, not hours."},{"headline":"No voice"}]}`)
	_, _ = st.UpdateVideo(v.ID, func(x *store.Video) error { x.Plan = plan; x.Status = store.StatusPlanned; return nil })
	if err := r.VoiceOver(v.ID); err != nil {
		t.Fatal(err)
	}
	var got *store.Video
	for i := 0; i < 100; i++ {
		got, _ = st.Video(v.ID)
		if got.VoiceOver.Status != "generating" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got.VoiceOver.Status != "ready" || got.VoiceOver.Engine != "kokoro" {
		t.Fatalf("voice-over: %+v", got.VoiceOver)
	}
	var props map[string]any
	_ = json.Unmarshal(got.Plan, &props)
	sc := props["scenes"].([]any)[0].(map[string]any)
	n, _ := sc["narration"].(map[string]any)
	if n == nil || n["audio"] != "video:vo-01.wav" || n["duration"] != 2.5 || len(n["words"].([]any)) != 5 {
		t.Fatalf("narration: %+v", sc["narration"])
	}
}
