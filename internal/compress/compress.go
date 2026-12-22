// Package compress shortens verbose command output for the model without losing what matters.
//
// Kept word for word: errors, warnings, failures, security findings, summaries and source diffs.
// Dropped or folded: progress bars, colours, passing tests, repeated lines, lockfile and generated diffs.
// The complete output is saved to a private file first, and the shortened text names it.
package compress

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	MinChars  = 4000 // shorter output is left alone
	MinSaving = 0.25 // so is output that would barely shrink
	head      = 25
	tail      = 40
	around    = 2
	keepDays  = 7
)

var (
	ansi      = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*(\x07|\x1b\\)`)
	important = regexp.MustCompile(`(?i)\b(\w*errors?|err!|\w*fail(ed|ure|ures|s)?|fatal|panic(ked)?|\w*exceptions?|traceback|assert\w*|expected|received|actual|undefined|` +
		`denied|refused|timed? ?out|unresolved|cannot|can't|could not|not found|missing|warn(ing|ings)?|deprecated|conflict|killed|segfault|` +
		`vulnerab\w*|cve-\d+|ghsa-\w+|critical|high severity|severity|insecure|secret|leak\w*|exit code|caused by)\b` +
		`|(?:\b(?:GET|POST|PUT|PATCH|DELETE|HEAD) \S+|\bpath=\S+|HTTP/\d(?:\.\d)?"?)\s\W{0,2}[45]\d\d\b|\bstatus(?:_?code)?\W{1,3}[45]\d\d\b` +
		`|✗|✘|×|●|❯|^\s*(E|>)\s|^\s*at .+[:(]\d+|^\s*[\w./@+-]*[A-Za-z_]\w*\.\w+:\d+(:\d+)?\b|--> |^\s*\^+`)
	summary = regexp.MustCompile(`(?i)^\s*(=+ .* =+|tests?:|test (files|suites?)|suites?:|snapshots?:|ran \d+|total\b|\d+ (passed|failed|tests?|problems?|vulnerabilities|packages?|files? changed)|build (success|fail)|` +
		`done\b|finished\b|compiled\b|ok\s+\S+|coverage|duration|time:|test result|ℹ (tests|pass|fail|suites|duration))`)
	passing   = regexp.MustCompile(`^\s*(✓|✔|√|PASS\b|ok \d+|--- PASS|=== RUN|=== PAUSE|=== CONT|\S+ PASSED\b|.*\.\.\. ok$|\[INFO\]\s*$|\[INFO\] (Download|Progress|---|Building|Copying|Nothing))|^\S+::\S+ PASSED`)
	progress  = regexp.MustCompile(`(?i)^\s*(\[[#=>.\- █▉▊▋▌▍▎▏░▒▓]{8,}\]\s*[\d.]*%?.*|[#=>█▉▊▋▌▍▎▏░▒▓]{8,}\s*[\d.]*%?|\d{1,3}%\s.*|(download(ing|ed)|fetch(ing|ed)|resolv(ing|ed)|extract(ing|ed)|receiving objects|unpacking|counting objects|compressing objects|writing objects|remote:)\b.*|compiling \S+ v[\d.]+.*|npm http fetch.*|\s*)$`)
	generated = regexp.MustCompile(`(^|/)(package-lock\.json|npm-shrinkwrap\.json|yarn\.lock|pnpm-lock\.yaml|bun\.lockb?|Cargo\.lock|poetry\.lock|uv\.lock|Gemfile\.lock|composer\.lock|go\.sum)$|\.min\.(js|css)$|\.(map|snap)$|(^|/)(dist|build|vendor|node_modules|\.next)/`)
	// Reading a file or searching means every line was asked for.
	exact     = regexp.MustCompile(`(^|[;&|]\s*)(cat|bat|head|tail|sed|awk|cut|less|grep|egrep|rg|ag|jq|yq|xxd|base64|diff|sort|uniq|wc|claudeforge|curl|gh api|git (show|blame|cat-file))\b`)
	testsCmd  = regexp.MustCompile(`\b(test|tests|vitest|jest|mocha|pytest|unittest|rspec|playwright|cypress|surefire|gradlew?|mvnw?|cargo|go test|dotnet test|phpunit)\b`)
	diffCmd   = regexp.MustCompile(`\bgit\b[^;|&]*\b(diff|log -p|log --patch|stash show)\b`)
	diffStart = regexp.MustCompile(`^diff --git a/(.+?) b/(.+)$`)
	shape     = regexp.MustCompile(`0x[0-9a-f]+|[0-9a-f]{8,}|\d+`)
	failWord  = regexp.MustCompile(`(?i)fail|error`)
)

