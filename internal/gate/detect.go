// Package gate detects a project's own build, type, lint and test commands, runs them and judges
// twelve release gates. A result is never guessed: anything that did not run is NOT VERIFIED.
package gate

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Statuses.
const (
	Pass    = "PASS"
	Fail    = "FAIL"
	Unknown = "NOT VERIFIED"
	NotAppl = "NOT APPLICABLE"
)

// CommandGates run a project command; ReviewGates need evidence from a person or an agent.
var (
	CommandGates = []string{"build", "types", "lint", "unit", "integration"}
	ReviewGates  = []string{"regression", "security", "database", "api", "performance", "code_review", "deployment"}
	Labels       = map[string]string{"build": "Compilation", "types": "Type checking", "lint": "Linting", "unit": "Unit testing", "integration": "Integration testing",
		"regression": "Regression testing", "security": "Security", "database": "Database", "api": "API compatibility", "performance": "Performance",
		"code_review": "Code review", "deployment": "Deployment"}
)

var (
	skipDirs = map[string]bool{"node_modules": true, ".git": true, "dist": true, "build": true, "target": true, "vendor": true, ".next": true, ".venv": true, "venv": true,
		"__pycache__": true, "coverage": true, ".gradle": true, "Pods": true, ".turbo": true, "out": true}
	markers = []string{"package.json", "pom.xml", "build.gradle", "build.gradle.kts", "pyproject.toml", "requirements.txt", "setup.py", "Cargo.toml", "go.mod", "Makefile", "Gemfile", "composer.json"}
	scripts = map[string][]string{"build": {"build", "compile"}, "types": {"typecheck", "type-check", "check-types", "check:types", "types", "tsc"},
		"lint": {"lint", "lint:check", "eslint"}, "unit": {"test:unit", "unit", "test", "test:run", "test:ci"}, "integration": {"test:integration", "integration", "test:e2e", "e2e"}}
	// CodeExt are the extensions that count as source code.
	CodeExt = map[string]bool{".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".ts": true, ".tsx": true, ".vue": true, ".svelte": true, ".py": true, ".java": true,
		".kt": true, ".kts": true, ".go": true, ".rs": true, ".rb": true, ".php": true, ".cs": true, ".swift": true, ".scala": true, ".c": true, ".cc": true, ".cpp": true,
		".h": true, ".sql": true, ".prisma": true, ".graphql": true, ".css": true, ".scss": true}
)

// Component is a folder with its own build file.
type Component struct {
	Path     string            `json:"path"`
	Stack    string            `json:"stack"`
	Commands map[string]string `json:"commands"`
	Blocked  string            `json:"blocked,omitempty"`
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func read(path string) string { data, _ := os.ReadFile(path); return string(data) }

func hasMarker(dir string) bool {
	for _, m := range markers {
		if exists(filepath.Join(dir, m)) {
			return true
		}
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "*.sln"))
	csproj, _ := filepath.Glob(filepath.Join(dir, "*.csproj"))
	return len(matches)+len(csproj) > 0
}

func components(root string) []string {
	found := []string{}
	if hasMarker(root) {
		found = append(found, root)
	}
	for _, pattern := range []string{"*", "*/*"} {
		dirs, _ := filepath.Glob(filepath.Join(root, pattern))
		sort.Strings(dirs)
		for _, dir := range dirs {
			rel, _ := filepath.Rel(root, dir)
			bad := false
			for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
				bad = bad || skipDirs[part] || strings.HasPrefix(part, ".")
			}
			if info, err := os.Stat(dir); err == nil && info.IsDir() && !bad && hasMarker(dir) {
				found = append(found, dir)
			}
		}
	}
	if len(found) > 12 {
		found = found[:12]
	}
	return found
}

