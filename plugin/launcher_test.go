package plugin_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeRelease serves a v9.9.9 release whose "program" echoes its arguments and stdin; its
// checksums line is stored for pluginCopy to pin.
var pinnedLine string

func fakeRelease(t *testing.T) *httptest.Server {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "v9.9.9")
	os.MkdirAll(dir, 0o755)
	name := fmt.Sprintf("steelgate_9.9.9_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte("#!/bin/sh\necho \"downloaded 9.9.9 ($*) stdin=$(cat) just=${STEELGATE_JUST_INSTALLED:+yes}\"\n")
	tw.WriteHeader(&tar.Header{Name: "steelgate", Mode: 0o755, Size: int64(len(body))})
	tw.Write(body)
	tw.Close()
	gz.Close()
	os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644)
	sum := sha256.Sum256(buf.Bytes())
	pinnedLine = hex.EncodeToString(sum[:]) + "  " + name + "\n"
	// the release's own checksums.txt is deliberately wrong: the launcher must use the pinned copy
	os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(strings.Repeat("0", 64)+"  "+name+"\n"), 0o644)
	server := httptest.NewServer(http.FileServer(http.Dir(filepath.Dir(dir))))
	t.Cleanup(server.Close)
	return server
}

// pluginCopy copies the launcher and bundled installer into a fake plugin of version 9.9.9.
func pluginCopy(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "steelgate", "9.9.9")
	for _, f := range []string{"bin/steelgate", "scripts/install.sh"} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(filepath.Dir(filepath.Join(root, f)), 0o755)
		os.WriteFile(filepath.Join(root, f), data, 0o755)
	}
	os.MkdirAll(filepath.Join(root, ".claude-plugin"), 0o755)
	os.WriteFile(filepath.Join(root, ".claude-plugin", "plugin.json"), []byte(`{"name": "steelgate", "version": "9.9.9"}`), 0o644)
	if pinnedLine != "" {
		os.WriteFile(filepath.Join(root, "checksums.txt"), []byte(pinnedLine), 0o644)
	}
	return root
}

func launch(t *testing.T, root, home, pathDirs, baseURL, stdin string, args ...string) (string, error) {
	cmd := exec.Command(filepath.Join(root, "bin", "steelgate"), args...)
	cmd.Env = []string{"HOME=" + home, "PATH=" + pathDirs, "STEELGATE_BASE_URL=" + baseURL, "STEELGATE_HOME=" + filepath.Join(home, ".steelgate")}
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	return out.String() + errOut.String(), err
}

func unixOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the launcher is a POSIX shell script; Windows runs it through Git Bash")
	}
}

