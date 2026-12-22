package cli

import (
	"flag"
	"fmt"
	"os"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
	"github.com/MohammedAhmedHosein/claudeforge/internal/setup"

	_ "github.com/MohammedAhmedHosein/claudeforge/internal/handlers" // registers hook handlers
)

func init() {
	Register(&Command{Name: "install", Summary: "install or update the plugin and merge settings (backs up first)", Run: runInstall})
	Register(&Command{Name: "uninstall", Summary: "remove everything ClaudeForge added (backs up first)", Run: runUninstall})
	Register(&Command{Name: "status", Summary: "show whether the integration is healthy", Run: runStatus})
	Register(&Command{Name: "hook", Summary: "handle a Claude Code hook event (used by the plugin)", Hidden: true, Run: func(io IO, args []string) int {
		if len(args) != 1 {
			fmt.Fprintln(io.Stderr, "usage: claudeforge hook <event>")
			return ExitUsage
		}
		return hook.Run(args[0], io.Stdin, io.Stdout, io.Stderr, env.ForgeHome(io.Getenv), io.Getenv)
	}})
}

func runInstall(io IO, args []string) int {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	source := flags.String("source", io.Getenv("CLAUDEFORGE_MARKETPLACE"), "marketplace source: GitHub owner/repo, git URL or local folder (default "+setup.DefaultSource+")")
	budget := flags.Float64("listing-budget", 0, "set skillListingBudgetFraction, e.g. 0.005 (0 leaves it alone)")
	if _, err := Parse(flags, args); err != nil {
		return ExitUsage
	}
	report := env.Detect(io.Getenv)
	if report.ClaudePath == "" || !env.AtLeast(report.ClaudeVersion, env.MinClaude) {
		return Fail(io, "Claude Code %s or newer is required (found %q); run `claudeforge doctor`", env.MinClaude, report.ClaudeVersion)
	}
	o := setup.Defaults(io.Getenv)
	o.Source, o.ListingBudget, o.Out, o.Claude = *source, *budget, io.Stdout, report.ClaudePath
	if _, err := setup.Install(o); err != nil {
		return Fail(io, "install stopped: %v", err)
	}
	problems := setup.Verify(o)
	for _, p := range problems {
		fmt.Fprintln(io.Stdout, "! "+p)
	}
	if len(problems) == 0 {
		fmt.Fprintln(io.Stdout, "ClaudeForge is installed. New Claude Code sessions use it; `claudeforge doctor` checks it any time.")
	}
	return ExitOK
}

func runUninstall(io IO, args []string) int {
	flags := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	purge := flags.Bool("purge", false, "also delete history, catalog and saved outputs (backups are kept)")
	yes := flags.Bool("yes", false, "do it without asking again")
	if _, err := Parse(flags, args); err != nil {
		return ExitUsage
	}
	if !*yes {
		fmt.Fprintln(io.Stdout, "This removes the ClaudeForge plugin and marketplace and the permission rules it added, after a backup.")
		if *purge {
			fmt.Fprintln(io.Stdout, "It also deletes ClaudeForge's local data (history, catalog, saved outputs).")
		}
		fmt.Fprintln(io.Stdout, "Nothing was changed. Repeat with --yes to do it.")
		return ExitOK
	}
	o := setup.Defaults(io.Getenv)
	o.Out = io.Stdout
	if err := setup.Uninstall(o, *purge); err != nil {
		return Fail(io, "uninstall stopped: %v", err)
	}
	fmt.Fprintf(io.Stdout, "Uninstalled. The binary itself is still at %s; delete it to finish.\n", self())
	return ExitOK
}

func runStatus(io IO, args []string) int {
	o := setup.Defaults(io.Getenv)
	problems := setup.Verify(o)
	if len(problems) == 0 {
		fmt.Fprintln(io.Stdout, "ClaudeForge integration: healthy")
		return ExitOK
	}
	for _, p := range problems {
		fmt.Fprintln(io.Stdout, "! "+p)
	}
	return ExitFailure
}

func self() string {
	path, err := os.Executable()
	if err != nil {
		return "claudeforge"
	}
	return path
}
