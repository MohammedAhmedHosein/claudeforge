package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
)

func status(checks []Check, name string) string {
	for _, c := range checks {
		if c.Name == name {
			return c.Status
		}
	}
	return "missing"
}

func TestDoctorReportsMissingAndOldClaude(t *testing.T) {
	dir := t.TempDir()
	r := env.Report{OS: "linux", Arch: "amd64", ClaudeDir: filepath.Join(dir, "claude"), ForgeHome: filepath.Join(dir, "forge")}
	if status(Doctor(r), "claude code") != "fail" {
		t.Fatal("missing claude must fail")
	}
	r.ClaudePath, r.ClaudeVersion = "/bin/claude", "2.0.1"
	if status(Doctor(r), "claude code") != "fail" {
		t.Fatal("old claude must fail")
	}
	r.ClaudeVersion = "2.1.353"
	checks := Doctor(r)
	if status(checks, "claude code") != "ok" || status(checks, "claude config") != "ok" || status(checks, "claudeforge on PATH") != "warn" {
		t.Fatalf("unexpected checks: %+v", checks)
	}
}

func TestDoctorFlagsAFileWhereAFolderShouldBe(t *testing.T) {
	file := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c := writable("claude config", file); c.Status != "fail" {
		t.Fatalf("got %+v", c)
	}
}
