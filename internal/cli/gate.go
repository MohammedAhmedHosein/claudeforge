package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/gate"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
)

const gateUsage = `usage: claudeforge gate <detect|baseline|run|attest|report> [options]

  detect                   the project's own build, type, lint and test commands
  baseline                 record failures that exist before a change
  run                      run them and judge all twelve gates
  attest "gate=STATUS: evidence"
                           record a review that really happened, e.g. "code_review=PASS: code-reviewer agent, no blocking findings"
  report                   the last result, if no source file changed since

Exit codes: 0 production-ready, 1 a gate failed, 2 something is not verified.`

func init() {
	Register(&Command{Name: "gate", Summary: "detect and run the project's quality gates (PASS, FAIL, NOT VERIFIED, NOT APPLICABLE)", Run: runGate})
}

func runGate(io IO, args []string) int {
	flags := flag.NewFlagSet("gate", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	flags.Usage = func() { fmt.Fprintln(io.Stderr, gateUsage) }
	dir := flags.String("dir", ".", "project folder")
	only := flags.String("only", "", "comma-separated: build,types,lint,unit,integration")
	base := flags.String("base", "HEAD", "compare the change with this Git revision")
	timeout := flags.Duration("timeout", 10*time.Minute, "per command")
	asJSON := flags.Bool("json", false, "machine-readable output")
	positional, err := Parse(flags, args)
	if err != nil || len(positional) == 0 {
		flags.Usage()
		return ExitUsage
	}
	root := gate.ProjectRoot(*dir)
	selected := map[string]bool{}
	for _, g := range strings.Split(*only, ",") {
		if g = strings.TrimSpace(g); g != "" {
			if gate.Labels[g] == "" {
				return Fail(io, "unknown gate %q", g)
			}
			selected[g] = true
		}
	}
	home := env.ForgeHome(io.Getenv)
	db, err := store.Open(store.Path(home))
	if err != nil {
		return Fail(io, "%v", err)
	}
	defer db.Close()
	sum := sha256.Sum256([]byte(root))
	o := gate.Options{Root: root, LogDir: filepath.Join(home, "gates", hex.EncodeToString(sum[:8])), Only: selected, Base: *base, Timeout: *timeout}

	switch positional[0] {
	case "detect":
		comps := gate.Detect(root)
		if *asJSON {
			data, _ := json.MarshalIndent(map[string]any{"root": root, "components": comps}, "", "  ")
			fmt.Fprintln(io.Stdout, string(data))
			return ExitOK
		}
		fmt.Fprintf(io.Stdout, "Project: %s\n", root)
		if len(comps) == 0 {
			fmt.Fprintln(io.Stdout, "No build file found.")
		}
		for _, c := range comps {
			blocked := ""
			if c.Blocked != "" {
				blocked = "  (" + c.Blocked + ")"
			}
			fmt.Fprintf(io.Stdout, "[%s] %s%s\n", c.Path, c.Stack, blocked)
			for _, g := range gate.CommandGates {
				if cmd, ok := c.Commands[g]; ok {
					fmt.Fprintf(io.Stdout, "  %-20s %s\n", gate.Labels[g], cmd)
				}
			}
		}
		return ExitOK
	case "baseline":
		_, runs := gate.Execute(o)
		if err := gate.SaveBaseline(db, root, runs); err != nil {
			return Fail(io, "%v", err)
		}
		for _, r := range runs {
			fmt.Fprintf(io.Stdout, "  %-14s %-13s %s\n", gate.Labels[r.Gate], r.Status, r.Command)
		}
		fmt.Fprintln(io.Stdout, "Baseline saved. Later runs separate these failures from new ones.")
		return ExitOK
	case "run":
		fingerprint := gate.Fingerprint(root)
		comps, runs := gate.Execute(o)
		attested := map[string]gate.Attestation{}
		if previous := gate.Last(db, root); previous != nil {
			attested = previous.Attested
		}
		var onlyList []string
		for g := range selected {
			onlyList = append(onlyList, g)
		}
		r := &gate.Result{At: time.Now().UTC(), Fingerprint: fingerprint, Components: comps, Runs: runs, Attested: attested, Base: *base, Only: onlyList}
		r.Gates = gate.Judge(root, comps, runs, selected, *base, attested, gate.Baseline(db, root))
		if err := gate.Save(db, root, r); err != nil {
			return Fail(io, "%v", err)
		}
		return show(io, root, r, *asJSON)
	case "attest", "report":
		r := gate.Last(db, root)
		if r == nil {
			fmt.Fprintln(io.Stdout, "No current result: run `claudeforge gate run` (the code changed since the last run, or it never ran).")
			return ExitUnverified - 1
		}
		if positional[0] == "attest" {
			if len(positional) < 2 {
				return Fail(io, "say what was verified, e.g. \"code_review=PASS: reviewed by the code-reviewer agent, no blocking findings\"")
			}
			pattern := regexp.MustCompile(`(?s)^(\w+)=(PASS|FAIL|NOT VERIFIED|NOT APPLICABLE):\s*(\S.{9,})$`)
			for _, note := range positional[1:] {
				m := pattern.FindStringSubmatch(note)
				if m == nil || !contains(gate.ReviewGates, m[1]) {
					return Fail(io, "expected gate=STATUS: evidence (at least 10 characters), with a gate from: %s", strings.Join(gate.ReviewGates, ", "))
				}
				r.Attested[m[1]] = gate.Attestation{Status: m[2], Evidence: m[3]}
			}
			only := map[string]bool{}
			for _, g := range r.Only {
				only[g] = true
			}
			r.Gates = gate.Judge(root, r.Components, r.Runs, only, r.Base, r.Attested, gate.Baseline(db, root))
			if err := gate.Save(db, root, r); err != nil {
				return Fail(io, "%v", err)
			}
		}
		return show(io, root, r, *asJSON)
	}
	flags.Usage()
	return ExitUsage
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func show(io IO, root string, r *gate.Result, asJSON bool) int {
	code, failed, unknown := gate.Ready(r.Gates)
	if asJSON {
		data, _ := json.MarshalIndent(r, "", "  ")
		fmt.Fprintln(io.Stdout, string(data))
		return code
	}
	fmt.Fprintf(io.Stdout, "Quality gates: %s\n", root)
	var stacks []string
	for _, c := range r.Components {
		if c.Stack != "" {
			stacks = append(stacks, fmt.Sprintf("%s [%s]", c.Stack, c.Path))
		}
	}
	if len(stacks) == 0 {
		stacks = []string{"unknown"}
	}
	fmt.Fprintf(io.Stdout, "Stack: %s\n", strings.Join(stacks, "; "))
	p := term.New(io.Stdout, io.Getenv)
	for _, g := range append(append([]string{}, gate.CommandGates...), gate.ReviewGates...) {
		v := r.Gates[g]
		if !p.Fancy { // Claude reads this form through the Bash tool
			fmt.Fprintf(io.Stdout, "  %-20s %-15s %s\n", gate.Labels[g], v.Status, v.Why)
			continue
		}
		icon, colour := gateLook(v.Status)
		fmt.Fprintf(io.Stdout, "  %s %-20s %s %s\n", p.Glyph(icon), gate.Labels[g], p.Paint(colour, fmt.Sprintf("%-15s", v.Status)), p.Dim(v.Why))
	}
	for _, run := range r.Runs {
		if run.Status == gate.Fail {
			fmt.Fprintf(io.Stdout, "\n%s failed (%s), full log: %s\n", gate.Labels[run.Gate], run.Path, run.Log)
			for _, line := range run.Excerpt {
				fmt.Fprintln(io.Stdout, "  "+line)
			}
		}
	}
	if p.Fancy {
		p.Blank()
		switch code {
		case 1:
			p.Bad("PRODUCTION-READY: NO. Failed: %s", strings.Join(failed, ", "))
		case 2:
			p.Warn("PRODUCTION-READY: NO. Not verified: %s", strings.Join(unknown, ", "))
			p.Note("Reviews clear these: ask Claude to run the reviewer agents, which record results with `claudeforge gate attest`.")
		default:
			p.Celebrate("PRODUCTION-READY: YES")
		}
		return code
	}
	switch code {
	case 1:
		fmt.Fprintf(io.Stdout, "\nPRODUCTION-READY: NO. Failed: %s\n", strings.Join(failed, ", "))
	case 2:
		fmt.Fprintf(io.Stdout, "\nPRODUCTION-READY: NO. Not verified: %s\n", strings.Join(unknown, ", "))
	default:
		fmt.Fprintln(io.Stdout, "\nPRODUCTION-READY: YES")
	}
	return code
}

// gateLook picks the icon and colour for a gate status.
func gateLook(status string) (term.Icon, string) {
	switch status {
	case gate.Pass:
		return term.OK, term.Emerald
	case gate.Fail:
		return term.Fail, term.Red
	case gate.Unknown:
		return term.Warn, term.Amber
	}
	return term.Icon{Emoji: "➖", Plain: "-"}, term.Grey
}
