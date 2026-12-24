// Package hook turns Claude Code hook events into decisions. Each event may have several
// handlers (guard, recorder, ...); their answers are merged with Claude Code's precedence rules.
package hook

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Input is the JSON Claude Code sends on stdin. Fields that only some events carry are optional.
type Input struct {
	SessionID            string          `json:"session_id"`
	TranscriptPath       string          `json:"transcript_path"`
	Cwd                  string          `json:"cwd"`
	HookEventName        string          `json:"hook_event_name"`
	PermissionMode       string          `json:"permission_mode"`
	AgentID              string          `json:"agent_id"`
	AgentType            string          `json:"agent_type"`
	Model                string          `json:"model"`
	ToolName             string          `json:"tool_name"`
	ToolInput            json.RawMessage `json:"tool_input"`
	ToolResponse         json.RawMessage `json:"tool_response"`
	ToolUseID            string          `json:"tool_use_id"`
	DurationMS           int64           `json:"duration_ms"`
	Error                string          `json:"error"`
	Prompt               string          `json:"prompt"`
	Source               string          `json:"source"`
	Reason               string          `json:"reason"`
	StopHookActive       bool            `json:"stop_hook_active"`
	LastAssistantMessage string          `json:"last_assistant_message"`
	AgentTranscriptPath  string          `json:"agent_transcript_path"`
	BackgroundTasks      []any           `json:"background_tasks"`
}

// Command returns tool_input.command for shell tools, or "".
func (in *Input) Command() string {
	var v struct {
		Command any `json:"command"`
	}
	if json.Unmarshal(in.ToolInput, &v) != nil {
		return ""
	}
	s, _ := v.Command.(string)
	return s
}

// Result is one handler's answer.
type Result struct {
	Decision          string // PreToolUse: "deny", "ask", "allow"; others: "block"
	Reason            string
	AdditionalContext string
	UpdatedToolOutput json.RawMessage
	SystemMessage     string
}

// Context is what a handler gets.
type Context struct {
	Event     string
	In        *Input
	ForgeHome string
	Getenv    func(string) string
	Now       func() time.Time
	Started   time.Time
}

// Handler answers one event; return nil when it has nothing to say.
type Handler struct {
	Name     string
	Order    int // lower runs first
	Run      func(*Context) (*Result, error)
	Critical bool // a failure is reported to Claude Code (exit 1) instead of only logged
}

var handlers = map[string][]Handler{}

// Register adds a handler for an event such as "pre-tool-use".
func Register(event string, h Handler) {
	handlers[event] = append(handlers[event], h)
	sort.SliceStable(handlers[event], func(i, j int) bool { return handlers[event][i].Order < handlers[event][j].Order })
}

var observers []func(*Context, []*Result)

// Observe registers a function that sees every event after the handlers ran, with their answers.
// Observers cannot change the answer; the recorder uses this to log decisions.
func Observe(fn func(*Context, []*Result)) { observers = append(observers, fn) }

// observeUntil is how long after the hook starts recording may still run. Claude Code waits for the
// process and gives up at the hook's timeout (10 seconds for tools), so this stays well below it.
var observeUntil = 8 * time.Second

// Events maps CLI event names to Claude Code's names.
var Events = map[string]string{
	"session-start": "SessionStart", "user-prompt-submit": "UserPromptSubmit", "pre-tool-use": "PreToolUse",
	"post-tool-use": "PostToolUse", "post-tool-use-failure": "PostToolUseFailure", "subagent-start": "SubagentStart",
	"subagent-stop": "SubagentStop", "stop": "Stop", "task-completed": "TaskCompleted", "session-end": "SessionEnd",
}

