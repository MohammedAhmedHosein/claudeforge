package analytics

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/history"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

func TestReport(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "forge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	history.StartSession(db, "s1", "/p", "/p", "claude-opus-5-5", "startup")
	db.Exec(`UPDATE sessions SET input_tokens = 100, output_tokens = 50, cache_read_tokens = 900, cache_write_tokens = 0`)
	history.Prompt(db, history.Metadata, "s1", "hello")
	history.Action(db, "s1", "Bash", "", "npm test", "ok", "", 5)
	history.Action(db, "s1", "Bash", "", "railway up", "asked", "deploy", 0)
	history.Action(db, "s1", "Skill", "", "quality-gate", "ok", "", 1)
	db.LogCompression("s1", "npm test", 16000, 400, "run")
	r, err := Build(db, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if r.Sessions != 1 || r.Asked != 1 || r.Shortened != 1 || r.CacheHit() != 0.9 {
		t.Fatalf("got %+v", r)
	}
	text := r.Text()
	for _, want := range []string{"cache hit 90%", "16000 -> 400", "1 asked", "quality-gate 1", "railway up"} {
		if !strings.Contains(text, want) {
			t.Errorf("report lacks %q:\n%s", want, text)
		}
	}
	if empty, _ := Build(db, time.Now().Add(time.Hour)); empty.Sessions != 0 || !strings.Contains(empty.Text(), "none yet") {
		t.Fatal("future window is not empty")
	}
}
