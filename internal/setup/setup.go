// Package setup installs, verifies and removes Steelgate's Claude Code integration.
package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/steelgate/internal/backup"
	"github.com/MohammedAhmedHosein/steelgate/internal/env"
	"github.com/MohammedAhmedHosein/steelgate/internal/fsutil"
	"github.com/MohammedAhmedHosein/steelgate/internal/ojson"
	"github.com/MohammedAhmedHosein/steelgate/internal/settings"
	"github.com/MohammedAhmedHosein/steelgate/internal/term"
	"github.com/MohammedAhmedHosein/steelgate/internal/version"
)

const (
	// Marketplace and Plugin are the names in .claude-plugin/marketplace.json and plugin.json.
	Marketplace = "steelgate"
	Plugin      = "steelgate"
	// DefaultSource is the GitHub repository that hosts the marketplace.
	DefaultSource = "MohammedAhmedHosein/steelgate"
)

// PluginID is what `claude plugin install` takes.
var PluginID = Plugin + "@" + Marketplace

// Options control an install or uninstall.
type Options struct {
	ClaudeDir, ForgeHome string
	// FormerHome and NewHome are ClaudeForge's data folder (Steelgate's former name) and where
	// Steelgate keeps its data; Install moves the first to the second. Empty: no move.
	FormerHome, NewHome string
	HomeFixed           bool    // STEELGATE_HOME names the data folder, so it is used whatever it holds
	Home, LocalAppData  string  // the user's home and %LOCALAPPDATA%: where an old claudeforge program may sit
	renamed             bool    // something from ClaudeForge was moved or removed during this install
	Source              string  // marketplace source: GitHub repo, URL or local path
	ListingBudget       float64 // skillListingBudgetFraction to set; 0 leaves it alone
	// Choices says what to add. nil keeps the last install's choices (all on for a first
	// install), minus a status line or spinner the user deleted since, so an update never
	// brings back something the user turned off.
	Choices       *Choices
	Claude        string // path of the claude binary; default from PATH
	ClaudeVersion string // its version, when known; older versions get no status line or spinner
	Out           io.Writer
	Env           []string // environment for claude commands
}

// Choices are the optional parts of an install.
type Choices struct {
	Rules      bool `json:"rules"`
	StatusLine bool `json:"statusLine"`
	Spinner    bool `json:"spinner"`
}

// AllChoices is the recommended set.
var AllChoices = Choices{Rules: true, StatusLine: true, Spinner: true}

// MinLooksClaude is the first Claude Code version whose settings schema was checked to accept
// the status line, spinnerVerbs and spinnerTipsOverride.label that Steelgate writes.
const MinLooksClaude = "2.1.353"

// Manifest records what an install changed.
type Manifest struct {
	// Choices are what the user chose; nil in manifests from before 0.2.0 means all.
	Choices   *Choices         `json:"choices,omitempty"`
	Version   string           `json:"version"`
	Installed time.Time        `json:"installed"`
	Source    string           `json:"source"`
	Settings  *settings.Change `json:"settings"`
	Backup    string           `json:"backup"`
	// CreatedKeys are settings keys that did not exist before the first install and that
	// `claude plugin` adds (enabledPlugins, extraKnownMarketplaces); uninstall removes them when empty.
	CreatedKeys []string `json:"createdKeys,omitempty"`
}

// pluginKeys are the settings keys Claude Code itself writes when a marketplace or plugin is added.
var pluginKeys = []string{"enabledPlugins", "extraKnownMarketplaces"}

// step reports progress through the shared styled printer.
func (o *Options) step(icon term.Icon, label, format string, args ...any) {
	if o.Out != nil {
		term.New(o.Out, nil).Step(icon, label, format, args...)
	}
}

// supported drops the status line and spinner for a Claude Code older than MinLooksClaude. The
// user's choices are saved unchanged, so they apply once Claude Code is updated.
func supported(c Choices, claudeVersion string) Choices {
	if claudeVersion != "" && !env.AtLeast(claudeVersion, MinLooksClaude) {
		c.StatusLine, c.Spinner = false, false
	}
	return c
}

// CurrentChoices are what an install without explicit choices would add now.
func CurrentChoices(o Options) Choices {
	prev, _ := LoadManifest(o.ForgeHome)
	doc, err := settings.Load(filepath.Join(o.ClaudeDir, "settings.json"))
	if err != nil {
		doc = ojson.NewObject()
	}
	return resolveChoices(nil, prev, doc)
}

