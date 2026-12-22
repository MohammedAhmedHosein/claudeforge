// Package history keeps a local record of Claude Code sessions: metadata by default (tools,
// outcomes, durations, token counts), full redacted text only after the user opts in.
// Nothing here sends data anywhere.
package history

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/fsutil"
	"github.com/MohammedAhmedHosein/claudeforge/internal/secrets"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

// Modes.
const (
	Off      = "off"
	Metadata = "metadata"
	Full     = "full"
)

// Config is the user's choice, kept in ~/.claudeforge/config.json.
type Config struct {
	History struct {
		Mode          string `json:"mode"`
		RetentionDays int    `json:"retentionDays"`
	} `json:"history"`
	// Online is opt-in: with SkillsSh on, ClaudeForge may send search words to skills.sh when the
	// local catalog has no good match. Off by default; nothing else is ever sent.
	Online struct {
		SkillsSh bool `json:"skillsSh"`
	} `json:"online"`
}

// LoadConfig reads the configuration; defaults are metadata mode and 30 days.
func LoadConfig(forgeHome string) Config {
	var c Config
	data, err := os.ReadFile(filepath.Join(forgeHome, "config.json"))
	if err == nil {
		json.Unmarshal(data, &c)
	}
	if c.History.Mode != Off && c.History.Mode != Full {
		c.History.Mode = Metadata
	}
	if c.History.RetentionDays <= 0 {
		c.History.RetentionDays = 30
	}
	return c
}

