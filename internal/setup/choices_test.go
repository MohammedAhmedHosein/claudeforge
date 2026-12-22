package setup

import (
	"encoding/json"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/ojson"
	"github.com/MohammedAhmedHosein/claudeforge/internal/settings"
)

func docWith(t *testing.T, text string) *ojson.Object {
	t.Helper()
	v, err := ojson.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return v.(*ojson.Object)
}

func added(keys ...string) *settings.Change {
	c := &settings.Change{Values: map[string]settings.ValueChange{}}
	for _, k := range keys {
		c.Values[k] = settings.ValueChange{Old: json.RawMessage("null"), New: json.RawMessage(`{}`)}
	}
	return c
}

func TestResolveChoices(t *testing.T) {
	none := Choices{}
	cases := []struct {
		name     string
		explicit *Choices
		prev     *Manifest
		doc      string
		want     Choices
	}{
		{"first install gets everything", nil, nil, `{}`, AllChoices},
		{"explicit choices win", &none, &Manifest{Choices: &AllChoices}, `{}`, none},
		{"an update keeps the saved choices", nil, &Manifest{Choices: &Choices{Rules: false, StatusLine: true, Spinner: false}, Settings: added("statusLine")},
			`{"statusLine": {}}`, Choices{StatusLine: true}},
		{"a 0.1.x manifest means everything", nil, &Manifest{}, `{}`, AllChoices},
		{"a status line deleted by hand stays off", nil, &Manifest{Choices: &AllChoices, Settings: added("statusLine", "spinnerVerbs", "spinnerTipsOverride")},
			`{"spinnerVerbs": {}, "spinnerTipsOverride": {}}`, Choices{Rules: true, Spinner: true}},
		{"deleting either spinner key turns the spinner off", nil, &Manifest{Choices: &AllChoices, Settings: added("statusLine", "spinnerVerbs", "spinnerTipsOverride")},
			`{"statusLine": {}, "spinnerVerbs": {}}`, Choices{Rules: true, StatusLine: true}},
		{"a key the user owned before is not counted as deleted", nil, &Manifest{Choices: &AllChoices, Settings: &settings.Change{Values: map[string]settings.ValueChange{
			"statusLine": {Old: json.RawMessage(`{"command": "mine"}`), New: json.RawMessage(`{}`)}}}}, `{}`, AllChoices},
	}
	for _, c := range cases {
		if got := resolveChoices(c.explicit, c.prev, docWith(t, c.doc)); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestOlderClaudeGetsNoStatusLineButKeepsTheChoice(t *testing.T) {
	if got := supported(AllChoices, "2.1.300"); got.StatusLine || got.Spinner || !got.Rules {
		t.Fatalf("2.1.300: %+v", got)
	}
	if got := supported(AllChoices, MinLooksClaude); got != AllChoices {
		t.Fatalf("%s: %+v", MinLooksClaude, got)
	}
	if got := supported(AllChoices, ""); got != AllChoices {
		t.Fatalf("unknown version: %+v", got)
	}
}

func TestLookNamesSaysAddedOnlyForNewLooks(t *testing.T) {
	now := added("statusLine", "spinnerVerbs", "spinnerTipsOverride")
	if got := lookNames(now, nil); got != "status line, spinner words and tips added" {
		t.Fatalf("first install: %q", got)
	}
	if got := lookNames(now, added("statusLine", "spinnerVerbs", "spinnerTipsOverride")); got != "status line, spinner words and tips in place" {
		t.Fatalf("reinstall: %q", got)
	}
	if got := lookNames(now, added("statusLine")); got != "spinner words and tips added; status line in place" {
		t.Fatalf("mixed: %q", got)
	}
	if got := lookNames(added(), nil); got != "" {
		t.Fatalf("none: %q", got)
	}
}
