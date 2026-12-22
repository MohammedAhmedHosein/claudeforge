---
name: quality-gate
description: Run the project's own build, type, lint and test commands and judge twelve release gates (PASS, FAIL, NOT VERIFIED, NOT APPLICABLE). Use before calling work done, when asked whether something is ready for production, or to add quality gates to GitHub Actions, GitLab CI or Jenkins.
allowed-tools: Bash(claudeforge gate detect*) Bash(claudeforge gate report*)
---

# Quality gate

## Run it

| Need | Command |
|---|---|
| The commands this project has | `claudeforge gate detect` |
| Record failures that exist before a risky change | `claudeforge gate baseline` |
| Run everything and judge | `claudeforge gate run` |
| Only some checks | `claudeforge gate run --only types,lint` |
| Compare with a branch instead of the last commit | `claudeforge gate run --base origin/main` |
| Record a review that really happened | `claudeforge gate attest "code_review=PASS: code-reviewer agent, no blocking findings"` |

It uses the project's own commands from package.json, Maven, Gradle, pyproject, Cargo, Go, .NET and Makefiles. It does not install dependencies, deploy, or contact external scanners. Exit codes: 0 production-ready, 1 a gate failed, 2 something is not verified.

## Judge it

- Compilation, types, lint, unit and integration tests are run. Changed files are scanned for real credentials.
- Regression, security, database, API, performance, code review and deployment need a person or an agent. They stay NOT VERIFIED until attested with real evidence, and any later code change clears every result.
- With nothing uncommitted, a feature branch is compared with the default branch; with no change in view, review gates stay NOT VERIFIED.
- Ask the user before running a scanner that sends the dependency list to a service (`npm audit`, `osv-scanner`).
- Failures that were in the baseline are still failures: report them as existing, separately from new ones.
- Any FAIL or NOT VERIFIED means the work is not production-ready. Say so plainly.

## Add gates to CI

Only when the user asks, in that project. Start from the matching file in `templates/` (`github-actions.yml`, `gitlab-ci.yml`, `Jenkinsfile`), then:

1. Replace the placeholder commands with the ones `claudeforge gate detect` prints, and delete stages that do not apply.
2. Pin every action and image to a version the project trusts.
3. Keep production behind a manual approval, with a smoke test and a rollback step after it.
4. Validate the file with the platform's own linter before committing.
