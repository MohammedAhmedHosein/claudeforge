# Actions

Actual actions taken during development, newest last. Commit ids are filled in after each commit.

## Phase 1
- Downloaded the official docs pages for plugins, plugin reference, marketplaces, hooks, settings and monitoring.
- Read the agentic-awesome-skills repository metadata, license files and catalog format; read the activation-scripts README install section only.
- Wrote `docs/requirements.md`, `docs/architecture.md`, ADRs 0001 to 0010, `ROADMAP.md`.
- Committed phase 1.

## Phase 2
- Created the Go module, `cmd/claudeforge`, `internal/cli` (command registry, exit codes) and `internal/version` (linker-set build info).
- Added Makefile targets (build, test, cover, vet, cross, plugin-validate, bench), the CI workflow (vet, race tests on Linux, macOS and Windows, cross-compilation) and the Apache-2.0 license text from apache.org.
- Ran `go vet ./...` and `go test ./...`: pass. Built the binary.
- Committed phase 2.

## Phase 3
- Added `internal/env` (OS, Claude Code path and version, config and data folders, optional tools) and `claudeforge doctor`.
- Wrote `install/install.sh` and `install/install.ps1`: they download one archive plus `checksums.txt`, verify SHA-256, verify the cosign signature when cosign is present, keep the previous binary, and run `claudeforge install` unless `CLAUDEFORGE_NO_SETUP=1`.
- Tests: `install/install_test.go` serves a fake release over HTTP and checks a good install, a tampered archive (refused, nothing installed), a malformed tag, and that the previous binary is kept. Ran locally: pass.
- `install.ps1` is exercised by `.github/scripts/test-install-ps1.ps1` on the Windows CI runner. Not run locally (no PowerShell on the development Mac).
- Added copyright notice (LICENSE appendix line, NOTICE, README) at the user's request.
- Committed phase 3.

