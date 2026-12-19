#!/usr/bin/env bash
# Stops Fortnix Wrap and any render it started, even one left running from an earlier session.
set -uo pipefail
REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DATA="${FNX_DATA_DIR:-$REPO/data}"
case "$DATA" in /*) ;; *) DATA="$REPO/$DATA" ;; esac

# Finds our processes by reading /proc, so it works without pgrep. Only the server binary
# itself, and node or proot running the render script, match; a shell or editor whose
# command line merely mentions these names does not.
find_pids() {
  local d prog args
  for d in /proc/[0-9]*; do
    [ "${d#/proc/}" = "$$" ] && continue
    mapfile -d '' -t argv < "$d/cmdline" 2>/dev/null || continue
    [ "${#argv[@]}" -gt 0 ] || continue
    prog="${argv[0]##*/}"
    args=" ${argv[*]:1} "
    if [ "$prog" = "fortnix-wrap" ]; then
      echo "${d#/proc/}"
    elif case "$prog" in node|proot|proot-distro|.node|node-in-debian) true ;; *) false ;; esac &&
         case "$args" in *"scripts/render.mjs "*) true ;; *) false ;; esac; then
      echo "${d#/proc/}"
    fi
  done
}

pids="$( { cat "$DATA/fortnix-wrap.pid" 2>/dev/null; find_pids; } | sort -u | tr '\n' ' ')"
alive=""
for p in $pids; do kill -0 "$p" 2>/dev/null && alive="$alive $p"; done

if [ -z "$alive" ]; then
  echo "Fortnix Wrap is not running."
else
  echo "Stopping Fortnix Wrap..."
  kill -TERM $alive 2>/dev/null
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    left=""
    for p in $alive; do kill -0 "$p" 2>/dev/null && left="$left $p"; done
    [ -z "$left" ] && break
    sleep 0.5
  done
  if [ -n "${left:-}" ]; then kill -KILL $left 2>/dev/null; fi
  echo "Stopped."
fi
rm -f "$DATA/fortnix-wrap.pid"
if command -v termux-wake-unlock >/dev/null 2>&1; then termux-wake-unlock; fi
