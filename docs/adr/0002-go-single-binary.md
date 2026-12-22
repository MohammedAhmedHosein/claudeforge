# 2. One Go binary for the CLI and every hook

Status: accepted

## Context
Hooks run on every tool call, so start-up time is paid hundreds of times a session. Users are on macOS, Linux and Windows and should not need Python or Node.

## Decision
Write the engine in Go, build with `CGO_ENABLED=0`, and use the same binary for user commands and for hooks (`claudeforge hook <event>`).

## Consequences
Start-up is a few milliseconds and there is no runtime to install. SQLite must be a pure-Go driver (ADR 5). Cross-compilation is a GoReleaser matrix.
