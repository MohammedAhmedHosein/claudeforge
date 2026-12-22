package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/update"
	"github.com/MohammedAhmedHosein/claudeforge/internal/version"
)

func init() {
	Register(&Command{Name: "update", Summary: "update claudeforge to a verified release (keeps the old binary)", Run: runUpdate})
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
	s := update.DefaultSource(io.Getenv)
	target := *tag
	if target == "" {
		latest, err := update.Latest(ctx, s)
		if err != nil {
			return Fail(io, "%v", err)
		}
		target = latest
	}
	current := "v" + version.Version
	if *check || (*tag == "" && env.AtLeast(current, target) && version.Version != "0.1.0-dev") {
		fmt.Fprintf(io.Stdout, "Installed %s, latest release %s.\n", current, target)
		return ExitOK
	}
	self, err := os.Executable()
	if err != nil {
		return Fail(io, "%v", err)
	}
	self, _ = filepath.EvalSymlinks(self)
	dir, err := os.MkdirTemp("", "claudeforge-update-")
	if err != nil {
		return Fail(io, "%v", err)
	}
	defer os.RemoveAll(dir)
	binary, signed, err := update.Fetch(ctx, s, target, dir)
	if err != nil {
		return Fail(io, "%v", err)
	}
	if signed {
		fmt.Fprintln(io.Stdout, "Checksum and signature verified.")
	} else {
		fmt.Fprintln(io.Stdout, "Checksum verified (install cosign to also verify the signature).")
	}
	if err := update.Replace(self, binary); err != nil {
		return Fail(io, "could not replace %s: %v", self, err)
	}
	fmt.Fprintf(io.Stdout, "Updated %s to %s. The previous binary is kept; `claudeforge rollback` restores it.\n", self, target)
	if *noSetup {
		return ExitOK
	}
	cmd := exec.Command(self, "install")
	cmd.Stdout, cmd.Stderr = io.Stdout, io.Stderr
	if err := cmd.Run(); err != nil {
		return Fail(io, "the binary was updated, but refreshing the plugin failed: %v (run `claudeforge install`)", err)
	}
	return ExitOK
}

func runRollback(io IO, args []string) int {
	self, err := os.Executable()
	if err != nil {
		return Fail(io, "%v", err)
	}
	self, _ = filepath.EvalSymlinks(self)
	if err := update.Rollback(self); err != nil {
		return Fail(io, "%v", err)
	}
	out, _ := exec.Command(self, "--version").Output()
	fmt.Fprintf(io.Stdout, "Rolled back: %s", out)
	fmt.Fprintln(io.Stdout, "Run `claudeforge install` to match the plugin to this version.")
	return ExitOK
}
