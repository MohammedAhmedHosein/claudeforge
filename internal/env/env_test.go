package env

import (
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
	if got := ForgeHome(vars(map[string]string{"USERPROFILE": `C:\u`})); got != filepath.Join(`C:\u`, ".claudeforge") {
		t.Fatal(got)
	}
	if got := ForgeHome(vars(map[string]string{"HOME": "/h", "CLAUDEFORGE_HOME": "/f"})); got != "/f" {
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
