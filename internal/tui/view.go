package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// View renders the dashboard.
func (m Model) View() string {
	width := max(m.width, 60)
	header := m.header(width)
	tabs := m.tabBar()
	footer := m.footer(width)
	room := m.room(header, tabs, footer)

	var body string
	switch m.tab {
	case tabOverview:
		body = m.overview(width)
	case tabSessions:
		body = m.sessionsView(width, room)
	case tabGuard:
		body = m.guardView(width, room)
	case tabGates:
		body = m.gatesView(width, room)
	case tabSkills:
		body = m.skillsView(width, room)
	}
	lines := strings.Split(body, "\n")
	offset := 0
	if m.tab == tabOverview {
		offset = min(m.sel[tabOverview], max(len(lines)-room, 0))
	}
	end := min(len(lines), offset+room)
	return header + "\n" + tabs + "\n\n" + strings.Join(lines[offset:end], "\n") + "\n" + footer
}

// room is the number of body lines that fit between the header and the footer.
func (m Model) room(header, tabs, footer string) int {
	return max(m.height-lipgloss.Height(header)-lipgloss.Height(tabs)-lipgloss.Height(footer)-2, 6)
}

// overviewLines is how far the overview can scroll.
func (m Model) overviewScroll() int {
	width := max(m.width, 60)
	lines := lipgloss.Height(m.overview(width))
	return max(lines-m.room(m.header(width), m.tabBar(), m.footer(width)), 0)
}

func (m Model) header(width int) string {
	brand := bold.Foreground(violet).Render("Claude") + bold.Foreground(cyan).Render("Forge") + muted.Render(" "+m.data.Version)
	var pills []string
	if m.data.Guard {
		pills = append(pills, pill.Foreground(emerald).Render("🔒 guard on"))
	} else {
		pills = append(pills, pill.Foreground(amber).Render("🟡 not set up: claudeforge install"))
	}
	if m.data.Catalog != "" {
		pills = append(pills, pill.Foreground(cyan).Render("📚 catalog "+m.data.Catalog))
	} else {
		pills = append(pills, pill.Foreground(amber).Render("📚 catalog off"))
	}
	pills = append(pills, pill.Foreground(violet).Render("🧠 history "+m.data.History))
	clock := m.updated.Format("15:04:05")
	if m.live {
		pills = append(pills, pill.Foreground(emerald).Render("● live "+clock))
	} else {
		pills = append(pills, pill.Foreground(grey).Render("⏸ paused "+clock))
	}
	right := strings.Join(pills, "")
	gap := width - lipgloss.Width(brand) - lipgloss.Width(right)
	if gap < 1 {
		return brand + "\n" + right
	}
	return brand + strings.Repeat(" ", gap) + right
}

func (m Model) tabBar() string {
	var parts []string
	for i, name := range tabNames {
		label := fmt.Sprintf("%d %s", i+1, name)
		if i == m.tab {
			parts = append(parts, tabOn.Render(label))
		} else {
			parts = append(parts, tabOff.Render(label))
		}
	}
	return strings.Join(parts, " ")
}

func (m Model) footer(width int) string {
	keys := map[int]string{
		tabOverview: "↑↓ scroll · d doctor · u update catalog",
		tabSessions: "↑↓ select · enter timeline · c continue in Claude Code",
		tabGuard:    "↑↓ select · f filter (all, blocked, asked)",
		tabGates:    "↑↓ select · g run the gate again",
		tabSkills:   "type to search · ↑↓ select · esc clear · ctrl+u update catalog",
	}[m.tab]
	common := "tab/←→ switch · r refresh · p pause · q quit"
	if m.tab == tabSkills {
		common = "tab switch · ctrl+c quit"
	}
	line := faint.Render(keys + "  │  " + common)
	if m.message != "" {
		line = fg(cyan).Render(m.message) + "   " + line
	}
	return line
}

