package handlers

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
)

type session struct {
	t       *testing.T
	home    string
	project string
}

func newSession(t *testing.T) *session {
	project, _ := filepath.EvalSymlinks(t.TempDir())
	return &session{t, t.TempDir(), project}
}

func (s *session) hook(event string, fields map[string]any) map[string]any {
	s.t.Helper()
	input := map[string]any{"session_id": "s1", "cwd": s.project}
	for k, v := range fields {
		input[k] = v
	}
	data, _ := json.Marshal(input)
	var out, errOut bytes.Buffer
	if code := hook.Run(event, bytes.NewReader(data), &out, &errOut, s.home, func(string) string { return "" }); code != 0 {
		s.t.Fatalf("%s exit %d: %s", event, code, errOut.String())
	}
	var parsed map[string]any
	json.Unmarshal(out.Bytes(), &parsed)
	return parsed
}

func (s *session) file(name, text string) string {
	path := filepath.Join(s.project, name)
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(text), 0o644)
	return path
}

func (s *session) edit(name, text string) map[string]any {
	path := s.file(name, text)
	return s.hook("post-tool-use", map[string]any{"tool_name": "Write", "tool_input": map[string]any{"file_path": path, "content": text}, "tool_response": map[string]any{"filePath": path}})
}

func (s *session) bash(command string, failed bool) {
	if failed {
		s.hook("post-tool-use-failure", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": command}, "error": "Exit code 1"})
		return
	}
	s.hook("post-tool-use", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": command}, "tool_response": map[string]any{"stdout": "ok", "stderr": "", "interrupted": false, "isImage": false}})
}

func (s *session) stop(message string, active bool) map[string]any {
	return s.hook("stop", map[string]any{"last_assistant_message": message, "stop_hook_active": active, "background_tasks": []any{}})
}

func reason(out map[string]any) string {
	r, _ := out["reason"].(string)
	return r
}

func TestGuardAnswers(t *testing.T) {
	s := newSession(t)
	if d := decision(s.hook("pre-tool-use", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "railway up"}})); d != "ask" {
		t.Fatalf("got %q", d)
	}
	if out := s.hook("pre-tool-use", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "ls"}}); out != nil {
		t.Fatalf("got %v", out)
	}
	if d := decision(s.hook("pre-tool-use", map[string]any{"tool_name": "Write", "tool_input": []any{"odd"}})); d != "ask" {
		t.Fatalf("unreadable input must ask, got %q", d)
	}
	key := "AK" + "IA" + "QWERTYUIOPASDFGH"
	if d := decision(s.hook("pre-tool-use", map[string]any{"tool_name": "Edit", "tool_input": map[string]any{"file_path": "/p/a.ts", "new_string": key}})); d != "deny" {
		t.Fatalf("credential write got %q", d)
	}
}

func TestBrokenFileBlocksFinishingUntilFixed(t *testing.T) {
	s := newSession(t)
	if !strings.Contains(reason(s.edit("a.go", "package x\nfunc f( {\n")), "expected") {
		t.Fatal("Go syntax error not reported")
	}
	if !strings.Contains(reason(s.stop("Done.", false)), "do not parse") {
		t.Fatal("stop not blocked")
	}
	if out := s.hook("subagent-stop", map[string]any{"agent_type": "claudeforge:backend-engineer"}); out["decision"] != "block" {
		t.Fatalf("writer agent not blocked: %v", out)
	}
	if out := s.hook("subagent-stop", map[string]any{"agent_type": "Explore"}); out != nil {
		t.Fatalf("a built-in agent was blocked: %v", out)
	}
	s.edit("a.go", "package x\n\nfunc f() {}\n")
	if out := s.stop("Done.", false); out != nil {
		t.Fatalf("still blocked after the fix: %v", out)
	}
}

func TestJSONAndShellAreChecked(t *testing.T) {
	s := newSession(t)
	if !strings.Contains(reason(s.edit("a.json", "{bad")), "JSON") || s.edit("b.json", `{"a": 1}`) != nil {
		t.Fatal("JSON check wrong")
	}
	if s.edit("c.sh", "if true; then\n")["decision"] != "block" || s.edit("notes.md", "# {bad") != nil {
		t.Fatal("shell or markdown check wrong")
	}
}

