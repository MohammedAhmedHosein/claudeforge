package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// formerInstall is a ClaudeForge install as 0.2.x left it: data, a manifest, the plugin's helper in
// bin/, and a fake claude that still lists the old plugin and marketplace and logs what it is asked.
func formerInstall(t *testing.T) (o Options, log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake claude is a shell script")
	}
	dir := t.TempDir()
	former := filepath.Join(dir, ".claudeforge")
	os.MkdirAll(filepath.Join(former, "bin"), 0o700)
	os.WriteFile(filepath.Join(former, "forge.db"), []byte("data"), 0o600)
	os.WriteFile(filepath.Join(former, "manifest.json"), []byte(`{"version": "0.2.2"}`), 0o600)
	for _, f := range []string{"claudeforge", ".plugin-version", "install.log"} {
		os.WriteFile(filepath.Join(former, "bin", f), []byte("old"), 0o700)
	}
	log = filepath.Join(dir, "claude.log")
	claude := filepath.Join(dir, "claude")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\n" +
		"case \"$*\" in\n" +
		"  'plugin list --json') echo '[{\"id\": \"claudeforge@claudeforge\", \"enabled\": true}]' ;;\n" +
		"  'plugin marketplace list --json') echo '[{\"name\": \"claudeforge\", \"source\": \"github\", \"repo\": \"'\"${MARKET_REPO:-MohammedAhmedHosein/claudeforge}\"'\"}]' ;;\n" +
		"esac\n"
	os.WriteFile(claude, []byte(script), 0o755)
	o = Options{ClaudeDir: filepath.Join(dir, "claude-config"), ForgeHome: former, FormerHome: former, NewHome: filepath.Join(dir, ".steelgate"), Claude: claude, Out: &bytes.Buffer{}}
	os.MkdirAll(o.ClaudeDir, 0o700)
	os.WriteFile(filepath.Join(o.ClaudeDir, "settings.json"), []byte(`{"statusLine": {"type": "command", "command": "claudeforge statusline"}}`), 0o600)
	return o, log
}

func TestMigrateMovesAFormerInstall(t *testing.T) {
	o, log := formerInstall(t)
	if err := migrateAll(&o); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(o.NewHome, "forge.db")); err != nil || string(data) != "data" {
		t.Fatalf("the data did not move: %v", err)
	}
	if o.ForgeHome != o.NewHome {
		t.Errorf("the install would continue in %s", o.ForgeHome)
	}
	if target, err := os.Readlink(o.FormerHome); err != nil || target != o.NewHome {
		t.Errorf("the old path should link to the new folder for running sessions: %q %v", target, err)
	}
	// The old program is replaced by a link to the running one, for sessions opened before the move.
	if info, err := os.Lstat(filepath.Join(o.NewHome, "bin", "claudeforge")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("bin/claudeforge must become a link to Steelgate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(o.NewHome, "bin", ".plugin-version")); err != nil {
		t.Error("the launcher's state files are left alone")
	}
	if !strings.Contains(o.Out.(*bytes.Buffer).String(), "restart them") {
		t.Errorf("the user must be told to restart open sessions:\n%s", o.Out.(*bytes.Buffer).String())
	}
	calls, _ := os.ReadFile(log)
	for _, want := range []string{"plugin uninstall claudeforge@claudeforge --scope user --json", "plugin marketplace remove claudeforge"} {
		if !strings.Contains(string(calls), want) {
			t.Errorf("claude was not asked to %q:\n%s", want, calls)
		}
	}
	backups, _ := filepath.Glob(filepath.Join(o.NewHome, "backups", "*-before-rename"))
	if len(backups) != 1 {
		t.Errorf("expected one before-rename backup, found %v", backups)
	}

	// Running again changes nothing and asks Claude Code nothing.
	os.Remove(log)
	again := o
	again.ForgeHome = o.NewHome
	again.renamed = false // a new install starts fresh
	if err := migrateAll(&again); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("a second run must not touch Claude Code")
	}
}

func TestMigrateKeepsTheNewPluginsHelper(t *testing.T) {
	o, _ := formerInstall(t)
	os.MkdirAll(filepath.Join(o.NewHome, "bin"), 0o700)
	os.WriteFile(filepath.Join(o.NewHome, "bin", "steelgate"), []byte("new helper"), 0o700)
	if err := migrateAll(&o); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(o.NewHome, "bin", "steelgate")); err != nil || string(data) != "new helper" {
		t.Fatalf("the helper the new plugin downloaded was lost: %v", err)
	}
	if _, err := os.Stat(filepath.Join(o.NewHome, "forge.db")); err != nil {
		t.Fatal("the data did not move")
	}
}

func TestMigrateLeavesTwoDataFoldersAlone(t *testing.T) {
	o, _ := formerInstall(t)
	os.MkdirAll(o.NewHome, 0o700)
	os.WriteFile(filepath.Join(o.NewHome, "forge.db"), []byte("newer"), 0o600)
	if err := migrateAll(&o); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(o.NewHome, "forge.db")); string(data) != "newer" {
		t.Fatal("existing Steelgate data was overwritten")
	}
	if data, _ := os.ReadFile(filepath.Join(o.FormerHome, "forge.db")); string(data) != "data" {
		t.Fatal("the old data must stay where it is when both folders hold data")
	}
	if !strings.Contains(o.Out.(*bytes.Buffer).String(), "both hold data") {
		t.Errorf("the user must be told why nothing moved:\n%s", o.Out.(*bytes.Buffer).String())
	}
}

