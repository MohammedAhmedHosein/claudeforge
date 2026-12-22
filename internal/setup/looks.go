package setup

import (
	"encoding/json"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/ojson"
	"github.com/MohammedAhmedHosein/claudeforge/internal/settings"
)

// SpinnerVerbs are added to Claude Code's own while it works.
var SpinnerVerbs = []string{"Forging", "Tempering", "Hammering", "Annealing", "Quenching", "Smelting", "Riveting", "Polishing"}

// Tips join Claude Code's spinner tips, under the "ClaudeForge" label.
var Tips = []string{
	"Run `claudeforge ui` in a second terminal to watch guard decisions, gates and sessions live.",
	"Ask Claude to run the quality gate (`claudeforge gate run`) before calling work done.",
	"`claudeforge --resume` picks up an earlier conversation; `claudeforge ~/some/project` opens a project.",
	"`claudeforge catalog search <words>` finds a reviewed skill for anything the installed ones miss.",
	"Force-pushes to main, home-folder wipes and secret uploads are stopped by the guard before they run.",
	"Long test and build output is shortened with every error kept; the full output is saved.",
	"`claudeforge doctor` checks the whole setup in one go.",
}

// Looks are the Claude Code settings that make ClaudeForge visible in a session: a status line,
// spinner words and tips. They are added only where the user has none of their own (see
// settings.Desired.Defaults), and uninstall removes them again.
func Looks(noStatusLine, noSpinner bool) map[string]ojson.Value {
	out := map[string]ojson.Value{}
	if !noStatusLine {
		line := ojson.NewObject()
		line.Set("type", "command")
		line.Set("command", "claudeforge statusline")
		line.Set("padding", json.Number("0"))
		out["statusLine"] = line
	}
	if !noSpinner {
		verbs := ojson.NewObject()
		verbs.Set("mode", "append")
		verbs.Set("verbs", list(SpinnerVerbs))
		out["spinnerVerbs"] = verbs
		tips := ojson.NewObject()
		tips.Set("label", "ClaudeForge")
		tips.Set("tips", list(Tips))
		out["spinnerTipsOverride"] = tips
	}
	return out
}

func list(items []string) []ojson.Value {
	out := make([]ojson.Value, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

// lookNames reports the looks this install manages: "added" for ones new in this install,
// "in place" for ones an earlier install already added (a reinstall re-applies them).
func lookNames(c, prev *settings.Change) string {
	var added, kept []string
	for _, look := range []struct{ key, name string }{{"statusLine", "status line"}, {"spinnerVerbs", "spinner words and tips"}} {
		if _, ok := c.Values[look.key]; !ok {
			continue
		}
		if prev != nil {
			if _, before := prev.Values[look.key]; before {
				kept = append(kept, look.name)
				continue
			}
		}
		added = append(added, look.name)
	}
	var parts []string
	if len(added) > 0 {
		parts = append(parts, strings.Join(added, ", ")+" added")
	}
	if len(kept) > 0 {
		parts = append(parts, strings.Join(kept, ", ")+" in place")
	}
	return strings.Join(parts, "; ")
}
