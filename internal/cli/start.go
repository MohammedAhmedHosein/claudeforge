package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/history"
	"github.com/MohammedAhmedHosein/claudeforge/internal/setup"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
	"github.com/MohammedAhmedHosein/claudeforge/internal/version"
)

// launchClaude replaces this process with Claude Code (see exec_*.go); tests swap it out.
var launchClaude = execClaude

func init() {
	Register(&Command{Name: "start", Summary: "start Claude Code with ClaudeForge (the default; claude flags such as --resume pass through)", Run: runStart})
}

// runStart starts Claude Code. ClaudeForge is active in it through the installed plugin; every
// argument goes to claude unchanged, so `claudeforge --resume` is `claude --resume`.
func runStart(io IO, args []string) int {
	path, err := exec.LookPath("claude")
	if err != nil {
		return Fail(io, "Claude Code is not installed (no `claude` on PATH); see https://code.claude.com")
	}
	if !quiet(args) {
		fmt.Fprintln(io.Stderr, banner(io))
	}
	return launchClaude(path, args, io)
}

// quiet is true for non-interactive runs, where a banner would only add noise.
func quiet(args []string) bool {
	for _, a := range args {
		if a == "-p" || a == "--print" || a == "--version" || a == "-v" || strings.HasPrefix(a, "--output-format") {
			return true
		}
	}
	info, err := os.Stderr.Stat()
	return err != nil || info.Mode()&os.ModeCharDevice == 0
}

func banner(io IO) string {
	home := env.ForgeHome(io.Getenv)
	parts := []string{"ClaudeForge " + version.Version}
	if m, err := setup.LoadManifest(home); err == nil && m != nil {
		parts = append(parts, "guard on")
	} else {
		parts = append(parts, "not set up yet: run `claudeforge install`")
	}
	catalog := "catalog off"
	if db, err := store.Open(store.Path(home)); err == nil {
		if tag := db.Get("catalog.active"); tag != "" {
			catalog = "catalog " + tag
		}
		db.Close()
	}
	parts = append(parts, catalog, "history "+history.LoadConfig(home).History.Mode, "dashboard: claudeforge ui")
	return strings.Join(parts, " · ")
}
