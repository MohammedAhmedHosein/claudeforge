package setup

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/MohammedAhmedHosein/steelgate/internal/backup"
	"github.com/MohammedAhmedHosein/steelgate/internal/term"
)

// Steelgate was called ClaudeForge before 0.3.0; these are the names an install from then uses.
const (
	FormerMarketplace = "claudeforge"
	FormerPluginID    = "claudeforge@claudeforge"
)

// formerPrograms are the copies of the old program ClaudeForge's plugin launcher kept in <home>/bin.
// Its other files there (.plugin-version, install.log) share names with the new launcher's and are
// left alone.
var formerPrograms = []string{"claudeforge", "claudeforge.exe", "claudeforge.previous", "claudeforge.exe.previous"}

// migrate moves an install made under the former name, ClaudeForge, before the normal install
// runs: it backs up, removes the old plugin and marketplace from Claude Code (so their hooks stop
// before the data moves), moves the data folder and gives the program its new name. Each step
// looks first, so running it again changes nothing.
func (o *Options) migrate() error {
	if o.FormerHome == "" || o.NewHome == "" || samePath(o.FormerHome, o.NewHome) {
		return nil
	}
	// A real folder holding ClaudeForge's data, not the link an earlier move left; without it there
	// is nothing to move, and Claude Code is not asked about the old plugin (that takes a few seconds).
	info, err := os.Lstat(o.FormerHome)
	formerData := err == nil && info.IsDir() && (regularFile(filepath.Join(o.FormerHome, "forge.db")) || regularFile(filepath.Join(o.FormerHome, "manifest.json")))
	if !formerData {
		o.renameSelf()
		return nil
	}
	formerPlugin, formerMarketplace := o.formerPluginState()
	o.step(term.Sparkle, "Renamed", "ClaudeForge is now Steelgate: moving your install over")
	saved, err := backup.Create(filepath.Join(o.FormerHome, "backups"), "before-rename", backup.Defaults(o.ClaudeDir, o.FormerHome))
	if err != nil {
		return fmt.Errorf("backup failed, nothing was changed: %v", err)
	}
	o.step(term.Backup, "Backed up", "your Claude Code settings to %s", term.Home(saved.Path))
	if formerPlugin {
		if _, err := o.claude("plugin", "uninstall", FormerPluginID, "--scope", "user", "--json"); err != nil {
			o.step(term.Warn, "Old plugin", "could not remove %s (%v): run `claude plugin uninstall %s`", FormerPluginID, err, FormerPluginID)
		} else {
			o.step(term.Broom, "Removed", "the old %s plugin", FormerPluginID)
		}
	}
	if formerMarketplace {
		if _, err := o.claude("plugin", "marketplace", "remove", FormerMarketplace); err != nil {
			o.step(term.Warn, "Old plugin", "could not remove the %s marketplace (%v): run `claude plugin marketplace remove %s`", FormerMarketplace, err, FormerMarketplace)
		} else {
			o.step(term.Broom, "Removed", "the old %s marketplace", FormerMarketplace)
		}
	}
	if err := moveHome(o.FormerHome, o.NewHome); err != nil {
		// Steelgate keeps reading the old folder (env.ForgeHome falls back to it); the next
		// install tries the move again.
		o.step(term.Warn, "Data", "left in %s for now: %v", term.Home(o.FormerHome), err)
		o.ForgeHome = o.FormerHome
	} else {
		o.step(term.Folder, "Moved", "%s to %s", term.Home(o.FormerHome), term.Home(o.NewHome))
		o.ForgeHome = o.NewHome
	}
	o.renameSelf()
	o.bridgeOldLauncher()
	o.step(term.Warn, "Restart", "open Claude Code sessions still run the old plugin: restart them to use Steelgate's")
	return nil
}

// bridgeOldLauncher leaves a `claudeforge` program where ClaudeForge's plugin launcher looks
// (<home>/bin), pointing at Steelgate: sessions opened before the move keep their guard until they
// restart, also when the old program was never on PATH (plugin-only installs).
func (o *Options) bridgeOldLauncher() {
	self, err := os.Executable()
	if err != nil {
		return
	}
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}
	bin := filepath.Join(o.ForgeHome, "bin")
	if info, err := os.Lstat(bin); err != nil || !info.IsDir() {
		return // no helper folder, or a link: leave it alone
	}
	name := "claudeforge"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(bin, name)
	if _, err := os.Lstat(target); err == nil {
		return
	}
	if runtime.GOOS == "windows" {
		copyNew(self, target)
		return
	}
	os.Symlink(self, target)
}

