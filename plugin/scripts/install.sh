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
#   CLAUDEFORGE_BASE_URL     download root for mirrors and tests (https; plain http only for localhost)
#   CLAUDEFORGE_CHECKSUMS_FILE  a local checksums.txt to trust instead of the release's own copy
#                            (the plugin's launcher passes the one pinned in the plugin)
#   CLAUDEFORGE_STYLE        plain or fancy (default: fancy in a terminal); NO_COLOR drops colour
#   CLAUDEFORGE_YES=1        install missing prerequisites (Claude Code, git) without asking
#   CLAUDEFORGE_NO_PREREQS=1 do not check or install prerequisites
#   CLAUDEFORGE_CLAUDE_INSTALLER_URL  Claude Code installer to use (default: Anthropic's official one)
set -eu

REPO="MohammedAhmedHosein/claudeforge"
BASE_URL="${CLAUDEFORGE_BASE_URL:-https://github.com/$REPO/releases/download}"
INSTALL_DIR="${CLAUDEFORGE_INSTALL_DIR:-$HOME/.local/bin}"
IDENTITY="https://github.com/$REPO/.github/workflows/release.yml@refs/tags/"

# Looks: a logo, icons and colour in a terminal; plain lines in logs and pipes.
if { [ -t 2 ] && [ "${TERM:-}" != dumb ] && [ "${CLAUDEFORGE_STYLE:-}" != plain ]; } || [ "${CLAUDEFORGE_STYLE:-}" = fancy ]; then
  fancy=1
else
  fancy=
fi
if [ -n "$fancy" ] && [ -z "${NO_COLOR:-}" ]; then
  e=$(printf '\033')
  V="$e[38;5;141m" C="$e[38;5;45m" G="$e[38;5;42m" A="$e[38;5;214m" R="$e[38;5;203m" D="$e[38;5;245m" B="$e[1m" N="$e[0m"
else
  V='' C='' G='' A='' R='' D='' B='' N=''
fi

logo() {
  [ -n "$fancy" ] || { printf '%s\n' "ClaudeForge installer" >&2; return; }
  printf '\n  %s%s%s%s%s\n' "$V" '╔═╗┬  ┌─┐┬ ┬┌┬┐┌─┐' "$C" '╔═╗┌─┐┬─┐┌─┐┌─┐' "$N" >&2
  printf '  %s%s%s%s%s   %s%sinstaller%s\n' "$V" '║  │  ├─┤│ │ ││├┤ ' "$C" '╠╣ │ │├┬┘│ ┬├┤ ' "$N" "$B" "$C" "$N" >&2
  printf '  %s%s%s%s%s   %sthe engineering framework for Claude Code%s\n\n' "$V" '╚═╝┴─┘┴ ┴└─┘─┴┘└─┘' "$C" '╚  └─┘┴└─└─┘└─┘' "$N" "$D" "$N" >&2
}

