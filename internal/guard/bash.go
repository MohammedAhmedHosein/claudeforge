package guard

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"

	"github.com/MohammedAhmedHosein/steelgate/internal/shell"
)

// bashCommand is one simple command as bash reads it.
type bashCommand struct {
	argv  []string // assignments first (NAME=value), then the words; parts known only at run time are shell.Runtime
	input []string // heredoc and here-string bodies fed to this command
}

// bashReading is what a real shell parser finds in a command line.
type bashReading struct {
	cmds          []bashCommand
	compoundInput []string // heredocs and here-strings fed to { }, ( ), if, while, for or case: any command inside may read them
	pipedShells   int      // shells (or ssh) reading commands from a pipe
	rawWords      []string // command words as written, for zsh expansions that run code
}

// bashView reads command with a real shell parser, which settles what the guard's own parser can only
// approximate: comments, line continuations, quotes, heredoc delimiters and nested expansions. ok is
// false when neither bash's nor zsh's grammar accepts the command.
func bashView(command string) (r bashReading, ok bool) {
	// Claude Code runs commands in the user's shell: bash, or zsh on macOS. Read as bash, else as zsh.
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		if file, err = syntax.NewParser(syntax.Variant(syntax.LangZsh)).Parse(strings.NewReader(command), ""); err != nil {
			return r, false
		}
	}
	readsCommands := func(call *syntax.CallExpr) bool { // a shell or ssh reading commands from its input
		c := shell.Unwrap(callArgv(call), isTool)
		name := programName(c.Program)
		rest := nonFlags(c.Args)
		switch {
		case shell.Shells[name]:
			return !hasFlag(c.Args, "-c") && (len(rest) == 0 || rest[0] == "-" || rest[0] == "/dev/stdin" || rest[0] == "/dev/fd/0")
		case name == "ssh":
			return len(rest) <= 1 // only the host: the input is the remote command
		}
		return false
	}
	syntax.Walk(file, func(node syntax.Node) bool {
		switch x := node.(type) {
		case *syntax.BinaryCmd:
			if (x.Op == syntax.Pipe || x.Op == syntax.PipeAll) && x.Y != nil {
				syntax.Walk(x.Y, func(inner syntax.Node) bool { // also | { bash; } and | (bash)
					if call, isCall := inner.(*syntax.CallExpr); isCall && readsCommands(call) {
						r.pipedShells++
					}
					return true
				})
			}
		case *syntax.Stmt:
			var input []string
			for _, rd := range x.Redirs {
				switch {
				case rd.Hdoc != nil:
					input = append(input, wordTextIn(rd.Hdoc, true))
				case rd.Op == syntax.WordHdoc && rd.Word != nil:
					input = append(input, wordText(rd.Word))
				case rd.Op == syntax.RdrIn && rd.Word != nil && strings.Contains(wordText(rd.Word), generated):
					if call, isCall := x.Cmd.(*syntax.CallExpr); isCall && readsCommands(call) {
						r.pipedShells++ // bash < <(...)
					}
				}
			}
			switch cmd := x.Cmd.(type) {
			case *syntax.CallExpr:
				for _, w := range cmd.Args {
					r.rawWords = append(r.rawWords, expandingParts(command, w)...)
				}
				if argv := callArgv(cmd); len(argv) > 0 {
					r.cmds = append(r.cmds, bashCommand{argv: argv, input: input})
				}
			case *syntax.DeclClause: // export, declare, local, readonly, typeset, nameref
				argv := []string{cmd.Variant.Value}
				for _, a := range cmd.Args {
					if a.Naked && a.Name == nil && a.Value != nil { // export STEELGATE_{HOME,BIN}=x
						words, ok := braceWords(a.Value, maxWords)
						if !ok {
							argv = tooManyWords
							break
						}
						argv = append(argv, words...)
						continue
					}
					argv = append(argv, assignText(a))
				}
				r.cmds = append(r.cmds, bashCommand{argv: argv, input: input})
			default:
				r.compoundInput = append(r.compoundInput, input...)
			}
		}
		return true
	})
	return r, true
}

// maxWords bounds brace expansion: {a,b}{a,b}... doubles per pair, and the hook must answer in time.
const maxWords = 1000

// tooManyWords is the argv of a command whose braces expand past maxWords; it asks.
var tooManyWords = []string{"__TOO_MANY_WORDS__"}

