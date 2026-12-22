package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/settings"
)

func TestLooksSurviveASaveAndRevertCleanly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	original := "{\n  \"theme\": \"dark\"\n}\n"
	os.WriteFile(path, []byte(original), 0o644)
	doc, _ := settings.Load(path)
	change, err := settings.Apply(doc, settings.Desired{Defaults: Looks(false, false)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	settings.Save(path, doc)
	doc, _ = settings.Load(path)
	// the manifest stores the change indented, as an install does
	saved, _ := json.MarshalIndent(change, "", "  ")
	change = &settings.Change{}
	json.Unmarshal(saved, change)
	if err := settings.Revert(doc, change); err != nil {
		t.Fatal(err)
	}
	settings.Save(path, doc)
	if after, _ := os.ReadFile(path); string(after) != original {
		t.Fatalf("not restored:\n%s", after)
	}
}