# step <icon> <label> <detail>
step() {
  if [ -n "$fancy" ]; then printf '  %s %s%-12s%s %s\n' "$1" "$B" "$2" "$N" "$3" >&2
  else printf '%s\n' "claudeforge-install: $2: $3" >&2
  fi
}
note() { if [ -n "$fancy" ]; then printf '     %s%s%s\n' "$D" "$*" "$N" >&2; else printf '%s\n' "claudeforge-install:   $*" >&2; fi; }
die() {
  if [ -n "$fancy" ]; then printf '  ❌ %sclaudeforge-install: %s%s\n' "$R" "$*" "$N" >&2
  else printf '%s\n' "claudeforge-install: $*" >&2
  fi
  exit 1
}
tilde() { case "$1" in "$HOME"/*) printf '~%s' "${1#"$HOME"}" ;; *) printf '%s' "$1" ;; esac; }

fetch() { # url destination
  case "$1" in
    *@*) die "refusing a download URL with credentials or an @ in it: $1" ;;
    https://*) proto='=https' ;;
    http://127.0.0.1[:/]* | http://localhost[:/]*) proto='=https,http' ;; # local mirrors and tests
    *) die "refusing to download over an insecure connection: $1" ;;
  esac
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --proto "$proto" --proto-redir "$proto" --connect-timeout 10 --speed-limit 1024 --speed-time 30 --max-time 600 --retry 2 -o "$2" "$1"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -T 20 -O "$2" "$1"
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

logo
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
step 💻 System "$( [ "$os" = darwin ] && echo macOS || echo Linux ) $arch"

# Prerequisites: Claude Code 2.1.300 or newer, and git for the skill catalog. Missing ones are
# installed with the user's consent, after showing exactly what will run: Claude Code with
# Anthropic's official installer, git with the system's package manager. Without a terminal to ask,
# nothing is installed unless CLAUDEFORGE_YES=1. Every program started here reads /dev/null, not
# stdin: under `curl | sh` stdin is the rest of this script.
MIN_CLAUDE=2.1.300
CLAUDE_INSTALLER="${CLAUDEFORGE_CLAUDE_INSTALLER_URL:-https://claude.ai/install.sh}"
USER_PATH="$PATH" # the PATH new terminals get; this run may add folders to its own copy
claude_bin() { command -v claude 2>/dev/null || { [ -x "$HOME/.local/bin/claude" ] && printf '%s\n' "$HOME/.local/bin/claude"; }; }
claude_version() { # empty when Claude Code is missing, "unknown" when its version cannot be read
  c=$(claude_bin) || return 0
  v=$("$c" --version </dev/null 2>/dev/null | sed -n 's/^[^0-9]*\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\).*/\1/p' | head -n 1)
  printf '%s\n' "${v:-unknown}"
}
older() { # true when version $1 is older than $2
  [ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$1" "$2" | sort -t. -k1,1n -k2,2n -k3,3n | head -n 1)" = "$1" ]
}
too_old() { [ -n "$cv" ] && [ "$cv" != unknown ] && older "$cv" "$MIN_CLAUDE"; }
claude_name() { if [ "$cv" = unknown ]; then echo "Claude Code (version not readable)"; else echo "Claude Code $cv"; fi; }
claude_usable() { [ -n "$cv" ] && ! too_old; }
git_works() {
  # On a Mac without the Command Line Tools, /usr/bin/git is a stub that opens Apple's installer.
  if [ "$os" = darwin ] && [ "$(command -v git 2>/dev/null)" = /usr/bin/git ] && ! xcode-select -p >/dev/null 2>&1; then return 1; fi
  git --version </dev/null >/dev/null 2>&1
}
git_plan() { # the command that installs git here, from fixed strings only
  if command -v brew >/dev/null 2>&1; then echo "brew install git"; return; fi
  if [ "$os" = darwin ]; then echo "xcode-select --install"; return; fi
  if [ "$(id -u)" = 0 ]; then s=; elif command -v sudo >/dev/null 2>&1; then s="sudo "; else return; fi
  if command -v apt-get >/dev/null 2>&1; then echo "${s}apt-get update -qq && ${s}env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq git"
  elif command -v dnf >/dev/null 2>&1; then echo "${s}dnf install -y -q git"
  elif command -v yum >/dev/null 2>&1; then echo "${s}yum install -y -q git"
  elif command -v pacman >/dev/null 2>&1; then echo "${s}pacman -S --noconfirm --needed git"
  elif command -v zypper >/dev/null 2>&1; then echo "${s}zypper --non-interactive install git"
  elif command -v apk >/dev/null 2>&1; then echo "${s}apk add git"
  fi
}
claude_ok=1
if [ "${CLAUDEFORGE_NO_PREREQS:-}" != 1 ]; then
  case "$CLAUDE_INSTALLER" in
    *@*) die "refusing a Claude Code installer URL with credentials or an @ in it: $CLAUDE_INSTALLER" ;;
    https://* | http://127.0.0.1[:/]* | http://localhost[:/]*) ;;
    *) die "refusing to download the Claude Code installer over an insecure connection: $CLAUDE_INSTALLER" ;;
  esac
  have_git=; git_works && have_git=1
  cv=$(claude_version)
  needs=
  [ -n "$have_git" ] || needs="git"
  if [ -z "$cv" ]; then needs="${needs:+$needs, }Claude Code"
  elif too_old; then needs="${needs:+$needs, }a newer Claude Code (found $cv, needs $MIN_CLAUDE+)"
  fi
  if [ -z "$needs" ]; then
    step ✅ Ready "$(claude_name) and git found"
  else
    step 🧰 Needs "$needs"
    plan_git=; [ -n "$have_git" ] || plan_git=$(git_plan)
    yes=; [ "${CLAUDEFORGE_YES:-}" = 1 ] && yes=1
    ask=; [ -z "$yes" ] && [ -n "$fancy" ] && [ "${CLAUDEFORGE_STYLE:-}" != fancy ] && (: </dev/tty) 2>/dev/null && ask=1
    if [ -n "$yes$ask" ]; then
      note "This will:"
      if [ -z "$have_git" ]; then
        if [ "$plan_git" = "xcode-select --install" ]; then note "  git:  open Apple's Command Line Tools installer (finish it, then run this installer again)"
        elif [ -n "$plan_git" ]; then note "  git:  run: $plan_git"
        else note "  git:  nothing (no package manager found): install git yourself"
        fi
      fi
      if [ -z "$cv" ]; then note "  Claude Code:  download and run Anthropic's installer from $CLAUDE_INSTALLER (with bash)"
      elif too_old; then note "  Claude Code:  run: claude update"
      fi
    fi
    if [ -n "$ask" ]; then
      printf '     Go ahead? [Y/n] ' >&2
      answer=; read -r answer </dev/tty || answer=n
      case "$answer" in [nN]*) ;; *) yes=1 ;; esac
    fi
    if [ -z "$yes" ]; then
      step ℹ️ Skipped "install them yourself, then run \`claudeforge install\`; or run this again with: curl -fsSL <this URL> | CLAUDEFORGE_YES=1 sh"
      [ -n "$have_git" ] || note "git: ${plan_git:-your package manager (brew install git, sudo apt install git, ...)}"
      claude_usable || note "Claude Code: curl -fsSL https://claude.ai/install.sh | bash   (or: claude update)"
    else
      if [ -z "$have_git" ]; then
        if [ -n "$plan_git" ]; then
          step ⬇️ git "running: $plan_git"
          sh -c "$plan_git" </dev/null || true
        fi
        if git_works; then step ✅ git "$(git --version </dev/null)"
        elif [ "$plan_git" = "xcode-select --install" ]; then step 🟡 git "finish the Command Line Tools window, then run this installer again (git is needed for the skill catalog)"
        else step 🟡 git "not installed: install git yourself; ClaudeForge works without it except the skill catalog"
        fi
      fi
      if [ -z "$cv" ]; then
        if command -v bash >/dev/null 2>&1; then
          step ⬇️ Claude "installing Claude Code with Anthropic's installer ($CLAUDE_INSTALLER)"
          ci=$(mktemp "${TMPDIR:-/tmp}/claude-install.XXXXXX")
          if fetch "$CLAUDE_INSTALLER" "$ci"; then bash "$ci" </dev/null || true; fi
          rm -f "$ci"
        else
          step 🟡 Claude "Anthropic's installer needs bash, which is missing: install bash, then run this again"
        fi
      elif too_old; then
        step 🔄 Claude "updating Claude Code $cv"
        "$(claude_bin)" update </dev/null || true
      fi
      cv=$(claude_version)
      if claude_usable; then step ✅ Claude "$(claude_name)"
      elif [ -n "$cv" ]; then step 🟡 Claude "Claude Code $cv is older than $MIN_CLAUDE and could not be updated: run \`claude update\`"
      else step 🟡 Claude "Claude Code is still missing: see https://code.claude.com/docs/en/setup"
      fi
    fi
    cv=$(claude_version)
    claude_usable || claude_ok=
  fi
  # Anthropic's installer puts claude in ~/.local/bin, which may not be on PATH yet: use it for the
  # rest of this run, and say so below if new terminals will not find it.
  if [ -n "$cv" ] && ! command -v claude >/dev/null 2>&1; then PATH="$PATH:$HOME/.local/bin"; export PATH; fi
