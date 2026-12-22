# Benchmarks

Numbers from development runs on an Apple silicon Mac with Claude Code 2.1.353. Reproduce them with the commands shown.

## Start-up context

`claudeforge bench startup --plugin-dir plugin --model opus --isolated` runs three real one-word requests. `--isolated` leaves out user settings so only ClaudeForge differs.

| Run | Input tokens |
|---|---|
| With ClaudeForge | 18,709 |
| Without ClaudeForge | 16,998 |
| No customizations at all | 16,050 |

ClaudeForge adds about 1,711 tokens per session (the workflow, ten agent descriptions and two skill descriptions).

## Output compression

`claudeforge bench compress` shortens a fixed corpus in `internal/compress/testdata` and checks that every listed important line survives.

| Sample | Before | After | Kept every important line |
|---|---|---|---|
| vitest, 1 failure | 15,720 | 526 | yes |
| pytest, 1 failure | 16,359 | 567 | yes |
| go test, 1 failure | 15,543 | 138 | yes |
| server log, 3 problems | 66,458 | 672 | yes |
| git diff with a lockfile | 47,746 | 246 | yes |
| npm install with an advisory | 12,202 | 221 | yes |
| **Total** | **174,028** | **2,370** | |

Characters, not tokens. Live sessions with a 301-test Node suite: 15,800 → 1,190 characters (failing) and 14,983 → 348 (passing).

Note: Claude Code does not let a hook replace the output of a command that exits non-zero, so failing runs are shortened only when run through `claudeforge run`, which the session workflow recommends.

## Hook latency

Median and 95th percentile over 30 runs each, warm.

| Hook | Median | p95 |
|---|---|---|
| pre-tool-use (guard) | 4.1 ms | 4.8 ms |
| post-tool-use (record, compress) | 10.9 ms | 14.9 ms |
| user-prompt-submit (catalog search) | 7.7 to 10.8 ms | 17 to 42 ms |

Since 0.2.0 the plugin's hooks start through `plugin/bin/claudeforge`, a shell launcher. Measured on the same machine over 30 runs, a pre-tool-use hook took 4.9 ms when the program was run directly and 10.4 ms through `sh` and the launcher: about 5.5 ms more per hook.

The first run of a newly downloaded binary can take several hundred milliseconds on macOS while the system checks it.
