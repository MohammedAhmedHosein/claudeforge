// Package repomap builds a small dependency map of a repository so Claude can navigate it without
// reading everything. Parsing is local and incremental: only files whose size or time changed are
// read again. It understands import statements of JavaScript/TypeScript, Vue, Svelte, Python, Java,
// Kotlin and Go; it is not a compiler, so exact references come from a language server.
package repomap

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// MaxFiles caps the map for very large repositories.
const MaxFiles = 8000

var (
	jsExt   = map[string]bool{".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".ts": true, ".tsx": true, ".vue": true, ".svelte": true}
	skip    = map[string]bool{"node_modules": true, ".git": true, "dist": true, "build": true, "target": true, "vendor": true, ".next": true, ".venv": true, "venv": true, "__pycache__": true, "coverage": true, ".gradle": true, "Pods": true, ".turbo": true, "out": true}
	imports = map[string]*regexp.Regexp{
		"js":  regexp.MustCompile(`(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire\s*\(\s*)['"]([^'"\n]+)['"]`),
		"py":  regexp.MustCompile(`(?m)^\s*(?:from\s+([.\w]+)\s+import\s+\(?([\w, ]*)|import\s+([\w.]+))`),
		"jvm": regexp.MustCompile(`(?m)^import\s+(?:static\s+)?([\w.]+)`),
		"go":  regexp.MustCompile(`(?m)^\s*(?:import\s+)?(?:\w+\s+)?"([\w./-]+)"`),
	}
	symbols = map[string]*regexp.Regexp{
		"js":  regexp.MustCompile(`(?m)^\s*export\s+(?:default\s+)?(?:async\s+)?(?:function\*?|class|const|let|interface|type|enum)\s+(\w+)`),
		"py":  regexp.MustCompile(`(?m)^(?:async\s+)?(?:def|class)\s+([A-Za-z]\w*)`),
		"jvm": regexp.MustCompile(`(?m)^\s*(?:public\s+|abstract\s+|final\s+|data\s+|sealed\s+)*(?:class|interface|enum|record|object)\s+(\w+)`),
		"go":  regexp.MustCompile(`(?m)^(?:func(?:\s+\([^)]*\))?|type)\s+([A-Z]\w*)`),
	}
)

func family(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case jsExt[ext]:
		return "js"
	case ext == ".py":
		return "py"
	case ext == ".java" || ext == ".kt":
		return "jvm"
	case ext == ".go":
		return "go"
	}
	return ""
}

// File is what the map knows about one source file.
type File struct {
	Mark    [2]int64 `json:"mark"` // size, modification time
	Imports []string `json:"imports"`
	Symbols []string `json:"symbols"`
	Lines   int      `json:"lines"`
}

// Map is a repository's files and the import edges between them.
type Map struct {
	Root    string
	Files   map[string]*File
	Changed []string // files re-read on this update; nil on the first build
	Edges   map[string]map[string]bool
	Users   map[string]map[string]bool
}

