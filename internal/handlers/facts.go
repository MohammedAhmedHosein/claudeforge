package handlers

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/gate"
	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
	"github.com/MohammedAhmedHosein/claudeforge/internal/integrations"
)

var protectedBranch = regexp.MustCompile(`^(main|master|trunk|develop|dev|qa|prod(uction)?|live|staging|uat|release([/-].*)?)$`)

func init() {
	SessionFacts = append(SessionFacts, projectFacts)
}

// projectFacts tells Claude the stack and the project's own commands, so it does not search for them.
func projectFacts(ctx *hook.Context) string {
	cwd := ctx.In.Cwd
	home, _ := os.UserHomeDir()
	if cwd == "" || cwd == home || cwd == filepath.Join(home, "Desktop") || cwd == "/" {
		return ""
	}
	root := gate.ProjectRoot(cwd)
	comps := gate.Detect(root)
	if len(comps) == 0 {
		return ""
	}
	lines := []string{"Project facts (detected from build files):"}
	for i, c := range comps {
		if i == 6 {
			break
		}
		var cmds []string
		for _, g := range gate.CommandGates {
			if cmd, ok := c.Commands[g]; ok {
				cmds = append(cmds, g+": `"+cmd+"`")
			}
		}
		line := "- " + c.Path + ": " + c.Stack
		if c.Path == "." {
			line = "- root: " + c.Stack
		}
		if len(cmds) > 0 {
			line += ". " + strings.Join(cmds, "; ")
		}
		if c.Blocked != "" {
			line += ". " + c.Blocked
		}
		lines = append(lines, line)
	}
	if out, err := exec.Command("git", "-C", root, "symbolic-ref", "--short", "-q", "HEAD").Output(); err == nil {
		if branch := strings.TrimSpace(string(out)); protectedBranch.MatchString(branch) {
			lines = append(lines, "- Git branch `"+branch+"` is protected: new work goes on a feature branch.")
		}
	}
	var docs []string
	for _, name := range []string{"CLAUDE.md", "BRAIN.md", "ARCHITECTURE.md", "docs/architecture.md", "CONTRIBUTING.md"} {
		if _, err := os.Stat(filepath.Join(root, name)); err == nil {
			docs = append(docs, name)
		}
	}
	if len(docs) > 0 {
		lines = append(lines, "- Existing documentation: "+strings.Join(docs, ", "))
	}
	if integrations.GraphAvailable(root) {
		lines = append(lines, "- A Graphify graph exists in graphify-out/: `graphify query` answers structure questions without reading files.")
	}
	return strings.Join(lines, "\n")
}
