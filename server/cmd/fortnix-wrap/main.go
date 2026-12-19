// Command fortnix-wrap is the self-hosted server: web app, HTTP API, planner
// and render queue.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/guide"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/api"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/pipeline"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/internal/store"
	"github.com/Bipu2937/fortnix-remotion-wrap/server/web"
)

var version = "0.1.0"

// loadDotEnv reads KEY=VALUE lines from a .env file without overriding
// variables that are already set.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// firstExisting returns the first path that exists, else def.
func firstExisting(def string, paths ...string) string {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			abs, _ := filepath.Abs(p)
			return abs
		}
	}
	return def
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "keys-md" {
		// Writes docs/keys.md from the key guide.
		os.Stdout.WriteString(guide.Markdown())
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "plan-media" {
		if err := planMedia(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	loadDotEnv(".env")
	loadDotEnv(filepath.Join("..", ".env"))
	addr := flag.String("addr", env("FNX_ADDR", "127.0.0.1:8787"), "listen address")
	dataDir := flag.String("data", env("FNX_DATA_DIR", "data"), "data folder")
	flag.Parse()

	fnxDefault := "fnx"
	if p, err := exec.LookPath("fnx"); err == nil {
		fnxDefault = p
	}
	cfg := pipeline.Config{
		FnxBin:      env("FNX_BIN", firstExisting(fnxDefault, "cli/target/release/fnx", "../cli/target/release/fnx", "cli/target/debug/fnx", "../cli/target/debug/fnx")),
		RendererDir: env("FNX_RENDERER", firstExisting("renderer", "renderer", "../renderer")),
		VoiceDir:    env("FNX_VOICE", firstExisting("voice", "voice", "../voice")),
		NodeBin:     env("NODE_BIN", "node"),
		Browser:     os.Getenv("REMOTION_BROWSER_EXECUTABLE"),
		EnvAPIKey:   os.Getenv("ANTHROPIC_API_KEY"),
		EnvBackend:  os.Getenv("FNX_BACKEND"),
		EnvModel:    os.Getenv("FNX_MODEL"),
		EnvPublic:   os.Getenv("FNX_PUBLIC_URL"),
	}
	// Paths cross into child processes with their own working folders, so make them absolute.
	if abs, err := filepath.Abs(cfg.RendererDir); err == nil {
		cfg.RendererDir = abs
	}
	if abs, err := filepath.Abs(cfg.VoiceDir); err == nil {
		cfg.VoiceDir = abs
	}
	if strings.ContainsRune(cfg.FnxBin, filepath.Separator) {
		if abs, err := filepath.Abs(cfg.FnxBin); err == nil {
			cfg.FnxBin = abs
		}
	}
	if strings.ContainsRune(cfg.NodeBin, filepath.Separator) {
		if abs, err := filepath.Abs(cfg.NodeBin); err == nil {
			cfg.NodeBin = abs
		}
	}
	token := os.Getenv("FNX_ADMIN_TOKEN")
	if strings.TrimSpace(os.Getenv("FNX_PUBLIC_URL")) != "" && token == "" {
		log.Fatal("FNX_PUBLIC_URL is set but FNX_ADMIN_TOKEN is not. A server the internet can reach needs an admin token; set one in .env.")
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("opening data folder: %v", err)
	}
	if st.Settings().PublicURL != "" && token == "" {
		log.Fatal("Settings has a public address but FNX_ADMIN_TOKEN is not set. Set FNX_ADMIN_TOKEN, or clear publicUrl in data/settings.json.")
	}
	run := pipeline.New(cfg, st)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	run.Start(ctx)

	if host, _, err := net.SplitHostPort(*addr); err == nil {
		ip := net.ParseIP(host)
		loopback := host == "localhost" || (ip != nil && ip.IsLoopback())
		if !loopback && token == "" {
			log.Printf("WARNING: listening on %s with no FNX_ADMIN_TOKEN. Anyone who can reach this address can use your API key and data. Set FNX_ADMIN_TOKEN.", *addr)
		}
	}
	if _, err := os.Stat(cfg.FnxBin); err != nil {
		if _, err := exec.LookPath(cfg.FnxBin); err != nil {
			log.Printf("WARNING: guardrail binary %q not found; build it with `cargo build --release` in cli/ or set FNX_BIN. Plans cannot be checked until then.", cfg.FnxBin)
		}
	}
	if _, err := os.Stat(filepath.Join(cfg.RendererDir, "node_modules")); err != nil {
		log.Printf("WARNING: renderer at %s has no node_modules; run `npm install` there or renders will fail.", cfg.RendererDir)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.New(st, run, token, web.FS(), version).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sh)
	}()
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) {
			log.Fatalf("Port %s is already in use, most likely by Fortnix Wrap that is still running.\n"+
				"  Open http://%s in your browser to use it, or stop it first:\n"+
				"    Termux: bash termux/stop.sh\n"+
				"    Elsewhere: pkill -f fortnix-wrap\n"+
				"  Or run this one on another port: FNX_ADDR=127.0.0.1:8788", *addr, *addr)
		}
		log.Fatal(err)
	}
	// A PID file so stop scripts can find this server.
	pidFile := filepath.Join(st.Dir(), "fortnix-wrap.pid")
	_ = os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
	defer os.Remove(pidFile)

	s := run.Settings()
	log.Printf("Fortnix Remotion Wrap %s on http://%s (planner: %s, data: %s, guard: %s, renderer: %s)", version, *addr, s.Backend, st.Dir(), cfg.FnxBin, cfg.RendererDir)
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Print(err)
	}
	// Give running jobs a moment to see the shutdown and kill their renderers.
	time.Sleep(300 * time.Millisecond)
}