// resolveChoices decides what to add: explicit choices win; otherwise the last install's,
// turning off a status line or spinner that the last install added and the user has since
// deleted from settings.json.
func resolveChoices(explicit *Choices, prev *Manifest, doc *ojson.Object) Choices {
	if explicit != nil {
		return *explicit
	}
	c := AllChoices
	if prev == nil {
		return c
	}
	if prev.Choices != nil {
		c = *prev.Choices
	}
	if prev.Settings != nil {
		removed := func(key string) bool {
			vc, added := prev.Settings.Values[key]
			_, present := doc.Get(key)
			return added && string(vc.Old) == "null" && !present
		}
		if removed("statusLine") {
			c.StatusLine = false
		}
		if removed("spinnerVerbs") || removed("spinnerTipsOverride") {
			c.Spinner = false
		}
	}
	return c
}

// ManifestPath is where the manifest lives.
func ManifestPath(forgeHome string) string { return filepath.Join(forgeHome, "manifest.json") }

// LoadManifest returns the last install's manifest, or nil.
func LoadManifest(forgeHome string) (*Manifest, error) {
	data, err := os.ReadFile(ManifestPath(forgeHome))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("the install manifest is damaged: %v", err)
	}
	return &m, nil
}

func (o *Options) claude(args ...string) ([]byte, error) {
	bin := o.Claude
	if bin == "" {
		bin = "claude"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), o.Env...)
	cmd.Env = append(cmd.Env, "CLAUDE_CONFIG_DIR="+o.ClaudeDir)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("claude %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()+" "+string(out)))
	}
	return out, nil
}

// lastJSON returns the last line of output that parses as JSON (claude prints progress before it).
func lastJSON(out []byte, v any) error {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	text := strings.TrimSpace(string(out))
	if json.Unmarshal([]byte(text), v) == nil {
		return nil
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if json.Unmarshal([]byte(lines[i]), v) == nil {
			return nil
		}
	}
	return fmt.Errorf("no JSON in claude's output: %.200s", text)
}

// PluginStatus is the installed plugin as `claude plugin list --json` reports it.
type PluginStatus struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Enabled bool   `json:"enabled"`
	Scope   string `json:"scope"`
	Path    string `json:"installPath"`
}

// Status returns the plugin's state, or nil when it is not installed.
func (o *Options) Status() (*PluginStatus, error) {
	out, err := o.claude("plugin", "list", "--json")
	if err != nil {
		return nil, err
	}
	var list []PluginStatus
	if err := lastJSON(out, &list); err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == PluginID {
			return &list[i], nil
		}
	}
	return nil, nil
}

func (o *Options) hasMarketplace() (bool, error) {
	out, err := o.claude("plugin", "marketplace", "list", "--json")
	if err != nil {
		return false, err
	}
	var list []struct {
		Name string `json:"name"`
	}
	if err := lastJSON(out, &list); err != nil {
		return false, err
	}
	for _, m := range list {
		if m.Name == Marketplace {
			return true, nil
		}
	}
	return false, nil
}

