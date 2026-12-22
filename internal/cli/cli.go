// Package cli dispatches claudeforge subcommands.
package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
	"github.com/MohammedAhmedHosein/claudeforge/internal/version"
)

// IO is everything a command may touch outside its arguments, so tests can replace it.
type IO struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Getenv func(string) string
}

// Command is one subcommand.
type Command struct {
	Name    string
	Summary string
	Run     func(io IO, args []string) int
	Hidden  bool
}

var commands = map[string]*Command{}

// Register adds a subcommand. Called from init functions in this package.
func Register(c *Command) {
	if _, taken := commands[c.Name]; taken {
		panic("cli: duplicate command " + c.Name)
	}
	commands[c.Name] = c
}

// Exit codes shared by all commands.
const (
	ExitOK         = 0
	ExitFailure    = 1
	ExitUsage      = 2
	ExitUnverified = 3
)

// Main runs the command named by args[0] and returns the process exit code.
func Main(args []string, io IO) int {
	if io.Getenv == nil {
		io.Getenv = os.Getenv
	}
	start, ok := commands["start"]
	switch {
	case len(args) == 0 && ok:
		return start.Run(io, nil) // `claudeforge` starts Claude Code with ClaudeForge
	case len(args) > 0 && args[0] == "--" && ok:
		return start.Run(io, args[1:]) // `claudeforge -- "prompt"`
	case len(args) > 0 && strings.HasPrefix(args[0], "-") && !isOwnFlag(args[0]) && ok:
		return start.Run(io, args) // `claudeforge --resume`, `--continue`, `--model opus` ...
	case len(args) == 0:
		usage(io.Stdout)
		return ExitOK
	}
	switch args[0] {
	case "-h", "--help", "help":
		usage(io.Stdout)
		return ExitOK
	case "-v", "--version", "version":
		fmt.Fprintln(io.Stdout, version.String())
		return ExitOK
	}
	c, ok := commands[args[0]]
	if !ok && start != nil {
		if info, err := os.Stat(args[0]); err == nil && info.IsDir() {
			if err := os.Chdir(args[0]); err != nil {
				return Fail(io, "cannot open %s: %v", args[0], err)
			}
			return start.Run(io, args[1:]) // `claudeforge ~/my-project [claude flags]`
		}
	}
	if !ok {
		fmt.Fprintf(io.Stderr, "claudeforge: unknown command %q (to start Claude Code with a prompt: claudeforge -- \"%s\")\n\n", args[0], strings.Join(args, " "))
		usage(io.Stderr)
		return ExitUsage
	}
	return c.Run(io, args[1:])
}

func isOwnFlag(a string) bool {
	switch a {
	case "-h", "--help", "-v", "--version":
		return true
	}
	return false
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "ClaudeForge: an engineering framework for Claude Code.")
	fmt.Fprintln(w, "\nUsage:")
	fmt.Fprintln(w, "  claudeforge                     start Claude Code with ClaudeForge")
	fmt.Fprintln(w, "  claudeforge <folder>            start it in that project folder")
	fmt.Fprintln(w, "  claudeforge --resume [id]       resume a conversation (any claude flag passes through: --continue, --model ...)")
	fmt.Fprintln(w, "  claudeforge -- \"<prompt>\"       start with a prompt")
	fmt.Fprintln(w, "  claudeforge <command> [options]\n\nCommands:")
	names := make([]string, 0, len(commands))
	for name, c := range commands {
		if !c.Hidden {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(w, "  %-12s %s\n", name, commands[name].Summary)
	}
	fmt.Fprintln(w, "\nRun `claudeforge <command> -h` for a command's options.")
}

// Parse parses flags that may appear before, between or after positional arguments,
// and returns the positional ones. A "--" ends the flags: everything after it is positional.
func Parse(flags *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		rest := flags.Args()
		// flag.Parse consumes the "--" itself, so look at the last word it read.
		if read := len(args) - len(rest); read > 0 && args[read-1] == "--" {
			return append(positional, rest...), nil
		}
		if len(rest) == 0 {
			return positional, nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// Fail prints an error in the standard form and returns ExitFailure.
func Fail(io IO, format string, args ...any) int {
	msg := fmt.Sprintf(strings.TrimSuffix(format, "\n"), args...)
	if p := term.New(io.Stderr, io.Getenv); p.Fancy {
		fmt.Fprintf(io.Stderr, "  %s %s\n", p.Glyph(term.Fail), p.Paint(term.Red, "claudeforge: "+msg))
		return ExitFailure
	}
	fmt.Fprintln(io.Stderr, "claudeforge: "+msg)
	return ExitFailure
}
