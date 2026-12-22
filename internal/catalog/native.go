package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

// NativeSkills are the skills Claude Code already loads: personal, synced and plugin skills (id -> description).
func NativeSkills(claudeDir string) map[string]string {
	found := map[string]string{}
	for _, place := range nativePlaces(claudeDir) {
		manifests, _ := filepath.Glob(filepath.Join(place, "*", "SKILL.md"))
		sort.Strings(manifests)
		for _, manifest := range manifests {
			id := filepath.Base(filepath.Dir(manifest))
			if _, seen := found[id]; seen || id == "skill-library" {
				continue
			}
			data, err := os.ReadFile(manifest)
			if err != nil {
				continue
			}
			meta := Frontmatter(string(data))
			found[id] = strings.TrimSpace(meta["description"] + " " + meta["when_to_use"])
		}
	}
	return found
}

// NativeSkillPath returns the SKILL.md of an installed skill, the same one NativeSkills reads.
func NativeSkillPath(claudeDir, id string) string {
	for _, place := range nativePlaces(claudeDir) {
		path := filepath.Join(place, id, "SKILL.md")
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

// nativePlaces are the folders holding installed skills, in priority order.
func nativePlaces(claudeDir string) []string {
	places := []string{filepath.Join(claudeDir, "skills")}
	for _, pattern := range []string{filepath.Join(claudeDir, "skills", "synced", "*"), filepath.Join(claudeDir, "plugins", "synced", "*")} {
		matches, _ := filepath.Glob(pattern)
		places = append(places, matches...)
	}
	var installed struct {
		Plugins map[string][]struct {
			InstallPath string `json:"installPath"`
		} `json:"plugins"`
	}
	if data, err := os.ReadFile(filepath.Join(claudeDir, "plugins", "installed_plugins.json")); err == nil && json.Unmarshal(data, &installed) == nil {
		ids := make([]string, 0, len(installed.Plugins))
		for id := range installed.Plugins {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			for _, p := range installed.Plugins[id] {
				places = append(places, filepath.Join(p.InstallPath, "skills"))
			}
		}
	}
	return places
}

// nativeStamp changes whenever a skill folder or the plugin registry changes.
func nativeStamp(claudeDir string) string {
	var parts []string
	for _, path := range []string{filepath.Join(claudeDir, "skills"), filepath.Join(claudeDir, "plugins", "installed_plugins.json")} {
		if info, err := os.Stat(path); err == nil {
			parts = append(parts, fmt.Sprint(info.ModTime().UnixNano()))
		}
	}
	return strings.Join(parts, "/")
}

// RefreshNative rebuilds the "native" index when the installed skills changed since the last build.
func RefreshNative(db *store.DB, claudeDir string, force bool) error {
	stamp := nativeStamp(claudeDir)
	if !force && db.Get("native.stamp") == stamp {
		return nil
	}
	skills := NativeSkills(claudeDir)
	docs := make([]Doc, 0, len(skills))
	for id, desc := range skills {
		docs = append(docs, Doc{ID: id, Description: desc, Kind: "native"})
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].ID < docs[j].ID })
	if err := BuildIndex(db, "native", docs); err != nil {
		return err
	}
	return db.Set("native.stamp", stamp)
}
