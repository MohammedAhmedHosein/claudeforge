// Package term styles what steelgate prints for people: a logo, icons, colour and aligned steps.
//
// Styling is on only for a terminal. Output to a file or pipe stays plain text, and so does a
// terminal with TERM=dumb. NO_COLOR keeps the icons and drops colour. Old Windows consoles get
// colour-free text with simple markers because they cannot draw emoji. STEELGATE_STYLE=plain
// or =fancy overrides the detection.
package term

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

// Icon is an emoji with a plain-text stand-in.
type Icon struct{ Emoji, Plain string }

// Icons used across steelgate. Each emoji is a single wide character (no variation selector),
// so columns stay aligned in every common terminal.
var (
	OK       = Icon{"✅", "ok"}
	Fail     = Icon{"❌", "x"}
	Warn     = Icon{"🟡", "!"}
	Search   = Icon{"🔍", "-"}
	Download = Icon{"📥", "-"}
	Lock     = Icon{"🔐", "-"}
	Package  = Icon{"📦", "-"}
	Plugin   = Icon{"🧩", "-"}
	Backup   = Icon{"💾", "-"}
	Store    = Icon{"🏪", "-"}
	Shield   = Icon{"🔒", "-"}
	Unlock   = Icon{"🔓", "-"}
	Broom    = Icon{"🧹", "-"}
	Rewind   = Icon{"⏪", "-"}
	Update   = Icon{"🔄", "-"}
	Party    = Icon{"🎉", "*"}
	Wave     = Icon{"👋", "*"}
	Rocket   = Icon{"🚀", "*"}
	Folder   = Icon{"📂", "-"}
	Branch   = Icon{"🌿", "-"}
	Books    = Icon{"📚", "-"}
	Brain    = Icon{"🧠", "-"}
	Link     = Icon{"🔗", "-"}
	Computer = Icon{"💻", "-"}
	Tag      = Icon{"🔖", "-"}
	Doctor   = Icon{"🔬", "-"}
	Tools    = Icon{"🧰", "-"}
	Sparkle  = Icon{"✨", "*"}
	Hammer   = Icon{"🔨", "-"}
)

// Colours from the Steelgate palette (xterm-256 codes): violet, cyan, emerald, amber, red.
const (
	Violet  = "141"
	Cyan    = "45"
	Emerald = "42"
	Amber   = "214"
	Red     = "203"
	Grey    = "245"
)

// Printer writes styled lines to one writer.
type Printer struct {
	w      io.Writer
	Fancy  bool // a terminal: logo, layout and icons
	Emoji  bool // the terminal can draw emoji
	Colour bool
}

