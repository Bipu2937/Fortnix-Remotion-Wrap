package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/engine"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/planner"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
)

// planMedia is `fortnix-wrap plan-media`: the offline engine with no server. It reads a
// folder of media (and optional text files), decides the video and writes the plan.
//
//	fortnix-wrap plan-media --dir media --name Rosterly [--kind auto] [--text a.md,b.md] --out plan.json [--corpus corpus.md]
func planMedia(args []string) error {
	fs := flag.NewFlagSet("plan-media", flag.ExitOnError)
	dir := fs.String("dir", "", "folder of screenshots, clips, logo and music")
	name := fs.String("name", "", "product name")
	kind := fs.String("kind", "auto", "video kind, or auto")
	format := fs.String("format", "", "size: landscape, portrait, square or feed (default: decided)")
	text := fs.String("text", "", "comma-separated text files to use as sources")
	out := fs.String("out", "plan.json", "where to write the plan")
	corpusOut := fs.String("corpus", "", "also write the source text the guardrail should check against")
	_ = fs.Parse(args)
	if *dir == "" || *name == "" {
		return fmt.Errorf("plan-media needs --dir and --name")
	}
	entries, err := os.ReadDir(*dir)
	if err != nil {
		return err
	}
	var assets []store.Asset
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.EqualFold(e.Name(), "README.md") {
			continue
		}
		if k := store.AssetKind(e.Name()); k != "other" {
			assets = append(assets, store.Asset{Name: e.Name(), Kind: k})
		}
	}
	media := engine.Analyse(*dir, assets)
	var corpus strings.Builder
	for _, f := range strings.Split(*text, ",") {
		if f = strings.TrimSpace(f); f != "" {
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			corpus.Write(b)
			corpus.WriteString("\n\n")
		}
	}
	if corpus.Len() == 0 {
		corpus.WriteString(engine.NamesSource(*name, media))
	}
	req := planner.Request{Kind: *kind, ProjectName: *name, Brand: store.FortnixBrand(*name), Corpus: corpus.String(), Assets: assets, Format: *format}
	d := engine.Decide(req, media)
	req = engine.Apply(req, d)
	props, notes := engine.Plan(req, media)
	for _, m := range media {
		fmt.Fprintf(os.Stderr, "  %-34s %-17s %s\n", m.Name, m.Kind+"/"+m.Class, m.Caption)
	}
	for _, n := range append(d.Notes, notes...) {
		fmt.Fprintln(os.Stderr, "- "+n)
	}
	b, _ := json.MarshalIndent(map[string]any{"kind": req.Kind, "props": props}, "", "  ")
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}
	if *corpusOut != "" {
		if err := os.WriteFile(*corpusOut, []byte(corpus.String()), 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(*out, b, 0o644)
}
