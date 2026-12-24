package tui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// demo is made-up data for the screenshots.
func demo() Data {
	now := time.Now()
	var daily []Day
	pattern := []int{2, 3, 1, 0, 4, 5, 3, 2, 6, 4, 3, 5, 7, 4}
	for i := 0; i < 14; i++ {
		daily = append(daily, Day{Date: now.AddDate(0, 0, i-13), Sessions: pattern[i], Actions: pattern[i] * 23, Blocked: map[bool]int{true: 1}[i%5 == 2]})
	}
	return Data{
		Version: "v0.3.1", Days: 7, Guard: true, Catalog: "v23.0.0", History: "metadata",
		Health:   []Check{{"platform", "ok", "darwin/arm64"}, {"claude code", "ok", "2.1.358"}, {"steelgate on PATH", "ok", "~/.local/bin/steelgate"}, {"skill catalog", "ok", "v23.0.0, 3,599 approved skills"}},
		Totals:   Totals{Sessions: 27, Prompts: 164, Actions: 1312, Denied: 3, Asked: 5, Failed: 41, In: 182000, Out: 96400, CacheRead: 2410000, CacheWrite: 320000, SavedBefore: 412000, SavedAfter: 31800, Shortened: 58},
		Daily:    daily,
		Tools:    []Count{{"Bash", 512}, {"Edit", 388}, {"Read", 241}, {"Write", 96}, {"Grep", 75}},
		Projects: []Count{{"/Users/you/code/shop-api", 11}, {"/Users/you/code/web-app", 9}, {"/Users/you/code/mobile", 7}},
		Agents:   []Count{{"code-reviewer", 9}, {"security-reviewer", 4}, {"qa-engineer", 3}},
		Sessions: []Session{
			{ID: "7f3c9a21", Started: now.Add(-4 * time.Minute), Project: "/Users/you/code/shop-api", Cwd: "~/code/shop-api", Model: "claude-opus-5-5", Prompts: 6, Actions: 48, Blocked: 1, Tokens: 412000, Open: true},
			{ID: "1b8e4d07", Started: now.Add(-3 * time.Hour), Project: "/Users/you/code/web-app", Cwd: "~/code/web-app", Model: "claude-sonnet-5-5", Prompts: 11, Actions: 93, Tokens: 905000},
			{ID: "c42f1e90", Started: now.Add(-26 * time.Hour), Project: "/Users/you/code/mobile", Cwd: "~/code/mobile", Model: "claude-opus-5-5", Prompts: 4, Actions: 31, Tokens: 288000},
			{ID: "9a0b77c3", Started: now.Add(-50 * time.Hour), Project: "/Users/you/code/shop-api", Cwd: "~/code/shop-api", Model: "claude-opus-5-5", Prompts: 8, Actions: 64, Blocked: 2, Tokens: 640000},
		},
		Events: []Event{
			{At: now.Add(-3 * time.Minute), Outcome: "denied", Tool: "Bash", Target: "git push --force origin main", Reason: "Blocked by the Steelgate guard: it rewrites or deletes the protected branch `main`."},
			{At: now.Add(-2 * time.Hour), Outcome: "asked", Tool: "Bash", Target: "railway up --environment production", Reason: "Deploys to production: needs your approval."},
			{At: now.Add(-27 * time.Hour), Outcome: "denied", Tool: "Bash", Target: "rm -rf ~/", Reason: "Deletes your home folder."},
		},
		Gates: []Gate{{Project: "/Users/you/code/shop-api", At: now.Add(-20 * time.Minute), Ready: 2, Verdicts: []Verdict{
			{"Compilation", "PASS", "go build ./..."}, {"Type checking", "PASS", "go vet ./..."}, {"Linting", "PASS", "golangci-lint run"}, {"Unit testing", "PASS", "go test ./..."},
			{"Integration testing", "NOT APPLICABLE", "the project has no such command"}, {"Security", "NOT VERIFIED", "needs a security review (internal/auth/token.go)"}, {"Code review", "PASS", "code-reviewer agent: no blocking findings"}}}},
		Timeline: func(string) []Event {
			return []Event{{At: now.Add(-3 * time.Minute), Outcome: "denied", Tool: "Bash", Target: "git push --force origin main"},
				{At: now.Add(-5 * time.Minute), Outcome: "ok", Tool: "Bash", Target: "go test ./..."},
				{At: now.Add(-6 * time.Minute), Outcome: "ok", Tool: "Edit", Target: "internal/orders/handler.go"},
				{At: now.Add(-7 * time.Minute), Outcome: "ok", Tool: "Agent", Target: "code-reviewer", Agent: ""},
				{At: now.Add(-9 * time.Minute), Outcome: "failed", Tool: "Bash", Target: "go test ./internal/orders"}}
		},
	}
}

// TestScreenshots writes the dashboard and setup screens, with demo data, as ANSI text for the README
// images: STEELGATE_SHOTS=<folder> go test ./internal/tui -run TestScreenshots (see scripts/screenshots.sh).
func TestScreenshots(t *testing.T) {
	out := os.Getenv("STEELGATE_SHOTS")
	if out == "" {
		t.Skip()
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	data := demo()
	data.Search = func(string) []Skill {
		return []Skill{{"stripe-integration", "Implement Stripe payment processing: checkout, subscriptions, webhooks and the customer portal.", "library"},
			{"senior-backend", "Build and fix backend services: REST or GraphQL APIs, auth, PostgreSQL queries.", "native"},
			{"stripe-automation", "Automate Stripe tasks such as refunds, invoices and subscription changes.", "library"}}
	}
	data.Preview = func(s Skill) string {
		return "---\nname: " + s.ID + "\ndescription: " + s.Description + "\n---\n\n# Stripe integration\n\n1. Create Products and Prices in the dashboard or API.\n2. Start Checkout Sessions on the server; never trust amounts from the client.\n3. Verify webhook signatures and make handlers idempotent.\n4. Test with the Stripe CLI before going live."
	}
	shot := func(name string, m tea.Model) {
		os.WriteFile(filepath.Join(out, name+".ansi"), []byte(m.View()), 0o644)
	}
	var m tea.Model = New(data, nil)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 118, Height: 52})
	shot("1-steelgate-ui-overview", m)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 118, Height: 30})
	m = run(m, "2", "enter")
	shot("2-steelgate-ui-sessions", m)
	m = run(m, "esc", "3")
	shot("3-steelgate-ui-guard", m)
	m = run(m, "5")
	for _, r := range "stripe subscriptions" {
		m = run(m, string(r))
	}
	shot("4-steelgate-ui-skills", m)

	var w tea.Model = NewSetup(SetupInfo{Version: "v0.3.1", Claude: "2.1.358", CatalogTag: "latest release"}, nil)
	shot("5-steelgate-setup", w)
	s := w.(Setup)
	s.state = finished
	s.log = []string{"Backed up: your Claude Code settings to ~/.steelgate/backups/20261224-before-install", "Marketplace: steelgate added from MohammedAhmedHosein/steelgate",
		"Plugin: steelgate@steelgate installed", "Guard rules: 51 permission rules merged into ~/.claude/settings.json", "In Claude: status line, spinner words and tips added",
		"History: metadata: tools, outcomes, durations and token counts, no text, kept 30 days", "Catalog: downloading the latest agentic-awesome-skills release and reviewing every skill",
		"Reviewed v23.0.0: approved 3599, restricted 157, incompatible 66, quarantined 64"}
	shot("6-steelgate-setup-done", s)
}
