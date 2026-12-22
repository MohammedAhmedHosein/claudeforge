package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/compress"
	"github.com/MohammedAhmedHosein/claudeforge/internal/secrets"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

// Run is one executed command.
type Run struct {
	Path, Gate, Command string
	Status              string   `json:"status"`
	Note                string   `json:"note,omitempty"`
	Seconds             float64  `json:"seconds,omitempty"`
	Log                 string   `json:"log,omitempty"`
	Errors              []string `json:"errors,omitempty"`
	Excerpt             []string `json:"excerpt,omitempty"`
}

// Verdict is one gate's status and the reason for it.
type Verdict struct {
	Status, Why string
}

// Attestation is reviewed evidence for a review gate.
type Attestation struct {
	Status, Evidence string
}

// Result is a complete gate run.
type Result struct {
	At          time.Time              `json:"at"`
	Fingerprint string                 `json:"fingerprint"`
	Components  []Component            `json:"components"`
	Runs        []Run                  `json:"runs"`
	Gates       map[string]Verdict     `json:"gates"`
	Attested    map[string]Attestation `json:"attested"`
	Base        string                 `json:"base"`
	Only        []string               `json:"only"`
}

// Options control a run.
type Options struct {
	Root, LogDir string
	Only         map[string]bool
	Base         string
	Timeout      time.Duration
}

var (
	database     = regexp.MustCompile(`(^|/)(migrations?|alembic|flyway|liquibase|prisma|drizzle)/|\.sql$|schema\.prisma$|(^|/)V\d+__`)
	api          = regexp.MustCompile(`(?i)(^|/)(routes?|controllers?|api|graphql|endpoints?|handlers?|resolvers?)/|openapi|swagger|\.proto$|\.graphql$`)
	deploy       = regexp.MustCompile(`(?i)(^|/)(Dockerfile|docker-compose[\w.-]*|\.github/workflows/|\.gitlab-ci|Jenkinsfile|k8s/|helm/|terraform/|\.env|railway\.|vercel\.json|fly\.toml|wrangler\.)|\.tf$`)
	dependencies = regexp.MustCompile(`(^|/)(package\.json|package-lock\.json|yarn\.lock|pnpm-lock\.yaml|bun\.lockb?|pom\.xml|build\.gradle(\.kts)?|pyproject\.toml|requirements[\w.-]*\.txt|uv\.lock|poetry\.lock|Cargo\.(toml|lock)|go\.(mod|sum))$`)
	errorLine    = regexp.MustCompile(`(?i)\berror\b|\bfail|✗|✘|×|AssertionError|TS\d{4}`)
	countLine    = regexp.MustCompile(`(?i)^\s*(tests?|test files|suites?|ran|found|error:|✖|ℹ)\b.*\d`)
	volatile     = regexp.MustCompile(`\d+(\.\d+)?\s*m?s\b|:\d+(:\d+)?|\(\d+,\d+\)|\s+`)
)

func git(root string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...).Output()
	return string(out), err == nil
}

