package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/compress"
	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/integrations"
	"github.com/MohammedAhmedHosein/claudeforge/internal/repomap"
	"github.com/MohammedAhmedHosein/claudeforge/internal/setup"
)

func init() {
	Register(&Command{Name: "map", Summary: "dependency map of the repository: overview, find, impact, changed", Run: runMap})
	Register(&Command{Name: "integrations", Summary: "show RTK, Graphify and language-server status", Run: runIntegrations})
	Register(&Command{Name: "bench", Summary: "measure token savings: compress (offline) or startup (real claude runs)", Run: runBench})
}

// ProjectRoot is the Git root of dir, else dir.
func ProjectRoot(dir string) string {
	if out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	abs, _ := filepath.Abs(dir)
	return abs
}

func runMap(io IO, args []string) int {
	flags := flag.NewFlagSet("map", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	dir := flags.String("dir", ".", "project folder")
	positional, err := Parse(flags, args)
	if err != nil {
		return ExitUsage
	}
	root := ProjectRoot(*dir)
	started := time.Now()
	m, err := repomap.Build(root, filepath.Join(env.ForgeHome(io.Getenv), "maps"))
	if err != nil {
		return Fail(io, "%v", err)
	}
	if len(m.Files) == 0 {
		fmt.Fprintf(io.Stdout, "No supported source files in %s\n", root)
		return ExitOK
	}
	action := "overview"
	if len(positional) > 0 {
		action, positional = positional[0], positional[1:]
	}
	switch action {
	case "overview":
		lines := 0
		folders := map[string]int{}
		for name, f := range m.Files {
			lines += f.Lines
			parts := strings.Split(name, "/")
			key := "."
			if len(parts) > 2 {
				key = parts[0] + "/" + parts[1]
			} else if len(parts) == 2 {
				key = parts[0]
			}
			folders[key]++
		}
		fmt.Fprintf(io.Stdout, "%s: %d source files, %d lines\nMost depended on:\n", filepath.Base(root), len(m.Files), lines)
		for _, name := range m.MostUsed(12) {
			syms := m.Files[name].Symbols
			if len(syms) > 4 {
				syms = syms[:4]
			}
			fmt.Fprintf(io.Stdout, "  %3d  %s  %s\n", len(m.Users[name]), name, strings.Join(syms, ", "))
		}
		changed := "all (first map)"
		if m.Changed != nil {
			changed = fmt.Sprint(len(m.Changed))
		}
		fmt.Fprintf(io.Stdout, "Folders: %d. Re-read %s files in %d ms.\n", len(folders), changed, time.Since(started).Milliseconds())
	case "find":
		if len(positional) == 0 {
			return Fail(io, "say what to find")
		}
		hits := m.Find(positional)
		if len(hits) == 0 {
			fmt.Fprintln(io.Stdout, "No match.")
		}
		for _, h := range hits {
			fmt.Fprintln(io.Stdout, h)
		}
	case "impact":
		for _, word := range positional {
			target := ""
			for name := range m.Files {
				if name == word || strings.HasSuffix(name, "/"+strings.TrimPrefix(word, "./")) {
					target = name
					break
				}
			}
			if target == "" {
				fmt.Fprintf(io.Stdout, "%s is not in the map\n", word)
				continue
			}
			fmt.Fprintf(io.Stdout, "%s (%d lines; imports %d files)\n", target, m.Files[target].Lines, len(m.Edges[target]))
			var tests []string
			for depth, layer := range m.Impact(target) {
				label := "then by"
				if depth == 0 {
					label = "used directly by"
				}
				shown := layer
				if len(shown) > 12 {
					shown = shown[:12]
				}
				fmt.Fprintf(io.Stdout, "  %s (%d): %s\n", label, len(layer), strings.Join(shown, ", "))
				for _, n := range layer {
					if strings.Contains(n, "test") || strings.Contains(n, "spec") {
						tests = append(tests, n)
					}
				}
			}
			if len(tests) == 0 {
				tests = []string{"none found"}
			}
			fmt.Fprintf(io.Stdout, "  tests that reach it: %s\n", strings.Join(tests, ", "))
		}
	case "changed":
		if m.Changed == nil {
			fmt.Fprintln(io.Stdout, "First map of this project: nothing to compare.")
		} else if len(m.Changed) == 0 {
			fmt.Fprintln(io.Stdout, "Nothing changed since the last map.")
		}
		for _, n := range m.Changed {
			fmt.Fprintln(io.Stdout, n)
		}
	default:
		return Fail(io, "unknown map action %q (overview, find, impact, changed)", action)
	}
	return ExitOK
}

func runIntegrations(io IO, args []string) int {
	dir, _ := os.Getwd()
	for _, s := range integrations.Detect(env.ClaudeDir(io.Getenv), ProjectRoot(dir)) {
		fmt.Fprintf(io.Stdout, "%-36s %-10s %s\n", s.Name, s.State, s.Advice)
	}
	return ExitOK
}

func runBench(io IO, args []string) int {
	flags := flag.NewFlagSet("bench", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	model := flags.String("model", "", "model for startup runs, e.g. opus (needed when the default model needs usage credits)")
	pluginDir := flags.String("plugin-dir", "", "measure an uninstalled plugin folder instead of the installed plugin")
	isolated := flags.Bool("isolated", false, "leave out user settings (other plugins and hooks) so only ClaudeForge differs")
	positional, err := Parse(flags, args)
	if err != nil || len(positional) != 1 {
		fmt.Fprintln(io.Stderr, "usage: claudeforge bench compress | startup [--model opus] [--plugin-dir path]")
		return ExitUsage
	}
	switch positional[0] {
	case "compress":
		before, after := 0, 0
		fmt.Fprintf(io.Stdout, "%-12s %-26s %9s %9s %7s  %s\n", "sample", "command", "before", "after", "saved", "important lines kept")
		for _, m := range compress.Measure() {
			before, after = before+m.Before, after+m.After
			fmt.Fprintf(io.Stdout, "%-12s %-26s %9d %9d %6.0f%%  %v\n", m.File, m.Command, m.Before, m.After, 100-100*float64(m.After)/float64(m.Before), m.KeptAll)
		}
		fmt.Fprintf(io.Stdout, "%-39s %9d %9d %6.0f%%\nCharacters, measured on the fixed corpus in internal/compress/testdata. Real savings depend on your commands; see `claudeforge stats`.\n",
			"total", before, after, 100-100*float64(after)/float64(before))
	case "startup":
		with := []string{}
		without := []string{"--settings", `{"enabledPlugins":{"` + setup.PluginID + `":false}}`}
		if *pluginDir != "" {
			with, without = []string{"--plugin-dir", *pluginDir}, nil
		}
		if *isolated {
			with, without = append(with, "--setting-sources", "project,local"), append(without, "--setting-sources", "project,local")
		}
		runs := [][2]any{{"with ClaudeForge", with}, {"without ClaudeForge", without}, {"no customizations", []string{"--safe-mode"}}}
		fmt.Fprintln(io.Stdout, "Start-up context in tokens, from real `claude -p` runs (each costs a small request):")
		for _, r := range runs {
			tokens, err := startupTokens(*model, r[1].([]string))
			if err != nil {
				fmt.Fprintf(io.Stdout, "  %-20s could not measure: %v\n", r[0], err)
				continue
			}
			fmt.Fprintf(io.Stdout, "  %-20s %d\n", r[0], tokens)
		}
	default:
		return Fail(io, "unknown benchmark %q", positional[0])
	}
	return ExitOK
}

func startupTokens(model string, extra []string) (int, error) {
	args := []string{"-p", "Reply with the single word: ok", "--output-format", "json", "--no-session-persistence", "--max-turns", "1", "--strict-mcp-config"}
	if model != "" {
		args = append(args, "--model", model)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", append(args, extra...)...)
	cmd.Dir = os.TempDir()
	out, err := cmd.Output()
	var result struct {
		IsError bool   `json:"is_error"`
		Result  string `json:"result"`
		Usage   struct {
			Input         int `json:"input_tokens"`
			CacheCreation int `json:"cache_creation_input_tokens"`
			CacheRead     int `json:"cache_read_input_tokens"`
		} `json:"usage"`
	}
	if jsonErr := json.Unmarshal(out, &result); jsonErr != nil {
		if err != nil {
			return 0, err
		}
		return 0, jsonErr
	}
	total := result.Usage.Input + result.Usage.CacheCreation + result.Usage.CacheRead
	if result.IsError || total == 0 {
		return 0, fmt.Errorf("%.160s", result.Result)
	}
	return total, nil
}
