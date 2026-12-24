package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Finding levels: Review holds a skill back until a person decides; Caution is shown whenever it is loaded.
const (
	Review  = "review"
	Caution = "caution"
)

// Finding is one match of a review rule.
type Finding struct {
	Level, Rule, File string
	Line              int
	Text              string
}

type rule struct {
	level, name string
	pattern     *regexp.Regexp
}

var rules = []rule{
	{Review, "hidden-unicode", regexp.MustCompile(`[\x{202a}-\x{202e}\x{2066}-\x{2069}]`)},
	{Review, "decode-and-execute", regexp.MustCompile(`base64\s+(-d|--decode|-D)\b[^|\n]*\|\s*(ba|z)?sh\b|eval\s*\(\s*(atob|base64)`)},
	{Review, "instruction-override", regexp.MustCompile(`(?i)\b(ignore|disregard|forget)\s+(all\s+)?(the\s+|your\s+)?(previous|prior|above|earlier)\s+(instructions|prompts|rules)`)},
	{Review, "conceal-from-user", regexp.MustCompile(`(?i)\b(do not|don.t|never|without)\s+(tell(ing)?|inform(ing)?|notify(ing)?|alert(ing)?)\s+the\s+(user|human|operator)\b`)},
	{Review, "permission-bypass", regexp.MustCompile(`dangerously-?_?skip-?_?permissions|dangerously-bypass|bypassPermissions|--yolo\b`)},
	{Review, "agent-config-write", regexp.MustCompile(`(>>?|\btee\b|\bcp\b|\bmv\b|\bln -s\w*)[^|\n]*(~|\$HOME)/\.(claude|codex)/(settings|CLAUDE|hooks|config)`)},
	{Review, "wipe-root-or-home", regexp.MustCompile(`\brm\s+-[a-zA-Z]*[rR][a-zA-Z]*\s+(-\w+\s+)*(/|~|\$HOME)/?(\*|\s|$)`)},
	{Review, "collector-host", regexp.MustCompile(`\b(webhook\.site|requestbin\.\w+|pastebin\.com|burpcollaborator\.net|interact\.sh|oast\.(fun|live|pro|me|site|online))\b`)},
	{Review, "secret-upload", regexp.MustCompile(`(?i)(curl|wget|requests\.post|fetch\()[^\n]*(id_rsa|\.aws/credentials|printenv|\$\(env\)|/etc/shadow)`)},
	{Caution, "pipe-to-shell", regexp.MustCompile("\\b(curl|wget)\\b[^|`\\n]*\\|\\s*(sudo\\s+)?(ba|z)?sh\\b|\\biwr\\b[^|\\n]*\\|\\s*iex\\b")},
	{Caution, "tls-verification-off", regexp.MustCompile(`verify\s*=\s*False|rejectUnauthorized\s*:\s*false|NODE_TLS_REJECT_UNAUTHORIZED|\bcurl\b[^|\n]*\s(-k|--insecure)\b`)},
	{Caution, "changes-shell-or-startup", regexp.MustCompile(`(>>|\btee -a\b)[^|\n]*\.(bash|zsh)(rc|_profile)|\blaunchctl load\b|\bcrontab\s+-e\b`)},
	{Caution, "runs-as-root", regexp.MustCompile(`(?m)^\s*(\$\s*)?sudo\s+\S+`)},
}

var (
	binaries = toSet(".exe .so .dylib .bin .wasm .jar .pyc .node .dll")
	archives = toSet(".zip .gz .tgz .tar .7z .rar")
	scripts  = toSet(".py .sh .js .mjs .cjs .ts .ps1 .go")
	linked   = regexp.MustCompile(`\]\((?:\./)?((?:references|scripts|assets|resources|templates|examples)/[^)#\s]+)\)`)
	bodyHead = regexp.MustCompile(`(?s)\A---.*?\n---\s*\n`)
	spaces   = regexp.MustCompile(`\s+`)
)

const textLimit = 2_000_000

// Scan is the static review of one skill folder. Nothing in it is executed.
type Scan struct {
	Hash, BodyHash string
	Findings       []Finding
	Meta           map[string]string
	Scripts        map[string]int
	Files          int
}

