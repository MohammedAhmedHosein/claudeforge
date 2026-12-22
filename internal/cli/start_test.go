package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestClaudeforgeStartsClaudeAndPassesFlagsThrough(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as a fake claude")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"), 0o755)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var got []string
	launched := false
	launchClaude = func(path string, args []string, io IO) int {
		launched, got = true, args
		return 0
	}
	defer func() { launchClaude = execClaude }()
	cases := []struct {
		args, want []string
	}{
		{nil, nil},
		{[]string{"--resume"}, []string{"--resume"}},
		{[]string{"--resume", "abc123"}, []string{"--resume", "abc123"}},
		{[]string{"-c"}, []string{"-c"}},
		{[]string{"--model", "opus"}, []string{"--model", "opus"}},
		{[]string{"--", "fix the login bug"}, []string{"fix the login bug"}},
	}
	for _, c := range cases {
		launched, got = false, nil
		var out, errOut bytes.Buffer
		code := Main(c.args, IO{Stdout: &out, Stderr: &errOut, Getenv: func(k string) string {
			if k == "CLAUDEFORGE_HOME" {
				return dir
			}
			return ""
		}})
		if code != 0 || !launched || strings.Join(got, " ") != strings.Join(c.want, " ") {
			t.Errorf("%v: launched=%v got %v (code %d, %s)", c.args, launched, got, code, errOut.String())
		}
	}
	for _, own := range [][]string{{"--help"}, {"--version"}, {"doctor"}} {
		launched = false
		Main(own, IO{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Getenv: func(string) string { return "" }})
		if launched {
			t.Errorf("%v started claude", own)
		}
	}
}

func TestBanner(t *testing.T) {
	home := t.TempDir()
	text := banner(IO{Getenv: func(k string) string {
		if k == "CLAUDEFORGE_HOME" {
			return home
		}
		return ""
	}})
	for _, want := range []string{"ClaudeForge", "not set up yet", "catalog off", "history metadata", "claudeforge ui"} {
		if !strings.Contains(text, want) {
			t.Errorf("banner lacks %q: %s", want, text)
		}
	}
}
