package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/analytics"
	"github.com/MohammedAhmedHosein/claudeforge/internal/catalog"
	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/gate"
	"github.com/MohammedAhmedHosein/claudeforge/internal/history"
	"github.com/MohammedAhmedHosein/claudeforge/internal/setup"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
	"github.com/MohammedAhmedHosein/claudeforge/internal/term"
	"github.com/MohammedAhmedHosein/claudeforge/internal/tui"
	"github.com/MohammedAhmedHosein/claudeforge/internal/version"
)

func init() {
	Register(&Command{Name: "stats", Summary: "token use, cache efficiency, guard decisions and savings from local records", Run: runStats})
	Register(&Command{Name: "ui", Summary: "live dashboard: activity, sessions to resume, guard decisions, gates and skill search", Run: runUI})
}

func report(io IO, days int) (*analytics.Report, error) {
	db, err := store.Open(store.Path(env.ForgeHome(io.Getenv)))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return analytics.Build(db, time.Now().AddDate(0, 0, -days))
}

func runStats(io IO, args []string) int {
	flags := flag.NewFlagSet("stats", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	days := flags.Int("days", 7, "period in days")
	if _, err := Parse(flags, args); err != nil {
		return ExitUsage
	}
	r, err := report(io, *days)
	if err != nil {
		return Fail(io, "%v", err)
	}
	fmt.Fprint(io.Stdout, r.Text())
	return ExitOK
}

func runUI(io IO, args []string) int {
	flags := flag.NewFlagSet("ui", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	days := flags.Int("days", 7, "period the overview covers, in days")
	if _, err := Parse(flags, args); err != nil {
		return ExitUsage
	}
	if info, err := os.Stdout.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 || io.Stdout != os.Stdout {
		return runStats(io, nil) // not a terminal: print the report instead
	}
	d := &dashboard{io: io, days: *days, home: env.ForgeHome(io.Getenv), claudeDir: env.ClaudeDir(io.Getenv)}
	if db, err := store.Open(store.Path(d.home)); err == nil {
		catalog.RefreshNative(db, d.claudeDir, false)
		db.Close()
	}
	if err := tui.Run(d.load(true), d.load); err != nil {
		return Fail(io, "%v", err)
	}
	return ExitOK
}

// clean keeps stored text from driving the terminal (it can come from commands, paths or skills).
func clean(s string) string { return term.Clean(s, 0, false) }

// dashboard reads the dashboard's data from the local database.
type dashboard struct {
	io              IO
	days            int
	home, claudeDir string
}

func (d *dashboard) load(full bool) tui.Data {
	data := tui.Data{Version: "v" + version.Version, Days: d.days, History: history.LoadConfig(d.home).History.Mode}
	if m, err := setup.LoadManifest(d.home); err == nil && m != nil {
		data.Guard = true
	}
	if full {
		data.Health = d.health()
	}
	data.Search, data.Preview, data.Timeline = d.search, d.preview, d.timeline
	data.Resume = d.resume
	data.RunGate = func(project string) *exec.Cmd { return d.self(project, "gate", "run") }
	data.UpdateCatalog = func() *exec.Cmd { return d.self("", "catalog", "update", "--apply") }
	data.Doctor = func() *exec.Cmd { return d.self("", "doctor") }

	db, err := store.Open(store.Path(d.home))
	if err != nil {
		data.Health = append(data.Health, tui.Check{Name: "local database", Status: "fail", Detail: err.Error()})
		return data
	}
	defer db.Close()
	data.Catalog = db.Get("catalog.active")
	if r, err := analytics.Build(db, time.Now().AddDate(0, 0, -d.days)); err == nil {
		data.Totals = tui.Totals{Sessions: r.Sessions, Prompts: r.Prompts, Actions: r.Actions, Denied: r.Denied, Asked: r.Asked, Failed: r.Failed,
			In: r.Input, Out: r.Output, CacheRead: r.CacheRead, CacheWrite: r.CacheWrite, SavedBefore: r.SavedBefore, SavedAfter: r.SavedAfter, Shortened: r.Shortened}
		data.Tools, data.Projects, data.Agents, data.Skills = counts(r.Tools), counts(r.Projects), counts(r.Agents), counts(r.Skills)
	}
	data.Daily = daily(db, 14)
	data.Sessions = sessions(db)
	data.Events = events(db, `outcome IN ('denied', 'asked')`, nil, 300)
	data.Gates = gates(db)
	return data
}

func (d *dashboard) health() []tui.Check {
	var out []tui.Check
	for _, c := range Doctor(env.Detect(d.io.Getenv)) {
		out = append(out, tui.Check{Name: c.Name, Status: c.Status, Detail: c.Detail})
	}
	for _, p := range setup.Verify(setup.Defaults(d.io.Getenv)) {
		out = append(out, tui.Check{Name: "integration", Status: "warn", Detail: p})
	}
	return out
}

func counts(in []analytics.Count) []tui.Count {
	out := make([]tui.Count, len(in))
	for i, c := range in {
		out[i] = tui.Count{Name: c.Name, N: c.N}
	}
	return out
}

func parseTime(s string) time.Time {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// daily counts sessions, tool calls and blocked calls for each of the last n days, oldest first.
func daily(db *store.DB, n int) []tui.Day {
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -(n - 1))
	days := make([]tui.Day, n)
	index := map[string]int{}
	for i := range days {
		days[i].Date = start.AddDate(0, 0, i)
		index[days[i].Date.Format("2006-01-02")] = i
	}
	cutoff := start.UTC().Format(time.RFC3339)
	add := func(query string, apply func(day *tui.Day, a, b int)) {
		rows, err := db.Query(query, cutoff)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var at string
			var a, b int
			if rows.Scan(&at, &a, &b) != nil {
				continue
			}
			if i, ok := index[parseTime(at).Local().Format("2006-01-02")]; ok {
				apply(&days[i], a, b)
			}
		}
	}
	add(`SELECT started_at, 1, 0 FROM sessions WHERE started_at >= ?`, func(day *tui.Day, a, _ int) { day.Sessions += a })
	add(`SELECT at, outcome IN ('ok', 'failed'), outcome = 'denied' FROM actions WHERE at >= ?`, func(day *tui.Day, a, b int) {
		day.Actions += a
		day.Blocked += b
	})
	return days
}

func sessions(db *store.DB) []tui.Session {
	rows, err := db.Query(`SELECT s.id, s.started_at, COALESCE(s.ended_at, ''), COALESCE(s.project, ''), COALESCE(s.cwd, ''), COALESCE(s.model, ''),
		COALESCE(s.input_tokens, 0) + COALESCE(s.cache_read_tokens, 0) + COALESCE(s.cache_write_tokens, 0) + COALESCE(s.output_tokens, 0),
		(SELECT COUNT(*) FROM prompts p WHERE p.session_id = s.id),
		(SELECT COUNT(*) FROM actions a WHERE a.session_id = s.id AND a.outcome IN ('ok', 'failed')),
		(SELECT COUNT(*) FROM actions a WHERE a.session_id = s.id AND a.outcome = 'denied')
		FROM sessions s ORDER BY s.started_at DESC LIMIT 200`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []tui.Session
	for rows.Next() {
		var s tui.Session
		var started, ended string
		if rows.Scan(&s.ID, &started, &ended, &s.Project, &s.Cwd, &s.Model, &s.Tokens, &s.Prompts, &s.Actions, &s.Blocked) != nil {
			continue
		}
		s.ID, s.Project, s.Cwd, s.Model = clean(s.ID), clean(s.Project), clean(s.Cwd), clean(s.Model)
		s.Started, s.Open = parseTime(started), ended == ""
		out = append(out, s)
	}
	return out
}

func events(db *store.DB, where string, args []any, limit int) []tui.Event {
	rows, err := db.Query(`SELECT at, outcome, tool, COALESCE(target, ''), COALESCE(reason, ''), COALESCE(agent_type, ''), session_id
		FROM actions WHERE `+where+fmt.Sprintf(` ORDER BY at DESC LIMIT %d`, limit), args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []tui.Event
	for rows.Next() {
		var e tui.Event
		var at string
		if rows.Scan(&at, &e.Outcome, &e.Tool, &e.Target, &e.Reason, &e.Agent, &e.Session) != nil {
			continue
		}
		e.Tool, e.Target, e.Reason, e.Agent = clean(e.Tool), clean(e.Target), clean(e.Reason), clean(e.Agent)
		e.At = parseTime(at)
		out = append(out, e)
	}
	return out
}

func gates(db *store.DB) []tui.Gate {
	rows, err := db.Query(`SELECT project, at, data FROM gate_results ORDER BY at DESC LIMIT 50`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []tui.Gate
	for rows.Next() {
		var project, at, data string
		if rows.Scan(&project, &at, &data) != nil {
			continue
		}
		var r gate.Result
		if json.Unmarshal([]byte(data), &r) != nil {
			continue
		}
		g := tui.Gate{Project: clean(project), At: parseTime(at)}
		g.Ready, _, _ = gate.Ready(r.Gates)
		for _, name := range append(append([]string{}, gate.CommandGates...), gate.ReviewGates...) {
			v := r.Gates[name]
			g.Verdicts = append(g.Verdicts, tui.Verdict{Label: gate.Labels[name], Status: clean(v.Status), Why: clean(v.Why)})
		}
		out = append(out, g)
	}
	return out
}

func (d *dashboard) timeline(session string) []tui.Event {
	db, err := store.Open(store.Path(d.home))
	if err != nil {
		return nil
	}
	defer db.Close()
	return events(db, `session_id = ?`, []any{session}, 200)
}

// search finds installed skills first, then reviewed catalog skills.
func (d *dashboard) search(query string) []tui.Skill {
	db, err := store.Open(store.Path(d.home))
	if err != nil {
		return nil
	}
	defer db.Close()
	var out []tui.Skill
	seen := map[string]bool{}
	native, _ := catalog.Search(db, "native", query, 8, false)
	for _, h := range native {
		seen[h.ID] = true
		out = append(out, tui.Skill{ID: clean(h.ID), Description: clean(h.Description), Kind: "native"})
	}
	if active := db.Get("catalog.active"); active != "" {
		hits, _ := catalog.Search(db, "catalog:"+active, query, 30, false)
		for _, h := range hits {
			if !seen[h.ID] {
				out = append(out, tui.Skill{ID: clean(h.ID), Description: clean(h.Description), Kind: "library"})
			}
		}
	}
	return out
}

// preview shows the start of a skill's SKILL.md.
func (d *dashboard) preview(s tui.Skill) string {
	var text string
	if s.Kind == "native" {
		if path := catalog.NativeSkillPath(d.claudeDir, s.ID); path != "" {
			data, _ := os.ReadFile(path)
			text = string(data)
		}
	} else if db, err := store.Open(store.Path(d.home)); err == nil {
		text, err = catalog.Open(db, d.home, d.claudeDir).Show(s.ID, false)
		db.Close()
		if err != nil {
			text = err.Error()
		}
	}
	text = term.Clean(text, 0, true) // third-party text must not drive the terminal
	if strings.TrimSpace(text) == "" {
		return s.Description
	}
	lines := strings.Split(text, "\n")
	return strings.Join(lines[:min(len(lines), 60)], "\n")
}

// resume continues a session in Claude Code, in the folder it ran in.
func (d *dashboard) resume(s tui.Session) *exec.Cmd {
	claude, err := exec.LookPath("claude")
	if err != nil {
		return nil
	}
	cmd := exec.Command(claude, "--resume", s.ID)
	for _, dir := range []string{s.Cwd, s.Project} {
		if info, err := os.Stat(dir); dir != "" && err == nil && info.IsDir() {
			cmd.Dir = dir
			break
		}
	}
	cmd.Env = append(os.Environ(), "CLAUDEFORGE_LAUNCHED=1")
	return cmd
}

// self runs a claudeforge command, then waits for enter so its output can be read before the
// dashboard comes back.
func (d *dashboard) self(dir string, args ...string) *exec.Cmd {
	path := self()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		script := "& '" + strings.ReplaceAll(path, "'", "''") + "' " + strings.Join(args, " ") + "; Read-Host 'Press enter to return to the dashboard' | Out-Null"
		cmd = exec.Command("powershell.exe", "-NoProfile", "-Command", script)
	} else {
		cmd = exec.Command("sh", append([]string{"-c", `"$0" "$@"; printf '\n  Press enter to return to the dashboard '; read _`, path}, args...)...)
	}
	if dir != "" {
		cmd.Dir = filepath.Clean(dir)
	}
	cmd.Env = append(os.Environ(), "CLAUDEFORGE_STYLE=fancy")
	return cmd
}
