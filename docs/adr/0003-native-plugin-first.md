# 3. The native plugin is the integration surface

Status: accepted

## Context
Claude Code loads skills, agents and hooks from plugins and installs them through marketplaces. Editing a user's `CLAUDE.md` or hook settings by hand is fragile and hard to undo.

## Decision
Ship skills, agents and hooks only in the `claudeforge` plugin, installed with `claude plugin marketplace add` and `claude plugin install`. Deliver the workflow instructions through a `SessionStart` hook instead of `CLAUDE.md`. The CLI writes to `settings.json` only the permission rules it owns (ADR 7), recorded in a manifest.

## Consequences
Disabling or uninstalling the plugin removes everything it adds. Plugin agents ignore `hooks`, `mcpServers` and `permissionMode` frontmatter, so read-only reviewers are enforced by the plugin's own `PreToolUse` hook, which receives `agent_type`.