func (m Model) overview(width int) string {
	t := m.data.Totals
	cols := 4
	if width < 100 {
		cols = 2
	}
	cardWidth := (width - (cols - 1)) / cols
	guardAccent, guardValue := emerald, "0 blocked"
	if t.Denied > 0 {
		guardAccent, guardValue = red, fmt.Sprintf("%d blocked", t.Denied)
	}
	saved, savedNote := "–", "nothing shortened yet"
	if t.SavedBefore > 0 {
		saved = fmt.Sprintf("%.0f%%", float64(t.SavedBefore-t.SavedAfter)*100/float64(t.SavedBefore))
		savedNote = fmt.Sprintf("%s → %s chars in %d outputs", humanInt(t.SavedBefore), humanInt(t.SavedAfter), t.Shortened)
	}
	cards := []string{
		card(cardWidth, "💬", "Sessions", humanInt(t.Sessions), fmt.Sprintf("%d prompts in %d days", t.Prompts, m.data.Days), violet),
		card(cardWidth, "⚡", "Tool calls", humanInt(t.Actions), fmt.Sprintf("%d failed", t.Failed), cyan),
		card(cardWidth, "🔒", "Guard", guardValue, fmt.Sprintf("%d asked for approval", t.Asked), guardAccent),
		card(cardWidth, "📉", "Output saved", saved, savedNote, emerald),
	}
	var rows []string
	for i := 0; i < len(cards); i += cols {
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, gapJoin(cards[i:min(i+cols, len(cards))])...))
	}

	half := (width - 1) / 2
	activity := m.activity(half - 4)
	tokens := m.tokens(half - 4)
	var middle, lower string
	if width >= 100 {
		middle = lipgloss.JoinHorizontal(lipgloss.Top, box(half, "📈 Activity, last 14 days", activity), " ", box(half, "💰 Tokens (from transcripts)", tokens))
		lower = lipgloss.JoinHorizontal(lipgloss.Top,
			box(half, "🔧 Tools Claude used", ranking(m.data.Tools, half-4, cyan, "No tool calls yet.")), " ",
			box(half, "📂 Projects", ranking(baseNames(m.data.Projects), half-4, violet, "No sessions yet.")))
	} else {
		middle = box(width, "📈 Activity, last 14 days", m.activity(width-4)) + "\n" + box(width, "💰 Tokens", m.tokens(width-4))
		lower = box(width, "🔧 Tools Claude used", ranking(m.data.Tools, width-4, cyan, "No tool calls yet.")) + "\n" +
			box(width, "📂 Projects", ranking(baseNames(m.data.Projects), width-4, violet, "No sessions yet."))
	}
	extras := ""
	if len(m.data.Agents) > 0 || len(m.data.Skills) > 0 {
		extras = "\n" + box(width, "🤖 Agents and skills used", ranking(append(append([]Count{}, m.data.Agents...), m.data.Skills...), width-4, emerald, ""))
	}
	return strings.Join(rows, "\n") + "\n" + middle + "\n" + lower + extras + "\n" + box(width, "🔬 Health", m.health())
}

func gapJoin(items []string) []string {
	var out []string
	for i, it := range items {
		if i > 0 {
			out = append(out, " ")
		}
		out = append(out, it)
	}
	return out
}

func baseNames(counts []Count) []Count {
	out := make([]Count, len(counts))
	for i, c := range counts {
		out[i] = Count{folderName(c.Name), c.N}
	}
	return out
}

// folderName is the last element of a path, or "unknown" when there is none.
func folderName(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || path == "?" || path == "." {
		return "unknown"
	}
	return filepath.Base(path)
}

// ModelName turns a model ID such as claude-opus-5-5 into Opus 5.5; other names pass through.
func ModelName(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "–"
	}
	suffix := ""
	if i := strings.Index(id, "["); i > 0 {
		id, suffix = id[:i], " "+id[i:]
	}
	parts := strings.Split(strings.TrimPrefix(id, "claude-"), "-")
	if !strings.HasPrefix(id, "claude-") || len(parts) < 2 {
		return id + suffix
	}
	var version []string
	for _, p := range parts[1:] {
		if len(p) > 2 { // a date stamp such as 20250929
			break
		}
		version = append(version, p)
	}
	return strings.ToUpper(parts[0][:1]) + parts[0][1:] + " " + strings.Join(version, ".") + suffix
}

