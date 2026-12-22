package plugin_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/catalog"
	"github.com/MohammedAhmedHosein/claudeforge/internal/readonly"
)

// Fields plugin agents support; others are ignored by Claude Code (hooks, mcpServers, permissionMode).
var supported = map[string]bool{"name": true, "description": true, "model": true, "effort": true, "maxTurns": true, "tools": true,
	"disallowedTools": true, "skills": true, "memory": true, "background": true, "isolation": true, "color": true}

func TestAgentDefinitions(t *testing.T) {
	files, _ := filepath.Glob("agents/*.md")
	if len(files) != 10 {
		t.Fatalf("want 10 agents, found %d", len(files))
	}
	for _, file := range files {
		data, _ := os.ReadFile(file)
		meta := catalog.Frontmatter(string(data))
		name := strings.TrimSuffix(filepath.Base(file), ".md")
		if meta["name"] != name || len(meta["description"]) < 40 {
			t.Errorf("%s: bad name or description: %v", file, meta)
		}
		for key := range meta {
			if !supported[key] {
				t.Errorf("%s: %q is ignored for plugin agents", file, key)
			}
		}
		if readonly.IsReviewer(name) {
			for _, tool := range []string{"Write", "Edit", "NotebookEdit", "Agent"} {
				if strings.Contains(meta["tools"], tool) {
					t.Errorf("%s: read-only agent lists %s", file, tool)
				}
			}
			if meta["tools"] == "" {
				t.Errorf("%s: read-only agent must list its tools", file)
			}
		} else if meta["disallowedTools"] != "Agent" {
			t.Errorf("%s: writer agents must not start further agents", file)
		}
	}
}
