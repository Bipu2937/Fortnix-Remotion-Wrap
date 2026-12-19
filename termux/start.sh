#!/usr/bin/env bash
# Starts Fortnix Wrap in Termux. Open http://127.0.0.1:8787 in your phone's browser.
set -euo pipefail
REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO"

if [ ! -x server/fortnix-wrap ] || [ ! -x cli/target/release/fnx ]; then
  echo "Run 'bash termux/setup.sh' first." >&2
  exit 1
fi

export FNX_BIN="$REPO/cli/target/release/fnx"
export FNX_RENDERER="$REPO/renderer"
export FNX_ADDR="${FNX_ADDR:-127.0.0.1:8787}"
# Phones have little memory: render two frames at a time unless you say otherwise.
export FNX_RENDER_CONCURRENCY="${FNX_RENDER_CONCURRENCY:-2}"
if [ -f termux/.local-env ]; then
  # Written by setup.sh --render: NODE_BIN and, if needed, the browser.
  . termux/.local-env
else
  echo "Rendering is off on this phone. 'bash termux/setup.sh --render' turns it on."
fi

# Keeps Android from pausing Termux while a video renders with the screen off.
if command -v termux-wake-lock >/dev/null 2>&1; then termux-wake-lock; fi

echo "Fortnix Wrap: open http://$FNX_ADDR in your phone's browser. Ctrl+C stops it."
exec ./server/fortnix-wrap
