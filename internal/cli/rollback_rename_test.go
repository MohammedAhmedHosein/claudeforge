package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Going back past the rename to ClaudeForge 0.2.x needs a deliberate flag: that version cannot keep
// Steelgate's reviewer agents read-only.
func TestRollbackPastTheRenameNeedsTheFlag(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	self, _ := os.Executable()
	self, _ = filepath.EvalSymlinks(self)
	previous := self + ".previous"
	if err := os.WriteFile(previous, []byte("#!/bin/sh\necho 'claudeforge 0.2.2 (20dbf4f, 2026-12-22T11:01:27Z)'\n"), 0o755); err != nil {
		t.Skip("cannot write next to the test program")
	}
	defer os.Remove(previous)
	var out, errs bytes.Buffer
	code := runRollback(IO{Stdout: &out, Stderr: &errs, Getenv: func(string) string { return "" }}, nil)
	if code == ExitOK || !strings.Contains(errs.String(), "--across-rename") {
		t.Fatalf("rollback past the rename must refuse without the flag: %d %q", code, errs.String())
	}
	if _, err := os.Stat(previous); err != nil {
		t.Fatal("nothing may be swapped when rollback refuses")
	}
}
