package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	str "strings"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/ojson"
)

const user = `{
  "permissions": {
    "allow": [
      "Bash(git checkout *)"
    ],
    "ask": [
      "Bash(npm publish*)"
    ]
  },
  "theme": "dark",
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "say done"
          }
        ]
      }
    ]
  },
  "skillListingBudgetFraction": 0.02
}
`

var want = Desired{
	Permissions: map[string][]string{"ask": {"Bash(npm publish*)", "Bash(terraform apply*)"}, "deny": {"Bash(rm -rf ~)"}},
	Values:      map[string]ojson.Value{"skillListingBudgetFraction": json.Number("0.005")},
}

func load(t *testing.T, text string) *ojson.Object {
	t.Helper()
	v, err := ojson.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return v.(*ojson.Object)
}

func dump(t *testing.T, doc *ojson.Object) string {
	t.Helper()
	data, err := ojson.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestApplyThenRevertRestoresTheExactFile(t *testing.T) {
	doc := load(t, user)
	change, err := Apply(doc, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := change.Permissions["ask"]; len(got) != 1 || got[0] != "Bash(terraform apply*)" {
		t.Fatalf("a rule the user already had was recorded as ours: %v", got)
	}
	if err := Revert(doc, change); err != nil {
		t.Fatal(err)
	}
	if got := dump(t, doc); got != user {
		t.Fatalf("revert did not restore the file:\n%s", got)
	}
}

func TestApplyIsIdempotent(t *testing.T) {
	doc := load(t, user)
	first, _ := Apply(doc, want, nil)
	once := dump(t, doc)
	second, err := Apply(doc, want, first)
	if err != nil {
		t.Fatal(err)
	}
	if dump(t, doc) != once {
		t.Fatal("second apply changed the document")
	}
	stored, _ := json.Marshal(second)
	again, _ := json.Marshal(first)
	if string(stored) != string(again) {
		t.Fatalf("changes differ: %s vs %s", stored, again)
	}
}

func TestRevertLeavesValuesTheUserChangedAfterInstall(t *testing.T) {
	doc := load(t, user)
	change, _ := Apply(doc, want, nil)
	doc.Set("skillListingBudgetFraction", json.Number("0.03"))
	Revert(doc, change)
	if v, _ := doc.Get("skillListingBudgetFraction"); v.(json.Number) != "0.03" {
		t.Fatalf("user value was overwritten: %v", v)
	}
}

func TestEmptyFileGetsOnlyOurEntriesAndRevertsToEmpty(t *testing.T) {
	doc := ojson.NewObject()
	change, _ := Apply(doc, want, nil)
	Revert(doc, change)
	if doc.Len() != 0 {
		t.Fatalf("left behind: %s", dump(t, doc))
	}
}

func TestRefusesMalformedShapes(t *testing.T) {
	for _, text := range []string{`{"permissions": []}`, `{"permissions": {"ask": "x"}}`, `{"permissions": {"ask": [1]}}`} {
		if _, err := Apply(load(t, text), want, nil); err == nil {
			t.Errorf("accepted %s", text)
		}
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte("{bad"), 0o644)
	if _, err := Load(path); err == nil {
		t.Fatal("broken settings.json was accepted")
	}
	os.WriteFile(path, []byte("[]"), 0o644)
	if _, err := Load(path); err != ErrNotObject {
		t.Fatalf("got %v", err)
	}
}

func TestSaveKeepsFileMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte("{}"), 0o600)
	if err := Save(path, load(t, user)); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode changed to %v", info.Mode().Perm())
	}
}

func TestDefaultsFillOnlyMissingKeysAndRevertCleanly(t *testing.T) {
	parsed, err := ojson.Parse([]byte(`{"spinnerVerbs": {"mode": "replace", "verbs": ["Mine"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	doc := parsed.(*ojson.Object)
	line, _ := ojson.Parse([]byte(`{"type": "command", "command": "claudeforge statusline"}`))
	verbs, _ := ojson.Parse([]byte(`{"mode": "append", "verbs": ["Forging"]}`))
	want := Desired{Defaults: map[string]ojson.Value{"statusLine": line, "spinnerVerbs": verbs}}
	change, err := Apply(doc, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := ojson.Marshal(doc)
	if !str.Contains(string(got), `"claudeforge statusline"`) || !str.Contains(string(got), `"Mine"`) || str.Contains(string(got), "Forging") {
		t.Fatalf("defaults must fill gaps only: %s", got)
	}
	again, err := Apply(doc, want, change) // a reinstall keeps the same result
	if err != nil {
		t.Fatal(err)
	}
	if err := Revert(doc, again); err != nil {
		t.Fatal(err)
	}
	got, _ = ojson.Marshal(doc)
	if str.Contains(string(got), "statusLine") || !str.Contains(string(got), `"Mine"`) {
		t.Fatalf("revert should drop only what ClaudeForge added: %s", got)
	}
}

func TestDefaultsReclaimAnIdenticalLeftover(t *testing.T) {
	parsed, _ := ojson.Parse([]byte(`{"statusLine": {"type": "command", "command": "claudeforge statusline"}}`))
	doc := parsed.(*ojson.Object)
	line, _ := ojson.Parse([]byte(`{"type": "command", "command": "claudeforge statusline"}`))
	change, err := Apply(doc, Desired{Defaults: map[string]ojson.Value{"statusLine": line}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, owned := change.Values["statusLine"]; !owned {
		t.Fatal("an identical leftover should be claimed so uninstall removes it")
	}
	Revert(doc, change)
	if _, still := doc.Get("statusLine"); still {
		t.Fatal("revert left the reclaimed status line")
	}
}
