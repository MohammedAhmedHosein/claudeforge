package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/steelgate/internal/gate"
	"github.com/MohammedAhmedHosein/steelgate/internal/hook"
	"github.com/MohammedAhmedHosein/steelgate/internal/store"
)

var validation = regexp.MustCompile(`\b(vitest|jest|mocha|pytest|unittest|rspec|phpunit|playwright test|cypress run|tsc|eslint|oxlint|biome (check|lint|ci)|ruff( check)?|mypy|pyright|` +
	`(npm|pnpm|yarn|bun)( run)? [\w:-]*(test|lint|build|check|typecheck|types)[\w:-]*|(npm|pnpm|yarn|bun) test|mvnw? .*\b(test|verify|compile|package)|` +
	`gradlew? .*\b(test|check|build|classes)|cargo (test|check|build|clippy)|go (test|vet|build)|dotnet (test|build)|make (test|lint|check|build)|` +
	`node --(check|test)|(steelgate|claudeforge) (gate run|run))\b`)

func init() {
	hook.Register("post-tool-use", hook.Handler{Name: "track", Order: 10, Run: track})
	hook.Register("post-tool-use-failure", hook.Handler{Name: "track", Order: 10, Run: track})
}

// SyntaxError returns a short message when the file does not parse, else "". It only parses; nothing runs the file.
func SyntaxError(path string) string {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() > 1_000_000 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".json":
		if regexp.MustCompile(`(^|/)(tsconfig[\w.-]*|jsconfig|\.eslintrc|devcontainer|settings|launch|tasks)\.json$|/\.vscode/`).MatchString(filepath.ToSlash(path)) {
			return "" // these allow comments
		}
		var v any
		if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &v); err != nil {
			return "invalid JSON: " + err.Error()
		}
	case ".go":
		if _, err := parser.ParseFile(token.NewFileSet(), path, data, parser.AllErrors); err != nil {
			return strings.SplitN(err.Error(), "\n", 2)[0]
		}
	case ".py":
		if _, err := exec.LookPath("python3"); err == nil {
			out, err := exec.CommandContext(ctx, "python3", "-I", "-c", "import ast,sys; ast.parse(open(sys.argv[1],'rb').read(), sys.argv[1])", path).CombinedOutput()
			if err != nil && strings.Contains(string(out), "SyntaxError") {
				return lastLines(string(out), 3)
			}
		}
	case ".js", ".mjs", ".cjs":
		if ext == ".js" && regexp.MustCompile(`</?[A-Za-z][\w.]*[\s/>]`).Match(data) {
			return "" // probably JSX, which node --check cannot read
		}
		if _, err := exec.LookPath("node"); err == nil {
			out, err := exec.CommandContext(ctx, "node", "--check", path).CombinedOutput()
			if err != nil && strings.Contains(string(out), "SyntaxError") {
				var keep []string
				for _, l := range strings.Split(string(out), "\n") {
					if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "at ") {
						keep = append(keep, l)
					}
				}
				return truncate(strings.Join(keep, " "), 400)
			}
		}
	case ".sh", ".bash":
		if out, err := exec.CommandContext(ctx, "bash", "-n", path).CombinedOutput(); err != nil {
			return truncate(strings.TrimSpace(string(out)), 400)
		}
	case ".ts", ".tsx", ".jsx", ".java", ".kt", ".rs", ".sql", ".yml", ".yaml", ".css", ".scss", ".vue", ".svelte":
		markers := 0
		first := 0
		for i, l := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(l, "<<<<<<< ") || strings.HasPrefix(l, ">>>>>>> ") || l == "=======" {
				if markers == 0 {
					first = i + 1
				}
				markers++
			}
		}
		if markers >= 3 {
			return fmt.Sprintf("unresolved merge conflict markers at line %d", first)
		}
	}
	return ""
}

func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return truncate(strings.Join(lines, " "), 400)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func track(ctx *hook.Context) (*hook.Result, error) {
	failed := ctx.Event == "post-tool-use-failure"
	var paths []string
	command := ""
	switch ctx.In.ToolName {
	case "Write", "Edit", "NotebookEdit":
		var in struct {
			FilePath     string `json:"file_path"`
			NotebookPath string `json:"notebook_path"`
		}
		json.Unmarshal(ctx.In.ToolInput, &in)
		if p := in.FilePath + in.NotebookPath; p != "" && !failed {
			paths = append(paths, p)
		}
	case "Bash":
		command = ctx.In.Command()
		var response struct {
			Diff struct {
				Changed []string `json:"changedFiles"`
				Deleted []string `json:"deletedFiles"`
			} `json:"bashEditDiff"`
		}
		if json.Unmarshal(ctx.In.ToolResponse, &response) == nil {
			deleted := map[string]bool{}
			for _, d := range response.Diff.Deleted {
				deleted[d] = true
			}
			for _, c := range response.Diff.Changed {
				if !deleted[c] && len(paths) < 40 {
					paths = append(paths, c)
				}
			}
		}
	default:
		return nil, nil
	}
	if len(paths) == 0 && !validation.MatchString(command) {
		return nil, nil
	}
	db, err := store.Open(store.Path(ctx.ForgeHome))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	now := float64(time.Now().UnixNano()) / 1e9
	broken := map[string]string{}
	for _, p := range paths {
		problem := SyntaxError(p)
		if problem != "" {
			broken[p] = problem
		}
		if gate.CodeExt[filepath.Ext(p)] || problem != "" {
			db.Exec(`INSERT INTO session_files (session_id, path, edited_at, syntax_error) VALUES (?, ?, ?, NULLIF(?, ''))
				ON CONFLICT (session_id, path) DO UPDATE SET edited_at = excluded.edited_at, syntax_error = excluded.syntax_error`, ctx.In.SessionID, p, now, problem)
		} else {
			db.Exec(`UPDATE session_files SET syntax_error = NULL WHERE session_id = ? AND path = ?`, ctx.In.SessionID, p)
		}
	}
	var background struct {
		Background bool `json:"run_in_background"`
	}
	json.Unmarshal(ctx.In.ToolInput, &background)
	if validation.MatchString(command) && !background.Background {
		ok := 1
		if failed {
			ok = 0
		}
		db.Exec(`INSERT INTO session_checks (session_id, command, ok, at) VALUES (?, ?, ?, ?)`, ctx.In.SessionID, truncate(command, 160), ok, now)
	}
	if len(broken) == 0 {
		return nil, nil
	}
	var lines []string
	for p, e := range broken {
		lines = append(lines, "- "+p+": "+e)
	}
	message := "Syntax check failed:\n" + strings.Join(lines, "\n")
	if ctx.Event == "post-tool-use" {
		return &hook.Result{Decision: "block", Reason: message}, nil
	}
	return &hook.Result{AdditionalContext: message}, nil
}
