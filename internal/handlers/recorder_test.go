package handlers

import (
	"path/filepath"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/history"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

func TestRecorderLogsSessionActionsAndGuardDecisions(t *testing.T) {
	s := newSession(t)
	s.hook("session-start", map[string]any{"source": "startup", "model": "claude-opus-5-5"})
	s.hook("user-prompt-submit", map[string]any{"prompt": "deploy the api"})
	s.hook("pre-tool-use", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "railway up"}})
	s.hook("pre-tool-use", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "ls"}})
	s.hook("post-tool-use", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "ls"}, "tool_response": map[string]any{"stdout": "a"}, "duration_ms": 12})
	s.hook("subagent-start", map[string]any{"agent_id": "a1", "agent_type": "claudeforge:code-reviewer"})
	s.hook("subagent-stop", map[string]any{"agent_id": "a1", "agent_type": "claudeforge:code-reviewer"})
	db, err := store.Open(filepath.Join(s.home, "forge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var sessions, prompts, asked, ok, agents int
	db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE model = 'claude-opus-5-5'`).Scan(&sessions)
	db.QueryRow(`SELECT COUNT(*) FROM prompts WHERE text IS NULL AND chars = 14`).Scan(&prompts)
	db.QueryRow(`SELECT COUNT(*) FROM actions WHERE outcome = 'asked' AND target = 'railway up'`).Scan(&asked)
	db.QueryRow(`SELECT COUNT(*) FROM actions WHERE outcome = 'ok' AND duration_ms = 12`).Scan(&ok)
	db.QueryRow(`SELECT COUNT(*) FROM agents WHERE ended_at IS NOT NULL`).Scan(&agents)
	if sessions != 1 || prompts != 1 || asked != 1 || ok != 1 || agents != 1 {
		t.Fatalf("sessions %d prompts %d asked %d ok %d agents %d", sessions, prompts, asked, ok, agents)
	}
	history.SaveConfig(s.home, history.Config{History: struct {
		Mode          string `json:"mode"`
		RetentionDays int    `json:"retentionDays"`
	}{Mode: history.Off, RetentionDays: 30}})
	s.hook("user-prompt-submit", map[string]any{"prompt": "another"})
	db.QueryRow(`SELECT COUNT(*) FROM prompts`).Scan(&prompts)
	if prompts != 1 {
		t.Fatal("recorded while history was off")
	}
}
