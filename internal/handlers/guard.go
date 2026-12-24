package handlers

import (
	"encoding/json"
	"fmt"

	"github.com/MohammedAhmedHosein/steelgate/internal/guard"
	"github.com/MohammedAhmedHosein/steelgate/internal/hook"
)

func init() {
	hook.Register("pre-tool-use", hook.Handler{Name: "guard", Order: 10, Run: runGuard})
}

// runGuard applies the safety policy. A policy failure asks the user instead of letting the call through.
func runGuard(ctx *hook.Context) (result *hook.Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			result, err = &hook.Result{Decision: "ask", Reason: fmt.Sprintf("Safety check: the guard could not read this call (%v). Approve only if you want it now.", p)}, nil
		}
	}()
	var v guard.Verdict
	switch ctx.In.ToolName {
	case "ExitPlanMode":
		// Nothing to check. The plugin's hook names this tool so that Claude Code keeps classic plan
		// mode: in Shift+Tab, and for /plan, which would otherwise open a sidebar instead.
		return nil, nil
	case "Bash":
		v = guard.Command(ctx.In.Command(), ctx.In.Cwd)
	case "PowerShell":
		v = guard.PowerShell(ctx.In.Command(), ctx.In.Cwd)
	case "Write", "Edit", "NotebookEdit":
		var in struct {
			FilePath     string `json:"file_path"`
			NotebookPath string `json:"notebook_path"`
			Content      string `json:"content"`
			NewString    string `json:"new_string"`
			NewSource    string `json:"new_source"`
		}
		if err := json.Unmarshal(ctx.In.ToolInput, &in); err != nil {
			return &hook.Result{Decision: "ask", Reason: "Safety check: the guard could not read this call. Approve only if you want it now."}, nil
		}
		path := in.FilePath
		if path == "" {
			path = in.NotebookPath
		}
		v = guard.Write(path, in.Content+"\n"+in.NewString+"\n"+in.NewSource)
	default:
		return nil, nil
	}
	switch v.Decision {
	case "deny":
		return &hook.Result{Decision: "deny", Reason: "Blocked by the Steelgate guard: " + v.Reason + "."}, nil
	case "ask":
		if v.FollowsMode && !asksIn(ctx.In.PermissionMode, ctx.In.ToolName) {
			return nil, nil // the mode chosen in Claude Code decides
		}
		return &hook.Result{Decision: "ask", Reason: "Steelgate safety check: " + v.Reason + ". Approve only if you want this now."}, nil
	}
	return nil, nil
}

// asksIn reports whether an ask about ordinary risk (a deploy, a migration, destructive SQL or Git)
// is made in the permission mode chosen in Claude Code (Shift+Tab). Blocks, the short never-list,
// stand in every mode, and so do asks the guard does not mark as following the mode: switching
// Steelgate itself off, changing its files or Claude Code's settings, and commands it could not check.
//   - auto and bypass: Steelgate does not ask about ordinary risk; Claude Code's mode decides;
//   - accept edits: no such asks about file edits (commands are still asked about);
//   - manual (default) and plan: asks as always.
func asksIn(mode, tool string) bool {
	switch mode {
	case "auto", "bypassPermissions":
		return false
	case "acceptEdits":
		return tool != "Write" && tool != "Edit" && tool != "NotebookEdit"
	}
	return true
}
