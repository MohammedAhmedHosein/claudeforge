package tui

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func sample() Data {
	now := time.Now()
	var daily []Day
	for i := 13; i >= 0; i-- {
		daily = append(daily, Day{Date: now.AddDate(0, 0, -i), Sessions: i % 3, Actions: i * 4, Blocked: i % 5 / 4})
	}
	return Data{
		Version: "v9.9.9", Days: 7, Guard: true, Catalog: "v22.9.0", History: "metadata",
		Health:   []Check{{"claude code", "ok", "2.1.355"}, {"claudeforge on PATH", "warn", "not on PATH"}},
		Totals:   Totals{Sessions: 12, Prompts: 40, Actions: 340, Denied: 2, Asked: 1, Failed: 5, In: 1000, Out: 400, CacheRead: 9000, CacheWrite: 500, SavedBefore: 15800, SavedAfter: 1190, Shortened: 3},
		Daily:    daily,
		Tools:    []Count{{"Bash", 200}, {"Edit", 90}, {"Read", 50}},
		Projects: []Count{{"/Users/x/Desktop/flixty", 8}, {"/Users/x/Desktop/claudeforge", 4}},
		Sessions: []Session{
			{ID: "aaaa1111", Started: now.Add(-5 * time.Minute), Project: "/p/flixty", Cwd: "/p/flixty", Model: "Opus 5.5", Prompts: 3, Actions: 20, Blocked: 1, Tokens: 120000, Open: true},
			{ID: "bbbb2222", Started: now.Add(-26 * time.Hour), Project: "/p/claudeforge", Cwd: "/p/claudeforge", Model: "Sonnet 5.5", Prompts: 9, Actions: 70, Tokens: 900000},
		},
		Events: []Event{
			{At: now.Add(-time.Minute), Outcome: "denied", Tool: "Bash", Target: "git push --force origin main", Reason: "rewrites the protected branch main"},
			{At: now.Add(-time.Hour), Outcome: "asked", Tool: "Bash", Target: "railway up", Reason: "deploys to production"},
		},
		Gates: []Gate{{Project: "/p/flixty", At: now.Add(-time.Hour), Ready: 2, Verdicts: []Verdict{{"Compilation", "PASS", "bun run build"}, {"Security", "NOT VERIFIED", "needs a security review"}}}},
	}
}

func run(m tea.Model, keys ...string) tea.Model {
	for _, k := range keys {
		m, _ = m.Update(key(k))
	}
	return m
}

func TestOverviewShowsCardsChartsAndHealth(t *testing.T) {
	for _, width := range []int{70, 130} {
		var m tea.Model = New(sample(), func(bool) Data { return sample() })
		m, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 80})
		v := m.View()
		for _, want := range []string{"ClaudeForge", "guard on", "catalog v22.9.0", "Sessions", "2 blocked", "92%", "Activity", "Bash", "flixty", "Health", "claudeforge on PATH"} {
			if !strings.Contains(v, want) {
				t.Errorf("width %d: overview lacks %q", width, want)
			}
		}
	}
}

func TestSessionsTimelineAndResume(t *testing.T) {
	data := sample()
	var asked string
	data.Timeline = func(id string) []Event {
		asked = id
		return []Event{{At: time.Now(), Outcome: "ok", Tool: "Edit", Target: "src/app.ts"}}
	}
	var resumed Session
	data.Resume = func(s Session) *exec.Cmd { resumed = s; return exec.Command("true") }
	var m tea.Model = New(data, func(bool) Data { return data })
	m = run(m, "2", "down", "enter")
	if asked != "bbbb2222" || !strings.Contains(m.View(), "src/app.ts") {
		t.Fatalf("timeline for %q:\n%s", asked, m.View())
	}
	if _, cmd := m.Update(key("c")); cmd == nil || resumed.ID != "bbbb2222" {
		t.Fatalf("c should resume the selected session, got %+v", resumed)
	}
}

func TestGuardFilterAndReason(t *testing.T) {
	var m tea.Model = New(sample(), nil)
	m = run(m, "3")
	if v := m.View(); !strings.Contains(v, "git push --force origin main") || !strings.Contains(v, "rewrites the protected branch") {
		t.Fatalf("guard tab:\n%s", v)
	}
	m = run(m, "f", "f") // blocked, then asked
	if v := m.View(); strings.Contains(v, "git push --force") || !strings.Contains(v, "railway up") {
		t.Fatalf("asked filter:\n%s", v)
	}
}

func TestGatesShowVerdicts(t *testing.T) {
	var m tea.Model = New(sample(), nil)
	m = run(m, "4")
	if v := m.View(); !strings.Contains(v, "not fully verified") || !strings.Contains(v, "needs a security review") {
		t.Fatalf("gates tab:\n%s", v)
	}
}

