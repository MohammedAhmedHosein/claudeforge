package cli

import (
	"flag"
	"fmt"
	"os"

	"github.com/MohammedAhmedHosein/steelgate/internal/env"
	"github.com/MohammedAhmedHosein/steelgate/internal/hook"
	"github.com/MohammedAhmedHosein/steelgate/internal/setup"
	"github.com/MohammedAhmedHosein/steelgate/internal/term"

	_ "github.com/MohammedAhmedHosein/steelgate/internal/handlers" // registers hook handlers
)

func init() {
	Register(&Command{Name: "install", Summary: "install or update the plugin and merge settings (backs up first)", Run: runInstall})
	Register(&Command{Name: "uninstall", Summary: "remove everything Steelgate added (backs up first)", Run: runUninstall})
	Register(&Command{Name: "status", Summary: "show whether the integration is healthy", Run: runStatus})
	Register(&Command{Name: "hook", Summary: "handle a Claude Code hook event (used by the plugin)", Hidden: true, Run: func(io IO, args []string) int {
		if len(args) != 1 {
			fmt.Fprintln(io.Stderr, "usage: steelgate hook <event>")
			return ExitUsage
		}
		return hook.Run(args[0], io.Stdin, io.Stdout, io.Stderr, env.ForgeHome(io.Getenv), io.Getenv)
	}})
}

func runInstall(io IO, args []string) int {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	source := flags.String("source", io.Getenv("STEELGATE_MARKETPLACE"), "marketplace source: GitHub owner/repo, git URL or local folder (default "+setup.DefaultSource+")")
	budget := flags.Float64("listing-budget", 0, "set skillListingBudgetFraction, e.g. 0.005 (0 leaves it alone)")
	choiceFlags(flags)
	if _, err := Parse(flags, args); err != nil {
		return ExitUsage
	}
	o := setup.Defaults(io.Getenv)
	explicit := choicesFromFlags(flags, func() setup.Choices { return setup.CurrentChoices(o) })
	p := term.New(io.Stdout, io.Getenv)
	report := env.Detect(io.Getenv)
	if report.ClaudePath == "" || !env.AtLeast(report.ClaudeVersion, env.MinClaude) {
		return Fail(io, "Claude Code %s or newer is required (found %q); run `steelgate doctor`", env.MinClaude, report.ClaudeVersion)
	}
	p.Title(term.Plugin, "Connecting Steelgate to Claude Code %s", report.ClaudeVersion)
	o.Source, o.ListingBudget, o.Out, o.Claude, o.ClaudeVersion, o.Choices = *source, *budget, io.Stdout, report.ClaudePath, report.ClaudeVersion, explicit
	if _, err := setup.Install(o); err != nil {
		return Fail(io, "install stopped: %v", err)
	}
	o.ForgeHome = env.ForgeHome(io.Getenv) // the install may have moved ClaudeForge's folder
	problems := setup.Verify(o)
	if len(problems) == 0 {
		p.Step(term.Doctor, "Health", "all checks passed")
	}
	for _, problem := range problems {
		p.Warn("%s", problem)
	}
	p.Blank()
	p.Celebrate("Steelgate is ready!")
	p.Blank()
	nextSteps(p)
	return ExitOK
}

// nextSteps lists the commands a new user wants first.
func nextSteps(p *term.Printer) {
	p.Hint("steelgate", "start Claude Code with Steelgate here")
	p.Hint("steelgate ~/my-project", "open a project")
	p.Hint("steelgate --resume", "continue a conversation")
	p.Hint("steelgate ui", "dashboard: sessions, guard, gates, catalog")
	p.Hint("steelgate doctor", "check everything")
	p.Hint("steelgate setup", "change what Steelgate adds")
	p.Blank()
}

// choiceFlags defines the flags that turn optional parts on or off.
func choiceFlags(flags *flag.FlagSet) {
	flags.Bool("rules", true, "merge Steelgate's permission rules (--rules=false to leave them out)")
	flags.Bool("statusline", true, "add the Steelgate status line to Claude Code")
	flags.Bool("spinner", true, "add Steelgate spinner words and tips")
	flags.Bool("no-statusline", false, "same as --statusline=false")
	flags.Bool("no-spinner", false, "same as --spinner=false")
}

// choicesFromFlags returns nil when no choice flag was given, so the last install's choices are
// kept (this is what `update` relies on); otherwise current choices changed only by those flags.
func choicesFromFlags(flags *flag.FlagSet, current func() setup.Choices) *setup.Choices {
	var explicit *setup.Choices
	on := func(name string) bool { return flags.Lookup(name).Value.String() == "true" }
	flags.Visit(func(f *flag.Flag) {
		if explicit == nil {
			c := current()
			explicit = &c
		}
		switch f.Name {
		case "rules":
			explicit.Rules = on("rules")
		case "statusline":
			explicit.StatusLine = on("statusline")
		case "spinner":
			explicit.Spinner = on("spinner")
		case "no-statusline":
			explicit.StatusLine = !on("no-statusline")
		case "no-spinner":
			explicit.Spinner = !on("no-spinner")
		}
	})
	return explicit
}

func runUninstall(io IO, args []string) int {
	flags := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	purge := flags.Bool("purge", false, "also delete history, catalog and saved outputs (backups are kept)")
	yes := flags.Bool("yes", false, "do it without asking again")
	if _, err := Parse(flags, args); err != nil {
		return ExitUsage
	}
	p := term.New(io.Stdout, io.Getenv)
	if !*yes {
		p.Title(term.Broom, "Uninstall Steelgate")
		p.Note("After a backup, this removes:")
		p.Note("  • the steelgate plugin and its marketplace")
		p.Note("  • the permission rules, status line and spinner words Steelgate added to your settings")
		if *purge {
			p.Note("  • Steelgate's local data: history, catalog and saved outputs")
		}
		p.Warn("Nothing was changed. Repeat with --yes to do it.")
		p.Hint("steelgate uninstall --yes", "uninstall now")
		return ExitOK
	}
	p.Title(term.Broom, "Removing Steelgate from Claude Code")
	o := setup.Defaults(io.Getenv)
	o.Out = io.Stdout
	if err := setup.Uninstall(o, *purge); err != nil {
		return Fail(io, "uninstall stopped: %v", err)
	}
	p.Blank()
	p.Title(term.Wave, "Steelgate is uninstalled. Its changes to your Claude Code settings are undone.")
	p.Hint("rm "+self(), "remove the program too")
	p.Blank()
	return ExitOK
}

func runStatus(io IO, args []string) int {
	p := term.New(io.Stdout, io.Getenv)
	o := setup.Defaults(io.Getenv)
	problems := setup.Verify(o)
	if len(problems) == 0 {
		p.Good("Steelgate integration: healthy")
		return ExitOK
	}
	for _, problem := range problems {
		p.Warn("%s", problem)
	}
	return ExitFailure
}

func self() string {
	path, err := os.Executable()
	if err != nil {
		return "steelgate"
	}
	return path
}
