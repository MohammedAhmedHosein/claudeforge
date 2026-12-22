package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestTabsSearchAndQuit(t *testing.T) {
	searched := ""
	data := Data{Status: []string{"✔ plugin enabled"}, Stats: "Since 2026-12-15: 3 sessions", Guard: []string{"denied git push --force origin main"},
		Search: func(q string) []string { searched = q; return []string{"redis  Configure Redis for caching"} }}
	var m tea.Model = New(data, func() Data { return data })
	if v := m.View(); !strings.Contains(v, "plugin enabled") || !strings.Contains(v, "3 sessions") {
		t.Fatalf("overview: %s", v)
	}
	m, _ = m.Update(key("right"))
	m, _ = m.Update(key("right"))
	if v := m.View(); !strings.Contains(v, "git push --force") {
		t.Fatalf("guard tab: %s", v)
	}
	m, _ = m.Update(key("/"))
	for _, r := range "redis cache" {
		m, _ = m.Update(key(string(r)))
	}
	m, _ = m.Update(key("enter"))
	if searched != "redis cache" || !strings.Contains(m.View(), "Configure Redis") {
		t.Fatalf("search: %q %s", searched, m.View())
	}
	if _, cmd := m.Update(key("q")); cmd == nil {
		t.Fatal("q did not quit")
	}
}