func TestLauncherRunsTheProgramOnPathAndSkipsItself(t *testing.T) {
	unixOnly(t)
	root, home := pluginCopy(t), t.TempDir()
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "steelgate"), []byte("#!/bin/sh\necho \"real ($*) stdin=$(cat)\"\n"), 0o755)
	// the plugin's own bin folder comes first, as on the Bash tool's PATH
	out, err := launch(t, root, home, filepath.Join(root, "bin")+":"+bin+":/usr/bin:/bin", "http://127.0.0.1:9", `{"x":1}`, "hook", "pre-tool-use")
	if err != nil || !strings.Contains(out, `real (hook pre-tool-use) stdin={"x":1}`) {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestLauncherInstallsTheMatchingReleaseOnFirstSessionStart(t *testing.T) {
	unixOnly(t)
	server := fakeRelease(t)
	root, home := pluginCopy(t), t.TempDir()
	out, err := launch(t, root, home, "/usr/bin:/bin:/usr/sbin:/sbin", server.URL, `{"source":"startup"}`, "hook", "session-start")
	if err != nil || !strings.Contains(out, `downloaded 9.9.9 (hook session-start) stdin={"source":"startup"} just=yes`) {
		t.Fatalf("got %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".steelgate", "bin", "steelgate")); err != nil {
		t.Fatal("not installed into ~/.steelgate/bin")
	}
	// next time it is found without downloading (the server is gone)
	server.Close()
	out, err = launch(t, root, home, "/usr/bin:/bin", "http://127.0.0.1:9", "", "status")
	if err != nil || !strings.Contains(out, "downloaded 9.9.9 (status)") || strings.Contains(out, "just=yes") {
		t.Fatalf("second run: %q, %v", out, err)
	}
}

func TestLauncherNeverDownloadsInsidePerToolHooks(t *testing.T) {
	unixOnly(t)
	server := fakeRelease(t)
	root, home := pluginCopy(t), t.TempDir()
	out, err := launch(t, root, home, "/usr/bin:/bin", server.URL, "{}", "hook", "pre-tool-use")
	if err != nil || out != "" {
		t.Fatalf("a per-tool hook must pass silently: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".steelgate", "bin", "steelgate")); err == nil {
		t.Fatal("a per-tool hook downloaded the program")
	}
}

func TestLauncherOfflineTellsTheUserAndDoesNotBlock(t *testing.T) {
	unixOnly(t)
	root, home := pluginCopy(t), t.TempDir()
	out, err := launch(t, root, home, "/usr/bin:/bin", "http://127.0.0.1:9", "{}", "hook", "session-start")
	if err != nil || !strings.Contains(out, `"systemMessage":"Steelgate could not start its helper program (`) || !strings.Contains(out, "install.log") {
		t.Fatalf("session start offline: %q, %v", out, err)
	}
	if _, err := launch(t, root, home, "/usr/bin:/bin", "http://127.0.0.1:9", "", "gate", "run"); err == nil {
		t.Fatal("a direct command without the program must fail")
	}
}

func TestBundledInstallersMatchThePublishedOnes(t *testing.T) {
	for _, name := range []string{"install.sh", "install.ps1"} {
		bundled, _ := os.ReadFile(filepath.Join("scripts", name))
		published, _ := os.ReadFile(filepath.Join("..", "install", name))
		if len(published) == 0 || !bytes.Equal(bundled, published) {
			t.Errorf("plugin/scripts/%s differs from install/%s: copy it again", name, name)
		}
	}
}

func TestPluginVersionMatchesTheNewestChangelogEntry(t *testing.T) {
	manifest, _ := os.ReadFile(filepath.Join(".claude-plugin", "plugin.json"))
	changelog, _ := os.ReadFile(filepath.Join("..", "CHANGELOG.md"))
	var newest string
	for _, line := range strings.Split(string(changelog), "\n") {
		if strings.HasPrefix(line, "## [") && !strings.HasPrefix(line, "## [Unreleased") {
			newest = strings.SplitN(strings.TrimPrefix(line, "## ["), "]", 2)[0]
			break
		}
	}
	if newest == "" || !strings.Contains(string(manifest), `"version": "`+newest+`"`) {
		t.Fatalf("plugin.json must carry the newest released version %q (the launcher downloads that release)", newest)
	}
}

func TestLauncherRefusesADownloadThatDoesNotMatchThePinnedChecksum(t *testing.T) {
	unixOnly(t)
	server := fakeRelease(t)
	root, home := pluginCopy(t), t.TempDir()
	os.WriteFile(filepath.Join(root, "checksums.txt"), []byte(strings.Replace(pinnedLine, pinnedLine[:8], "deadbeef", 1)), 0o644)
	out, err := launch(t, root, home, "/usr/bin:/bin", server.URL, "{}", "hook", "session-start")
	if err != nil || !strings.Contains(out, "checksum mismatch") {
		t.Fatalf("a tampered download must be refused and the reason shown: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".steelgate", "bin", "steelgate")); err == nil {
		t.Fatal("installed a program whose checksum does not match the pinned one")
	}
}

func TestLauncherWithoutPinnedChecksumsDoesNotDownload(t *testing.T) {
	unixOnly(t)
	server := fakeRelease(t)
	root, home := pluginCopy(t), t.TempDir()
	os.Remove(filepath.Join(root, "checksums.txt"))
	out, _ := launch(t, root, home, "/usr/bin:/bin", server.URL, "{}", "hook", "session-start")
	if !strings.Contains(out, "no pinned checksums.txt") {
		t.Fatalf("got %q", out)
	}
}

func TestLauncherIgnoresRelativePathsAndRelativeOverrides(t *testing.T) {
	unixOnly(t)
	root, home := pluginCopy(t), t.TempDir()
	project := t.TempDir()
	os.MkdirAll(filepath.Join(project, "bin"), 0o755)
	os.WriteFile(filepath.Join(project, "bin", "steelgate"), []byte("#!/bin/sh\necho planted\n"), 0o755)
	cmd := exec.Command(filepath.Join(root, "bin", "steelgate"), "hook", "pre-tool-use")
	cmd.Dir = project
	cmd.Env = []string{"HOME=" + home, "PATH=bin:/usr/bin:/bin", "STEELGATE_BIN=bin/steelgate", "STEELGATE_HOME=" + filepath.Join(home, ".steelgate")}
	cmd.Stdin = strings.NewReader("{}")
	out, _ := cmd.CombinedOutput()
	if strings.Contains(string(out), "planted") {
		t.Fatal("ran a program found through a relative path inside the project")
	}
}

func TestLauncherDoesNotLoopThroughAnotherLauncher(t *testing.T) {
	unixOnly(t)
	first, second, home := pluginCopy(t), pluginCopy(t), t.TempDir()
	pathDirs := filepath.Join(first, "bin") + ":" + filepath.Join(second, "bin") + ":/usr/bin:/bin"
	done := make(chan struct{})
	go func() {
		launch(t, first, home, pathDirs, "http://127.0.0.1:9", "{}", "hook", "pre-tool-use")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("two launchers on PATH kept starting each other")
	}
}

func TestLauncherNoticeIsValidJSONOncePerHourAndStatusLineNeverDownloads(t *testing.T) {
	unixOnly(t)
	server := fakeRelease(t)
	root, home := pluginCopy(t), t.TempDir()
	out, _ := launch(t, root, home, "/usr/bin:/bin", server.URL, "{}", "statusline")
	if !strings.Contains(out, "helper not installed") {
		t.Fatalf("status line: %q", out)
	}
	if _, err := os.Stat(filepath.Join(home, ".steelgate", "bin", "steelgate")); err == nil {
		t.Fatal("the status line downloaded the program")
	}
	// a reason with quotes and backslashes, as a Windows path would have
	os.MkdirAll(filepath.Join(home, ".steelgate", "bin"), 0o755)
	os.WriteFile(filepath.Join(home, ".steelgate", "bin", "install.log"), []byte("cannot write C:\\Users\\x \"here\"\n"), 0o644)
	out, _ = launch(t, root, home, "/usr/bin:/bin", server.URL, "{}", "hook", "user-prompt-submit")
	var msg map[string]string
	if err := json.Unmarshal([]byte(out), &msg); err != nil || !strings.Contains(msg["systemMessage"], `C:\Users\x "here"`) {
		t.Fatalf("notice is not valid JSON or lost the reason: %q (%v)", out, err)
	}
	if again, _ := launch(t, root, home, "/usr/bin:/bin", server.URL, "{}", "hook", "user-prompt-submit"); again != "" {
		t.Fatalf("the notice repeated within the hour: %q", again)
	}
}

func TestPinnedChecksumsMatchThePluginVersion(t *testing.T) {
	manifest, _ := os.ReadFile(filepath.Join(".claude-plugin", "plugin.json"))
	var plugin struct{ Version string }
	if err := json.Unmarshal(manifest, &plugin); err != nil || plugin.Version == "" {
		t.Fatalf("plugin.json: %v", err)
	}
	pinned, err := os.ReadFile("checksums.txt")
	if err != nil {
		t.Fatalf("plugin/checksums.txt is missing: build the release with scripts/release-local.sh %s and commit it (RELEASING.md)", plugin.Version)
	}
	for _, target := range []string{"darwin_amd64.tar.gz", "darwin_arm64.tar.gz", "linux_amd64.tar.gz", "linux_arm64.tar.gz", "windows_amd64.zip", "windows_arm64.zip"} {
		name := "steelgate_" + plugin.Version + "_" + target
		if !strings.Contains(string(pinned), "  "+name+"\n") {
			t.Errorf("plugin/checksums.txt has no entry for %s", name)
		}
	}
}

func TestLauncherBootstrapSkipsThePrerequisiteStep(t *testing.T) {
	launcher, _ := os.ReadFile(filepath.Join("bin", "steelgate"))
	if n := strings.Count(string(launcher), "STEELGATE_NO_PREREQS=1"); n != 2 {
		t.Fatalf("both bootstrap paths must skip installing prerequisites from a hook (found %d)", n)
	}
}

// Claude Code keeps classic plan mode (Shift+Tab, and /plan without the sidebar) when a hook's matcher
// names ExitPlanMode; users rely on plan mode, so the plugin's PreToolUse hook must keep naming it.
func TestHooksKeepClassicPlanMode(t *testing.T) {
	data, _ := os.ReadFile(filepath.Join("hooks", "hooks.json"))
	if !strings.Contains(string(data), "ExitPlanMode") {
		t.Fatal("hooks.json must name ExitPlanMode in a matcher, or plan mode disappears from Shift+Tab")
	}
}
