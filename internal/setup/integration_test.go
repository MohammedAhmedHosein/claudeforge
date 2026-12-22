//go:build integration

package setup

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Runs the real `claude plugin` commands against a throwaway CLAUDE_CONFIG_DIR.
// go test -tags integration ./internal/setup/
func TestInstallAndUninstallWithRealClaude(t *testing.T) {
	claude, err := exec.LookPath("claude")
	if err != nil {
		t.Skip("claude is not installed")
	}
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	dir := t.TempDir()
	o := Options{ClaudeDir: filepath.Join(dir, "claude"), ForgeHome: filepath.Join(dir, "forge"), Source: repo, Claude: claude, ListingBudget: 0.005}
	original := "{\n  \"permissions\": {\n    \"allow\": [\n      \"Bash(git checkout *)\"\n    ]\n  },\n  \"theme\": \"dark\"\n}\n"
	os.MkdirAll(o.ClaudeDir, 0o755)
	os.WriteFile(filepath.Join(o.ClaudeDir, "settings.json"), []byte(original), 0o644)
	var log bytes.Buffer
	o.Out = &log

	if _, err := Install(o); err != nil {
		t.Fatalf("install: %v\n%s", err, log.String())
	}
	status, err := o.Status()
	if err != nil || status == nil || !status.Enabled {
		t.Fatalf("plugin not installed and enabled: %+v %v\n%s", status, err, log.String())
	}
	data, _ := os.ReadFile(filepath.Join(o.ClaudeDir, "settings.json"))
	for _, want := range []string{"Bash(git checkout *)", "Bash(rm -rf ~)", "skillListingBudgetFraction", "claudeforge@claudeforge"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("settings.json lacks %q:\n%s", want, data)
		}
	}
	if _, err := os.Stat(filepath.Join(status.Path, "hooks", "hooks.json")); err != nil {
		t.Errorf("installed plugin has no hooks: %v", err)
	}

	if _, err := Install(o); err != nil { // second run updates in place
		t.Fatalf("reinstall: %v\n%s", err, log.String())
	}
	again, _ := os.ReadFile(filepath.Join(o.ClaudeDir, "settings.json"))
	if string(again) != string(data) {
		t.Errorf("reinstall changed settings.json:\n%s\nvs\n%s", data, again)
	}

	if err := Uninstall(o, false); err != nil {
		t.Fatalf("uninstall: %v\n%s", err, log.String())
	}
	if status, _ := o.Status(); status != nil {
		t.Fatalf("plugin still installed: %+v", status)
	}
	after, _ := os.ReadFile(filepath.Join(o.ClaudeDir, "settings.json"))
	if string(after) != original {
		t.Fatalf("uninstall did not restore settings.json exactly:\n%s", after)
	}
	t.Log(log.String())
}