func changedFiles(root, base string) ([]string, bool) {
	if _, ok := git(root, "rev-parse", "--verify", "-q", base); !ok {
		return nil, false
	}
	diff, _ := git(root, "diff", "--name-only", base)
	untracked, _ := git(root, "ls-files", "--others", "--exclude-standard")
	seen := map[string]bool{}
	var out []string
	for _, name := range strings.Fields(diff + "\n" + untracked) {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, true
}

// Scope is the change under review: with nothing uncommitted, a feature branch is compared with the default branch.
func Scope(root, base string) ([]string, bool, string) {
	files, ok := changedFiles(root, base)
	if !ok || len(files) > 0 || base != "HEAD" {
		return files, ok, ""
	}
	head, _ := git(root, "rev-parse", "HEAD")
	for _, branch := range []string{"origin/HEAD", "origin/main", "origin/master", "main", "master"} {
		if _, exists := git(root, "rev-parse", "--verify", "-q", branch); !exists {
			continue
		}
		fork, _ := git(root, "merge-base", "HEAD", branch)
		if fork = strings.TrimSpace(fork); fork != "" && fork != strings.TrimSpace(head) {
			files, _ := changedFiles(root, fork)
			return files, true, "compared with " + branch + " because nothing is uncommitted"
		}
	}
	return nil, true, "no change found (nothing uncommitted, no branch to compare with); name it with --base <branch or commit>"
}

// Fingerprint changes whenever a source or build file changes, so stale results are never reused.
func Fingerprint(root string) string {
	hash := sha256.New()
	count := 0
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if path != root && (skipDirs[info.Name()] || strings.HasPrefix(info.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		isMarker := false
		for _, m := range markers {
			isMarker = isMarker || info.Name() == m
		}
		if CodeExt[filepath.Ext(path)] || isMarker {
			fmt.Fprintf(hash, "%s|%d|%d\n", path, info.Size(), info.ModTime().UnixNano())
			if count++; count >= 20000 {
				return io.EOF
			}
		}
		return nil
	})
	return hex.EncodeToString(hash.Sum(nil))
}

func errorLines(output string) []string {
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(output, "\n") {
		if errorLine.MatchString(line) && !countLine.MatchString(line) {
			norm := strings.TrimSpace(volatile.ReplaceAllString(line, " "))
			if !seen[norm] {
				seen[norm] = true
				out = append(out, norm)
			}
		}
	}
	sort.Strings(out)
	if len(out) > 400 {
		out = out[:400]
	}
	return out
}

func runOne(o Options, c Component, gate string) Run {
	r := Run{Path: c.Path, Gate: gate, Command: c.Commands[gate]}
	if c.Blocked != "" {
		r.Status, r.Note = Unknown, c.Blocked
		return r
	}
	folder := filepath.Join(o.Root, filepath.FromSlash(c.Path))
	program := strings.Fields(r.Command)[0]
	if strings.Contains(program, "/") {
		if !exists(filepath.Join(folder, program)) {
			r.Status, r.Note = Unknown, program+" is missing"
			return r
		}
	} else if _, err := exec.LookPath(program); err != nil {
		r.Status, r.Note = Unknown, program+" is not installed"
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), o.Timeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", r.Command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", r.Command)
	}
	cmd.Dir = folder
	cmd.Env = append(os.Environ(), "CI=1", "NO_COLOR=1", "FORCE_COLOR=0")
	cmd.Stdin = nil
	started := time.Now()
	output, err := cmd.CombinedOutput()
	r.Seconds = float64(time.Since(started).Milliseconds()) / 1000
	if ctx.Err() == context.DeadlineExceeded {
		r.Status, r.Note = Unknown, fmt.Sprintf("stopped after %s without finishing", o.Timeout)
		return r
	}
	os.MkdirAll(o.LogDir, 0o700)
	r.Log = filepath.Join(o.LogDir, strings.ReplaceAll(c.Path, "/", "_")+"-"+gate+".log")
	os.WriteFile(r.Log, output, 0o600)
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		r.Status = Pass
	case errors.As(err, &exitErr) && (exitErr.ExitCode() == 126 || exitErr.ExitCode() == 127):
		r.Status, r.Note = Unknown, "the command could not start"
	default:
		r.Status = Fail
		r.Errors = errorLines(string(output))
		var lines []string
		for _, l := range strings.Split(string(output), "\n") {
			if strings.TrimSpace(l) != "" {
				lines = append(lines, l)
			}
		}
		lines = compress.Select(compress.FoldRepeats(lines))
		if len(lines) > 45 {
			var important []string
			for _, l := range lines {
				if compress.Important(l) {
					important = append(important, l)
				}
			}
			if len(important) > 0 {
				lines = important
			}
			if len(lines) > 40 {
				lines = append(append(lines[:30:30], fmt.Sprintf("  [%d more lines in the log]", len(lines)-40)), lines[len(lines)-10:]...)
			}
		}
		for _, l := range lines {
			if len(l) > 240 {
				l = l[:240]
			}
			r.Excerpt = append(r.Excerpt, l)
		}
	}
	return r
}

