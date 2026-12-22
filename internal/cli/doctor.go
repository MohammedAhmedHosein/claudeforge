package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
)

// Check is one line of the doctor report.
type Check struct {
	Name, Status, Detail string // Status: ok, warn, fail
}

// Doctor runs every health check; other packages add theirs through DoctorChecks.
func Doctor(r env.Report) []Check {
	checks := []Check{{"platform", "ok", r.OS + "/" + r.Arch}}
	switch {
	case r.ClaudePath == "":
		checks = append(checks, Check{"claude code", "fail", "`claude` is not on PATH; install Claude Code first"})
	case !env.AtLeast(r.ClaudeVersion, env.MinClaude):
		checks = append(checks, Check{"claude code", "fail", fmt.Sprintf("version %q is older than %s", r.ClaudeVersion, env.MinClaude)})
	default:
		checks = append(checks, Check{"claude code", "ok", r.ClaudeVersion + " at " + r.ClaudePath})
	}
	checks = append(checks, writable("claude config", r.ClaudeDir), writable("claudeforge home", r.ForgeHome))
	if r.SelfPath == "" {
		checks = append(checks, Check{"claudeforge on PATH", "warn", "add its folder to PATH to use `claudeforge` and the status line in a terminal; the plugin's launcher also looks in ~/.local/bin and ~/.claudeforge/bin"})
	} else {
		checks = append(checks, Check{"claudeforge on PATH", "ok", r.SelfPath})
	}
	for _, extra := range DoctorChecks {
		checks = append(checks, extra(r)...)
	}
	return checks
}

// DoctorChecks lets later packages contribute checks without import cycles.
var DoctorChecks []func(env.Report) []Check

func writable(name, dir string) Check {
	probe := dir
	for {
		if info, err := os.Stat(probe); err == nil {
			if !info.IsDir() {
				return Check{name, "fail", probe + " is not a folder"}
			}
			file, err := os.CreateTemp(probe, ".claudeforge-probe-*")
			if err != nil {
				return Check{name, "fail", probe + " is not writable"}
			}
			file.Close()
			os.Remove(file.Name())
			return Check{name, "ok", dir}
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return Check{name, "fail", "no existing parent folder for " + dir}
		}
		probe = parent
	}
}

func init() {
	Register(&Command{Name: "doctor", Summary: "check the installation and the environment", Run: func(io IO, args []string) int {
		flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
		flags.SetOutput(io.Stderr)
		if flags.Parse(args) != nil {
			return ExitUsage
		}
		report := env.Detect(io.Getenv)
		p := term.New(io.Stdout, io.Getenv)
		p.Title(term.Doctor, "ClaudeForge doctor")
		failed, warned := false, false
		for _, c := range Doctor(report) {
			icon, colour := term.OK, term.Emerald
			switch c.Status {
			case "warn":
				icon, colour, warned = term.Warn, term.Amber, true
			case "fail":
				icon, colour, failed = term.Fail, term.Red, true
			}
			if p.Fancy {
				fmt.Fprintf(io.Stdout, "  %s %s %s\n", p.Glyph(icon), p.Paint(colour, fmt.Sprintf("%-22s", c.Name)), c.Detail)
			} else {
				mark := map[string]string{"ok": "ok", "warn": "!", "fail": "x"}[c.Status]
				fmt.Fprintf(io.Stdout, "%-2s %-22s %s\n", mark, c.Name, c.Detail)
			}
		}
		tools := make([]string, 0, len(report.Tools))
		for name := range report.Tools {
			tools = append(tools, name)
		}
		sort.Strings(tools)
		p.Step(term.Tools, "Tools found", "%s", strings.Join(tools, ", "))
		p.Blank()
		switch {
		case failed:
			p.Bad("Something needs fixing: see the lines marked above")
			return ExitFailure
		case warned:
			p.Warn("Working, with warnings above")
		default:
			p.Good("Everything looks good")
		}
		return ExitOK
	}})
}
