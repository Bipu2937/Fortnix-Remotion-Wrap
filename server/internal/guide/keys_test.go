package guide

import (
	"os"
	"strings"
	"testing"
)

// docs/keys.md is made from this guide; rebuild it with:
//
//	cd server && go run ./cmd/fortnix-wrap keys-md > ../docs/keys.md
func TestDocsUpToDate(t *testing.T) {
	b, err := os.ReadFile("../../../docs/keys.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != Markdown() {
		t.Fatal("docs/keys.md is out of date: cd server && go run ./cmd/fortnix-wrap keys-md > ../docs/keys.md")
	}
}

func TestEntries(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range Keys {
		if k.ID == "" || k.Title == "" || len(k.Steps) == 0 || k.Paste == "" || k.Section == "" {
			t.Errorf("%q is missing a field", k.ID)
		}
		if seen[k.ID] {
			t.Errorf("%q twice", k.ID)
		}
		seen[k.ID] = true
		if k.Where != "" && !strings.HasPrefix(k.Where, "https://") {
			t.Errorf("%q: where must be https", k.ID)
		}
	}
}
