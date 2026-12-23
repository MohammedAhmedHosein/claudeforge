package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/MohammedAhmedHosein/steelgate/internal/env"
	"github.com/MohammedAhmedHosein/steelgate/internal/history"
	"github.com/MohammedAhmedHosein/steelgate/internal/setup"
	"github.com/MohammedAhmedHosein/steelgate/internal/store"
	"github.com/MohammedAhmedHosein/steelgate/internal/term"
	"github.com/MohammedAhmedHosein/steelgate/internal/tui"
	"github.com/MohammedAhmedHosein/steelgate/internal/version"
)

func init() {
	Register(&Command{Name: "setup", Summary: "guided setup: choose what Steelgate adds, then watch it install", Run: runSetup})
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
		return runInstall(stdio, args) // scripts and CI: the same flags as install
	}
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	flags.SetOutput(stdio.Stderr)
	source := flags.String("source", stdio.Getenv("STEELGATE_MARKETPLACE"), "marketplace source: GitHub owner/repo, git URL or local folder (default "+setup.DefaultSource+")")
	if _, err := Parse(flags, args); err != nil {
		return ExitUsage
	}
	report := env.Detect(stdio.Getenv)
	if report.ClaudePath == "" || !env.AtLeast(report.ClaudeVersion, env.MinClaude) {
		return Fail(stdio, "Claude Code %s or newer is required (found %q); install it from https://code.claude.com, then run `steelgate setup` again", env.MinClaude, report.ClaudeVersion)
	}
	home := env.ForgeHome(stdio.Getenv)
	o := setup.Defaults(stdio.Getenv)
	manifest, _ := setup.LoadManifest(home)
	current := setup.CurrentChoices(o)
	active := ""
	if db, err := store.Open(store.Path(home)); err == nil {
		active = db.Get("catalog.active")
		db.Close()
	}
	// The screen opens on what is set up now, so pressing enter changes nothing unexpected.
	cfg := history.LoadConfig(home)
	initial := tui.Choices{Rules: current.Rules, StatusLine: current.StatusLine, Spinner: current.Spinner,
		Catalog: active == "", OnlineSkills: cfg.Online.SkillsSh, History: cfg.History.Mode}
	info := tui.SetupInfo{Version: "v" + version.Version, Claude: report.ClaudeVersion, CatalogTag: "latest release",
		CatalogActive: active, AlreadyInstalled: manifest != nil, Initial: &initial}
	final, err := tui.RunSetup(info, func(c tui.Choices, w io.Writer) error {
		return applyChoices(stdio, report, *source, c, w)
	})
	if err != nil {
		return Fail(stdio, "%v", err)
	}
	p := term.New(stdio.Stdout, stdio.Getenv)
	switch {
	case final.Cancelled && !final.Started():
		p.Note("Setup cancelled; nothing was changed. Run `steelgate setup` any time.")
		return ExitOK
	case final.Cancelled:
		p.Note("Setup was stopped part-way. Your settings were backed up first (`steelgate backup list`); run `steelgate setup` to finish.")
		return ExitFailure
	case final.Err() != nil:
		return ExitFailure
	}
	return ExitOK
}

// applyChoices installs what the user picked and reports each step as a "Label: detail" line.
func applyChoices(stdio IO, report env.Report, source string, c tui.Choices, w io.Writer) error {
	o := setup.Defaults(stdio.Getenv)
	o.Out, o.Claude, o.ClaudeVersion, o.Source = w, report.ClaudePath, report.ClaudeVersion, source
	o.Choices = &setup.Choices{Rules: c.Rules, StatusLine: c.StatusLine, Spinner: c.Spinner}
	if _, err := setup.Install(o); err != nil {
		return err
	}
	home := env.ForgeHome(stdio.Getenv)
	cfg := history.LoadConfig(home)
	if cfg.History.Mode != c.History || cfg.Online.SkillsSh != c.OnlineSkills {
		cfg.History.Mode, cfg.Online.SkillsSh = c.History, c.OnlineSkills
		if err := history.SaveConfig(home, cfg); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "History: %s, kept on this computer\n", history.Describe(cfg))
	if c.OnlineSkills {
		fmt.Fprintln(w, "Online skills: on; skills.sh is searched only when nothing local fits, with a few search words")
	} else {
		fmt.Fprintln(w, "Online skills: off; nothing is sent anywhere")
	}
	if c.Catalog {
		fmt.Fprintln(w, "Catalog: downloading the latest agentic-awesome-skills release and reviewing every skill (about a minute)")
		if err := stream(w, exec.Command(self(), "catalog", "update", "--apply")); err != nil {
			fmt.Fprintf(w, "warning: the catalog could not be set up (%v); run `steelgate catalog update --apply` later\n", err)
		}
	}
	o.ForgeHome = env.ForgeHome(stdio.Getenv) // the install may have moved ClaudeForge's folder
	for _, problem := range setup.Verify(o) {
		fmt.Fprintln(w, "warning: "+problem)
	}
	return nil
}

// stream runs cmd and copies its output to w line by line.
func stream(w io.Writer, cmd *exec.Cmd) error {
	cmd.Env = append(os.Environ(), "STEELGATE_STYLE=plain")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)
	for scanner.Scan() {
		fmt.Fprintln(w, scanner.Text())
	}
	io.Copy(io.Discard, out) // an over-long line must not leave the child blocked
	return cmd.Wait()
}
