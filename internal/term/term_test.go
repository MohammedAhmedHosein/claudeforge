package term

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestPlainWhenNotATerminal(t *testing.T) {
	var b bytes.Buffer
	p := New(&b, env(nil))
	if p.Fancy || p.Emoji || p.Colour {
		t.Fatalf("a buffer is not a terminal: %+v", p)
	}
	p.Logo("1.2.3", "tagline")
	p.Step(Package, "Installed", "claudeforge %s", "1.2.3")
	p.Good("ready")
	p.Warn("careful")
	p.Bad("broken")
	p.Hint("claudeforge ui", "dashboard")
	want := "ClaudeForge 1.2.3: tagline\nInstalled: claudeforge 1.2.3\nready\nwarning: careful\nerror: broken\n  claudeforge ui  dashboard\n"
	if b.String() != want {
		t.Fatalf("plain output:\n%q\nwant\n%q", b.String(), want)
	}
}

func TestFancyHasIconsColourAndAlignedLabels(t *testing.T) {
	var b bytes.Buffer
	p := New(&b, env(map[string]string{"CLAUDEFORGE_STYLE": "fancy"}))
	p.Step(Package, "Installed", "x")
	p.Step(Lock, "Verified", "y")
	out := b.String()
	for _, want := range []string{"📦", "🔐", "\x1b[1mInstalled   \x1b[0m", "\x1b[1mVerified    \x1b[0m"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
}

func TestNoColourKeepsIcons(t *testing.T) {
	var b bytes.Buffer
	p := New(&b, env(map[string]string{"CLAUDEFORGE_STYLE": "fancy", "NO_COLOR": "1"}))
	p.Good("done")
	if strings.Contains(b.String(), "\x1b[") || !strings.Contains(b.String(), "✅") {
		t.Fatalf("NO_COLOR output: %q", b.String())
	}
}

func TestLogoLinesLineUp(t *testing.T) {
	for i := range logoClaude {
		if utf8.RuneCountInString(logoClaude[i]) != 18 || utf8.RuneCountInString(logoForge[i]) != 15 {
			t.Fatalf("logo line %d is ragged: %q %q", i, logoClaude[i], logoForge[i])
		}
	}
}

func TestIconsAreSingleWideCharacters(t *testing.T) {
	for _, i := range []Icon{OK, Fail, Warn, Search, Download, Lock, Package, Plugin, Backup, Store, Shield, Unlock, Broom, Rewind, Update, Party, Wave, Rocket, Folder, Branch, Books, Brain, Link, Computer, Tag, Doctor, Tools, Sparkle, Hammer} {
		if utf8.RuneCountInString(i.Emoji) != 1 {
			t.Errorf("%q has %d runes; a variation selector would break alignment", i.Emoji, utf8.RuneCountInString(i.Emoji))
		}
	}
}

func TestHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	if got := Home(filepath.Join(home, ".claude", "settings.json")); got != filepath.Join("~", ".claude", "settings.json") {
		t.Fatalf("Home = %q", got)
	}
	if got := Home("/elsewhere/x"); got != "/elsewhere/x" {
		t.Fatalf("Home outside = %q", got)
	}
}

func TestCleanDropsControlCharacters(t *testing.T) {
	if got := Clean("a\x1b]52;c;eA==\x07b\nc\u202ed", 0, true); got != "a]52;c;eA==b\ncd" {
		t.Fatalf("multiline: %q", got)
	}
	if got := Clean("a\nb", 0, false); got != "ab" {
		t.Fatalf("one line: %q", got)
	}
	if got := Clean("abcdef", 3, false); got != "abc…" {
		t.Fatalf("shortened: %q", got)
	}
}
