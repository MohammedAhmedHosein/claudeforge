package cli

import (
	"flag"
	"fmt"
	"path/filepath"

	"github.com/MohammedAhmedHosein/claudeforge/internal/backup"
	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
)

// BackupRoot is where backups live.
func BackupRoot(getenv env.Getenv) string { return filepath.Join(env.ForgeHome(getenv), "backups") }

func init() {
	Register(&Command{Name: "backup", Summary: "create, list or restore configuration backups", Run: runBackup})
}

func runBackup(io IO, args []string) int {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	yes := flags.Bool("yes", false, "restore without asking again")
	flags.Usage = func() {
		fmt.Fprintln(io.Stderr, "usage: claudeforge backup [create|list|restore <name> [--yes]]")
	}
	positional, err := Parse(flags, args)
	if err != nil {
		return ExitUsage
	}
	action := "create"
	if len(positional) > 0 {
		action, positional = positional[0], positional[1:]
	}
	root := BackupRoot(io.Getenv)
	switch action {
	case "create":
		info, err := backup.Create(root, "manual", backup.Defaults(env.ClaudeDir(io.Getenv), env.ForgeHome(io.Getenv)))
		if err != nil {
			return Fail(io, "backup failed: %v", err)
		}
		fmt.Fprintln(io.Stdout, info.Path)
	case "list":
		for _, info := range backup.List(root) {
			fmt.Fprintf(io.Stdout, "%s  %s\n", filepath.Base(info.Path), info.Label)
		}
	case "restore":
		if len(positional) != 1 {
			flags.Usage()
			return ExitUsage
		}
		dir := positional[0]
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		info, err := backup.Open(dir)
		if err != nil {
			return Fail(io, "%v", err)
		}
		for _, e := range info.Entries {
			verb := "replaces"
			if e.Absent {
				verb = "removes (it did not exist then)"
			}
			fmt.Fprintf(io.Stdout, "  %s %s\n", verb, e.Source)
		}
		if !*yes {
			fmt.Fprintln(io.Stdout, "Nothing was changed. Repeat with --yes to restore.")
			return ExitOK
		}
		sources := map[string]string{}
		for _, e := range info.Entries {
			sources[e.Name] = e.Source
		}
		before, err := backup.Create(root, "before-restore", sources)
		if err != nil {
			return Fail(io, "could not save the current state first: %v", err)
		}
		if err := backup.Restore(info); err != nil {
			return Fail(io, "restore failed: %v (the state before it is in %s)", err, before.Path)
		}
		fmt.Fprintf(io.Stdout, "Restored. The state before this restore is in %s\n", before.Path)
	default:
		flags.Usage()
		return ExitUsage
	}
	return ExitOK
}