// Install backs up, adds the marketplace and plugin, merges settings and writes the manifest.
// Running it again updates everything in place.
func Install(o Options) (*Manifest, error) {
	if o.Source == "" {
		o.Source = DefaultSource
	}
	if path, err := filepath.Abs(o.Source); err == nil {
		if _, statErr := os.Stat(filepath.Join(path, ".claude-plugin", "marketplace.json")); statErr == nil {
			o.Source = path
		}
	}
	if err := o.migrateData(); err != nil {
		return nil, err
	}
	settingsPath := filepath.Join(o.ClaudeDir, "settings.json")
	settingsBefore, _ := os.ReadFile(settingsPath)
	doc, err := settings.Load(settingsPath)
	if err != nil {
		return nil, err
	}
	prev, err := LoadManifest(o.ForgeHome)
	if err != nil {
		return nil, err
	}
	var created []string
	if prev != nil {
		created = prev.CreatedKeys
	} else {
		for _, key := range pluginKeys {
			if _, ok := doc.Get(key); !ok {
				created = append(created, key)
			}
		}
	}
	saved, err := backup.Create(filepath.Join(o.ForgeHome, "backups"), "before-install", backup.Defaults(o.ClaudeDir, o.ForgeHome))
	if err != nil {
		return nil, fmt.Errorf("backup failed, nothing was changed: %v", err)
	}
	o.step(term.Backup, "Backed up", "your Claude Code settings to %s", term.Home(saved.Path))

	present, err := o.hasMarketplace()
	if err != nil {
		return nil, err
	}
	if present {
		if _, err := o.claude("plugin", "marketplace", "update", Marketplace); err != nil {
			return nil, err
		}
		o.step(term.Store, "Marketplace", "%s refreshed", Marketplace)
	} else {
		if _, err := o.claude("plugin", "marketplace", "add", o.Source, "--json"); err != nil {
			return nil, err
		}
		o.step(term.Store, "Marketplace", "%s added from %s", Marketplace, o.Source)
	}
	status, err := o.Status()
	if err != nil {
		return nil, err
	}
	if status == nil {
		if _, err := o.claude("plugin", "install", PluginID, "--scope", "user", "--json"); err != nil {
			return nil, err
		}
		o.step(term.Plugin, "Plugin", "%s installed", PluginID)
	} else {
		if _, err := o.claude("plugin", "update", PluginID); err != nil {
			return nil, err
		}
		if !status.Enabled {
			if _, err := o.claude("plugin", "enable", PluginID); err != nil {
				return nil, err
			}
		}
		o.step(term.Plugin, "Plugin", "%s up to date", PluginID)
	}
	o.retireFormerPlugin(settingsBefore)
	o.finishRename()

	choices := resolveChoices(o.Choices, prev, doc)
	want := Rules()
	if !choices.Rules {
		want.Permissions = nil
	}
	looks := supported(choices, o.ClaudeVersion)
	if looks != choices {
		o.step(term.Warn, "In Claude", "status line and spinner need Claude Code %s or newer; skipped", MinLooksClaude)
	}
	want.Defaults = Looks(!looks.StatusLine, !looks.Spinner)
	if o.ListingBudget > 0 {
		want.Values = map[string]ojson.Value{"skillListingBudgetFraction": json.Number(fmt.Sprint(o.ListingBudget))}
	}
	var prevChange *settings.Change
	if prev != nil {
		prevChange = prev.Settings
	}
	doc, err = settings.Load(settingsPath) // claude plugin commands rewrite settings.json, so read it again
	if err != nil {
		return nil, err
	}
	change, err := settings.Apply(doc, want, prevChange)
	if err != nil {
		return nil, err
	}
	if err := settings.Save(settingsPath, doc); err != nil {
		return nil, err
	}
	manifest := &Manifest{Version: version.Version, Installed: time.Now().UTC(), Source: o.Source, Settings: change, Backup: saved.Path, CreatedKeys: created, Choices: &choices}
	data, _ := json.MarshalIndent(manifest, "", "  ")
	if err := fsutil.WriteAtomic(ManifestPath(o.ForgeHome), data, 0o600); err != nil {
		return nil, err
	}
	if choices.Rules {
		o.step(term.Shield, "Guard rules", "%d permission rules merged into %s", count(change), term.Home(settingsPath))
	} else {
		o.step(term.Shield, "Guard rules", "permission rules not added (your choice); the guard hook still runs")
	}
	if looks := lookNames(change, prevChange); looks != "" {
		o.step(term.Sparkle, "In Claude", "%s", looks)
	}
	return manifest, nil
}

// Verify returns problems with the installation; empty means healthy.
func Verify(o Options) []string {
	var problems []string
	manifest, err := LoadManifest(o.ForgeHome)
	if err != nil {
		problems = append(problems, err.Error())
	} else if manifest == nil {
		return []string{"not installed (run `steelgate install`)"}
	}
	status, err := o.Status()
	switch {
	case err != nil:
		problems = append(problems, err.Error())
	case status == nil:
		problems = append(problems, "the plugin "+PluginID+" is not installed")
	case !status.Enabled:
		problems = append(problems, "the plugin "+PluginID+" is disabled")
	}
	doc, err := settings.Load(filepath.Join(o.ClaudeDir, "settings.json"))
	if err != nil {
		return append(problems, err.Error())
	}
	if v, ok := doc.Get("disableAllHooks"); ok && v == true {
		problems = append(problems, "disableAllHooks is on in settings.json, so no Steelgate hook runs")
	}
	if raw, _ := os.ReadFile(filepath.Join(o.ClaudeDir, "settings.json")); bytes.Contains(raw, []byte(`"`+FormerPluginID+`"`)) {
		problems = append(problems, "the old "+FormerPluginID+" plugin is still in settings.json, so hooks may run twice: run `steelgate install`")
	}
	if info, err := os.Lstat(o.FormerHome); o.FormerHome != "" && err == nil && info.IsDir() && samePath(o.ForgeHome, o.FormerHome) && !samePath(o.FormerHome, o.NewHome) {
		problems = append(problems, "your data is still in "+term.Home(o.FormerHome)+" (ClaudeForge's folder): run `steelgate install` to move it")
	}
	if _, err := exec.LookPath("steelgate"); err != nil {
		problems = append(problems, "steelgate is not on PATH, so the `steelgate` command and the status line will not work in new terminals")
	}
	return problems
}