// expandingParts is the source text of a word's parts that zsh expands: unquoted text and extended
// globs (glob qualifiers), and parameter expansions, also inside double quotes. Quoted text is left
// out: zsh does not glob it.
func expandingParts(command string, w *syntax.Word) []string {
	var out []string
	source := func(n syntax.Node) {
		if start, end := int(n.Pos().Offset()), int(n.End().Offset()); start >= 0 && end <= len(command) && start < end {
			out = append(out, command[start:end])
		}
	}
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit, *syntax.ExtGlob, *syntax.ParamExp:
			source(p)
		case *syntax.DblQuoted:
			for _, inner := range p.Parts {
				if pe, isParam := inner.(*syntax.ParamExp); isParam {
					source(pe)
				}
			}
		}
	}
	return out
}

// callArgv is a simple command's assignments and words, braces expanded as bash expands them.
func callArgv(call *syntax.CallExpr) []string {
	var argv []string
	for _, a := range call.Assigns {
		argv = append(argv, assignText(a))
	}
	for _, w := range call.Args {
		words, ok := braceWords(w, maxWords-len(argv))
		if !ok {
			return tooManyWords
		}
		argv = append(argv, words...)
	}
	return argv
}

// braceWords expands one word's braces, giving up past limit words. It counts the expansion before
// making it, since {a,b}{a,b}... grows exponentially.
func braceWords(w *syntax.Word, limit int) ([]string, bool) {
	if !syntax.SplitBraces(w) { // no {a,b} or {1..3}: the word as it is
		return []string{wordText(w)}, true
	}
	if braceCount(w, limit) > limit {
		return nil, false
	}
	var out []string
	for _, expanded := range expand.Braces(w) {
		out = append(out, wordText(expanded))
	}
	return out, true
}

// braceCount estimates how many words a word's braces make, stopping once past limit.
func braceCount(w *syntax.Word, limit int) int {
	count := 1
	for _, part := range w.Parts {
		b, isBrace := part.(*syntax.BraceExp)
		if !isBrace {
			continue
		}
		n := 0
		if b.Sequence {
			n = limit + 1 // {1..N}: treat a range as possibly large; ranges in commands are rare
			if len(b.Elems) >= 2 {
				var from, to int
				if _, err := fmt.Sscan(b.Elems[0].Lit(), &from); err == nil {
					if _, err := fmt.Sscan(b.Elems[1].Lit(), &to); err == nil {
						n = to - from
						if n < 0 {
							n = -n
						}
						n++
					}
				}
			}
		} else {
			for _, e := range b.Elems {
				n += braceCount(e, limit)
			}
		}
		if count *= n; count > limit {
			return count
		}
	}
	return count
}

func assignText(a *syntax.Assign) string {
	if a.Name == nil {
		return wordText(a.Value)
	}
	return a.Name.Value + "=" + wordText(a.Value)
}

// wordText is a word's value as far as it is known before the command runs: quotes and escapes
// removed, every expansion replaced by shell.Runtime.
func wordText(w *syntax.Word) string { return wordTextIn(w, false) }

// wordTextIn reads a word; in a heredoc body bash removes backslashes only as inside double quotes.
func wordTextIn(w *syntax.Word, heredoc bool) string {
	if w == nil {
		return ""
	}
	var b strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(unescape(p.Value, heredoc)) // globs stay literal: the checks know rm -rf ~/*
		case *syntax.SglQuoted:
			if p.Dollar && strings.Contains(p.Value, `\`) {
				b.WriteString(obscured) // $'...' escapes such as \x6d spell other text
				continue
			}
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, inner := range p.Parts {
				if lit, isLit := inner.(*syntax.Lit); isLit {
					b.WriteString(unescape(lit.Value, true))
				} else {
					b.WriteString(shell.Runtime)
				}
			}
		case *syntax.ProcSubst:
			b.WriteString(generated) // <(...): a file of output made when it runs
		default: // parameters, command substitution, arithmetic, extended globs
			b.WriteString(shell.Runtime)
		}
	}
	return b.String()
}

// Markers for words spelled so their text only exists when the command runs: obscured ($'...'
// escapes, which can spell a program's name) and generated (<(...), output used as a file).
// Both count as shell.Runtime for the shared checks.
const (
	obscured  = "__OBSCURED__"
	generated = "__GENERATED__"
)

// isGlob reports a word bash would match against file names: *, ? or a [...] class. The test
// command [ and a lone ] are plain words.
func isGlob(s string) bool {
	if strings.ContainsAny(s, "*?") {
		return true
	}
	open := strings.IndexByte(s, '[')
	return open >= 0 && strings.IndexByte(s[open+1:], ']') >= 0
}

// plainRuntime turns the markers into shell.Runtime for the shared checks.
func plainRuntime(argv []string) []string {
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = strings.NewReplacer(obscured, shell.Runtime, generated, shell.Runtime).Replace(a)
	}
	return out
}

// unescape removes the backslashes bash removes: before any character outside quotes, before
// $ ` " \ and newline inside double quotes.
func unescape(s string, quoted bool) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && (!quoted || strings.IndexByte("$`\"\\\n", s[i+1]) >= 0) {
			i++
			if s[i] == '\n' {
				continue // a line continuation
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// programName is a program as the guard compares it: lower case, without .exe, without zsh's
// =command expansion.
func programName(p string) string {
	return strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(filepath.Base(p)), ".exe"), "=")
}

// hasFlag reports a flag among a shell's options, also combined (-lc, -ec).
func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag || (strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a[1:], strings.TrimPrefix(flag, "-"))) {
			return true
		}
	}
	return false
}