// Run handles one event: reads stdin, runs handlers, prints the merged answer. It returns the exit code.
func Run(event string, stdin io.Reader, stdout, stderr io.Writer, forgeHome string, getenv func(string) string) int {
	name, known := Events[event]
	if !known {
		fmt.Fprintf(stderr, "steelgate hook: unknown event %q\n", event)
		return 2
	}
	ctx := &Context{Event: event, ForgeHome: forgeHome, Getenv: getenv, Now: time.Now, Started: time.Now()}
	data, err := io.ReadAll(io.LimitReader(stdin, 32<<20))
	if err != nil {
		return fail(ctx, stderr, "read input", err)
	}
	ctx.In = &Input{}
	if len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, ctx.In); err != nil {
			return fail(ctx, stderr, "parse input", err)
		}
	}
	var results []*Result
	var failures []string
	for _, h := range handlers[event] {
		r, err := safely(h, ctx)
		if err != nil {
			logError(ctx, h.Name, err)
			if h.Critical {
				failures = append(failures, h.Name+": "+err.Error())
			}
			continue
		}
		if r != nil {
			results = append(results, r)
		}
	}
	out := merge(name, results)
	if out != nil {
		json.NewEncoder(stdout).Encode(out)
	}
	// Observers record what happened. The answer is already printed, but Claude Code waits for the
	// process to end, and gives up after the hook's timeout (10 s for tools); recording must never be
	// what makes it give up, so it gets whatever time is left before 8 s and is dropped after that.
	if left := observeUntil - time.Since(ctx.Started); left > 0 && len(observers) > 0 {
		done := make(chan struct{})
		go func() {
			defer close(done)
			for _, observe := range observers {
				func() {
					defer func() { recover() }()
					observe(ctx, results)
				}()
			}
		}()
		timer := time.NewTimer(left)
		select {
		case <-done:
		case <-timer.C:
			logError(ctx, "observers", fmt.Errorf("recording took too long and was skipped"))
		}
		timer.Stop()
	}
	if len(failures) > 0 {
		fmt.Fprintf(stderr, "steelgate %s: %s\n", event, strings.Join(failures, "; "))
		return 1
	}
	return 0
}

func safely(h Handler, ctx *Context) (r *Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return h.Run(ctx)
}

var rank = map[string]int{"deny": 3, "ask": 2, "allow": 1}

// merge combines results: the strongest decision wins, contexts and reasons are joined, the last output rewrite wins.
func merge(event string, results []*Result) map[string]any {
	if len(results) == 0 {
		return nil
	}
	var decision, systemMessage string
	var reasons, contexts []string
	var updated json.RawMessage
	for _, r := range results {
		if rank[r.Decision] > rank[decision] || (r.Decision == "block" && decision == "") {
			decision = r.Decision
		}
		if r.Reason != "" {
			reasons = append(reasons, r.Reason)
		}
		if r.AdditionalContext != "" {
			contexts = append(contexts, r.AdditionalContext)
		}
		if r.UpdatedToolOutput != nil {
			updated = r.UpdatedToolOutput
		}
		if r.SystemMessage != "" {
			systemMessage = r.SystemMessage
		}
	}
	out := map[string]any{}
	specific := map[string]any{"hookEventName": event}
	switch {
	case event == "PreToolUse" && decision != "":
		specific["permissionDecision"] = decision
		specific["permissionDecisionReason"] = strings.Join(reasons, " ")
	case decision == "block":
		out["decision"] = "block"
		out["reason"] = strings.Join(reasons, "\n")
	}
	if len(contexts) > 0 {
		specific["additionalContext"] = strings.Join(contexts, "\n")
	}
	if updated != nil && (event == "PostToolUse") {
		specific["updatedToolOutput"] = updated
	}
	if len(specific) > 1 {
		out["hookSpecificOutput"] = specific
	}
	if systemMessage != "" {
		out["systemMessage"] = systemMessage
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func fail(ctx *Context, stderr io.Writer, what string, err error) int {
	logError(ctx, what, err)
	fmt.Fprintf(stderr, "steelgate %s: could not %s: %v\n", ctx.Event, what, err)
	return 1
}

// logError appends to ~/.steelgate/logs/hook-errors.log; logging problems are ignored on purpose.
func logError(ctx *Context, where string, err error) {
	dir := filepath.Join(ctx.ForgeHome, "logs")
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	file, openErr := os.OpenFile(filepath.Join(dir, "hook-errors.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if openErr != nil {
		return
	}
	defer file.Close()
	fmt.Fprintf(file, "%s %s %s: %v\n", time.Now().UTC().Format(time.RFC3339), ctx.Event, where, err)
}

// ErrSkip lets a handler say it does not apply without logging anything.
var ErrSkip = errors.New("skip")