fi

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
step 🔖 Release "$tag$( [ -z "${CLAUDEFORGE_VERSION:-}" ] && echo ' (latest)')"
version="${tag#v}"
archive="claudeforge_${version}_${os}_${arch}.tar.gz"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT INT TERM
step 📥 Downloading "$archive"
fetch "$BASE_URL/$tag/$archive" "$work/$archive" || die "download failed: $BASE_URL/$tag/$archive"
pinned="${CLAUDEFORGE_CHECKSUMS_FILE:-}"
if [ -n "$pinned" ]; then
  [ -f "$pinned" ] || die "the pinned checksums file $pinned does not exist"
  cp "$pinned" "$work/checksums.txt"
else
  fetch "$BASE_URL/$tag/checksums.txt" "$work/checksums.txt" || die "could not download checksums.txt"
fi

expected="$(awk -v name="$archive" '$2 == name || $2 == "*" name { print $1 }' "$work/checksums.txt" | head -n 1)"
[ -n "$expected" ] || die "checksums.txt has no entry for $archive"
actual="$(sha256 "$work/$archive")"
[ "$expected" = "$actual" ] || die "checksum mismatch for $archive: refusing to install"
if [ -n "$pinned" ]; then
  step 🔐 Verified "SHA-256 matches the checksum pinned in the plugin"