// Execute runs the project's commands: the build first (others may read what it writes), then the
// rest two at a time, then integration tests.
func Execute(o Options) ([]Component, []Run) {
	comps := Detect(o.Root)
	type job struct {
		c    Component
		gate string
	}
	var builds, middle, integration []job
	for _, c := range comps {
		for _, g := range CommandGates {
			if _, ok := c.Commands[g]; !ok || (len(o.Only) > 0 && !o.Only[g]) {
				continue
			}
			switch g {
			case "build":
				builds = append(builds, job{c, g})
			case "integration":
				integration = append(integration, job{c, g})
			default:
				middle = append(middle, job{c, g})
			}
		}
	}
	var runs []Run
	for _, j := range builds {
		runs = append(runs, runOne(o, j.c, j.gate))
	}
	results := make([]Run, len(middle))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 2)
	for i, j := range middle {
		wg.Add(1)
		go func(i int, j job) {
			defer wg.Done()
			slots <- struct{}{}
			results[i] = runOne(o, j.c, j.gate)
			<-slots
		}(i, j)
	}
	wg.Wait()
	runs = append(runs, results...)
	for _, j := range integration {
		runs = append(runs, runOne(o, j.c, j.gate))
	}
	return comps, runs
}

// Judge turns runs, the change scope and attestations into the twelve gates.
func Judge(root string, comps []Component, runs []Run, only map[string]bool, base string, attested map[string]Attestation, baseline map[string][]string) map[string]Verdict {
	gates := map[string]Verdict{}
	for _, g := range CommandGates {
		var mine []Run
		for _, r := range runs {
			if r.Gate == g {
				mine = append(mine, r)
			}
		}
		switch {
		case len(only) > 0 && !only[g]:
			gates[g] = Verdict{Unknown, "not run this time"}
		case len(mine) == 0 && len(comps) > 0:
			gates[g] = Verdict{NotAppl, "the project has no such command"}
		case len(mine) == 0:
			gates[g] = Verdict{Unknown, "no build file found"}
		default:
			worst := Pass
			var notes []string
			for _, r := range mine {
				if r.Status == Fail || (r.Status == Unknown && worst == Pass) {
					worst = r.Status
				}
				note := r.Command
				if r.Path != "." {
					note = r.Path + ": " + r.Command
				}
				switch r.Status {
				case Fail:
					before, known := baseline[r.Path+"|"+g]
					fresh := 0
					known2 := map[string]bool{}
					for _, e := range before {
						known2[e] = true
					}
					for _, e := range r.Errors {
						if !known2[e] {
							fresh++
						}
					}
					switch {
					case !known:
						note += " -> failed; no baseline, so new and old failures cannot be told apart"
					case fresh == 0 && len(before) > 0:
						note += " -> failed the same way before this change"
					default:
						note += fmt.Sprintf(" -> %d new failure line(s)", fresh)
					}
				case Unknown:
					note += " -> " + r.Note
				}
				notes = append(notes, note)
			}
			gates[g] = Verdict{worst, strings.Join(notes, "; ")}
		}
	}
	files, history, scopeNote := Scope(root, base)
	var code, deps []string
	for _, f := range files {
		if CodeExt[filepath.Ext(f)] {
			code = append(code, f)
		}
		if dependencies.MatchString(f) {
			deps = append(deps, f)
		}
	}
	match := func(re *regexp.Regexp) []string {
		var out []string
		for _, f := range files {
			if re.MatchString(f) {
				out = append(out, f)
			}
		}
		return out
	}
	deployFiles := match(deploy)
	deployFiles = append(deployFiles, match(database)...)
	touched := []struct {
		gate    string
		matches []string
		why     string
	}{
		{"regression", code, "a changed module needs its affected behaviour checked"},
		{"security", append(append([]string{}, code...), deps...), "needs a security review"},
		{"database", match(database), "migration needs a safety review"},
		{"api", match(api), "API contract needs a compatibility review"},
		{"performance", code, "needs a check for known regressions"},
		{"code_review", files, "needs an independent review"},
		{"deployment", deployFiles, "environment and rollback need a review"},
	}
	for _, t := range touched {
		switch {
		case !history:
			gates[t.gate] = Verdict{Unknown, "no Git history, so the change cannot be seen"}
		case len(files) == 0:
			gates[t.gate] = Verdict{Unknown, scopeNote}
		case len(t.matches) == 0:
			gates[t.gate] = Verdict{NotAppl, "nothing in this change touches it"}
		default:
			shown := t.matches
			more := ""
			if len(shown) > 3 {
				shown, more = shown[:3], ", ..."
			}
			gates[t.gate] = Verdict{Unknown, fmt.Sprintf("%s (%s%s)", t.why, strings.Join(shown, ", "), more)}
		}
	}
	if scopeNote != "" && len(files) > 0 {
		v := gates["code_review"]
		gates["code_review"] = Verdict{v.Status, v.Why + "; " + scopeNote}
	}
	for g, a := range attested {
		if gates[g].Status != Fail {
			gates[g] = Verdict{a.Status, a.Evidence}
		}
	}
	var leaks []string
	for _, f := range files {
		path := filepath.Join(root, filepath.FromSlash(f))
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() < 1_000_000 && !strings.HasPrefix(filepath.Base(f), ".env") && secrets.Contains(read(path)) {
			leaks = append(leaks, f)
		}
	}
	if len(leaks) > 0 {
		if len(leaks) > 5 {
			leaks = leaks[:5]
		}
		gates["security"] = Verdict{Fail, "real credentials in " + strings.Join(leaks, ", ")}
	}
	hasCommands := false
	for _, c := range comps {
		hasCommands = hasCommands || len(c.Commands) > 0
	}
	if len(code) > 0 && !hasCommands {
		gates["build"] = Verdict{Unknown, "the project defines no build or test commands"}
	}
	return gates
}

