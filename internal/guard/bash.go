package guard

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"

	"github.com/MohammedAhmedHosein/steelgate/internal/shell"
)

// bashCommand is one simple command as bash reads it.
type bashCommand struct {
	argv           []string // assignments first (NAME=value), then the words; parts known only at run time are shell.Runtime
	input          []string // heredoc and here-string bodies fed to this command
	generatedInput bool     // its input comes from <(...)
}

// bashReading is what a real shell parser finds in a command line.
type bashReading struct {
	cmds          []bashCommand
	compoundInput []string // heredocs and here-strings fed to { }, ( ), if, while, for or case: any command inside may read them
	pipedShells   int      // shells (or ssh) reading commands from a pipe
	selfWrites    []string // output redirected into Steelgate's files or Claude Code's settings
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
	bodies := map[*syntax.Word]bool{} // heredoc bodies are text, not words zsh expands
	syntax.Walk(file, func(node syntax.Node) bool {
		if rd, isRedirect := node.(*syntax.Redirect); isRedirect && rd.Hdoc != nil {
			bodies[rd.Hdoc] = true
		}
		return true
	})
	syntax.Walk(file, func(node syntax.Node) bool {
		if w, isWord := node.(*syntax.Word); isWord && !bodies[w] {
			r.rawWords = append(r.rawWords, expandingParts(command, w)...)
		}
		return true
	})
	readsCommands := func(call *syntax.CallExpr) bool { // a shell or ssh reading commands from its input
		argv := callArgv(call)
		if len(argv) > 0 && (programName(argv[0]) == "sudo" || programName(argv[0]) == "doas") {
			// sudo -s, sudo -i -u root, sudo --login, doas -s: a shell reading the pipe
			opts := argv[1:]
			if (hasFlag(opts, "-s") || hasFlag(opts, "-i") || hasFlag(opts, "--shell") || hasFlag(opts, "--login")) && len(operands(opts, sudoValues)) == 0 {
				return true
			}
		}
		c := shell.Unwrap(argv, isTool)
		name := programName(c.Program)
		args := c.Args
		if name == "busybox" && len(args) > 0 && shell.Shells[programName(args[0])] {
			name, args = programName(args[0]), args[1:]
		}
		rest := operands(args, shellValues)
		switch {
		case shell.Shells[name]:
			if hasFlag(args, "-c") {
				return false
			}
			stdin := map[string]bool{"-": true, "/dev/stdin": true, "/dev/fd/0": true, "/proc/self/fd/0": true}
			return hasFlag(args, "-s") || len(rest) == 0 || stdin[rest[0]]
		case name == "su":
			return !hasFlag(args, "-c") && !hasFlag(args, "--command") // su without a command runs a shell on the input
		case name == "ssh":
			return len(operands(args, sshValues)) <= 1 // only the host: the input is the remote command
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
			generatedInput := false
			for _, rd := range x.Redirs {
				switch {
				case rd.Hdoc != nil:
					input = append(input, wordTextIn(rd.Hdoc, true))
				case rd.Op == syntax.WordHdoc && rd.Word != nil:
					input = append(input, wordText(rd.Word))
				case (rd.Op == syntax.RdrOut || rd.Op == syntax.AppOut || rd.Op == syntax.ClbOut || rd.Op == syntax.RdrAll || rd.Op == syntax.AppAll || rd.Op == syntax.RdrInOut) &&
					rd.Word != nil && isSteelgateFile(wordText(rd.Word), false):
					r.selfWrites = append(r.selfWrites, wordText(rd.Word))
				case rd.Op == syntax.RdrIn && rd.Word != nil && strings.Contains(wordText(rd.Word), generated):
					generatedInput = true
					if call, isCall := x.Cmd.(*syntax.CallExpr); isCall && readsCommands(call) {
						r.pipedShells++ // bash < <(...)
					}
				}
			}
			switch cmd := x.Cmd.(type) {
			case *syntax.CallExpr:
				if argv := callArgv(cmd); len(argv) > 0 {
					r.cmds = append(r.cmds, bashCommand{argv: argv, input: input, generatedInput: generatedInput})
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

// braceCount estimates how many words a word's braces make, stopping once past limit. Sequence
// bounds are checked before any arithmetic, so huge numbers cannot overflow into a small count.
func braceCount(w *syntax.Word, limit int) int {
	over := limit + 1
	count := 1
	for _, part := range w.Parts {
		b, isBrace := part.(*syntax.BraceExp)
		if !isBrace {
			continue
		}
		n := 0
		if b.Sequence {
			n = over // unless both bounds are small numbers
			if len(b.Elems) >= 2 {
				from, errFrom := strconv.Atoi(b.Elems[0].Lit())
				to, errTo := strconv.Atoi(b.Elems[1].Lit())
				if errFrom == nil && errTo == nil && from > -limit && from < limit && to > -limit && to < limit {
					if n = to - from; n < 0 {
						n = -n
					}
					n++
				} else if len(b.Elems[0].Lit()) == 1 && len(b.Elems[1].Lit()) == 1 {
					n = 128 // {a..z}: letters
				}
			}
		} else {
			for _, e := range b.Elems {
				if n += braceCount(e, limit); n > limit {
					return over
				}
			}
		}
		if n <= 0 || n > limit || count > limit/n {
			return over
		}
		count *= n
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

// hasFlag reports a flag among a program's options, before any "--": exactly, or for a one-letter
// flag also combined with others (-lc, -ec).
func hasFlag(args []string, flag string) bool {
	letter := len(flag) == 2 && flag[0] == '-'
	for _, a := range args {
		switch {
		case a == "--":
			return false
		case a == flag:
			return true
		case letter && strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && strings.Contains(a[1:], flag[1:]):
			return true
		}
	}
	return false
}

// sudoValues and shellValues are options that take a value, so the value is not a command or script.
var (
	sudoValues = map[string]bool{"-u": true, "-g": true, "-h": true, "-p": true, "-C": true, "-D": true, "-R": true, "-T": true, "-U": true,
		"--user": true, "--group": true, "--host": true, "--prompt": true, "--chdir": true, "--chroot": true, "--role": true, "--type": true, "--other-user": true, "--close-from": true, "--command-timeout": true}
	shellValues = map[string]bool{"-o": true, "+o": true, "-O": true, "+O": true, "--rcfile": true, "--init-file": true}
)

// sshValues are ssh options that take a value, so the value is not the host or the command.
var sshValues = map[string]bool{"-p": true, "-i": true, "-o": true, "-l": true, "-F": true, "-J": true, "-b": true, "-c": true, "-D": true,
	"-E": true, "-e": true, "-L": true, "-m": true, "-O": true, "-Q": true, "-R": true, "-S": true, "-W": true, "-w": true}

// operands are the arguments that are not options or option values, everything after "--" included.
func operands(args []string, values map[string]bool) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return append(out, args[i+1:]...)
		case (strings.HasPrefix(a, "-") || (values["+o"] && strings.HasPrefix(a, "+"))) && len(a) > 1:
			// -u root, and -iu root, -eo pipefail or +eo posix: a group of letters whose last one
			// takes a value
			if values[a] || (len(a) > 2 && shell.GroupTakesNext(a, values)) {
				i++
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

// zshCode finds zsh constructs that run code while expanding a word: glob qualifiers (e:..:) and
// (+func), and the ${(e)...} parameter flag.
var zshCode = regexp.MustCompile(`\((#q)?[^()\s]*(e[^\s)]|\+[A-Za-z_])|\$\{\([^)]*e[^)]*\)`) // zsh takes any delimiter after e

// bashChecks applies the guard's checks to every command bash would run, input included, on top of
// the guard's own reading: wherever the two differ, the stricter verdict wins.
func bashChecks(command, cwd string, depth int) []Verdict {
	r, ok := bashView(command)
	if !ok {
		// bash would stop at a syntax error, but only after running what came before it; that
		// cannot be read reliably, so it is the user's call.
		return []Verdict{{Decision: "ask", Reason: "it cannot be read as a complete bash or zsh command, so not every part of it can be checked"}}
	}
	var verdicts []Verdict
	if r.pipedShells > 0 {
		verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "a shell runs commands it reads from a pipe"})
	}
	for _, target := range r.selfWrites {
		verdicts = append(verdicts, selfVerdict(target))
	}
	for _, w := range r.rawWords {
		if zshCode.MatchString(w) {
			verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "zsh would run code while expanding a word (a glob qualifier or the (e) flag)"})
			break
		}
	}
	for _, in := range r.compoundInput {
		if v := inspect(in, cwd, depth+1); v.Decision != "" {
			verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "input to a { } or ( ) block may be run by a shell inside it: " + v.Reason, FollowsMode: v.FollowsMode})
		}
	}
	for _, cmd := range r.cmds {
		if len(cmd.argv) == 1 && cmd.argv[0] == tooManyWords[0] {
			verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "its braces expand to too many words to check in time"})
			continue
		}
		raw := shell.Unwrap(cmd.argv, isTool)
		if strings.Contains(raw.Program, obscured) || strings.Contains(raw.Program, generated) || isGlob(raw.Program) {
			verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "the name of the program it runs is spelled so it is only known when it runs"})
		}
		c := shell.Unwrap(plainRuntime(cmd.argv), isTool)
		c.Program = programName(c.Program)
		verdicts = append(verdicts, check(c, cwd, command, depth), selfChange(c), selfProtect(c))
		verdicts = append(verdicts, nestedCommand(c.Program, c.Args, cwd, depth)...)
		for _, body := range cmd.input {
			switch {
			case shell.Shells[c.Program] || c.Program == "ssh":
				verdicts = append(verdicts, inspect(body, cwd, depth+1))
			case sqlClients[c.Program]:
				verdicts = append(verdicts, checkSQL(body, command), sqlShellEscape(body))
			default:
				if v := inspectAs(body, cwd, depth+1, false); v.Decision != "" { // text, not necessarily bash
					verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "a line fed to " + c.Program + " would be dangerous if a shell runs it: " + v.Reason, FollowsMode: v.FollowsMode})
				}
			}
		}
		if sqlClients[c.Program] {
			verdicts = append(verdicts, sqlShellEscape(strings.Join(c.Args, "\n")))
			if cmd.generatedInput || strings.Contains(strings.Join(raw.Args, " "), generated) {
				verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "the SQL client reads commands made when it runs"}) // psql -f <(...), psql < <(...)
			}
		}
		for _, w := range c.Wrappers { // also what a wrapper itself runs: sudo script -c, nohup flock F -c, FOO=1 su -c
			if p := programName(w[0]); p != c.Program {
				verdicts = append(verdicts, nestedCommand(p, w[1:], cwd, depth)...)
			}
		}
		if (shell.Shells[c.Program] && !hasFlag(raw.Args, "-c")) || c.Program == "source" || c.Program == "." {
			for _, a := range raw.Args { // bash <(...), bash -o errexit <(...), source <(...)
				if strings.Contains(a, generated) {
					verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "a shell runs a script made when it runs"})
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
		// Two readings, the stricter wins: the arguments in order, and -Command wherever it is (an
		// option this code does not know may take a value, so the first reading can stop too early).
		out := powerShellArgs(args, cwd)
		for i, a := range args {
			if !strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "/") {
				continue
			}
			name := strings.ToLower(strings.TrimLeft(a, "-/"))
			if psParam(name, "encodedcommand", 1) || name == "ec" {
				out = append(out, Verdict{Decision: "ask", Reason: "it runs an encoded PowerShell command that cannot be checked"})
				break
			}
			if (psParam(name, "command", 1) || psParam(name, "commandwithargs", 8) || name == "cwa") && i+1 < len(args) {
				out = append(out, powerShell(strings.Join(args[i+1:], " "), cwd))
				break
			}
		}
		return out
	case "cmd":
		for i, a := range args {
			// /c or /k, possibly after other switches (/q/c) or followed by the command (/c"..." /cdir)
			if m := cmdSwitch.FindStringIndex(a); m != nil {
				text := strings.TrimSpace(a[m[1]:] + " " + strings.Join(args[i+1:], " "))
				// cmd's text uses backslashes as path separators, not escapes
				return []Verdict{inspect(strings.ReplaceAll(text, `\`, "/"), cwd, depth+1)}
			}
		}
	}
	return nil
}

// powerShellArgs reads powershell's or pwsh's arguments in order: known options, then the command.
func powerShellArgs(args []string, cwd string) []Verdict {
	for i := 0; i < len(args); i++ {
		name := strings.ToLower(strings.TrimLeft(args[i], "-/"))
		if !strings.HasPrefix(args[i], "-") && !strings.HasPrefix(args[i], "/") {
			// The first argument that is not an option: Windows PowerShell runs it (and the rest) as
			// a command; pwsh runs it as a script file. Either way, check it as a command.
			return []Verdict{powerShell(strings.Join(args[i:], " "), cwd)}
		}
		switch {
		case psParam(name, "command", 1):
			if i+1 < len(args) {
				return []Verdict{powerShell(strings.Join(args[i+1:], " "), cwd)}
			}
		case psParam(name, "encodedcommand", 1) || name == "ec" || name == "en":
			return []Verdict{{Decision: "ask", Reason: "it runs an encoded PowerShell command that cannot be checked"}}
		case psParam(name, "file", 1):
			return nil // a script file: its text is not here to check
		case psParam(name, "executionpolicy", 2) || name == "ep" || psParam(name, "windowstyle", 1) || psParam(name, "configurationname", 4) ||
			psParam(name, "workingdirectory", 2) || name == "wd" || psParam(name, "outputformat", 2) || name == "of" || psParam(name, "inputformat", 2) ||
			psParam(name, "version", 1) || psParam(name, "psconsolefile", 3) || psParam(name, "settingsfile", 2) || psParam(name, "custompipename", 2):
			i++ // the option's value
		}
	}
	return nil
}

// cmdSwitch finds cmd's /c or /k at the start of an argument, possibly after other switches.
var cmdSwitch = regexp.MustCompile(`(?i)^(/[a-z](:[^/]*)?)*?/[ckr]`) // /r is an old spelling of /c

// psParam reports whether name is an abbreviation of a PowerShell parameter at least min letters long,
// as powershell.exe and pwsh accept them.
func psParam(name, full string, min int) bool {
	return len(name) >= min && strings.HasPrefix(full, name)
}

// sqlShellEscape asks when SQL client input runs a shell command: psql \! and \o or \g to a pipe;
// sqlite .shell and .system (and their abbreviations) and .once or .output to a pipe; mysql \!,
// system and pager; sqlcmd !!; COPY ... TO PROGRAM on the server.
func sqlShellEscape(text string) Verdict {
	if sqlEscape.MatchString(text) {
		return Verdict{Decision: "ask", Reason: "the SQL client is told to run a shell command"}
	}
	return Verdict{}
}

var sqlEscape = regexp.MustCompile(`(?mi)(^|\s|;|['"])(\\+!|\\[og]\s*['"]?\||\.(sh|she|shel|shell|sy|sys|syst|syste|system)\b|\.(once|output|read|import)\s+['"]?\||system\s|pager\s|!!)|\bto\s+program\b`)
