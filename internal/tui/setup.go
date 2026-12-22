package tui

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

// Choices are what the user picked in the setup wizard.
type Choices struct {
	Rules, StatusLine, Spinner, Catalog bool
	OnlineSkills                        bool   // search skills.sh when nothing local matches (opt-in)
	History                             string // off, metadata or full
}

// DefaultChoices are the recommended settings.
func DefaultChoices() Choices {
	return Choices{Rules: true, StatusLine: true, Spinner: true, Catalog: true, History: "metadata"}
}

// SetupInfo describes the machine for the first screen.
type SetupInfo struct {
	Version, Claude  string // ClaudeForge version, Claude Code version
	CatalogTag       string // the catalog version that would be downloaded
	CatalogActive    string // the catalog already active, if any
	AlreadyInstalled bool
	Initial          *Choices // what is set up now; nil shows the recommended choices
}

type option struct {
	icon, title, note string
	value             func(*Choices) *bool
}

var options = []option{
	{"🧩", "Plugin: guard, agents, skills and hooks", "always installed", nil},
	{"🔐", "Permission rules as a second safety layer", "recommended", func(c *Choices) *bool { return &c.Rules }},
	{"📊", "ClaudeForge status line in Claude Code", "only if you have none", func(c *Choices) *bool { return &c.StatusLine }},
	{"🔨", "Forge spinner words and ClaudeForge tips", "only if you have none", func(c *Choices) *bool { return &c.Spinner }},
	{"📚", "Reviewed skill catalog from agentic-awesome-skills", "downloads it from GitHub and reviews every skill", func(c *Choices) *bool { return &c.Catalog }},
	{"🌐", "Online skill search on skills.sh when nothing local fits", "off by default; sends only a few search words", func(c *Choices) *bool { return &c.OnlineSkills }},
}

var historyModes = []string{"off", "metadata", "full"}

var historyNotes = map[string]string{
	"off":      "nothing is recorded",
	"metadata": "sessions, tools and tokens; no prompt text",
	"full":     "also prompt text, redacted, searchable, kept on this computer",
}

type setupState int

const (
	choosing setupState = iota
	installing
	finished
)

// Setup is the setup wizard's Bubble Tea model.
type Setup struct {
	info    SetupInfo
	choices Choices
	cursor  int
	state   setupState
	run     func(Choices, io.Writer) error
	lines   chan string
	log     []string
	err     error
	spin    spinner.Model
	width   int
	// Cancelled is true when the user left before the setup finished.
	Cancelled bool
	stopping  bool
}

// Started is true once the installation began.
func (m Setup) Started() bool { return m.state != choosing }

type lineMsg string
type setupDone struct{ err error }

// NewSetup builds the wizard; run performs the installation and writes progress lines to w.
func NewSetup(info SetupInfo, run func(Choices, io.Writer) error) Setup {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = fg(cyan)
	choices := DefaultChoices()
	if info.Initial != nil {
		choices = *info.Initial
	}
	return Setup{info: info, choices: choices, run: run, spin: s, width: 100}
}

// Err is why the installation stopped, or nil.
func (m Setup) Err() error { return m.err }

// Init does nothing until the user confirms.
func (m Setup) Init() tea.Cmd { return nil }

// Update handles the keys and the installation's progress.
func (m Setup) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case lineMsg:
		m.log = append(m.log, string(msg))
		return m, m.next()
	case setupDone:
		m.state, m.err = finished, msg.err
		if m.stopping {
			m.Cancelled = true
			return m, tea.Quit
		}
		return m, nil
	case tea.KeyMsg:
		return m.key(msg)
	}
	return m, nil
}

func (m Setup) key(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.state == finished {
		return m, tea.Quit
	}
	if m.state == installing {
		if k == "ctrl+c" {
			if m.stopping { // a second ctrl+c leaves at once
				m.Cancelled = true
				return m, tea.Quit
			}
			m.stopping = true // the first lets the current step finish, so nothing is half-written
		}
		return m, nil
	}
	rows := len(options) + 1 // the history row
	switch k {
	case "ctrl+c", "q", "esc":
		m.Cancelled = true
		return m, tea.Quit
	case "up", "k":
		m.cursor = (m.cursor + rows - 1) % rows
	case "down", "j", "tab":
		m.cursor = (m.cursor + 1) % rows
	case " ", "x":
		if m.cursor < len(options) && options[m.cursor].value != nil {
			v := options[m.cursor].value(&m.choices)
			*v = !*v
		} else if m.cursor == len(options) {
			m.choices.History = cycle(m.choices.History, 1)
		}
	case "left", "h":
		if m.cursor == len(options) {
			m.choices.History = cycle(m.choices.History, -1)
		}
	case "right", "l":
		if m.cursor == len(options) {
			m.choices.History = cycle(m.choices.History, 1)
		}
	case "enter":
		return m.start()
	}
	return m, nil
}

func cycle(mode string, step int) string {
	for i, h := range historyModes {
		if h == mode {
			return historyModes[(i+step+len(historyModes))%len(historyModes)]
		}
	}
	return "metadata"
}

// start runs the installation in the background and streams its lines.
func (m Setup) start() (tea.Model, tea.Cmd) {
	m.state = installing
	m.lines = make(chan string, 64)
	choices, lines, run := m.choices, m.lines, m.run
	work := func() tea.Msg {
		r, w := io.Pipe()
		done := make(chan error, 1)
		go func() {
			err := run(choices, w)
			w.Close()
			done <- err
		}()
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 64*1024), 1<<20)
		for scanner.Scan() {
			if line := strings.TrimSpace(scanner.Text()); line != "" {
				lines <- line
			}
		}
		io.Copy(io.Discard, r) // after an over-long line, keep the writer from blocking
		close(lines)
		return setupDone{<-done}
	}
	return m, tea.Batch(m.spin.Tick, work, m.next())
}

