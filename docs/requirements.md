# ClaudeForge requirements

## Goal

One command on macOS, Linux or Windows gives a developer's Claude Code installation a secure, token-efficient engineering environment in every project. Users keep their own Claude Code subscription or authentication.

## Non-goals (never in scope)

- Modifying the Claude Code executable, bypassing authentication or usage limits, or intercepting API traffic.
- Uploading conversations, secrets or project data anywhere. All runtime data stays on the machine.
- Guaranteeing bug-free or production-ready code. ClaudeForge reports what was verified and what was not.

## Functional requirements

| ID | Requirement | Acceptance |
|---|---|---|
| FR1 | One-command install with environment detection, compatibility checks, backup, safe merge and verification | `install.sh` / `install.ps1` verify the binary's SHA-256 before running it; `claudeforge install` is idempotent; `claudeforge doctor` passes after it |
| FR2 | Native Claude Code plugin and marketplace | `claude plugin validate --strict` passes for both; install goes through `claude plugin marketplace add` and `claude plugin install` |
| FR3 | Integration with the agentic-awesome-skills catalog | A pinned release is fetched, statically reviewed and quarantined where needed; nothing is executed |
| FR4 | Skill discovery without loading the catalog into context | Search is local (SQLite FTS5); at most a few matches are suggested per prompt |
| FR5 | Specialized agents with least privilege | Reviewer agents cannot write: enforced by a hook keyed on `agent_type`, not by instructions |
| FR6 | Project and stack detection | Build files are read to find the stack and the project's own commands |
| FR7 | Token optimization that is measured | Output compression, selective context, repository map, optional RTK and Graphify adapters; `claudeforge bench` reports measured numbers only |
| FR8 | Quality gates | Build, types, lint, tests via the project's own commands; review gates need recorded evidence; statuses PASS, FAIL, NOT VERIFIED, NOT APPLICABLE |
| FR9 | DEV, QA, UAT and PROD protection | Deterministic PreToolUse guard (deny or ask) plus permission rules as a second layer |
| FR10 | Local history and action logs | Sessions, prompts (metadata by default), tool actions, agent activity and gate results in SQLite; full transcripts only when opted in |
| FR11 | Local analytics and terminal UI | `claudeforge stats` and an interactive dashboard (`claudeforge ui`) |
| FR12 | Safe updates and removal | Checksum- and signature-verified self-update, rollback to the previous binary, diagnostics, backup, restore, uninstall |

## Non-functional requirements

- **Hook latency:** each hook adds under 50 ms at p95 on a laptop; a hook bug never breaks the session (fail open, logged, visible).
- **Privacy:** secrets are redacted before anything is stored; retention defaults to 30 days; export and delete commands exist.
- **Safety of the user's configuration:** every change is backed up first, merged (never replaced) and recorded in a manifest so uninstall restores the rest exactly.
- **Portability:** one static binary per OS and architecture (no CGO), so no runtime dependency beyond Claude Code itself.
- **Honesty:** test results, benchmarks and savings in docs come from real runs; anything unmeasured is labelled as such.
