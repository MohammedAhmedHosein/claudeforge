package guard

import (
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/MohammedAhmedHosein/steelgate/internal/shell"
)

// bashCommand is one simple command as bash reads it.
type bashCommand struct {
	argv     []string // assignments first (NAME=value), then the words; parts known only at run time are shell.Runtime
	heredocs []string // bodies of heredocs fed to this command
}

// bashView reads command with a real shell parser, which settles what the guard's own parser can only
// approximate: comments, line continuations, quotes, heredoc delimiters and nested expansions. ok is
// false when bash itself would not accept the command.
func bashView(command string) (cmds []bashCommand, ok bool) {
	// Claude Code runs commands in the user's shell: bash, or zsh on macOS. Read as bash, else as zsh.
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		if file, err = syntax.NewParser(syntax.Variant(syntax.LangZsh)).Parse(strings.NewReader(command), ""); err != nil {
			return nil, false
		}
	}
	syntax.Walk(file, func(node syntax.Node) bool {
		stmt, isStmt := node.(*syntax.Stmt)
		if !isStmt {
			return true
		}
		call, isCall := stmt.Cmd.(*syntax.CallExpr)
		if !isCall {
			return true
		}
		var c bashCommand
		for _, a := range call.Assigns {
			if a.Name == nil {
				continue
			}
			c.argv = append(c.argv, a.Name.Value+"="+wordText(a.Value))
		}
		for _, w := range call.Args {
			c.argv = append(c.argv, wordText(w))
		}
		for _, r := range stmt.Redirs {
			if r.Hdoc != nil {
				c.heredocs = append(c.heredocs, wordTextIn(r.Hdoc, true))
			}
		}
		if len(c.argv) > 0 {
			cmds = append(cmds, c)
		}
		return true
	})
	return cmds, true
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
			b.WriteString(unescape(p.Value, heredoc))
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, inner := range p.Parts {
				if lit, isLit := inner.(*syntax.Lit); isLit {
					b.WriteString(unescape(lit.Value, true))
				} else {
					b.WriteString(shell.Runtime)
				}
			}
		default: // parameters, command and process substitution, arithmetic, globs, braces
			b.WriteString(shell.Runtime)
		}
	}
	return b.String()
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

// bashChecks applies the guard's checks to every command bash would run, heredoc bodies included,
// on top of the guard's own reading: wherever the two differ, the stricter verdict wins.
func bashChecks(command, cwd string, depth int) []Verdict {
	cmds, ok := bashView(command)
	if !ok {
		// bash would stop at a syntax error, but only after running what came before it; that
		// cannot be read reliably, so it is the user's call.
		return []Verdict{{"ask", "it cannot be read as a complete bash or zsh command, so not every part of it can be checked"}}
	}
	var verdicts []Verdict
	for _, cmd := range cmds {
		c := shell.Unwrap(cmd.argv, isTool)
		c.Program = strings.TrimSuffix(strings.ToLower(c.Program), ".exe")
		verdicts = append(verdicts, check(c, cwd, command, depth))
		for _, body := range cmd.heredocs {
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
	}
	return verdicts
}

// sqlShellEscape asks when SQL client input runs a shell command: psql and mysql \!, sqlite .shell
// and .system, mysql system, sqlcmd !!.
func sqlShellEscape(text string) Verdict {
	if sqlEscape.MatchString(text) {
		return Verdict{"ask", "the SQL client is told to run a shell command"}
	}
	return Verdict{}
}

var sqlEscape = regexp.MustCompile(`(?mi)(^|\s|;)(\\!|\.shell\b|\.system\b|system\s|!!)`)
