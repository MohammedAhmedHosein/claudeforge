# 8. Token optimization is measured, not claimed

Status: accepted

## Decision
Shorten verbose command output with a `PostToolUse` `updatedToolOutput` that keeps every error, warning, failure and summary line and saves the full output to a local file. Offer `claudeforge run -- <cmd>` for the same. Add a repository map and suggest language servers for precise navigation. Integrate RTK and Graphify as optional adapters that are detected, never installed silently. `claudeforge bench` measures start-up context with real `claude -p` runs and compression on a fixture corpus.

## Consequences
Documentation only quotes numbers produced by `bench`. RTK rewrites shell commands, which stops permission rules from matching them; the adapter says so before enabling it.
