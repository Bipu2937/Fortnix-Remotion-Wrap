# Running Fortnix Wrap in Termux (Android)

Termux runs the whole app on an Android phone: the web app, the planner, the claim checks, `fnx`, the API
and the MCP server. Rendering videos needs a normal Linux, so `--render` installs Debian inside Termux
(with proot-distro) and runs only the renderer there.

## Set up

Install Termux (the F-Droid or GitHub release), then:

```sh
pkg install -y git
git clone https://github.com/Bipu2937/Fortnix-Remotion-Wrap
cd Fortnix-Remotion-Wrap
bash termux/setup.sh            # without rendering
bash termux/setup.sh --render   # with rendering (about 1 to 2 GB more)
bash termux/setup.sh --voice    # rendering plus Kokoro, the free voice-over (about 300 MB more)
```

Keep the repo in Termux's home folder, not on shared storage, so Debian can see it.

The script runs `pkg upgrade` first, because Termux doesn't support partial upgrades. If you see
`CANNOT LINK EXECUTABLE "cargo": library "libssl.so..." not found`, run `pkg upgrade -y` and start the script again.
A warning that a `--bind` "overlaps with an existing one" is harmless.

## Start it

```sh
bash termux/start.sh
```

Open http://127.0.0.1:8787 in the phone's browser.

## Stop it

- **Ctrl+C** in the session that runs it (Termux's extra keys: CTRL, then C). Closing that session works too.
- **From any other session:** `bash termux/stop.sh`. It finds the server and any render it started, including
  ones left over from an earlier session, stops them, and releases the wake lock.
- **Already running:** `bash termux/start.sh` notices and offers to restart it, or to run on the next free port.
  `bash termux/start.sh --restart` restarts without asking. Or pick a port yourself: `FNX_ADDR=127.0.0.1:8788 bash termux/start.sh`.

Swiping Termux away from recent apps doesn't stop it while it holds a wake lock, because Android keeps Termux
running in the background. Use one of the ways above, or Exit in Termux's notification. With no Anthropic key the planner runs offline; add a key in
Settings for Claude. `termux-wake-lock` is turned on so Android doesn't pause a render when the screen is off,
and released when the server stops.

The terminal tool works the same as on a computer:

```sh
./cli/target/release/fnx guard --plan examples/rosterly/plan.demo.json \
  --corpus examples/rosterly/website.md examples/rosterly/docs.md
```

## Update to the latest version

The web app is built into the server, so pull and rebuild the server, then restart:

```sh
cd ~/Fortnix-Remotion-Wrap
git pull
(cd server && go build -o fortnix-wrap ./cmd/fortnix-wrap)
bash termux/start.sh --restart
```

If `cli/` changed too, also run `(cd cli && cargo build --release)`. Running `bash termux/setup.sh` again does all of it, more slowly.

## How rendering works here

`setup.sh --render` installs Node, fonts and Chromium in Debian, installs the renderer's packages with Termux's own npm
(asking for the Linux ARM builds, because npm inside proot fails on its file handling) and downloads
Remotion's Chrome Headless Shell for ARM (falling back to Debian's Chromium). It then points `NODE_BIN` at
`termux/node-in-debian`, which runs `node` inside Debian in the same folder. The server and `fnx render-local` both
use `NODE_BIN`. Renders use two frames at a time (`FNX_RENDER_CONCURRENCY`); raise it on a phone with more memory.

Expect a phone to render much more slowly than a computer, and to get warm.

## What is tested

GitHub's build checks the scripts' syntax, builds the server for Android (arm64), and renders a video through the
`node-in-debian` wrapper with proot stood in. It does not run on a real phone, so the first run on yours is the real
test. If a step fails, the message from `setup.sh` says which one.