// Shorten returns the shortened text and its kind ("tests", "log", "diff"), or ok=false to leave it alone.
func Shorten(text, command string) (string, string, bool) {
	if len(text) < MinChars || exact.MatchString(command) {
		return "", "", false
	}
	clean := ansi.ReplaceAllString(text, "")
	raw := strings.Split(clean, "\n")
	lines := make([]string, len(raw))
	for i, line := range raw {
		line = strings.TrimRight(line, " \t\r")
		if j := strings.LastIndexByte(line, '\r'); j >= 0 {
			line = line[j+1:]
		}
		lines[i] = line
	}
	var kind string
	var result []string
	if diffCmd.MatchString(command) || strings.HasPrefix(clean, "diff --git ") {
		kind, result = "diff", foldDiff(lines)
	} else {
		kind = "log"
		if testsCmd.MatchString(command) {
			kind = "tests"
		}
		var kept []string
		for _, line := range lines {
			if progress.MatchString(line) && !important.MatchString(line) && !summary.MatchString(line) {
				continue
			}
			if kind == "tests" && passing.MatchString(line) && !failWord.MatchString(line) {
				continue
			}
			kept = append(kept, line)
		}
		result = Select(FoldRepeats(kept))
	}
	out := strings.Trim(strings.Join(result, "\n"), "\n")
	if float64(len(out)) > float64(len(text))*(1-MinSaving) {
		return "", "", false
	}
	return out, kind, true
}

func foldDiff(lines []string) []string {
	var result []string
	hidden, name := 0, ""
	closeFile := func() {
		if hidden > 0 {
			result = append(result, fmt.Sprintf("  [%d changed lines in generated file %s not shown]", hidden, name))
		}
	}
	for _, line := range lines {
		if m := diffStart.FindStringSubmatch(line); m != nil {
			closeFile()
			hidden, name = 0, ""
			if generated.MatchString(m[2]) {
				name = m[2]
			}
			result = append(result, line)
		} else if name != "" {
			if line != "" && (line[0] == '+' || line[0] == '-') && !strings.HasPrefix(line, "+++") && !strings.HasPrefix(line, "---") {
				hidden++
			}
		} else {
			result = append(result, line)
		}
	}
	closeFile()
	return result
}

// FoldRepeats turns runs of lines that differ only in numbers or ids into one line plus a count.
func FoldRepeats(lines []string) []string {
	var result []string
	last, count := "\x00", 0
	for i := 0; i <= len(lines); i++ {
		var line, form string
		if i < len(lines) {
			line = lines[i]
			form = shape.ReplaceAllString(line, "#")
			if form == last && !important.MatchString(line) {
				count++
				continue
			}
		}
		if count > 0 {
			result = append(result, fmt.Sprintf("  [%d more lines like this]", count))
		}
		if i < len(lines) {
			result = append(result, line)
		}
		last, count = form, 0
	}
	return result
}

// Select keeps the start, the end, and every important or summary line with its neighbours.
func Select(lines []string) []string {
	if len(lines) <= head+tail+20 {
		return lines
	}
	keep := map[int]bool{}
	for i := 0; i < head; i++ {
		keep[i] = true
	}
	for i := len(lines) - tail; i < len(lines); i++ {
		keep[i] = true
	}
	for i, line := range lines {
		if important.MatchString(line) || summary.MatchString(line) {
			for j := max(0, i-around); j <= min(len(lines)-1, i+around); j++ {
				keep[j] = true
			}
		}
	}
	var result []string
	previous := -1
	for i := range lines {
		if !keep[i] {
			continue
		}
		if i-previous > 1 {
			result = append(result, fmt.Sprintf("  [%d lines not shown]", i-previous-1))
		}
		result = append(result, lines[i])
		previous = i
	}
	return result
}

// Important reports whether a line is one that must never be dropped.
func Important(line string) bool { return important.MatchString(line) || summary.MatchString(line) }

// Save writes the full output to a private file in dir and removes files older than a week.
func Save(dir, text string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	os.Chmod(dir, 0o700)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > keepDays*24*time.Hour {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%d.txt", time.Now().Format("20060102-150405.000"), os.Getpid()))
	return path, os.WriteFile(path, []byte(text), 0o600)
}

// Compress shortens text, saves the full output in dir, and returns the text Claude should see.
func Compress(dir, text, command string) (string, bool, error) {
	short, _, ok := Shorten(text, command)
	if !ok {
		return "", false, nil
	}
	path, err := Save(dir, text)
	if err != nil {
		return "", false, err
	}
	return fmt.Sprintf("%s\n[shortened from %d to %d characters; errors, warnings and summaries are complete. Full output: %s]", short, len(text), len(short), path), true, nil
}
