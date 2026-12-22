package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/gate"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
)

func init() {
	Register(&Command{Name: "statusline", Summary: "print the ClaudeForge status line (Claude Code runs this)", Hidden: true, Run: runStatusLine})
}

// statusInput is the part of Claude Code's status line input that ClaudeForge reads.
type statusInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Model     struct {
		DisplayName string `json:"display_name"`
	} `json:"model"`
	Workspace struct {
		CurrentDir string `json:"current_dir"`
	} `json:"workspace"`
	Cost struct {
		LinesAdded   int `json:"total_lines_added"`
		LinesRemoved int `json:"total_lines_removed"`
	} `json:"cost"`
}

// runStatusLine prints one line for Claude Code's status bar: project and branch, what the guard
// did this session, the project's last quality gate, the model and the lines changed. It reads
// only local files and never fails loudly: a status line must not break the session.
func runStatusLine(io IO, args []string) int {
	var in statusInput
	data, _ := readAll(io.Stdin)
	_ = json.Unmarshal(data, &in)
	cwd := in.Workspace.CurrentDir
	if cwd == "" {
		cwd = in.Cwd
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	p := term.New(io.Stdout, func(k string) string {
		if k == "CLAUDEFORGE_STYLE" && io.Getenv(k) == "" {
			return "fancy" // Claude Code renders colour in the status bar
		}
		return io.Getenv(k)
	})
	fmt.Fprintln(io.Stdout, statusLine(p, env.ForgeHome(io.Getenv), cwd, in))
	return ExitOK
}

func readAll(r io.Reader) ([]byte, error) {
	if r == nil {
		return nil, nil
	}
	return io.ReadAll(io.LimitReader(r, 1<<20))
}

func statusLine(p *term.Printer, forgeHome, cwd string, in statusInput) string {
	sep := p.Dim(" │ ")
	parts := []string{p.Bold(p.Paint(term.Violet, "Claude") + p.Paint(term.Cyan, "Forge"))}
	root, branch := gitInfo(cwd)
	where := p.Glyph(term.Folder) + printable(filepath.Base(root), 60)
	if branch != "" {
		where += " " + p.Glyph(term.Branch) + p.Paint(term.Emerald, branch)
	}
	parts = append(parts, strings.TrimSpace(where))
	if db, err := store.Open(store.Path(forgeHome)); err == nil {
		defer db.Close()
		parts = append(parts, guardPart(p, db, in.SessionID), gatePart(p, db, root))
	}
	if in.Model.DisplayName != "" {
		parts = append(parts, p.Glyph(term.Brain)+in.Model.DisplayName)
	}
	if in.Cost.LinesAdded+in.Cost.LinesRemoved > 0 {
		parts = append(parts, p.Paint(term.Emerald, fmt.Sprintf("+%d", in.Cost.LinesAdded))+" "+p.Paint(term.Red, fmt.Sprintf("-%d", in.Cost.LinesRemoved)))
	}
	var kept []string
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, sep)
}

func guardPart(p *term.Printer, db *store.DB, session string) string {
	var denied, asked int
	if session != "" {
		db.QueryRow(`SELECT COALESCE(SUM(outcome = 'denied'), 0), COALESCE(SUM(outcome = 'asked'), 0) FROM actions WHERE session_id = ?`, session).Scan(&denied, &asked)
	}
	switch {
	case denied > 0:
		return p.Glyph(term.Shield) + p.Paint(term.Amber, fmt.Sprintf("guard blocked %d", denied)) + askedText(p, asked)
	case asked > 0:
		return p.Glyph(term.Shield) + "guard" + askedText(p, asked)
	}
	return p.Glyph(term.Shield) + p.Paint(term.Emerald, "guard on")
}

func askedText(p *term.Printer, asked int) string {
	if asked == 0 {
		return ""
	}
	return p.Dim(fmt.Sprintf(" · asked %d", asked))
}

func gatePart(p *term.Printer, db *store.DB, root string) string {
	var at, data string
	if root == "" || db.QueryRow(`SELECT at, data FROM gate_results WHERE project = ?`, root).Scan(&at, &data) != nil {
		return p.Dim("gate not run")
	}
	var r gate.Result
	if json.Unmarshal([]byte(data), &r) != nil {
		return ""
	}
	when := ""
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		when = p.Dim(" " + ago(time.Since(t)))
	}
	switch code, _, _ := gate.Ready(r.Gates); code {
	case 0:
		return p.Glyph(term.OK) + p.Paint(term.Emerald, "gate passed") + when
	case 1:
		return p.Glyph(term.Fail) + p.Paint(term.Red, "gate failed") + when
	}
	return p.Glyph(term.Warn) + p.Paint(term.Amber, "gate not verified") + when
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

// printable drops control characters (a crafted .git/HEAD could carry terminal escape
// sequences) and shortens s to at most n characters, for display.
func printable(s string, n int) string {
	var b strings.Builder
	count := 0
	for _, r := range s {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			continue
		}
		if count == n {
			b.WriteRune('…')
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}

// gitInfo finds the repository root and branch by reading .git directly, without starting git,
// so the status line stays fast. Outside a repository it returns the folder itself.
func gitInfo(dir string) (root, branch string) {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	for d := dir; ; d = filepath.Dir(d) {
		gitPath := filepath.Join(d, ".git")
		info, err := os.Stat(gitPath)
		if err == nil {
			headDir := gitPath
			if !info.IsDir() { // a worktree: ".git" names the real folder
				if b, err := os.ReadFile(gitPath); err == nil {
					target := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "gitdir:"))
					if !filepath.IsAbs(target) {
						target = filepath.Join(d, target)
					}
					headDir = target
				}
			}
			head, _ := os.ReadFile(filepath.Join(headDir, "HEAD"))
			ref := strings.TrimSpace(string(head))
			switch {
			case strings.HasPrefix(ref, "ref: refs/heads/"):
				branch = strings.TrimPrefix(ref, "ref: refs/heads/")
			case len(ref) >= 7:
				branch = ref[:7] // detached HEAD
			}
			return d, printable(branch, 60)
		}
		if filepath.Dir(d) == d {
			return dir, ""
		}
	}
}
