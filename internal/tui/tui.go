package tui

import (
	"os/exec"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// Tabs, in order.
const (
	tabOverview = iota
	tabSessions
	tabGuard
	tabGates
	tabSkills
)

var tabNames = []string{"🏠 Overview", "💬 Sessions", "🔒 Guard", "✅ Gates", "📚 Skills"}

// refreshEvery is how often the dashboard reloads while live.
const refreshEvery = 3 * time.Second

// Model is the Bubble Tea model.
type Model struct {
	data   Data
	reload func(full bool) Data // full also re-runs the slower health checks
	now    func() time.Time

	tab           int
	sel           [5]int
	width, height int
	live          bool
	loading       bool // a background load is running; ticks wait for it
	updated       time.Time
	message       string

	query       textinput.Model
	results     []Skill
	preview     string
	previewFor  string
	guardFilter string // "", "denied" or "asked"
	timeline    []Event
	timelineFor string
}

type tickMsg time.Time

// dataMsg carries data loaded in the background, so the dashboard never freezes on a reload.
type dataMsg struct {
	data Data
	full bool
}

type doneMsg struct {
	what string
	err  error
}

// New builds the dashboard.
func New(data Data, reload func(full bool) Data) Model {
	in := textinput.New()
	in.Placeholder = "describe a task: spring boot transactions, react form validation, terraform aws..."
	in.Prompt = "🔍 "
	in.CharLimit = 200
	return Model{data: data, reload: reload, now: time.Now, width: 110, height: 34, live: true, updated: time.Now(), query: in}
}

// Init starts the live refresh.
func (m Model) Init() tea.Cmd { return tick() }

func tick() tea.Cmd { return tea.Tick(refreshEvery, func(t time.Time) tea.Msg { return tickMsg(t) }) }

// Update handles keys, refreshes and resizes.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		if m.live && !m.loading {
			m.loading = true
			return m, tea.Batch(m.load(false), tick())
		}
		return m, tick()
	case dataMsg:
		m.loading = false
		m.apply(msg.data, msg.full)
		return m, nil
	case doneMsg:
		if msg.err != nil {
			m.message = "⚠ " + msg.what + ": " + msg.err.Error()
		} else {
			m.message = "✓ " + msg.what + " finished"
		}
		return m, m.load(true)
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

// load reads fresh data in the background; full also re-runs the slower health checks.
func (m Model) load(full bool) tea.Cmd {
	if m.reload == nil {
		return nil
	}
	reload := m.reload
	return func() tea.Msg { return dataMsg{reload(full), full} }
}

// apply takes freshly loaded data, keeping the selection on the same session and inside every list.
func (m *Model) apply(data Data, full bool) {
	selectedSession := ""
	if s := m.sessions(); m.sel[tabSessions] < len(s) {
		selectedSession = s[m.sel[tabSessions]].ID
	}
	if !full {
		data.Health = m.data.Health
	}
	m.data = data
	m.updated = m.now()
	for i, s := range m.sessions() { // keep the same session selected as new ones arrive
		if s.ID == selectedSession {
			m.sel[tabSessions] = i
		}
	}
	for tab, n := range map[int]int{tabSessions: len(m.sessions()), tabGuard: len(m.events()), tabGates: len(m.data.Gates)} {
		m.sel[tab] = max(min(m.sel[tab], n-1), 0)
	}
	if m.timelineFor != "" && m.data.Timeline != nil {
		m.timeline = m.data.Timeline(m.timelineFor)
	}
}