func TestMigrateDoesNothingForANewUser(t *testing.T) {
	dir := t.TempDir()
	o := Options{ClaudeDir: filepath.Join(dir, "c"), FormerHome: filepath.Join(dir, ".claudeforge"), NewHome: filepath.Join(dir, ".steelgate"), Claude: filepath.Join(dir, "no-claude"), Out: &bytes.Buffer{}}
	if err := migrateAll(&o); err != nil || o.Out.(*bytes.Buffer).Len() != 0 {
		t.Fatalf("nothing to migrate, yet: %v %q", err, o.Out.(*bytes.Buffer).String())
	}
}

func TestMigrateRefusesLinkedFolders(t *testing.T) {
	o, _ := formerInstall(t)
	elsewhere := t.TempDir()
	os.WriteFile(filepath.Join(elsewhere, "id_ed25519"), []byte("key"), 0o600)
	os.MkdirAll(o.NewHome, 0o700)
	os.Symlink(elsewhere, filepath.Join(o.NewHome, "bin"))
	if err := migrateAll(&o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(elsewhere, "id_ed25519")); err != nil {
		t.Fatal("a file behind a linked folder was moved")
	}
	if _, err := os.Stat(filepath.Join(o.FormerHome, "forge.db")); err != nil {
		t.Fatal("nothing should move when a folder is a link")
	}
	if !strings.Contains(o.Out.(*bytes.Buffer).String(), "not a plain folder") {
		t.Errorf("the user must be told why nothing moved:\n%s", o.Out.(*bytes.Buffer).String())
	}
}

func TestMigrateNeedsClaudeForgeData(t *testing.T) {
	o, _ := formerInstall(t)
	os.Remove(filepath.Join(o.FormerHome, "forge.db"))
	os.Remove(filepath.Join(o.FormerHome, "manifest.json"))
	if err := migrateAll(&o); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(o.NewHome); err == nil {
		t.Fatal("a folder without ClaudeForge's data must not be moved")
	}
}

func TestCopyNewNeverWritesThroughALink(t *testing.T) {
	dir := t.TempDir()
	src, victim, link := filepath.Join(dir, "src"), filepath.Join(dir, "victim"), filepath.Join(dir, "steelgate")
	os.WriteFile(src, []byte("program"), 0o755)
	os.Symlink(victim, link) // dangling
	if err := copyNew(src, link); err == nil {
		t.Fatal("copying onto an existing link must fail")
	}
	if _, err := os.Stat(victim); err == nil {
		t.Fatal("the copy went through the link")
	}
}

// migrateAll runs the rename steps in Install's order, without installing the new plugin.
func migrateAll(o *Options) error {
	if err := o.migrateData(); err != nil {
		return err
	}
	before, _ := os.ReadFile(filepath.Join(o.ClaudeDir, "settings.json"))
	o.retireFormerPlugin(before)
	o.finishRename()
	return nil
}

// With CLAUDEFORGE_HOME (or after a rollback and a new upgrade) there is no folder to move, yet the
// old plugin must still go, or every hook runs twice.
func TestOldPluginGoesEvenWithoutAFolderToMove(t *testing.T) {
	o, log := formerInstall(t)
	o.NewHome = o.FormerHome // CLAUDEFORGE_HOME becomes STEELGATE_HOME
	os.WriteFile(filepath.Join(o.ClaudeDir, "settings.json"), []byte(`{"enabledPlugins": {"claudeforge@claudeforge": true}}`), 0o600)
	if err := migrateAll(&o); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "plugin uninstall claudeforge@claudeforge") {
		t.Fatalf("the old plugin must be removed:\n%s", calls)
	}
	if _, err := os.Stat(filepath.Join(o.FormerHome, "forge.db")); err != nil {
		t.Fatal("the data must stay where CLAUDEFORGE_HOME points")
	}
}

// Another Claude Code project is also called ClaudeForge: its marketplace and plugin are not ours.
func TestAnotherProjectsClaudeForgeIsLeftAlone(t *testing.T) {
	o, log := formerInstall(t)
	t.Setenv("MARKET_REPO", "someone-else/ClaudeForge")
	if err := migrateAll(&o); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(log)
	if strings.Contains(string(calls), "uninstall") || strings.Contains(string(calls), "marketplace remove") {
		t.Fatalf("another project's plugin or marketplace was removed:\n%s", calls)
	}
}

func TestAliasReplacesOnlyTheOldClaudeForge(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell scripts")
	}
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	os.MkdirAll(bin, 0o755)
	old := filepath.Join(bin, "claudeforge")
	os.WriteFile(old, []byte("#!/bin/sh\necho 'claudeforge 0.2.2 (20dbf4f, 2026-12-22T11:01:27Z)'\n"), 0o755)
	o := Options{Home: home, Out: &bytes.Buffer{}}
	o.aliasOldCommand()
	if info, err := os.Lstat(old); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the old ClaudeForge must become another name for steelgate: %v", err)
	}
	if data, _ := os.ReadFile(old + ".previous"); !strings.Contains(string(data), "claudeforge 0.2.2") {
		t.Fatal("the old program must be kept as claudeforge.previous")
	}

	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, ".local", "bin"), 0o755)
	unrelated := filepath.Join(other, ".local", "bin", "claudeforge")
	os.WriteFile(unrelated, []byte("#!/bin/sh\necho 'ClaudeForge 1.4 (CLAUDE.md generator)'\n"), 0o755)
	(&Options{Home: other, Out: &bytes.Buffer{}}).aliasOldCommand()
	if info, err := os.Lstat(unrelated); err != nil || !info.Mode().IsRegular() {
		t.Fatal("a different program named claudeforge must be left alone")
	}
}
