package planner

import (
	"os"
	"testing"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

func exampleRequest(t *testing.T, kind string) Request {
	t.Helper()
	b, err := os.ReadFile("../../../examples/rosterly/website.md")
	if err != nil {
		t.Fatal(err)
	}
	return Request{Kind: kind, ProjectName: "Rosterly", Brand: store.Brand{Name: "Rosterly"}, Corpus: "### website.md\n" + string(b),
		Format: "square", Style: map[string]any{"preset": "neon"}}
}

func firstScene(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	sc, ok := m["scenes"].([]map[string]any)
	if !ok || len(sc) == 0 {
		t.Fatalf("no scenes in %v", m)
	}
	return sc[0]
}

func TestOfflineStats(t *testing.T) {
	m := Offline(exampleRequest(t, "stats"))
	sc := firstScene(t, m)
	if sc["layout"] != "stat" {
		t.Fatalf("want stat layout, got %v", sc)
	}
	if m["format"] != "square" || m["kind"] != "stats" {
		t.Fatalf("owner's format and kind should be kept: %v", m)
	}
}

func TestOfflineQuote(t *testing.T) {
	sc := firstScene(t, Offline(exampleRequest(t, "quote")))
	q, _ := sc["quote"].(map[string]any)
	if q == nil || q["author"] != "Mia, cafe owner" {
		t.Fatalf("want quote with author, got %v", sc)
	}
}

func TestOfflineHowto(t *testing.T) {
	sc := firstScene(t, Offline(exampleRequest(t, "howto")))
	if sc["layout"] != "steps" || len(sc["bullets"].([]string)) != 3 {
		t.Fatalf("want 3 steps, got %v", sc)
	}
}

func TestNormaliseDropsUnknownAssetsAndLayouts(t *testing.T) {
	r := exampleRequest(t, "spotlight")
	m := Normalise(map[string]any{"title": "x", "scenes": []any{map[string]any{"headline": "h", "layout": "explode", "image": "asset:nope.png", "camera": "tilt"}}}, r)
	sc := m["scenes"].([]map[string]any)[0]
	if _, ok := sc["layout"]; ok {
		t.Fatal("unknown layout kept")
	}
	if _, ok := sc["image"]; ok {
		t.Fatal("unknown image kept")
	}
	if sc["camera"] != "tilt" {
		t.Fatal("camera dropped")
	}
}

func TestOfflineDemoUsesCodeBlocks(t *testing.T) {
	corpus := "### README.md\n# Acme SDK\n\nShip faster with Acme.\n\n## Install\n\n```bash\nnpm install acme-sdk\n```\n\n## Use it\n\n```ts\nimport { Acme } from \"acme-sdk\";\nconst a = new Acme();\n```\n"
	m := Offline(Request{Kind: "demo", Brand: store.Brand{Name: "Acme"}, Corpus: corpus})
	sc := m["scenes"].([]map[string]any)
	if len(sc) != 3 || sc[0]["layout"] != "kinetic" || sc[1]["layout"] != "terminal" || sc[2]["layout"] != "code" {
		t.Fatalf("got %v", sc)
	}
	if sc[1]["headline"] != "Install" {
		t.Fatalf("terminal headline %v", sc[1]["headline"])
	}
}
