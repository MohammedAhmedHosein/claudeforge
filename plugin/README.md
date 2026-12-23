# steelgate plugin

The Claude Code side of [Steelgate](https://github.com/MohammedAhmedHosein/steelgate). It adds:

- **Hooks** that call the `steelgate` CLI: a safety guard before shell commands and file writes, output shortening and syntax checks after them, project facts at session start, skill suggestions per prompt, and local activity records.
- **Agents**: architect, frontend, backend, database, security reviewer, QA, performance, DevOps, code reviewer and production readiness. Reviewers are read-only, enforced by the guard hook.
- **Skills**: `skill-library` (search and load reviewed catalog skills) and `quality-gate` (run and record quality gates, CI templates).

Install it in one line:

```sh
claude plugin install steelgate --marketplace MohammedAhmedHosein/steelgate
```

or from inside Claude Code: `/plugin install steelgate --marketplace MohammedAhmedHosein/steelgate`.

The hooks run `bin/steelgate`, a small launcher. It starts the `steelgate` program from `PATH`, `~/.local/bin` or `~/.steelgate/bin`. If there is none, at the first session start it installs the release matching this plugin's version into `~/.steelgate/bin` with the bundled installer (`scripts/install.sh`, or `scripts/install.ps1` on Windows), checking the download against `checksums.txt`, the SHA-256 checksums pinned in this plugin when the release was built. A release asset that does not match is refused, and the reason goes to `~/.steelgate/bin/install.log`. It never downloads inside the per-tool hooks, changes no settings and no `PATH`, and when it is offline the session starts normally with a message saying the guard is off. The full installer in the main README adds the terminal command, a status line and permission rules; `steelgate doctor` checks the setup.
