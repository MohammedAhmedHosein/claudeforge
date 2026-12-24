# Threat model

## Assets
The user's projects, credentials on the machine, remote environments (DEV, QA, UAT, PROD), the user's Claude Code configuration, and the records Steelgate keeps.

## Threats and controls

| Threat | Control | Residual risk |
|---|---|---|
| The agent runs a destructive or production-changing command by mistake | Guard hook: deny for never-acceptable actions, ask for high-risk ones; permission rules as a second layer | Commands written to evade text matching (`/bin/rm`, `sh -c "$(printf ...)"`) |
| A reviewer agent edits code it should only review | `agent_type`-keyed hook refuses writes, redirects outside temp folders, and non-read-only programs | Programs that write as a side effect of reading are possible; the list is short and tested |
| Secrets leak into code, logs or history | Guard denies writing real credentials into source files; redaction before storage; history metadata-only by default | Secrets in shapes the patterns do not know |
| A third-party skill contains instructions or scripts that act against the user | Static review (instruction overrides, permission bypasses, secret uploads, hidden Unicode, binaries, symlinks, files removed by malware protection), quarantine, no execution, content-hash-bound decisions, the user's instructions take precedence | A skill's plain advice can still be wrong; Claude is told it is third-party text |
| A tampered release or installer | SHA-256 verification against `checksums.txt`; cosign signature verification when available | Without cosign, a compromised release host could replace both archive and checksums |
| The plugin's launcher downloads a program on first use | Only at session start or on a direct command, only the release matching the plugin version, checked against SHA-256 checksums pinned in the plugin's own files (so a swapped release asset is refused), HTTPS only, into Steelgate's own folder, with a lock; no settings or PATH changes; `STEELGATE_BIN` must be absolute and relative PATH entries are skipped, so a repository cannot plant the program | Whoever can change the plugin's git source can change the pinned checksums too |
| An opt-in online skill (skills.sh) carries instructions or code that act against the user | Off by default. Search accepts at most 6 short words and refuses paths, URLs, emails, host names and key-like strings. Reading a skill, unlocking a restricted one and turning online search on ask the user (guard and permission rule, with any flag spelling and any letter case of the program or its wrapper); so does a catalog command that moves Steelgate's settings or skill server (STEELGATE_HOME, STEELGATE_SKILLS_URL, HOME, an earlier export) or whose arguments are only known when it runs ($, backticks, globs, braces, xargs). It is shown only if skills.sh has published audits and each one passes (a warning or medium risk is shown as a caution; a fail, a high risk or any status Steelgate does not recognise blocks it), and Steelgate's rules find nothing serious. A failed audit stops it before anything is downloaded. Every text file is normalised once (control, format and known invisible characters removed, unusual spaces made plain) and that same text is both reviewed and shown; unsafe, duplicate or clashing file names, .git folders and missing or extra SKILL.md files are refused, files named like images or binaries are scanned too and may not be run by the skill, and size, depth and file count are capped. Refusals give counts and rule names only, never third-party file names or text. The skill text is framed by random markers with the warning repeated after it. Nothing is installed and scripts are never run. The unrelated-repository filter is a heuristic that only reduces noise | A harmful skill whose wording passes both reviews; Claude still reads it as third-party text under the user's rules. The search words are chosen by Claude, so a prompt injection could still send short words the user did not intend. The guard reads commands, it does not run them: a command built deliberately to hide its arguments (for example input read from a file, or `env -S`) can avoid Steelgate's ask, and Claude Code's own permission prompt is then the check |
| A crafted repository injects terminal escape sequences through its branch name | Branch and folder names are stripped of control characters before the status line and banner print them | None known |
| Steelgate breaks the user's configuration | Backup before every change, order-preserving merge, manifest of owned entries, byte-exact uninstall, refusal to overwrite files it does not own | None known; covered by tests |
| A Steelgate bug blocks work | Hooks fail open, are logged and reported; time budgets on every hook (a guard check gets 4 seconds, then asks; recording what happened stops 8 seconds after the hook started, inside Claude Code's 10-second limit) | Protection is off while the hook is broken, which the session-start check reports |

## Permission modes

The guard reads the permission mode chosen in Claude Code with every tool call.

**Blocks stand in every mode.**

**Asks that follow the mode.** Only asks about ordinary risk do this: deploys, production targets, migrations, destructive SQL, destructive Git, deleting folders in the home folder, and editing production settings files or private keys. The guard marks each one where it is made.
- auto and bypass: no such asks;
- accept edits: no such asks about file edits;
- manual and plan: as always.

**Asks that hold in every mode.**
- **Switching Steelgate off or swapping its source:** `steelgate uninstall`, `claude plugin disable steelgate@steelgate`, `STEELGATE_*` location overrides, in every spelling the guard can read.
- **Changing Steelgate's own files, or the Claude Code settings and plugins that switch it on:** for example `rm ~/.local/bin/steelgate`, `sed -i` on `~/.claude/settings.json`, a redirect into it, or a Write.
- **Commands the guard could not check:** too long, too slow, nested too deeply, code held in text, lines it cannot read safely.
- **Piping a download into a shell, and a credential on the command line.**

So a prompt injection cannot use auto mode to remove the guard, and a command the guard could not read does not run silently.

**How the self-protection checks run.**
- Every spelling the guard can read counts, after quotes, escapes and line continuations are removed.
- They run beside the other checks, so another ask found first in the same command cannot hide them.
- File paths are compared without regard to letter case, after cleaning `//`, `./` and `..`.
- A glob from the home folder (`~/.steel*`) counts when it can match.

**Their limits.**
- Steelgate files reached through a link, or through a relative path after `cd`.
- Changes made by an interpreter (`python -c`, `node -e`).
- A program name known only when the command runs (`$(which steelgate) uninstall`).
- Custom locations set with `CLAUDE_CONFIG_DIR` or `STEELGATE_HOME`.

The consequence: in auto or bypass mode, a risky but not catastrophic command, such as a production deploy, runs without Steelgate asking. Choose manual mode for work where you want those prompts.

## Out of scope
A malicious local user, a compromised Claude Code binary, and deliberate attacks by a model instructed to evade the guard. Use Claude Code's sandbox for those.

## How the guard reads commands (0.3.0)

The guard reads each command twice: with its own fast parser, and with a real shell parser (mvdan.cc/sh) using bash's grammar, or zsh's when bash's does not fit. Every command the parser finds is checked, including input fed by heredocs and here-strings (checked by the program that reads it), `export`/`declare` statements, brace expansions (up to 1,000 words; more asks) and commands handed to `find -exec`, `trap`, `su`/`runuser`/`flock`/`script` with `-c` or `--command` (also behind `sudo`, `env`, `nohup`, `timeout` and other wrappers), `watch`, `cmd /c` (and `/r`) and `powershell -c`/`-Command` wherever `-Command` appears among the options; the stricter of the two verdicts wins. Text that is probably data (heredoc bodies not fed to a shell, quoted text spanning lines) is also checked line by line, and anything dangerous in it asks. It asks, rather than guessing, when neither grammar reads a command, when a shell, `sudo -s`, `su` or ssh reads commands from a pipe or from `<(...)` (including `bash -s`, `source`, `.` and `< <(...)`), when a program's name is disguised by a glob or `$'\x..'` escapes, for zsh expansions that run code, for SQL client shell escapes and SQL input made by `<(...)`, for commands over 200 KB, and whenever a check takes longer than 4 seconds: the hook has 10, and Claude Code goes ahead unchecked when it runs out, so a slow check asks instead.

Replaying 53,187 real Claude Code commands, this asked about 80 more than before (0.15%), mostly long multi-line scripts neither grammar reads completely; none that was allowed is now denied.

Still out of scope: values that exist only when the command runs (a program or path held in a variable, file contents, `eval` of computed text), programs the user renamed, and PowerShell beyond the specific checks above (it has no full parser here). The guard reduces mistakes and makes evasion harder; it is not a sandbox.
