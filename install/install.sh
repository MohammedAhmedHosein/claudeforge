#!/bin/sh
# ClaudeForge installer for macOS and Linux.
#
#   curl -fsSL https://raw.githubusercontent.com/MohammedAhmedHosein/claudeforge/main/install/install.sh | sh
#
# To read it first:  curl -fsSLO <same URL> && less install.sh && sh install.sh
#
# It downloads one release archive and checksums.txt, verifies the archive's SHA-256 (and the
# signature on checksums.txt when cosign is installed), installs the binary, then runs
# `claudeforge install`, which backs up and merges your Claude Code configuration.
#
# Environment:
#   CLAUDEFORGE_VERSION      release tag to install, e.g. v0.1.0 (default: latest)
#   CLAUDEFORGE_INSTALL_DIR  where the binary goes (default: ~/.local/bin)
#   CLAUDEFORGE_NO_SETUP=1   install the binary only
#   CLAUDEFORGE_BASE_URL     download root for mirrors and tests
set -eu

REPO="MohammedAhmedHosein/claudeforge"
BASE_URL="${CLAUDEFORGE_BASE_URL:-https://github.com/$REPO/releases/download}"
INSTALL_DIR="${CLAUDEFORGE_INSTALL_DIR:-$HOME/.local/bin}"
IDENTITY="https://github.com/$REPO/.github/workflows/release.yml@refs/tags/"

say() { printf '%s\n' "claudeforge-install: $*" >&2; }
die() { say "$*"; exit 1; }

fetch() { # url destination
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --proto '=https,http' --retry 2 -o "$2" "$1"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$2" "$1"
  else
    die "needs curl or wget"
  fi
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1
  elif command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1
  else die "needs sha256sum or shasum to verify the download"
  fi
}

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) die "unsupported system $(uname -s); on Windows use install.ps1" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) die "unsupported processor $(uname -m)" ;;
esac

tag="${CLAUDEFORGE_VERSION:-}"
if [ -z "$tag" ]; then
  api="${CLAUDEFORGE_API_URL:-https://api.github.com/repos/$REPO/releases/latest}"
  tmp_json="$(mktemp)"
  fetch "$api" "$tmp_json" || die "could not look up the latest release"
  tag="$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$tmp_json" | head -n 1)"
  rm -f "$tmp_json"
  [ -n "$tag" ] || die "could not read the latest release tag"
fi
case "$tag" in v[0-9]*) ;; *) die "unexpected release tag '$tag'" ;; esac
version="${tag#v}"
archive="claudeforge_${version}_${os}_${arch}.tar.gz"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT INT TERM
say "downloading $archive ($tag)"
fetch "$BASE_URL/$tag/$archive" "$work/$archive" || die "download failed: $BASE_URL/$tag/$archive"
fetch "$BASE_URL/$tag/checksums.txt" "$work/checksums.txt" || die "could not download checksums.txt"

expected="$(awk -v name="$archive" '$2 == name || $2 == "*" name { print $1 }' "$work/checksums.txt" | head -n 1)"
[ -n "$expected" ] || die "checksums.txt has no entry for $archive"
actual="$(sha256 "$work/$archive")"
[ "$expected" = "$actual" ] || die "checksum mismatch for $archive: refusing to install"
say "checksum verified"

if command -v cosign >/dev/null 2>&1; then
  fetch "$BASE_URL/$tag/checksums.txt.sig" "$work/checksums.txt.sig" && fetch "$BASE_URL/$tag/checksums.txt.pem" "$work/checksums.txt.pem" ||
    die "cosign is installed but the release signature could not be downloaded"
  cosign verify-blob --certificate "$work/checksums.txt.pem" --signature "$work/checksums.txt.sig" \
    --certificate-identity "$IDENTITY$tag" --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    "$work/checksums.txt" >/dev/null 2>&1 || die "signature verification failed: refusing to install"
  say "signature verified"
else
  say "cosign not found: verified the checksum only (install cosign to also verify the signature)"
fi

tar -xzf "$work/$archive" -C "$work" claudeforge || die "the archive has no claudeforge binary"
mkdir -p "$INSTALL_DIR"
target="$INSTALL_DIR/claudeforge"
if [ -f "$target" ]; then cp -p "$target" "$target.previous"; fi
cp "$work/claudeforge" "$target.new" && chmod 755 "$target.new" && mv -f "$target.new" "$target"
say "installed $("$target" --version) to $target"

case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) say "add $INSTALL_DIR to PATH so Claude Code's hooks can find claudeforge, for example:"
     say "  echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> ~/.zshrc   (or ~/.bashrc)" ;;
esac

if [ "${CLAUDEFORGE_NO_SETUP:-}" = "1" ]; then
  say "skipped setup; run \`claudeforge install\` when ready"
else
  PATH="$INSTALL_DIR:$PATH" "$target" install
fi
