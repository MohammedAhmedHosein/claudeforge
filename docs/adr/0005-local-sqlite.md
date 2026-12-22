# 5. Local SQLite store, metadata by default

Status: accepted

## Context
History, action logs, gate results, analytics and catalog search need structured local storage that works on every OS without a server.

## Decision
Use SQLite through `modernc.org/sqlite` (pure Go) in WAL mode at `~/.claudeforge/forge.db`, with numbered migrations. Store metadata by default: tool names, outcomes, durations, file paths, token counts. Prompt text and full transcripts are stored only after `claudeforge history enable --full`. Everything stored passes through redaction first. Retention defaults to 30 days.

## Consequences
No background service. Concurrent hooks write with a busy timeout. Users can export (`history export`) and delete (`history delete`) everything.
