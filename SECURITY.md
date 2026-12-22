# Security policy

## Reporting a vulnerability

Please report security problems privately through [GitHub's private vulnerability reporting](https://github.com/MohammedAhmedHosein/claudeforge/security/advisories/new), not in a public issue. Include the version (`claudeforge --version`), the affected command or hook, steps to reproduce, and the impact. You will get an answer within 7 days.

Supported: the latest release.

## What ClaudeForge protects, and what it does not

ClaudeForge's guard is a **deterministic policy on command text**. It reliably stops the dangerous commands an agent writes in the ordinary course of work. It is not a sandbox and does not stop a deliberately obfuscated command. Defence in depth:

1. The guard hook (deny or ask).
2. Permission rules merged into `settings.json`, which hold even if the hook cannot start.
3. Claude Code's own permission prompts and, for strong isolation, its sandbox.

In scope for reports: a common command the guard misses or wrongly blocks, a way for a reviewer agent to write files, data written outside `~/.claudeforge`, secrets stored unredacted, a way for a catalog skill to run code during review, and installer or update verification bypasses.

See [docs/threat-model.md](docs/threat-model.md).

## Release integrity

Release archives are listed in `checksums.txt`. The installers and `claudeforge update` refuse an archive whose SHA-256 does not match. The same checksums are pinned in the plugin (`plugin/checksums.txt`), and the plugin installs its program only when the download matches them. Releases are built once by a maintainer (RELEASING.md); the `sign-release` workflow adds a cosign signature (keyless, GitHub OIDC) to `checksums.txt` after checking it equals the pinned copy, and when cosign is installed the installers verify that signature too. Release notes say whether a release is signed.
