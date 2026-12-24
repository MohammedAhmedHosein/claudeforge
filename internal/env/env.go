// Package env finds out what the machine offers: OS, Claude Code, its configuration and helper tools.
package env

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// MinClaude is the oldest Claude Code version whose hook and plugin features Steelgate relies on
// (exec-form hooks, agent_type in hook input, updatedToolOutput, plugin validate --strict).
// Development and tests used 2.1.353.
const MinClaude = "2.1.300"

// Getenv reads an environment variable; tests pass their own.
type Getenv func(string) string

// Report is what Detect found.
type Report struct {
	OS, Arch      string
	ClaudePath    string
	ClaudeVersion string
	ClaudeDir     string
	ForgeHome     string
	SelfPath      string
	Tools         map[string]string
}

// ClaudeDir is Claude Code's configuration folder: $CLAUDE_CONFIG_DIR or ~/.claude.
func ClaudeDir(getenv Getenv) string {
	if dir := getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir
	}
	return filepath.Join(home(getenv), ".claude")
}

// ForgeHome is Steelgate's own data folder: $STEELGATE_HOME or ~/.steelgate. Until 0.5.0 it falls
// back to ClaudeForge's folder (the former name) while that one holds the data and the new one does
// not yet; `steelgate install` moves it.
func ForgeHome(getenv Getenv) string {
	if dir := getenv("STEELGATE_HOME"); dir != "" {
		return dir
	}
	dir := filepath.Join(home(getenv), ".steelgate")
	if legacy := LegacyHome(getenv); !exists(filepath.Join(dir, "forge.db")) && exists(filepath.Join(legacy, "forge.db")) {
		return legacy
	}
	return dir
}

// NewHome is where Steelgate keeps its data once any old folder has moved: $STEELGATE_HOME or
// ~/.steelgate, without ForgeHome's fallback.
func NewHome(getenv Getenv) string {
	if dir := getenv("STEELGATE_HOME"); dir != "" {
		return dir
	}
	return filepath.Join(home(getenv), ".steelgate")
}

// LegacyHome is the data folder of ClaudeForge, Steelgate's former name.
func LegacyHome(getenv Getenv) string {
	if dir := getenv("CLAUDEFORGE_HOME"); dir != "" {
		return dir
	}
	return filepath.Join(home(getenv), ".claudeforge")
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// UserHome is the user's home folder: $HOME, then %USERPROFILE%.
func UserHome(getenv Getenv) string { return home(getenv) }

func home(getenv Getenv) string {
	for _, name := range []string{"HOME", "USERPROFILE"} {
		if dir := getenv(name); dir != "" {
			return dir
		}
	}
	if dir, _ := os.UserHomeDir(); dir != "" {
		return dir
	}
	// With HOME unset, ask the system rather than fall back to a folder relative to the project.
	if u, err := user.Current(); err == nil && u.HomeDir != "" {
		return u.HomeDir
	}
	return "" // unknown: cli.Main refuses to start rather than use a shared or relative folder
}

// OptionalTools are looked up on PATH; none of them is required.
var OptionalTools = []string{"git", "gh", "cosign", "rtk", "graphify", "typescript-language-server", "gopls", "pyright-langserver", "rust-analyzer", "jdtls"}

// Detect gathers the report. It never fails; missing things are empty.
func Detect(getenv Getenv) Report {
	r := Report{OS: runtime.GOOS, Arch: runtime.GOARCH, ClaudeDir: ClaudeDir(getenv), ForgeHome: ForgeHome(getenv), Tools: map[string]string{}}
	r.SelfPath, _ = exec.LookPath("steelgate")
	if path, err := exec.LookPath("claude"); err == nil {
		r.ClaudePath = path
		r.ClaudeVersion = claudeVersion(path)
	}
	for _, tool := range OptionalTools {
		if path, err := exec.LookPath(tool); err == nil {
			r.Tools[tool] = path
		}
	}
	return r
}

var versionPattern = regexp.MustCompile(`\b(\d+\.\d+\.\d+)\b`)

func claudeVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return ""
	}
	return ParseVersion(string(out))
}

// ParseVersion pulls "2.1.353" out of "2.1.353 (Claude Code)".
func ParseVersion(text string) string {
	return versionPattern.FindString(text)
}

// AtLeast reports whether version a >= b; malformed versions compare as 0.
func AtLeast(a, b string) bool {
	pa, pb := parts(a), parts(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return true
}

func parts(v string) [3]int {
	var out [3]int
	for i, p := range strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3) {
		n, _ := strconv.Atoi(strings.TrimFunc(p, func(r rune) bool { return r < '0' || r > '9' }))
		out[i] = n
	}
	return out
}
