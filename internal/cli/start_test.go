package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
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

func TestWelcome(t *testing.T) {
	home := t.TempDir()
	var b bytes.Buffer
	p := term.New(&b, func(string) string { return "" })
	welcome(p, IO{Getenv: func(k string) string {
		if k == "CLAUDEFORGE_HOME" {
			return home
		}
		return ""
	}})
	for _, want := range []string{"ClaudeForge v", "not set up yet", "catalog off", "history metadata", "claudeforge ui", "claudeforge --resume"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("welcome lacks %q:\n%s", want, b.String())
		}
	}
}

func TestClaudeforgeOpensAProjectFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as a fake claude")
	}
	bin, project := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	back, _ := os.Getwd()
	defer os.Chdir(back)
	var cwd string
	var got []string
	launchClaude = func(path string, args []string, io IO) int {
		cwd, _ = os.Getwd()
		got = args
		return 0
	}
	defer func() { launchClaude = execClaude }()
	code := Main([]string{project, "--resume"}, IO{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Getenv: func(string) string { return "" }})
	want, _ := filepath.EvalSymlinks(project)
	if real, _ := filepath.EvalSymlinks(cwd); code != 0 || real != want || strings.Join(got, " ") != "--resume" {
		t.Fatalf("code %d, started in %q (want %q) with %v", code, cwd, want, got)
	}
}

func TestPrintableDropsEscapeSequences(t *testing.T) {
	if got := printable("main\x1b]52;c;ZXZpbA==\x07x", 60); strings.ContainsAny(got, "\x1b\x07") {
		t.Fatalf("control characters kept: %q", got)
	}
	if got := printable(strings.Repeat("a", 80), 10); got != "aaaaaaaaaa…" {
		t.Fatalf("not shortened: %q", got)
	}
}
