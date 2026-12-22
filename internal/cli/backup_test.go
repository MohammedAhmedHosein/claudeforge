package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupCommandRoundTrip(t *testing.T) {
	dir := t.TempDir()
	vars := map[string]string{"CLAUDE_CONFIG_DIR": filepath.Join(dir, "claude"), "CLAUDEFORGE_HOME": filepath.Join(dir, "forge")}
	settings := filepath.Join(dir, "claude", "settings.json")
	os.MkdirAll(filepath.Dir(settings), 0o755)
	os.WriteFile(settings, []byte(`{"theme": "dark"}`), 0o644)
	call := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := Main(args, IO{Stdout: &out, Stderr: &errOut, Getenv: func(k string) string { return vars[k] }})
		return code, out.String() + errOut.String()
	}
	code, out := call("backup")
	if code != ExitOK {
		t.Fatal(out)
	}
	name := filepath.Base(strings.TrimSpace(out))
	os.WriteFile(settings, []byte(`{"theme": "light"}`), 0o644)
	if _, out := call("backup", "restore", name); !strings.Contains(out, "Nothing was changed") {
		t.Fatal(out)
	}
	if code, out := call("backup", "restore", name, "--yes"); code != ExitOK {
		t.Fatal(out)
	}
	if data, _ := os.ReadFile(settings); string(data) != `{"theme": "dark"}` {
		t.Fatalf("not restored: %s", data)
	}
	if _, out := call("backup", "list"); strings.Count(out, "\n") != 2 || !strings.Contains(out, "before-restore") {
		t.Fatalf("list: %s", out)
	}
}
