package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/analytics"
	"github.com/MohammedAhmedHosein/claudeforge/internal/catalog"
	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/setup"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
	"github.com/MohammedAhmedHosein/claudeforge/internal/tui"
)

func init() {
	Register(&Command{Name: "stats", Summary: "token use, cache efficiency, guard decisions and savings from local records", Run: runStats})
	Register(&Command{Name: "ui", Summary: "interactive dashboard: sessions, guard decisions, gates and catalog search", Run: runUI})
}

func report(io IO, days int) (*analytics.Report, error) {
	db, err := store.Open(store.Path(env.ForgeHome(io.Getenv)))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return analytics.Build(db, time.Now().AddDate(0, 0, -days))
}

func runStats(io IO, args []string) int {
	flags := flag.NewFlagSet("stats", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	days := flags.Int("days", 7, "period in days")
	if _, err := Parse(flags, args); err != nil {
		return ExitUsage
	}
	r, err := report(io, *days)
	if err != nil {
		return Fail(io, "%v", err)
	}
	fmt.Fprint(io.Stdout, r.Text())
	return ExitOK
}

func dashboardData(io IO) tui.Data {
	var d tui.Data
	problems := setup.Verify(setup.Defaults(io.Getenv))
	if len(problems) == 0 {
		d.Status = []string{"✔ ClaudeForge integration is healthy"}
	}
	for _, p := range problems {
		d.Status = append(d.Status, "! "+p)
	}
	if r, err := report(io, 7); err == nil {
		d.Stats = r.Text()
		d.Guard = r.Decisions
		for _, g := range r.Gates {
			d.Gates = append(d.Gates, g.Name)
		}
	}
	home := env.ForgeHome(io.Getenv)
	if db, err := store.Open(store.Path(home)); err == nil {
		rows, err := db.Query(`SELECT substr(id,1,8), substr(started_at,1,16), COALESCE(project, cwd, ''), COALESCE(input_tokens,0)+COALESCE(cache_read_tokens,0)+COALESCE(cache_write_tokens,0), COALESCE(output_tokens,0) FROM sessions ORDER BY started_at DESC LIMIT 40`)
		if err == nil {
			for rows.Next() {
				var id, at, project string
				var in, out int
				rows.Scan(&id, &at, &project, &in, &out)
				d.Sessions = append(d.Sessions, fmt.Sprintf("%s  %s  %-28s in %8d  out %6d", id, strings.Replace(at, "T", " ", 1), filepath.Base(project), in, out))
			}
			rows.Close()
		}
		db.Close()
	}
	d.Search = func(query string) []string {
		db, err := store.Open(store.Path(home))
		if err != nil {
			return []string{err.Error()}
		}
		defer db.Close()
		active := db.Get("catalog.active")
		if active == "" {
			return []string{"No catalog is active. Run `claudeforge catalog update --apply`."}
		}
		hits, _ := catalog.Search(db, "catalog:"+active, query, 12, false)
		var out []string
		for _, h := range hits {
			out = append(out, fmt.Sprintf("%-38s %s", h.ID, h.Description))
		}
		if len(out) == 0 {
			out = []string{"No match."}
		}
		return out
	}
	return d
}

func runUI(io IO, args []string) int {
	if info, err := os.Stdout.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 || io.Stdout != os.Stdout {
		return runStats(io, nil) // not a terminal: print the report instead
	}
	if err := tui.Run(dashboardData(io), func() tui.Data { return dashboardData(io) }); err != nil {
		return Fail(io, "%v", err)
	}
	return ExitOK
}
