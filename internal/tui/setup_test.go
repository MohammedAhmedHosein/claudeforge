package tui

import (
	"bytes"
	"fmt"
	"github.com/MohammedAhmedHosein/steelgate/internal/term"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSetupChoicesToggleAndHistoryCycles(t *testing.T) {
	var m tea.Model = NewSetup(SetupInfo{Version: "v9", Claude: "2.1.355"}, nil)
	v := m.View()
	for _, want := range []string{"Let's set up Steelgate", "Permission rules", "status line", "skill catalog", "metadata"} {
		if !strings.Contains(v, want) {
			t.Errorf("first screen lacks %q", want)
		}
	}
	if m.(Setup).choices.OnlineSkills {
		t.Fatal("online skill search must be off by default")
	}
	m = run(m, "down", " ", "down", "down", "down", "down", " ", "down", "right") // untick rules, tick online search, history metadata -> full
	s := m.(Setup)
	if s.choices.Rules || !s.choices.StatusLine || !s.choices.OnlineSkills || s.choices.History != "full" {
		t.Fatalf("choices: %+v", s.choices)
	}
	if !strings.Contains(m.View(), "Online skill search") {
		t.Fatal("the online option is not shown")
	}
	if _, cmd := m.Update(key("q")); cmd == nil || !m.(Setup).Cancelled && func() bool { _, ok := cmd().(tea.QuitMsg); return !ok }() {
		t.Fatal("q should cancel")
	}
}

func TestSetupRunsAndShowsEachStep(t *testing.T) {
	got := make(chan Choices, 1)
	finished := make(chan struct{})
	runFn := func(c Choices, w io.Writer) error {
		fmt.Fprintln(w, "Backed up: your Claude Code settings")
		fmt.Fprintln(w, "warning: steelgate is not on PATH")
		got <- c
		close(finished)
		return nil
	}
	var out bytes.Buffer
	p := tea.NewProgram(NewSetup(SetupInfo{Version: "v9"}, runFn), tea.WithInput(strings.NewReader("\r")), tea.WithOutput(&out))
	go func() {
		<-finished
		time.Sleep(300 * time.Millisecond) // let the last lines arrive
		p.Send(tea.KeyMsg{Type: tea.KeyEnter})
	}()
	final, err := p.Run()
	if err != nil {
		t.Fatal(err)
	}
	c := <-got
	if !c.Rules || !c.Catalog || c.History != "metadata" {
		t.Fatalf("defaults not used: %+v", c)
	}
	v := final.View()
	for _, want := range []string{"Backed up", "not on PATH", "Steelgate is ready"} {
		if !strings.Contains(v, want) {
			t.Errorf("final screen lacks %q:\n%s", want, v)
		}
	}
}

func TestProgressLine(t *testing.T) {
	if !strings.Contains(progressLine("Plugin: steelgate@steelgate installed"), "✅") ||
		!strings.Contains(progressLine("warning: x"), "🟡") || !strings.Contains(progressLine("error: x"), "❌") {
		t.Fatal("progress lines are not marked")
	}
}

func TestCtrlCDuringInstallFinishesTheStepFirst(t *testing.T) {
	m := NewSetup(SetupInfo{Version: "v9"}, nil)
	m.state = installing
	var model tea.Model = m
	model, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd != nil || !strings.Contains(model.View(), "stopping after this step") {
		t.Fatal("the first ctrl+c must wait for the current step")
	}
	model, cmd = model.Update(setupDone{})
	if cmd == nil || !model.(Setup).Cancelled || !model.(Setup).Started() {
		t.Fatal("after the step, a stopping setup quits as cancelled")
	}
}

// The setup screen shows the STEELGATE wordmark, the same one as every other screen (0.3.0 shipped
// with the old CLAUDEFORGE logo here because the wizard kept its own copy).
func TestSetupShowsTheSteelgateWordmark(t *testing.T) {
	view := NewSetup(SetupInfo{Version: "v0.3.1", Claude: "2.1.358"}, nil).View()
	steel, gate := term.Wordmark()
	for i := range steel {
		if !strings.Contains(view, steel[i]) || !strings.Contains(view, gate[i]) {
			t.Fatalf("line %d of the wordmark is missing from the setup screen:\n%s", i, view)
		}
	}
	if strings.Contains(view, "┬  ┌─┐┬ ┬┌┬┐") {
		t.Fatal("the setup screen still draws the old CLAUDEFORGE logo")
	}
}
