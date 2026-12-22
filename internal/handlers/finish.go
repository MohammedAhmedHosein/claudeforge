package handlers

import (
	"database/sql"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/gate"
	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
	"github.com/MohammedAhmedHosein/claudeforge/internal/readonly"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

var (
	claim  = regexp.MustCompile(`(?i)\b(production[- ]ready|ready (for|to (go|ship|deploy)( to)?) prod(uction)?|ready to (ship|deploy|release)|safe to deploy)\b`)
	negate = regexp.MustCompile(`(?i)\b(not|isn.t|aren.t|never|no|cannot|can.t|before|until|unless|once|if|whether)\b[^.\n]{0,60}$|\?\s*$|NO\.\s*$`)
	after  = regexp.MustCompile(`(?i)^[^.\n]{0,12}(\?|:\s*\W{0,3}NO\b|\W{0,4}(no|not)\b)`)
)

func init() {
	for _, event := range []string{"stop", "subagent-stop", "task-completed"} {
		hook.Register(event, hook.Handler{Name: "finish", Order: 50, Run: finish})
	}
	hook.Register("session-end", hook.Handler{Name: "session-cleanup", Order: 90, Run: sessionEnd})
}

// ClaimsReady reports whether text says the work is production-ready (and not that it is not).
func ClaimsReady(text string) bool {
	for _, loc := range claim.FindAllStringIndex(text, -1) {
		start := strings.LastIndexByte(text[:loc[0]], '\n') + 1
		end := min(len(text), loc[1]+40)
		if !negate.MatchString(text[start:loc[0]]) && !after.MatchString(text[loc[1]:end]) {
			return true
		}
	}
	return false
}

func finish(ctx *hook.Context) (*hook.Result, error) {
	in := ctx.In
	if in.StopHookActive || len(in.BackgroundTasks) > 0 {
		return nil, nil // one push per turn at most, and never while background work runs
	}
	if ctx.Event == "subagent-stop" && (readonly.IsReviewer(in.AgentType) || !strings.HasPrefix(in.AgentType, "claudeforge:")) {
		return nil, nil
	}
	db, err := store.Open(store.Path(ctx.ForgeHome))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT path, edited_at, COALESCE(syntax_error, '') FROM session_files WHERE session_id = ?`, in.SessionID)
	if err != nil {
		return nil, err
	}
	type edit struct {
		path string
		at   float64
	}
	var edits []edit
	var broken []string
	for rows.Next() {
		var e edit
		var problem string
		rows.Scan(&e.path, &e.at, &problem)
		if _, err := os.Stat(e.path); err != nil {
			continue
		}
		edits = append(edits, e)
		if problem != "" {
			broken = append(broken, "- "+e.path+": "+problem)
		}
	}
	rows.Close()
	if len(broken) > 0 {
		if len(broken) > 5 {
			broken = broken[:5]
		}
		return &hook.Result{Decision: "block", Reason: "These files do not parse. Fix them before finishing:\n" + strings.Join(broken, "\n")}, nil
	}
	if ctx.Event != "stop" || len(edits) == 0 {
		return nil, nil
	}
	latest := edits[0]
	for _, e := range edits {
		if e.at > latest.at {
			latest = e
		}
	}
	root := gate.ProjectRoot(latest.path)
	if ClaimsReady(in.LastAssistantMessage) {
		open := []string{"no gate result for the current code"}
		if r := gate.Last(db, root); r != nil {
			_, failed, unknown := gate.Ready(r.Gates)
			open = append(failed, unknown...)
		}
		if len(open) > 0 {
			if len(open) > 8 {
				open = open[:8]
			}
			return &hook.Result{Decision: "block", Reason: fmt.Sprintf("The last message calls this production-ready, but the quality gate does not support that (%s). Run `claudeforge gate run`, record real reviews with `claudeforge gate attest`, or correct the message to list what is not verified.", strings.Join(open, ", "))}, nil
		}
	}
	var checked sql.NullFloat64
	db.QueryRow(`SELECT MAX(at) FROM session_checks WHERE session_id = ?`, in.SessionID).Scan(&checked)
	var reminded float64
	var flag string
	if db.QueryRow(`SELECT value FROM session_flags WHERE session_id = ? AND key = 'reminded'`, in.SessionID).Scan(&flag) == nil {
		fmt.Sscan(flag, &reminded)
	}
	if latest.at <= checked.Float64 || latest.at <= reminded {
		return nil, nil
	}
	var commands []string
	for _, c := range gate.Detect(root) {
		for _, g := range gate.CommandGates {
			if cmd, ok := c.Commands[g]; ok {
				if c.Path != "." {
					cmd += " (in " + c.Path + ")"
				}
				commands = append(commands, cmd)
			}
		}
	}
	if len(commands) == 0 {
		return nil, nil
	}
	if len(commands) > 5 {
		commands = commands[:5]
	}
	db.Exec(`INSERT INTO session_flags (session_id, key, value) VALUES (?, 'reminded', ?) ON CONFLICT (session_id, key) DO UPDATE SET value = excluded.value`,
		in.SessionID, fmt.Sprint(float64(time.Now().UnixNano())/1e9))
	return &hook.Result{Decision: "block", Reason: fmt.Sprintf("Code changed after the last build, lint or test run. This project has: %s. Run the ones that cover the change (or `claudeforge gate run`), or tell the user plainly what was not verified and why.", strings.Join(commands, "; "))}, nil
}

func sessionEnd(ctx *hook.Context) (*hook.Result, error) {
	db, err := store.Open(store.Path(ctx.ForgeHome))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	for _, table := range []string{"session_files", "session_checks", "session_flags"} {
		db.Exec("DELETE FROM "+table+" WHERE session_id = ?", ctx.In.SessionID)
	}
	return nil, nil
}
