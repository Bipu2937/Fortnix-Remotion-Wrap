package planner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ClaudeCLI runs the self-hoster's own Claude Code install in print mode. Claude
// Code handles its own sign-in; this app never sees or stores those
// credentials. It runs with no tools, no MCP servers and an empty working
// folder, because the prompt carries untrusted website text.
type ClaudeCLI struct {
	Path  string
	Model string
}

func (c *ClaudeCLI) Name() string { return "claude-cli" }

func (c *ClaudeCLI) Complete(ctx context.Context, system, user string) (string, error) {
	bin := c.Path
	if bin == "" {
		bin = "claude"
	}
	if _, err := exec.LookPath(bin); err != nil {
		return "", fmt.Errorf("Claude Code (%q) is not installed on this machine; install it and run `claude` once to sign in", bin)
	}
	dir, err := os.MkdirTemp("", "fnx-plan-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	args := []string{"-p", "--output-format", "json", "--tools", "", "--strict-mcp-config", "--no-session-persistence", "--system-prompt", system}
	if c.Model != "" {
		args = append(args, "--model", c.Model)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(user)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return "", fmt.Errorf("claude exited with an error: %v: %s", err, msg)
	}
	var res struct {
		Result  string `json:"result"`
		IsError bool   `json:"is_error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		return stdout.String(), nil
	}
	if res.IsError {
		return "", fmt.Errorf("claude reported an error: %s", res.Result)
	}
	return res.Result, nil
}
