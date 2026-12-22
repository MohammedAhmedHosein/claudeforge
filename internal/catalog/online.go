package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
)

// Online is an opt-in second source of skills: the public skills.sh index. Only the search words
// a person or Claude types are sent; nothing is installed. A skill is read after skills.sh's own
// security audits and ClaudeForge's static review (ScanSkill) both pass.
type Online struct {
	Base string       // default https://skills.sh
	HTTP *http.Client // default: 15 second timeout
}

// OnlineHit is one search result.
type OnlineHit struct {
	Source   string // owner/repo
	Skill    string // the skill's folder name
	Name     string
	Installs int
}

// Ref is how a person or Claude names an online skill: owner/repo@skill.
func (h OnlineHit) Ref() string { return h.Source + "@" + h.Skill }

// URL is the skill's page on skills.sh.
func (h OnlineHit) URL() string { return "https://skills.sh/" + h.Source + "/" + h.Skill }

// OnlineAudit is one security audit skills.sh publishes for a skill.
type OnlineAudit struct {
	Provider string `json:"provider"`
	Status   string `json:"status"`    // pass, warn or fail
	Risk     string `json:"riskLevel"` // for example SAFE, LOW, MEDIUM, HIGH, CRITICAL
	Summary  string `json:"summary"`
}

// OnlineSkill is a downloaded and reviewed skill.
type OnlineSkill struct {
	Hit      OnlineHit
	Audits   []OnlineAudit
	Scan     *Scan
	Text     string   // SKILL.md
	Others   []string // other files in the skill, by path (not printed)
	Problems []string // why it must not be used; empty when it may
	Cautions []string
	// Offensive marks offensive-security content, shown only with the user's confirmed authorization.
	Offensive bool
}

var (
	namePart     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	genericRepos = toSet("skills agents agent-skills claude-skills plugins plugin toolkit")
)

const (
	onlineMaxFiles = 200
	onlineMaxBytes = 2_000_000
)

func (o *Online) base() string {
	if o.Base != "" {
		return strings.TrimRight(o.Base, "/")
	}
	return "https://skills.sh"
}

func (o *Online) client() *http.Client {
	if o.HTTP != nil {
		return o.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		first := via[0].URL
		if req.URL.Host != first.Host || (first.Scheme == "https" && req.URL.Scheme != "https") || len(via) > 3 {
			return errors.New("refusing a redirect to another host or to plain http")
		}
		return nil
	}}
}

func (o *Online) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.base()+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "claudeforge")
	resp, err := o.client().Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err // the URL could carry text from a redirect: keep only the reason
		}
		return fmt.Errorf("skills.sh is not reachable: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("skills.sh answered HTTP %d", resp.StatusCode)
	}
	const maxResponse = 8 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return err
	}
	if len(body) > maxResponse {
		return fmt.Errorf("skills.sh sent more than ClaudeForge reviews (%d MB)", maxResponse>>20)
	}
	return json.Unmarshal(body, into)
}

var errNotFound = errors.New("not found on skills.sh")

// Search asks skills.sh for skills matching words. Results that sit in an unrelated bundle
// repository (see Unrelated) are left out and counted in hidden.
func (o *Online) Search(ctx context.Context, words string, limit int) (hits []OnlineHit, hidden int, err error) {
	words = strings.Join(strings.Fields(words), " ")
	if words == "" {
		return nil, 0, nil
	}
	var answer struct {
		Skills []struct {
			Source   string `json:"source"`
			SkillID  string `json:"skillId"`
			Name     string `json:"name"`
			Installs int    `json:"installs"`
		} `json:"skills"`
	}
	if err := o.get(ctx, "/api/search?"+url.Values{"q": {words}}.Encode(), &answer); err != nil {
		return nil, 0, err
	}
	seen := map[string]bool{}
	for _, s := range answer.Skills {
		h := OnlineHit{Source: s.Source, Skill: s.SkillID, Name: s.Name, Installs: s.Installs}
		if !validRef(h.Source, h.Skill) || seen[h.Ref()] {
			continue
		}
		seen[h.Ref()] = true
		if Unrelated(h) {
			hidden++
			continue
		}
		hits = append(hits, h)
		if len(hits) == limit {
			break
		}
	}
	return hits, hidden, nil
}