// SaveConfig writes the configuration, keeping keys this version does not know.
func SaveConfig(forgeHome string, c Config) error {
	all := map[string]any{}
	if data, err := os.ReadFile(filepath.Join(forgeHome, "config.json")); err == nil {
		json.Unmarshal(data, &all)
	}
	all["history"] = c.History
	all["online"] = c.Online
	data, _ := json.MarshalIndent(all, "", "  ")
	return fsutil.WriteAtomic(filepath.Join(forgeHome, "config.json"), append(data, '\n'), 0o600)
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// Target is a short, redacted description of what a tool call acted on.
func Target(tool string, input json.RawMessage) string {
	var in map[string]any
	json.Unmarshal(input, &in)
	get := func(k string) string { s, _ := in[k].(string); return s }
	var t string
	switch {
	case tool == "Bash" || tool == "PowerShell":
		t = strings.SplitN(get("command"), "\n", 2)[0]
	case get("file_path") != "":
		t = get("file_path")
	case get("notebook_path") != "":
		t = get("notebook_path")
	case tool == "Agent" || tool == "Task":
		t = get("subagent_type")
	case tool == "Skill":
		t = get("skill")
	case tool == "WebFetch":
		if u := get("url"); u != "" {
			t = strings.SplitN(strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://"), "/", 2)[0]
		}
	case tool == "Grep" || tool == "Glob":
		t = get("pattern")
	}
	t = secrets.Redact(t)
	if len(t) > 200 {
		t = t[:200]
	}
	return t
}

// StartSession records a session start.
func StartSession(db *store.DB, id, cwd, project, model, source string) error {
	_, err := db.Exec(`INSERT INTO sessions (id, started_at, cwd, project, model, source) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET model = COALESCE(excluded.model, sessions.model)`, id, now(), cwd, project, nullable(model), source)
	return err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Prompt records a prompt: its length always, its redacted text only in full mode.
func Prompt(db *store.DB, mode, session, text string) error {
	ensure(db, session)
	var stored any
	if mode == Full {
		stored = secrets.Redact(text)
		db.Exec(`INSERT INTO history_text (session_id, at, role, text) VALUES (?, ?, 'user', ?)`, session, now(), stored)
	}
	_, err := db.Exec(`INSERT INTO prompts (session_id, at, chars, text) VALUES (?, ?, ?, ?)`, session, now(), len(text), stored)
	return err
}

func ensure(db *store.DB, session string) {
	db.Exec(`INSERT OR IGNORE INTO sessions (id, started_at) VALUES (?, ?)`, session, now())
}

// Action records one tool call or one guard decision.
func Action(db *store.DB, session, tool, agent, target, outcome, reason string, ms int64) error {
	ensure(db, session)
	if len(reason) > 300 {
		reason = reason[:300]
	}
	_, err := db.Exec(`INSERT INTO actions (session_id, at, tool, agent_type, target, outcome, reason, duration_ms) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		session, now(), tool, nullable(agent), target, outcome, nullable(reason), ms)
	return err
}

// Agent records a subagent starting (end=false) or stopping.
func Agent(db *store.DB, session, id, agentType string, end bool) error {
	ensure(db, session)
	if end {
		_, err := db.Exec(`INSERT INTO agents (session_id, agent_id, agent_type, ended_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (session_id, agent_id) DO UPDATE SET ended_at = excluded.ended_at`, session, id, agentType, now())
		return err
	}
	_, err := db.Exec(`INSERT OR IGNORE INTO agents (session_id, agent_id, agent_type, started_at) VALUES (?, ?, ?, ?)`, session, id, agentType, now())
	return err
}

// Usage is token use read from a transcript.
type Usage struct {
	Messages, Input, Output, CacheRead, CacheWrite int
	Model                                          string
}

// IndexTranscript reads Claude Code's local transcript: token usage always (counted once per
// message), and redacted user and assistant text in full mode.
func IndexTranscript(db *store.DB, mode, session, path string) (Usage, error) {
	var u Usage
	file, err := os.Open(path)
	if err != nil {
		return u, err
	}
	defer file.Close()
	type usage struct {
		Input      int `json:"input_tokens"`
		Output     int `json:"output_tokens"`
		CacheRead  int `json:"cache_read_input_tokens"`
		CacheWrite int `json:"cache_creation_input_tokens"`
	}
	perMessage := map[string]usage{}
	var order []string
	var texts [][3]string
	reader := bufio.NewReaderSize(file, 1<<20)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			var entry struct {
				Type      string `json:"type"`
				Timestamp string `json:"timestamp"`
				Message   struct {
					ID      string          `json:"id"`
					Model   string          `json:"model"`
					Usage   *usage          `json:"usage"`
					Content json.RawMessage `json:"content"`
				} `json:"message"`
			}
			if json.Unmarshal(line, &entry) == nil {
				if entry.Type == "assistant" && entry.Message.ID != "" && entry.Message.Usage != nil {
					if _, seen := perMessage[entry.Message.ID]; !seen {
						order = append(order, entry.Message.ID)
					}
					perMessage[entry.Message.ID] = *entry.Message.Usage
					if entry.Message.Model != "" {
						u.Model = entry.Message.Model
					}
				}
				if mode == Full && (entry.Type == "user" || entry.Type == "assistant") {
					if text := plainText(entry.Message.Content); text != "" {
						texts = append(texts, [3]string{entry.Timestamp, entry.Type, text})
					}
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return u, err
		}
	}
	for _, id := range order {
		m := perMessage[id]
		u.Messages++
		u.Input += m.Input
		u.Output += m.Output
		u.CacheRead += m.CacheRead
		u.CacheWrite += m.CacheWrite
	}
	ensure(db, session)
	if _, err := db.Exec(`UPDATE sessions SET messages = ?, input_tokens = ?, output_tokens = ?, cache_read_tokens = ?, cache_write_tokens = ?, model = COALESCE(model, ?) WHERE id = ?`,
		u.Messages, u.Input, u.Output, u.CacheRead, u.CacheWrite, nullable(u.Model), session); err != nil {
		return u, err
	}
	if mode == Full {
		db.Exec(`DELETE FROM history_text WHERE session_id = ? AND role = 'assistant'`, session)
		for _, t := range texts {
			if t[1] == "assistant" {
				db.Exec(`INSERT INTO history_text (session_id, at, role, text) VALUES (?, ?, ?, ?)`, session, t[0], t[1], secrets.Redact(t[2]))
			}
		}
	}
	return u, nil
}

func plainText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	json.Unmarshal(content, &blocks)
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// EndSession records the end, indexes the transcript and applies retention.
func EndSession(db *store.DB, c Config, session, reason, transcript string) error {
	ensure(db, session)
	db.Exec(`UPDATE sessions SET ended_at = ?, end_reason = ? WHERE id = ?`, now(), reason, session)
	if transcript != "" {
		if _, err := IndexTranscript(db, c.History.Mode, session, transcript); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return Purge(db, time.Now().AddDate(0, 0, -c.History.RetentionDays))
}

// Purge deletes everything recorded before the cutoff.
func Purge(db *store.DB, before time.Time) error {
	cutoff := before.UTC().Format(time.RFC3339)
	var old []string
	rows, err := db.Query(`SELECT id FROM sessions WHERE started_at < ?`, cutoff)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		rows.Scan(&id)
		old = append(old, id)
	}
	rows.Close()
	for _, id := range old {
		if err := DeleteSession(db, id); err != nil {
			return err
		}
	}
	_, err = db.Exec(`DELETE FROM compressions WHERE at < ?`, cutoff)
	return err
}

// DeleteSession removes one session and everything recorded for it.
func DeleteSession(db *store.DB, id string) error {
	for _, table := range []string{"prompts", "actions", "agents", "history_text"} {
		if _, err := db.Exec("DELETE FROM "+table+" WHERE session_id = ?", id); err != nil {
			return err
		}
	}
	_, err := db.Exec(`DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// DeleteAll removes every recorded session.
func DeleteAll(db *store.DB) error {
	for _, table := range []string{"prompts", "actions", "agents", "history_text", "sessions", "compressions"} {
		if _, err := db.Exec("DELETE FROM " + table); err != nil {
			return err
		}
	}
	_, err := db.Exec(`VACUUM`)
	return err
}

// Export writes every recorded row as JSON Lines to w.
func Export(db *store.DB, w io.Writer) (int, error) {
	n := 0
	enc := json.NewEncoder(w)
	for _, table := range []string{"sessions", "prompts", "actions", "agents", "history_text", "compressions"} {
		rows, err := db.Query("SELECT * FROM " + table)
		if err != nil {
			return n, err
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			values := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range values {
				ptrs[i] = &values[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return n, err
			}
			record := map[string]any{"table": table}
			for i, c := range cols {
				if b, ok := values[i].([]byte); ok {
					values[i] = string(b)
				}
				record[c] = values[i]
			}
			if err := enc.Encode(record); err != nil {
				rows.Close()
				return n, err
			}
			n++
		}
		rows.Close()
	}
	return n, nil
}

// Search finds sessions whose stored full text matches words (full mode only).
func Search(db *store.DB, words string) ([][4]string, error) {
	terms := strings.Fields(words)
	for i, t := range terms {
		terms[i] = `"` + strings.ReplaceAll(t, `"`, `""`) + `"`
	}
	if len(terms) == 0 {
		return nil, nil
	}
	rows, err := db.Query(`SELECT session_id, at, role, snippet(history_text, 3, '[', ']', ' … ', 12) FROM history_text WHERE history_text MATCH ? ORDER BY at DESC LIMIT 20`, strings.Join(terms, " "))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][4]string
	for rows.Next() {
		var r [4]string
		rows.Scan(&r[0], &r[1], &r[2], &r[3])
		out = append(out, r)
	}
	return out, rows.Err()
}

// Describe is a one-line summary of the mode for status output.
func Describe(c Config) string {
	switch c.History.Mode {
	case Off:
		return "off: nothing is recorded"
	case Full:
		return fmt.Sprintf("full: metadata plus redacted prompt and reply text, kept %d days", c.History.RetentionDays)
	}
	return fmt.Sprintf("metadata: tools, outcomes, durations and token counts, no text, kept %d days", c.History.RetentionDays)
}
