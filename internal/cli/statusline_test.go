package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/gate"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
)

func TestGitInfo(t *testing.T) {
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	os.MkdirAll(filepath.Join(repo, "src", "deep"), 0o755)
	write := func(path, text string) { os.WriteFile(path, []byte(text), 0o644) }

	write(filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/feat/x\n")
	if root, branch := gitInfo(filepath.Join(repo, "src", "deep")); branch != "feat/x" || filepath.Base(root) != filepath.Base(repo) {
		t.Fatalf("branch from a subfolder: %q %q", root, branch)
	}
	write(filepath.Join(repo, ".git", "HEAD"), "0123456789abcdef\n")
	if _, branch := gitInfo(repo); branch != "0123456" {
		t.Fatalf("detached HEAD: %q", branch)
	}
	write(filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/x\x1b]52;c;eA==\x07\n")
	if _, branch := gitInfo(repo); strings.ContainsAny(branch, "\x1b\x07") {
		t.Fatalf("escape sequence kept: %q", branch)
	}
	worktree, real := t.TempDir(), t.TempDir()
	write(filepath.Join(real, "HEAD"), "ref: refs/heads/wt\n")
	write(filepath.Join(worktree, ".git"), "gitdir: "+real+"\n")
	if _, branch := gitInfo(worktree); branch != "wt" {
		t.Fatalf("worktree: %q", branch)
	}
	plain := t.TempDir()
	if _, branch := gitInfo(plain); branch != "" {
		t.Fatalf("no repository: %q", branch)
	}
}

func TestStatusLineParts(t *testing.T) {
	home := t.TempDir()
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644)
	real, _ := filepath.EvalSymlinks(repo)
	db, err := store.Open(store.Path(home))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	db.Exec(`INSERT INTO actions (session_id, at, tool, outcome) VALUES ('s', ?, 'Bash', 'denied'), ('s', ?, 'Bash', 'asked'), ('other', ?, 'Bash', 'denied')`, now, now, now)
	data, _ := json.Marshal(gate.Result{Gates: map[string]gate.Verdict{"build": {Status: gate.Fail}}})
	db.Exec(`INSERT INTO gate_results (project, at, fingerprint, data) VALUES (?, ?, 'f', ?)`, real, now, string(data))
	db.Close()

	p := term.New(&bytes.Buffer{}, func(string) string { return "" }) // plain, so the test reads text
	in := statusInput{SessionID: "s"}
	in.Model.DisplayName = "Opus 5.5"
	in.Cost.LinesAdded, in.Cost.LinesRemoved = 12, 3
	line := statusLine(p, home, repo, in)
	for _, want := range []string{"ClaudeForge", filepath.Base(repo), "main", "guard blocked 1", "asked 1", "gate failed", "Opus 5.5", "+12", "-3"} {
		if !strings.Contains(line, want) {
			t.Errorf("status line lacks %q: %s", want, line)
		}
	}
	if line := statusLine(p, t.TempDir(), t.TempDir(), statusInput{}); !strings.Contains(line, "guard on") || !strings.Contains(line, "gate not run") {
		t.Errorf("an empty store: %s", line)
	}
}

func TestStatusLineCommandSurvivesBadInput(t *testing.T) {
	var out bytes.Buffer
	code := runStatusLine(IO{Stdin: strings.NewReader("not json"), Stdout: &out, Getenv: func(k string) string {
		if k == "CLAUDEFORGE_HOME" {
			return filepath.Join(t.TempDir(), "missing", "deeper")
		}
		return ""
	}}, nil)
	if code != 0 || !strings.Contains(out.String(), "Forge") {
		t.Fatalf("code %d, %q", code, out.String())
	}
}
