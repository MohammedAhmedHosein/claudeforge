# Platforms

ClaudeForge is one static binary per platform (no CGO): macOS, Linux and Windows on amd64 and arm64.

| | macOS / Linux | Windows |
|---|---|---|
| Installer | `install/install.sh` (curl or wget, sha256sum or shasum) | `install/install.ps1` (PowerShell 5.1 or 7) |
| Binary | `~/.local/bin/claudeforge` | `%LOCALAPPDATA%\Programs\claudeforge\bin\claudeforge.exe`, added to the user PATH |
| ClaudeForge data | `~/.claudeforge` | `%USERPROFILE%\.claudeforge` |
| Claude Code config | `$CLAUDE_CONFIG_DIR` or `~/.claude` | same, under `%USERPROFILE%` |
| Hooks | exec form `claudeforge hook <event>`, no shell | the same; Windows resolves `claudeforge.exe` on PATH |
| Gate commands | run with `sh -c` | run with `cmd /C` |

## Guard on Windows

The guard parses commands POSIX-style. For the PowerShell tool it first turns backslashes into forward slashes, so `C:\Users\me` is read as a path, and it recognises `Remove-Item -Recurse` (and its abbreviations), `rm -r`, `del /s` and `rd /s` against drive roots, `C:\Windows`, `C:\Users\<name>`, `Program Files` and `$env:USERPROFILE`. PowerShell-only syntax beyond that (script blocks, `Invoke-Expression`, the pipeline object model) is not analysed; the permission rules and the user's approval remain the backstop.

Reviewer agents on Windows may run a short list of read-only PowerShell commands (`Get-Content`, `Get-ChildItem`, `Select-String`, `Test-Path` and similar); anything else is refused.

## Verification status

- All six targets compile (`make cross`), and `go vet` plus the test binaries compile for Linux and Windows.
- The full test suite runs on macOS (arm64) in development.
- The CI matrix (`.github/workflows/ci.yml`) runs the suite on Ubuntu, macOS and Windows and tests `install.ps1`. Until those runs pass, Linux and Windows behaviour at run time is not verified.
