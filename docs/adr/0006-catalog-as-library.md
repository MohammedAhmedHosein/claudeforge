# 6. The skill catalog is a reviewed, searchable library

Status: accepted

## Context
The agentic-awesome-skills catalog has about 3,900 skills. Claude Code lists every installed skill name on each request, which would cost tens of thousands of tokens and push out the descriptions of the skills users already rely on. The catalog is third-party content (MIT code, CC BY 4.0 text).

## Decision
Do not install catalog skills as native skills and do not bundle them. `claudeforge catalog update` downloads a pinned release, reviews every skill statically (never executing it), quarantines risky or unclassified ones, copies approved ones to `~/.claudeforge/catalog/<tag>` and indexes them with BM25 over an inverted index stored in SQLite. A plugin skill teaches Claude to search and load them; a `UserPromptSubmit` hook suggests at most three confident matches.

## Consequences
Catalog updates are reviewed before activation and can be rolled back. Attribution is kept in THIRD_PARTY_NOTICES.md and printed with each loaded skill.

## Amendment (phase 6)
FTS5 was replaced by an inverted index in plain SQLite tables, scored in SQL with the same BM25 formula as the prototype that was calibrated on the real catalog. FTS5's built-in ranking would have needed new, untested confidence thresholds. A `CROSS JOIN` keeps the query starting from the query words: 0.1 ms instead of 31 ms per search on 62,809 index rows.
