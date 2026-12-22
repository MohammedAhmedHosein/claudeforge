package history

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

func open(t *testing.T) *store.DB {
	db, err := store.Open(filepath.Join(t.TempDir(), "forge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func transcript(t *testing.T) string {
	lines := []map[string]any{
		{"type": "user", "timestamp": "2026-12-22T10:00:00Z", "message": map[string]any{"role": "user", "content": "fix the refund bug, the key is ghp_" + strings.Repeat("Q7", 18)}},
		{"type": "assistant", "timestamp": "2026-12-22T10:00:05Z", "message": map[string]any{"id": "m1", "model": "claude-opus-5-5", "content": []any{map[string]any{"type": "thinking"}}, "usage": map[string]int{"input_tokens": 10, "output_tokens": 5, "cache_read_input_tokens": 1000, "cache_creation_input_tokens": 200}}},
		{"type": "assistant", "timestamp": "2026-12-22T10:00:06Z", "message": map[string]any{"id": "m1", "model": "claude-opus-5-5", "content": []any{map[string]any{"type": "text", "text": "The refund cap is missing."}}, "usage": map[string]int{"input_tokens": 10, "output_tokens": 40, "cache_read_input_tokens": 1000, "cache_creation_input_tokens": 200}}},
		{"type": "assistant", "timestamp": "2026-12-22T10:01:00Z", "message": map[string]any{"id": "m2", "model": "claude-opus-5-5", "content": []any{map[string]any{"type": "text", "text": "Fixed."}}, "usage": map[string]int{"input_tokens": 3, "output_tokens": 2, "cache_read_input_tokens": 1300, "cache_creation_input_tokens": 0}}},
		{"type": "attachment"},
	}
	path := filepath.Join(t.TempDir(), "t.jsonl")
	var b bytes.Buffer
	for _, l := range lines {
		data, _ := json.Marshal(l)
		b.Write(append(data, '\n'))
	}
	b.WriteString("not json\n")
	os.WriteFile(path, b.Bytes(), 0o600)
	return path
}

func TestUsageIsCountedOncePerMessage(t *testing.T) {
	db := open(t)
	u, err := IndexTranscript(db, Metadata, "s1", transcript(t))
	if err != nil {
		t.Fatal(err)
	}
	if u.Messages != 2 || u.Input != 13 || u.Output != 42 || u.CacheRead != 2300 || u.CacheWrite != 200 || u.Model != "claude-opus-5-5" {
		t.Fatalf("got %+v", u)
	}
	var texts int
	db.QueryRow(`SELECT COUNT(*) FROM history_text`).Scan(&texts)
	if texts != 0 {
		t.Fatal("metadata mode stored text")
	}
}

func TestMetadataModeKeepsNoPromptText(t *testing.T) {
	db := open(t)
	Prompt(db, Metadata, "s1", "secret plans")
	var chars int
	var text *string
	db.QueryRow(`SELECT chars, text FROM prompts`).Scan(&chars, &text)
	if chars != 12 || text != nil {
		t.Fatalf("got %d %v", chars, text)
	}
}

func TestFullModeRedactsAndSearches(t *testing.T) {
	db := open(t)
	Prompt(db, Full, "s1", "deploy with password=hunter2222 please")
	IndexTranscript(db, Full, "s1", transcript(t))
	hits, err := Search(db, "refund cap")
	if err != nil || len(hits) == 0 {
		t.Fatalf("search: %v %v", hits, err)
	}
	var b bytes.Buffer
	Export(db, &b)
	if strings.Contains(b.String(), "hunter2222") || strings.Contains(b.String(), strings.Repeat("Q7", 18)) {
		t.Fatalf("a secret reached storage: %s", b.String())
	}
}

func TestTargetsAreShortAndRedacted(t *testing.T) {
	cases := map[string]string{
		`{"command": "psql postgres://app:pw123456@db/x -c 'select 1'\nsecond line"}`: "postgres://app:[REDACTED]@db/x",
		`{"url": "https://docs.example.com/a/b?token=x"}`:                             "docs.example.com",
		`{"file_path": "/p/src/a.ts"}`:                                                "/p/src/a.ts",
	}
	tools := []string{"Bash", "WebFetch", "Edit"}
	i := 0
	for input, want := range cases {
		_ = tools
		got := ""
		for _, tool := range []string{"Bash", "WebFetch", "Edit"} {
			if s := Target(tool, json.RawMessage(input)); strings.Contains(s, want) {
				got = s
			}
		}
		if got == "" {
			t.Errorf("no target contains %q for %s", want, input)
		}
		i++
	}
	if strings.Contains(Target("Bash", json.RawMessage(`{"command": "a\nb"}`)), "b") {
		t.Error("only the first line of a command is kept")
	}
}

func TestRetentionAndDeletion(t *testing.T) {
	db := open(t)
	db.Exec(`INSERT INTO sessions (id, started_at) VALUES ('old', '2020-01-01T00:00:00Z'), ('new', ?)`, time.Now().UTC().Format(time.RFC3339))
	Action(db, "old", "Bash", "", "ls", "ok", "", 1)
	Action(db, "new", "Bash", "", "ls", "ok", "", 1)
	Purge(db, time.Now().AddDate(0, 0, -30))
	var sessions, actions int
	db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions)
	db.QueryRow(`SELECT COUNT(*) FROM actions`).Scan(&actions)
	if sessions != 1 || actions != 1 {
		t.Fatalf("retention: %d sessions, %d actions", sessions, actions)
	}
	DeleteAll(db)
	db.QueryRow(`SELECT COUNT(*) FROM actions`).Scan(&actions)
	if actions != 0 {
		t.Fatal("delete all left rows")
	}
}