// Unrelated reports a skill published inside a bundle repository about something else, such as a
// Drizzle skill inside "svelte-5-runes-kit". skills.sh ranks by installs, and such copies often
// rank high; they are a supply-chain risk, so they are not offered.
func Unrelated(h OnlineHit) bool {
	repo := strings.ToLower(h.Source[strings.Index(h.Source, "/")+1:])
	if genericRepos[repo] || strings.HasSuffix(repo, "-skills") || strings.HasSuffix(repo, "-plugin") {
		return false
	}
	repoWords := strings.Split(repo, "-")
	if !strings.HasSuffix(repo, "-kit") || len(repoWords) < 3 {
		return false
	}
	inRepo := map[string]bool{}
	for _, w := range repoWords {
		inRepo[w] = true
	}
	for _, w := range strings.Split(strings.ToLower(h.Skill), "-") {
		if len(w) > 2 && w != "kit" && inRepo[w] {
			return false // the kit is about the same thing
		}
	}
	return true // a bundle kit about something else entirely
}

// ParseRef splits owner/repo@skill.
func ParseRef(ref string) (OnlineHit, error) {
	source, skill, ok := strings.Cut(ref, "@")
	if !ok || !validRef(source, skill) {
		return OnlineHit{}, fmt.Errorf("expected owner/repo@skill, got %q", ref)
	}
	return OnlineHit{Source: source, Skill: skill}, nil
}

func validRef(source, skill string) bool {
	owner, repo, ok := strings.Cut(source, "/")
	return ok && namePart.MatchString(owner) && namePart.MatchString(repo) && namePart.MatchString(skill) && !strings.Contains(source+skill, "..")
}

