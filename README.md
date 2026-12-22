<div align="center">

# ⚒️ ClaudeForge

### Make Claude Code a careful engineer: a safety guard, quality gates and the right skill for every prompt.

[![Release](https://img.shields.io/github/v/release/MohammedAhmedHosein/claudeforge?sort=semver&color=10B981&label=release)](https://github.com/MohammedAhmedHosein/claudeforge/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
[![Go](https://img.shields.io/badge/Go-single%20binary-00ADD8?logo=go&logoColor=white)](go.mod)
![Platforms](https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Windows-supported-555)
[![Claude Code plugin](https://img.shields.io/badge/Claude%20Code-plugin-D97757)](plugin)

[🚀 Install](#-install-in-one-line) · [✨ Features](#-what-you-get) · [🧭 Daily use](#-everyday-commands) · [🧠 How it works](#-how-it-works) · [📊 Results](#-measured-results) · [❓ FAQ](#-faq)

<img src="docs/images/dashboard-overview.png" alt="The ClaudeForge dashboard: sessions, tool calls, guard blocks, output saved, activity charts, tokens, tools, projects and health" width="860">

</div>

## 💡 In one minute

Claude Code is powerful, and sometimes too eager. ClaudeForge adds the habits of a careful senior engineer:

| | |
|---|---|
| 🛡️ **Stops mistakes before they run** | Force-pushing `main`, wiping a folder, leaking `.env`, deploying to production without asking |
| ✅ **"Done" means verified** | Runs your project's own build, lint and tests, and says plainly what was **not** checked |
| 🧠 **Picks the right skill** | Searches about 3,600 reviewed skills for every prompt and suggests the best two or three, without filling Claude's context |
| 📉 **Saves tokens** | Shortens noisy test and build output to the lines that matter, keeping every error |
| 🔒 **Stays on your computer** | No account, no telemetry, nothing uploaded. Every change is backed up and can be undone |

## 🚀 Install in one line

Pick **one** of the two options below. Each takes about a minute.

### ⚡ Option 1: Full install (recommended)

One command sets up everything on a fresh computer: it checks for **Claude Code** and **Git**, shows exactly what it would run for anything missing (Anthropic's official Claude Code installer; Git through `winget` on Windows, which accepts Git's license, or your package manager on Linux, or Homebrew or Apple's Command Line Tools on macOS) and asks once, then adds the `claudeforge` command, the live dashboard, the status line and the guided setup.

**🪟 Windows**: open **PowerShell** (Start menu → type *PowerShell* → Enter) and paste:

```powershell
irm https://raw.githubusercontent.com/MohammedAhmedHosein/claudeforge/main/install/install.ps1 | iex
```

> ⚠️ On Windows, use the PowerShell line above as it is. Don't put `wsl` or `sh -c` in front of the macOS/Linux line: that needs a Linux distribution installed in WSL, and stops with *"Windows Subsystem for Linux has no installed distributions"*.

**🍎 macOS and 🐧 Linux**: open Terminal and paste:

```sh
curl -fsSL https://raw.githubusercontent.com/MohammedAhmedHosein/claudeforge/main/install/install.sh | sh
```

When it finishes, open a **new** terminal window and type `claudeforge`. The first time, Claude Code asks you to sign in.

### 🧩 Option 2: Claude Code plugin only

Gives you the guard, quality gates, agents and skills inside Claude Code.

```sh
claude plugin install claudeforge --marketplace MohammedAhmedHosein/claudeforge
```

Or type this inside Claude Code:

```text
/plugin install claudeforge --marketplace MohammedAhmedHosein/claudeforge
```

On the first session the plugin downloads its helper program and checks it against checksums stored in the plugin.

### 👀 What you will see

The full installer verifies its download, then opens the **guided setup**: tick what you want and watch each step.

<p align="center"><img src="docs/images/installer.png" alt="The installer: system, release, download, verified checksum, installed" width="760"></p>

<p align="center"><img src="docs/images/setup.png" alt="Guided setup: choose permission rules, status line, spinner, skill catalog and history mode" width="760"></p>

> **Needs:** [Claude Code](https://code.claude.com) 2.1.300 or newer, and `git` for the skill catalog (on Windows, Git also gives Claude Code its Bash tool). The full installer shows its plan and asks before installing either. To install them without asking, run `curl -fsSL <installer URL> | CLAUDEFORGE_YES=1 sh` (PowerShell: `$env:CLAUDEFORGE_YES='1'` before the `irm` line); `CLAUDEFORGE_NO_PREREQS=1` skips the check.
> Prefer to read installers first? Download [`install.sh`](install/install.sh) or [`install.ps1`](install/install.ps1), read it, then run it.

## 🧭 Everyday commands

| Command | What it does |
|---|---|
| 🚀 `claudeforge` | Start Claude Code with ClaudeForge in this folder |
| 📂 `claudeforge ~/my-project` | Start it in a project |
| ⏯️ `claudeforge --resume` | Continue a conversation (any `claude` flag works) |
| 📊 `claudeforge ui` | The live dashboard |
| 🧭 `claudeforge setup` | Change what ClaudeForge adds |
| 🩺 `claudeforge doctor` | Check that everything works |
| 🔄 `claudeforge update` | Update safely (`claudeforge rollback` goes back) |

<p align="center"><img src="docs/images/launcher.png" alt="Starting ClaudeForge: logo, project, branch, guard, catalog and history, then Claude Code" width="640"></p>

Inside Claude Code you also get a ClaudeForge **status line**, forge-themed spinner words and tips (only if you have none of your own):

<p align="center"><img src="docs/images/status-line.png" alt="Status line: project, branch, guard blocked 1, gate not verified, model, lines changed" width="760"></p>

## ✨ What you get

| | Feature | In short |
|---|---|---|
| 🛡️ | **Safety guard** | Checks every shell command and file write *before* it runs. **Blocks** what should never happen and **asks first** for deploys, destructive SQL, migrations and infrastructure changes on 40+ tools (Railway, Vercel, Terraform, kubectl, AWS, GCP, Azure, Prisma, Docker, gh, npm…). |
| ✅ | **Quality gates** | `claudeforge gate run` finds your project's own commands (Node, Go, Python, Java, Rust, .NET, Make), runs them, and judges 12 gates as PASS, FAIL, NOT VERIFIED or NOT APPLICABLE. Any edit makes old results stale. |
| 🧠 | **Skill selection** | Reviews the [agentic-awesome-skills](https://github.com/sickn33/agentic-awesome-skills) library (about 3,900 skills), quarantines risky ones, and suggests the best matches for each prompt. |
| 🌐 | **Online skills (opt-in)** | When nothing local fits, Claude can search [skills.sh](https://skills.sh) with a few checked words. Copies hidden in unrelated repositories are left out. Reading a skill asks you first, and it is shown only if skills.sh has published audits with no failure **and** ClaudeForge's own review of the exact download finds nothing serious. Nothing is installed. Off until you turn it on. |
| 🤖 | **Ten specialist agents** | Architect, frontend, backend, database, security, QA, performance, DevOps, code review, production readiness. Reviewers are **read-only**, enforced by the guard, not by a prompt. |
| 📉 | **Token savings** | Long command output is shortened to errors, warnings and summaries; the full text is saved locally. |
| 📊 | **Live dashboard** | Activity, tokens, sessions you can resume, guard decisions with reasons, gate results, and a skill search as you type. |
| 🗂️ | **Local history** | Sessions, tools, decisions and exact token counts in a local SQLite file. Metadata only by default. |
| 🔁 | **Safe and reversible** | Backups before every change, `uninstall` restores your settings exactly, updates are verified and can be rolled back. |

<details>
<summary><b>📸 More screenshots</b></summary>
<br>

**Sessions** with a timeline; press `c` to continue one in Claude Code
<img src="docs/images/dashboard-sessions.png" alt="Dashboard sessions tab with a session timeline">

**Guard** decisions with the full reason
<img src="docs/images/dashboard-guard.png" alt="Dashboard guard tab: blocked force push with its reason">

**Skills**, searched as you type, with a preview
<img src="docs/images/dashboard-skills.png" alt="Dashboard skills tab: search results and a skill preview">

**Quality gates** on a small Go project
<img src="docs/images/gate-run.png" alt="Quality gate report with PASS, NOT APPLICABLE and NOT VERIFIED rows">

**Guided setup** finished
<img src="docs/images/setup-done.png" alt="Guided setup finished: each step ticked, ClaudeForge is ready">

</details>

<sub>Screenshots are rendered from real ClaudeForge output with demo data.</sub>

## 🧠 How it works

ClaudeForge is a **Claude Code plugin** plus **one small program**. The plugin tells Claude Code when to ask; the program answers in a few milliseconds.

```mermaid
flowchart LR
  you([👤 You]) -->|prompt| cc[Claude Code]
  cc -->|before a tool runs| guard{🛡️ Guard}
  guard -->|safe| run[Tool runs]
  guard -->|risky| ask[✋ Asks you]
  guard -->|never| stop[⛔ Blocked]
  cc -->|each prompt| skills[🧠 Skill search]
  run -->|output| short[📉 Shorten output]
  cc -->|done?| gates[✅ Quality gates]
  skills & short & gates & guard --> db[(🗂️ Local SQLite)]
  db --> ui[📊 Dashboard]
```

### 🧠 From your prompt to the right skill

```mermaid
flowchart LR
  p[Your prompt] --> g{Real work?}
  g -->|thanks, explain, again| none[No suggestion]
  g -->|build, fix, deploy| s["Search installed skills<br/>and the reviewed catalog"]
  s --> r["Rank: words that match,<br/>names you typed, word forms"]
  r --> c{Confident?}
  c -->|no| none
  c -->|yes| top["Up to 3 suggestions<br/>added for Claude"]
```

Only the names and one line about each skill reach Claude, so thousands of skills cost almost no context. Claude loads a skill's full text only when it decides to use it.

### 🛡️ What the guard does with a command

```mermaid
flowchart TD
  cmd["git push --force origin main"] --> parse["Read the command,<br/>including sudo, npx, ssh and $( )"]
  parse --> rule{Matches a rule?}
  rule -->|never acceptable| deny["⛔ Deny, with the reason"]
  rule -->|high risk| ask[✋ Ask you first]
  rule -->|ordinary| allow[✅ Let it run]
```

### 🔐 How downloads are trusted

```mermaid
flowchart LR
  rel[Release built once] --> pin["Checksums pinned<br/>in the plugin"]
  pin --> dl["Plugin downloads<br/>the program"]
  dl --> check{"SHA-256 matches<br/>the pinned value?"}
  check -->|yes| ok[✅ Installed]
  check -->|no| no["⛔ Refused, reason logged"]
```

<details>
<summary><b>🏗️ Architecture details</b></summary>
<br>

- **The plugin** holds everything Claude sees: hooks, agents, skills and a short workflow, delivered at session start, so your `CLAUDE.md` is never edited.
- **The program** answers hooks (about 10 ms before a tool call, through the plugin's launcher) and is the CLI you use.
- **Hooks fail open, visibly:** a ClaudeForge bug never stops your session; it is logged and reported, and the permission rules stay as a second layer.

Read [docs/architecture.md](docs/architecture.md) and the [decision records](docs/adr).

</details>

## 📊 Measured results

Every number comes from a real run; how to reproduce each one is in [docs/benchmarks.md](docs/benchmarks.md).

| | Result |
|---|---|
| 🧠 **Skill selection**, 15 prompts kept apart from tuning | Best suggestion right **80%** (was 60%); a right skill suggested **93%** (was 73%); no prompt left without a suggestion |
| 🙊 **No false alarms** | 0 suggestions for 7 small-talk prompts and 9 "trap" prompts such as *"Go ahead and implement it"* |
| 📉 **Output shortening**, six-sample corpus | **174,028 → 2,370 characters (99%)**, every error line kept |
| 🧪 **A failing 301-test run**, live session | **15,800 → 1,190 characters**; Claude still named the failing test and its cause |
| 🛡️ **Guard** | 237 tested cases; a live force push to `main` was blocked and the remote stayed unchanged |
| 🪙 **Start-up cost** per session | **+1,711 tokens**; one shortened test run usually saves more |
| 🧾 **Token counts in history** | identical to what Claude Code reports |

## 🔒 Privacy and security

- 🏠 **Local only:** no telemetry, no account, nothing leaves your machine ([PRIVACY.md](PRIVACY.md)). The one exception is opt-in online skill search, which sends a few checked search words, and a skill's name when you approve reading it ([details](PRIVACY.md)).
- 🚫 **Hands off Claude Code:** never modifies it, never bypasses login or usage limits, never intercepts its traffic.
- 🔍 **Honest limits:** the guard stops everyday mistakes, not deliberate evasion; turn on Claude Code's sandbox for hard isolation ([threat model](docs/threat-model.md), [SECURITY.md](SECURITY.md)).
- ⚖️ **No false promises:** ClaudeForge reports what was verified and what was not. It cannot make code bug-free.

## ❓ FAQ

<details>
<summary><b>Do I have to use the <code>claudeforge</code> command?</b></summary>

No. ClaudeForge is a plugin, so plain `claude` gets it too. `claudeforge` is a friendlier front door with a banner and the dashboard.
</details>

<details>
<summary><b>Why not install all 3,600 skills straight into Claude Code?</b></summary>

Claude Code loads every installed skill's description into every session, which would use most of the context. ClaudeForge keeps them in a local search index and suggests only the best few for each prompt.
</details>

<details>
<summary><b>Why not just use find-skills from skills.sh?</b></summary>

We measured both on the same prompts ([comparison](bench/skill-selection/skills-sh-comparison.md)). ClaudeForge's local search picked the right skill first more often, in about 13 ms and offline; find-skills covered more topics but ranks by installs, and several top results were copies inside unrelated repositories. So ClaudeForge searches locally first and, if you opt in, uses skills.sh only for the gaps, with copies filtered out and every skill reviewed before Claude reads it.
</details>

<details>
<summary><b>How do I undo everything?</b></summary>

`claudeforge uninstall --yes` removes the plugin and every setting ClaudeForge added, after a backup; values you changed yourself are kept. Add `--purge` to also delete its local history and catalog.
</details>

<details>
<summary><b>Where is my data?</b></summary>

In `~/.claudeforge` on your computer. `claudeforge history status` shows what is recorded; `claudeforge history delete` removes it.
</details>

<details>
<summary><b>📚 All commands</b></summary>

| Command | What it does |
|---|---|
| `claudeforge` · `claudeforge <folder>` · `claudeforge --resume` · `claudeforge -- "<prompt>"` | Start or resume Claude Code with ClaudeForge; any `claude` flag passes through |
| `claudeforge setup` | Guided setup: rules, status line, spinner, skill catalog, history mode |
| `claudeforge install` / `uninstall` | Install the recommended set without questions, or remove everything; both back up first |
| `claudeforge doctor` / `status` | Check the environment and the integration |
| `claudeforge gate detect \| run \| baseline \| attest \| report` | Quality gates with the project's own commands |
| `claudeforge catalog search \| show \| update \| apply \| rollback` | The reviewed skill catalog |
| `claudeforge map [find \| impact \| changed]` | Dependency map of the repository |
| `claudeforge run -- <command>` | Run a command with shortened output and the same exit code |
| `claudeforge history status \| sessions \| show \| search \| export \| delete` | Local history and privacy controls |
| `claudeforge stats` / `ui` | Analytics, and the live dashboard |
| `claudeforge bench compress \| startup` | Measure the savings yourself |
| `claudeforge update` / `rollback` | Verified self-update, and going back |
| `claudeforge backup [create \| list \| restore]` | Configuration backups |
| `claudeforge integrations` | RTK, Graphify and language-server status |

From source: `go install github.com/MohammedAhmedHosein/claudeforge/cmd/claudeforge@latest && claudeforge install --source <path-to-clone>`.
</details>

## 💻 Platforms

macOS, Linux and Windows, on amd64 and arm64, as single static binaries. Verification status per platform: [docs/platforms.md](docs/platforms.md).

## 🤝 Contributing

Issues and pull requests are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md) and run `./scripts/check.sh` before committing. Releases follow [RELEASING.md](RELEASING.md).

## 📄 License

Copyright 2026 Mohammed Ahmed. Licensed under the [Apache License 2.0](LICENSE); see [NOTICE](NOTICE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Catalog skills are not part of this repository: they keep their own licenses and are downloaded from their upstream release.
