package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func release(t *testing.T, tamper bool) Source {
	dir := filepath.Join(t.TempDir(), "v9.9.9")
	os.MkdirAll(dir, 0o755)
	name := ArchiveName("v9.9.9", runtime.GOOS, runtime.GOARCH)
	var buf bytes.Buffer
	if runtime.GOOS == "windows" {
		z := zip.NewWriter(&buf)
		w, _ := z.Create("steelgate.exe")
		w.Write([]byte("new binary"))
		z.Close()
	} else {
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		for _, f := range []struct{ name, body string }{{"../evil", "x"}, {"README.md", "docs"}, {"steelgate", "new binary"}} {
			tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg})
			tw.Write([]byte(f.body))
		}
		tw.Close()
		gz.Close()
	}
	os.WriteFile(filepath.Join(dir, name), buf.Bytes(), 0o644)
	sum := sha256.Sum256(buf.Bytes())
	if tamper {
		sum[0] ^= 1
	}
	os.WriteFile(filepath.Join(dir, "checksums.txt"), []byte(hex.EncodeToString(sum[:])+"  "+name+"\n"), 0o644)
	os.WriteFile(filepath.Join(filepath.Dir(dir), "latest.json"), []byte(`{"tag_name": "v9.9.9"}`), 0o644)
	server := httptest.NewServer(http.FileServer(http.Dir(filepath.Dir(dir))))
	t.Cleanup(server.Close)
	return Source{API: server.URL + "/latest.json", Base: server.URL}
}

func TestFetchReplaceAndRollback(t *testing.T) {
	if _, err := os.Stat("/usr/bin/false"); err != nil && runtime.GOOS != "windows" {
		t.Skip()
	}
	s := release(t, false)
	ctx := context.Background()
	tag, err := Latest(ctx, s)
	if err != nil || tag != "v9.9.9" {
		t.Fatalf("latest: %q %v", tag, err)
	}
	binary, _, err := Fetch(ctx, s, tag, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "steelgate")
	os.WriteFile(target, []byte("old binary"), 0o755)
	if err := Replace(target, binary); err != nil {
		t.Fatal(err)
	}
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	if read(target) != "new binary" || read(Previous(target)) != "old binary" {
		t.Fatalf("replace: %q %q", read(target), read(Previous(target)))
	}
	if err := Rollback(target); err != nil || read(target) != "old binary" || read(Previous(target)) != "new binary" {
		t.Fatalf("rollback: %v %q", err, read(target))
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(binary), "..", "evil")); err == nil {
		t.Fatal("a path outside the folder was written")
	}
}

func TestTamperedArchiveAndBadTagAreRefused(t *testing.T) {
	s := release(t, true)
	if _, _, err := Fetch(context.Background(), s, "v9.9.9", t.TempDir()); err == nil {
		t.Fatal("tampered archive accepted")
	}
	if _, _, err := Fetch(context.Background(), s, "latest;rm -rf", t.TempDir()); err == nil {
		t.Fatal("bad tag accepted")
	}
	if err := Rollback(filepath.Join(t.TempDir(), "steelgate")); err == nil {
		t.Fatal("rollback without a previous version succeeded")
	}
}

func TestReleasesBeforeTheRenameKeepTheirNames(t *testing.T) {
	for tag, want := range map[string]string{
		"v0.2.2":  "claudeforge_0.2.2_darwin_arm64.tar.gz",
		"v0.1.0":  "claudeforge_0.1.0_darwin_arm64.tar.gz",
		"v0.3.0":  "steelgate_0.3.0_darwin_arm64.tar.gz",
		"v0.10.1": "steelgate_0.10.1_darwin_arm64.tar.gz",
		"v1.0.0":  "steelgate_1.0.0_darwin_arm64.tar.gz",
	} {
		if got := ArchiveName(tag, "darwin", "arm64"); got != want {
			t.Errorf("%s: %s, want %s", tag, got, want)
		}
	}
	if ArchiveName("v0.2.2", "windows", "amd64") != "claudeforge_0.2.2_windows_amd64.zip" {
		t.Error("Windows archives before the rename keep their name")
	}
}

func TestExtractFindsTheProgramInABridgeArchive(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "claudeforge_0.3.0_darwin_arm64.tar.gz")
	f, _ := os.Create(archive)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	body := []byte("#!/bin/sh\necho bridge\n")
	tw.WriteHeader(&tar.Header{Name: "claudeforge", Mode: 0o755, Size: int64(len(body))})
	tw.Write(body)
	tw.Close()
	gz.Close()
	f.Close()
	got, err := Extract(archive, dir)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(got); string(data) != string(body) {
		t.Fatalf("extracted %q", data)
	}
}

func TestDownloadsOnlyOverSecureConnections(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://github.com/x": true, "http://127.0.0.1:8080/x": true, "http://localhost/x": true,
		"http://evil.example/x": false, "http://127.0.0.1.evil.example/x": false, "https://user@github.com/x": false, "ftp://x": false,
	} {
		if secureURL(raw) != ok {
			t.Errorf("%s: secure=%v, want %v", raw, !ok, ok)
		}
	}
}