// next waits for the next progress line.
func (m Setup) next() tea.Cmd {
	lines := m.lines
	return func() tea.Msg {
		line, ok := <-lines
		if !ok {
			return nil
		}
		return lineMsg(line)
	}
}

// View renders the wizard.
func (m Setup) View() string {
	var b strings.Builder
	side := []string{"", bold.Foreground(cyan).Render(m.info.Version), muted.Render("the engineering framework for Claude Code")}
	b.WriteString("\n")
	for i := range logoTop {
		b.WriteString("  " + fg(violet).Render(logoTop[i]) + fg(cyan).Render(logoBottom[i]) + "   " + side[i] + "\n")
	}
	b.WriteString("\n")
	switch m.state {
	case choosing:
		title := "Let's set up ClaudeForge"
		if m.info.AlreadyInstalled {
			title = "ClaudeForge is installed: change what it adds"
		}
		b.WriteString("  " + bold.Render("✨ "+title) + muted.Render("  ·  Claude Code "+m.info.Claude) + "\n\n")
		for i, o := range options {
			box := fg(emerald).Render("[✓]")
			if o.value != nil && !*o.value(&m.choices) {
				box = faint.Render("[ ]")
			}
			if o.value == nil {
				box = faint.Render("[✓]")
			}
			note := o.note
			switch {
			case i == 4 && m.info.CatalogActive != "":
				note = m.info.CatalogActive + " is active; tick to update to the latest release"
			case i == 4 && m.info.CatalogTag != "":
				note = m.info.CatalogTag + ", " + note
			}
			b.WriteString(m.row(i, fmt.Sprintf("%s %s  %-50s %s", box, o.icon, o.title, faint.Render(note))))
		}
		var modes []string
		for _, h := range historyModes {
			if h == m.choices.History {
				modes = append(modes, tabOn.Render(h))
			} else {
				modes = append(modes, tabOff.Render(h))
			}
		}
		b.WriteString(m.row(len(options), fmt.Sprintf("    🧠  %-17s %s  %s", "Local history", strings.Join(modes, ""), faint.Render(historyNotes[m.choices.History]))))
		b.WriteString("\n  " + faint.Render("Everything stays on this computer. Your settings are backed up first, and `claudeforge uninstall` undoes all of it.") + "\n\n")
		b.WriteString("  " + faint.Render("↑↓ move · space toggle · ←→ history · ") + bold.Foreground(emerald).Render("enter install") + faint.Render(" · q cancel") + "\n")
	case installing, finished:
		for _, line := range m.log {
			b.WriteString("  " + progressLine(line) + "\n")
		}
		if m.state == installing {
			status := "working…"
			if m.stopping {
				status = "stopping after this step… (ctrl+c again to leave now)"
			}
			b.WriteString("  " + m.spin.View() + " " + muted.Render(status) + "\n")
			break
		}
		b.WriteString("\n")
		if m.err != nil {
			b.WriteString("  " + bold.Foreground(red).Render("❌ Setup stopped: "+m.err.Error()) + "\n")
			b.WriteString("  " + faint.Render("Your settings were backed up before any change; `claudeforge backup list` shows the copies.") + "\n")
		} else {
			b.WriteString("  " + bold.Foreground(emerald).Render("🎉 ClaudeForge is ready!") + "\n\n")
			for _, hint := range [][2]string{
				{"claudeforge", "start Claude Code with ClaudeForge here"},
				{"claudeforge ~/my-project", "open a project"},
				{"claudeforge --resume", "continue a conversation"},
				{"claudeforge ui", "live dashboard"},
			} {
				b.WriteString(fmt.Sprintf("     %s %s %s\n", fg(violet).Render("➜"), fg(cyan).Render(fmt.Sprintf("%-28s", hint[0])), faint.Render(hint[1])))
			}
		}
		b.WriteString("\n  " + faint.Render("press any key to finish") + "\n")
	}
	return b.String()
}

func (m Setup) row(i int, text string) string {
	if i == m.cursor {
		return "  " + fg(violet).Render("▸ ") + text + "\n"
	}
	return "    " + text + "\n"
}

// progressLine turns a plain "Label: detail" line from the installer into a ticked line.
func progressLine(line string) string {
	label, detail, ok := strings.Cut(line, ": ")
	switch {
	case strings.HasPrefix(line, "warning: "):
		return fg(amber).Render("🟡 " + strings.TrimPrefix(line, "warning: "))
	case strings.HasPrefix(line, "error: "), strings.HasPrefix(line, "claudeforge: "):
		return fg(red).Render("❌ " + line)
	case ok && len(label) <= 14:
		return fg(emerald).Render("✅ ") + bold.Render(fmt.Sprintf("%-13s", label)) + " " + detail
	}
	return faint.Render("   " + line)
}

var logoTop = [3]string{"╔═╗┬  ┌─┐┬ ┬┌┬┐┌─┐", "║  │  ├─┤│ │ ││├┤ ", "╚═╝┴─┘┴ ┴└─┘─┴┘└─┘"}
var logoBottom = [3]string{"╔═╗┌─┐┬─┐┌─┐┌─┐", "╠╣ │ │├┬┘│ ┬├┤ ", "╚  └─┘┴└─└─┘└─┘"}

// RunSetup shows the wizard and returns the final model.
func RunSetup(info SetupInfo, run func(Choices, io.Writer) error) (Setup, error) {
	final, err := tea.NewProgram(NewSetup(info, run)).Run()
	if err != nil {
		return Setup{}, err
	}
	return final.(Setup), nil
}
