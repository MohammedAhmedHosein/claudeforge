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
