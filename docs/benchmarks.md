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

## Skill selection

`bench/skill-selection/eval.py` sends realistic prompts through the real prompt hook, with the reviewed catalog v23.0.0 active (3,599 approved skills) and no installed skills. Each prompt lists the skills a person would accept. `cases.json` (40 prompts) guided the 0.2.0 ranking change; `holdout.json` (20 prompts) was written before that change and never tuned on. `negatives.json` holds small talk that must get no suggestion.

| Set | Measure | 0.1.1 | 0.2.0 |
|---|---|---|---|
| cases (40) | best suggestion is an accepted skill | 62% | 80% |
| cases (40) | an accepted skill among the suggestions | 75% | 87% |
| cases (40) | accepted share of all suggestions | 57% | 71% |
| holdout (20) | best suggestion is an accepted skill | 65% | 75% |
| holdout (20) | an accepted skill among the suggestions | 70% | 85% |
| holdout (20) | accepted share of all suggestions | 59% | 73% |
| small talk (7) | prompts that got a suggestion | 0 | 0 |

About two skills are suggested per prompt in both versions, and the hook's median time stayed near 13 ms including process start. The change: a skill whose distinctive name words all appear in the prompt (generic words such as expert, pro and patterns do not count) scores 1.6 times higher and may be suggested on one shared word at 70% of the floor, and the prompt's words also match their other forms (harden and hardening, migrate and migration) at 0.6 weight. The answer lists are one person's judgement, so read the numbers as a comparison between versions, not as absolute accuracy.
