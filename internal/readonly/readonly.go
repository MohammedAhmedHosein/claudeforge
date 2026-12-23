// Package readonly decides whether a shell command only looks at things. The reviewer agents run
// under it: they may read, search, diff and run tests, but never change the project.
package readonly

import (
	"regexp"
	"strings"

	"github.com/MohammedAhmedHosein/steelgate/internal/shell"
)

// Reviewers are the plugin agents that must stay read-only (agent_type is "steelgate:<name>").
var Reviewers = []string{"architect", "security-reviewer", "performance-engineer", "code-reviewer", "production-readiness"}

// PluginAgent reports an agent of this plugin, under its current or its former name (claudeforge:,
// until 0.5.0): sessions started before the rename still use the old one.
func PluginAgent(agentType string) bool {
	return strings.HasPrefix(agentType, "steelgate:") || strings.HasPrefix(agentType, "claudeforge:")
}

// IsReviewer reports whether an agent_type belongs to a read-only agent.
func IsReviewer(agentType string) bool {
	name := strings.TrimPrefix(strings.TrimPrefix(agentType, "steelgate:"), "claudeforge:")
	for _, r := range Reviewers {
		if name == r {
			return true
		}
	}
	return false
}

var (
	gitRead  = set("diff log show status blame ls-files ls-tree rev-parse merge-base grep shortlog describe cat-file branch tag remote config")
	look     = set("ls cat head tail wc grep egrep rg ag find tree stat file du sort uniq cut tr nl column jq diff comm pwd cd echo printf true test [ date which basename dirname realpath sed awk for done fi zipinfo strings xxd od shasum md5 uname sw_vers procsub")
	checkers = set("pytest vitest jest mocha tsc eslint mypy pyright phpunit rspec")
	shellSet = set("export set unset type shopt")
	// read-only PowerShell commands, for reviewer agents on Windows
	powershellLook = set("get-content gc get-childitem gci dir get-item test-path get-location select-string sls measure-object get-filehash format-list format-table write-output")

	writesReport = regexp.MustCompile(`(^| )(-o|--output-file|--outputFile|--output|--outfile|--junit\S*|--coverage\S*|--cache-location\S*)(=| |$)`)
	fixes        = regexp.MustCompile(`--(fix|write|update\S*|watch)\b|(^| )-u( |$)`)
	scriptName   = regexp.MustCompile(`^(test|lint|typecheck|type-check|types|check)([:_-][\w:-]*)?$`)
	scriptWrites = regexp.MustCompile(`(?i)fix|write|update|format|snap|prettier|watch|coverage|(^|[:_-])u$`)
	tempPath     = regexp.MustCompile(`^(/tmp|/private/tmp|/var/folders)(/|$)|^\$\{?TMPDIR\}?(/|$)`)
	assignment   = regexp.MustCompile(`(?:^|[\s;&|(])([A-Za-z_]\w*)=(\S*)`)
	mktemp       = regexp.MustCompile(`\$\(mktemp\b[^()]*\)`)
	singleQuoted = regexp.MustCompile(`'[^']*'`)
	procSub      = regexp.MustCompile(`<\(([^()]*)\)`)
)

func set(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

// Check returns why command is refused, or "" when it only reads.
func Check(command string) string {
	text, _ := shell.SplitHeredocs(command)
	temps := tempNames(text)
	if targets, ok := redirects(text); !ok {
		return "writing to a file"
	} else {
		for _, t := range targets {
			if t != "/dev/null" && t != "/dev/stdout" && t != "/dev/stderr" && !isTemp(t, temps) {
				return "writing to a file"
			}
		}
	}
	if strings.Contains(mktemp.ReplaceAllString(singleQuoted.ReplaceAllString(text, "''"), ""), "$(") || strings.Contains(singleQuoted.ReplaceAllString(text, "''"), "`") {
		return "command substitution"
	}
	parts := []string{procSub.ReplaceAllString(text, "procsub")}
	for _, m := range procSub.FindAllStringSubmatch(text, -1) {
		parts = append(parts, m[1])
	}
	for _, part := range parts {
		for _, seg := range shell.Segments(part) {
			c := shell.Unwrap(seg.Argv, nil)
			if !allowed(c.Program, c.Args, temps) {
				shown := c.Program
				if len(c.Args) > 0 {
					shown += " " + c.Args[0]
				}
				return "`" + strings.TrimSpace(shown) + "`"
			}
		}
	}
	return ""
}

func allowed(program string, args []string, temps map[string]bool) bool {
	rest := strings.Join(args, " ")
	if runsChecks(program, args, rest) {
		return true
	}
	if shellSet[program] || (len(args) == 1 && (args[0] == "--version" || args[0] == "-version" || args[0] == "-v" || args[0] == "-V" || args[0] == "version")) {
		return true
	}
	var paths []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			paths = append(paths, a)
		}
	}
	switch program {
	case "git":
		action := ""
		for _, a := range args {
			if !strings.HasPrefix(a, "-") {
				action = a
				break
			}
		}
		if (action == "branch" || action == "tag") && len(paths) > 1 && !regexp.MustCompile(`--(list|contains|merged|no-merged|points-at|sort)|(^| )-l( |$)`).MatchString(rest) {
			return false
		}
		if action == "config" && !regexp.MustCompile(`--(get\S*|list|show-origin)|(^| )-l( |$)`).MatchString(rest) {
			return false
		}
		if (action == "branch" || action == "tag" || action == "remote") && regexp.MustCompile(`(^| )(-[dDmMcCfu]\w*|--(delete|move|copy|force|unset|add|set-upstream\S*|edit)|add|remove|rename|set-url)( |$)`).MatchString(rest) {
			return false
		}
		return gitRead[action] && !strings.Contains(rest, "--output") && !strings.Contains(rest, "--ext-diff") && !regexp.MustCompile(`(^| )-c `).MatchString(rest)
	case "steelgate", "claudeforge":
		if len(args) == 0 {
			return false
		}
		switch args[0] {
		case "gate", "map", "status", "doctor":
			return !(args[0] == "gate" && len(args) > 1 && args[1] == "attest")
		case "catalog":
			return len(args) > 1 && (args[1] == "search" || args[1] == "show" || args[1] == "status" || args[1] == "list" || args[1] == "findings")
		}
		return false
	case "find":
		return !regexp.MustCompile(`-(delete|exec\w*|ok\w*|fprint\w*|fls)\b`).MatchString(rest)
	case "sed":
		return !regexp.MustCompile(`(^| )(-\w*i|--in-place)|(^|[;\d$/}])\s*[we] ?\S`).MatchString(rest)
	case "awk":
		return !regexp.MustCompile(`system\s*\(|\|\s*"|>\s*"|\bgetline\b`).MatchString(rest)
	case "sort", "tree":
		return !regexp.MustCompile(`(^| )(-o|--output)`).MatchString(rest)
	case "date":
		return !regexp.MustCompile(`(^| )(-s|--set)|(^| )\d{8,}`).MatchString(rest)
	case "rg":
		for _, a := range args {
			if a == "--pre" || strings.HasPrefix(a, "--pre=") {
				return false
			}
		}
		return true
	case "unzip":
		return len(args) > 0 && regexp.MustCompile(`^-[lpvZq]*[lpvZ][lpvZq]*$`).MatchString(args[0])
	case "tar":
		return len(args) > 0 && regexp.MustCompile(`^-?[vfzjJ]*t[vfzjJ]*$`).MatchString(args[0])
	case "mkdir", "mktemp": // scratch space for experiments, never in the project
		for _, p := range paths {
			if !isTemp(p, temps) {
				return false
			}
		}
		return program == "mktemp" || len(paths) > 0
	case "cp", "rsync":
		for _, a := range args {
			if a == "--remove-source-files" {
				return false
			}
		}
		return len(paths) >= 2 && isTemp(paths[len(paths)-1], temps)
	}
	return program == "" || look[program] || powershellLook[strings.ToLower(program)] // "" is a line of only VAR=value assignments
}

