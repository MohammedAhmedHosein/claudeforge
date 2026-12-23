# Changelog

All notable changes are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Improved
- One command now sets up a fresh computer: the installers check for Claude Code (2.1.300 or newer) and Git, show exactly what they would run, and with your consent install what is missing (Claude Code with Anthropic's official installer; Git with winget on Windows, which accepts its license agreements, or with Homebrew, Apple's Command Line Tools or the system package manager) or update an old Claude Code. Without a terminal to ask, they install nothing unless `CLAUDEFORGE_YES=1`. When Claude Code is still missing, ClaudeForge is installed and tells you to run `claudeforge install` once Claude Code is there, instead of failing; the PATH advice covers Claude Code's folder too.
- Windows: if setup fails when the installer was started with `irm … | iex`, the error stays on screen instead of the window closing.
- README: the Windows line comes first, with a warning not to run the macOS/Linux line through WSL.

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
