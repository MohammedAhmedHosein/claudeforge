package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// The ClaudeForge palette, shared with the logo, installers and GitHub profile.
var (
	violet  = lipgloss.Color("#A78BFA")
	violet2 = lipgloss.Color("#7C3AED")
	cyan    = lipgloss.Color("#22D3EE")
	emerald = lipgloss.Color("#10B981")
	amber   = lipgloss.Color("#F59E0B")
	red     = lipgloss.Color("#F87171")
	grey    = lipgloss.Color("#94A3B8")
	dimGrey = lipgloss.Color("#64748B")
	text    = lipgloss.Color("#E2E8F0")

	bold     = lipgloss.NewStyle().Bold(true)
	muted    = lipgloss.NewStyle().Foreground(grey)
	faint    = lipgloss.NewStyle().Foreground(dimGrey)
	heading  = lipgloss.NewStyle().Bold(true).Foreground(cyan)
	tabOn    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(violet2).Padding(0, 1)
	tabOff   = lipgloss.NewStyle().Foreground(grey).Padding(0, 1)
	selected = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#312E81")).Bold(true)
	panel    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#334155")).Padding(0, 1)
	pill     = lipgloss.NewStyle().Padding(0, 1)
)

func fg(c lipgloss.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }

// card is a KPI tile: an icon and label, a big value, and a note.
func card(width int, icon, label, value, note string, accent lipgloss.Color) string {
	inner := max(width-4, 10)
	text := inner - 2 // the panel's padding takes one column on each side
	body := lipgloss.JoinVertical(lipgloss.Left,
		muted.Render(truncate(icon+" "+label, text)),
		bold.Foreground(accent).Render(truncate(value, text)),
		faint.Render(truncate(note, text)),
	)
	return panel.Width(inner).BorderForeground(accent).Render(body)
}

// box is a titled panel of the given outer width.
func box(width int, title, body string) string {
	inner := max(width-4, 10)
	return panel.Width(inner).Render(heading.Render(title) + "\n" + body)
}

// bar draws n out of total as a horizontal bar.
func bar(n, total, width int, colour lipgloss.Color) string {
	if width < 1 {
		return ""
	}
	filled := 0
	if total > 0 {
		filled = n * width / total
		if n > 0 && filled == 0 {
			filled = 1
		}
	}
	return fg(colour).Render(strings.Repeat("█", filled)) + faint.Render(strings.Repeat("░", width-filled))
}

// gauge is a bar with a percentage after it.
func gauge(pct float64, width int, colour lipgloss.Color) string {
	n := int(pct*100 + 0.5)
	return bar(n, 100, width, colour) + " " + bold.Render(fmt.Sprintf("%d%%", n))
}

var sparks = []rune("▁▂▃▄▅▆▇█")

// sparkline draws values as block characters, each value repeated to fill width.
func sparkline(values []int, colour lipgloss.Color) string {
	top := 0
	for _, v := range values {
		top = max(top, v)
	}
	var b strings.Builder
	for _, v := range values {
		r := ' '
		if top > 0 {
			r = sparks[v*(len(sparks)-1)/top]
			if v == 0 {
				r = '·'
			}
		}
		b.WriteString(strings.Repeat(string(r), 2))
	}
	return fg(colour).Render(b.String())
}

// ranking lists counts with bars, longest name padded.
func ranking(counts []Count, width int, colour lipgloss.Color, empty string) string {
	if len(counts) == 0 {
		return faint.Render(empty)
	}
	counts = append([]Count(nil), counts...) // do not rename the caller's entries
	top, nameWidth := 0, 0
	for i := range counts {
		if strings.TrimSpace(counts[i].Name) == "" || counts[i].Name == "?" {
			counts[i].Name = "unnamed"
		}
	}
	for _, c := range counts {
		top = max(top, c.N)
		nameWidth = max(nameWidth, lipgloss.Width(c.Name))
	}
	nameWidth = min(nameWidth, max(width/2-2, 8))
	barWidth := max(width-nameWidth-10, 4)
	var lines []string
	for _, c := range counts {
		name := truncate(c.Name, nameWidth)
		lines = append(lines, fmt.Sprintf("%-*s %s %s", nameWidth, name, bar(c.N, top, barWidth, colour), muted.Render(humanInt(c.N))))
	}
	return strings.Join(lines, "\n")
}

func truncate(s string, width int) string {
	if width <= 1 || lipgloss.Width(s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

// humanInt prints 1234567 as 1.2M and 12345 as 12.3k.
func humanInt(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 10_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprintf("%d", n)
}

// outcomeLook is the icon and colour of a tool call's outcome.
func outcomeLook(outcome string) (string, lipgloss.Color) {
	switch outcome {
	case "denied":
		return "🔒", red
	case "asked":
		return "✋", amber
	case "failed":
		return "❌", red
	}
	return "✅", emerald
}

// statusLook is the icon and colour of a gate status or health check.
func statusLook(status string) (string, lipgloss.Color) {
	switch status {
	case "PASS", "ok":
		return "✅", emerald
	case "FAIL", "fail":
		return "❌", red
	case "NOT VERIFIED", "warn":
		return "🟡", amber
	}
	return "➖", dimGrey
}