// New detects what w can show. getenv may be nil.
func New(w io.Writer, getenv func(string) string) *Printer {
	if getenv == nil {
		getenv = os.Getenv
	}
	p := &Printer{w: w}
	switch getenv("STEELGATE_STYLE") {
	case "plain":
		return p
	case "fancy":
		p.Fancy, p.Emoji, p.Colour = true, true, getenv("NO_COLOR") == ""
		return p
	}
	if !isTerminal(w) || getenv("TERM") == "dumb" {
		return p
	}
	p.Fancy = true
	modern := runtime.GOOS != "windows" || getenv("WT_SESSION") != "" || getenv("TERM_PROGRAM") != "" || getenv("ConEmuANSI") == "ON"
	p.Emoji = modern
	p.Colour = modern && getenv("NO_COLOR") == ""
	return p
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Writer is where the printer writes.
func (p *Printer) Writer() io.Writer { return p.w }

// Paint wraps s in a 256-colour foreground when colour is on.
func (p *Printer) Paint(colour, s string) string {
	if !p.Colour || s == "" {
		return s
	}
	return "\x1b[38;5;" + colour + "m" + s + "\x1b[0m"
}

// Bold makes s bold when colour is on.
func (p *Printer) Bold(s string) string {
	if !p.Colour || s == "" {
		return s
	}
	return "\x1b[1m" + s + "\x1b[0m"
}

// Dim greys s out when colour is on.
func (p *Printer) Dim(s string) string { return p.Paint(Grey, s) }

// Glyph returns the icon as it should appear in this terminal, with a trailing gap.
func (p *Printer) Glyph(i Icon) string {
	if p.Emoji {
		return i.Emoji + " "
	}
	return i.Plain + " "
}

var logoSteel = [3]string{"╔═╗┌┬┐┌─┐┌─┐┬  ", "╚═╗ │ ├┤ ├┤ │  ", "╚═╝ ┴ └─┘└─┘┴─┘"}
var logoGate = [3]string{"┌─┐┌─┐┌┬┐┌─┐", "│ ┬├─┤ │ ├┤ ", "└─┘┴ ┴ ┴ └─┘"}

// Wordmark is the STEELGATE logo, three lines of "Steel" (violet) and "gate" (cyan). Every screen
// that shows the logo draws it from here, so a rename changes it everywhere.
func Wordmark() (steel, gate [3]string) { return logoSteel, logoGate }

// Logo prints the Steelgate wordmark with a version and a tagline beside it. Plain output gets
// a single title line instead.
func (p *Printer) Logo(version, tagline string) {
	if !p.Fancy {
		fmt.Fprintf(p.w, "Steelgate %s: %s\n", version, tagline)
		return
	}
	side := [3]string{"", p.Bold(p.Paint(Cyan, version)), p.Dim(tagline)}
	fmt.Fprintln(p.w)
	for i := range logoSteel {
		line := "  " + p.Paint(Violet, logoSteel[i]) + p.Paint(Cyan, logoGate[i])
		if side[i] != "" {
			line += "   " + side[i]
		}
		fmt.Fprintln(p.w, strings.TrimRight(line, " "))
	}
	fmt.Fprintln(p.w)
}

// Title prints a heading line with an icon.
func (p *Printer) Title(icon Icon, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !p.Fancy {
		fmt.Fprintln(p.w, msg)
		return
	}
	fmt.Fprintf(p.w, "  %s %s\n", p.Glyph(icon), p.Bold(msg))
}

// Step prints one aligned progress line: icon, label, detail.
func (p *Printer) Step(icon Icon, label, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !p.Fancy {
		fmt.Fprintf(p.w, "%s: %s\n", label, msg)
		return
	}
	fmt.Fprintf(p.w, "  %s %s %s\n", p.Glyph(icon), p.Bold(fmt.Sprintf("%-12s", label)), msg)
}

// Good, Warn and Bad print an outcome line in green, amber or red.
func (p *Printer) Good(format string, args ...any) { p.outcome(OK, Emerald, "", format, args...) }
func (p *Printer) Warn(format string, args ...any) {
	p.outcome(Warn, Amber, "warning: ", format, args...)
}
func (p *Printer) Bad(format string, args ...any) { p.outcome(Fail, Red, "error: ", format, args...) }

// Celebrate prints a final success line with a party icon.
func (p *Printer) Celebrate(format string, args ...any) {
	p.outcome(Party, Emerald, "", format, args...)
}

func (p *Printer) outcome(icon Icon, colour, plainPrefix, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !p.Fancy {
		fmt.Fprintln(p.w, plainPrefix+msg)
		return
	}
	fmt.Fprintf(p.w, "  %s %s\n", p.Glyph(icon), p.Bold(p.Paint(colour, msg)))
}

// Hint prints a suggested command with what it does, aligned in a column.
func (p *Printer) Hint(command, text string) {
	if !p.Fancy {
		fmt.Fprintf(p.w, "  %s  %s\n", command, text)
		return
	}
	arrow := "->"
	if p.Emoji {
		arrow = "➜"
	}
	fmt.Fprintf(p.w, "     %s %s %s\n", p.Paint(Violet, arrow), p.Paint(Cyan, fmt.Sprintf("%-28s", command)), p.Dim(text))
}

// Note prints an indented detail line under a step.
func (p *Printer) Note(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !p.Fancy {
		fmt.Fprintln(p.w, "  "+msg)
		return
	}
	fmt.Fprintln(p.w, "     "+p.Dim(msg))
}

// Blank prints an empty line in a terminal (plain output stays compact).
func (p *Printer) Blank() {
	if p.Fancy {
		fmt.Fprintln(p.w)
	}
}

// Home shortens a path under the home folder to ~/..., for display only.
func Home(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if rel, err := filepath.Rel(home, path); err == nil && !strings.HasPrefix(rel, "..") {
		return "~" + string(filepath.Separator) + rel
	}
	return path
}

// Clean removes control characters (escape sequences in third-party text could drive the
// terminal) and keeps newlines and tabs when multiline is true. n > 0 shortens the result to n
// characters with an ellipsis.
func Clean(s string, n int, multiline bool) string {
	var b strings.Builder
	count := 0
	for _, r := range s {
		if (r == '\n' || r == '\t') && multiline {
			b.WriteRune(r)
			continue
		}
		// control characters, and invisible format characters (zero-width, bidi, tag characters)
		// that a model would read but a person cannot see
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			continue
		}
		if n > 0 && count == n {
			b.WriteRune('…')
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}