func (m Model) activity(width int) string {
	if len(m.data.Daily) == 0 {
		return faint.Render("No activity recorded yet. Start a session with `claudeforge`.")
	}
	var sessions, actions, blocked []int
	totalBlocked := 0
	for _, d := range m.data.Daily {
		sessions = append(sessions, d.Sessions)
		actions = append(actions, d.Actions)
		blocked = append(blocked, d.Blocked)
		totalBlocked += d.Blocked
	}
	first, last := m.data.Daily[0].Date.Format("Jan 2"), m.data.Daily[len(m.data.Daily)-1].Date.Format("Jan 2")
	label := func(s string) string { return muted.Render(fmt.Sprintf("%-10s", s)) } // pad before styling
	lines := []string{
		label("sessions") + " " + sparkline(sessions, violet),
		label("tool calls") + " " + sparkline(actions, cyan),
	}
	if totalBlocked > 0 {
		lines = append(lines, label("blocked")+" "+sparkline(blocked, red))
	}
	span := len(m.data.Daily) * 2
	lines = append(lines, fmt.Sprintf("%-10s %s%s%s", "", faint.Render(first), strings.Repeat(" ", max(span-len(first)-len(last), 1)), faint.Render(last)))
	return strings.Join(lines, "\n")
}

func (m Model) tokens(width int) string {
	t := m.data.Totals
	input := t.In + t.CacheRead + t.CacheWrite
	if input+t.Out == 0 {
		return faint.Render("No token usage recorded yet.")
	}
	hit := 0.0
	if input > 0 {
		hit = float64(t.CacheRead) / float64(input)
	}
	gw := max(min(width-20, 30), 8)
	return strings.Join([]string{
		fmt.Sprintf("%s %s   %s %s", muted.Render("input"), bold.Render(humanInt(input)), muted.Render("output"), bold.Render(humanInt(t.Out))),
		fmt.Sprintf("%s %s   %s %s", muted.Render("cache read"), humanInt(t.CacheRead), muted.Render("cache write"), humanInt(t.CacheWrite)),
		muted.Render("cache hit ") + gauge(hit, gw, emerald),
	}, "\n")
}

func (m Model) health() string {
	if len(m.data.Health) == 0 {
		return faint.Render("Press r to run the checks.")
	}
	var lines []string
	for _, c := range m.data.Health {
		icon, colour := statusLook(c.Status)
		lines = append(lines, fmt.Sprintf("%s %s %s", icon, fg(colour).Render(fmt.Sprintf("%-20s", c.Name)), faint.Render(c.Detail)))
	}
	return strings.Join(lines, "\n")
}

// window returns the first index to show so that sel stays visible in rows lines.
func window(sel, total, rows int) int {
	if total <= rows {
		return 0
	}
	return min(max(sel-rows/2, 0), total-rows)
}

func (m Model) sessionsView(width, room int) string {
	sessions := m.sessions()
	if len(sessions) == 0 {
		return box(width, "💬 Sessions", faint.Render("No sessions recorded yet. Run `claudeforge` in a project; sessions appear here live."))
	}
	sel := m.sel[tabSessions]
	listRows := room - 6
	if m.timelineFor != "" {
		listRows = max(room/2-3, 4)
	}
	projectWidth := max(width-70, 14)
	head := faint.Render(fmt.Sprintf("  %-12s  %-*s  %-14s %7s %6s %4s %8s", "started", projectWidth, "project", "model", "prompts", "tools", "🔒", "tokens"))
	lines := []string{head}
	start := window(sel, len(sessions), listRows)
	for i := start; i < min(len(sessions), start+listRows); i++ {
		s := sessions[i]
		mark := "  "
		if s.Open && m.now().Sub(s.Started) < 6*time.Hour { // sessions killed without an end stay "open"
			mark = fg(emerald).Render("● ")
		}
		row := fmt.Sprintf("%-12s  %-*s  %-14s %7d %6d %4d %8s", ago(m.now(), s.Started), projectWidth, truncate(folderName(nonEmpty(s.Project, s.Cwd)), projectWidth),
			truncate(ModelName(s.Model), 14), s.Prompts, s.Actions, s.Blocked, humanInt(s.Tokens))
		if i == sel {
			row = selected.Render("▸ " + row)
		} else {
			row = mark + row
		}
		lines = append(lines, row)
	}
	s := sessions[min(sel, len(sessions)-1)]
	detail := fmt.Sprintf("📂 %s   🆔 %s", nonEmpty(s.Cwd, s.Project), s.ID)
	out := box(width, fmt.Sprintf("💬 Sessions (%d)", len(sessions)), strings.Join(lines, "\n")+"\n"+faint.Render(truncate(detail, width-6)))
	if m.timelineFor == s.ID {
		out += "\n" + box(width, "🧭 Timeline, newest first", m.timelineView(width-6, max(room-listRows-8, 3)))
	}
	return out
}

