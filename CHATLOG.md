# Development chat log

Sanitized summaries of the development conversation: decisions and outcomes, no personal data or secrets.

## Phase 1: requirements and architecture
- Read the current Claude Code docs on plugins, marketplaces, hooks, subagents, settings and monitoring.
- Findings that shaped the design: hooks receive `agent_type`, so one plugin hook can keep reviewer agents read-only (plugin agents ignore `hooks` frontmatter); a plugin's `bin/` goes on the Bash tool's PATH only; `claude plugin validate --strict` exists for CI.
- Reference repos: agentic-awesome-skills (about 3,900 skills, MIT code and CC BY 4.0 text) is used as a fetched, reviewed catalog. The activation-scripts repo was used only for its one-line install experience; none of its code is used.
- Decisions recorded as ADRs 1 to 10.

## Phase 2: repository foundation
- Chose a small in-house command registry over a CLI framework to keep the dependency list short.
- The user asked that commits carry no co-author trailer; the first commit was amended to remove it.

## Phase 3: CLI and installer
- The installers take only the one-line convenience from the reference project; they verify before running anything and can be read before use.
- Minimum Claude Code version set to 2.1.300 for the hook features used; development used 2.1.353.
- The user asked for the copyright to be in their name: added to LICENSE, NOTICE and README.

## Phase 4: backup and configuration management
- Wrote a small order-preserving JSON layer instead of using `encoding/json` maps, so merged settings keep the user's key order and an uninstall restores the file byte for byte.
- Uninstall removes only the rules ClaudeForge added, never rules the user already had.

## Phase 5: native Claude plugin
- The plugin holds every Claude-facing piece; the CLI only adds owned permission rules and a manifest.
- Workflow guidance is a SessionStart context, not a CLAUDE.md edit, so disabling the plugin removes it.
- Found during testing: Claude Code's own uninstall leaves empty settings keys; ClaudeForge now cleans those it caused.

## Phase 6: skill discovery
- Ported the catalog review from the working prototype so its calibrated thresholds carry over, and cross-checked the Go result against the prototype on the same release.
- Search stays local; at most three suggestions per prompt, only when two or more words match.

## Phase 7: specialized agents
- Read-only reviewers are enforced by a deterministic hook, because plugin agents ignore their own hooks; verified in a live session where the permission system alone would have allowed the write.
- Shell parsing became a shared package for the reviewer policy and the safety guard.

## Phase 8: token optimization
- ClaudeForge's own context cost was measured (about 1,711 tokens per session) and is reported next to the savings; one shortened test run outweighs it.
- Commands are not rewritten automatically (as RTK does), because rewritten commands would stop matching the user's permission rules; `claudeforge run` is recommended instead.

## Phase 9: security and quality gates
- The guard and gate are ports of a prototype that had already been through an independent review; every fix from that review has a regression test here.
- The user asked to publish the project to their GitHub account and show it on their profile once the build is done.

## Phase 10: chat history and action recorder
- Token numbers come from Claude Code's own local transcripts rather than estimates; checked against the usage Claude Code reports.
- The user asked for a professional README, the repository's About section, a release with packages, and an improved GitHub profile, touching public repositories only.

## Phase 11: analytics and terminal interface
- Savings are reported in measured characters, with token figures labelled as estimates; transcript token totals are exact.
- CI on GitHub is blocked by an account billing lock, which only the account owner can resolve.

## Phase 12: cross-platform compatibility
- A Windows review found that PowerShell commands needed their own path handling in the guard; fixed with tests.
- Linux and Windows run-time behaviour stays marked as not verified until CI can run.

## Phase 14: documentation and release
- The README quotes only measured numbers and states the per-session token cost alongside the savings.
- The first release is built locally and published unsigned, and says so; signed releases and the container image come from the release workflow once GitHub Actions is available on the account.

## Release and launcher
- Published 0.1.0 and featured it on the user's public profile.
- The user asked for `claudeforge` to open a ClaudeForge session and `claudeforge --resume` to resume one; the launcher passes every claude flag through instead of re-implementing them.

## 0.2.0: look and one-line plugin install
- The user wanted icons in the installer, update and uninstall, ClaudeForge visible inside Claude Code, a one-line plugin install, and `claudeforge` to open a usable session (0.1.0 opened the dashboard).
- Decided: the status line and spinner settings are added only where the user has none, and uninstall removes them; the plugin launcher downloads only at session start, never in per-tool hooks.
- Declined: backdating commits so the profile looks active since 2021, which would fabricate history.
- Next: a more capable dashboard, and better skill selection from the agentic-awesome-skills catalog, measured on a set of real prompts.
- The user asked for a more powerful, interactive dashboard and an easy setup; both were folded into 0.2.0 so the user updates once.
- The user's goal: ClaudeForge should bring all of agentic-awesome-skills into one place and pick the right skill for each prompt. Decided: keep the catalog searchable rather than installing about 3,600 skills into Claude Code (each installed skill's description is loaded into every session); include the catalog in the guided setup; skills keep their own names; quarantined and restricted skills stay gated. Skill selection was then measured and improved.

## Renamed to Steelgate (0.3.0)

The name ClaudeForge turned out to be used by another Claude Code project, so the owner chose Steelgate after checking GitHub, npm, PyPI, Homebrew and a web search. Entries above keep the old name as history. Existing installs move over by themselves (`claudeforge update`), with the old command name and variables working until 0.5.0. Two independent reviews of the rename found a guard bypass through `steelgate run` (older than the rename), a rollback path that could leave reviewer agents unrestricted, and cases where both plugins stayed installed; all were fixed with tests before release.

