package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/history"
	"github.com/MohammedAhmedHosein/claudeforge/internal/setup"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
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
		welcome(term.New(io.Stderr, io.Getenv), io)
	}
	os.Setenv("CLAUDEFORGE_LAUNCHED", "1") // the session-start hook then skips its own welcome line
	return launchClaude(path, args, io)
}

// quiet is true for non-interactive runs, where a banner would only add noise.
func quiet(args []string) bool {
	for _, a := range args {
		if a == "-p" || a == "--print" || a == "--version" || a == "-v" || strings.HasPrefix(a, "--output-format") {
			return true
		}
	}
	switch os.Getenv("CLAUDEFORGE_STYLE") {
	case "plain":
		return true
	case "fancy":
		return false
	}
	info, err := os.Stderr.Stat()
	return err != nil || info.Mode()&os.ModeCharDevice == 0
}

// welcome prints the ClaudeForge banner: the logo, where the session starts and what is active.
func welcome(p *term.Printer, io IO) {
	p.Logo("v"+version.Version, "the engineering framework for Claude Code")
	fmt.Fprintln(p.Writer(), "  "+strings.Join(statusItems(p, io), "   "))
	p.Hint("claudeforge ui", "dashboard in another terminal")
	p.Hint("claudeforge --resume", "continue a conversation")
	p.Blank()
}

// statusItems describes the session about to start: project, branch, guard, catalog, history.
func statusItems(p *term.Printer, io IO) []string {
	home := env.ForgeHome(io.Getenv)
	cwd, _ := os.Getwd()
	root, branch := gitInfo(cwd)
	items := []string{p.Glyph(term.Folder) + p.Bold(printable(filepath.Base(root), 60))}
	if branch != "" {
		items = append(items, p.Glyph(term.Branch)+p.Paint(term.Emerald, branch))
	}
	if m, err := setup.LoadManifest(home); err == nil && m != nil {
		items = append(items, p.Glyph(term.Shield)+p.Paint(term.Emerald, "guard on"))
	} else {
		items = append(items, p.Glyph(term.Warn)+p.Paint(term.Amber, "not set up yet: run `claudeforge setup`"))
	}
	catalog := "catalog off"
	if db, err := store.Open(store.Path(home)); err == nil {
		if tag := db.Get("catalog.active"); tag != "" {
			catalog = "catalog " + tag
		}
		db.Close()
	}
	return append(items, p.Glyph(term.Books)+catalog, p.Glyph(term.Brain)+"history "+history.LoadConfig(home).History.Mode)
}