func (m Model) timelineView(width, rows int) string {
	if len(m.timeline) == 0 {
		return faint.Render("No tool calls recorded in this session.")
	}
	var lines []string
	for _, e := range m.timeline[:min(rows, len(m.timeline))] {
		icon, colour := outcomeLook(e.Outcome)
		target := e.Target
		if e.Agent != "" {
			target += " (" + e.Agent + ")"
		}
		// plain text is shortened before it is styled, so the row never wraps
		lines = append(lines, fmt.Sprintf("%s %s %s %s", icon, faint.Render(e.At.Local().Format("15:04:05")),
			fg(colour).Render(fmt.Sprintf("%-10s", truncate(e.Tool, 10))), truncate(target, max(width-24, 10))))
	}
	return strings.Join(lines, "\n")
}

func (m Model) guardView(width, room int) string {
	events := m.events()
	filters := []string{"", "denied", "asked"}
	names := map[string]string{"": "all", "denied": "blocked", "asked": "asked"}
	var chips []string
	for _, f := range filters {
		if f == m.guardFilter {
			chips = append(chips, tabOn.Render(names[f]))
		} else {
			chips = append(chips, tabOff.Render(names[f]))
		}
	}
	header := strings.Join(chips, " ") + "   " + faint.Render(fmt.Sprintf("%d blocked · %d asked in %d days", m.data.Totals.Denied, m.data.Totals.Asked, m.data.Days))
	if len(events) == 0 {
		return header + "\n\n" + box(width, "🔒 Guard decisions", faint.Render("Nothing blocked or asked yet. The guard checks every shell command and file write before it runs."))
	}
	sel := min(m.sel[tabGuard], len(events)-1)
	rows := max(room-12, 4)
	start := window(sel, len(events), rows)
	var lines []string
	for i := start; i < min(len(events), start+rows); i++ {
		e := events[i]
		icon, colour := outcomeLook(e.Outcome)
		row := truncate(fmt.Sprintf("%s %-12s %-8s %s", icon, ago(m.now(), e.At), e.Tool, e.Target), width-8)
		if i == sel {
			row = selected.Render(row)
		} else if e.Outcome == "denied" {
			row = fg(colour).Render(row)
		}
		lines = append(lines, row)
	}
	e := events[sel]
	why := lipgloss.NewStyle().Width(width - 6).Render(
		bold.Render("Command  ") + e.Target + "\n" +
			bold.Render("Reason   ") + nonEmpty(e.Reason, "–") + "\n" +
			bold.Render("When     ") + e.At.Local().Format("Mon Jan 2 15:04:05") + faint.Render("   tool "+e.Tool+agentNote(e.Agent)))
	return header + "\n\n" + box(width, "🔒 Guard decisions", strings.Join(lines, "\n")) + "\n" + box(width, "Why", why)
}

func agentNote(agent string) string {
	if agent == "" {
		return ""
	}
	return " · agent " + agent
}

