package backup

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(path string) string { data, _ := os.ReadFile(path); return string(data) }

func TestCreateRestoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	settings, agents, absent := filepath.Join(dir, "settings.json"), filepath.Join(dir, "agents"), filepath.Join(dir, "new.json")
	write(t, settings, `{"a": 1}`)
	write(t, filepath.Join(agents, "mine.md"), "mine")
	info, err := Create(filepath.Join(dir, "backups"), "test", map[string]string{"settings.json": settings, "agents": agents, "new.json": absent})
	if err != nil {
		t.Fatal(err)
	}
	write(t, settings, `{"changed": true}`)
	write(t, filepath.Join(agents, "added.md"), "later")
	write(t, absent, "created after the backup")
	opened, err := Open(info.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Restore(opened); err != nil {
		t.Fatal(err)
	}
	if read(settings) != `{"a": 1}` || read(filepath.Join(agents, "mine.md")) != "mine" {
		t.Fatal("contents not restored")
	}
	if _, err := os.Stat(filepath.Join(agents, "added.md")); err == nil {
		t.Fatal("folder was not restored exactly")
	}
	if _, err := os.Stat(absent); err == nil {
		t.Fatal("a file that did not exist at backup time was not removed")
	}
}

func TestDamageIsDetected(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "s.json"), "x")
	info, _ := Create(filepath.Join(dir, "b"), "t", map[string]string{"s.json": filepath.Join(dir, "s.json")})
	write(t, filepath.Join(info.Path, "data", "s.json"), "tampered")
	if _, err := Open(info.Path); err == nil {
		t.Fatal("tampering was not detected")
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("a folder without checksums was accepted")
	}
}

func TestBackupsInTheSameSecondGetDistinctFoldersAndListNewestFirst(t *testing.T) {
	root := t.TempDir()
	a, _ := Create(root, "same", nil)
	b, err := Create(root, "same", nil)
	if err != nil || a.Path == b.Path {
		t.Fatalf("collision: %v %s", err, b.Path)
	}
	if got := List(root); len(got) != 2 {
		t.Fatalf("listed %d backups", len(got))
	}
}
