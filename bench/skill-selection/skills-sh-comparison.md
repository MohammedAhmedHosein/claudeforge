# ClaudeForge's local skill selection compared with find-skills (skills.sh)

Measured on 2026-12-22 with the 15 prompts of `blind.json`.

- **ClaudeForge 0.2.2**: the real prompt hook, catalog v23.0.0 (3,599 approved skills), no installed skills, the prompt as typed.
- **find-skills**: `npx skills@latest find <keywords>` with telemetry off (`DISABLE_TELEMETRY=1 DO_NOT_TRACK=1`). The skill tells Claude to turn a request into a few keywords; the keywords were written down before the run (`skills-sh-keywords.json`).

Raw results and timings: `skills-sh-comparison.json`. Both lists were judged with the same rule: a suggestion is right when its name and purpose clearly match the prompt's technology and task. The judgements are one person's, so read the numbers as a comparison.

| | ClaudeForge (local) | find-skills (skills.sh) |
|---|---|---|
| Best suggestion is right | 12/15 (80%) | 11/15 (73%) |
| A right skill among the top three | 12/15 (80%) | 14/15 (93%) |
| No suggestion | 2 | 0 |
| Clearly wrong best suggestion | 1 | 3 |
| Best result from an unrelated repository (for example a Drizzle skill inside a Svelte "kit") | 0 | 4 |
| Time per search | about 13 ms, offline | about 2.5 s, needs the network and Node.js 22.20+ |
| What leaves the machine | nothing | the search words, plus anonymous telemetry unless turned off |

**Reading.** skills.sh covers more ground: it found skills where ClaudeForge's catalog had none (Prisma relations, App Store submission, invoices). ClaudeForge's first pick is more often right, never came from an unrelated repository, and costs no network round trip. find-skills ranks by install counts, and several high-count results were copies of a skill published inside unrelated repositories, which is a supply-chain risk for an agent that installs what it finds.

## Hybrid, as shipped in 0.3.0

ClaudeForge 0.3.0 searches locally first and, if the user turned online search on, lets Claude search skills.sh only when nothing local fits. It calls skills.sh's search API directly (about 1.2 s, no Node.js, no telemetry), hides results from unrelated bundle repositories, asks the user before reading a skill, and shows it only if skills.sh's published audits have no failure and ClaudeForge's review of the exact downloaded text finds nothing serious. On these 15 prompts the two former gaps (Prisma relations, App Store submission) were caused by the prompt gate, not the catalog; with the extra task verbs in 0.3.0 the local catalog answers both, so online search is left for real gaps.
