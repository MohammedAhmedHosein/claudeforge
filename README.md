<div align="center">

# ⚒️ Steelgate

### Make Claude Code a careful engineer: a safety guard, quality gates and the right skill for every prompt.

<sub>Formerly <b>ClaudeForge</b>: <a href="#-upgrading-from-claudeforge">upgrading takes one command</a>.</sub>

[![Release](https://img.shields.io/github/v/release/MohammedAhmedHosein/steelgate?sort=semver&color=10B981&label=release)](https://github.com/MohammedAhmedHosein/steelgate/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)
[![Go](https://img.shields.io/badge/Go-single%20binary-00ADD8?logo=go&logoColor=white)](go.mod)
![Platforms](https://img.shields.io/badge/macOS%20%7C%20Linux%20%7C%20Windows-supported-555)
[![Claude Code plugin](https://img.shields.io/badge/Claude%20Code-plugin-D97757)](plugin)

[🚀 Install](#-install-in-one-line) · [✨ Features](#-what-you-get) · [🧭 Daily use](#-everyday-commands) · [🧠 How it works](#-how-it-works) · [📊 Results](#-measured-results) · [❓ FAQ](#-faq)

<img src="docs/images/dashboard-overview.png" alt="The Steelgate dashboard: sessions, tool calls, guard blocks, output saved, activity charts, tokens, tools, projects and health" width="860">

</div>

## 💡 In one minute

Claude Code is powerful, and sometimes too eager. Steelgate adds the habits of a careful senior engineer:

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

One command sets up everything on a fresh computer: it checks for **Claude Code** and **Git**, shows exactly what it would run for anything missing (Anthropic's official Claude Code installer; Git through `winget` on Windows, which accepts Git's license, or your package manager on Linux, or Homebrew or Apple's Command Line Tools on macOS) and asks once, then adds the `steelgate` command, the live dashboard, the status line and the guided setup.

**🪟 Windows**: open **PowerShell** (Start menu → type *PowerShell* → Enter) and paste:

```powershell
irm https://raw.githubusercontent.com/MohammedAhmedHosein/steelgate/main/install/install.ps1 | iex
```

> ⚠️ On Windows, use the PowerShell line above as it is. Don't put `wsl` or `sh -c` in front of the macOS/Linux line: that needs a Linux distribution installed in WSL, and stops with *"Windows Subsystem for Linux has no installed distributions"*.

**🍎 macOS and 🐧 Linux**: open Terminal and paste:

```sh
curl -fsSL https://raw.githubusercontent.com/MohammedAhmedHosein/steelgate/main/install/install.sh | sh
```

When it finishes, open a **new** terminal window and type `steelgate`. The first time, Claude Code asks you to sign in.

### 🧩 Option 2: Claude Code plugin only

Gives you the guard, quality gates, agents and skills inside Claude Code.

```sh
claude plugin install steelgate --marketplace MohammedAhmedHosein/steelgate
```

Or type this inside Claude Code:

```text
/plugin install steelgate --marketplace MohammedAhmedHosein/steelgate
```

On the first session the plugin downloads its helper program and checks it against checksums stored in the plugin.

### 👀 What you will see

The full installer verifies its download, then opens the **guided setup**: tick what you want and watch each step.

<p align="center"><img src="docs/images/installer.png" alt="The installer: system, release, download, verified checksum, installed" width="760"></p>

<p align="center"><img src="docs/images/setup.png" alt="Guided setup: choose permission rules, status line, spinner, skill catalog and history mode" width="760"></p>

> **Needs:** [Claude Code](https://code.claude.com) 2.1.300 or newer, and `git` for the skill catalog (on Windows, Git also gives Claude Code its Bash tool). The full installer shows its plan and asks before installing either. To install them without asking, run `curl -fsSL <installer URL> | STEELGATE_YES=1 sh` (PowerShell: `$env:STEELGATE_YES='1'` before the `irm` line); `STEELGATE_NO_PREREQS=1` skips the check.
> Prefer to read installers first? Download [`install.sh`](install/install.sh) or [`install.ps1`](install/install.ps1), read it, then run it.

### 🔁 Upgrading from ClaudeForge

Steelgate was called ClaudeForge until 0.3.0 (the name was already taken by another Claude Code project). One command moves you over:

```sh
claudeforge update
```

It installs Steelgate, backs up your settings, swaps the old `claudeforge@claudeforge` plugin and its settings for `steelgate@steelgate`, and moves `~/.claudeforge` to `~/.steelgate` with all your history. Then **restart any open Claude Code sessions**: until then they run the old plugin. `claudeforge` keeps working as another name for `steelgate` until 0.5.0, and so do `CLAUDEFORGE_HOME` and `CLAUDEFORGE_STYLE`; the agents are now `steelgate:code-reviewer` and so on.

- **Installed only the plugin?** Run `claude plugin uninstall claudeforge@claudeforge` and `claude plugin marketplace remove claudeforge`, then install Steelgate as above.
- **Have `cosign` installed?** ClaudeForge 0.2.x checks release signatures against the old repository name, so `claudeforge update` stops there: use the one-line installer above instead.
- **Have another tool called `claudeforge`?** Only this project's old plugin, marketplace and program are replaced; others by that name are left alone.
- **Want to go back?** Fixing forward with `steelgate update` is safer. To return to ClaudeForge 0.2.x anyway, run `steelgate rollback --across-rename`: it also removes Steelgate's plugin (0.2.x cannot keep its reviewer agents read-only), so the guard is off until you install again. On macOS and Linux your data stays readable by 0.2.x through the link left at `~/.claudeforge`.

## 🧭 Everyday commands

| Command | What it does |
|---|---|
| 🚀 `steelgate` | Start Claude Code with Steelgate in this folder |
| 📂 `steelgate ~/my-project` | Start it in a project |
| ⏯️ `steelgate --resume` | Continue a conversation (any `claude` flag works) |
| 📊 `steelgate ui` | The live dashboard |
| 🧭 `steelgate setup` | Change what Steelgate adds |
| 🩺 `steelgate doctor` | Check that everything works |
| 🔄 `steelgate update` | Update safely (`steelgate rollback` goes back) |

<p align="center"><img src="docs/images/launcher.png" alt="Starting Steelgate: logo, project, branch, guard, catalog and history, then Claude Code" width="640"></p>

Inside Claude Code you also get a Steelgate **status line**, forge-themed spinner words and tips (only if you have none of your own):

<p align="center"><img src="docs/images/status-line.png" alt="Status line: project, branch, guard blocked 1, gate not verified, model, lines changed" width="760"></p>

## ✨ What you get

| | Feature | In short |
|---|---|---|
| 🛡️ | **Safety guard** | Checks every shell command and file write *before* it runs. **Blocks** what should never happen and **asks first** for deploys, destructive SQL, migrations and infrastructure changes on 40+ tools (Railway, Vercel, Terraform, kubectl, AWS, GCP, Azure, Prisma, Docker, gh, npm…). |
| ✅ | **Quality gates** | `steelgate gate run` finds your project's own commands (Node, Go, Python, Java, Rust, .NET, Make), runs them, and judges 12 gates as PASS, FAIL, NOT VERIFIED or NOT APPLICABLE. Any edit makes old results stale. |
| 🧠 | **Skill selection** | Reviews the [agentic-awesome-skills](https://github.com/sickn33/agentic-awesome-skills) library (about 3,900 skills), quarantines risky ones, and suggests the best matches for each prompt. |
| 🌐 | **Online skills (opt-in)** | When nothing local fits, Claude can search [skills.sh](https://skills.sh) with a few checked words. Copies hidden in unrelated repositories are left out. Reading a skill asks you first, and it is shown only if skills.sh has published audits with no failure **and** Steelgate's own review of the exact download finds nothing serious. Nothing is installed. Off until you turn it on. |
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
<img src="docs/images/setup-done.png" alt="Guided setup finished: each step ticked, Steelgate is ready">

</details>

<sub>Screenshots are rendered from real Steelgate output with demo data.</sub>

## 🧠 How it works

Steelgate is a **Claude Code plugin** plus **one small program**. The plugin tells Claude Code when to ask; the program answers in a few milliseconds.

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
- **Hooks fail open, visibly:** a Steelgate bug never stops your session; it is logged and reported, and the permission rules stay as a second layer.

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
- ⚖️ **No false promises:** Steelgate reports what was verified and what was not. It cannot make code bug-free.

## 🖥️ Steelgate in your terminal

```sh
steelgate shell install           # zsh or bash; with Oh My Zsh it adds a steelgate plugin
steelgate shell install --theme   # Oh My Zsh: also switch to the steelgate theme
steelgate shell uninstall         # put your shell files back exactly as they were
```

Each new terminal window opens with the STEELGATE logo and one line of live status:
- whether the guard is on;
- how many reviewed skills are ready;
- your sessions this week;
- the project's last quality gate.

The prompt also gets a small segment (on the right in zsh, at the start in bash): 🔒, then ✓, ✗ or ● for the last gate in this project. Tab completes every Steelgate command.

It is built to leave your shell as it was:
- It does nothing in scripts and non-interactive shells.
- It works when `steelgate` is not on your PATH yet, and with `set -u`.
- It turns on no shell option. At each prompt only `steelgate` itself runs, reading local files; it starts no other program.
- A right prompt you set yourself is kept.
- A backup is made first, and `steelgate shell uninstall` gives your files back byte for byte.
- `STEELGATE_NO_BANNER=1` or `STEELGATE_NO_PROMPT=1` turns one part off.

If your prompt is rebuilt before every command (starship, powerlevel10k), add `$STEELGATE_PROMPT` to it yourself.

## ❓ FAQ

<details><summary><b>Where is plan mode? Does every Claude Code feature still work?</b></summary>

Yes. `steelgate` hands every argument to `claude` unchanged, so `steelgate --permission-mode plan`, `--resume`, `--continue`, `-p`, `--worktree`, `--agent` and the rest work as they do with `claude`. Plan mode stays in the Shift+Tab cycle: newer Claude Code versions can turn `/plan` into a sidebar and drop plan mode from Shift+Tab, and Steelgate's plugin keeps the classic behaviour (its hook names the `ExitPlanMode` tool, which tells Claude Code to keep plan mode). Restart open sessions after installing or updating.

</details>

<details>
<summary><b>Do I have to use the <code>steelgate</code> command?</b></summary>

No. Steelgate is a plugin, so plain `claude` gets it too. `steelgate` is a friendlier front door with a banner and the dashboard.
</details>

<details>
<summary><b>Why not install all 3,600 skills straight into Claude Code?</b></summary>

Claude Code loads every installed skill's description into every session, which would use most of the context. Steelgate keeps them in a local search index and suggests only the best few for each prompt.
</details>

<details>
<summary><b>Why not just use find-skills from skills.sh?</b></summary>

We measured both on the same prompts ([comparison](bench/skill-selection/skills-sh-comparison.md)). Steelgate's local search picked the right skill first more often, in about 13 ms and offline; find-skills covered more topics but ranks by installs, and several top results were copies inside unrelated repositories. So Steelgate searches locally first and, if you opt in, uses skills.sh only for the gaps, with copies filtered out and every skill reviewed before Claude reads it.
</details>

<details>
<summary><b>How do I undo everything?</b></summary>

`steelgate uninstall --yes` removes the plugin and every setting Steelgate added, after a backup; values you changed yourself are kept. Add `--purge` to also delete its local history and catalog.
</details>

<details>
<summary><b>Where is my data?</b></summary>

In `~/.steelgate` on your computer. `steelgate history status` shows what is recorded; `steelgate history delete` removes it.
</details>

<details>
<summary><b>📚 All commands</b></summary>

| Command | What it does |
|---|---|
| `steelgate` · `steelgate <folder>` · `steelgate --resume` · `steelgate -- "<prompt>"` | Start or resume Claude Code with Steelgate; any `claude` flag passes through |
| `steelgate setup` | Guided setup: rules, status line, spinner, skill catalog, history mode |
| `steelgate install` / `uninstall` | Install the recommended set without questions, or remove everything; both back up first |
| `steelgate doctor` / `status` | Check the environment and the integration |
| `steelgate gate detect \| run \| baseline \| attest \| report` | Quality gates with the project's own commands |
| `steelgate catalog search \| show \| update \| apply \| rollback` | The reviewed skill catalog |
| `steelgate map [find \| impact \| changed]` | Dependency map of the repository |
| `steelgate run -- <command>` | Run a command with shortened output and the same exit code |
| `steelgate history status \| sessions \| show \| search \| export \| delete` | Local history and privacy controls |
| `steelgate stats` / `ui` | Analytics, and the live dashboard |
| `steelgate bench compress \| startup` | Measure the savings yourself |
| `steelgate update` / `rollback` | Verified self-update, and going back |
| `steelgate backup [create \| list \| restore]` | Configuration backups |
| `steelgate integrations` | RTK, Graphify and language-server status |

From source: `go install github.com/MohammedAhmedHosein/steelgate/cmd/steelgate@latest && steelgate install --source <path-to-clone>`.
</details>

## 💻 Platforms

macOS, Linux and Windows, on amd64 and arm64, as single static binaries. Verification status per platform: [docs/platforms.md](docs/platforms.md).

## 🤝 Contributing

Issues and pull requests are welcome: see [CONTRIBUTING.md](CONTRIBUTING.md) and run `./scripts/check.sh` before committing. Releases follow [RELEASING.md](RELEASING.md).

## 📄 License

Copyright 2026 Mohammed Ahmed. Licensed under the [Apache License 2.0](LICENSE); see [NOTICE](NOTICE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Catalog skills are not part of this repository: they keep their own licenses and are downloaded from their upstream release.
