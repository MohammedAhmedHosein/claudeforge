# Privacy

ClaudeForge has no telemetry, no accounts and no servers. Nothing it records leaves your machine.

## What is stored, where

Everything is in `~/.claudeforge` (`%USERPROFILE%\.claudeforge` on Windows), readable only by you (files are created with mode 0600 where the system supports it).

| Data | Default (metadata) | Full mode (opt-in) |
|---|---|---|
| Sessions: start, end, project folder, model | yes | yes |
| Token counts from Claude Code's local transcripts | yes | yes |
| Prompts | length only | redacted text |
| Tool calls: tool, short redacted target (first line of a command, file path, host of a URL), outcome, duration | yes | yes |
| Guard decisions and subagent activity | yes | yes |
| Assistant replies | no | redacted text |
| Full output of shortened commands | `outputs/`, kept 7 days | same |

Redaction removes API keys, tokens, passwords, bearer headers, JWTs and connection-string passwords before anything is stored. It is pattern-based, so do not paste secrets into prompts.

## Your controls

```sh
claudeforge history status            # what is recorded and how much
claudeforge history disable           # record nothing
claudeforge history enable --full     # opt in to redacted text
claudeforge history retention 14      # keep 14 days (default 30)
claudeforge history export --out me.jsonl
claudeforge history delete --all --yes
claudeforge uninstall --purge --yes   # remove ClaudeForge and its data (backups are kept)
```

## Network access

Apart from opt-in online skill search (below), ClaudeForge connects to the network only when you ask it to: `catalog update` and `catalog check` (git, to the catalog's GitHub repository), and `update` (GitHub releases). The skill catalog is reviewed locally; nothing in it is executed.

**Online skill search is off unless you turn it on** (`claudeforge setup`, or `claudeforge catalog online on`). What happens when it is on:

- When nothing local matches a task, ClaudeForge tells Claude it may search skills.sh. Claude then runs `claudeforge catalog search --online <words>` without asking you. ClaudeForge itself never sends your prompt; it accepts at most 6 short words and refuses anything that looks like a path, URL, email address or key, but Claude chooses the words.
- Reading a skill (`catalog show --online owner/repo@skill`) always asks you first. It sends that skill's name to skills.sh, downloads the skill into a temporary folder, reviews it there and deletes the folder. Nothing is installed.
- skills.sh sees what any website sees: your IP address and a `claudeforge` user agent. ClaudeForge sends no telemetry.
- `claudeforge catalog online off` stops all of it.
