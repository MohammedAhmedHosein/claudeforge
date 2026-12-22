# Platforms

ClaudeForge is one static binary per platform (no CGO): macOS, Linux and Windows on amd64 and arm64.

| | macOS / Linux | Windows |
|---|---|---|
| Installer | `install/install.sh` (curl or wget, sha256sum or shasum) | `install/install.ps1` (PowerShell 5.1 or 7) |
| Prerequisites (the plan is shown and the user asked once) | Claude Code via `https://claude.ai/install.sh`; git via Homebrew, apt, dnf, yum, pacman, zypper or apk; on a Mac without Homebrew it opens Apple's Command Line Tools installer and asks you to run the installer again | Claude Code via `https://claude.ai/install.ps1` (in a separate PowerShell); Git for Windows via `winget install Git.Git`, which accepts the winget source and Git license agreements and may ask for administrator permission; without winget, a link to download Git. Claude Code's folder (`%USERPROFILE%\.local\bin`) is added to the user PATH when it is missing there |
| Binary | `~/.local/bin/claudeforge` | `%LOCALAPPDATA%\Programs\claudeforge\bin\claudeforge.exe`, added to the user PATH |
| ClaudeForge data | `~/.claudeforge` | `%USERPROFILE%\.claudeforge` |
| Claude Code config | `$CLAUDE_CONFIG_DIR` or `~/.claude` | same, under `%USERPROFILE%` |
| Hooks | the plugin's launcher `bin/claudeforge` (POSIX sh) starts `claudeforge hook <event>` | the same launcher, run by Claude Code through Git Bash; it finds `claudeforge.exe` on PATH or in the installer's folder |
| Gate commands | run with `sh -c` | run with `cmd /C` |

## Guard on Windows

The guard parses commands POSIX-style. For the PowerShell tool it first turns backslashes into forward slashes, so `C:\Users\me` is read as a path, and it recognises `Remove-Item -Recurse` (and its abbreviations), `rm -r`, `del /s` and `rd /s` against drive roots, `C:\Windows`, `C:\Users\<name>`, `Program Files` and `$env:USERPROFILE`. PowerShell-only syntax beyond that (script blocks, `Invoke-Expression`, the pipeline object model) is not analysed; the permission rules and the user's approval remain the backstop.

Reviewer agents on Windows may run a short list of read-only PowerShell commands (`Get-Content`, `Get-ChildItem`, `Select-String`, `Test-Path` and similar); anything else is refused.

## Verification status

- All six targets compile (`make cross`), and `go vet` plus the test binaries compile for Linux and Windows.
- The full test suite runs on macOS (arm64) in development.
- `install.ps1` was run under PowerShell 7.7.1 for macOS (2026-12-22) against a local fake release: it parses without errors, installs and keeps the previous version, refuses a tampered checksum, prefers checksums pinned in the plugin, refuses plain HTTP to remote hosts and URLs containing `@`, and prints the logo and icons. Not covered by that run: Windows PowerShell 5.1, the Windows console, setting the user PATH, and the plugin launcher under Git Bash.
- The CI matrix (`.github/workflows/ci.yml`) runs the suite on Ubuntu, macOS and Windows and tests `install.ps1`. GitHub Actions is unavailable for this repository at the moment, so Linux and Windows behaviour at run time is not verified by CI.

## Installer prerequisite step: what was verified

- `install.sh`: Go tests with stand-ins for Claude Code, git and Anthropic's installer (ready, installed with consent, left alone without consent, old version updated, insecure installer URL refused, and a piped `curl | sh` run whose child reads stdin). Syntax checked with sh and dash.
- `install.ps1`: run under PowerShell 7.7.1 on macOS against local stand-ins: the same cases, a URL with quotes refused, Git missing with no winget, and a `-NonInteractive` console (treated as "no"). **Not yet run on real Windows**, so the winget path and Windows PowerShell 5.1 are not verified.