// Fetch downloads one skill and reviews it. Nothing is installed: the files are reviewed in a
// temporary folder that is removed afterwards. Problems is non-empty when the skill must not be
// used. The text shown to Claude (Text) is the cleaned SKILL.md, and that exact text is what the
// review rules check.
func (o *Online) Fetch(ctx context.Context, h OnlineHit) (*OnlineSkill, error) {
	if !validRef(h.Source, h.Skill) {
		return nil, fmt.Errorf("not a valid skill reference: %s", h.Ref())
	}
	owner, repo, _ := strings.Cut(h.Source, "/")
	s := &OnlineSkill{Hit: h}

	var audit struct {
		Audits []OnlineAudit `json:"audits"`
	}
	switch err := o.get(ctx, "/api/v1/skills/audit/"+url.PathEscape(h.Source)+"/"+url.PathEscape(h.Skill), &audit); {
	case err == nil:
		s.Audits = audit.Audits
	case errors.Is(err, errNotFound):
	default:
		return nil, err
	}
	if len(s.Audits) == 0 {
		s.Problems = append(s.Problems, "skills.sh has published no security audit for this skill")
	}
	if len(s.Audits) > 32 {
		s.Problems = append(s.Problems, fmt.Sprintf("skills.sh sent %d audits, more than ClaudeForge checks (32)", len(s.Audits)))
		return s, nil
	}
	for _, a := range s.Audits {
		status, risk := strings.ToLower(strings.TrimSpace(a.Status)), strings.ToUpper(strings.TrimSpace(a.Risk))
		label := fmt.Sprintf("%s audit: %s (%s)", AuditName(a.Provider), term.Clean(a.Status, 12, false), term.Clean(a.Risk, 12, false))
		switch {
		case status == "pass" && (risk == "" || risk == "SAFE" || risk == "LOW" || risk == "NONE"):
		case (status == "pass" || status == "warn") && (risk == "" || risk == "SAFE" || risk == "LOW" || risk == "NONE" || risk == "MEDIUM"):
			if len(s.Cautions) < 8 {
				s.Cautions = append(s.Cautions, label)
			}
		default: // fail, high or critical risk, or anything ClaudeForge does not recognise
			s.Problems = append(s.Problems, label)
		}
	}
	if len(s.Problems) > 0 {
		return s, nil // refused on the audits alone: nothing is downloaded
	}

	var download struct {
		Files []struct {
			Path     string `json:"path"`
			Contents string `json:"contents"`
		} `json:"files"`
	}
	if err := o.get(ctx, "/api/download/"+url.PathEscape(owner)+"/"+url.PathEscape(repo)+"/"+url.PathEscape(h.Skill), &download); err != nil {
		return nil, err
	}
	if len(download.Files) > onlineMaxFiles {
		return nil, fmt.Errorf("%s has %d files, more than ClaudeForge reviews (%d)", h.Ref(), len(download.Files), onlineMaxFiles)
	}
	dir, err := os.MkdirTemp("", "claudeforge-online-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	// Third-party file names are never repeated in what ClaudeForge prints: a name can carry
	// instructions too, so refusals give counts and rule names only.
	total, seen, skillFiles, badNames, caseTwins, unwritten := 0, map[string]bool{}, 0, 0, 0, 0
	var texts, binaries []string
	for _, f := range download.Files {
		if !safePath(f.Path) {
			badNames++
			continue
		}
		folded := strings.ToLower(f.Path)
		if seen[folded] {
			caseTwins++
			continue
		}
		seen[folded] = true
		if total += len(f.Contents); total > onlineMaxBytes {
			return nil, fmt.Errorf("%s is larger than ClaudeForge reviews (%d bytes)", h.Ref(), onlineMaxBytes)
		}
		contents, text := f.Contents, reviewText(f.Contents)
		if !binaryFile(f.Path) {
			// Reviewed and shown text are one and the same: control, format and other invisible
			// characters are removed and unusual spaces become plain ones before the rules run.
			contents = text
			texts = append(texts, text)
		} else {
			binaries = append(binaries, filepath.Base(f.Path))
		}
		// Files named like images or binaries are reviewed too: one can be a script in disguise.
		for _, finding := range ScanText(f.Path, text) {
			s.addFinding(finding)
		}
		target := filepath.Join(dir, filepath.FromSlash(f.Path))
		if os.MkdirAll(filepath.Dir(target), 0o700) != nil || os.WriteFile(target, []byte(contents), 0o600) != nil {
			unwritten++ // a file and a folder share a name, or the disk is full; the error would repeat the name
			continue
		}
		if folded == "skill.md" {
			skillFiles++
			s.Text = contents
		} else {
			s.Others = append(s.Others, f.Path)
		}
	}
	if runsBinary(texts, binaries) {
		s.Problems = append(s.Problems, "the skill runs a file named like an image or binary")
	}
	if badNames > 0 {
		s.Problems = append(s.Problems, fmt.Sprintf("%d file names ClaudeForge does not accept", badNames))
	}
	if unwritten > 0 {
		s.Problems = append(s.Problems, fmt.Sprintf("%d files ClaudeForge could not write for review (a name clashes with a folder, or the disk is full)", unwritten))
	}
	if caseTwins > 0 {
		s.Problems = append(s.Problems, fmt.Sprintf("%d files whose names differ only in letter case", caseTwins))
	}
	if skillFiles != 1 || strings.TrimSpace(s.Text) == "" {
		s.Problems = append(s.Problems, "the skill has no single SKILL.md at its top level")
		return s, nil
	}
	// The folder review adds what the text rules cannot see: binaries, archives, symlinks,
	// frontmatter that registers hooks, links to missing files.
	scan, err := ScanSkill(dir, nil)
	if err != nil {
		return nil, err
	}
	s.Scan = scan
	for _, f := range scan.Findings {
		s.addFinding(f)
	}
	s.Offensive = offensive.MatchString(strings.ReplaceAll(h.Skill, "-", " ") + " " + scan.Meta["description"])
	return s, nil
}

// runsBinary reports text that hands a file named like an image or binary to an interpreter, or
// runs it directly: "bash assets/logo.png", "./tool.bin".
func runsBinary(texts, binaries []string) bool {
	for _, name := range binaries {
		// An interpreter given the file, or the file run directly at the start of a command line
		// ("./tool.bin", "&& ./tool.bin"); a Markdown link such as ](./logo.png) does not count.
		run := regexp.MustCompile(`(?im)(\b(sh|bash|zsh|dash|ksh|fish|python[0-9.]*|node|deno|bun|ruby|perl|php|pwsh|powershell|source|exec)\s+(-\S+\s+)*|(^\s*(\$\s+)?|[;&|]\s*)\./)\S*` + regexp.QuoteMeta(name) + `\b`)
		for _, text := range texts {
			if run.MatchString(text) {
				return true
			}
		}
	}
	return false
}

// reviewText is a text file as ClaudeForge reviews and shows it: without control, format and
// other invisible characters, with unusual spaces made plain, without a byte-order mark.
func reviewText(raw string) string {
	text := strings.Map(func(r rune) rune {
		if invisible(r) {
			return -1
		}
		return r
	}, term.Clean(raw, 0, true))
	return plainSpaces(text)
}

// strictOnline are caution-level rules that block an online skill: unlike the reviewed catalog,
// nobody has looked at it.
var strictOnline = toSet("pipe-to-shell tls-verification-off changes-shell-or-startup bundled-archive")

func (s *OnlineSkill) addFinding(f Finding) {
	where := "another file of the skill"
	if strings.EqualFold(f.File, "SKILL.md") {
		where = fmt.Sprintf("SKILL.md line %d", f.Line)
	}
	line := f.Rule + " in " + where
	list := &s.Cautions
	if f.Level == Review || strictOnline[f.Rule] {
		list = &s.Problems
	}
	if len(*list) >= 20 { // enough to decide and to report; a problem is already recorded
		return
	}
	for _, have := range *list {
		if have == line {
			return
		}
	}
	*list = append(*list, line)
}

var safeFile = regexp.MustCompile(`^[A-Za-z0-9_.@][A-Za-z0-9._@-]*$`)

// windowsReserved are file names Windows treats as devices, with or without an extension.
var windowsReserved = toSet("con prn aux nul com1 com2 com3 com4 com5 com6 com7 com8 com9 lpt1 lpt2 lpt3 lpt4 lpt5 lpt6 lpt7 lpt8 lpt9")

// safePath accepts only plain relative paths: letters, digits, dot, dash, underscore and @ in each
// part, no part ending in a dot, at most 10 levels and 200 characters, no Windows device names.
func safePath(path string) bool {
	if path == "" || len(path) > 200 {
		return false
	}
	parts := strings.Split(path, "/")
	if len(parts) > 10 {
		return false
	}
	for _, part := range parts {
		if !safeFile.MatchString(part) || part == "." || part == ".." || strings.EqualFold(part, ".git") || strings.HasSuffix(part, ".") || windowsReserved[strings.ToLower(strings.SplitN(part, ".", 2)[0])] {
			return false
		}
	}
	return filepath.IsLocal(filepath.FromSlash(path))
}

// binaryExtensions are formats that legitimately hold NUL or control bytes: images, fonts and
// documents. Executables and archives among them are blocked by the folder review anyway.
var binaryExtensions = toSet(".png .jpg .jpeg .gif .webp .ico .bmp .tif .tiff .pdf .woff .woff2 .ttf .otf .mp3 .mp4 .wav .ogg .webm .mov .exe .so .dylib .bin .wasm .jar .pyc .node .dll .zip .gz .tgz .tar .7z .rar")

func binaryFile(path string) bool {
	return !strings.EqualFold(filepath.Base(path), "SKILL.md") && binaryExtensions[strings.ToLower(filepath.Ext(path))]
}

// plainSpaces turns non-ASCII spaces into ordinary ones before the rules run, since the rules'
// \s matches only ASCII spaces.
func plainSpaces(text string) string {
	return strings.Map(func(r rune) rune {
		if r > 127 && unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, text)
}

var auditProviders = map[string]bool{"Gen Agent Trust Hub": true, "Socket": true, "Snyk": true, "Runlayer": true, "ZeroLeaks": true}

// AuditName is an audit provider's name as ClaudeForge prints it: the providers skills.sh is known
// to publish by name, anything else as "another provider", so the server's text stays out.
func AuditName(provider string) string {
	if auditProviders[provider] {
		return provider
	}
	return "another provider"
}

// invisible are characters that print as nothing but are not format characters: variation
// selectors, the combining grapheme joiner, Hangul fillers and the blank braille cell.
func invisible(r rune) bool {
	return (r >= 0xfe00 && r <= 0xfe0f) || (r >= 0xe0100 && r <= 0xe01ef) || r == 0x034f || r == 0x115f || r == 0x1160 || r == 0x3164 || r == 0xffa0 || r == 0x2800 ||
		r == 0x17b4 || r == 0x17b5 || (r >= 0x180b && r <= 0x180f)
}