func (m Model) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch k {
	case "ctrl+c":
		return m, tea.Quit
	case "tab":
		return m.switchTab((m.tab + 1) % len(tabNames))
	case "shift+tab":
		return m.switchTab((m.tab + len(tabNames) - 1) % len(tabNames))
	case "up":
		m.move(-1)
		return m, nil
	case "down":
		m.move(1)
		return m, nil
	case "pgup":
		m.move(-10)
		return m, nil
	case "pgdown":
		m.move(10)
		return m, nil
	}
	if m.tab == tabSkills {
		return m.skillsKey(msg)
	}
	switch k {
	case "q", "esc":
		if m.tab == tabSessions && m.timelineFor != "" && k == "esc" {
			m.timelineFor, m.timeline = "", nil
			return m, nil
		}
		return m, tea.Quit
	case "right", "l":
		return m.switchTab((m.tab + 1) % len(tabNames))
	case "left", "h":
		return m.switchTab((m.tab + len(tabNames) - 1) % len(tabNames))
	case "1", "2", "3", "4", "5":
		return m.switchTab(int(k[0] - '1'))
	case "k":
		m.move(-1)
	case "j":
		m.move(1)
	case "/", "s":
		return m.switchTab(tabSkills)
	case "r":
		m.message = "↻ refreshing"
		return m, m.load(true)
	case "p":
		m.live = !m.live
		m.message = map[bool]string{true: "▶ live refresh on", false: "⏸ live refresh paused"}[m.live]
	case "d":
		return m.run("doctor", m.data.Doctor)
	case "u":
		return m.run("catalog update", m.data.UpdateCatalog)
	case "enter":
		if m.tab == tabSessions {
			if s := m.sessions(); m.sel[tabSessions] < len(s) && m.data.Timeline != nil {
				id := s[m.sel[tabSessions]].ID
				if m.timelineFor == id {
					m.timelineFor, m.timeline = "", nil
				} else {
					m.timelineFor, m.timeline = id, m.data.Timeline(id)
				}
			}
		}
	case "c":
		if m.tab == tabSessions {
			if s := m.sessions(); m.sel[tabSessions] < len(s) && m.data.Resume != nil {
				session := s[m.sel[tabSessions]]
				return m.run("Claude Code session", func() *exec.Cmd { return m.data.Resume(session) })
			}
		}
	case "g":
		if m.tab == tabGates && m.sel[tabGates] < len(m.data.Gates) && m.data.RunGate != nil {
			project := m.data.Gates[m.sel[tabGates]].Project
			return m.run("quality gate", func() *exec.Cmd { return m.data.RunGate(project) })
		}
	case "f":
		if m.tab == tabGuard {
			m.guardFilter = map[string]string{"": "denied", "denied": "asked", "asked": ""}[m.guardFilter]
			m.sel[tabGuard] = 0
		}
	}
	return m, nil
}

func (m Model) skillsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		if m.query.Value() == "" {
			return m, tea.Quit
		}
		m.query.SetValue("")
		m.results, m.preview, m.previewFor = nil, "", ""
		return m, nil
	case "ctrl+u":
		return m.run("catalog update", m.data.UpdateCatalog)
	case "enter":
		m.loadPreview()
		return m, nil
	}
	before := m.query.Value()
	var cmd tea.Cmd
	m.query, cmd = m.query.Update(msg)
	if m.query.Value() != before {
		m.search()
	}
	return m, cmd
}

func (m *Model) search() {
	m.sel[tabSkills], m.preview, m.previewFor = 0, "", ""
	if m.data.Search == nil || len(m.query.Value()) < 2 {
		m.results = nil
		return
	}
	m.results = m.data.Search(m.query.Value())
	m.loadPreview()
}

func (m *Model) loadPreview() {
	if m.sel[tabSkills] >= len(m.results) || m.data.Preview == nil {
		return
	}
	s := m.results[m.sel[tabSkills]]
	if m.previewFor != s.ID {
		m.preview, m.previewFor = m.data.Preview(s), s.ID
	}
}

func (m Model) switchTab(tab int) (tea.Model, tea.Cmd) {
	m.tab = tab
	if tab == tabSkills {
		return m, m.query.Focus()
	}
	m.query.Blur()
	return m, nil
}

// move changes the selection on the current tab.
func (m *Model) move(delta int) {
	n := 0
	switch m.tab {
	case tabOverview:
		n = m.overviewScroll() + 1
	case tabSessions:
		n = len(m.sessions())
	case tabGuard:
		n = len(m.events())
	case tabGates:
		n = len(m.data.Gates)
	case tabSkills:
		n = len(m.results)
	}
	if n == 0 {
		return
	}
	m.sel[m.tab] = min(max(m.sel[m.tab]+delta, 0), n-1)
	if m.tab == tabSkills {
		m.loadPreview()
	}
}

// run hands the terminal to a command and comes back to the dashboard when it ends.
func (m Model) run(what string, build func() *exec.Cmd) (tea.Model, tea.Cmd) {
	if build == nil {
		return m, nil
	}
	cmd := build()
	if cmd == nil {
		m.message = "⚠ " + what + " is not available here"
		return m, nil
	}
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg { return doneMsg{what, err} })
}

func (m Model) sessions() []Session { return m.data.Sessions }

func (m Model) events() []Event {
	if m.guardFilter == "" {
		return m.data.Events
	}
	var out []Event
	for _, e := range m.data.Events {
		if e.Outcome == m.guardFilter {
			out = append(out, e)
		}
	}
	return out
}

// Run starts the dashboard in the terminal.
func Run(data Data, reload func(full bool) Data) error {
	// No mouse capture, so text such as a session ID can still be selected and copied.
	_, err := tea.NewProgram(New(data, reload), tea.WithAltScreen()).Run()
	return err
}
