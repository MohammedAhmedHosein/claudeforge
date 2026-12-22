// Package integrations detects optional tools that save context: RTK, Graphify and language servers.
// Nothing here installs or enables anything; it reports what is present and what it would change.
package integrations

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Status is one integration.
type Status struct {
	Name, State, Advice string // State: "active", "available", "missing", "not needed"
}

// Detect reports on each integration for a project folder.
func Detect(claudeDir, project string) []Status {
	settings, _ := os.ReadFile(filepath.Join(claudeDir, "settings.json"))
	plugins, _ := os.ReadFile(filepath.Join(claudeDir, "plugins", "installed_plugins.json"))
	var out []Status

	rtk := Status{Name: "RTK (command output filter)"}
	switch _, err := exec.LookPath("rtk"); {
	case err != nil:
		rtk.State, rtk.Advice = "missing", "optional; ClaudeForge already shortens long output itself"
	case strings.Contains(string(settings), "rtk hook"):
		rtk.State, rtk.Advice = "active", "RTK rewrites shell commands before they run, so permission rules see the rewritten command; check that your ask and deny rules still match"
	default:
		rtk.State, rtk.Advice = "available", "not enabled; `rtk init -g --agent claude` would add its own PreToolUse hook to settings.json (it rewrites commands, so permission rules then see the rewritten form)"
	}
	out = append(out, rtk)

	graph := Status{Name: "Graphify (code knowledge graph)"}
	_, err := exec.LookPath("graphify")
	_, graphErr := os.Stat(filepath.Join(project, "graphify-out", "graph.json"))
	switch {
	case err != nil:
		graph.State, graph.Advice = "missing", "optional; `claudeforge map` gives a lighter dependency map without it"
	case graphErr == nil:
		graph.State, graph.Advice = "active", "graph found in graphify-out/; `graphify query` answers structure questions without reading files"
	default:
		graph.State, graph.Advice = "available", "no graph for this project yet; `graphify extract . --code-only` builds one locally"
	}
	out = append(out, graph)

	servers := map[string][2]string{ // marker file -> plugin, binary
		"tsconfig.json":  {"typescript-lsp", "typescript-language-server"},
		"package.json":   {"typescript-lsp", "typescript-language-server"},
		"go.mod":         {"gopls-lsp", "gopls"},
		"pyproject.toml": {"pyright-lsp", "pyright-langserver"},
		"Cargo.toml":     {"rust-analyzer-lsp", "rust-analyzer"},
		"pom.xml":        {"jdtls-lsp", "jdtls"},
	}
	seen := map[string]bool{}
	for marker, pair := range servers {
		if _, err := os.Stat(filepath.Join(project, marker)); err != nil || seen[pair[0]] {
			continue
		}
		seen[pair[0]] = true
		s := Status{Name: "Language server " + pair[0]}
		_, binErr := exec.LookPath(pair[1])
		installed := strings.Contains(string(plugins), `"`+pair[0]+"@")
		switch {
		case installed && binErr == nil:
			s.State, s.Advice = "active", "precise go-to-definition and references instead of text search"
		case installed:
			s.State, s.Advice = "available", "the plugin is installed but `"+pair[1]+"` is not on PATH"
		default:
			s.State, s.Advice = "missing", "install the official "+pair[0]+" plugin (`claude plugin install "+pair[0]+"@claude-plugins-official`) and `"+pair[1]+"`"
		}
		out = append(out, s)
	}
	return out
}

// GraphAvailable reports whether the project has a Graphify graph.
func GraphAvailable(project string) bool {
	_, err := os.Stat(filepath.Join(project, "graphify-out", "graph.json"))
	return err == nil
}

// JSON is a helper for machine-readable output.
func JSON(list []Status) string {
	data, _ := json.MarshalIndent(list, "", "  ")
	return string(data)
}
