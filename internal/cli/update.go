package cli

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/steelgate/internal/env"
	"github.com/MohammedAhmedHosein/steelgate/internal/setup"
	"github.com/MohammedAhmedHosein/steelgate/internal/term"
	"github.com/MohammedAhmedHosein/steelgate/internal/update"
	"github.com/MohammedAhmedHosein/steelgate/internal/version"
)

func init() {
	Register(&Command{Name: "update", Summary: "update steelgate to a verified release (keeps the old binary)", Run: runUpdate})
	Register(&Command{Name: "rollback", Summary: "return to the binary kept by the last update", Run: runRollback})
}

func runUpdate(io IO, args []string) int {
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	check := flags.Bool("check", false, "only say whether a newer release exists")
	tag := flags.String("version", "", "install this release tag instead of the latest")
	noSetup := flags.Bool("no-setup", false, "do not refresh the plugin afterwards")
	if _, err := Parse(flags, args); err != nil {
		return ExitUsage
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	p := term.New(io.Stdout, io.Getenv)
	s := update.DefaultSource(io.Getenv)
	target := *tag
	if target == "" {
		p.Step(term.Search, "Checking", "the latest release")
		latest, err := update.Latest(ctx, s)
		if err != nil {
			return Fail(io, "%v", err)
		}
		target = latest
	}
	current := "v" + version.Version
	upToDate := env.AtLeast(current, target) && version.Version != "0.1.0-dev"
	if *check || (*tag == "" && upToDate) {
		if upToDate {
			p.Good("Up to date: %s is the latest release", current)
		} else {
			p.Step(term.Tag, "Available", "%s (installed %s)", target, current)
			p.Hint("steelgate update", "install it")
		}
		return ExitOK
	}
	p.Step(term.Update, "Updating", "%s → %s", current, target)
	self, err := os.Executable()
	if err != nil {
		return Fail(io, "%v", err)
	}
	self, _ = filepath.EvalSymlinks(self)
	dir, err := os.MkdirTemp("", "steelgate-update-")
	if err != nil {
		return Fail(io, "%v", err)
	}
	defer os.RemoveAll(dir)
	binary, signed, err := update.Fetch(ctx, s, target, dir)
	if err != nil {
		return Fail(io, "%v", err)
	}
	p.Step(term.Download, "Downloaded", "%s", target)
	if signed {
		p.Step(term.Lock, "Verified", "SHA-256 checksum and signature")
	} else {
		p.Step(term.Lock, "Verified", "SHA-256 checksum (install cosign to also verify the signature)")
	}
	if err := update.Replace(self, binary); err != nil {
		return Fail(io, "could not replace %s: %v", self, err)
	}
	p.Step(term.Package, "Installed", "%s at %s", target, term.Home(self))
	p.Step(term.Rewind, "Kept", "%s for `steelgate rollback`", current)
	if *noSetup {
		p.Blank()
		p.Celebrate("Updated to %s", target)
		return ExitOK
	}
	p.Blank()
	cmd := exec.Command(self, "install")
	cmd.Stdout, cmd.Stderr = io.Stdout, io.Stderr
	if err := cmd.Run(); err != nil {
		return Fail(io, "the binary was updated, but refreshing the plugin failed: %v (run `steelgate install`)", err)
	}
	return ExitOK
}

func runRollback(io IO, args []string) int {
	self, err := os.Executable()
	if err != nil {
		return Fail(io, "%v", err)
	}
	self, _ = filepath.EvalSymlinks(self)
	acrossRename := len(args) > 0 && args[0] == "--across-rename"
	// Going back past the rename returns to ClaudeForge 0.2.x, which does not know Steelgate's agent
	// names: under Steelgate's plugin its reviewers would lose their read-only rule. So that takes a
	// deliberate flag, and Steelgate's plugin goes with it.
	previous, _ := exec.Command(update.Previous(self), "--version").Output()
	if strings.HasPrefix(strings.TrimSpace(string(previous)), "claudeforge ") && !acrossRename {
		return Fail(io, "the previous version is %s, from before the rename to Steelgate. Going back to it removes Steelgate's plugin, so the guard is off until you install again. "+
			"To fix forward instead, run `steelgate update`. To go back anyway, run `steelgate rollback --across-rename`.", strings.TrimSpace(string(previous)))
	}
	if err := update.Rollback(self); err != nil {
		return Fail(io, "%v", err)
	}
	out, _ := exec.Command(self, "--version").Output()
	p := term.New(io.Stdout, io.Getenv)
	p.Step(term.Rewind, "Rolled back", "to %s", strings.TrimSpace(string(out)))
	if strings.HasPrefix(strings.TrimSpace(string(out)), "claudeforge ") {
		o := setup.Defaults(io.Getenv)
		o.Out = io.Stdout
		if err := o.RemovePlugin(); err != nil {
			p.Step(term.Warn, "Plugin", "could not remove %s (%v): run `claude plugin uninstall %s`", setup.PluginID, err, setup.PluginID)
		}
		p.Step(term.Warn, "Guard", "off until a plugin is installed again; `steelgate update` returns to Steelgate")
	} else {
		p.Hint("steelgate install", "match the plugin to this version")
	}
	return ExitOK
}
