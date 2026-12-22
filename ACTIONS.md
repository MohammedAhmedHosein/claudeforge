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
