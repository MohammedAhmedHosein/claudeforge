# 9. Verified one-command distribution

Status: accepted

## Context
One-line installers (`curl ... | sh`, `irm ... | iex`) are convenient but run code that the user has not checked.

## Decision
Releases are built by GoReleaser in GitHub Actions with `checksums.txt` signed keylessly by cosign. `install.sh` and `install.ps1` download the archive and the checksums, verify SHA-256 (and the signature when cosign is available), and only then run the binary. The scripts are short enough to read before running, and the README shows how to download and inspect them first.

## Consequences
A tampered archive is refused. Signature verification needs cosign on the user's machine; without it the installer says that only the checksum was verified.
