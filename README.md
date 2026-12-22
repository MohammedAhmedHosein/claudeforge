<div align="center">

# ClaudeForge

**A safety guard, quality gates and a reviewed skill library for Claude Code, in one command.**

[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.24%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Release](https://img.shields.io/github/v/release/MohammedAhmedHosein/claudeforge?include_prereleases&sort=semver)](https://github.com/MohammedAhmedHosein/claudeforge/releases)
![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Linux%20%7C%20Windows-555)
[![Claude Code plugin](https://img.shields.io/badge/Claude%20Code-plugin-D97757)](plugin)

[Install](#install) · [What you get](#what-you-get) · [How it works](#how-it-works) · [Measured results](#measured-results) · [Commands](#commands) · [Docs](docs)

</div>

ClaudeForge turns a stock Claude Code installation into a careful engineering environment for every project. It stops the dangerous commands an agent can write by mistake, makes "done" mean "verified", keeps reviewer agents read-only, finds the right skill among thousands without loading them into context, and shortens noisy command output while keeping every error.

It is a native Claude Code plugin plus one small Go binary. It uses your existing Claude Code login, keeps all data on your machine, and is fully reversible.

## Install

**As a Claude Code plugin, in one line** (hooks, agents, skills, guard and gates)

```sh
claude plugin install claudeforge --marketplace MohammedAhmedHosein/claudeforge
```

Or from inside Claude Code: `/plugin install claudeforge --marketplace MohammedAhmedHosein/claudeforge`. On the first session start the plugin downloads the `claudeforge` program that matches it into `~/.claudeforge/bin`, verified against the release checksums, and changes nothing else. For the terminal command, the status line and the extra permission rules, use the full install below.

**Full install, macOS and Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/MohammedAhmedHosein/claudeforge/main/install/install.sh | sh
```

**Full install, Windows (PowerShell)**

```powershell
irm https://raw.githubusercontent.com/MohammedAhmedHosein/claudeforge/main/install/install.ps1 | iex
```

The installer downloads one release archive, checks its SHA-256 against `checksums.txt` (and its signature when [cosign](https://github.com/sigstore/cosign) is installed) and refuses to continue on a mismatch. In a terminal it then opens the guided setup: tick what to add (permission rules, status line, spinner words and tips, the reviewed skill catalog from [agentic-awesome-skills](https://github.com/sickn33/agentic-awesome-skills), history mode) and watch each step. It backs up your Claude Code configuration first and installs the plugin through the official `claude plugin` commands. In scripts and CI it installs the recommended set without asking. Prefer to read it first? Download [`install.sh`](install/install.sh) or [`install.ps1`](install/install.ps1), read it, then run it.

Then start working:

```sh
claudeforge                          # start Claude Code with ClaudeForge in this folder
claudeforge ~/my-project             # ...or in a project folder
claudeforge --resume                 # resume a conversation (any claude flag passes through)
claudeforge ui                       # live dashboard: activity, sessions to resume, guard, gates, skill search
claudeforge setup                    # change what ClaudeForge adds, in a guided screen
claudeforge catalog update --apply   # optional: download and review the pinned skill catalog
claudeforge doctor                   # check everything
```

ClaudeForge is a plugin, so plain `claude` sessions get it too; `claudeforge` is simply the front door, with a banner showing the project, branch, guard, catalog and history state. Inside Claude Code, the full install adds a ClaudeForge status line (project, branch, guard decisions this session, last quality gate, model, lines changed), forge-themed spinner words and ClaudeForge tips, but only where you have none of your own; `--no-statusline` and `--no-spinner` skip them, and uninstall removes them.

Requirements: [Claude Code](https://code.claude.com) 2.1.300 or newer, and `git` for the skill catalog. From source: `go install github.com/MohammedAhmedHosein/claudeforge/cmd/claudeforge@latest && claudeforge install --source <path-to-clone>`.

## What you get

| | |
|---|---|
| 🛡️ **Safety guard** | A deterministic `PreToolUse` hook. It **blocks** what an agent should never do (wiping a home folder, force-pushing `main`, sending `.env` over the network, starting an agent with permissions off) and **asks first** before deploys, destructive SQL, migrations and infrastructure changes on 40+ tools: Railway, Vercel, Wrangler, Terraform, kubectl, AWS, GCP, Azure, Prisma, Docker, gh, npm and more. It understands wrappers (`sudo -u`, `npx`, `uv run`, `railway run`), heredocs, `$(...)`, `ssh` and `docker exec`, and PowerShell. |
| ✅ **Quality gates** | `claudeforge gate run` finds the project's own build, type, lint and test commands (Node, Maven, Gradle, Python, Go, Rust, .NET, Make), runs them and judges twelve gates as PASS, FAIL, NOT VERIFIED or NOT APPLICABLE. Results are tied to the code, so any edit invalidates them. Claude cannot claim "production-ready" without a passing gate. |
| 🤖 **Least-privilege agents** | Ten agents: architect, frontend, backend, database, security reviewer, QA, performance, DevOps, code reviewer and production readiness. The five reviewers are read-only, **enforced by the hook**, not by a prompt. |
| 🧠 **Skill discovery** | The [agentic-awesome-skills](https://github.com/sickn33/agentic-awesome-skills) catalog (3,882 skills) is fetched at a pinned release, statically reviewed (nothing is executed), and searched locally. Risky or unclassified skills are quarantined. At most three confident suggestions are added to a prompt, so the catalog never fills your context. |
| 📉 **Token savings** | Long test, build and log output is shortened to its errors, warnings and summaries; the full output is saved locally. A dependency map (`claudeforge map impact <file>`) and language-server detection replace whole-repository reads. |
| 🗂️ **Local history and analytics** | Sessions, tool actions, guard decisions, agents and exact token counts from Claude Code's own transcripts, in a local SQLite file. Metadata only by default; redacted full text only if you opt in. `claudeforge stats` and an interactive dashboard. |
| 🔁 **Safe by construction** | Every change is backed up and recorded. `claudeforge uninstall` restores your `settings.json` byte for byte. Self-update verifies checksums and keeps the previous binary for `claudeforge rollback`. |

## How it works

```mermaid
flowchart LR
  subgraph CC[Claude Code]
    E[Hook events] -->|JSON on stdin| B
    P[Plugin: agents and skills]
  end
  B[claudeforge binary] --> G[Guard]
  B --> C[Output compression]
  B --> Q[Quality gates]
  B --> K[Catalog search]
  B --> R[Recorder]
  R --> D[(SQLite in ~/.claudeforge)]
  K --> D
  Q --> D
  U[You in a terminal] -->|install, gate, stats, ui| B
```

- **The plugin** holds everything Claude sees: hooks, agents, skills and a short workflow (delivered at session start, so your `CLAUDE.md` is never edited).
- **The binary** answers hooks in a few milliseconds (median 4 ms before a tool call, 11 ms after one) and is the CLI you use directly.
- **Hooks fail open, visibly:** a bug in ClaudeForge never stops your session; it is logged and reported, and the permission rules remain as a second layer.

Read more in [docs/architecture.md](docs/architecture.md) and the [architecture decision records](docs/adr).

## Measured results

Every number here comes from a real run during development; nothing is estimated unless it says so. Details and how to reproduce them: [docs/benchmarks.md](docs/benchmarks.md).

| What | Result |
|---|---|
| Start-up cost of ClaudeForge per session (real `claude -p`, other settings excluded) | **+1,711 tokens** (18,709 with it, 16,998 without) |
| Output compression on the fixed six-sample corpus | **174,028 → 2,370 characters (99%)**, every listed error line kept |
| A failing 301-test run in a live session | **15,800 → 1,190 characters**; Claude still named the failing test and its cause |
| Guard policy | 237 table-driven cases; a live force push to `main` was blocked and the remote stayed unchanged |
| Reviewer read-only enforcement | a live reviewer told to `touch` a file was denied, although Claude Code's permissions allowed it |
| Catalog review (v22.9.0) | 3,582 approved, 156 restricted, 65 quarantined, 66 incompatible, in 11 s |
| Token counts in history | identical to the usage Claude Code reports |

The start-up cost is paid once per session; a single shortened test run usually saves more than it.

## Commands

| Command | What it does |
|---|---|
| `claudeforge` / `claudeforge <folder>` / `claudeforge --resume` / `claudeforge -- "<prompt>"` | Start or resume Claude Code with ClaudeForge; any `claude` flag passes through |
| `claudeforge setup` | Guided setup: choose the rules, status line, spinner, skill catalog and history mode |
| `claudeforge install` / `uninstall` | Install (recommended set, no questions) or remove the integration; both back up first |
| `claudeforge doctor` / `status` | Check the environment and the integration |
| `claudeforge gate detect \| run \| baseline \| attest \| report` | Quality gates with the project's own commands |
| `claudeforge catalog search \| show \| update \| apply \| rollback` | The reviewed skill catalog |
| `claudeforge map [find \| impact \| changed]` | Dependency map of the repository |
| `claudeforge run -- <command>` | Run a command with shortened output and the same exit code |
| `claudeforge history status \| sessions \| show \| search \| export \| delete` | Local history and privacy controls |
| `claudeforge stats` / `ui` | Analytics, and the live dashboard (resume sessions, rerun gates, search skills) |
| `claudeforge bench compress \| startup` | Measure savings yourself |
| `claudeforge update` / `rollback` | Verified self-update, and going back |
| `claudeforge backup [create \| list \| restore]` | Configuration backups |
| `claudeforge integrations` | RTK, Graphify and language-server status |

## Privacy and security

- Runs locally. No telemetry, no accounts, no data leaves your machine. See [PRIVACY.md](PRIVACY.md).
- Never modifies Claude Code itself, never bypasses authentication or usage limits, never intercepts API traffic.
- The guard reads command text: it stops the mistakes an agent makes in ordinary work, not deliberate evasion. For hard isolation, also turn on Claude Code's sandbox. See [docs/threat-model.md](docs/threat-model.md) and [SECURITY.md](SECURITY.md).
- ClaudeForge reports what was verified and what was not. It does not make code bug-free or guarantee it is production-ready.

## Platforms

macOS, Linux and Windows on amd64 and arm64, as single static binaries. See [docs/platforms.md](docs/platforms.md) for paths and the current verification status of each platform.

## Contributing

Issues and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md). Run `./scripts/check.sh` before committing.

## License

Copyright 2026 Mohammed Ahmed. Licensed under the [Apache License 2.0](LICENSE); see [NOTICE](NOTICE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Catalog skills are not part of this repository; they keep their own licenses and are fetched from their upstream release.
