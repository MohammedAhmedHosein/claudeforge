#!/bin/sh
# Builds release archives locally with the same names and contents as GoReleaser, for when the
# release workflow cannot run. Output: dist/<version>/. The checksums are not signed.
#   scripts/release-local.sh 0.1.0
set -eu
cd "$(dirname "$0")/.."
version="${1:?usage: scripts/release-local.sh <version, e.g. 0.1.0>}"
# the plugin's launcher downloads the release named by plugin.json, so they must agree
plugin_version="$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' plugin/.claude-plugin/plugin.json | head -n 1)"
[ "$plugin_version" = "$version" ] || { echo "plugin.json says $plugin_version, not $version: update it first" >&2; exit 1; }
commit="$(git rev-parse --short HEAD)"
date="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
out="dist/$version"
rm -rf "$out" && mkdir -p "$out"
pkg=github.com/MohammedAhmedHosein/claudeforge/internal/version
for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os="${target%/*}" arch="${target#*/}"
  name="claudeforge_${version}_${os}_${arch}"
  stage="$out/stage/$name" && mkdir -p "$stage"
  bin=claudeforge && [ "$os" = windows ] && bin=claudeforge.exe
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X $pkg.Version=$version -X $pkg.Commit=$commit -X $pkg.Date=$date" -o "$stage/$bin" ./cmd/claudeforge
  cp LICENSE NOTICE README.md THIRD_PARTY_NOTICES.md "$stage/"
  if [ "$os" = windows ]; then (cd "$stage" && zip -q -X "../../$name.zip" ./*)
  else tar -C "$stage" -czf "$out/$name.tar.gz" $(cd "$stage" && ls)
  fi
done
rm -rf "$out/stage"
(cd "$out" && shasum -a 256 claudeforge_* > checksums.txt)
# The plugin's launcher trusts only these pinned checksums: commit this file before tagging.
cp "$out/checksums.txt" plugin/checksums.txt
echo "Pinned the checksums in plugin/checksums.txt: commit it, then tag that commit"
echo "Built $(ls "$out" | wc -l | tr -d ' ') files in $out"
