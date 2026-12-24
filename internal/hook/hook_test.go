package hook

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func call(t *testing.T, event, input string) (int, map[string]any, string, string) {
	t.Helper()
	home := t.TempDir()
	var out, errOut bytes.Buffer
	code := Run(event, strings.NewReader(input), &out, &errOut, home, func(string) string { return "" })
	var parsed map[string]any
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
			t.Fatalf("output is not JSON: %q", out.String())
		}
	}
	return code, parsed, errOut.String(), home
}

func withHandlers(t *testing.T, event string, hs ...Handler) {
	saved := handlers[event]
	handlers[event] = nil
	for _, h := range hs {
		Register(event, h)
	}
	t.Cleanup(func() { handlers[event] = saved })
}

func TestStrongestDecisionWinsAndReasonsJoin(t *testing.T) {
	withHandlers(t, "pre-tool-use",
		Handler{Name: "a", Run: func(*Context) (*Result, error) { return &Result{Decision: "ask", Reason: "deploy."}, nil }},
		Handler{Name: "b", Run: func(*Context) (*Result, error) { return &Result{Decision: "deny", Reason: "wipes home."}, nil }},
		Handler{Name: "c", Run: func(*Context) (*Result, error) { return nil, nil }})
	code, out, _, _ := call(t, "pre-tool-use", `{"tool_name":"Bash","tool_input":{"command":"x"}}`)
	specific := out["hookSpecificOutput"].(map[string]any)
	if code != 0 || specific["permissionDecision"] != "deny" || specific["permissionDecisionReason"] != "deploy. wipes home." {
		t.Fatalf("got %d %v", code, out)
	}
}

func TestBlockAndContextForStop(t *testing.T) {
	withHandlers(t, "stop",
		Handler{Name: "a", Run: func(*Context) (*Result, error) { return &Result{Decision: "block", Reason: "tests not run"}, nil }})
	_, out, _, _ := call(t, "stop", `{}`)
	if out["decision"] != "block" || out["reason"] != "tests not run" {
		t.Fatalf("got %v", out)
	}
}

func TestHandlerFailuresFailOpenAndAreLogged(t *testing.T) {
	withHandlers(t, "post-tool-use",
		Handler{Name: "boom", Run: func(*Context) (*Result, error) { panic("bug") }},
		Handler{Name: "quiet", Run: func(*Context) (*Result, error) { return nil, errors.New("disk full") }},
		Handler{Name: "ok", Run: func(*Context) (*Result, error) { return &Result{AdditionalContext: "note"}, nil }})
	code, out, stderr, home := call(t, "post-tool-use", `{}`)
	if code != 0 || stderr != "" {
		t.Fatalf("non-critical failures must not surface: %d %q", code, stderr)
	}
	if out["hookSpecificOutput"].(map[string]any)["additionalContext"] != "note" {
		t.Fatalf("working handler's answer was lost: %v", out)
	}
	log, _ := os.ReadFile(filepath.Join(home, "logs", "hook-errors.log"))
	if !strings.Contains(string(log), "panic: bug") || !strings.Contains(string(log), "disk full") {
		t.Fatalf("errors not logged: %s", log)
	}
}

func TestCriticalFailureExitsOneAndBrokenInputIsReported(t *testing.T) {
	withHandlers(t, "pre-tool-use", Handler{Name: "guard", Critical: true, Run: func(*Context) (*Result, error) { return nil, errors.New("policy unreadable") }})
	if code, _, stderr, _ := call(t, "pre-tool-use", `{}`); code != 1 || !strings.Contains(stderr, "policy unreadable") {
		t.Fatalf("got %d %q", code, stderr)
	}
	if code, _, stderr, _ := call(t, "pre-tool-use", `{not json`); code != 1 || !strings.Contains(stderr, "parse input") {
		t.Fatalf("got %d %q", code, stderr)
	}
	if code, _, _, _ := call(t, "no-such-event", `{}`); code != 2 {
		t.Fatal("unknown event accepted")
	}
}

func TestNoAnswerPrintsNothing(t *testing.T) {
	withHandlers(t, "session-end")
	if _, out, _, _ := call(t, "session-end", `{}`); out != nil {
		t.Fatalf("printed %v", out)
	}
}

// The seventh security review: recording runs after the answer is printed, but Claude Code waits for
// the process to end. A locked database must not keep the hook alive past its time limit.
func TestSlowRecordingIsDroppedBeforeTheTimeLimit(t *testing.T) {
	savedObservers, savedUntil := observers, observeUntil
	t.Cleanup(func() { observers, observeUntil = savedObservers, savedUntil })
	observeUntil = 300 * time.Millisecond
	observers = []func(*Context, []*Result){func(*Context, []*Result) { time.Sleep(5 * time.Second) }}
	withHandlers(t, "pre-tool-use", Handler{Name: "deny", Run: func(*Context) (*Result, error) {
		return &Result{Decision: "deny", Reason: "no"}, nil
	}})
	start := time.Now()
	code, out, _, home := call(t, "pre-tool-use", `{"tool_name":"Bash"}`)
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("the hook waited %v for recording", took)
	}
	if code != 0 || out == nil {
		t.Fatalf("the answer must still be printed: %d %v", code, out)
	}
	log, _ := os.ReadFile(filepath.Join(home, "logs", "hook-errors.log"))
	if !strings.Contains(string(log), "recording took too long") {
		t.Fatalf("a skipped recording must be logged: %s", log)
	}
}
