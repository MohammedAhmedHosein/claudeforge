#!/bin/sh
# Rebuild the README screenshots of the dashboard, the guided setup and a new terminal from the
# current code, with demo data (nothing from your own history).
#
#   ./scripts/screenshots.sh [version]      e.g. ./scripts/screenshots.sh 0.3.1
#
# Needs Go, sqlite3, Python 3 with Pillow, and Google Chrome or Chromium. Writes docs/images/.
# The installer, launcher, gate-run and status-line images come from real runs and are not redone here.
set -eu
cd "$(dirname "$0")/.."
version=${1:-$(sed -n 's/.*"version": *"\([^"]*\)".*/\1/p' plugin/.claude-plugin/plugin.json)}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/ansi" "$work/png" "$work/home/.steelgate" "$work/home/code/shop-api"

echo "Capturing the dashboard and setup screens"
STEELGATE_SHOTS="$work/ansi" go test -count=1 -run TestScreenshots ./internal/tui >/dev/null

echo "Capturing a new terminal (steelgate shell banner) with a demo home"
go build -ldflags "-X github.com/MohammedAhmedHosein/steelgate/internal/version.Version=$version" -o "$work/steelgate" ./cmd/steelgate
echo '{}' >"$work/home/.steelgate/manifest.json"
HOME="$work/home" STEELGATE_HOME="$work/home/.steelgate" "$work/steelgate" history status >/dev/null
sqlite3 "$work/home/.steelgate/forge.db" "
  INSERT OR REPLACE INTO kv(key, value) VALUES ('catalog.active', 'v23.0.0');
  WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 3599)
    INSERT INTO catalog_skills(tag, id, status) SELECT 'v23.0.0', 'skill-' || i, 'approved' FROM n;
  WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 12)
    INSERT INTO sessions(id, started_at) SELECT 'demo-' || i, strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '-' || i || ' hours') FROM n;"
(cd "$work/home/code/shop-api" && HOME="$work/home" STEELGATE_HOME="$work/home/.steelgate" STEELGATE_STYLE=fancy \
  "$work/steelgate" shell banner >"$work/ansi/11-new-terminal.ansi")

echo "Rendering"
python3 scripts/render-shots.py "$work/ansi" "$work/png"
for pair in 1-steelgate-ui-overview:dashboard-overview 2-steelgate-ui-sessions:dashboard-sessions \
  3-steelgate-ui-guard:dashboard-guard 4-steelgate-ui-skills:dashboard-skills 5-steelgate-setup:setup \
  6-steelgate-setup-done:setup-done 11-new-terminal:shell-banner; do
  cp "$work/png/${pair%%:*}.png" "docs/images/${pair#*:}.png"
done
echo "Updated docs/images"
