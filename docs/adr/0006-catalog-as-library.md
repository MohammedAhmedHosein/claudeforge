# 6. The skill catalog is a reviewed, searchable library

Status: accepted

## Context
The agentic-awesome-skills catalog has about 3,900 skills. Claude Code lists every installed skill name on each request, which would cost tens of thousands of tokens and push out the descriptions of the skills users already rely on. The catalog is third-party content (MIT code, CC BY 4.0 text).

## Decision
Do not install catalog skills as native skills and do not bundle them. `claudeforge catalog update` downloads a pinned release, reviews every skill statically (never executing it), quarantines risky or unclassified ones, copies approved ones to `~/.claudeforge/catalog/<tag>` and indexes them with SQLite FTS5 (BM25). A plugin skill teaches Claude to search and load them; a `UserPromptSubmit` hook suggests at most three confident matches.

## Consequences
Catalog updates are reviewed before activation and can be rolled back. Attribution is kept in THIRD_PARTY_NOTICES.md and printed with each loaded skill.