// Uninstall backs up, reverts the settings merge, removes the plugin and marketplace and the manifest.
// purge also deletes Steelgate's data (history, catalog, saved outputs); backups are kept.
func Uninstall(o Options, purge bool) error {
	manifest, err := LoadManifest(o.ForgeHome)
	if err != nil {
		return err
	}
	saved, err := backup.Create(filepath.Join(o.ForgeHome, "backups"), "before-uninstall", backup.Defaults(o.ClaudeDir, o.ForgeHome))
	if err != nil {
		return fmt.Errorf("backup failed, nothing was changed: %v", err)
	}
	o.step(term.Backup, "Backed up", "your Claude Code settings to %s", term.Home(saved.Path))
	if status, err := o.Status(); err == nil && status != nil {
		if _, err := o.claude("plugin", "uninstall", PluginID, "--scope", "user", "--json"); err != nil {
			return err
		}
		o.step(term.Broom, "Removed", "the %s plugin", PluginID)
	}
	if present, err := o.hasMarketplace(); err == nil && present {
		if _, err := o.claude("plugin", "marketplace", "remove", Marketplace); err != nil {
			return err
		}
		o.step(term.Broom, "Removed", "the %s marketplace", Marketplace)
	}
	if raw, _ := os.ReadFile(filepath.Join(o.ClaudeDir, "settings.json")); len(raw) > 0 {
		o.retireFormerPlugin(raw) // a ClaudeForge plugin left from before the rename
	}
	if o.FormerHome != "" {
		if target, err := os.Readlink(o.FormerHome); err == nil && samePath(target, o.ForgeHome) {
			os.Remove(o.FormerHome) // the link the move left at ClaudeForge's folder
		}
	}
	settingsPath := filepath.Join(o.ClaudeDir, "settings.json")
	if manifest != nil && manifest.Settings != nil {
		doc, err := settings.Load(settingsPath)
		if err != nil {
			return err
		}
		if err := settings.Revert(doc, manifest.Settings); err != nil {
			return err
		}
		for _, key := range manifest.CreatedKeys {
			if v, ok := doc.Get(key); ok {
				if obj, isObj := v.(*ojson.Object); isObj && obj.Len() == 0 {
					doc.Delete(key)
				}
			}
		}
		if err := settings.Save(settingsPath, doc); err != nil {
			return err
		}
		o.step(term.Unlock, "Settings", "Steelgate's changes undone in %s (values you edited yourself are kept)", term.Home(settingsPath))
	}
	os.Remove(ManifestPath(o.ForgeHome))
	if purge {
		entries, _ := os.ReadDir(o.ForgeHome)
		for _, e := range entries {
			if e.Name() != "backups" {
				os.RemoveAll(filepath.Join(o.ForgeHome, e.Name()))
			}
		}
		o.step(term.Broom, "Deleted", "Steelgate's data in %s (backups kept)", term.Home(o.ForgeHome))
	}
	return nil
}

func count(c *settings.Change) int {
	n := 0
	for _, rules := range c.Permissions {
		n += len(rules)
	}
	return n
}

// Defaults fills directories from the environment.
func Defaults(getenv env.Getenv) Options {
	return Options{ClaudeDir: env.ClaudeDir(getenv), ForgeHome: env.ForgeHome(getenv), FormerHome: env.LegacyHome(getenv), NewHome: env.NewHome(getenv), HomeFixed: getenv("STEELGATE_HOME") != "", Home: env.UserHome(getenv), LocalAppData: getenv("LOCALAPPDATA")}
}

// RemovePlugin takes Steelgate's plugin and marketplace out of Claude Code, leaving settings alone.
// Rolling back to ClaudeForge uses it: that version cannot keep Steelgate's reviewers read-only.
func (o *Options) RemovePlugin() error {
	if status, err := o.Status(); err != nil {
		return err
	} else if status != nil {
		if _, err := o.claude("plugin", "uninstall", PluginID, "--scope", "user", "--json"); err != nil {
			return err
		}
		o.step(term.Broom, "Removed", "the %s plugin", PluginID)
	}
	if present, err := o.hasMarketplace(); err == nil && present {
		if _, err := o.claude("plugin", "marketplace", "remove", Marketplace); err != nil {
			return err
		}
		o.step(term.Broom, "Removed", "the %s marketplace", Marketplace)
	}
	return nil
}
