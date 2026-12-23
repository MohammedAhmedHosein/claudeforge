package env

import (
	"os"
	"path/filepath"
	"testing"
)

func vars(m map[string]string) Getenv { return func(k string) string { return m[k] } }

func TestDirectories(t *testing.T) {
	if got := ClaudeDir(vars(map[string]string{"HOME": "/h"})); got != filepath.Join("/h", ".claude") {
		t.Fatal(got)
	}
	if got := ClaudeDir(vars(map[string]string{"HOME": "/h", "CLAUDE_CONFIG_DIR": "/c"})); got != "/c" {
		t.Fatal(got)
	}
	if got := ForgeHome(vars(map[string]string{"USERPROFILE": `C:\u`})); got != filepath.Join(`C:\u`, ".steelgate") {
		t.Fatal(got)
	}
	if got := ForgeHome(vars(map[string]string{"HOME": "/h", "STEELGATE_HOME": "/f"})); got != "/f" {
		t.Fatal(got)
	}
}

func TestVersions(t *testing.T) {
	if v := ParseVersion("2.1.353 (Claude Code)\n"); v != "2.1.353" {
		t.Fatal(v)
	}
	cases := []struct {
		a, b string
		want bool
	}{{"2.1.353", MinClaude, true}, {"2.1.300", "2.1.300", true}, {"2.0.99", "2.1.0", false}, {"v3.0.0", "2.9.9", true}, {"", "1.0.0", false}}
	for _, c := range cases {
		if AtLeast(c.a, c.b) != c.want {
			t.Errorf("AtLeast(%q, %q) != %v", c.a, c.b, c.want)
		}
	}
}

func TestForgeHomeFallsBackToTheFormerFolderUntilItMoves(t *testing.T) {
	dir := t.TempDir()
	get := func(k string) string {
		if k == "HOME" {
			return dir
		}
		return ""
	}
	if got := ForgeHome(get); got != filepath.Join(dir, ".steelgate") {
		t.Fatalf("a new user gets %s", got)
	}
	os.MkdirAll(filepath.Join(dir, ".claudeforge"), 0o700)
	os.WriteFile(filepath.Join(dir, ".claudeforge", "forge.db"), nil, 0o600)
	if got := ForgeHome(get); got != filepath.Join(dir, ".claudeforge") {
		t.Fatalf("before the move the old data must be used, got %s", got)
	}
	if got := NewHome(get); got != filepath.Join(dir, ".steelgate") {
		t.Fatalf("NewHome never falls back, got %s", got)
	}
	os.MkdirAll(filepath.Join(dir, ".steelgate"), 0o700)
	os.WriteFile(filepath.Join(dir, ".steelgate", "forge.db"), nil, 0o600)
	if got := ForgeHome(get); got != filepath.Join(dir, ".steelgate") {
		t.Fatalf("once moved the new folder wins, got %s", got)
	}
}