func sourceFiles(root string) []string {
	var names []string
	if out, err := exec.Command("git", "-C", root, "ls-files", "-co", "--exclude-standard").Output(); err == nil && len(out) > 0 {
		names = strings.Split(strings.TrimSpace(string(out)), "\n")
	} else {
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if info.IsDir() && (skip[info.Name()] || (strings.HasPrefix(info.Name(), ".") && p != root)) {
				return filepath.SkipDir
			}
			if !info.IsDir() {
				rel, _ := filepath.Rel(root, p)
				names = append(names, filepath.ToSlash(rel))
			}
			return nil
		})
	}
	var out []string
	for _, n := range names {
		if family(n) == "" {
			continue
		}
		parts := strings.Split(n, "/")
		bad := false
		for _, p := range parts[:len(parts)-1] {
			bad = bad || skip[p]
		}
		if !bad {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	if len(out) > MaxFiles {
		out = out[:MaxFiles]
	}
	return out
}

// Build updates the cached map of root (kept in cacheDir) and resolves its edges.
func Build(root, cacheDir string) (*Map, error) {
	sum := sha256.Sum256([]byte(root))
	cache := filepath.Join(cacheDir, hex.EncodeToString(sum[:8])+".json")
	old := map[string]*File{}
	data, err := os.ReadFile(cache)
	first := err != nil || json.Unmarshal(data, &old) != nil
	m := &Map{Root: root, Files: map[string]*File{}}
	for _, name := range sourceFiles(root) {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			continue
		}
		mark := [2]int64{info.Size(), info.ModTime().UnixNano()}
		if f, ok := old[name]; ok && f.Mark == mark {
			m.Files[name] = f
			continue
		}
		m.Changed = append(m.Changed, name)
		if info.Size() > 600_000 {
			continue
		}
		text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			continue
		}
		m.Files[name] = parse(name, string(text), mark)
	}
	for name := range old {
		if _, ok := m.Files[name]; !ok {
			m.Changed = append(m.Changed, name)
		}
	}
	if first {
		m.Changed = nil
	}
	os.MkdirAll(cacheDir, 0o700)
	if data, err := json.Marshal(m.Files); err == nil {
		os.WriteFile(cache, data, 0o600)
	}
	m.resolve()
	return m, nil
}

func parse(name, text string, mark [2]int64) *File {
	kind := family(name)
	f := &File{Mark: mark, Lines: strings.Count(text, "\n") + 1}
	seen := map[string]bool{}
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			f.Imports = append(f.Imports, s)
		}
	}
	for _, m := range imports[kind].FindAllStringSubmatch(text, -1) {
		switch kind {
		case "py":
			module, names, plain := m[1], m[2], m[3]
			if module == "" {
				add(plain)
				continue
			}
			add(module)
			for _, n := range strings.Split(names, ",") {
				if n = strings.TrimSpace(n); n != "" {
					if strings.Trim(module, ".") == "" {
						add(module + n)
					} else {
						add(strings.TrimRight(module, ".") + "." + n)
					}
				}
			}
		default:
			add(m[1])
		}
	}
	sort.Strings(f.Imports)
	for _, m := range symbols[kind].FindAllStringSubmatch(text, 60) {
		f.Symbols = append(f.Symbols, m[1])
	}
	return f
}