func TestUnverifiedCodeGetsOneReminder(t *testing.T) {
	s := newSession(t)
	s.file("package.json", `{"scripts": {"test": "node --test", "lint": "eslint ."}}`)
	s.edit("a.js", "const a = 1\n")
	if !strings.Contains(reason(s.stop("Done.", false)), "npm run test") {
		t.Fatal("no reminder")
	}
	if s.stop("Done.", true) != nil || s.stop("Done.", false) != nil {
		t.Fatal("reminded twice")
	}
}

func TestRunningACheckSatisfiesTheReminderEvenWhenItFails(t *testing.T) {
	for _, failed := range []bool{false, true} {
		s := newSession(t)
		s.file("package.json", `{"scripts": {"test": "node --test"}}`)
		s.edit("a.js", "const a = 1\n")
		s.bash("npm test", failed)
		if out := s.stop("Done.", false); out != nil {
			t.Fatalf("failed=%v: %v", failed, out)
		}
	}
}

func TestDocsNeedNoChecks(t *testing.T) {
	s := newSession(t)
	s.file("package.json", `{"scripts": {"test": "node --test"}}`)
	s.edit("README.md", "hello")
	if out := s.stop("Done.", false); out != nil {
		t.Fatalf("got %v", out)
	}
}

func TestProductionReadyClaimNeedsAGateResult(t *testing.T) {
	s := newSession(t)
	s.file("package.json", `{"scripts": {"test": "node --test"}}`)
	s.edit("a.js", "const a = 1\n")
	s.bash("npm test", false)
	if !strings.Contains(reason(s.stop("All done, this is production-ready.", false)), "does not support that") {
		t.Fatal("claim not challenged")
	}
	if out := s.stop("This is not production-ready yet: no integration tests.", false); out != nil {
		t.Fatalf("a denial was treated as a claim: %v", out)
	}
}

func TestClaims(t *testing.T) {
	for _, text := range []string{"It is production-ready.", "Everything passes and it's ready for production", "Safe to deploy."} {
		if !ClaimsReady(text) {
			t.Errorf("missed %q", text)
		}
	}
	for _, text := range []string{"PRODUCTION-READY: NO. Failed: tests", "It isn't production-ready", "Is it ready to ship?", "Run X before it is ready for production", "I can't call this production-ready"} {
		if ClaimsReady(text) {
			t.Errorf("flagged %q", text)
		}
	}
}

func TestSessionStartFactsAndEndCleanup(t *testing.T) {
	s := newSession(t)
	out := s.hook("session-start", map[string]any{"source": "startup"})
	text := out["hookSpecificOutput"].(map[string]any)["additionalContext"].(string)
	if !strings.Contains(text, "ClaudeForge is installed") || strings.Contains(text, "Project facts") {
		t.Fatalf("unexpected context: %s", text)
	}
	s.file("package.json", `{"scripts": {"test": "node --test"}, "dependencies": {"express": "5"}}`)
	text = s.hook("session-start", map[string]any{"source": "startup"})["hookSpecificOutput"].(map[string]any)["additionalContext"].(string)
	if !strings.Contains(text, "Express") || !strings.Contains(text, "not installed") || !strings.Contains(text, "npm run test") {
		t.Fatalf("facts missing: %s", text)
	}
	s.edit("a.js", "const a = 1\n")
	s.hook("session-end", map[string]any{"reason": "other"})
	if out := s.stop("Done.", false); out != nil {
		t.Fatalf("session state survived the end: %v", out)
	}
}

func TestSessionStartMessages(t *testing.T) {
	run := func(source string, env map[string]string) *hook.Result {
		ctx := &hook.Context{In: &hook.Input{Source: source}, ForgeHome: t.TempDir(), Getenv: func(k string) string { return env[k] }}
		r, err := sessionStart(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := run("startup", nil); r == nil || !strings.Contains(r.SystemMessage, "ClaudeForge") || r.AdditionalContext == "" {
		t.Fatalf("plain claude startup should greet: %+v", r)
	}
	if r := run("startup", map[string]string{"CLAUDEFORGE_LAUNCHED": "1"}); r.SystemMessage != "" {
		t.Fatal("the launcher prints its own banner, so no welcome line")
	}
	if r := run("resume", nil); r != nil {
		t.Fatal("a resumed session already has the workflow")
	}
	if r := run("resume", map[string]string{"CLAUDEFORGE_JUST_INSTALLED": "/h/.claudeforge/bin"}); r == nil || !strings.Contains(r.SystemMessage, "/h/.claudeforge/bin") || r.AdditionalContext != "" {
		t.Fatalf("a first install during a resumed session must still be reported: %+v", r)
	}
}
