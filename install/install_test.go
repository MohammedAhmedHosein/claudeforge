package install_test

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// release builds a fake release whose "binary" is a shell script, serves it, and returns the server.
func release(t *testing.T, tamper bool) *httptest.Server {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "v9.9.9")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("claudeforge_9.9.9_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	file, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	body := []byte("#!/bin/sh\necho \"claudeforge 9.9.9 ($*)\"\n")
	tw.WriteHeader(&tar.Header{Name: "claudeforge", Mode: 0o755, Size: int64(len(body))})
	tw.Write(body)
	tw.Close()
	gz.Close()
	file.Close()
	data, _ := os.ReadFile(filepath.Join(dir, name))
	sum := sha256.Sum256(data)
	if tamper {
		sum[0] ^= 0xff
	}
	os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(hex.EncodeToString(sum[:])+"  "+name+"\n"), 0o644)
	os.WriteFile(filepath.Join(filepath.Dir(dir), "latest.json"), []byte(`{"tag_name": "v9.9.9", "name": "x"}`), 0o644)
	server := httptest.NewServer(http.FileServer(http.Dir(filepath.Dir(dir))))
	t.Cleanup(server.Close)
	return server
}

// fakeClaude is a stand-in for Claude Code: it reports the version stored in $HOME/.claude-version
// (2.1.400 by default) and `claude update` moves it to 2.1.400.
const fakeClaude = "#!/bin/sh\nv=$(cat \"$HOME/.claude-version\" 2>/dev/null || echo 2.1.400)\n" +
	"case \"$1\" in --version) echo \"$v (Claude Code)\" ;; update) echo 2.1.400 > \"$HOME/.claude-version\"; echo updated ;; esac\n"

// machine is a fake home with stand-ins for the prerequisites; withClaude puts Claude Code on PATH.
func machine(t *testing.T, withClaude bool) (home, bin string) {
	t.Helper()
	home, bin = t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\necho 'git version 2.40.0'\n"), 0o755)
	if withClaude {
		os.WriteFile(filepath.Join(bin, "claude"), []byte(fakeClaude), 0o755)
	}
	return home, bin
}

// cleanEnv is the test process's environment without the developer's own ClaudeForge settings.
func cleanEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "CLAUDEFORGE_") {
			env = append(env, kv)
		}
	}
	return env
}

func runInstaller(t *testing.T, server *httptest.Server, extra ...string) (string, string, error) {
	home, bin := machine(t, true)
	return runOn(t, server, home, bin, extra...)
}

func runOn(t *testing.T, server *httptest.Server, home, bin string, extra ...string) (string, string, error) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for macOS and Linux")
	}
	target := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(cleanEnv(), "CLAUDEFORGE_BASE_URL="+server.URL, "CLAUDEFORGE_API_URL="+server.URL+"/latest.json",
		"CLAUDEFORGE_INSTALL_DIR="+target, "HOME="+home, "PATH="+bin+":/usr/bin:/bin:/usr/sbin:/sbin")
	cmd.Env = append(cmd.Env, extra...)
	out, err := cmd.CombinedOutput()
	return target, string(out), err
}

func TestInstallsVerifiedBinaryAndRunsSetup(t *testing.T) {
	target, out, err := runInstaller(t, release(t, false))
	if err != nil {
		t.Fatalf("installer failed: %v\n%s", err, out)
	}
	for _, want := range []string{"Verified: SHA-256 checksum matches", "Installed: claudeforge 9.9.9", "claudeforge 9.9.9 (install)"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if info, err := os.Stat(filepath.Join(target, "claudeforge")); err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("binary not installed executable: %v", err)
	}
}