func (m *Map) resolve() {
	m.Edges, m.Users = map[string]map[string]bool{}, map[string]map[string]bool{}
	stems, tails := map[string]string{}, map[string][]string{}
	goDirs := map[string][]string{}
	for name := range m.Files {
		stem := strings.TrimSuffix(name, path.Ext(name))
		stems[stem] = name
		if k := family(name); k == "py" || k == "jvm" {
			parts := strings.Split(stem, "/")
			for size := 1; size <= len(parts) && size <= 9; size++ {
				key := strings.Join(parts[len(parts)-size:], "/")
				tails[key] = append(tails[key], name)
			}
		}
		if family(name) == "go" && !strings.HasSuffix(name, "_test.go") { // tests are not importable
			goDirs[path.Dir(name)] = append(goDirs[path.Dir(name)], name)
		}
	}
	bases := map[string]bool{"": true, "src": true}
	for name := range m.Files {
		if b := path.Base(name); strings.HasPrefix(b, "main.") || strings.HasPrefix(b, "index.") || strings.HasPrefix(b, "app.") || strings.HasPrefix(b, "App.") {
			bases[path.Dir(name)] = true
		}
	}
	lookup := func(candidate string) string {
		candidate = path.Clean(candidate)
		for _, c := range []string{candidate, regexp.MustCompile(`\.(m|c)?js$`).ReplaceAllString(candidate, "")} {
			if _, ok := m.Files[c]; ok {
				return c
			}
			if hit, ok := stems[c]; ok {
				return hit
			}
			if hit, ok := stems[c+"/index"]; ok {
				return hit
			}
		}
		return ""
	}
	link := func(from, to string) {
		if to == "" || to == from {
			return
		}
		if m.Edges[from] == nil {
			m.Edges[from] = map[string]bool{}
		}
		if m.Users[to] == nil {
			m.Users[to] = map[string]bool{}
		}
		m.Edges[from][to], m.Users[to][from] = true, true
	}
	for name, f := range m.Files {
		switch family(name) {
		case "js":
			for _, spec := range f.Imports {
				if strings.HasPrefix(spec, ".") {
					link(name, lookup(path.Join(path.Dir(name), spec)))
					continue
				}
				clean := regexp.MustCompile(`^[@~]/`).ReplaceAllString(spec, "")
				parts := strings.Split(name, "/")
				prefixes := map[string]bool{}
				for b := range bases {
					prefixes[b] = true
				}
				for n := 0; n < len(parts); n++ {
					prefixes[strings.Join(parts[:n], "/")] = true
					prefixes[strings.Join(append(append([]string{}, parts[:n]...), "src"), "/")] = true
				}
				for p := range prefixes {
					if hit := lookup(path.Join(p, clean)); hit != "" {
						link(name, hit)
						break
					}
				}
			}
		case "py":
			for _, spec := range f.Imports {
				dots := len(spec) - len(strings.TrimLeft(spec, "."))
				tail := strings.ReplaceAll(strings.TrimLeft(spec, "."), ".", "/")
				if dots > 0 {
					base := path.Dir(name)
					for i := 1; i < dots; i++ {
						base = path.Dir(base)
					}
					target := path.Join(base, tail)
					if hit := lookup(target); hit != "" {
						link(name, hit)
					} else if hit, ok := stems[target+"/__init__"]; ok {
						link(name, hit)
					}
				} else if hits := tails[tail]; len(hits) == 1 {
					link(name, hits[0])
				}
			}
		case "jvm":
			for _, spec := range f.Imports {
				if hits := tails[strings.ReplaceAll(spec, ".", "/")]; len(hits) == 1 {
					link(name, hits[0])
				}
			}
		case "go":
			for _, spec := range f.Imports {
				for dir, files := range goDirs {
					if dir != "." && strings.HasSuffix(spec, "/"+dir) {
						for _, target := range files {
							link(name, target)
						}
					}
				}
			}
		}
	}
}

// Impact is what depends on a file: direct users first, then their users, up to depth 4.
func (m *Map) Impact(target string) [][]string {
	seen := map[string]bool{target: true}
	layer := []string{target}
	var out [][]string
	for depth := 0; depth < 4 && len(layer) > 0; depth++ {
		var next []string
		for _, t := range layer {
			for user := range m.Users[t] {
				if !seen[user] {
					seen[user] = true
					next = append(next, user)
				}
			}
		}
		sort.Strings(next)
		if len(next) > 0 {
			out = append(out, next)
		}
		layer = next
	}
	return out
}

// Find matches words against paths and exported symbols.
func (m *Map) Find(words []string) []string {
	type scored struct {
		score int
		name  string
		syms  []string
	}
	var hits []scored
	for name, f := range m.Files {
		lower := strings.ToLower(name)
		score := 0
		var syms []string
		for _, w := range words {
			w = strings.ToLower(w)
			if strings.Contains(lower, w) {
				score += 3
			}
			for _, s := range f.Symbols {
				if strings.Contains(strings.ToLower(s), w) {
					syms = append(syms, s)
					score += 2
				}
			}
		}
		if score > 0 {
			hits = append(hits, scored{score, name, syms})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].name < hits[j].name
	})
	var out []string
	for i, h := range hits {
		if i == 20 {
			break
		}
		line := h.name
		if len(h.syms) > 0 {
			line += "  -> " + strings.Join(uniqueStrings(h.syms, 6), ", ")
		}
		out = append(out, line)
	}
	return out
}

func uniqueStrings(list []string, limit int) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] && len(out) < limit {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// MostUsed lists the files with the most dependents.
func (m *Map) MostUsed(limit int) []string {
	names := make([]string, 0, len(m.Users))
	for n := range m.Users {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if len(m.Users[names[i]]) != len(m.Users[names[j]]) {
			return len(m.Users[names[i]]) > len(m.Users[names[j]])
		}
		return names[i] < names[j]
	})
	if len(names) > limit {
		names = names[:limit]
	}
	return names
}