// zshCode finds zsh constructs that run code while expanding a word: glob qualifiers (e:..:) and
// (+func), and the ${(e)...} parameter flag.
var zshCode = regexp.MustCompile(`\((#q)?[^()\s]*[e+][:.'"(]|\$\{\([^)]*e[^)]*\)`)

// bashChecks applies the guard's checks to every command bash would run, input included, on top of
// the guard's own reading: wherever the two differ, the stricter verdict wins.
func bashChecks(command, cwd string, depth int) []Verdict {
	r, ok := bashView(command)
	if !ok {
		// bash would stop at a syntax error, but only after running what came before it; that
		// cannot be read reliably, so it is the user's call.
		return []Verdict{{"ask", "it cannot be read as a complete bash or zsh command, so not every part of it can be checked"}}
	}
	var verdicts []Verdict
	if r.pipedShells > 0 {
		verdicts = append(verdicts, Verdict{"ask", "a shell runs commands it reads from a pipe"})
	}
	for _, w := range r.rawWords {
		if zshCode.MatchString(w) {
			verdicts = append(verdicts, Verdict{"ask", "zsh would run code while expanding a word (a glob qualifier or the (e) flag)"})
			break
		}
	}
	for _, in := range r.compoundInput {
		if v := inspect(in, cwd, depth+1); v.Decision != "" {
			verdicts = append(verdicts, Verdict{"ask", "input to a { } or ( ) block may be run by a shell inside it: " + v.Reason})
		}
	}
	for _, cmd := range r.cmds {
		if len(cmd.argv) == 1 && cmd.argv[0] == tooManyWords[0] {
			verdicts = append(verdicts, Verdict{"ask", "its braces expand to too many words to check in time"})
			continue
		}
		raw := shell.Unwrap(cmd.argv, isTool)
		if strings.Contains(raw.Program, obscured) || strings.Contains(raw.Program, generated) || isGlob(raw.Program) {
			verdicts = append(verdicts, Verdict{"ask", "the name of the program it runs is spelled so it is only known when it runs"})
		}
		c := shell.Unwrap(plainRuntime(cmd.argv), isTool)
		c.Program = programName(c.Program)
		verdicts = append(verdicts, check(c, cwd, command, depth))
		verdicts = append(verdicts, nestedCommand(c.Program, c.Args, cwd, depth)...)
		for _, body := range cmd.input {
			switch {
			case shell.Shells[c.Program] || c.Program == "ssh":
				verdicts = append(verdicts, inspect(body, cwd, depth+1))
			case sqlClients[c.Program]:
				verdicts = append(verdicts, checkSQL(body, command), sqlShellEscape(body))
			default:
				if v := inspectAs(body, cwd, depth+1, false); v.Decision != "" { // text, not necessarily bash
					verdicts = append(verdicts, Verdict{"ask", "a line fed to " + c.Program + " would be dangerous if a shell runs it: " + v.Reason})
				}
			}
		}
		if sqlClients[c.Program] {
			verdicts = append(verdicts, sqlShellEscape(strings.Join(c.Args, "\n")))
		}
		if (shell.Shells[c.Program] && !hasFlag(raw.Args, "-c")) || c.Program == "source" || c.Program == "." {
			for _, a := range raw.Args { // bash <(...), bash -o errexit <(...), source <(...)
				if strings.Contains(a, generated) {
					verdicts = append(verdicts, Verdict{"ask", "a shell runs a script made when it runs"})
					break
				}
			}
		}
	}
	return verdicts
}