else
  step 🔐 Verified "SHA-256 checksum matches the release"
fi

if [ -n "$pinned" ]; then
  : # the checksums came with the plugin itself, so the release's signature adds nothing
elif command -v cosign >/dev/null 2>&1; then
  fetch "$BASE_URL/$tag/checksums.txt.sig" "$work/checksums.txt.sig" && fetch "$BASE_URL/$tag/checksums.txt.pem" "$work/checksums.txt.pem" ||
    die "cosign is installed but the release signature could not be downloaded"
  cosign verify-blob --certificate "$work/checksums.txt.pem" --signature "$work/checksums.txt.sig" \
    --certificate-identity "$IDENTITY$tag" --certificate-oidc-issuer https://token.actions.githubusercontent.com \
    "$work/checksums.txt" >/dev/null 2>&1 || die "signature verification failed: refusing to install"
  step 🔐 Signed "release signature verified with cosign"
else
  step 🟡 Signature "skipped: cosign is not installed, so only the checksum was verified"
fi

tar -xzf "$work/$archive" -C "$work" claudeforge || die "the archive has no claudeforge binary"
mkdir -p "$INSTALL_DIR"
target="$INSTALL_DIR/claudeforge"
kept=
if [ -f "$target" ]; then cp -p "$target" "$target.previous" && kept=1; fi
cp "$work/claudeforge" "$target.new" && chmod 755 "$target.new" && mv -f "$target.new" "$target"
step 📦 Installed "$("$target" --version) at $(tilde "$target")"
[ -z "$kept" ] || step ⏪ Kept "the previous version, for \`claudeforge rollback\`"

# Compare with the PATH new terminals get, not this run's copy, which may have gained ~/.local/bin.
missing_dirs= shown= finds=
case ":$USER_PATH:" in *":$INSTALL_DIR:"*) ;; *) missing_dirs="$INSTALL_DIR" shown="$(tilde "$INSTALL_DIR")" finds=claudeforge ;; esac
# claude only in ~/.local/bin, where Anthropic's installer puts it, and not on the user's PATH
if [ -x "$HOME/.local/bin/claude" ] && ! PATH="$USER_PATH" command -v claude >/dev/null 2>&1; then
  finds="${finds:+$finds and }claude"
  case ":$missing_dirs:" in
    *":$HOME/.local/bin:"*) ;;
    *) missing_dirs="${missing_dirs:+$missing_dirs:}$HOME/.local/bin" shown="${shown:+$shown and }~/.local/bin" ;;
  esac
fi
if [ -n "$missing_dirs" ]; then
  step 🔗 PATH "add $shown to PATH so new terminals find $finds:"
  note "echo 'export PATH=\"$missing_dirs:\$PATH\"' >> ~/.zshrc   (or ~/.bashrc), then open a new terminal"
fi

if [ "${CLAUDEFORGE_NO_SETUP:-}" = "1" ]; then
  step 🎉 Done "skipped connecting to Claude Code; run \`claudeforge install\` when ready"
elif [ -z "$claude_ok" ]; then
  step 🎉 Done "ClaudeForge is installed; once Claude Code is installed, run \`claudeforge install\` to connect them"
else
  [ -z "$fancy" ] || printf '\n' >&2
  # In a terminal, the guided setup asks what to add; `curl | sh` keeps stdin for the script,
  # so the setup reads the keyboard from /dev/tty. Elsewhere it installs the recommended set.
  if [ -n "$fancy" ] && [ "${CLAUDEFORGE_STYLE:-}" != fancy ] && (: </dev/tty) 2>/dev/null; then
    PATH="$INSTALL_DIR:$PATH" "$target" setup </dev/tty
  else
    PATH="$INSTALL_DIR:$PATH" "$target" install </dev/null
  fi
fi
