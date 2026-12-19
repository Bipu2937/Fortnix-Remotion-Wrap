#!/usr/bin/env bash
# Builds Fortnix Wrap inside Termux on Android.
#
#   bash termux/setup.sh            # web app, planner, claim checks, fnx, API, MCP
#   bash termux/setup.sh --render   # also installs Debian inside Termux so videos can render
#   bash termux/setup.sh --voice    # --render plus Kokoro, the free on-device voice-over
#
# Run it from anywhere; it works in the repo it lives in. Safe to run again.
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DISTRO="${FNX_DISTRO:-debian}"
RENDER=0
VOICE=0
for a in "$@"; do
  case "$a" in
    --render) RENDER=1 ;;
    --voice) RENDER=1; VOICE=1 ;;
    -h|--help) sed -n 2,8p "$0"; exit 0 ;;
    *) echo "unknown option: $a" >&2; exit 2 ;;
  esac
done

if [ -z "${TERMUX_VERSION:-}" ] && [[ "${PREFIX:-}" != *com.termux* ]]; then
  echo "This script is for Termux on Android. On a computer, follow the README instead." >&2
  exit 1
fi

say() { printf '\n== %s\n' "$*"; }

say "Updating Termux packages"
# Termux doesn't support partial upgrades: a new rust with an old openssl fails with
# "library libssl.so... not found". Upgrading everything first avoids that.
pkg upgrade -y

say "Installing build tools (git, Go, Rust)"
pkg install -y git golang rust openssl

if ! cargo --version >/dev/null 2>&1 || ! go version >/dev/null 2>&1; then
  echo "cargo or go does not start. Run 'pkg upgrade', then run this script again." >&2
  exit 1
fi

say "Building fnx, the terminal tool and claim checker (Rust; this can take a while on a phone)"
(cd "$REPO/cli" && cargo build --release)

say "Building the server (Go)"
(cd "$REPO/server" && go build -o fortnix-wrap ./cmd/fortnix-wrap)

if [ "$RENDER" = 1 ]; then
  case "$REPO" in
    "$HOME"/*) ;;
    *) echo "For rendering, keep the repo inside Termux's home folder ($HOME), not on shared storage." >&2; exit 1 ;;
  esac
  say "Installing Debian inside Termux for the renderer (about 1 to 2 GB with Chromium and fonts)"
  pkg install -y proot-distro
  # proot-distro keeps containers in different folders across versions, so ask it directly.
  if proot-distro login "$DISTRO" -- true >/dev/null 2>&1; then
    echo "Debian is already installed."
  else
    proot-distro install "$DISTRO"
  fi

  say "Installing Node, fonts and Chromium in Debian"
  # Chromium brings every library Chrome Headless Shell needs, and is the fallback browser.
  proot-distro login "$DISTRO" -- bash -c '
    set -e
    export DEBIAN_FRONTEND=noninteractive
    apt-get update
    apt-get install -y --no-install-recommends ca-certificates nodejs npm fonts-noto-core chromium
  '

  say "Installing the Remotion renderer"
  # npm inside proot trips over proot's file handling ("tarball seems to be corrupted",
  # ENOENT on rename), so install with Termux's own npm and ask for the Linux ARM builds that
  # Debian will run. esbuild's install script only checks its binary, so it is skipped here.
  pkg install -y nodejs-lts
  (cd "$REPO/renderer" && npm ci --os=linux --cpu=arm64 --ignore-scripts --no-audit --no-fund)

  ENVFILE="$REPO/termux/.local-env"
  : > "$ENVFILE"
  say "Getting Chrome Headless Shell for ARM"
  if ! proot-distro login "$DISTRO" --bind "$HOME:$HOME" -- bash -c 'cd "$1" && npx remotion browser ensure' _ "$REPO/renderer"; then
    echo "Remotion's Chrome download did not work; using Debian's Chromium instead."
    echo "export REMOTION_BROWSER_EXECUTABLE=/usr/bin/chromium" >> "$ENVFILE"
  fi
  # The server starts node directly, without Termux's shebang fix, so the launcher it runs
  # needs an absolute interpreter path.
  printf '#!%s/bin/bash\nexec bash %q "$@"\n' "$PREFIX" "$REPO/termux/node-in-debian" > "$REPO/termux/.node"
  chmod +x "$REPO/termux/.node"
  printf 'export NODE_BIN=%q\nexport FNX_DISTRO=%q\n' "$REPO/termux/.node" "$DISTRO" >> "$ENVFILE"

  if [ "$VOICE" = 1 ]; then
    say "Installing Kokoro, the on-device voice-over"
    # Same trick as the renderer: Termux's npm, asking for the Linux ARM builds Debian runs.
    (cd "$REPO/voice" && npm ci --os=linux --cpu=arm64 --ignore-scripts --no-audit --no-fund)
    echo "Kokoro downloads its model (about 90 MB) the first time it speaks."
    echo "Try it:  NODE_BIN=$REPO/termux/.node $REPO/cli/target/release/fnx speak --voice-dir $REPO/voice --text 'Hello from Fortnix' --out ~/hello.wav"
  fi
fi

say "Done"
echo "Start it with:  bash $REPO/termux/start.sh"
echo "Then open http://127.0.0.1:8787 in your phone's browser."
if [ "$RENDER" = 0 ]; then
  echo "Rendering is off. Run 'bash termux/setup.sh --render' to turn it on."
fi
if [ "$VOICE" = 0 ]; then
  echo "For free voice-overs on the phone, run 'bash termux/setup.sh --voice'."
fi
