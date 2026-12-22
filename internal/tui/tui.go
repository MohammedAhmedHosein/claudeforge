// Package tui is ClaudeForge's interactive terminal dashboard.
package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Data is what the dashboard shows; the CLI fills it from the local database.
type Data struct {
	Status   []string // health lines
	Stats    string   // analytics text
	Sessions []string
	Guard    []string
	Gates    []string
	Search   func(query string) []string // catalog search
}

var tabs = []string{"Overview", "Sessions", "Guard", "Gates", "Catalog"}

// Model is the Bubble Tea model.
type Model struct {
	data    Data
	tab     int
	offset  int
	input   textinput.Model
	results []string
	width   int
	height  int
	reload  func() Data
}

// New builds the dashboard; reload is called on "r".
func New(data Data, reload func() Data) Model {
	in := textinput.New()
	in.Placeholder = "describe a task, e.g. spring boot transaction retry"
	in.CharLimit = 200
	return Model{data: data, input: in, reload: reload, width: 100, height: 30}
}

// Init starts nothing.
func (m Model) Init() tea.Cmd { return nil }

// Update handles keys and resizes.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		if m.tab == 4 && m.input.Focused() {
			switch msg.String() {
			case "esc":
				m.input.Blur()
			case "enter":
				if m.data.Search != nil {
					m.results = m.data.Search(m.input.Value())
				}
				m.input.Blur()
			default:
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				return m, cmd
			}
			return m, nil
		}
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "tab", "right", "l":
			m.tab, m.offset = (m.tab+1)%len(tabs), 0
		case "shift+tab", "left", "h":
			m.tab, m.offset = (m.tab+len(tabs)-1)%len(tabs), 0
		case "1", "2", "3", "4", "5":
			m.tab, m.offset = int(msg.String()[0]-'1'), 0
		case "down", "j":
			m.offset++
		case "up", "k":
			if m.offset > 0 {
				m.offset--
			}
		case "/":
			m.tab = 4
			m.input.Focus()
			return m, textinput.Blink
		case "r":
			if m.reload != nil {
				m.data = m.reload()
			}
		}
	}
	return m, nil
}

var (
	accent   = lipgloss.Color("#E07A3F")
	active   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(accent).Padding(0, 1)
	inactive = lipgloss.NewStyle().Foreground(lipgloss.Color("#9A9A9A")).Padding(0, 1)
	title    = lipgloss.NewStyle().Bold(true).Foreground(accent)
	dim      = lipgloss.NewStyle().Foreground(lipgloss.Color("#8A8A8A"))
)

// View renders the current tab.
func (m Model) View() string {
	var head []string
	for i, t := range tabs {
		label := fmt.Sprintf("%d %s", i+1, t)
		if i == m.tab {
			head = append(head, active.Render(label))
		} else {
			head = append(head, inactive.Render(label))
		}
	}
	var lines []string
	switch m.tab {
	case 0:
		lines = append(append([]string{title.Render("Health")}, m.data.Status...), "", title.Render("Last 7 days"))
		lines = append(lines, strings.Split(strings.TrimRight(m.data.Stats, "\n"), "\n")...)
	case 1:
		lines = append([]string{title.Render("Recent sessions")}, orEmpty(m.data.Sessions, "No sessions recorded yet.")...)
	case 2:
		lines = append([]string{title.Render("Guard decisions")}, orEmpty(m.data.Guard, "The guard has not stopped anything yet.")...)
	case 3:
		lines = append([]string{title.Render("Quality gates by project")}, orEmpty(m.data.Gates, "No gate runs yet. Run `claudeforge gate run` in a project.")...)
	case 4:
		lines = []string{title.Render("Search the reviewed skill catalog"), m.input.View(), ""}
		lines = append(lines, orEmpty(m.results, dim.Render("Press / to type, enter to search."))...)
	}
	visible := max(m.height-5, 5)
	if m.offset > max(len(lines)-visible, 0) {
		m.offset = max(len(lines)-visible, 0)
	}
	end := min(len(lines), m.offset+visible)
	body := strings.Join(lines[min(m.offset, len(lines)):end], "\n")
	help := dim.Render("←/→ tabs · ↑/↓ scroll · / search catalog · r refresh · q quit")
	return strings.Join(head, " ") + "\n\n" + body + "\n\n" + help
}

func orEmpty(list []string, empty string) []string {
	if len(list) == 0 {
		return []string{empty}
	}
	return list
}

// Run starts the dashboard in the terminal.
func Run(data Data, reload func() Data) error {
	_, err := tea.NewProgram(New(data, reload), tea.WithAltScreen()).Run()
	return err
}
