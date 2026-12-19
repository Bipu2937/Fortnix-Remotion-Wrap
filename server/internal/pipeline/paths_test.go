package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// The renderer runs in renderer/, so every path handed to it must be absolute even when the
// server was started with a relative data folder ("data", as termux/start.sh does).
func TestRenderPathsAreAbsoluteWithRelativeDataDir(t *testing.T) {
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open("data")
	if err != nil {
		t.Fatal(err)
	}
	p, err := st.CreateProject("Rosterly")
	if err != nil {
		t.Fatal(err)
	}
	v, err := st.CreateVideo(p.ID, store.NewVideo{Kind: "promo"})
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{RendererDir: "/opt/renderer"}, st)
	planPath, err := r.writePlan(v)
	if err != nil {
		t.Fatal(err)
	}
	args := r.renderArgs(v, planPath)
	for i, a := range args {
		if i > 0 && strings.HasPrefix(args[i-1], "--") || i == 0 {
			if !filepath.IsAbs(a) {
				t.Errorf("argument %d %q is not an absolute path: %v", i, a, args)
			}
		}
	}
	// From another folder, the plan must still be found.
	if err := os.Chdir(os.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(planPath); err != nil {
		t.Fatalf("plan not found from another folder: %v", err)
	}
}
