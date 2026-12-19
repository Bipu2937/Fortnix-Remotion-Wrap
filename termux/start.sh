#!/usr/bin/env bash
# Starts Fortnix Wrap in Termux. Open http://127.0.0.1:8787 in your phone's browser.
# --restart stops a copy that is already running first.
set -euo pipefail
REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO"

if [ ! -x server/fortnix-wrap ] || [ ! -x cli/target/release/fnx ]; then
  echo "Run 'bash termux/setup.sh' first." >&2
  exit 1
fi

RESTART=0
for a in "$@"; do
  case "$a" in
    --restart) RESTART=1 ;;
    *) echo "unknown option: $a (use --restart)" >&2; exit 2 ;;
  esac
done

export FNX_ADDR="${FNX_ADDR:-127.0.0.1:8787}"
HOST="${FNX_ADDR%:*}"
PORT="${FNX_ADDR##*:}"
port_busy() { (exec 3<>"/dev/tcp/$HOST/$PORT") 2>/dev/null; }

next_free_port() {
  local p
  for p in $(seq $((PORT + 1)) $((PORT + 20))); do
    (exec 3<>"/dev/tcp/$HOST/$p") 2>/dev/null || { echo "$p"; return; }
  done
  return 1
}

# Already running? Say so plainly instead of failing with "address already in use".
if port_busy; then
  choice=r
  if [ "$RESTART" = 0 ]; then
    if [ -t 0 ]; then
      echo "Something is already running at http://$FNX_ADDR, most likely Fortnix Wrap from earlier."
      read -r -p "[R]estart it, use [a]nother port, or [q]uit? [R] " answer
      case "${answer:-r}" in [aA]*) choice=a ;; [qQ]*) echo "Left it running. Open http://$FNX_ADDR in your browser."; exit 0 ;; esac
    else
      choice=a
    fi
  fi
  if [ "$choice" = r ]; then
    bash "$REPO/termux/stop.sh"
    for _ in 1 2 3 4 5 6 7 8 9 10; do port_busy || break; sleep 0.5; done
    port_busy && choice=a
  fi
  if [ "$choice" = a ]; then
    if ! PORT="$(next_free_port)"; then
      echo "No free port near $FNX_ADDR. Stop the old one with 'bash termux/stop.sh'." >&2
      exit 1
    fi
    export FNX_ADDR="$HOST:$PORT"
    echo "Using port $PORT instead."
  fi
fi

export FNX_BIN="$REPO/cli/target/release/fnx"
export FNX_RENDERER="$REPO/renderer"
# Phones have little memory: render one frame at a time with small caches unless you say otherwise.
export FNX_RENDER_CONCURRENCY="${FNX_RENDER_CONCURRENCY:-1}"
export FNX_LOW_MEMORY="${FNX_LOW_MEMORY:-1}"
if [ -f termux/.local-env ]; then
  # Written by setup.sh --render: NODE_BIN and, if needed, the browser.
  . termux/.local-env
else
  echo "Rendering is off on this phone. 'bash termux/setup.sh --render' turns it on."
fi

# Keeps Android from pausing Termux while a video renders with the screen off. The wake lock
# also keeps Termux alive in the background, so it is released as soon as the server stops.
if command -v termux-wake-lock >/dev/null 2>&1; then
  termux-wake-lock
  trap 'termux-wake-unlock' EXIT
fi

echo "Fortnix Wrap: open http://$FNX_ADDR in your phone's browser."
echo "Ctrl+C stops it. From another Termux session: bash termux/stop.sh"
# In the foreground, so Ctrl+C and closing the session reach the server; it then stops any
# render it started (renders run in their own process group, killed as one).
./server/fortnix-wrap
