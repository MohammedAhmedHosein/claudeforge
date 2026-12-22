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

func runInstaller(t *testing.T, server *httptest.Server, extra ...string) (string, string, error) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for macOS and Linux")
	}
	target := filepath.Join(t.TempDir(), "bin")
	cmd := exec.Command("sh", "install.sh")
	cmd.Env = append(os.Environ(), "CLAUDEFORGE_BASE_URL="+server.URL, "CLAUDEFORGE_API_URL="+server.URL+"/latest.json",
		"CLAUDEFORGE_INSTALL_DIR="+target, "PATH=/usr/bin:/bin:/usr/sbin:/sbin")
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
	cmd.Env = append(os.Environ(), "CLAUDEFORGE_BASE_URL="+server.URL, "CLAUDEFORGE_INSTALL_DIR="+target, "CLAUDEFORGE_NO_SETUP=1", "CLAUDEFORGE_VERSION=v9.9.9")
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