func TestRefusesATamperedArchive(t *testing.T) {
	target, out, err := runInstaller(t, release(t, true), "CLAUDEFORGE_NO_SETUP=1")
	if err == nil || !strings.Contains(out, "checksum mismatch") {
		t.Fatalf("tampered archive was not refused: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(target, "claudeforge")); err == nil {
		t.Fatal("a binary was installed despite the mismatch")
	}
}

func TestKeepsThePreviousBinaryAndHonoursNoSetup(t *testing.T) {
	server := release(t, false)
	target, out, err := runInstaller(t, server, "CLAUDEFORGE_NO_SETUP=1", "CLAUDEFORGE_VERSION=v9.9.9")
	if err != nil || strings.Contains(out, "(install)") {
		t.Fatalf("setup ran or install failed: %v\n%s", err, out)
	}
	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(cleanEnv(), "CLAUDEFORGE_BASE_URL="+server.URL, "CLAUDEFORGE_INSTALL_DIR="+target, "CLAUDEFORGE_NO_SETUP=1", "CLAUDEFORGE_VERSION=v9.9.9",
		"CLAUDEFORGE_NO_PREREQS=1", "HOME="+t.TempDir())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("second install failed: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(target, "claudeforge.previous")); err != nil {
		t.Fatal("the previous binary was not kept for rollback")
	}
}

func TestRejectsAMalformedTag(t *testing.T) {
	_, out, err := runInstaller(t, release(t, false), "CLAUDEFORGE_VERSION=latest;rm")
	if err == nil || !strings.Contains(out, "unexpected release tag") {
		t.Fatalf("bad tag accepted: %v\n%s", err, out)
	}
}

func TestPowerShellInstaller(t *testing.T) {
	pwsh, err := exec.LookPath("pwsh")
	if err != nil || runtime.GOOS != "windows" {
		t.Skip("runs on Windows CI with pwsh")
	}
	_ = pwsh // covered by the windows job in .github/workflows/ci.yml
}

func TestRefusesInsecureDownloadURLs(t *testing.T) {
	server := release(t, false)
	_, out, err := runInstaller(t, server, "CLAUDEFORGE_BASE_URL=http://example.com/releases", "CLAUDEFORGE_VERSION=v9.9.9")
	if err == nil || !strings.Contains(out, "insecure connection") {
		t.Fatalf("plain http to a remote host must be refused: %v\n%s", err, out)
	}
}

// withClaudeInstaller serves a stand-in for Anthropic's installer that puts claude in ~/.local/bin.
// It reads all of its input first, as an installer that asks questions might.
func withClaudeInstaller(t *testing.T) string {
	t.Helper()
	script := "#!/bin/bash\ncat >/dev/null\nmkdir -p \"$HOME/.local/bin\"\ncat > \"$HOME/.local/bin/claude\" <<'EOF'\n" + fakeClaude + "EOF\nchmod +x \"$HOME/.local/bin/claude\"\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(script)) }))
	t.Cleanup(server.Close)
	return server.URL + "/install.sh"
}

func TestReportsReadyPrerequisites(t *testing.T) {
	_, out, err := runInstaller(t, release(t, false))
	if err != nil || !strings.Contains(out, "Ready: Claude Code 2.1.400 and git found") {
		t.Fatalf("prerequisites not reported ready: %v\n%s", err, out)
	}
}

func TestInstallsMissingClaudeCodeWhenAllowed(t *testing.T) {
	home, bin := machine(t, false)
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_YES=1", "CLAUDEFORGE_CLAUDE_INSTALLER_URL="+withClaudeInstaller(t))
	if err != nil {
		t.Fatalf("installer failed: %v\n%s", err, out)
	}
	for _, want := range []string{"Needs: Claude Code", "Claude: Claude Code 2.1.400", "claudeforge 9.9.9 (install)"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestLeavesMissingClaudeCodeAloneWithoutConsent(t *testing.T) {
	home, bin := machine(t, false)
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_CLAUDE_INSTALLER_URL="+withClaudeInstaller(t))
	if err != nil {
		t.Fatalf("installer failed: %v\n%s", err, out)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".local", "bin", "claude")); statErr == nil {
		t.Fatal("Claude Code was installed without consent")
	}
	for _, want := range []string{"Skipped: install them yourself", "curl -fsSL https://claude.ai/install.sh | bash", "once Claude Code is installed, run `claudeforge install`"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "(install)") {
		t.Errorf("connecting to a missing Claude Code must be skipped:\n%s", out)
	}
}

func TestUpdatesAnOldClaudeCode(t *testing.T) {
	home, bin := machine(t, true)
	os.WriteFile(filepath.Join(home, ".claude-version"), []byte("2.1.100\n"), 0o644)
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_YES=1")
	if err != nil || !strings.Contains(out, "updating Claude Code 2.1.100") || !strings.Contains(out, "Claude: Claude Code 2.1.400") {
		t.Fatalf("an old Claude Code was not updated: %v\n%s", err, out)
	}
}

func TestRefusesAnInsecureClaudeInstaller(t *testing.T) {
	home, bin := machine(t, false)
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_YES=1", "CLAUDEFORGE_CLAUDE_INSTALLER_URL=http://example.com/install.sh")
	if err == nil || !strings.Contains(out, "insecure connection") {
		t.Fatalf("a plain-http Claude Code installer must be refused: %v\n%s", err, out)
	}
}

// Under `curl | sh` the shell reads the rest of the script from stdin: a program the installer starts
// must not be able to swallow it.
func TestPipedInstallSurvivesAChildThatReadsStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for macOS and Linux")
	}
	home, bin := machine(t, false)
	server := release(t, false)
	script, _ := os.ReadFile("install.sh")
	cmd := exec.Command("sh")
	cmd.Stdin = strings.NewReader(string(script))
	cmd.Env = append(cleanEnv(), "CLAUDEFORGE_BASE_URL="+server.URL, "CLAUDEFORGE_API_URL="+server.URL+"/latest.json",
		"CLAUDEFORGE_INSTALL_DIR="+filepath.Join(t.TempDir(), "bin"), "HOME="+home, "PATH="+bin+":/usr/bin:/bin:/usr/sbin:/sbin",
		"CLAUDEFORGE_YES=1", "CLAUDEFORGE_CLAUDE_INSTALLER_URL="+withClaudeInstaller(t))
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "Installed: claudeforge 9.9.9") || !strings.Contains(string(out), "claudeforge 9.9.9 (install)") {
		t.Fatalf("the piped installer stopped early: %v\n%s", err, out)
	}
}

