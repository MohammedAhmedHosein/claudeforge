// Package shell splits command lines the way a POSIX shell would, closely enough for policy
// checks: quoting, operators, heredocs, substitutions and command wrappers. It never runs anything.
package shell

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

// Lex splits text into words and operator tokens. Runs of characters from punct form one token
// (so "&&", "||", "2>&1" pieces and "<(" come out as single tokens). Quotes are removed.
func Lex(text, punct string) ([]string, error) {
	var tokens []string
	var word strings.Builder
	inWord := false
	flush := func() {
		if inWord {
			tokens = append(tokens, word.String())
			word.Reset()
			inWord = false
		}
	}
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '\'':
			end := indexRune(runes, i+1, '\'')
			if end < 0 {
				return nil, errors.New("unterminated single quote")
			}
			word.WriteString(string(runes[i+1 : end]))
			inWord, i = true, end
		case r == '"':
			j := i + 1
			for ; j < len(runes) && runes[j] != '"'; j++ {
				if runes[j] == '\\' && j+1 < len(runes) && strings.ContainsRune("\"\\$`\n", runes[j+1]) {
					j++
				}
				word.WriteRune(runes[j])
			}
			if j >= len(runes) {
				return nil, errors.New("unterminated double quote")
			}
			inWord, i = true, j
		case r == '\\' && i+1 < len(runes):
			if runes[i+1] != '\n' {
				word.WriteRune(runes[i+1])
				inWord = true
			}
			i++
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			flush()
		case strings.ContainsRune(punct, r):
			flush()
			j := i
			for j < len(runes) && strings.ContainsRune(punct, runes[j]) {
				j++
			}
			tokens = append(tokens, string(runes[i:j]))
			i = j - 1
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	flush()
	return tokens, nil
}

func indexRune(runes []rune, from int, r rune) int {
	for i := from; i < len(runes); i++ {
		if runes[i] == r {
			return i
		}
	}
	return -1
}

// SeparateLines turns newlines outside quotes into " ; " (a newline inside quotes is text).
func SeparateLines(command string) string {
	command = strings.ReplaceAll(command, "\\\n", " ")
	var out strings.Builder
	quote, escape := rune(0), false
	for _, r := range command {
		switch {
		case escape:
			escape = false
		case r == '\\' && quote != '\'':
			escape = true
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case r == '\n':
			out.WriteString(" ; ")
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

var fdDup = regexp.MustCompile(`\d*>&\d|&>\s*/dev/null`)

// Segment is one simple command and the operator that came before it.
type Segment struct {
	Op   string
	Argv []string
}

// Segments splits a command line into simple commands at ; | & && || ( ) and newlines.
func Segments(command string) []Segment {
	command = fdDup.ReplaceAllString(command, " ")
	tokens, err := Lex(SeparateLines(command), ";|&()")
	if err != nil {
		// Quotes this lexer cannot pair up (comments, $'...' escapes): every line counts as its own
		// command, so a quote it misreads cannot fold a later line into an earlier one's arguments.
		tokens = strings.Fields(regexp.MustCompile(`([;|&()]+)`).ReplaceAllString(strings.ReplaceAll(command, "\n", " ; "), " $1 "))
	}
	var out []Segment
	var argv []string
	op := ""
	for _, t := range append(tokens, ";") {
		if t != "" && strings.Trim(t, ";|&()") == "" {
			if len(argv) > 0 {
				out = append(out, Segment{op, argv})
			}
			argv, op = nil, t
			continue
		}
		argv = append(argv, t)
	}
	return out
}

// Heredoc is a heredoc body and the words of the line that introduced it.
type Heredoc struct {
	Words []string
	Body  string
}

var heredocStart = regexp.MustCompile(`<<-?\s*\\?(['"]?)(\w+)(['"]?)`) // <<EOF, <<'EOF', <<"EOF", <<\EOF

// SplitHeredocs removes heredoc bodies from command and returns them separately. It does not
// decide who reads a body; callers check the words of the introducing line. As in the shell, a
// `<<` inside quotes starts nothing: such text stays in the command and is checked.
func SplitHeredocs(command string) (string, []Heredoc) {
	lines := strings.Split(command, "\n")
	var out []string
	var docs []Heredoc
	var open []quoteFrame // the shell contexts open at the start of the line
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		out = append(out, line)
		next, outside := scanQuotes(line, open)
		open = next
		for _, m := range heredocStart.FindAllStringSubmatchIndex(line, -1) {
			if !outside[m[0]] || line[m[2]:m[3]] != line[m[6]:m[7]] || (m[0] > 0 && line[m[0]-1] == '<') {
				continue // quoted, mismatched quotes, or a <<< here-string
			}
			tag := line[m[4]:m[5]]
			var body []string
			j := i + 1
			for ; j < len(lines); j++ {
				if strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(lines[j]), ")")) == tag {
					break
				}
				body = append(body, lines[j])
			}
			words := regexp.MustCompile(`[\w./-]+`).FindAllString(line, -1)
			for k := range words {
				words[k] = filepath.Base(words[k])
			}
			docs = append(docs, Heredoc{Words: words, Body: strings.Join(body, "\n")})
			if j < len(lines) && strings.HasSuffix(strings.TrimSpace(lines[j]), ")") {
				out = append(out, ")")
			}
			i = j
		}
	}
	return strings.Join(out, "\n"), docs
}

