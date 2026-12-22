package handlers

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
)

func runHook(t *testing.T, event string, input map[string]any) map[string]any {
	t.Helper()
	data, _ := json.Marshal(input)
	var out, errOut bytes.Buffer
	if code := hook.Run(event, bytes.NewReader(data), &out, &errOut, t.TempDir(), func(string) string { return "" }); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if out.Len() == 0 {
		return nil
	}
	var parsed map[string]any
	json.Unmarshal(out.Bytes(), &parsed)
	return parsed
}

func decision(out map[string]any) string {
	if out == nil {
		return ""
	}
	specific, _ := out["hookSpecificOutput"].(map[string]any)
	d, _ := specific["permissionDecision"].(string)
	return d
}

func TestReviewerAgentsCannotWrite(t *testing.T) {
	cases := []struct {
		agent, tool, command, want string
	}{
		{"claudeforge:code-reviewer", "Bash", "git diff HEAD", ""},
		{"claudeforge:code-reviewer", "Bash", "touch /tmp/x; rm -rf src", "deny"},
		{"claudeforge:security-reviewer", "Edit", "", "deny"},
		{"claudeforge:backend-engineer", "Bash", "touch src/new.ts", ""},
		{"", "Write", "", ""},
	}
	for _, c := range cases {
		input := map[string]any{"hook_event_name": "PreToolUse", "agent_type": c.agent, "tool_name": c.tool, "tool_input": map[string]any{"command": c.command, "file_path": "/p/a.ts"}}
		if got := decision(runHook(t, "pre-tool-use", input)); got != c.want && !(c.want == "" && got != "deny") {
			t.Errorf("%s %s %q: got %q, want %q", c.agent, c.tool, c.command, got, c.want)
		}
	}
	out := runHook(t, "pre-tool-use", map[string]any{"agent_type": "claudeforge:architect", "tool_name": "Bash", "tool_input": map[string]any{"command": "npm install left-pad"}})
	if reason := out["hookSpecificOutput"].(map[string]any)["permissionDecisionReason"].(string); !strings.Contains(reason, "read-only") {
		t.Fatalf("reason: %q", reason)
	}
}
