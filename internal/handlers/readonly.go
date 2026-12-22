package handlers

import (
	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
	"github.com/MohammedAhmedHosein/claudeforge/internal/readonly"
)

func init() {
	hook.Register("pre-tool-use", hook.Handler{Name: "reviewer-read-only", Order: 5, Run: reviewerReadOnly})
}

// reviewerReadOnly keeps the reviewer agents read-only. Plugin agents ignore `hooks` frontmatter,
// so this plugin-wide hook enforces it, keyed on the agent_type Claude Code reports.
func reviewerReadOnly(ctx *hook.Context) (*hook.Result, error) {
	if !readonly.IsReviewer(ctx.In.AgentType) {
		return nil, nil
	}
	deny := func(what string) *hook.Result {
		return &hook.Result{Decision: "deny", Reason: "The " + ctx.In.AgentType + " agent is read-only: " + what + " is not allowed. Report the change instead of making it."}
	}
	switch ctx.In.ToolName {
	case "Write", "Edit", "NotebookEdit":
		return deny("editing files"), nil
	case "Bash", "PowerShell":
		if why := readonly.Check(ctx.In.Command()); why != "" {
			return deny(why), nil
		}
	}
	return nil, nil
}
