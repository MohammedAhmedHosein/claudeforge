package cli

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/history"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

const historyUsage = `usage: claudeforge history <command>

  status                      what is recorded and how much
  enable [--full]             record metadata (default), or also redacted prompt and reply text
  disable                     record nothing
  retention <days>            delete records older than this (default 30)
  sessions [--limit n]        recent sessions with token use and tool counts
  show <session>              one session's actions in order
  search <words>              search stored text (full mode only)
  export [--out file]         every record as JSON Lines (written with mode 0600)
  delete --session <id> | --all | --before 2026-01-31  [--yes]

Everything stays in ~/.claudeforge/forge.db. Nothing is uploaded.`

func init() {
	Register(&Command{Name: "history", Summary: "local session history: status, sessions, search, export, delete", Run: runHistory})
}

func runHistory(io IO, args []string) int {
	flags := flag.NewFlagSet("history", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	flags.Usage = func() { fmt.Fprintln(io.Stderr, historyUsage) }
	full := flags.Bool("full", false, "also keep redacted prompt and reply text")
	limit := flags.Int("limit", 15, "rows")
	out := flags.String("out", "", "export file")
	session := flags.String("session", "", "session id")
	all := flags.Bool("all", false, "everything")
	before := flags.String("before", "", "date, YYYY-MM-DD")
	yes := flags.Bool("yes", false, "do it")
	positional, err := Parse(flags, args)
	if err != nil || len(positional) == 0 {
		flags.Usage()
		return ExitUsage
	}
	home := env.ForgeHome(io.Getenv)
	cfg := history.LoadConfig(home)
	db, err := store.Open(store.Path(home))
	if err != nil {
		return Fail(io, "%v", err)
	}
	defer db.Close()
	switch positional[0] {
	case "status":
		var sessions, actions, prompts, texts int
		db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions)
		db.QueryRow(`SELECT COUNT(*) FROM actions`).Scan(&actions)
		db.QueryRow(`SELECT COUNT(*) FROM prompts`).Scan(&prompts)
		db.QueryRow(`SELECT COUNT(*) FROM history_text`).Scan(&texts)
		fmt.Fprintf(io.Stdout, "History: %s\nStored: %d sessions, %d prompts, %d tool actions, %d text entries\nFile: %s\n", history.Describe(cfg), sessions, prompts, actions, texts, store.Path(home))
	case "enable", "disable":
		cfg.History.Mode = history.Metadata
		if positional[0] == "disable" {
			cfg.History.Mode = history.Off
		} else if *full {
			cfg.History.Mode = history.Full
		}
		if err := history.SaveConfig(home, cfg); err != nil {
			return Fail(io, "%v", err)
		}
		fmt.Fprintln(io.Stdout, "History: "+history.Describe(cfg))
		if cfg.History.Mode == history.Full {
			fmt.Fprintln(io.Stdout, "Text is redacted before it is stored (keys, tokens, passwords, connection strings), but redaction is pattern-based: avoid pasting secrets into prompts.")
		}
	case "retention":
		if len(positional) != 2 {
			flags.Usage()
			return ExitUsage
		}
		days, err := strconv.Atoi(positional[1])
		if err != nil || days < 1 {
			return Fail(io, "give a number of days, at least 1")
		}
		cfg.History.RetentionDays = days
		if err := history.SaveConfig(home, cfg); err != nil {
			return Fail(io, "%v", err)
		}
		history.Purge(db, time.Now().AddDate(0, 0, -days))
		fmt.Fprintln(io.Stdout, "History: "+history.Describe(cfg))
	case "sessions":
		rows, err := db.Query(`SELECT s.id, s.started_at, COALESCE(s.project, s.cwd, ''), COALESCE(s.model, ''), COALESCE(s.input_tokens, 0) + COALESCE(s.cache_read_tokens, 0) + COALESCE(s.cache_write_tokens, 0),
			COALESCE(s.output_tokens, 0), (SELECT COUNT(*) FROM actions a WHERE a.session_id = s.id), (SELECT COUNT(*) FROM actions a WHERE a.session_id = s.id AND a.outcome IN ('denied', 'asked'))
			FROM sessions s ORDER BY s.started_at DESC LIMIT ?`, *limit)
		if err != nil {
			return Fail(io, "%v", err)
		}
		defer rows.Close()
		fmt.Fprintf(io.Stdout, "%-10s %-16s %-28s %10s %8s %6s %6s\n", "session", "started", "project", "input", "output", "tools", "guard")
		for rows.Next() {
			var id, started, project, model string
			var input, output, tools, guarded int
			rows.Scan(&id, &started, &project, &model, &input, &output, &tools, &guarded)
			fmt.Fprintf(io.Stdout, "%-10s %-16s %-28s %10d %8d %6d %6d\n", short(id, 8), strings.Replace(short(started, 16), "T", " ", 1), short(filepath.Base(project), 28), input, output, tools, guarded)
		}
	case "show":
		if len(positional) != 2 {
			flags.Usage()
			return ExitUsage
		}
		rows, err := db.Query(`SELECT at, tool, COALESCE(agent_type, ''), COALESCE(target, ''), outcome, COALESCE(reason, '') FROM actions WHERE session_id LIKE ? || '%' ORDER BY at`, positional[1])
		if err != nil {
			return Fail(io, "%v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var at, tool, agent, target, outcome, reason string
			rows.Scan(&at, &tool, &agent, &target, &outcome, &reason)
			if agent != "" {
				tool = agent + " > " + tool
			}
			line := fmt.Sprintf("%s  %-8s %-28s %s", short(at, 19)[11:], outcome, short(tool, 28), target)
			if reason != "" {
				line += "  (" + short(reason, 90) + ")"
			}
			fmt.Fprintln(io.Stdout, line)
		}
	case "search":
		if cfg.History.Mode != history.Full {
			fmt.Fprintln(io.Stdout, "Text is only stored in full mode (`claudeforge history enable --full`).")
		}
		hits, err := history.Search(db, strings.Join(positional[1:], " "))
		if err != nil {
			return Fail(io, "%v", err)
		}
		for _, h := range hits {
			fmt.Fprintf(io.Stdout, "%s %s %-9s %s\n", short(h[0], 8), short(h[1], 16), h[2], h[3])
		}
	case "export":
		w := io.Stdout
		if *out != "" {
			file, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
			if err != nil {
				return Fail(io, "%v", err)
			}
			defer file.Close()
			buffered := bufio.NewWriter(file)
			defer buffered.Flush()
			w = buffered
		}
		n, err := history.Export(db, w)
		if err != nil {
			return Fail(io, "%v", err)
		}
		if *out != "" {
			fmt.Fprintf(io.Stdout, "Exported %d records to %s\n", n, *out)
		}
	case "delete":
		what := ""
		switch {
		case *all:
			what = "every recorded session"
		case *session != "":
			what = "session " + *session
		case *before != "":
			if _, err := time.Parse("2006-01-02", *before); err != nil {
				return Fail(io, "--before takes a date like 2026-01-31")
			}
			what = "every session started before " + *before
		default:
			flags.Usage()
			return ExitUsage
		}
		if !*yes {
			fmt.Fprintf(io.Stdout, "This permanently deletes %s from %s. Nothing was changed; repeat with --yes.\n", what, store.Path(home))
			return ExitOK
		}
		switch {
		case *all:
			err = history.DeleteAll(db)
		case *session != "":
			err = history.DeleteSession(db, *session)
		default:
			cutoff, _ := time.Parse("2006-01-02", *before)
			err = history.Purge(db, cutoff)
		}
		if err != nil {
			return Fail(io, "%v", err)
		}
		fmt.Fprintf(io.Stdout, "Deleted %s.\n", what)
	default:
		flags.Usage()
		return ExitUsage
	}
	return ExitOK
}

func short(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