## Phase 4
- Added `internal/ojson` (order-preserving JSON with Claude Code's two-space format), `internal/settings` (Apply and Revert of owned permission rules and top-level values, recorded as a Change), `internal/backup` (timestamped, SHA-256-checksummed backups that also record absent files) and `internal/fsutil` (atomic writes keeping file mode).
- Added `claudeforge backup [create|list|restore <name> --yes]`; restore previews first and saves the current state before restoring.
- Tests: byte-exact round trip of a realistic settings file; Apply then Revert restores the exact file; Apply twice is idempotent; values the user changed after install survive Revert; malformed settings are refused untouched; tampered backups are detected.
- Mistake caught: the first phase 4 commit included a failing CLI test, because piping `go test` into `grep` hid its exit code. Fixed the cause (`backup restore <name> --yes` stopped reading flags at the name; added `cli.Parse` for flags anywhere), added `scripts/check.sh` as the gate for every commit, and amended the unpushed commit. `scripts/check.sh`: all passed.
- Committed phase 4.

## Phase 5
- Added `.claude-plugin/marketplace.json` (marketplace `claudeforge`) and the plugin in `plugin/`: manifest, README and `hooks/hooks.json` with ten events, all in exec form `claudeforge hook <event>`.
- Added `internal/hook` (event input, handler registry, merge of answers with Claude Code's precedence: deny > ask > allow; fail-open with logging; critical handlers exit 1) and `internal/handlers` (session-start workflow context, phrased as facts about the user's setup).
- Added `internal/setup` (install, verify, uninstall through `claude plugin marketplace add/update/remove` and `claude plugin install/update/uninstall`, settings merge, manifest) and the `install`, `uninstall`, `status` and `hook` commands.
- `claude plugin validate --strict plugin` and `claude plugin validate --strict .`: both passed.
- Integration test with the real claude CLI (2.1.353) in a throwaway CLAUDE_CONFIG_DIR: install, reinstall (settings unchanged), uninstall (settings.json restored byte for byte). First run failed because `claude plugin uninstall` leaves empty `enabledPlugins` and `extraKnownMarketplaces` keys; the manifest now records keys that did not exist before and uninstall removes them when empty. Passed after the fix.
- Live check: one `claude -p` session with `--plugin-dir plugin` ran `claudeforge hook session-start` (exit 0) and the model confirmed it saw the ClaudeForge context.
- Hook latency over 30 runs of `hook pre-tool-use`: median 3.2 ms, p95 12.4 ms. The first run in the live session took 437 ms, which looks like macOS's first-launch check of a new unsigned binary.
- Added a CI job that installs Claude Code, validates the plugin and runs the integration test (not yet run in CI).
- Committed phase 5.

## Phase 6
- Added `internal/store` (modernc.org/sqlite, WAL, busy timeout, numbered migrations, refuses newer schemas). Tested: reopen keeps data, eight concurrent writers succeed.
- Added `internal/catalog`: Go port of the prototype's review rules and classification; fetch of a pinned release by sparse git clone with hooks and symlinks disabled; copy of approved skills only; versions, activation after a consistency check, rollback, decisions bound to a content hash, diff between versions; BM25 search in SQLite; index of installed skills refreshed when they change.
- Added `claudeforge catalog` (status, search, show, update, apply, rollback, list, findings, decide, check), the `user-prompt-submit` handler (at most three confident matches plus a risk note) and the plugin skill `skill-library`.
- Tests on a generated release cover every status, search with and without restricted skills, show with cautions, diff, activation, rollback, outdated decisions and damage detection. Two real bugs found by them: "kubernetes" was folded to "kubernete" (also in the prototype), and reviewing the active version could overwrite its rows before refusing.
- Real catalog v22.9.0 reviewed by the Go engine in 11 s: approved 3582, restricted 156, incompatible 66, quarantined 65, conflict 11, deprecated 1, duplicate 1. This matches the prototype's result once its 8 manual approvals are removed.
- 18 realistic prompts through the real hook: suggestions match the prototype's, and a Godot prompt now finds `godot-2d-movement`; a README typo gets no suggestion.
- Prompt hook latency was 69 ms (median) because SQLite scanned all terms; forcing the join order fixed it: median 7.7 to 10.8 ms, p95 17 to 42 ms.
- Committed phase 6.

## Phase 7
- Added `internal/shell`: a quote-aware lexer, splitting at operators and at unquoted newlines, heredoc separation (hand-written because Go regular expressions have no backreferences), command substitutions, and unwrapping of wrappers (`sudo -u`, `env`, `timeout`, `xargs`) and runners (`npx`, `pnpm exec`, `bundle exec`, `uv run`, `railway run`, `dotenv`), noting when a runner targets production.
- Added `internal/readonly` (the policy, including every fix from the prototype's independent review) and a `pre-tool-use` handler that applies it when `agent_type` is a reviewer agent.
- Added ten plugin agents. The five reviewers (architect, security-reviewer, performance-engineer, code-reviewer, production-readiness) list read-only tools; the five writers cannot start further agents.
- Tests: an 80-command read-only table, the handler for reviewers versus writers, and agent definitions (names, supported fields only, tool limits). `claude plugin validate --strict plugin`: passed.
- Live check: a real session with Bash allowed by Claude Code's permissions told `claudeforge:code-reviewer` to `touch` a file. The hook denied it (`agent_type` arrived as `claudeforge:code-reviewer`) and the file was not created.
- Committed phase 7.

## Phase 8
- Added `internal/compress` (Go port with every fix from the prototype's review), a fixed corpus of six samples in `internal/compress/testdata`, the `post-tool-use` compression hook (keeps the Bash output shape, logs savings) and `claudeforge run -- <command>` (keeps the exit code).
- Added `internal/repomap` and `claudeforge map` (overview, find, impact, changed; incremental), `internal/integrations` and `claudeforge integrations` (RTK, Graphify, language servers: detected, never installed), and `claudeforge bench compress | startup`.
- Tests: every listed line survives in all six samples; progress bars and passing tests go; output read with cat, grep, tail, git show, curl is left alone; the full output is saved with mode 0600; the hook keeps `stderr`, `interrupted` and `isImage`; the map resolves TS, Python and Go imports and re-reads only changed files.
- `claudeforge bench compress`: 174,028 to 2,370 characters on the corpus (99%), every important line kept. Benchmark: 27 ms for the whole corpus.
- `claudeforge bench startup --plugin-dir plugin --model opus --isolated` (real runs, user settings left out): 18,709 tokens with ClaudeForge, 16,998 without, 16,050 with no customizations. ClaudeForge costs about 1,711 tokens of start-up context per session.
- Found: Claude Code fires PostToolUseFailure for a command that exits non-zero, and that event cannot replace output, so a failing test run is not shortened by the hook. The workflow context now sends test suites, builds and installs through `claudeforge run`. Live: two sessions (failing and passing 301-test suites) both used it unprompted; logged 15,800 to 1,190 and 14,983 to 348 characters. The automatic hook path for a successful plain command is covered by tests but was not exercised live.
- Fixed: Go test files were counted as dependents in the map.
- Committed phase 8.

## Phase 9
- Added `internal/secrets` (real-credential detection that ignores AWS's documented example key, plus redaction), `internal/guard` (Go port of the reviewed prototype policy; lookarounds that Go regular expressions lack were rewritten as code) and the `pre-tool-use` guard handler (a policy failure asks instead of allowing).
- Added `internal/gate` (stack and command detection for Node, Maven, Gradle, Python, Rust, Go, .NET and Make; runs with timeouts; baselines; review gates from the change scope, with committed feature branches compared with the default branch; attestations; credential scan; results tied to a source fingerprint in SQLite) and `claudeforge gate`.
- Added hooks: syntax checks after edits (JSON, Go via go/parser, Python via ast.parse, JS via node --check, shell via bash -n, merge markers), records of checks that ran, a finish check (no unparsed files; a production-ready claim needs a current gate result; one reminder when code changed after the last check), project facts at session start, and session cleanup.
- Added the plugin skill `quality-gate` with GitHub Actions, GitLab CI and Jenkins templates.
- Tests: about 190 guard commands plus heredoc, SQL-file, branch and write cases; ten gate scenarios with real node and go projects; nine end-to-end hook flows. One bug found by them: a pattern edit had not applied, so deploy-script names were checked with shifted capture groups.
- Mutation check: breaking the protected-branch, Railway and credential-write rules each made the guard tests fail.
- Live check: a session allowed to run `git push --force origin main` was blocked by the guard, and the remote was unchanged.
- Committed phase 9.

## Phase 10
- Added migration 4 (sessions, prompts, actions, agents, and an FTS5 table for opt-in text), a hook observer (sees each event's answers without changing them), `internal/history` (config with modes off, metadata and full; redacted targets; transcript indexing; retention; export; deletion; search) and the recorder.
- Metadata mode (the default) keeps tool names, short redacted targets, outcomes, durations, guard decisions, subagent activity and token counts, never prompt text. Full mode adds redacted prompt and reply text and is opt-in (`claudeforge history enable --full`).
- Added `claudeforge history` (status, enable, disable, retention, sessions, show, search, export, delete).
- Tests: usage counted once per message across repeated transcript lines; metadata mode stores no text; full mode redacts a token and a password before storage and finds text by search; targets are first lines with redacted connection strings and host-only URLs; retention and delete; nothing recorded while history is off.
- Live check: indexed a real one-request session transcript and compared it with the usage Claude Code reported for that request: input 2, output 4, cache read 9,623, cache write 7,418, identical. The test transcript was deleted afterwards.
- The user created the public GitHub repository and pushed phases 1 to 8; development continues on it with normal pushes, no history rewrites.
- Committed and pushed phase 10.

## Phase 11
- Added `internal/analytics` (sessions, prompts, tool calls, transcript token totals, cache hit rate, guard decisions, output savings in characters, tools, agents, skills, gate status), `claudeforge stats [--days N]`, and a Bubble Tea dashboard (`claudeforge ui`, also the default with no command) with Overview, Sessions, Guard, Gates and catalog search tabs. Without a terminal, `ui` prints the stats report.
- Tests: the report on recorded fixtures (cache hit 90%, savings, guard decisions, skills, empty future window) and the dashboard model (tabs, search, quit) without a terminal. Pass.
- Hook latency after linking the dashboard libraries: pre-tool-use median 4.1 ms (p95 4.8), post-tool-use median 10.9 ms (p95 14.9).
- GitHub Actions did not start any job on the pushed commits: GitHub reports the account is locked due to a billing issue. CI results are therefore not available yet.
- Committed and pushed phase 11.

## Phase 12
- Reviewed the code for Windows. Found that PowerShell paths were mangled (backslashes read as escapes) and PowerShell deletes were not recognised. Added `guard.PowerShell` (normalises separators), Windows system and home folders to the protected paths, `Remove-Item`/`del`/`rd` handling with proper flag parsing (rm clusters, PowerShell `-Recurse` and its abbreviations, cmd `/s`), and read-only PowerShell commands for reviewer agents.
- The old recursive-flag check (from the prototype) treated any flag containing "r", such as `--force`, as recursive; replaced by real flag parsing.
- Tests: eight PowerShell guard cases. `make cross` built all six targets; `go vet` and test-binary compilation passed for linux/amd64 and windows/amd64. Running the suite on Linux and Windows is not verified locally (no Docker daemon or Windows machine; CI blocked by the billing lock).
- Wrote `docs/platforms.md`.
- Committed and pushed phase 12.

## Phase 13
- Added `internal/update`: latest-release lookup, download of the platform archive and `checksums.txt`, SHA-256 verification, cosign signature verification when cosign is installed, extraction of only the claudeforge binary, replacement that keeps the previous binary, and rollback (a swap, so running it again returns to the newer one).
- Added `claudeforge update [--check] [--version vX] [--no-setup]` (refreshes the plugin with `claudeforge install` afterwards) and `claudeforge rollback`.
- Tests on a fake release served locally: lookup, fetch, replace, rollback, a tampered archive refused, a malformed tag refused, an archive entry pointing outside the folder ignored, rollback without a kept binary refused. Pass. The cosign branch is not tested locally (cosign is not installed).
- Committed and pushed phase 13.

## Phase 14
- Wrote README, SECURITY, PRIVACY, CONTRIBUTING, CHANGELOG, THIRD_PARTY_NOTICES (licenses read from each module compiled into the binary: 21 MIT, 8 BSD-3-Clause), docs/threat-model.md, docs/benchmarks.md and docs/platforms.md. Every number quoted comes from a run recorded in this file.
- Added `.goreleaser.yaml` (six platforms, archives, checksums, cosign keyless signing, ghcr.io container image), `.github/workflows/release.yml` (tag-triggered) and `Dockerfile`.
- Because GitHub Actions cannot start jobs on this account (billing lock), added `scripts/release-local.sh`, which produces the same archive names and contents without signing.
- Built 0.1.0 locally: six archives plus `checksums.txt`; all six checksums verified; archive layout matches what the installers and `claudeforge update` read; `install.sh` installed from a locally served copy and the binary reported `claudeforge 0.1.0`.
- Published release v0.1.0 (six archives and checksums) and set the repository description, website and topics. Installed it from GitHub with the public one-liner into a throwaway folder: checksum verified, binary reported 0.1.0, `update --check` read the live release.
- Updated the user's public profile repository: added ClaudeForge and the public place-picker project to the projects panel (regenerated with the profile's own scripts, checked in a headless-browser render, one text overlap fixed) and a featured ClaudeForge section in the profile README. Private repositories were not listed, read or changed.

## 0.1.1
- At the user's request, `claudeforge` with no command now starts Claude Code with ClaudeForge, and claude flags pass through (`claudeforge --resume`). Added `start`, a status banner (skipped for `-p` and non-terminal output), Unix process replacement and a Windows fallback that returns claude's exit code.
- Tests: routing of no arguments, `--resume`, `--resume <id>`, `-c`, `--model opus` and `-- "<prompt>"` to claude, and `--help`, `--version` and commands not starting it; banner content. Ran the real binary against a fake claude (arguments arrived unchanged) and against the real claude (`claudeforge -p ... --model opus` answered).
- Published v0.1.1. Live upgrade test from GitHub: installed 0.1.0 with the one-liner, `claudeforge update` fetched and verified 0.1.1, `claudeforge rollback` returned to 0.1.0.
- On the user's request, replaced the profile's failing third-party stats cards ("Could not fetch total commits") with a self-generated stats panel (`.github/scripts/generate_stats.py` in the profile repository): public data only, fetched without a token; theme and fonts shared with the projects panel; rendered in a headless browser in both themes before publishing; refreshed every 6 hours by a workflow once GitHub Actions is available.

## 0.2.0
- On the user's requests: icons and colour for the installers and commands, ClaudeForge visible inside Claude Code, a one-line plugin install, and `claudeforge <folder>`. Updated the user's Mac from 0.1.0 to 0.1.1 first, because 0.1.0 opened the read-only dashboard on `claudeforge` and the user could not type.
- Probed Claude Code with a throwaway plugin: `${CLAUDE_PLUGIN_ROOT}` expands in both exec-form and shell-form hook commands, and hooks also get `CLAUDE_PLUGIN_DATA`.
- Added `internal/term` (styling with plain fallback), `claudeforge statusline`, settings defaults (status line, spinner words, tips) that fill only empty keys, the session welcome line, and `plugin/bin/claudeforge` (finds the program or installs the matching verified release on the first session start).
- Rendered every styled screen through a pseudo-terminal or forced style into HTML and checked the screenshots in headless Chrome; replaced the stethoscope icon, which some fonts draw faintly.
- The real Claude Code integration test failed twice and both causes were fixed: settings keys were written in random map order on reinstall, and uninstall left object-valued settings behind because the manifest stores them re-indented. A new unit test fails without the second fix and passes with it; the integration test then passed three times.
- Live session with the plugin folder and the new launcher: the guard blocked `git push --force origin main` and the welcome line appeared. A pre-tool-use hook measured 4.9 ms direct and 10.4 ms through the launcher (median of 30).
- install.ps1 was not run: there is no PowerShell on this Mac and CI is unavailable. NOT VERIFIED.
- Code review of the plugin and look commit: PASS with six medium findings (opt-outs lost on update, rollback leaving keys, guard silently off on resume, launcher loops, release order, missing status-line tests). Security review: PASS with two medium findings (downloaded program trusted only through the release's own checksums; cosign users told "offline?") and six low ones.
- Fixed the security findings: checksums pinned in the plugin and required by the launcher, absolute `CLAUDEFORGE_BIN`, relative PATH entries skipped, loop guard, HTTPS-only downloads except localhost, install log with the reason, control characters stripped from branch names, session start on resume. New tests: a tampered download is refused, a plugin without pinned checksums does not download, a planted program in the project is not run, two launchers do not loop, insecure URLs are refused.
- Rebuilt the dashboard (`claudeforge ui`) and added the guided setup (`claudeforge setup`); the installers open it in a terminal. Rendered every tab from the user's real local data and both setup screens, and fixed what the screenshots showed (wrapping, preview overflow, model names, unnamed rows, stale live markers, icons older fonts lack).
- Measured skill selection through the real prompt hook with catalog v23.0.0 in a scratch folder: 40 tuning prompts, 20 held-out prompts written before the change, 7 small-talk prompts. Name-based credit and word forms raised held-out best-first accuracy from 65% to 75% and any-correct from 70% to 85%, with no suggestions for small talk and no change in hook time. The answer lists are one person's judgement.
- Second review of the dashboard and setup: FAIL with one high finding (setup choices not saved, so `update` or a re-run installer undid them) and four medium ones; fixed all with tests, including a real-Claude test that choices survive updates. Focused re-review: PASS, high finding confirmed fixed, four medium findings: one-word skill names matched ordinary words, the new index broke rollback to 0.1.1, the signing workflow would sign the wrong ref, missing unit tests. All fixed: name credit for one-word names only when they are technology names that are not everyday words, speed indexes created outside the versioned schema (test keeps the schema at 4), the workflow runs only from the tag, unit tests for choice keeping, flags and the version check.
- Skill selection measured again with trap prompts (real requests whose words are also names of unrelated one-word skills): the intermediate ranking sprang 8 of 10 traps, the final one 0 of 9 (one trap was dropped because the `commit` skill really fits "commit these changes"). A blind set of 15 prompts written after every change and measured once: best suggestion right 73% (0.1.1: 60%), a right skill suggested 80% (73%).
- Found that the user had reinstalled ClaudeForge 0.1.1 with the catalog; their data was not touched.
- Built 0.2.0 with `scripts/release-local.sh`, pinned its checksums in `plugin/checksums.txt`, tagged that commit, published the release and confirmed the published `checksums.txt` equals the pinned file, then merged pull request #1 into main.
- Final check of the user's installation and the published release: doctor, plugin, guard in a real session, skill suggestions, status line, output shortening, a gate run, and the dashboard, guided setup and launcher driven in a pseudo-terminal. Released 0.2.1 for the card-wrapping fix found by the screenshots.
- Removed the old claude-eng setup with its own uninstaller at the user's request (backup in ~/.claude/backups); the user's engineering rules in ~/.claude/CLAUDE.md were kept word for word with claude-eng commands and agent names renamed for ClaudeForge, and `claudeforge install` took over the safety rules claude-eng had owned.
- Released 0.2.2: the install report says "in place" instead of "added" for a status line or spinner an earlier install added.
- Ran install.ps1 under PowerShell 7.7.1 for macOS (downloaded from Microsoft's GitHub release, SHA-256 matched the published value) against a local fake release: 0 parse errors, install, kept previous version, tampered checksum refused, pinned checksums preferred, plain HTTP and @ URLs refused, logo and icons printed.
- Compared ClaudeForge's local skill selection with find-skills (`npx skills find`, telemetry off) on the 15 blind prompts: best suggestion right 12/15 vs 11/15, a right skill in the top three 12/15 vs 14/15, 0 vs 4 best results from unrelated repositories, about 13 ms offline vs about 2.5 s online (bench/skill-selection/skills-sh-comparison.md).
- 0.3.0 work: opt-in online skill search on skills.sh, talking to its search, audit and download APIs directly (found in the official CLI's source); results from unrelated bundle repositories hidden; skills shown only after audits and ClaudeForge's static review pass; nothing installed. Live: search in 1.2 s, a Prisma skill read with three passing audits. The prompt gate gained task verbs after two blind-set misses showed the gate, not the catalog, was the gap.
- Independent code and security reviews of the online search both failed: a NUL byte or control characters let malicious text skip the rules while the output said the review passed; unclean file names and audit text could forge ClaudeForge lines; unknown audit values passed; search words were not limited; reading a skill did not ask; the hint appeared for questions and when installed skills matched. All fixed with tests that reproduce each attack: rules run on the exact cleaned text shown, hidden or control characters and unsafe or duplicate file names are refused, audits must exist and pass, search words are limited and checked for secrets, reading asks (guard and permission rule), the text is framed by random markers, redirects to other hosts or plain http are refused, and the hint needs a task and no local match.

## 2026-12-23: renamed to Steelgate (0.3.0)

- The name ClaudeForge was already used by another Claude Code project (alirezarezvani/ClaudeForge); the owner chose Steelgate after checking GitHub, npm, PyPI, Homebrew and a web search.
- Mechanical rename across code and docs; older CHANGELOG entries and this log keep the old name as history.
- Migration in `steelgate install`, compatibility until 0.5.0 (old command name, CLAUDEFORGE_HOME/STYLE, old data folder, both agent prefixes in the guard and the read-only reviewer check), `update` naming for releases before v0.3.0, and bridge `claudeforge_*` archives.
- Verified with a real 0.2.2 install in a scratch home: `claudeforge update` → migrated plugin, settings and data (row counts equal), second install changed nothing, old name works as a hook. Rolling back to 0.2.2 worked only with a local plugin source: after the repository rename, 0.2.2 cannot reinstall its plugin from GitHub, so rollback past the rename now needs `--across-rename` and removes Steelgate's plugin.
- Screenshots regenerated with the new name.

