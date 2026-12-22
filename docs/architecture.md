# Architecture

ClaudeForge has two parts that ship together: a **native Claude Code plugin** (the integration surface) and a **Go CLI** (the engine that the plugin's hooks call and that users run directly).

```mermaid
flowchart LR
  subgraph CC[Claude Code]
    H[Hook events] -->|JSON on stdin| CLI
    S[Plugin skills and agents]
  end
  CLI[claudeforge binary] --> G[guard]
  CLI --> C[compress]
  CLI --> Q[quality gates]
  CLI --> K[skill catalog search]
  CLI --> R[recorder]
  R --> DB[(SQLite ~/.claudeforge)]
  K --> DB
  Q --> DB
  U[User terminal] -->|install, doctor, stats, ui, update| CLI
  CLI -->|claude plugin ...| CC
```

## Components

| Package | Responsibility |
|---|---|
| `cmd/claudeforge` | Entry point; no logic |
| `internal/cli` | Command dispatch and output |
| `internal/env` | OS, architecture, Claude Code version, config directory, available tools |
| `internal/ojson` | Order-preserving JSON so user settings keep their layout when merged |
| `internal/settings` | Merge and unmerge of ClaudeForge's permission rules in `settings.json` |
| `internal/backup` | Checksummed backups and restore |
| `internal/setup` | Install, uninstall and verification of the plugin, settings and manifest |
| `internal/hook` | One handler per Claude Code hook event |
| `internal/guard` | Deterministic deny/ask policy for shell commands and file writes |
| `internal/compress` | Shortening of verbose output that keeps every error, warning and summary |
| `internal/gate` | Stack detection and quality gates using the project's own commands |
| `internal/catalog` | Fetch, static review, quarantine and search of the skill catalog |
| `internal/store` | SQLite schema, migrations, retention |
| `internal/redact` | Secret redaction before storage |
| `internal/history` | Opt-in transcript indexing, export, deletion |
| `internal/analytics` | Token and activity reports from local data |
| `internal/repomap` | Incremental dependency map of a repository |
| `internal/integrations` | Detection of RTK, Graphify and language servers |
| `internal/update` | Verified self-update and rollback |
| `internal/tui` | Bubble Tea dashboard |

## Data locations

- ClaudeForge home: `$CLAUDEFORGE_HOME`, else `~/.claudeforge` (`%USERPROFILE%\.claudeforge` on Windows): `forge.db`, `catalog/`, `outputs/`, `backups/`, `manifest.json`, `config.json`.
- Claude Code configuration: `$CLAUDE_CONFIG_DIR`, else `~/.claude`. ClaudeForge changes only the permission rules it owns in `settings.json`, through a recorded merge, and installs its plugin with the official `claude plugin` commands.

## Hook contract

Plugin hooks run `claudeforge hook <event>` in exec form (no shell). The handler reads the event JSON from stdin, decides within a time budget, prints the hook JSON answer and exits 0. On an internal error it logs, prints a short notice on stderr and exits 1, which Claude Code treats as a non-blocking error: protection fails open and visibly, and the permission rules remain as the second layer.

## Security model

The guard reads command text. It stops the dangerous commands an agent writes in the ordinary course of work; it is not a boundary against deliberate evasion. Users who need that should enable Claude Code's sandbox. See `docs/threat-model.md`.