// Ready is the overall answer: 0 production-ready, 1 a gate failed, 2 something is not verified.
func Ready(gates map[string]Verdict) (int, []string, []string) {
	var failed, unknown []string
	for _, g := range append(append([]string{}, CommandGates...), ReviewGates...) {
		switch gates[g].Status {
		case Fail:
			failed = append(failed, Labels[g])
		case Unknown:
			unknown = append(unknown, Labels[g])
		}
	}
	switch {
	case len(failed) > 0:
		return 1, failed, unknown
	case len(unknown) > 0:
		return 2, failed, unknown
	}
	return 0, nil, nil
}

// Save stores a result for the project.
func Save(db *store.DB, root string, r *Result) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO gate_results (project, at, fingerprint, data) VALUES (?, ?, ?, ?)
		ON CONFLICT (project) DO UPDATE SET at = excluded.at, fingerprint = excluded.fingerprint, data = excluded.data`,
		root, r.At.Format(time.RFC3339), r.Fingerprint, string(data))
	return err
}

// Last returns the stored result when no source file changed since, else nil.
func Last(db *store.DB, root string) *Result {
	var data, fingerprint string
	if db.QueryRow(`SELECT data, fingerprint FROM gate_results WHERE project = ?`, root).Scan(&data, &fingerprint) != nil || fingerprint != Fingerprint(root) {
		return nil
	}
	var r Result
	if json.Unmarshal([]byte(data), &r) != nil {
		return nil
	}
	return &r
}

// SaveBaseline records the failure lines of each command as they are now.
func SaveBaseline(db *store.DB, root string, runs []Run) error {
	baseline := map[string][]string{}
	for _, r := range runs {
		if r.Status == Pass || r.Status == Fail {
			baseline[r.Path+"|"+r.Gate] = append([]string{}, r.Errors...)
		}
	}
	data, _ := json.Marshal(baseline)
	_, err := db.Exec(`INSERT INTO gate_baselines (project, data) VALUES (?, ?) ON CONFLICT (project) DO UPDATE SET data = excluded.data`, root, string(data))
	return err
}

// Baseline returns the recorded failures, or nil when none were recorded.
func Baseline(db *store.DB, root string) map[string][]string {
	var data string
	if db.QueryRow(`SELECT data FROM gate_baselines WHERE project = ?`, root).Scan(&data) != nil {
		return nil
	}
	var out map[string][]string
	json.Unmarshal([]byte(data), &out)
	return out
}
