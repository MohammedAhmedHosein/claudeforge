package cli

import (
	"context"
	"flag"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/catalog"
	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

const catalogUsage = `usage: claudeforge catalog <command>

  status                         active version and counts
  search <words> [--restricted]  find skills for a task
  show <id> [--authorized]       print one skill for Claude to follow
  update [--tag vX] [--from dir] [--apply]
                                 download and review a release (activates only with --apply)
  apply <tag>                    activate a reviewed release
  rollback [tag]                 return to the previous release
  list <status>                  approved, restricted, quarantined, incompatible, conflict, duplicate, deprecated, invalid
  findings [--text]              why skills are quarantined
  online on|off|status           opt-in online search on skills.sh (off by default)
  search --online <words>        search skills.sh with 1 to 6 words (only when on)
  show --online <owner/repo@skill>  read one after its audits and ClaudeForge's review
  decide <id> approve|quarantine <reason>
                                 record a manual review for that exact content
  check                          is a newer release available?`

func init() {
	Register(&Command{Name: "catalog", Summary: "search, load, update and roll back the reviewed skill catalog", Run: runCatalog})
}

func runCatalog(io IO, args []string) int {
	flags := flag.NewFlagSet("catalog", flag.ContinueOnError)
	flags.SetOutput(io.Stderr)
	flags.Usage = func() { fmt.Fprintln(io.Stderr, catalogUsage) }
	restricted := flags.Bool("restricted", false, "include offensive-security skills")
	authorized := flags.Bool("authorized", false, "the user confirmed authorization for a restricted skill")
	limit := flags.Int("limit", 6, "results")
	tag := flags.String("tag", "", "release tag")
	from := flags.String("from", "", "review a local copy of a release instead of downloading")
	apply := flags.Bool("apply", false, "activate after a clean review")
	text := flags.Bool("text", false, "print the matched lines")
	online := flags.Bool("online", false, "search or read skills.sh instead (opt-in: `claudeforge catalog online on`; sends only the search words)")
	positional, err := Parse(flags, args)
	if err != nil || len(positional) == 0 {
		flags.Usage()
		return ExitUsage
	}
	db, err := store.Open(store.Path(env.ForgeHome(io.Getenv)))
	if err != nil {
		return Fail(io, "%v", err)
	}
	defer db.Close()
	c := catalog.Open(db, env.ForgeHome(io.Getenv), env.ClaudeDir(io.Getenv))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	action, rest := positional[0], positional[1:]
	if *online || action == "online" {
		return runOnline(io, action, rest, *limit, *authorized)
	}
	switch action {
	case "status":
		active := c.Active()
		if active == "" {
			fmt.Fprintln(io.Stdout, "No catalog is active. Run `claudeforge catalog update --apply`.")
			return ExitOK
		}
		var counts, reviewed string
		db.QueryRow(`SELECT counts, reviewed_at FROM catalog_versions WHERE tag = ?`, active).Scan(&counts, &reviewed)
		fmt.Fprintf(io.Stdout, "Catalog %s (reviewed %s) from %s\n  %s\n", active, reviewed, catalog.Upstream, counts)
		if previous := db.Get("catalog.previous"); previous != "" {
			fmt.Fprintf(io.Stdout, "Previous: %s\n", previous)
		}
	case "search":
		if len(rest) == 0 {
			flags.Usage()
			return ExitUsage
		}
		query := strings.Join(rest, " ")
		catalog.RefreshNative(db, env.ClaudeDir(io.Getenv), false)
		native, _ := catalog.Search(db, "native", query, 3, false)
		var library []catalog.Hit
		if active := c.Active(); active != "" {
			library, _ = catalog.Search(db, "catalog:"+active, query, *limit, *restricted)
		}
		for _, h := range append(native, library...) {
			fmt.Fprintf(io.Stdout, "%s\n%18s%s\n", h, "", h.Description)
		}
		if len(native)+len(library) == 0 {
			fmt.Fprintln(io.Stdout, "No match.")
		}
		fmt.Fprintln(io.Stdout, "\nNative skills: use the Skill tool. Catalog skills: claudeforge catalog show <id>")
	case "show":
		if len(rest) != 1 {
			flags.Usage()
			return ExitUsage
		}
		out, err := c.Show(rest[0], *authorized)
		if err != nil {
			return Fail(io, "%v", err)
		}
		fmt.Fprint(io.Stdout, out)
	case "update":
		version := *tag
		if version == "" && *from == "" {
			if version, err = c.LatestTag(ctx); err != nil {
				return Fail(io, "%v", err)
			}
		}
		src, lost := *from, []string(nil)
		if src == "" {
			fmt.Fprintf(io.Stdout, "Downloading %s from %s ...\n", version, catalog.Upstream)
			if src, lost, err = c.Fetch(ctx, version); err != nil {
				return Fail(io, "%v", err)
			}
		} else {
			if version == "" {
				return Fail(io, "--from needs --tag to name the version")
			}
			lost = c.LostFiles(ctx, src)
		}
		previous := c.Active()
		counts, err := c.Review(version, src, lost)
		if err != nil {
			return Fail(io, "%v", err)
		}
		fmt.Fprintf(io.Stdout, "Reviewed %s: %s\n", version, formatCounts(counts))
		if previous != "" {
			if diff, err := c.Diff(previous, version); err == nil {
				for _, key := range []string{"added", "modified", "removed", "lost approval"} {
					fmt.Fprintf(io.Stdout, "  %-14s %d %s\n", key, len(diff[key]), preview(diff[key]))
				}
			}
		}
		if !*apply {
			fmt.Fprintf(io.Stdout, "Not active yet. Activate with: claudeforge catalog apply %s\n", version)
			return ExitOK
		}
		if err := c.Activate(version); err != nil {
			return Fail(io, "%v", err)
		}
		fmt.Fprintf(io.Stdout, "Active catalog: %s\n", version)
	case "apply":
		if len(rest) != 1 {
			flags.Usage()
			return ExitUsage
		}
		if err := c.Activate(rest[0]); err != nil {
			return Fail(io, "%v", err)
		}
		fmt.Fprintf(io.Stdout, "Active catalog: %s\n", rest[0])
	case "rollback":
		target := ""
		if len(rest) > 0 {
			target = rest[0]
		}
		done, err := c.Rollback(target)
		if err != nil {
			return Fail(io, "%v", err)
		}
		fmt.Fprintf(io.Stdout, "Active catalog: %s\n", done)
	case "list", "findings":
		active := c.Active()
		skills, err := c.Skills(active)
		if err != nil || active == "" {
			return Fail(io, "no active catalog")
		}
		ids := make([]string, 0, len(skills))
		for id := range skills {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			s := skills[id]
			if action == "list" && len(rest) == 1 && s.Status == rest[0] {
				fmt.Fprintf(io.Stdout, "%s\t%s\n", id, strings.Join(s.Reasons, "; "))
			}
			if action == "findings" && s.Status == catalog.Quarantined {
				fmt.Fprintf(io.Stdout, "%s  %s\n", id, strings.Join(s.Reasons, "; "))
				for _, f := range s.Findings {
					if f.Level == catalog.Review {
						line := ""
						if *text {
							line = "  " + f.Text
						}
						fmt.Fprintf(io.Stdout, "   %s %s:%d%s\n", f.Rule, f.File, f.Line, line)
					}
				}
			}
		}
	case "decide":
		if len(rest) < 3 {
			flags.Usage()
			return ExitUsage
		}
		version := *tag
		if version == "" {
			version = c.Active()
		}
		if err := c.Decide(version, rest[0], rest[1], strings.Join(rest[2:], " ")); err != nil {
			return Fail(io, "%v", err)
		}
		fmt.Fprintf(io.Stdout, "Recorded. It applies from the next review: claudeforge catalog update --tag <tag>\n")
	case "check":
		latest, err := c.LatestTag(ctx)
		if err != nil {
			return Fail(io, "%v", err)
		}
		fmt.Fprintf(io.Stdout, "Active %s, newest release %s\n", c.Active(), latest)
	default:
		flags.Usage()
		return ExitUsage
	}
	return ExitOK
}

func formatCounts(counts map[string]int) string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return counts[keys[i]] > counts[keys[j]] })
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s %d", k, counts[k])
	}
	return strings.Join(parts, ", ")
}

func preview(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	if len(ids) > 5 {
		return "(" + strings.Join(ids[:5], ", ") + ", ...)"
	}
	return "(" + strings.Join(ids, ", ") + ")"
}