// quoteFrame is one shell context: the quote or expansion open in it and how many brackets it has
// open. `$(` starts a new context, also inside double quotes, as in the shell. In arithmetic
// (`$((`, `((`, `$[`) and parameter expansion (`${`), `<<` is a shift or text, never a heredoc.
type quoteFrame struct {
	quote byte // 0; '\'' or '"'; 'A' for $'...'; 'M' arithmetic; 'B' $[...]; 'P' ${...}
	depth int
}

// scanQuotes walks one line starting from the contexts open at its start and returns the contexts
// at its end and, for each byte, whether it is plain shell text: outside quotes, expansions and
// comments, where a `<<` really starts a heredoc.
func scanQuotes(line string, open []quoteFrame) ([]quoteFrame, []bool) {
	st := append([]quoteFrame{}, open...)
	if len(st) == 0 {
		st = []quoteFrame{{}}
	}
	outside := make([]bool, len(line))
	escaped := false
	wordStart := func(i int) bool { return i == 0 || strings.ContainsRune(" \t;&|(", rune(line[i-1])) }
	for i := 0; i < len(line); i++ {
		c := line[i]
		top := &st[len(st)-1]
		next := byte(0)
		if i+1 < len(line) {
			next = line[i+1]
		}
		outside[i] = top.quote == 0 && !escaped
		switch {
		case escaped:
			escaped = false
		case c == '\\' && top.quote != '\'':
			escaped = true
		case top.quote == 'M' || top.quote == 'B' || top.quote == 'P':
			openCh, closeCh := map[byte][2]byte{'M': {'(', ')'}, 'B': {'[', ']'}, 'P': {'{', '}'}}[top.quote][0], map[byte][2]byte{'M': {'(', ')'}, 'B': {'[', ']'}, 'P': {'{', '}'}}[top.quote][1]
			switch {
			case c == openCh:
				top.depth++
			case c == closeCh && top.depth > 0:
				top.depth--
			case c == closeCh && top.quote != 'M':
				st = st[:len(st)-1]
			case c == closeCh && next == ')': // the end of (( ... ))
				st = st[:len(st)-1]
				i++
			}
		case top.quote == 'A':
			if c == '\'' {
				top.quote = 0
			}
		case top.quote != '\'' && c == '$' && next == '(' && i+2 < len(line) && line[i+2] == '(':
			st = append(st, quoteFrame{quote: 'M'})
			i += 2
		case top.quote != '\'' && c == '$' && next == '(':
			st = append(st, quoteFrame{})
			i++
		case top.quote != '\'' && c == '$' && next == '{':
			st = append(st, quoteFrame{quote: 'P'})
			i++
		case top.quote != '\'' && c == '$' && next == '[':
			st = append(st, quoteFrame{quote: 'B'})
			i++
		case top.quote == 0 && c == '$' && next == '\'':
			top.quote = 'A'
			i++
		case top.quote == 0 && c == '(' && next == '(' && wordStart(i):
			st = append(st, quoteFrame{quote: 'M'})
			i++
		case top.quote == 0 && c == '#' && wordStart(i):
			for k := i; k < len(line); k++ { // a comment: nothing after it on this line counts
				outside[k] = false
			}
			return st, outside
		case top.quote == 0 && c == '(':
			top.depth++
		case top.quote == 0 && c == ')':
			if top.depth > 0 {
				top.depth--
			} else if len(st) > 1 {
				st = st[:len(st)-1]
			}
		case top.quote == 0 && (c == '\'' || c == '"'):
			top.quote = c
		case (top.quote == '\'' || top.quote == '"') && c == top.quote:
			top.quote = 0
		}
	}
	return st, outside
}

