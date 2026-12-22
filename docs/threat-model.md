# Threat model

## Assets
The user's projects, credentials on the machine, remote environments (DEV, QA, UAT, PROD), the user's Claude Code configuration, and the records ClaudeForge keeps.

## Threats and controls

| Threat | Control | Residual risk |
|---|---|---|
| The agent runs a destructive or production-changing command by mistake | Guard hook: deny for never-acceptable actions, ask for high-risk ones; permission rules as a second layer | Commands written to evade text matching (`/bin/rm`, `sh -c "$(printf ...)"`) |
| A reviewer agent edits code it should only review | `agent_type`-keyed hook refuses writes, redirects outside temp folders, and non-read-only programs | Programs that write as a side effect of reading are possible; the list is short and tested |
| Secrets leak into code, logs or history | Guard denies writing real credentials into source files; redaction before storage; history metadata-only by default | Secrets in shapes the patterns do not know |
| A third-party skill contains instructions or scripts that act against the user | Static review (instruction overrides, permission bypasses, secret uploads, hidden Unicode, binaries, symlinks, files removed by malware protection), quarantine, no execution, content-hash-bound decisions, the user's instructions take precedence | A skill's plain advice can still be wrong; Claude is told it is third-party text |
| A tampered release or installer | SHA-256 verification against `checksums.txt`; cosign signature verification when available | Without cosign, a compromised release host could replace both archive and checksums |
| The plugin's launcher downloads a program on first use | Only at session start or on a direct command, only the release matching the plugin version, through the same verifying installer, into ClaudeForge's own folder, with a lock against parallel runs; no settings or PATH changes | Same as above: the release host is trusted when cosign is absent |
| ClaudeForge breaks the user's configuration | Backup before every change, order-preserving merge, manifest of owned entries, byte-exact uninstall, refusal to overwrite files it does not own | None known; covered by tests |
| A ClaudeForge bug blocks work | Hooks fail open, are logged and reported; time budgets on every hook | Protection is off while the hook is broken, which the session-start check reports |

## Out of scope
A malicious local user, a compromised Claude Code binary, and deliberate attacks by a model instructed to evade the guard. Use Claude Code's sandbox for those.
