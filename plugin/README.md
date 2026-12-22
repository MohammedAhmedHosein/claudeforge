# claudeforge plugin

The Claude Code side of [ClaudeForge](https://github.com/MohammedAhmedHosein/claudeforge). It adds:

- **Hooks** that call the `claudeforge` CLI: a safety guard before shell commands and file writes, output shortening and syntax checks after them, project facts at session start, skill suggestions per prompt, and local activity records.
- **Agents**: architect, frontend, backend, database, security reviewer, QA, performance, DevOps, code reviewer and production readiness. Reviewers are read-only, enforced by the guard hook.
- **Skills**: `skill-library` (search and load reviewed catalog skills) and `quality-gate` (run and record quality gates, CI templates).

Install it from Claude Code:

```
/plugin install claudeforge --marketplace MohammedAhmedHosein/claudeforge
```

The hooks need the `claudeforge` binary on `PATH`. Install everything with the one-command installer in the main README; `claudeforge doctor` checks the setup.
