package handlers

import (
	"github.com/MohammedAhmedHosein/claudeforge/internal/gate"
	"github.com/MohammedAhmedHosein/claudeforge/internal/history"
	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

func init() {
	hook.Observe(record)
}

// record writes the local history after each event. It never changes an answer and its errors are ignored.
func record(ctx *hook.Context, results []*hook.Result) {
	c := history.LoadConfig(ctx.ForgeHome)
	if c.History.Mode == history.Off || ctx.In.SessionID == "" {
		return
	}
	in := ctx.In
	switch ctx.Event {
	case "session-start", "user-prompt-submit", "pre-tool-use", "post-tool-use", "post-tool-use-failure", "subagent-start", "subagent-stop", "session-end":
	default:
		return
	}
	if ctx.Event == "pre-tool-use" && strongest(results) == "" {
		return // allowed calls are recorded once, after they run
	}
	db, err := store.Open(store.Path(ctx.ForgeHome))
	if err != nil {
		return
	}
	defer db.Close()
	switch ctx.Event {
	case "session-start":
		project := ""
		if in.Cwd != "" {
			project = gate.ProjectRoot(in.Cwd)
		}
		history.StartSession(db, in.SessionID, in.Cwd, project, in.Model, in.Source)
	case "user-prompt-submit":
		history.Prompt(db, c.History.Mode, in.SessionID, in.Prompt)
	case "pre-tool-use":
		decision, reason := strongest(results), ""
		for _, r := range results {
			if r.Decision == decision {
				reason = r.Reason
			}
		}
		outcome := map[string]string{"deny": "denied", "ask": "asked"}[decision]
		history.Action(db, in.SessionID, in.ToolName, in.AgentType, history.Target(in.ToolName, in.ToolInput), outcome, reason, 0)
	case "post-tool-use", "post-tool-use-failure":
		outcome, reason := "ok", ""
		if ctx.Event == "post-tool-use-failure" {
			outcome = "failed"
			if len(in.Error) > 0 {
				reason = firstLine(in.Error)
			}
		}
		history.Action(db, in.SessionID, in.ToolName, in.AgentType, history.Target(in.ToolName, in.ToolInput), outcome, reason, in.DurationMS)
	case "subagent-start", "subagent-stop":
		history.Agent(db, in.SessionID, in.AgentID, in.AgentType, ctx.Event == "subagent-stop")
	case "session-end":
		history.EndSession(db, c, in.SessionID, in.Reason, in.TranscriptPath)
	}
}

func strongest(results []*hook.Result) string {
	best := ""
	for _, r := range results {
		if r.Decision == "deny" || (r.Decision == "ask" && best != "deny") {
			best = r.Decision
		}
	}
	return best
}

func firstLine(s string) string {
	for i, ch := range s {
		if ch == '\n' {
			return s[:i]
		}
	}
	return s
}
