package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/history"
	"github.com/MohammedAhmedHosein/claudeforge/internal/setup"
	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
	"github.com/MohammedAhmedHosein/claudeforge/internal/tui"
	"github.com/MohammedAhmedHosein/claudeforge/internal/version"
)

func init() {
	Register(&Command{Name: "setup", Summary: "guided setup: choose what ClaudeForge adds, then watch it install", Run: runSetup})
}

func interactive() bool {
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		if info, err := f.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
			return false
		}
	}
	return true
}

// runSetup shows the setup wizard in a terminal and falls back to `install` elsewhere.
func runSetup(stdio IO, args []string) int {
	if !interactive() || stdio.Stdout != os.Stdout {
		return runInstall(stdio, args)
	}
	report := env.Detect(stdio.Getenv)
	if report.ClaudePath == "" || !env.AtLeast(report.ClaudeVersion, env.MinClaude) {
		return Fail(stdio, "Claude Code %s or newer is required (found %q); install it from https://code.claude.com, then run `claudeforge setup` again", env.MinClaude, report.ClaudeVersion)
	}
	home := env.ForgeHome(stdio.Getenv)
	manifest, _ := setup.LoadManifest(home)
	info := tui.SetupInfo{Version: "v" + version.Version, Claude: report.ClaudeVersion, CatalogTag: "latest release", AlreadyInstalled: manifest != nil}
	final, err := tui.RunSetup(info, func(c tui.Choices, w io.Writer) error {
		return applyChoices(stdio, report.ClaudePath, c, w)
	})
	if err != nil {
		return Fail(stdio, "%v", err)
	}
	if final.Cancelled {
		term.New(stdio.Stdout, stdio.Getenv).Note("Setup cancelled; nothing was changed. Run `claudeforge setup` any time.")
	}
	return ExitOK
}

// applyChoices installs what the user picked and reports each step as a "Label: detail" line.
func applyChoices(stdio IO, claude string, c tui.Choices, w io.Writer) error {
	o := setup.Defaults(stdio.Getenv)
	o.Out, o.Claude = w, claude
	o.NoRules, o.NoStatusLine, o.NoSpinner = !c.Rules, !c.StatusLine, !c.Spinner
	if _, err := setup.Install(o); err != nil {
		return err
	}
	home := env.ForgeHome(stdio.Getenv)
	cfg := history.LoadConfig(home)
	cfg.History.Mode = c.History
	if err := history.SaveConfig(home, cfg); err != nil {
		return err
	}
	fmt.Fprintf(w, "History: %s, kept on this computer\n", history.Describe(cfg))
	if c.Catalog {
		fmt.Fprintln(w, "Catalog: downloading the latest agentic-awesome-skills release and reviewing every skill (about a minute)")
		cmd := exec.Command(self(), "catalog", "update", "--apply")
		cmd.Env = append(os.Environ(), "CLAUDEFORGE_STYLE=plain")
		out, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		cmd.Stderr = cmd.Stdout
		if err := cmd.Start(); err != nil {
			return err
		}
		scanner := bufio.NewScanner(out)
		for scanner.Scan() {
			fmt.Fprintln(w, scanner.Text())
		}
		if err := cmd.Wait(); err != nil {
			fmt.Fprintf(w, "warning: the catalog could not be set up (%v); run `claudeforge catalog update --apply` later\n", err)
		}
	}
	for _, problem := range setup.Verify(o) {
		fmt.Fprintln(w, "warning: "+problem)
	}
	return nil
}
