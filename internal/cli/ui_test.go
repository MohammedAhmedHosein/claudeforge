package cli

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/gate"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

func seeded(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "forge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO sessions (id, started_at, ended_at, project, cwd, model, input_tokens, output_tokens) VALUES ('s1', ?, NULL, '/p/shop', '/p/shop', 'claude-opus-5-5', 100, 50)`, at(time.Hour))
	exec(`INSERT INTO sessions (id, started_at, ended_at, project, cwd, model) VALUES ('s2', ?, ?, NULL, NULL, NULL)`, at(48*time.Hour), at(47*time.Hour))
	exec(`INSERT INTO prompts (session_id, at, chars) VALUES ('s1', ?, 10), ('s1', ?, 20)`, at(time.Hour), at(50*time.Minute))
	exec(`INSERT INTO actions (session_id, at, tool, target, outcome, reason) VALUES
		('s1', ?, 'Bash', 'git push --force origin main'||char(27)||']52;c;eA=='||char(7), 'denied', 'protected branch'),
		('s1', ?, 'Edit', 'src/app.ts', 'ok', NULL),
		('s1', ?, 'Bash', 'railway up', 'asked', 'deploy')`, at(55*time.Minute), at(54*time.Minute), at(53*time.Minute))
	data, _ := json.Marshal(gate.Result{Gates: map[string]gate.Verdict{"build": {Status: gate.Pass, Why: "go build"}, "security": {Status: gate.Unknown, Why: "needs review"}}})
	exec(`INSERT INTO gate_results (project, at, fingerprint, data) VALUES ('/p/shop', ?, 'f', ?)`, at(time.Minute), string(data))
	return db
}

func TestDashboardDataFromTheStore(t *testing.T) {
	db := seeded(t)
	s := sessions(db)
	if len(s) != 2 || s[0].ID != "s1" || s[0].Prompts != 2 || s[0].Actions != 1 || s[0].Blocked != 1 || s[0].Tokens != 150 || !s[0].Open || s[1].Open {
		t.Fatalf("sessions: %+v", s)
	}
	e := events(db, `outcome IN ('denied', 'asked')`, nil, 10)
	if len(e) != 2 || e[0].Outcome != "asked" || !strings.HasPrefix(e[1].Target, "git push --force origin main") {
		t.Fatalf("events: %+v", e)
	}
	if strings.ContainsAny(e[1].Target, "\x1b\x07") {
		t.Fatalf("escape sequence reached the dashboard: %q", e[1].Target)
	}
	days := daily(db, 14)
	total := 0
	for _, d := range days {
		total += d.Actions
	}
	if len(days) != 14 || days[13].Sessions != 1 || total != 1 {
		t.Fatalf("daily: last day %+v, tool calls %d", days[13], total)
	}
	g := gates(db)
	if len(g) != 1 || g[0].Ready != 2 || len(g[0].Verdicts) != len(gate.CommandGates)+len(gate.ReviewGates) {
		t.Fatalf("gates: %+v", g)
	}
}

func TestResumeRunsInTheSessionFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as a fake claude")
	}
	d := &dashboard{}
	dir := t.TempDir()
	t.Setenv("PATH", writeFakeClaude(t)+":/usr/bin:/bin")
	cmd := d.resume(tuiSession("abc", dir))
	if cmd == nil || cmd.Dir != dir || strings.Join(cmd.Args[1:], " ") != "--resume abc" {
		t.Fatalf("resume: %+v", cmd)
	}
}

func writeFakeClaude(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := writeExec(filepath.Join(dir, "claude"), "#!/bin/sh\n"); err != nil {
		t.Fatal(err)
	}
	return dir
}