func node(folder, root string) (map[string]string, string, string) {
	var pkg struct {
		PackageManager  string            `json:"packageManager"`
		Scripts         map[string]string `json:"scripts"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal([]byte(read(filepath.Join(folder, "package.json"))), &pkg) != nil {
		return map[string]string{}, "node (package.json is not valid JSON)", ""
	}
	manager := strings.SplitN(pkg.PackageManager, "@", 2)[0]
	if manager == "" {
		locks := []struct{ file, manager string }{{"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"package-lock.json", "npm"}}
		manager = "npm"
	search:
		for _, base := range []string{folder, root} {
			for _, l := range locks {
				if exists(filepath.Join(base, l.file)) {
					manager = l.manager
					break search
				}
			}
		}
	}
	watch := regexp.MustCompile(`--watch\b(?:[^=]|$)`)
	commands := map[string]string{}
	for _, gate := range CommandGates {
		for _, name := range scripts[gate] {
			body, ok := pkg.Scripts[name]
			if ok && !strings.Contains(body, "no test specified") && !watch.MatchString(body) {
				commands[gate] = manager + " run " + name
				break
			}
		}
	}
	deps := map[string]bool{}
	for k := range pkg.Dependencies {
		deps[k] = true
	}
	for k := range pkg.DevDependencies {
		deps[k] = true
	}
	if _, ok := commands["types"]; !ok && exists(filepath.Join(folder, "tsconfig.json")) && deps["typescript"] {
		runner := map[string]string{"bun": "bunx", "npm": "npx --no-install", "pnpm": "pnpm exec", "yarn": "yarn"}[manager]
		commands["types"] = runner + " tsc --noEmit"
	}
	names := []struct{ dep, label string }{{"next", "Next.js"}, {"react", "React"}, {"vue", "Vue"}, {"@angular/core", "Angular"}, {"svelte", "Svelte"}, {"@mui/material", "MUI"},
		{"tailwindcss", "Tailwind"}, {"vite", "Vite"}, {"express", "Express"}, {"@nestjs/core", "NestJS"}, {"fastify", "Fastify"}, {"hono", "Hono"}, {"expo", "Expo"},
		{"react-native", "React Native"}, {"electron", "Electron"}, {"pg", "PostgreSQL"}, {"mysql2", "MySQL"}, {"mongoose", "MongoDB"}, {"mongodb", "MongoDB"},
		{"ioredis", "Redis"}, {"redis", "Redis"}, {"@prisma/client", "Prisma"}, {"drizzle-orm", "Drizzle"}, {"@supabase/supabase-js", "Supabase"}, {"kafkajs", "Kafka"},
		{"ws", "WebSocket"}, {"socket.io", "Socket.IO"}, {"stripe", "Stripe"}, {"typescript", "TypeScript"}}
	var stack []string
	seen := map[string]bool{}
	for _, n := range names {
		if deps[n.dep] && !seen[n.label] {
			seen[n.label] = true
			stack = append(stack, n.label)
		}
	}
	if len(stack) == 0 {
		stack = []string{"Node.js"}
	}
	blocked := ""
	if len(deps) > 0 && !exists(filepath.Join(folder, "node_modules")) && !exists(filepath.Join(root, "node_modules")) {
		blocked = "dependencies are not installed (" + manager + " install)"
	}
	return commands, strings.Join(stack, ", ") + " (" + manager + ")", blocked
}

func detectOne(folder, root string) Component {
	c := Component{Commands: map[string]string{}}
	var stack []string
	if exists(filepath.Join(folder, "package.json")) {
		var label string
		c.Commands, label, c.Blocked = node(folder, root)
		stack = append(stack, label)
	}
	if exists(filepath.Join(folder, "pom.xml")) {
		pom, tool := read(filepath.Join(folder, "pom.xml")), "mvn"
		if exists(filepath.Join(folder, "mvnw")) {
			tool = "./mvnw"
		}
		c.Commands["build"], c.Commands["unit"] = tool+" -q -B compile", tool+" -q -B test"
		if strings.Contains(pom, "maven-failsafe-plugin") {
			c.Commands["integration"] = tool + " -q -B verify"
		}
		for plugin, goal := range map[string]string{"spotless-maven-plugin": "spotless:check", "maven-checkstyle-plugin": "checkstyle:check"} {
			if strings.Contains(pom, plugin) {
				c.Commands["lint"] = tool + " -q -B " + goal
			}
		}
		if strings.Contains(pom, "spring-boot") {
			stack = append(stack, "Spring Boot (Maven)")
		} else {
			stack = append(stack, "Java (Maven)")
		}
	}
	for _, name := range []string{"build.gradle", "build.gradle.kts"} {
		if !exists(filepath.Join(folder, name)) {
			continue
		}
		body, tool := read(filepath.Join(folder, name)), "gradle"
		if exists(filepath.Join(folder, "gradlew")) {
			tool = "./gradlew"
		}
		c.Commands["build"], c.Commands["unit"] = tool+" classes", tool+" test"
		if strings.Contains(body, "spotless") {
			c.Commands["lint"] = tool + " spotlessCheck"
		} else if strings.Contains(body, "checkstyle") {
			c.Commands["lint"] = tool + " checkstyleMain"
		}
		if strings.Contains(body, "springframework.boot") {
			stack = append(stack, "Spring Boot (Gradle)")
		} else {
			stack = append(stack, "Gradle")
		}
		break
	}
	if exists(filepath.Join(folder, "pyproject.toml")) || exists(filepath.Join(folder, "requirements.txt")) || exists(filepath.Join(folder, "setup.py")) {
		body := read(filepath.Join(folder, "pyproject.toml")) + read(filepath.Join(folder, "requirements.txt")) + read(filepath.Join(folder, "setup.cfg"))
		prefix := ""
		switch {
		case exists(filepath.Join(folder, "uv.lock")):
			prefix = "uv run --no-sync "
		case exists(filepath.Join(folder, "poetry.lock")):
			prefix = "poetry run "
		case exists(filepath.Join(folder, ".venv", "bin")):
			prefix = ".venv/bin/"
		}
		if strings.Contains(body, "[tool.ruff") || exists(filepath.Join(folder, "ruff.toml")) {
			c.Commands["lint"] = prefix + "ruff check ."
		}
		if strings.Contains(body, "[tool.mypy") || exists(filepath.Join(folder, "mypy.ini")) {
			c.Commands["types"] = prefix + "mypy ."
		} else if strings.Contains(body, "[tool.pyright") || exists(filepath.Join(folder, "pyrightconfig.json")) {
			c.Commands["types"] = prefix + "pyright"
		}
		if strings.Contains(body, "pytest") || exists(filepath.Join(folder, "pytest.ini")) {
			c.Commands["unit"] = prefix + "pytest -q"
		}
		label := "Python"
		for _, fw := range []struct{ key, label string }{{"fastapi", "FastAPI"}, {"django", "Django"}, {"flask", "Flask"}} {
			if strings.Contains(strings.ToLower(body), fw.key) {
				label = fw.label
				break
			}
		}
		stack = append(stack, label)
	}
	if exists(filepath.Join(folder, "Cargo.toml")) {
		c.Commands["build"], c.Commands["lint"], c.Commands["unit"] = "cargo check", "cargo clippy", "cargo test"
		stack = append(stack, "Rust")
	}
	if exists(filepath.Join(folder, "go.mod")) {
		c.Commands["build"], c.Commands["lint"], c.Commands["unit"] = "go build ./...", "go vet ./...", "go test ./..."
		stack = append(stack, "Go")
	}
	if sln, _ := filepath.Glob(filepath.Join(folder, "*.sln")); len(sln) > 0 || exists(folder) && globAny(folder, "*.csproj") {
		c.Commands["build"], c.Commands["unit"] = "dotnet build --no-restore", "dotnet test --no-restore"
		stack = append(stack, ".NET")
	}
	if exists(filepath.Join(folder, "Makefile")) {
		targets := map[string]bool{}
		for _, m := range regexp.MustCompile(`(?m)^([\w.-]+):(?:[^=]|$)`).FindAllStringSubmatch(read(filepath.Join(folder, "Makefile")), -1) {
			targets[m[1]] = true
		}
		for _, gate := range CommandGates {
			if _, have := c.Commands[gate]; have {
				continue
			}
			for _, name := range scripts[gate] {
				if targets[name] {
					c.Commands[gate] = "make " + name
					break
				}
			}
		}
	}
	c.Stack = strings.Join(stack, " + ")
	return c
}

func globAny(dir, pattern string) bool {
	m, _ := filepath.Glob(filepath.Join(dir, pattern))
	return len(m) > 0
}

// Detect finds every component of the project at root.
func Detect(root string) []Component {
	var out []Component
	covered := map[string]bool{}
	monorepo := regexp.MustCompile(`\b(turbo|nx|lerna|--filter|--workspaces|-ws)\b`).MatchString(read(filepath.Join(root, "package.json")))
	for _, folder := range components(root) {
		c := detectOne(folder, root)
		rel, _ := filepath.Rel(root, folder)
		c.Path = filepath.ToSlash(rel)
		if c.Path == "." {
			for g := range c.Commands {
				covered[g] = true
			}
		} else if monorepo {
			for g := range c.Commands {
				if covered[g] {
					delete(c.Commands, g)
				}
			}
		}
		out = append(out, c)
	}
	return out
}

// ProjectRoot is the Git root of start, else the highest nearby folder with a build file.
func ProjectRoot(start string) string {
	start, _ = filepath.Abs(start)
	if info, err := os.Stat(start); err == nil && !info.IsDir() {
		start = filepath.Dir(start)
	}
	if out, err := exec.Command("git", "-C", start, "rev-parse", "--show-toplevel").Output(); err == nil {
		return filepath.FromSlash(strings.TrimSpace(string(out)))
	}
	return MarkerRoot(start)
}

// MarkerRoot is ProjectRoot for a folder outside a git repository, found without starting git: the
// highest folder with a build file within six levels (not the home folder or the Desktop), else the
// folder itself.
func MarkerRoot(start string) string {
	start, _ = filepath.Abs(start)
	if info, err := os.Stat(start); err == nil && !info.IsDir() {
		start = filepath.Dir(start)
	}
	home, _ := os.UserHomeDir()
	found := ""
	dir := start
	for i := 0; i < 6; i++ {
		if dir == home || dir == filepath.Join(home, "Desktop") || dir == filepath.Dir(dir) {
			break
		}
		if hasMarker(dir) {
			found = dir
		}
		dir = filepath.Dir(dir)
	}
	if found == "" {
		return start
	}
	return found
}
