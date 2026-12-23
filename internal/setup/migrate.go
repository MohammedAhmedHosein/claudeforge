package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/MohammedAhmedHosein/steelgate/internal/backup"
	"github.com/MohammedAhmedHosein/steelgate/internal/fsutil"
	"github.com/MohammedAhmedHosein/steelgate/internal/term"
)

// Steelgate was called ClaudeForge before 0.3.0; these are the names an install from then uses.
const (
	FormerMarketplace = "claudeforge"
	FormerPluginID    = "claudeforge@claudeforge"
)

// formerHelperFiles are what ClaudeForge's plugin launcher left in <home>/bin.
var formerHelperFiles = []string{"claudeforge", "claudeforge.exe", "claudeforge.previous", "claudeforge.exe.previous", ".plugin-version", "install.log", "install.log.busy", ".installing"}

// migrate moves an install made under the former name, ClaudeForge, before the normal install
// runs: it backs up, removes the old plugin and marketplace from Claude Code (so their hooks stop
// before the data moves), moves the data folder and gives the program its new name. Each step
// looks first, so running it again changes nothing.
func (o *Options) migrate() error {
	if o.FormerHome == "" || o.NewHome == "" || samePath(o.FormerHome, o.NewHome) {
		return nil
	}
	// A real folder, not the link an earlier move left; without it there is nothing to move, and
	// Claude Code is not asked about the old plugin (that takes a few seconds).
	info, err := os.Lstat(o.FormerHome)
	formerData := err == nil && info.IsDir()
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
	return nil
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
	if entries, err := os.ReadDir(to); err == nil {
		for _, e := range entries {
			if e.Name() != "bin" {
				return fmt.Errorf("%s already holds Steelgate data", term.Home(to))
			}
		}
		helpers, _ := os.ReadDir(filepath.Join(to, "bin"))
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
	for _, name := range formerHelperFiles {
		os.RemoveAll(filepath.Join(to, "bin", name))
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
	if _, err := os.Stat(target); err == nil {
		return
	}
	if err := fsutil.CopyFile(self, target); err != nil {
		o.step(term.Warn, "Command", "could not create %s: %v", term.Home(target), err)
		return
	}
	os.Chmod(target, 0o755)
	if _, err := os.Stat(self + ".previous"); err == nil && fsutil.CopyFile(self+".previous", target+".previous") == nil {
		os.Chmod(target+".previous", 0o755)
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

func samePath(a, b string) bool {
	ca, errA := filepath.Abs(a)
	cb, errB := filepath.Abs(b)
	return errA == nil && errB == nil && filepath.Clean(ca) == filepath.Clean(cb)
}
