// Package backup copies files and folders into a timestamped, checksummed backup and restores them.
package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/fsutil"
)

// Entry is one saved item: its name inside the backup and where it came from.
type Entry struct {
	Name   string `json:"name"`
	Source string `json:"source"`
	Dir    bool   `json:"dir,omitempty"`
	Absent bool   `json:"absent,omitempty"` // did not exist; restore removes it
}

// Info describes a backup.
type Info struct {
	Path    string    `json:"-"`
	Label   string    `json:"label"`
	Created time.Time `json:"created"`
	Entries []Entry   `json:"entries"`
}

const indexFile, sumsFile = "backup.json", "SHA256SUMS"

// Create saves sources (name -> absolute path) under root/<time>-<label>.
func Create(root, label string, sources map[string]string) (*Info, error) {
	stamp := time.Now().UTC().Format("20060102-150405")
	var dir string
	for n := 0; ; n++ {
		dir = filepath.Join(root, fmt.Sprintf("%s-%s", stamp, label))
		if n > 0 {
			dir += fmt.Sprintf("-%d", n+1)
		}
		if err := os.MkdirAll(root, 0o700); err != nil {
			return nil, err
		}
		if err := os.Mkdir(dir, 0o700); err == nil {
			break
		} else if !errors.Is(err, os.ErrExist) || n > 50 {
			return nil, err
		}
	}
	info := &Info{Path: dir, Label: label, Created: time.Now().UTC()}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		src := sources[name]
		stat, err := os.Lstat(src)
		entry := Entry{Name: name, Source: src}
		switch {
		case errors.Is(err, os.ErrNotExist):
			entry.Absent = true
		case err != nil:
			return nil, err
		case stat.IsDir():
			entry.Dir = true
			if err := fsutil.CopyTree(src, filepath.Join(dir, "data", name)); err != nil {
				return nil, err
			}
		default:
			if err := fsutil.CopyFile(src, filepath.Join(dir, "data", name)); err != nil {
				return nil, err
			}
		}
		info.Entries = append(info.Entries, entry)
	}
	index, _ := json.MarshalIndent(info, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, indexFile), index, 0o600); err != nil {
		return nil, err
	}
	return info, writeSums(dir)
}

func writeSums(dir string) error {
	var lines []string
	err := filepath.Walk(dir, func(path string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 || filepath.Base(path) == sumsFile {
			return err
		}
		sum, err := fsutil.SHA256(path)
		rel, _ := filepath.Rel(dir, path)
		lines = append(lines, sum+"  "+filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		return err
	}
	sort.Strings(lines)
	return os.WriteFile(filepath.Join(dir, sumsFile), []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}

// Open reads a backup and verifies every checksum.
func Open(dir string) (*Info, error) {
	data, err := os.ReadFile(filepath.Join(dir, sumsFile))
	if err != nil {
		return nil, fmt.Errorf("%s is not a backup (no %s)", dir, sumsFile)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		sum, rel, ok := strings.Cut(line, "  ")
		if !ok {
			return nil, fmt.Errorf("damaged %s", sumsFile)
		}
		got, err := fsutil.SHA256(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil || got != sum {
			return nil, fmt.Errorf("the backup is damaged: %s", rel)
		}
	}
	var info Info
	index, err := os.ReadFile(filepath.Join(dir, indexFile))
	if err != nil || json.Unmarshal(index, &info) != nil {
		return nil, fmt.Errorf("the backup index is damaged")
	}
	info.Path = dir
	return &info, nil
}

// Restore puts every entry back. The caller should take a fresh backup first.
func Restore(info *Info) error {
	for _, e := range info.Entries {
		saved := filepath.Join(info.Path, "data", e.Name)
		switch {
		case e.Absent:
			if err := os.RemoveAll(e.Source); err != nil {
				return err
			}
		case e.Dir:
			if err := os.RemoveAll(e.Source); err != nil {
				return err
			}
			if err := fsutil.CopyTree(saved, e.Source); err != nil {
				return err
			}
		default:
			if err := fsutil.CopyFile(saved, e.Source); err != nil {
				return err
			}
		}
	}
	return nil
}

// List returns backups under root, newest first.
func List(root string) []*Info {
	dirs, _ := os.ReadDir(root)
	var out []*Info
	for _, d := range dirs {
		data, err := os.ReadFile(filepath.Join(root, d.Name(), indexFile))
		var info Info
		if err == nil && json.Unmarshal(data, &info) == nil {
			info.Path = filepath.Join(root, d.Name())
			out = append(out, &info)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path > out[j].Path })
	return out
}

// Defaults are the files ClaudeForge can change: Claude Code's settings and plugin registries, and its own manifest.
func Defaults(claudeDir, forgeHome string) map[string]string {
	return map[string]string{
		"claude/settings.json":                   filepath.Join(claudeDir, "settings.json"),
		"claude/plugins/installed_plugins.json":  filepath.Join(claudeDir, "plugins", "installed_plugins.json"),
		"claude/plugins/known_marketplaces.json": filepath.Join(claudeDir, "plugins", "known_marketplaces.json"),
		"forge/manifest.json":                    filepath.Join(forgeHome, "manifest.json"),
		"forge/config.json":                      filepath.Join(forgeHome, "config.json"),
	}
}
