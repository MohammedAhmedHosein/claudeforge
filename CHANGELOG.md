# Changelog

All notable changes are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org/).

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
