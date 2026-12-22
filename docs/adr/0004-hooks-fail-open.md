# 4. Hooks fail open, visibly

Status: accepted

## Context
A hook that crashes or is missing must not stop the user from working, but silent failure would hide that protection is off.

## Decision
Hooks use exec form `claudeforge hook <event>`. Internal errors are logged, reported on stderr and exit 1 (non-blocking). `SessionStart` warns when the binary or its data is unhealthy. Mandatory protections also exist as permission deny/ask rules, which do not depend on the hook.

## Consequences
If the binary is missing from `PATH`, Claude Code shows hook errors until `claudeforge doctor` is run. The installer verifies that `claudeforge` resolves on `PATH`.
