// Package analytics summarises ClaudeForge's local records: token use, cache efficiency, tools,
// guard decisions, output savings and gate results. Token counts come from Claude Code's
// transcripts; output savings are measured in characters.
package analytics

import (
	"fmt"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

// Count is a name and a number.
type Count struct {
	Name string
	N    int
}

// Report covers a period.
type Report struct {
	Since                                time.Time
	Sessions, Prompts, Actions           int
	Input, Output, CacheRead, CacheWrite int
	Denied, Asked, Failed                int
	SavedBefore, SavedAfter, Shortened   int
	Tools, Agents, Skills, Projects      []Count
	Gates                                []Count
	Decisions                            []string
}

// Build reads the report for everything since the given time.
func Build(db *store.DB, since time.Time) (*Report, error) {
	r := &Report{Since: since}
	cutoff := since.UTC().Format(time.RFC3339)
	scalar := func(query string, dst ...any) {
		db.QueryRow(query, cutoff).Scan(dst...)
	}
	scalar(`SELECT COUNT(*), COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0), COALESCE(SUM(cache_read_tokens),0), COALESCE(SUM(cache_write_tokens),0) FROM sessions WHERE started_at >= ?`,
		&r.Sessions, &r.Input, &r.Output, &r.CacheRead, &r.CacheWrite)
	scalar(`SELECT COUNT(*) FROM prompts WHERE at >= ?`, &r.Prompts)
	scalar(`SELECT COUNT(*), COALESCE(SUM(outcome = 'denied'),0), COALESCE(SUM(outcome = 'asked'),0), COALESCE(SUM(outcome = 'failed'),0) FROM actions WHERE at >= ?`, &r.Actions, &r.Denied, &r.Asked, &r.Failed)
	scalar(`SELECT COUNT(*), COALESCE(SUM(before_chars),0), COALESCE(SUM(after_chars),0) FROM compressions WHERE at >= ?`, &r.Shortened, &r.SavedBefore, &r.SavedAfter)
	var err error
	if r.Tools, err = counts(db, `SELECT tool, COUNT(*) FROM actions WHERE at >= ? AND outcome IN ('ok','failed') GROUP BY tool ORDER BY 2 DESC LIMIT 8`, cutoff); err != nil {
		return nil, err
	}
	r.Agents, _ = counts(db, `SELECT COALESCE(agent_type,'?'), COUNT(*) FROM agents a JOIN sessions s ON s.id = a.session_id WHERE s.started_at >= ? GROUP BY agent_type ORDER BY 2 DESC LIMIT 8`, cutoff)
	r.Skills, _ = counts(db, `SELECT target, COUNT(*) FROM actions WHERE at >= ? AND tool = 'Skill' GROUP BY target ORDER BY 2 DESC LIMIT 8`, cutoff)
	r.Projects, _ = counts(db, `SELECT COALESCE(project, cwd, '?'), COUNT(*) FROM sessions WHERE started_at >= ? GROUP BY 1 ORDER BY 2 DESC LIMIT 6`, cutoff)
	rows, err := db.Query(`SELECT at, outcome, target, COALESCE(reason, '') FROM actions WHERE at >= ? AND outcome IN ('denied','asked') ORDER BY at DESC LIMIT 8`, cutoff)
	if err == nil {
		for rows.Next() {
			var at, outcome, target, reason string
			rows.Scan(&at, &outcome, &target, &reason)
			if len(target) > 60 {
				target = target[:60]
			}
			r.Decisions = append(r.Decisions, fmt.Sprintf("%s %-6s %s", at[:min(16, len(at))], outcome, target))
		}
		rows.Close()
	}
	gates, _ := db.Query(`SELECT project, data FROM gate_results WHERE at >= ?`, cutoff)
	if gates != nil {
		for gates.Next() {
			var project, data string
			gates.Scan(&project, &data)
			status := "ready"
			switch {
			case strings.Contains(data, `"Status":"FAIL"`):
				status = "failing"
			case strings.Contains(data, `"Status":"NOT VERIFIED"`):
				status = "not verified"
			}
			r.Gates = append(r.Gates, Count{project + ": " + status, 1})
		}
		gates.Close()
	}
	return r, nil
}

func counts(db *store.DB, query, cutoff string) ([]Count, error) {
	rows, err := db.Query(query, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Count
	for rows.Next() {
		var c Count
		rows.Scan(&c.Name, &c.N)
		out = append(out, c)
	}
	return out, rows.Err()
}

// CacheHit is the share of input tokens served from the prompt cache.
func (r *Report) CacheHit() float64 {
	total := r.Input + r.CacheRead + r.CacheWrite
	if total == 0 {
		return 0
	}
	return float64(r.CacheRead) / float64(total)
}

// Text renders the report for a terminal.
func (r *Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Since %s: %d sessions, %d prompts, %d tool calls\n", r.Since.Format("2006-01-02"), r.Sessions, r.Prompts, r.Actions)
	fmt.Fprintf(&b, "Tokens (from transcripts): input %d, output %d, cache read %d, cache write %d; cache hit %.0f%%\n",
		r.Input, r.Output, r.CacheRead, r.CacheWrite, 100*r.CacheHit())
	if r.Shortened > 0 {
		fmt.Fprintf(&b, "Shortened outputs: %d, %d -> %d characters (-%.0f%%), about %d tokens kept out of context (estimated at 4 characters per token)\n",
			r.Shortened, r.SavedBefore, r.SavedAfter, 100-100*float64(r.SavedAfter)/float64(max(r.SavedBefore, 1)), (r.SavedBefore-r.SavedAfter)/4)
	} else {
		b.WriteString("Shortened outputs: none yet\n")
	}
	fmt.Fprintf(&b, "Guard: %d denied, %d asked; %d tool calls failed\n", r.Denied, r.Asked, r.Failed)
	section := func(title string, list []Count) {
		if len(list) == 0 {
			return
		}
		parts := make([]string, len(list))
		for i, c := range list {
			parts[i] = fmt.Sprintf("%s %d", c.Name, c.N)
		}
		fmt.Fprintf(&b, "%s: %s\n", title, strings.Join(parts, ", "))
	}
	section("Tools", r.Tools)
	section("Agents", r.Agents)
	section("Skills", r.Skills)
	if len(r.Gates) > 0 {
		names := make([]string, len(r.Gates))
		for i, g := range r.Gates {
			names[i] = g.Name
		}
		fmt.Fprintf(&b, "Quality gates: %s\n", strings.Join(names, "; "))
	}
	if len(r.Decisions) > 0 {
		b.WriteString("Recent guard decisions:\n")
		for _, d := range r.Decisions {
			b.WriteString("  " + d + "\n")
		}
	}
	return b.String()
}