// commandArg finds the command a program takes with -c (also -qc, -c'cmd') or --command (also
// --command=cmd).
func commandArg(args []string) (string, bool) {
	for i, a := range args {
		switch {
		case a == "--command" || a == "-c":
			if i+1 < len(args) {
				return args[i+1], true
			}
		case strings.HasPrefix(a, "--command="):
			return strings.TrimPrefix(a, "--command="), true
		case strings.HasPrefix(a, "-c") && len(a) > 2:
			return a[2:], true // su -c'cmd'
		case strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.HasSuffix(a, "c"):
			if i+1 < len(args) {
				return args[i+1], true // script -qc cmd
			}
		}
	}
	return "", false
}

// nestedCommand checks the command that programs such as find -exec, trap, su -c or cmd /c run.
func nestedCommand(program string, args []string, cwd string, depth int) []Verdict {
	after := func(flags ...string) (string, bool) {
		for i, a := range args {
			for _, flag := range flags {
				if strings.EqualFold(a, flag) && i+1 < len(args) {
					return args[i+1], true
				}
			}
		}
		return "", false
	}
	switch program {
	case "trap":
		rest := args
		if len(rest) > 0 && rest[0] == "--" {
			rest = rest[1:]
		}
		if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			return []Verdict{inspect(rest[0], cwd, depth+1)}
		}
	case "su", "runuser", "script", "flock":
		if s, ok := commandArg(args); ok {
			return []Verdict{inspect(s, cwd, depth+1)}
		}
	case "watch":
		i := 0
		for i < len(args) && (strings.HasPrefix(args[i], "-") || regexp.MustCompile(`^[\d.]+$`).MatchString(args[i])) {
			i++ // options and the interval of -n
		}
		switch rest := args[i:]; len(rest) {
		case 0:
		case 1:
			return []Verdict{inspect(rest[0], cwd, depth+1)} // watch 'cmd': run through sh -c
		default:
			return []Verdict{inspect(shellJoin(rest), cwd, depth+1)}
		}
	case "find":
		var out []Verdict
		for i := 0; i < len(args); i++ {
			if a := args[i]; a == "-exec" || a == "-execdir" || a == "-ok" || a == "-okdir" {
				j := i + 1
				for j < len(args) && args[j] != ";" && args[j] != "+" {
					j++
				}
				out = append(out, inspect(strings.ReplaceAll(shellJoin(args[i+1:j]), "{}", "found-file"), cwd, depth+1))
				i = j
			}
		}
		return out
	case "powershell", "pwsh":
		if s, ok := after("-c", "-command", "-co", "-com", "-comm", "-comma", "-comman"); ok {
			return []Verdict{PowerShell(s, cwd)}
		}
		for _, a := range args {
			if l := strings.ToLower(a); l == "-e" || l == "-ec" || l == "-en" || strings.HasPrefix(l, "-enc") {
				return []Verdict{{"ask", "it runs an encoded PowerShell command that cannot be checked"}}
			}
		}
		if rest := nonFlags(args); len(rest) > 0 && !hasFlag(args, "-file") && !hasFlag(args, "-f") {
			return []Verdict{PowerShell(strings.Join(rest, " "), cwd)} // Windows PowerShell runs a bare argument as a command
		}
	case "cmd":
		for i, a := range args {
			if strings.EqualFold(a, "/c") || strings.EqualFold(a, "/k") {
				// cmd's text uses backslashes as path separators, not escapes
				return []Verdict{inspect(strings.ReplaceAll(strings.Join(args[i+1:], " "), `\`, "/"), cwd, depth+1)}
			}
		}
	}
	return nil
}

// sqlShellEscape asks when SQL client input runs a shell command: psql \! and \o or \g to a pipe;
// sqlite .shell and .system (and their abbreviations) and .once or .output to a pipe; mysql \!,
// system and pager; sqlcmd !!; COPY ... TO PROGRAM on the server.
func sqlShellEscape(text string) Verdict {
	if sqlEscape.MatchString(text) {
		return Verdict{"ask", "the SQL client is told to run a shell command"}
	}
	return Verdict{}
}

var sqlEscape = regexp.MustCompile(`(?mi)(^|\s|;|['"])(\\!|\\[og]\s*['"]?\||\.(sh|she|shel|shell|sy|sys|syst|syste|system)\b|\.(once|output|read|import)\s+['"]?\||system\s|pager\s|!!)|\bto\s+program\b`)