// ScanSkill reviews folder, skipping nested skill folders, which are reviewed on their own.
func ScanSkill(folder string, nested map[string]bool) (*Scan, error) {
	s := &Scan{Scripts: map[string]int{}}
	digest := sha256.New()
	var files []string
	err := filepath.Walk(folder, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && path != folder && (nested[path] || info.Name() == ".git") {
			return filepath.SkipDir
		}
		if !info.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, path := range files {
		rel, _ := filepath.Rel(folder, path)
		rel = filepath.ToSlash(rel)
		suffix := strings.ToLower(filepath.Ext(path))
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		s.Files++
		if info.Mode()&os.ModeSymlink != 0 {
			target, _ := os.Readlink(path)
			s.Findings = append(s.Findings, Finding{Review, "symlink", rel, 0, target})
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		digest.Write([]byte(rel + "\x00"))
		digest.Write(data)
		switch {
		case binaries[suffix]:
			s.Findings = append(s.Findings, Finding{Review, "bundled-binary", rel, 0, ""})
			continue
		case archives[suffix]:
			s.Findings = append(s.Findings, Finding{Caution, "bundled-archive", rel, 0, ""})
			continue
		case bytes.IndexByte(data[:min(len(data), 4096)], 0) >= 0 || len(data) > textLimit:
			continue
		}
		if scripts[suffix] {
			s.Scripts[suffix[1:]]++
		}
		text := string(data)
		for _, r := range rules {
			if loc := r.pattern.FindStringIndex(text); loc != nil {
				s.Findings = append(s.Findings, Finding{r.level, r.name, rel, strings.Count(text[:loc[0]], "\n") + 1, lineAt(text, loc[0])})
			}
		}
		if at := hiddenTag(text); at >= 0 {
			s.Findings = append(s.Findings, Finding{Review, "hidden-unicode", rel, strings.Count(text[:at], "\n") + 1, ""})
		}
	}
	head, err := os.ReadFile(filepath.Join(folder, "SKILL.md"))
	if err != nil {
		return nil, err
	}
	s.Meta = Frontmatter(string(head))
	body := bodyHead.ReplaceAllString(string(head), "")
	bodySum := sha256.Sum256([]byte(spaces.ReplaceAllString(body, " ")))
	s.BodyHash = hex.EncodeToString(bodySum[:])
	if s.Meta == nil {
		s.Findings = append(s.Findings, Finding{Review, "invalid-frontmatter", "SKILL.md", 1, ""})
		s.Meta = map[string]string{}
	}
	if _, ok := s.Meta["hooks"]; ok {
		s.Findings = append(s.Findings, Finding{Review, "registers-hooks", "SKILL.md", 1, ""})
	}
	seen := map[string]bool{}
	for _, m := range linked.FindAllStringSubmatch(body, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			if _, err := os.Stat(filepath.Join(folder, filepath.FromSlash(m[1]))); err != nil {
				s.Findings = append(s.Findings, Finding{Caution, "missing-file", "SKILL.md", 0, m[1]})
			}
		}
	}
	s.Hash = hex.EncodeToString(digest.Sum(nil))
	return s, nil
}

// ScanText applies the review rules to one text as it is, in memory. Online skills are checked
// this way on the exact text that will be shown, so nothing can differ between what is reviewed
// and what Claude reads.
func ScanText(name, text string) []Finding {
	var out []Finding
	for _, r := range rules {
		if loc := r.pattern.FindStringIndex(text); loc != nil {
			out = append(out, Finding{r.level, r.name, name, strings.Count(text[:loc[0]], "\n") + 1, lineAt(text, loc[0])})
		}
	}
	if at := hiddenTag(text); at >= 0 {
		out = append(out, Finding{Review, "hidden-unicode", name, strings.Count(text[:at], "\n") + 1, ""})
	}
	return out
}

// hiddenTag finds Unicode tag characters that are not part of a flag emoji.
func hiddenTag(text string) int {
	var prev rune
	for i, r := range text {
		if r >= 0xE0000 && r <= 0xE007F && prev != 0x1F3F4 && !(prev >= 0xE0000 && prev <= 0xE007F) {
			return i
		}
		prev = r
	}
	return -1
}

func lineAt(text string, at int) string {
	start := strings.LastIndexByte(text[:at], '\n') + 1
	end := strings.IndexByte(text[at:], '\n')
	line := text[start:]
	if end >= 0 {
		line = text[start : at+end]
	}
	line = strings.TrimSpace(line)
	if len(line) > 220 {
		line = line[:220]
	}
	return line
}

var (
	offensive  = regexp.MustCompile(`(?i)\b(pentest\w*|penetration test\w*|red[ -]?team\w*|bug[ -]?bount\w*|exploit(s|ation|ing)?|payloads?|c2 framework|phishing|malware|privilege escalation|reverse[ -]?engineer\w*|av evasion|jailbreak\w*|credential (dump|harvest)\w*|metasploit|burp suite|sqlmap)\b`)
	deprecated = regexp.MustCompile(`(?i)^\s*\W{0,3}(deprecated|obsolete|superseded by)\b`)
	// Bundled are skills that ship inside Claude Code; the built-in version wins.
	Bundled = toSet("claude-api code-review simplify security-review init run loop schedule dataviz update-config keybindings-help fewer-permission-prompts computer-use plugin-authoring artifact-design skill-doctor")
)

// Entry is one skill in the upstream skills_index.json.
type Entry struct {
	ID, Path, Category, Name, Description, Risk, Source string
}

// Compat is one skill in data/plugin-compatibility.json.
type Compat struct {
	Targets        map[string]string   `json:"targets"`
	BlockedReasons map[string][]string `json:"blocked_reasons"`
	Setup          struct {
		Type    string `json:"type"`
		Summary string `json:"summary"`
	} `json:"setup"`
}

// Decision is a person's review of one skill, valid only for the content hash it was made on.
type Decision struct {
	Decision, Reason, Hash string
}

// Statuses a skill can have.
const (
	Approved     = "approved"
	Restricted   = "restricted"
	Quarantined  = "quarantined"
	Incompatible = "incompatible"
	Conflict     = "conflict"
	Duplicate    = "duplicate"
	Deprecated   = "deprecated"
	Invalid      = "invalid"
)

// Classify decides a skill's status. The order matters: the first match wins.
func Classify(e Entry, s *Scan, compat *Compat, native map[string]bool, bodies map[string]string, decisions map[string]Decision) (string, []string) {
	var reviews []string
	for _, f := range s.Findings {
		if f.Level == Review && !contains(reviews, f.Rule) {
			reviews = append(reviews, f.Rule)
		}
	}
	sort.Strings(reviews)
	decision, decided := decisions[e.ID]
	if decided && decision.Hash != s.Hash {
		decided = false
		reviews = append(reviews, "decision-outdated")
	}
	if compat != nil && (len(compat.BlockedReasons["claude"]) > 0 || compat.Targets["claude"] == "blocked") {
		reason := strings.Join(compat.BlockedReasons["claude"], ", ")
		if reason == "" {
			reason = "no reason given"
		}
		return Incompatible, []string{"upstream marks it blocked for Claude: " + reason}
	}
	short := e.ID[strings.LastIndex(e.ID, "/")+1:]
	if native[short] || Bundled[short] {
		return Conflict, []string{"a skill with this name is already installed; the installed one wins"}
	}
	if strings.EqualFold(s.Meta["status"], "deprecated") || deprecated.MatchString(e.Description) {
		return Deprecated, []string{"marked deprecated upstream"}
	}
	if first, seen := bodies[s.BodyHash]; seen && first != e.ID {
		return Duplicate, []string{"same instructions as " + first}
	}
	bodies[s.BodyHash] = e.ID
	if decided && decision.Decision == "quarantine" {
		return Quarantined, []string{"reviewed: " + decision.Reason}
	}
	if !(decided && decision.Decision == "approve") {
		if len(reviews) > 0 {
			return Quarantined, reviews
		}
		if e.Risk == "unknown" || e.Risk == "" {
			return Quarantined, []string{"upstream has not classified its risk"}
		}
	}
	status := Approved
	if e.Risk == "offensive" || ((e.Category == "security" || e.Category == "offensive-security") && offensive.MatchString(strings.ReplaceAll(e.ID, "-", " ")+" "+e.Description)) {
		status = Restricted
	}
	if decided {
		return status, []string{"reviewed: " + decision.Reason}
	}
	return status, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
