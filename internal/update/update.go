// Package update replaces the steelgate binary with a verified release and can roll it back.
package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Repo hosts the releases.
const Repo = "MohammedAhmedHosein/steelgate"

// FormerRepo is where releases before v0.3.0 were built, when Steelgate was called ClaudeForge;
// their files and signatures carry that name, and GitHub redirects it to Repo.
const FormerRepo = "MohammedAhmedHosein/claudeforge"

// Name is the program's name inside a release's files: claudeforge before v0.3.0, steelgate since,
// so rolling back to a 0.2.x release still finds its files.
func Name(tag string) string {
	var major, minor int
	if _, err := fmt.Sscanf(strings.TrimPrefix(tag, "v"), "%d.%d", &major, &minor); err == nil && major == 0 && minor < 3 {
		return "claudeforge"
	}
	return "steelgate"
}

// Source says where releases come from; both URLs can be overridden for mirrors and tests.
type Source struct {
	API  string // latest-release JSON
	Base string // <Base>/<tag>/<file>
}

// secureURL accepts https, and plain http only to this computer (local mirrors and tests), as the
// installers do; URLs with credentials or an @ are refused.
func secureURL(raw string) bool {
	if strings.Contains(raw, "@") {
		return false
	}
	return strings.HasPrefix(raw, "https://") || regexp.MustCompile(`^http://(127\.0\.0\.1|localhost)(:\d+)?(/|$)`).MatchString(raw)
}

// DefaultSource reads STEELGATE_API_URL and STEELGATE_BASE_URL, falling back to GitHub.
func DefaultSource(getenv func(string) string) Source {
	s := Source{API: "https://api.github.com/repos/" + Repo + "/releases/latest", Base: "https://github.com/" + Repo + "/releases/download"}
	if v := getenv("STEELGATE_API_URL"); v != "" {
		s.API = v
	}
	if v := getenv("STEELGATE_BASE_URL"); v != "" {
		s.Base = v
	}
	return s
}

var tagPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+(-[\w.]+)?$`)

var client = &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	if !secureURL(req.URL.String()) {
		return fmt.Errorf("refusing a redirect to an insecure address: %s", req.URL.Redacted())
	}
	return nil
}}

func get(ctx context.Context, url string, w io.Writer) error {
	if !secureURL(url) {
		return fmt.Errorf("refusing to download over an insecure connection: %s (https, or http to this computer only)", url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "steelgate-update")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	_, err = io.Copy(w, io.LimitReader(resp.Body, 200<<20))
	return err
}

// Latest returns the newest release tag.
func Latest(ctx context.Context, s Source) (string, error) {
	var buf strings.Builder
	if err := get(ctx, s.API, &buf); err != nil {
		return "", err
	}
	var r struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal([]byte(buf.String()), &r); err != nil || !tagPattern.MatchString(r.Tag) {
		return "", fmt.Errorf("could not read a release tag from %s", s.API)
	}
	return r.Tag, nil
}

// ArchiveName is the release file for a platform, as GoReleaser names it.
func ArchiveName(tag, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("%s_%s_%s_%s%s", Name(tag), strings.TrimPrefix(tag, "v"), goos, goarch, ext)
}

// Fetch downloads and verifies the archive for this platform into dir and returns the extracted binary.
// signed reports whether cosign verified the signature on checksums.txt.
func Fetch(ctx context.Context, s Source, tag, dir string) (binary string, signed bool, err error) {
	if !tagPattern.MatchString(tag) {
		return "", false, fmt.Errorf("unexpected release tag %q", tag)
	}
	name := ArchiveName(tag, runtime.GOOS, runtime.GOARCH)
	archive, sums := filepath.Join(dir, name), filepath.Join(dir, "checksums.txt")
	for file, url := range map[string]string{archive: s.Base + "/" + tag + "/" + name, sums: s.Base + "/" + tag + "/checksums.txt"} {
		f, err := os.Create(file)
		if err != nil {
			return "", false, err
		}
		err = get(ctx, url, f)
		f.Close()
		if err != nil {
			return "", false, err
		}
	}
	if err := Verify(archive, sums, name); err != nil {
		return "", false, err
	}
	if _, err := exec.LookPath("cosign"); err == nil {
		if err := verifySignature(ctx, s, tag, dir, sums); err != nil {
			return "", false, err
		}
		signed = true
	}
	binary, err = Extract(archive, dir)
	return binary, signed, err
}

// Verify checks the archive's SHA-256 against checksums.txt.
func Verify(archive, sums, name string) error {
	data, err := os.ReadFile(sums)
	if err != nil {
		return err
	}
	expected := ""
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			expected = strings.ToLower(fields[0])
		}
	}
	if expected == "" {
		return fmt.Errorf("checksums.txt has no entry for %s", name)
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	if got := hex.EncodeToString(h.Sum(nil)); got != expected {
		return fmt.Errorf("checksum mismatch for %s: refusing to install", name)
	}
	return nil
}

func verifySignature(ctx context.Context, s Source, tag, dir, sums string) error {
	for _, ext := range []string{".sig", ".pem"} {
		f, err := os.Create(sums + ext)
		if err != nil {
			return err
		}
		err = get(ctx, s.Base+"/"+tag+"/checksums.txt"+ext, f)
		f.Close()
		if err != nil {
			return fmt.Errorf("cosign is installed but the release signature could not be downloaded: %v", err)
		}
	}
	out, err := exec.CommandContext(ctx, "cosign", "verify-blob", "--certificate", sums+".pem", "--signature", sums+".sig",
		"--certificate-identity", "https://github.com/"+map[bool]string{true: FormerRepo, false: Repo}[Name(tag) == "claudeforge"]+"/.github/workflows/release.yml@refs/tags/"+tag,
		"--certificate-oidc-issuer", "https://token.actions.githubusercontent.com", sums).CombinedOutput()
	if err != nil {
		return fmt.Errorf("signature verification failed: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// Extract pulls only the program out of a tar.gz or zip archive: steelgate, or claudeforge in a
// release from before the rename.
func Extract(archive, dir string) (string, error) {
	want := "steelgate"
	if strings.HasPrefix(filepath.Base(archive), "claudeforge_") {
		want = "claudeforge"
	}
	if strings.HasSuffix(archive, ".zip") {
		want += ".exe"
	}
	target := filepath.Join(dir, "extracted-"+want)
	write := func(r io.Reader) error {
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, io.LimitReader(r, 200<<20))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	}
	if strings.HasSuffix(archive, ".zip") {
		z, err := zip.OpenReader(archive)
		if err != nil {
			return "", err
		}
		defer z.Close()
		for _, f := range z.File {
			if f.Name == want {
				r, err := f.Open()
				if err != nil {
					return "", err
				}
				defer r.Close()
				return target, write(r)
			}
		}
		return "", fmt.Errorf("the archive has no %s", want)
	}
	f, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return "", fmt.Errorf("the archive has no %s", want)
		}
		if err != nil {
			return "", err
		}
		if h.Name == want && h.Typeflag == tar.TypeReg {
			return target, write(tr)
		}
	}
}

// Previous is where the replaced binary is kept.
func Previous(target string) string { return target + ".previous" }

// Replace installs newBinary at target, keeping the current one for Rollback. Renaming a running
// executable is allowed on every supported system, so the swap works while steelgate runs.
func Replace(target, newBinary string) error {
	staged := target + ".new"
	if err := copyFile(newBinary, staged); err != nil {
		return err
	}
	if _, err := os.Stat(target); err == nil {
		os.Remove(Previous(target))
		if err := os.Rename(target, Previous(target)); err != nil {
			os.Remove(staged)
			return err
		}
	}
	if err := os.Rename(staged, target); err != nil {
		os.Rename(Previous(target), target)
		return err
	}
	return nil
}

// Rollback swaps the previous binary back in; running it twice returns to the newer one.
func Rollback(target string) error {
	previous := Previous(target)
	if _, err := os.Stat(previous); err != nil {
		return errors.New("no previous version is kept next to " + target)
	}
	swap := target + ".swap"
	if err := os.Rename(target, swap); err != nil {
		return err
	}
	if err := os.Rename(previous, target); err != nil {
		os.Rename(swap, target)
		return err
	}
	return os.Rename(swap, previous)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