var substitution = regexp.MustCompile("\\$\\(([^()]+)\\)|`([^`]+)`")

// Substitutions returns the commands inside $(...) and backticks, and the line with each replaced
// by the placeholder Runtime.
func Substitutions(command string) ([]string, string) {
	var inner []string
	for _, m := range substitution.FindAllStringSubmatch(command, -1) {
		if m[1] != "" {
			inner = append(inner, m[1])
		} else if m[2] != "" {
			inner = append(inner, m[2])
		}
	}
	return inner, substitution.ReplaceAllString(command, Runtime)
}

// Runtime stands for a value only known when the command runs.
const Runtime = "__RUNTIME__"

// Shells are programs that run their argument as a script.
var Shells = set("sh bash zsh dash ksh ksh93 mksh ash fish")

var (
	wrappers = set("sudo doas env command builtin nohup time nice ionice stdbuf caffeinate exec setsid noglob nocorrect repeat - xargs timeout gtimeout rtk " +
		"arch pkexec unshare systemd-run unbuffer ssh-agent sandbox-exec runuser taskset flock chroot script") // zsh: nocorrect, repeat N, - (exec)
	// operandBefore: wrappers that take one operand before the command, and what it looks like
	operandBefore = map[string]*regexp.Regexp{"flock": regexp.MustCompile(`.`), "chroot": regexp.MustCompile(`.`),
		"script": regexp.MustCompile(`.`), "taskset": regexp.MustCompile(`^((0[xX])?[0-9a-fA-F]+|[0-9,-]+)$`)}
	runners       = set("npx bunx pnpx")
	wrapperValues = map[string]map[string]bool{"sudo": set("-u -g -h -p -C -D -R -T -U"), "doas": set("-u -C"), "env": set("-u -C -P -S"), "nice": set("-n"), "ionice": set("-c -n -p"),
		"timeout": set("-s -k --signal --kill-after"), "exec": set("-a"),
		"sandbox-exec": set("-n -p -f -D"), "runuser": set("-u -g -G --user --group --supp-group"), "unshare": set("--map-user --map-group --propagation --setgroups -S -G --setuid --setgid -R --root -w --wd"),
		"systemd-run": set("-u -p -E -M -H --host --unit --property --setenv --machine --working-directory --on-calendar --description --slice --uid --gid --nice"),
		"taskset":     set("-c --cpu-list"), "flock": set("-w -E --wait --timeout --conflict-exit-code"), "chroot": set("--userspec --groups"),
		"pkexec": set("--user"), "arch": set("-arch"), "ssh-agent": set("-a -t -E -P -O"), "gtimeout": set("-s -k"), "stdbuf": set("-i -o -e"), "xargs": set("-I -n -P -L -d -E -s")}
	toolRunners  = map[string]string{"bundle": "exec", "uv": "run", "poetry": "run", "pipenv": "run", "pdm": "run", "hatch": "run", "rye": "run", "conda": "run", "mamba": "run", "micromamba": "run"}
	envRunners   = map[string]string{"railway": "run", "doppler": "run", "op": "run", "infisical": "run", "dotenv": "", "env-cmd": ""}
	runnerValues = set("-n --name -p --prefix --with --env-file --python --project --directory -e --env --environment -s --service -c --config -f --file")
	controlWords = set("{ } ! then do else if while until elif")
	production   = regexp.MustCompile(`(?i)(^|[^a-z])(prod|production)([^a-z]|$)`)
)

