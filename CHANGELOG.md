# Changelog

All notable changes are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org/).

## [0.3.1] - 2026-12-24

### Added
- `steelgate shell install`: Steelgate in your terminal.
  - **Logo and status:** each new terminal opens with the STEELGATE logo and one line of live status (guard, reviewed skills, sessions this week, the project's last gate).
  - **Prompt segment:** a small segment in the prompt, on the right in zsh and at the start in bash (🔒, then ✓, ✗ or ● for the last gate). It leaves a right prompt you set yourself alone.
  - **Tab completion** for every command and sub-command.
  - **Oh My Zsh:** a real `steelgate` plugin and a `steelgate` theme. `--theme` switches to the theme, and uninstall puts your old `ZSH_THEME` line back.
  - **Plain zsh and bash:** a marked block in your start-up file. On macOS, bash uses the file login shells read.
  - **Safe for your setup:** it makes a backup first. `steelgate shell uninstall` gives back the files byte for byte. The integration works when `steelgate` is not on PATH yet, with `set -u`, and with your own prompt commands. It turns on no shell option, and at each prompt only `steelgate` itself runs, starting no other program. `STEELGATE_NO_BANNER=1` or `STEELGATE_NO_PROMPT=1` turns one part off.

### Changed
- **The guard follows the permission mode you pick in Claude Code (Shift+Tab).** Blocks, the short never-list such as deleting your home folder or force-pushing `main`, stand in every mode. Asks follow the mode:
  - **auto and bypass:** Steelgate no longer asks; Claude Code's mode decides.
  - **accept edits:** it no longer asks about file edits (commands are still asked about).
  - **manual and plan:** it asks as before.
  - **Asks in every mode:**
    - switching Steelgate off or swapping its source;
    - changing its files or Claude Code's settings and plugins;
    - commands the guard could not check;
    - piping a download into a shell.

    The guard marks which asks may follow the mode, so any other ask keeps asking: an agent cannot turn off its own guard, and an unreadable command does not run silently.
- The guard asks before a command or a file edit changes Steelgate's own files or the Claude Code settings and plugins that switch it on: for example `rm ~/.local/bin/steelgate`, `sed -i` or a redirect into `~/.claude/settings.json`, or a Write to it.

### Fixed
- The guided setup (`steelgate setup`) still showed the old CLAUDEFORGE logo in 0.3.0. It now draws the STEELGATE wordmark from the same place as every other screen, and a test keeps it that way.

### Improved
- The README leads with what Steelgate does and the guard's real answers, and covers the permission modes and the terminal feature. Its screenshots are rebuilt from the current code by `scripts/screenshots.sh`.
- The status line no longer starts `git` in folders outside a repository. It finds the project from its build file, as `gate run` does.

## [0.3.0] - 2026-12-24

### Changed
- **ClaudeForge is now Steelgate.** The name ClaudeForge was already used by another Claude Code project. The command is `steelgate`, the plugin is `steelgate@steelgate`, settings live in `~/.steelgate`, environment variables start with `STEELGATE_`, agents are `steelgate:*`, and the repository is `MohammedAhmedHosein/steelgate`. Existing installs move over by themselves: `claudeforge update` installs Steelgate, which backs up and moves `~/.claudeforge`, replaces the old plugin and settings, and keeps `claudeforge` working as an alias (with a notice) until 0.5.0.

### Added
- Opt-in online skill search on skills.sh for the gaps the local catalog leaves: `steelgate catalog online on|off|status`, `catalog search --online <words>` and `catalog show --online <owner/repo@skill>`, plus a switch in the guided setup (off by default). Search sends at most 6 short words and refuses anything that looks like a path, URL, email or key; results from unrelated bundle repositories are left out. Reading a skill, unlocking a restricted one and turning online search on always ask the user (the guard and a permission rule, with any flag spelling), as does pointing the catalog at another settings folder or skill server, and it is shown only if skills.sh's published audits all pass (a failure stops it before download) and Steelgate's review finds nothing serious. Hidden and control characters are removed before the review, so the reviewed text is exactly the text shown; unsafe file names or several SKILL.md files are refused; refusals never repeat third-party names or text; and the text is framed by random markers. Nothing is installed. Steelgate talks to skills.sh directly, so it needs no Node.js and sends no telemetry. When it is on and nothing local matches, the prompt hook tells Claude it can search.

### Improved
- One command now sets up a fresh computer: the installers check for Claude Code (2.1.300 or newer) and Git, show exactly what they would run, and with your consent install what is missing (Claude Code with Anthropic's official installer; Git with winget on Windows, which accepts its license agreements, or with Homebrew, Apple's Command Line Tools or the system package manager) or update an old Claude Code. Without a terminal to ask, they install nothing unless `STEELGATE_YES=1`. When Claude Code is still missing, Steelgate is installed and tells you to run `steelgate install` once Claude Code is there, instead of failing; the PATH advice covers Claude Code's folder too.
- Windows: if setup fails when the installer was started with `irm … | iex`, the error stays on screen instead of the window closing.
- README: the Windows line comes first, with a warning not to run the macOS/Linux line through WSL.
- The prompt gate recognises more task verbs (prepare, analyse, organise, validate and others, plus model, release, schedule, support and similar words when they are used as a request), so such requests get skill suggestions too, while questions such as "which model are you running?" stay quiet. On the 15 prompts kept apart from tuning, the best suggestion is right 80% of the time and a right skill is suggested 93% of the time; this set guided the verb list, so it is no longer fully blind.

### Fixed
- Plan mode stays in Shift+Tab: since Claude Code 2.1.346 `/plan` can open a sidebar instead, which takes plan mode out of the Shift+Tab cycle. Claude Code keeps classic plan mode when a hook names the `ExitPlanMode` tool, so the plugin's hook now does (and lets it through unchecked). You can also start in plan mode with `steelgate --permission-mode plan`.
- The guard denies `rm -rf` on a wildcard in the first folder under `/` (`/*/`, `/?`, `/U*`) and on all of your home (`~/*`, `~/.*`), and asks about other wildcards in your home (`~/*.log`, `~/D*`).
- Commands that a wrapped program runs as text are checked behind any wrapper (`sudo runuser -l root -c ...`, `nohup script -qc ...`, `timeout 5 flock F -c ...`); wrappers that take a value or an operand (`taskset -c 0`, `flock -w 0.5 F`, `chroot --userspec u:g /`, `systemd-run --on-calendar ...`, `pkexec --user`, `arch -arch`, `ssh-agent -a`) no longer hide the program they run; `taskset ff`, `doas -u root`, `runuser --user`, `unshare --propagation` and `systemd-run -H` no longer hide their program either; `powershell -Command`, `-CommandWithArgs` and `-EncodedCommand` are found after options the guard does not know; `sudo -i -u root`, `sudo -iu root`, `sudo --login` and `doas -s` reading a pipe ask, like `sudo -s`; `bash -o pipefail`, `bash -eo pipefail` and `bash +o posix` reading a pipe are recognised as a shell reading commands; `cmd /r` is read like `cmd /c`; `rm -rf //*`, `/./*`, `~//*` and `/tmp/../*` are recognised as the disk's top or all of home.
- Recording what a hook did stops 8 seconds after the hook started, so a busy history database can no longer push a hook past Claude Code's time limit.
- The guard now denies `rm -rf /*` (and `sudo rm -rf /*`): `/*` was mistaken for a Windows switch such as `/s` and never compared with the protected folders.
- The guard now also reads each command with a real shell parser (mvdan.cc/sh; bash's grammar, else zsh's) and checks every command that parser finds, including heredoc and here-string input by the program that reads it, `export`/`declare` statements, brace expansions, and commands handed to `find -exec`, `trap`, `su`/`flock`/`script` (`-c`, `--command`), `watch`, `cmd /c` and `powershell -c` or `-Command` (their usual spellings); where its own faster reading differs, the stricter verdict wins. It asks when a command cannot be read by either grammar, when a shell, `sudo -s`, `su` or ssh reads commands from a pipe or from `<(...)` (also through `source`, `bash -s` or `< <(...)`), when braces expand past 1,000 words, when a check takes longer than 4 seconds (the hook's limit is 10, after which Claude Code would go ahead unchecked), when a program's name is disguised (globs, `$'\x..'` escapes), for zsh code-running expansions, for SQL client shell escapes and SQL input made by `<(...)`, for PowerShell code run from text or block comments, and for commands over 200 KB. It still cannot see values that only exist when a command runs (variables, file contents): see docs/threat-model.md.
- The guard no longer lets text that only looks like a heredoc hide the lines after it (a `<<` inside quotes, a comment, `<<<`, arithmetic, `${...}` or `$'...'`), and when quotes cannot be paired every line is checked on its own. As a safety net, heredoc bodies not fed to a shell, and quoted text spanning lines, are checked too: anything dangerous in them asks. A heredoc inside `"$(...)"`, as in commit messages, is still recognised.
- The guard asks before Steelgate is switched off (`steelgate uninstall`, `rollback --across-rename`, `claude plugin uninstall|disable steelgate@steelgate`) and before Steelgate is taken from another source (`STEELGATE_BASE_URL`, `_API_URL`, `_MARKETPLACE`, `_BIN`, also under the old names); `steelgate update` downloads only over https (or from this computer).
- The guard now judges the command inside `steelgate run` (and the old `claudeforge run`); before, `run -- git push --force origin main` or `run 'rm -rf ~'` was not checked.
- A `--` in a Steelgate command now ends its options for good, as documented; before, options after the next word were still read.
- The guard compares program and wrapper names without regard to letter case (macOS and Windows run `GIT` or `SUDO` as `git` and `sudo`).

## [0.2.2] - 2026-12-22

### Fixed
- `claudeforge install` and `update` no longer say the status line and spinner were "added" when an earlier install had already added them; they now say "in place".

## [0.2.1] - 2026-12-22

### Fixed
- Dashboard cards keep each line inside the card; a long note no longer wraps and makes one card taller than the others.

### Docs
- The README is rewritten to be quicker to read: icons, diagrams of how the guard, skill selection and verified downloads work, and screenshots rendered from real output.

## [0.2.0] - 2026-12-22

### Added
- Guided setup: `claudeforge setup` lets you tick what ClaudeForge adds (permission rules, status line, spinner words and tips, the reviewed skill catalog) and pick the history mode, then shows each step as it installs. The one-line installers open it when run in a terminal and install the recommended set elsewhere.
- A new live dashboard (`claudeforge ui`): KPI cards, 14-day activity sparklines, token and cache gauges, tool and project charts, and health on the overview; a sessions table with each session's timeline and `c` to continue it in Claude Code in its own folder; guard decisions with filters and full reasons; per-project gate verdicts with `g` to run the gate again; and a skill search that updates as you type, across installed and catalog skills, with a preview. It refreshes every 3 seconds (`p` pauses), and `d`, `u`, `g` and `c` hand the terminal to the command and come back.
- One-line plugin install: `claude plugin install claudeforge --marketplace MohammedAhmedHosein/claudeforge`. The plugin's hooks now run `bin/claudeforge`, a launcher that finds the program or, at the first session start, installs the matching release into `~/.claudeforge/bin` through the bundled verifying installer. It never downloads inside per-tool hooks and lets Claude Code carry on when offline.
- In Claude Code: a ClaudeForge status line (`claudeforge statusline`: project, branch, guard decisions, last quality gate, model, lines changed), forge spinner words and ClaudeForge tips, added by `claudeforge install` only where the user has none, removed by uninstall; `--no-statusline` and `--no-spinner` skip them. Sessions started without the launcher show a ClaudeForge welcome line.
- `claudeforge <folder>` starts Claude Code in that project.
- A logo, icons and colour for the installers, the launcher banner, `install`, `update`, `uninstall`, `rollback`, `status`, `doctor` and the gate report. Output to files and pipes stays plain, `NO_COLOR` is honoured, and `CLAUDEFORGE_STYLE=plain|fancy` overrides the detection.
- `install.ps1` accepts `CLAUDEFORGE_NO_PATH=1`.

### Improved
- Skill selection from the reviewed catalog: a skill named after what the prompt asks for ranks higher (one-word names only when they are technology names, so `go` or `post` are not summoned by ordinary words), word forms match, and the prompt gate understands inflected verbs. On 15 prompts written after the changes and measured once, the best suggestion was right 73% of the time instead of 60%, and a right skill was suggested 80% of the time instead of 73%, with no suggestions for small talk or trap prompts (`bench/skill-selection`, docs/benchmarks.md).

### Security
- The plugin's launcher checks the program it downloads against checksums pinned in the plugin (`plugin/checksums.txt`, written by the release script), not only the release's own `checksums.txt`, and explains a failure with the reason and an install log.
- `CLAUDEFORGE_BIN` must be an absolute path and relative PATH entries are skipped, so a repository cannot plant a program the hooks run; two launchers on PATH no longer start each other.
- Installers refuse plain-HTTP download URLs except localhost, and curl refuses redirects to HTTP.
- Branch and folder names are stripped of control characters before the status line and banner print them.
- The session-start hook also runs on `--resume`, so a resumed first session installs the program instead of silently running without the guard.

### Changed
- `install.sh` gives up on a download that cannot connect within 10 seconds.
- Each hook takes about 5.5 ms longer because it starts through the launcher (see docs/benchmarks.md).

## [0.1.1] - 2026-12-22

### Added
- `claudeforge` with no command starts Claude Code with ClaudeForge, after a one-line status banner. Claude flags pass through unchanged (`claudeforge --resume`, `--continue`, `--model opus`), and `claudeforge -- "<prompt>"` starts with a prompt. On macOS and Linux the launcher hands the terminal to Claude Code directly.

### Changed
- The dashboard is now `claudeforge ui` (it was the default with no command).

## [0.1.0] - 2026-12-22

First release.

### Added
- One-command installers for macOS, Linux (`install.sh`) and Windows (`install.ps1`) that verify the archive's SHA-256 and, with cosign, its signature.
- Native Claude Code plugin and marketplace: ten hook events, ten agents, the `skill-library` and `quality-gate` skills, and a session-start workflow.
- Safety guard for shell commands, PowerShell and file writes (deny and ask), with permission rules as a second layer.
- Read-only enforcement for the five reviewer agents.
- Quality gates for Node, Maven, Gradle, Python, Go, Rust, .NET and Make projects, with baselines, attestations and change scope.
- Reviewed, versioned skill catalog with local search, rollback and per-prompt suggestions.
- Output compression in hooks and `claudeforge run`; repository map; RTK, Graphify and language-server detection; `claudeforge bench`.
- Local history (metadata by default, redacted full text opt-in), analytics, and an interactive dashboard.
- Backups, exact uninstall, verified self-update and rollback.

### Known limitations
- Linux and Windows run-time tests had not run in CI at release time; all targets compile and the test binaries build for both.
- This release was built outside the release workflow, so `checksums.txt` is not cosign-signed; the installers verify checksums only.