func (m Model) gatesView(width, room int) string {
	if len(m.data.Gates) == 0 {
		return box(width, "✅ Quality gates", faint.Render("No gate runs yet. Ask Claude to run the quality gate, or run `claudeforge gate run` in a project."))
	}
	sel := min(m.sel[tabGates], len(m.data.Gates)-1)
	g := m.data.Gates[sel]
	listRows := max(room-len(g.Verdicts)-8, 2) // the selected project's verdicts always fit below
	start := window(sel, len(m.data.Gates), listRows)
	var lines []string
	for i := start; i < min(len(m.data.Gates), start+listRows); i++ {
		g := m.data.Gates[i]
		icon, colour, verdict := "✅", emerald, "production-ready"
		switch g.Ready {
		case 1:
			icon, colour, verdict = "❌", red, "a gate failed"
		case 2:
			icon, colour, verdict = "🟡", amber, "not fully verified"
		}
		row := fmt.Sprintf("%s %-30s %s  %s", icon, truncate(filepath.Base(g.Project), 30), fg(colour).Render(fmt.Sprintf("%-20s", verdict)), faint.Render(ago(m.now(), g.At)))
		if i == sel {
			row = selected.Render("▸") + " " + row
		} else {
			row = "  " + row
		}
		lines = append(lines, row)
	}
	if len(m.data.Gates) > listRows {
		lines = append(lines, faint.Render(fmt.Sprintf("  %d of %d projects · ↑↓ for more", listRows, len(m.data.Gates))))
	}
	var verdicts []string
	for _, v := range g.Verdicts {
		icon, colour := statusLook(v.Status)
		why := truncate(v.Why, max(width-6-40, 10))
		verdicts = append(verdicts, fmt.Sprintf("%s %-20s %s %s", icon, v.Label, fg(colour).Render(fmt.Sprintf("%-16s", v.Status)), faint.Render(why)))
	}
	return box(width, "✅ Quality gates by project", strings.Join(lines, "\n")) + "\n" +
		box(width, "📋 "+filepath.Base(g.Project)+"  "+faint.Render(g.Project), strings.Join(verdicts, "\n"))
}

func (m Model) skillsView(width, room int) string {
	intro := m.query.View()
	if m.data.Catalog == "" {
		intro += "\n" + fg(amber).Render("📚 The reviewed skill catalog is off: only your installed skills are searched. ") + faint.Render("ctrl+u downloads and reviews it.")
	}
	if len(m.results) == 0 {
		hint := "Describe what you want to do; the best skills appear as you type."
		if len(m.query.Value()) >= 2 {
			hint = "No skill matches yet. Try other words."
		}
		return intro + "\n\n" + faint.Render(hint)
	}
	sel := min(m.sel[tabSkills], len(m.results)-1)
	listWidth := width
	if width >= 110 {
		listWidth = width * 2 / 5
	}
	var lines []string
	rows := max(room-5, 4)
	start := window(sel, len(m.results), rows)
	for i := start; i < min(len(m.results), start+rows); i++ {
		s := m.results[i]
		badge := fg(emerald).Render("installed")
		if s.Kind != "native" {
			badge = fg(cyan).Render("library  ")
		}
		row := truncate(s.ID, listWidth-16)
		if i == sel {
			row = selected.Render("▸ " + row)
		} else {
			row = "  " + row
		}
		lines = append(lines, badge+" "+row)
	}
	list := box(listWidth, fmt.Sprintf("📚 %d matches", len(m.results)), strings.Join(lines, "\n"))
	s := m.results[sel]
	previewText := m.preview
	if m.previewFor != s.ID {
		previewText = s.Description
	}
	previewWidth := width
	if width >= 110 {
		previewWidth = width - listWidth - 1
	}
	wrapped := strings.Split(lipgloss.NewStyle().Width(previewWidth-6).Render(previewText), "\n")
	limit := max(rows-1, 4)
	if width < 110 {
		limit = max(room-len(lines)-8, 4)
	}
	if len(wrapped) > limit {
		wrapped = append(wrapped[:limit-1], faint.Render("… preview shortened"))
	}
	preview := box(previewWidth, "📄 "+s.ID, strings.Join(wrapped, "\n"))
	if width >= 110 {
		return intro + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, list, " ", preview)
	}
	return intro + "\n\n" + list + "\n" + preview
}

func nonEmpty(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

// ago says how long before now t was.
func ago(now, t time.Time) string {
	if t.IsZero() {
		return "–"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return t.Local().Format("Jan 2")
}
