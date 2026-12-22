# 9. Verified one-command distribution

Status: accepted

## Context
One-line installers (`curl ... | sh`, `irm ... | iex`) are convenient but run code that the user has not checked.

## Decision
Releases are built by GoReleaser in GitHub Actions with `checksums.txt` signed keylessly by cosign. `install.sh` and `install.ps1` download the archive and the checksums, verify SHA-256 (and the signature when cosign is available), and only then run the binary. The scripts are short enough to read before running, and the README shows how to download and inspect them first.

## Consequences
A tampered archive is refused. Signature verification needs cosign on the user's machine; without it the installer says that only the checksum was verified.

## Amendment (0.2.0): pinned checksums

The plugin can now install the program on its own (plugin-only installs), so the download needs a trust anchor that does not come from the release host. Each release is built once with `scripts/release-local.sh`, which writes the archives' SHA-256 checksums into `plugin/checksums.txt`; that file is committed and the commit is tagged. The plugin's launcher installs only archives matching those pinned checksums, so a replaced release asset is refused even without cosign. Rebuilding in CI would produce different bytes (different build time and toolchain), so the GitHub workflow no longer builds releases: `sign-release` only checks that the published `checksums.txt` equals the pinned one and signs it with cosign. GoReleaser's configuration stays for snapshot builds. Releasing steps are in RELEASING.md.
