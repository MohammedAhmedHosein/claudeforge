# 7. Deterministic guard plus permission rules

Status: accepted

## Context
Natural-language instructions are not enforcement. Protection of DEV, QA, UAT and PROD must work even when the model ignores instructions.

## Decision
A Go `PreToolUse` guard returns `deny` for actions that are never acceptable from an agent (wiping a home folder, force-pushing a protected branch, sending a secrets file) and `ask` for high-risk actions the user may want (deploys, destructive SQL, infrastructure changes). The CLI also adds permission deny/ask rules for the most important cases.

## Consequences
The guard parses command text, so it can be evaded on purpose; it is documented as a guard against mistakes, not a sandbox. Its policy has a table-driven test suite.