func runsChecks(program string, args []string, rest string) bool {
	if fixes.MatchString(rest) {
		return false
	}
	switch program {
	case "npm", "pnpm", "yarn", "bun":
		var names []string
		for _, a := range args {
			if !strings.HasPrefix(a, "-") {
				names = append(names, a)
			}
		}
		if len(names) > 0 && (names[0] == "run" || names[0] == "run-script") {
			names = names[1:]
		}
		return len(names) > 0 && scriptName.MatchString(names[0]) && !scriptWrites.MatchString(names[0])
	case "ruff":
		return len(args) > 0 && args[0] == "check"
	case "go", "cargo":
		return len(args) > 0 && (args[0] == "test" || args[0] == "vet" || args[0] == "check" || args[0] == "clippy")
	case "mvn", "mvnw", "gradle", "gradlew":
		runs, publishes := false, false
		for _, a := range args {
			runs = runs || a == "test" || a == "verify" || a == "check"
			publishes = publishes || a == "install" || a == "deploy" || a == "publish" || a == "release"
		}
		return runs && !publishes
	case "python", "python3":
		return len(args) > 1 && args[0] == "-m" && (args[1] == "pytest" || args[1] == "unittest")
	case "node":
		return len(args) > 0 && (args[0] == "--test" || args[0] == "--check")
	}
	if checkers[program] {
		return !writesReport.MatchString(rest) && (program != "tsc" || strings.Contains(rest, "--noEmit"))
	}
	return false
}

// tempNames are variables that only ever hold a temporary folder: D=$(mktemp -d) or D=/tmp/x.
func tempNames(text string) map[string]bool {
	safe := map[string]bool{}
	for _, m := range assignment.FindAllStringSubmatch(text, -1) {
		name, value := m[1], strings.Trim(m[2], `"'`)
		ok := strings.HasPrefix(value, "$(mktemp") || (isTemp(value, nil) && !strings.Contains(value, ".."))
		if prev, seen := safe[name]; seen {
			safe[name] = prev && ok
		} else {
			safe[name] = ok
		}
	}
	for name, ok := range safe {
		if !ok {
			delete(safe, name)
		}
	}
	return safe
}

func isTemp(path string, names map[string]bool) bool {
	path = strings.Trim(path, `"'`)
	for _, part := range strings.Split(path, "/") {
		if part == ".." {
			return false
		}
	}
	if tempPath.MatchString(path) {
		return true
	}
	for name := range names {
		if regexp.MustCompile(`^\$\{?` + regexp.QuoteMeta(name) + `\}?(/|$)`).MatchString(path) {
			return true
		}
	}
	return false
}

// redirects returns output redirection targets outside quotes; ok is false when the line cannot be read
// or writes into a process substitution.
func redirects(text string) ([]string, bool) {
	tokens, err := shell.Lex(text, ";|&()<>")
	if err != nil {
		return nil, false
	}
	var targets []string
	for i, t := range tokens {
		if strings.Contains(t, ">(") {
			return nil, false
		}
		if t != "" && strings.Trim(t, "<>&") == "" && strings.Contains(t, ">") && !strings.HasSuffix(t, "&") {
			if i+1 < len(tokens) {
				targets = append(targets, tokens[i+1])
			} else {
				targets = append(targets, "")
			}
		}
	}
	return targets, true
}