func TestSkillsSearchAsYouTypeWithPreview(t *testing.T) {
	data := sample()
	data.Search = func(q string) []Skill {
		return []Skill{{ID: "redis-patterns", Description: "Redis caching", Kind: "library"}, {ID: "senior-backend", Description: "APIs", Kind: "native"}}
	}
	data.Preview = func(s Skill) string { return "# " + s.ID + "\nFull text of " + s.ID }
	var m tea.Model = New(data, nil)
	m = run(m, "5")
	for _, r := range "redis" {
		m = run(m, string(r))
	}
	v := m.View()
	if !strings.Contains(v, "redis-patterns") || !strings.Contains(v, "Full text of redis-patterns") || !strings.Contains(v, "installed") {
		t.Fatalf("skills tab:\n%s", v)
	}
	m = run(m, "down")
	if !strings.Contains(m.View(), "Full text of senior-backend") {
		t.Fatalf("preview did not follow the selection:\n%s", m.View())
	}
	if _, cmd := m.Update(key("q")); cmd != nil {
		if _, quit := cmd().(tea.QuitMsg); quit {
			t.Fatal("q must type into the search box, not quit")
		}
	}
}

func TestLiveRefreshKeepsHealthAndQuits(t *testing.T) {
	calls := 0
	reload := func(full bool) Data {
		calls++
		d := sample()
		d.Totals.Sessions = 99
		if !full {
			d.Health = nil
		}
		return d
	}
	var m tea.Model = New(sample(), reload)
	m, cmd := m.Update(tickMsg(time.Now()))
	if cmd == nil {
		t.Fatal("a live tick must load data in the background")
	}
	m, _ = m.Update(dataMsg{reload(false), false}) // what the background load sends back
	v := m.View()
	if calls != 1 || !strings.Contains(v, "99") || !strings.Contains(v, "claudeforge on PATH") {
		t.Fatalf("tick refresh (calls %d):\n%s", calls, v)
	}
	m = run(m, "p")
	if _, cmd := m.Update(tickMsg(time.Now())); cmd != nil {
		if _, isData := cmd().(dataMsg); isData {
			t.Fatal("a paused dashboard must not reload")
		}
	}
	if !strings.Contains(m.View(), "paused") {
		t.Fatal("the header should say paused")
	}
	if _, cmd := m.Update(key("q")); cmd == nil {
		t.Fatal("q did not quit")
	}
}

func TestModelName(t *testing.T) {
	for in, want := range map[string]string{"claude-opus-5-5": "Opus 5.5", "claude-opus-5": "Opus 5", "claude-sonnet-4-5-20250929": "Sonnet 4.5",
		"claude-fable-5-2[1m]": "Fable 5.2 [1m]", "Opus 5.5": "Opus 5.5", "": "–"} {
		if got := ModelName(in); got != want {
			t.Errorf("ModelName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSelectionStaysInsideAShrunkList(t *testing.T) {
	data := sample()
	var m tea.Model = New(data, nil)
	m = run(m, "2", "down") // second session selected
	shrunk := sample()
	shrunk.Sessions = shrunk.Sessions[:1]
	m, _ = m.Update(dataMsg{shrunk, true})
	if !strings.Contains(m.View(), "▸") {
		t.Fatal("after the list shrank no session is selected")
	}
}

func TestGatesListScrollsSoVerdictsFit(t *testing.T) {
	data := sample()
	verdicts := make([]Verdict, 12)
	for i := range verdicts {
		verdicts[i] = Verdict{Label: fmt.Sprintf("Gate %d", i), Status: "PASS", Why: "ok"}
	}
	data.Gates = nil
	for i := 0; i < 8; i++ {
		data.Gates = append(data.Gates, Gate{Project: fmt.Sprintf("/p/project-%d", i), Ready: 0, Verdicts: verdicts})
	}
	var m tea.Model = New(data, nil)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})
	m = run(m, "4")
	v := m.View()
	if !strings.Contains(v, "Gate 11") || !strings.Contains(v, "of 8 projects") {
		t.Fatalf("verdicts cut off or no scroll hint:\n%s", v)
	}
}

func TestTicksWaitForARunningLoad(t *testing.T) {
	var m tea.Model = New(sample(), func(bool) Data { return sample() })
	m, first := m.Update(tickMsg(time.Now()))
	m, second := m.Update(tickMsg(time.Now()))
	if first == nil || second == nil {
		t.Fatal("ticks must keep ticking")
	}
	if !m.(Model).loading {
		t.Fatal("the first tick should start a load")
	}
	m, _ = m.Update(dataMsg{sample(), false})
	if m.(Model).loading {
		t.Fatal("a finished load must clear the flag")
	}
}

func TestCardsKeepOneLinePerRow(t *testing.T) {
	c := card(30, "📉", "Output saved", "92%", "412.0k → 31.8k chars in 58 outputs, a long note", emerald)
	if h := lipgloss.Height(c); h != 5 {
		t.Fatalf("a long note wrapped: the card is %d lines high:\n%s", h, c)
	}
}
