package handlers

import (
	"encoding/json"
	"fmt"

	"github.com/MohammedAhmedHosein/claudeforge/internal/guard"
	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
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
		return &hook.Result{Decision: "deny", Reason: "Blocked by the ClaudeForge guard: " + v.Reason + "."}, nil
	case "ask":
		return &hook.Result{Decision: "ask", Reason: "ClaudeForge safety check: " + v.Reason + ". Approve only if you want this now."}, nil
	}
	return nil, nil
}