func set(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

// Command is a simple command with its prefixes understood.
type Command struct {
	Assignments []string // VAR=value
	Program     string   // base name
	Args        []string
	// RemoteEnv names an environment runner (railway run, doppler run, ...) the command runs
	// under; "prod" when its options name production.
	RemoteEnv string
	// Wrappers holds each wrapper Unwrap passed through with the words after it (sudo -u x script -c
	// '...' gives [sudo -u x script -c '...'] and [script -c '...']): some run text of their own.
	Wrappers [][]string
}

// GroupTakesNext reports whether a group of short options (-iu, -eo, +eo) takes the next word as a
// value. As getopt reads it, the first letter that takes a value swallows the rest of the word, so
// only a group whose first such letter is its last takes the next word: -iu root, but not -uroot.
func GroupTakesNext(group string, values map[string]bool) bool {
	if len(group) < 2 || group[1] == '-' {
		return false
	}
	sign := group[:1]
	for j := 1; j < len(group); j++ {
		if values[sign+group[j:j+1]] {
			return j == len(group)-1
		}
	}
	return false
}

// Unwrap drops VAR=value, wrappers (sudo, env, timeout ...) and runners (npx, uv run, railway run ...).
// isTool, when set, says that `pnpm X` / `yarn X` / `bun X` runs the tool X.
func Unwrap(argv []string, isTool func(string) bool) Command {
	var c Command
	argv = append([]string(nil), argv...)
	for len(argv) > 0 {
		name := filepath.Base(argv[0])
		// Wrappers are recognised in any letter case (SUDO, Env): case-insensitive file systems run
		// them. The program itself keeps its spelling; callers decide how to compare it.
		head := strings.TrimSuffix(strings.ToLower(name), ".exe")
		switch {
		case regexp.MustCompile(`^\w+=`).MatchString(argv[0]):
			c.Assignments = append(c.Assignments, argv[0])
			argv = argv[1:]
		case controlWords[head]:
			argv = argv[1:]
		case wrappers[head] || runners[head]:
			c.Wrappers = append(c.Wrappers, argv)
			values := wrapperValues[head]
			argv = argv[1:]
			listGiven := false // taskset -c LIST or -p: the CPUs are an option's value, not an operand
			for len(argv) > 0 && (strings.HasPrefix(argv[0], "-") || regexp.MustCompile(`^\d+[smhd]?$`).MatchString(argv[0])) {
				flag := argv[0]
				argv = argv[1:]
				group := len(flag) > 2 && flag[0] == '-' && flag[1] != '-'
				if head == "taskset" && (flag == "--cpu-list" || flag == "--pid" || strings.HasPrefix(flag, "--cpu-list=") || strings.HasPrefix(flag, "--pid=") ||
					(group || len(flag) == 2) && strings.ContainsAny(flag[1:], "cp")) {
					listGiven = true
				}
				// -u root, and -iu root or -ac 0-3; not -uroot, whose value is attached
				if (values[flag] || (group && GroupTakesNext(flag, values))) && len(argv) > 0 {
					argv = argv[1:]
				}
				if flag == "--" {
					break
				}
			}
			// flock FILE, chroot DIR, script FILE (macOS), taskset MASK: an operand before the command
			if skip, ok := operandBefore[head]; ok && !listGiven && len(argv) > 1 && skip.MatchString(argv[0]) {
				argv = argv[1:]
			}
		case (head == "pnpm" || head == "yarn" || head == "npm" || head == "bun") && len(argv) > 1 && (argv[1] == "exec" || argv[1] == "dlx" || argv[1] == "x"):
			var rest []string
			for _, a := range argv[2:] {
				if a != "--" {
					rest = append(rest, a)
				}
			}
			argv = rest
		case (head == "pnpm" || head == "yarn" || head == "bun") && len(argv) > 1 && isTool != nil && isTool(argv[1]):
			argv = argv[1:]
		case head == "docker-compose":
			return Command{Assignments: c.Assignments, Program: "docker", Args: append([]string{"compose"}, argv[1:]...), RemoteEnv: c.RemoteEnv, Wrappers: c.Wrappers}
		case toolRunners[head] != "" && len(argv) > 1 && argv[1] == toolRunners[head]:
			argv = skipOptions(argv[2:])
		case hasKey(envRunners, head) && (envRunners[head] == "" || (len(argv) > 1 && argv[1] == envRunners[head])):
			rest := argv[1:]
			if envRunners[head] != "" {
				rest = argv[2:]
			}
			options := rest
			if i := index(rest, "--"); i >= 0 {
				options = rest[:i]
			} else if len(options) > 4 {
				options = options[:4]
			}
			c.RemoteEnv = head
			for _, o := range options {
				if production.MatchString(o) {
					c.RemoteEnv = "prod"
				}
			}
			if i := index(rest, "--"); i >= 0 {
				argv = rest[i+1:]
			} else {
				argv = skipOptions(rest)
			}
		default:
			c.Program, c.Args = name, argv[1:]
			return c
		}
	}
	return c
}

func skipOptions(argv []string) []string {
	for len(argv) > 0 && strings.HasPrefix(argv[0], "-") {
		flag := argv[0]
		argv = argv[1:]
		if runnerValues[flag] && len(argv) > 0 {
			argv = argv[1:]
		}
	}
	return argv
}

func hasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

func index(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// Production reports whether text names production as a word or name segment.
func Production(text string) bool { return production.MatchString(text) }