// The default install folder is also where Anthropic's installer puts claude: after installing
// Claude Code, the installer must still tell the user to put that folder on PATH.
func TestPathHintSurvivesInstallingClaudeCode(t *testing.T) {
	home, bin := machine(t, false)
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_YES=1", "CLAUDEFORGE_INSTALL_DIR="+filepath.Join(home, ".local", "bin"),
		"CLAUDEFORGE_CLAUDE_INSTALLER_URL="+withClaudeInstaller(t))
	if err != nil || !strings.Contains(out, "PATH: add ~/.local/bin to PATH so new terminals find claudeforge and claude") {
		t.Fatalf("the PATH hint is missing after installing Claude Code: %v\n%s", err, out)
	}
}

func TestRefusesABadClaudeInstallerBeforeDoingAnything(t *testing.T) {
	home, bin := machine(t, true)
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_CLAUDE_INSTALLER_URL=ftp://example.com/x")
	if err == nil || !strings.Contains(out, "refusing to download the Claude Code installer") || strings.Contains(out, "Installed:") {
		t.Fatalf("a bad installer URL must stop the run first: %v\n%s", err, out)
	}
}

func TestPrerequisiteSettingsDoNotBreakAHelperDownload(t *testing.T) {
	// The plugin's launcher passes the user's environment with CLAUDEFORGE_NO_PREREQS=1: a Claude Code
	// installer URL set there must not matter.
	home, bin := machine(t, true)
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_NO_PREREQS=1", "CLAUDEFORGE_NO_SETUP=1", "CLAUDEFORGE_CLAUDE_INSTALLER_URL=http://mirror.example/install.sh")
	if err != nil || !strings.Contains(out, "Installed: claudeforge 9.9.9") {
		t.Fatalf("an unused installer URL stopped the download: %v\n%s", err, out)
	}
}

func TestUnreadableClaudeVersionCountsAsFound(t *testing.T) {
	home, bin := machine(t, false)
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho 'Claude Code (beta)'\n"), 0o755)
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_NO_SETUP=1")
	if err != nil || !strings.Contains(out, "Ready: Claude Code (version not readable) and git found") {
		t.Fatalf("an unreadable version must count as found: %v\n%s", err, out)
	}
}

func TestReportsAFailedUpdate(t *testing.T) {
	home, bin := machine(t, false)
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n[ \"$1\" = --version ] && echo '2.1.100 (Claude Code)'\nexit 0\n"), 0o755)
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_YES=1")
	if err != nil || !strings.Contains(out, "is older than 2.1.300 and could not be updated") || strings.Contains(out, "(install)") {
		t.Fatalf("a failed update must be reported and setup skipped: %v\n%s", err, out)
	}
}

func TestNoPathHintForAClaudeAlreadyOnPath(t *testing.T) {
	home, bin := machine(t, true) // claude on PATH
	os.MkdirAll(filepath.Join(home, ".local", "bin"), 0o755)
	os.WriteFile(filepath.Join(home, ".local", "bin", "claude"), []byte(fakeClaude), 0o755) // a stale copy
	_, out, err := runOn(t, release(t, false), home, bin, "CLAUDEFORGE_NO_SETUP=1")
	if err != nil || strings.Contains(out, "~/.local/bin") {
		t.Fatalf("no PATH advice for ~/.local/bin when claude is already found: %v\n%s", err, out)
	}
}