// formerPluginState reports whether Claude Code still has ClaudeForge's plugin and marketplace.
func (o *Options) formerPluginState() (plugin, marketplace bool) {
	if out, err := o.claude("plugin", "list", "--json"); err == nil {
		var list []PluginStatus
		if lastJSON(out, &list) == nil {
			for _, p := range list {
				plugin = plugin || p.ID == FormerPluginID
			}
		}
	}
	if out, err := o.claude("plugin", "marketplace", "list", "--json"); err == nil {
		var list []struct {
			Name string `json:"name"`
		}
		if lastJSON(out, &list) == nil {
			for _, m := range list {
				marketplace = marketplace || m.Name == FormerMarketplace
			}
		}
	}
	return plugin, marketplace
}

// moveHome moves the data folder. The new folder may already exist holding only bin/, the helper
// the new plugin downloads at its first session; that helper is kept. Anything more means both
// folders hold data, which is left for the user to settle. On macOS and Linux the old path becomes
// a link to the new one, so sessions started before the move keep working.
func moveHome(from, to string) error {
	// Links are never followed: a linked folder could send the files below somewhere else.
	for _, dir := range []string{to, filepath.Join(to, "bin"), filepath.Join(from, "bin")} {
		if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
			return fmt.Errorf("%s is not a plain folder", term.Home(dir))
		}
	}
	if entries, err := os.ReadDir(to); err == nil {
		for _, e := range entries {
			if e.Name() != "bin" {
				return fmt.Errorf("%s already holds Steelgate data", term.Home(to))
			}
		}
		helpers, _ := os.ReadDir(filepath.Join(to, "bin"))
		for _, h := range helpers {
			if !h.Type().IsRegular() {
				return fmt.Errorf("%s holds something other than plain files", term.Home(filepath.Join(to, "bin")))
			}
		}
		if err := os.MkdirAll(filepath.Join(from, "bin"), 0o700); err != nil {
			return err
		}
		for _, h := range helpers {
			if err := os.Rename(filepath.Join(to, "bin", h.Name()), filepath.Join(from, "bin", h.Name())); err != nil {
				return err
			}
		}
		if err := os.RemoveAll(to); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	for _, name := range formerPrograms {
		if path := filepath.Join(to, "bin", name); regularFile(path) {
			os.Remove(path)
		}
	}
	if runtime.GOOS != "windows" {
		_ = os.Symlink(to, from)
	}
	return nil
}

// renameSelf gives the program its new name when it runs under the old one, as `claudeforge
// update` leaves it: steelgate is placed next to it (with the rollback copy), and on macOS and
// Linux claudeforge becomes a link to it, which keeps working until 0.5.0.
func (o *Options) renameSelf() {
	self, err := os.Executable()
	if err != nil {
		return
	}
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	if strings.TrimSuffix(strings.ToLower(filepath.Base(self)), ".exe") != "claudeforge" {
		return
	}
	target := filepath.Join(filepath.Dir(self), "steelgate"+ext)
	if _, err := os.Lstat(target); err == nil {
		return // something is there already, even a link: never write through it
	}
	if err := copyNew(self, target); err != nil {
		o.step(term.Warn, "Command", "could not create %s: %v", term.Home(target), err)
		return
	}
	if regularFile(self + ".previous") {
		copyNew(self+".previous", target+".previous")
	}
	if runtime.GOOS != "windows" {
		link := self + ".link"
		os.Remove(link)
		if os.Symlink("steelgate", link) == nil {
			os.Rename(link, self)
		}
	}
	o.step(term.Link, "Command", "use `steelgate` from now on (claudeforge keeps working until 0.5.0)")
}

// copyNew copies a program to a path that must not exist yet (no following links, no overwriting).
func copyNew(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	return out.Close()
}

func regularFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func samePath(a, b string) bool {
	ca, errA := filepath.Abs(a)
	cb, errB := filepath.Abs(b)
	return errA == nil && errB == nil && filepath.Clean(ca) == filepath.Clean(cb)
}
