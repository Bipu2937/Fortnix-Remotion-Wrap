# Fortnix Remotion Wrap

A self-hosted motion-video studio for your own product. You upload what you have about it (website copy, a web page,
screenshots, docs, a changelog), and Claude turns that material into Remotion videos: fly-throughs, vertical reels,
feature spotlights, release videos, promo ads, how-to steps, stats highlights, customer quotes, developer demos
with real terminal sessions and code, logo stings, transparent lower thirds and audiograms, in six visual styles,
four sizes and four file types. You drive it from a Fortnix-themed web app, from the terminal, from Claude Code, or from
your automations through an API and webhooks, and it can post the finished video to Facebook, Instagram, YouTube,
TikTok or anywhere else through Zapier, Make or n8n.

Every video says only what your material says. A guardrail checks each line against your sources before anything
renders, a second Claude check runs on top when Claude is connected, and nothing renders until you approve it.

```
your material ──> planner (Claude or offline) ──> plan (JSON props) ──> guardrail (Rust) ──> storyboard + visual check ──> your approval ──> Remotion render ──> MP4 / WebM / ProRes / GIF ──> publish
```

## What is in the repo

| Part | Language | What it does |
|---|---|---|
| `server/` | Go | Web app and HTTP API, project storage, reading files and web pages, the planner (Claude or offline), the job queue that plans and renders, settings. |
| `cli/` | Rust | `fnx`, the terminal client, and the claims guardrail. The server runs `fnx guard` on every plan. |
| `renderer/` | TypeScript (React) | The Remotion templates and the render script. Remotion compositions have to be React components, so this is the one part that is not Rust or Go. |
| `server/web/static/` | HTML, CSS, JS | The Fortnix-themed web app, embedded in the Go binary. No build step. |
| `examples/rosterly/` | | Source material for a made-up product, for trying everything out. |
| `docs/` | | The plan format, and the original design notes with the decisions made so far. |

## Quick start

You need Go 1.22+, Rust (stable), Node 20+ and npm.

```sh
git clone https://github.com/Bipu2937/Fortnix-Remotion-Wrap.git
cd Fortnix-Remotion-Wrap
cp .env.example .env        # optional: add your Anthropic API key here
make setup                  # npm ci, cargo build, go build
make browser                # downloads Chrome Headless Shell for Remotion (once)
./server/fortnix-wrap       # then open http://127.0.0.1:8787
```

In the web app: type your product's name, paste your website address or some text, pick a video type and press
**Make my video**. Read the script and the claim checks, edit anything you like, then press **Approve and render**.
A step tracker on each video shows where it is (plan, check, approve, render, share) and what to do next. Add
screenshots, a logo and music on the product's page when you want more than text.

With Docker instead: `docker compose up --build`, then open http://127.0.0.1:8787.

### On an Android phone (Termux)

`bash termux/setup.sh` builds everything in Termux, `bash termux/setup.sh --render` adds rendering through Debian,
and `bash termux/start.sh` starts it. Details: [docs/termux.md](docs/termux.md).

## From the terminal

The `fnx` client talks to the running server (`FNX_SERVER`, default `http://127.0.0.1:8787`).

```sh
fnx health
P=$(fnx new "Rosterly")
fnx add $P examples/rosterly/website.md examples/rosterly/CHANGELOG.md screenshot.png logo.svg
fnx source $P --url https://example.com
V=$(fnx plan $P --kind reel --brief "timesheets")
fnx video $V            # plan, guardrail report and second check (planning takes a moment)
fnx edit $V my-plan.json
fnx approve $V
fnx render $V --wait
fnx download $V -o reel.mp4
```

No server at all: check a plan and render it straight from files.

```sh
fnx guard --plan examples/rosterly/plan.reel.json --corpus examples/rosterly/website.md
fnx render-local --plan examples/rosterly/plan.reel.json --corpus examples/rosterly/website.md --out out/reel.mp4
```

### With Claude Code

Open this folder in Claude Code and ask for a video, for example "make a release video from CHANGELOG.md".
`CLAUDE.md` and the `fortnix-motion` skill in `.claude/skills/` tell Claude Code how to write a plan, check it with
`fnx guard` and render it. Claude Code then writes the plan itself, the same way it would write any Remotion props,
and the guardrail still has the final word.

### Use it from Claude Code over MCP

`fnx mcp` is an MCP server over stdio, so Claude Code, Claude Desktop, Cursor or any MCP client can drive a
running server: list options, create a product, add sources, plan a video, edit the plan, make a storyboard, read
the visual check, fix it, add a voice-over, approve, render and (only when you ask) publish. It also has a
`check_plan` tool that runs the guardrail locally. Add it to a project's `.mcp.json`:

```json
{
  "mcpServers": {
    "fortnix-wrap": {
      "command": "fnx",
      "args": ["mcp"],
      "env": { "FNX_SERVER": "http://127.0.0.1:8787" }
    }
  }
}
```

or run `claude mcp add fortnix-wrap -- fnx mcp`. When the server needs a token, add `FNX_ADMIN_TOKEN` to `env`
with an API key from Integrations or the admin token, and keep that file out of git.

## How Claude is connected

Pick one in **Settings**:

1. **Anthropic API key.** Create a key in the Claude Console (it starts with `sk-ant-api`) and paste it in Settings,
   or set `ANTHROPIC_API_KEY` in `.env`. Usage is billed to that Console account. The key is stored in
   `data/settings.json` with owner-only file permissions and is never shown again in full.
2. **Claude Code on this machine.** If the `claude` command is installed and signed in on the server, the app runs it
   in print mode with all tools switched off and passes your material in as data. No key is stored by this app.
3. **Offline.** No AI. The planner picks sentences straight from your sources and reads changelogs directly. Good
   for trying the app and for release videos.

**Why there is no "paste your Claude OAuth token" box.** Anthropic does not allow the sign-in tokens from a Claude
Pro or Max subscription to be used by other apps, so this app never asks for one, and the settings screen refuses
anything that is not an API key. Option 2 is the supported way to use Claude Code you are already signed in to.

## The guardrail

`fnx guard` (Rust) reads the plan and your source text and fails the plan when a line:

- contains a number, price, percentage, version or web address that is not in your sources,
- quotes something that is not in your sources word for word,
- uses a risky marketing word (free trial, guarantee, best, #1, fastest, cheapest, unlimited, certified and others)
  that your sources do not use, or a word on your project's own "never say" list,
- names a competitor on your list, or contains emoji.

It promises one thing: **no claim that is not in your text.** It cannot tell whether your text is true. When Claude is
connected, a second check asks Claude to compare every line with the sources; its concerns are shown next to the
guardrail report. A blocked plan cannot be approved until the lines are fixed. Any edit is checked again.

Text you upload is treated as data, not as instructions: the planner prompt says so, the source is wrapped in
`<source>` tags, and Claude Code runs with no tools.

## Kinds of video

| Kind | Default size | Built from |
|---|---|---|
| `flythrough` | 16:9 | One screenshot scene per image, the camera tilting and gliding over each, with a callout. |
| `reel` | 9:16 | A short story in 3 to 5 big-type scenes, timed by how long each takes to read. |
| `spotlight` | 16:9 | 3 to 5 features, each a headline, a sentence and up to 4 bullets. |
| `release` | 16:9 | The newest version in your changelog: new, improved and fixed items. |
| `promo` | 9:16 | About 15 seconds: a hook, two or three punchy scenes, the call to action. |
| `howto` | 16:9 | Your own numbered steps, lit up one by one. |
| `stats` | 1:1 | Counters and bar charts, only with numbers your sources state. |
| `quote` | 1:1 | Quotes copied word for word from your sources, with the speaker. |
| `demo` | 16:9 | Terminal sessions typed out and code walkthroughs with highlighted lines, copied from your docs. |
| `logo` | 16:9 | A 3 second logo and tagline sting for intros and outros. |
| `lowerthird` | 16:9 | A name-and-title bar on a transparent background, to lay over your own footage (render as WebM or ProRes). |
| `audiogram` | 1:1 | Bars that move with your audio, for podcast clips and voice notes. |

Every kind uses one scene engine, so every option below works in every kind.

## Motion and style options

- **Sizes:** `landscape` 1920x1080 (YouTube, LinkedIn, X, website), `portrait` 1080x1920 (Reels, TikTok, Shorts,
  Stories), `square` 1080x1080, `feed` 1080x1350 (Instagram and Facebook feed). Text stays inside each platform's
  safe area.
- **Scene layouts:** headline, feature with bullets, screenshot (camera: zoom, pan, 3D tilt, orbit, parallax; in a
  browser, laptop or phone frame), stat counter, bar, line and donut charts, quote, numbered steps, Lottie animation
  (upload `.lottie` or `.lottie.json`), release change list, terminal session, code walkthrough, kinetic type,
  B-roll video behind text, audiogram, logo sting, lower third.
- **Transitions:** none, fade, slide, wipe, flip, cube, clock wipe, iris, push cut, zoom, glitch.
- **Text motion:** fade, rise word by word, typewriter, blur in, pop, letter cascade, highlighter sweep, wave,
  squash-and-stretch bounce, glitch. Right-to-left languages are laid out right to left.
- **Backgrounds:** aurora glow, gradient mesh, drifting particles, waves, moving grid, dot grid, solid, your own
  image, or transparent.
- **Finishing:** colour grade (filmic, warm, cool, mono, vivid), light leaks, film grain, vignette, a slow camera
  drift or push over every scene, and headline effects (gradient, 3D extrude, glow, outline). Exits are faster than
  entrances, as motion designers do it.
- **Sound:** music, beat-synced cuts (`beatSync`), and voice-over from your own ElevenLabs account with
  word-by-word captions.
- **File types:** MP4 (H.264, CRF 17), WebM with transparency, ProRes 4444 `.mov` with transparency, GIF.
- **Presets:** Fortnix, Minimal, Bold, Neon, Editorial, Sunset. A preset sets the five choices above; any of them
  can be changed on its own.
- **Also:** card style (glass, solid, outline, none), pace (relaxed, normal, snappy), headline font, capital
  headlines, progress bar, logo watermark, music, disclosure line.

Set a product's default look on its page, change it per video, or pass it through the API. The cover is finished at
frame 0, so the first frame works as a thumbnail. The plan format is in [docs/plan-schema.md](docs/plan-schema.md).
To preview templates while you change them: `cd renderer && npm run studio`.

## The offline engine: media in, video out, no AI

Drop in screenshots, clips, a logo and music, and pick **Let the app choose**. With no AI set, a built-in engine
(plain Go, runs on a phone) makes the whole video; with Claude set, it still makes the choices you left open and
Claude writes the copy. It:

- **Reads every picture:** size, whether it's a logo, a desktop or phone screenshot, a photo or a graphic, its
  colours, how bright and busy it is, and where the detail is.
- **Reads clip and music lengths** from MP4, MOV, M4A, WAV and MP3 headers.
- **Picks the video type** from the mix: phone screenshots make a reel, three or more desktop screenshots a
  fly-through, a few pictures a promo, music alone an audiogram, code a developer demo, a changelog a release video.
- **Picks the colours** from your logo (or your screenshots' accent colour) when the brand kit is still the default,
  and checks they read on the background.
- **Picks the style** from the pictures: editorial for photos, minimal for plain light screenshots, sunset for warm
  brand colours, neon for dark screenshots with vivid colours.
- **Builds the scenes** in file-name order, frames phone screenshots in a phone and desktop ones in a browser, aims
  the camera at the busiest part of each picture, and fits scene lengths to the music with cuts on the beat.
- **Writes captions** only from what you gave it: lines of your text matched to each picture by its file name, or
  the file name itself ("02-wage-cost-view.png" becomes "Wage cost view"). Names like "IMG_32890" give no caption.

The video page lists what it decided, and everything can be changed. The guardrail still checks the plan.
From a terminal: `./server/fortnix-wrap plan-media --dir media --name Product --out plan.json`.

## Storyboard, visual check and voice-over

Before the full render, press **Make a storyboard** on a video (or `fnx storyboard VIDEO`). It renders one frame
from the middle of the cover, each scene and the end card. With an Anthropic API key, Claude then looks at every
frame like a finishing supervisor: text outside the safe area or cut off, overlaps, low contrast, empty or broken
frames, scenes that look the same. **Fix these problems** (`fnx fix VIDEO`) plans the video again with that feedback,
keeping the same facts, and the new plan goes through both claim checks again.

**Add voice-over** (`fnx voiceover VIDEO`) speaks each scene's `voiceover` line and saves the word timings. Two voices:

- **Kokoro**, free, on your own device, no account: `make voice` (in Termux: `bash termux/setup.sh --voice`). The
  Kokoro-82M model (about 90 MB) downloads on first use, then it works offline. Twelve English voices
  (`fnx voices`); try one with `fnx speak --text "Hello" --out hello.wav`. Word timings are estimated.
- **ElevenLabs**, with your own key: many languages and exact word timings.

Settings > Voice-over picks one (Automatic uses ElevenLabs when a key is saved, otherwise Kokoro). Scenes then last as long as their narration, and `captions` shows the words as they are spoken.
Narration is only used when its words are exactly the line that passed the guardrail.

Which ideas from motion-design practice are built in, and which are not: [docs/motion-coverage.md](docs/motion-coverage.md).

## Automations on your device

The **Automations** screen (or `fnx auto`) makes videos about a product on its own, on the machine the server runs
on: every day or week at a time, every few hours, or whenever new files land in a folder (new screenshots, clips,
audio and text are added to the product first). Each one can stop at "ready to approve", or approve and render
on its own when the claim checks pass, and then post to the accounts you pick.

```sh
fnx auto add --project prj_... --weekly "mon 09:00" --kind promo --preset neon --render
fnx auto add --project prj_... --folder ~/storage/pictures/Fortnix --render
fnx auto list            # next run and last result
fnx auto run auto_...    # make one now
fnx auto pause auto_...  # resume / rm too
```

## Keys and where to get them

Nothing is needed to start: the offline engine plans videos with no key. For the rest (Anthropic, Claude Code,
Kokoro, ElevenLabs, the admin token, a public address, Meta, Google, TikTok, API keys, GitHub) the step-by-step
guide is in the app under **Settings > Where to get each key**, in [docs/keys.md](docs/keys.md), and in the
terminal: `fnx keys` lists them and `fnx keys meta` prints one. Set them from the terminal with
`fnx settings ...` and `fnx apps ...`.

## Automation, webhooks and publishing

- **API keys** (Integrations) for n8n, Zapier, Make or your own scripts.
- **One call makes a video:** `POST /api/v1/videos` with your sources, kind, size and style; optionally
  `autoApprove`, a list of accounts to post to, and a `callbackUrl`. Reference: `/openapi.yaml`.
- **Webhooks** for `video.planned`, `video.blocked`, `video.rendered`, `video.published` and more, signed with
  HMAC-SHA256 and retried.
- **GitHub releases** can start a release video automatically.
- **Publishing** to Facebook Pages, Instagram Reels, YouTube and TikTok with your own platform apps, connected by
  signing in, and to any other platform through a webhook account. Captions are checked against your sources too.

Setting up each platform, signature checking, events and recipes: [docs/publishing.md](docs/publishing.md).

From the terminal: `fnx accounts`, `fnx publish VIDEO --to acc_... --caption "..."`, and
`fnx plan PROJECT --kind promo --format portrait --preset neon`.

## Configuration

All settings live in `.env` (see `.env.example`) or in the Settings screen.

| Variable | Default | Meaning |
|---|---|---|
| `FNX_ADDR` | `127.0.0.1:8787` | Where the web app listens. |
| `FNX_ADMIN_TOKEN` | empty | Required for every API call when set. Set it whenever the address is reachable from other machines. |
| `FNX_DATA_DIR` | `data` | Projects, uploads, plans, videos and settings. |
| `FNX_BACKEND` | auto | `offline`, `anthropic` or `claude-cli`. |
| `ANTHROPIC_API_KEY` | empty | Used when no key is saved in Settings. |
| `FNX_MODEL` | `claude-opus-5-5` | Model for planning and the second check. |
| `REMOTION_BROWSER_EXECUTABLE` | empty | Use a Chrome you already have instead of Remotion's download. |
| `FNX_PUBLIC_URL` | empty | Public HTTPS address, for Instagram, TikTok and platform sign-ins. Needs `FNX_ADMIN_TOKEN`. |
| `FNX_SECRET_KEY` | generated | Encrypts saved platform tokens. If empty, a key is created in `data/secret.key`. |
| `FNX_META_GRAPH_VERSION` | `v26.0` | Graph API version for Facebook and Instagram. |
| `ELEVENLABS_API_KEY` | empty | Voice-over from your own ElevenLabs account, when no key is saved in Settings. |
| `FNX_BIN`, `FNX_RENDERER`, `NODE_BIN` | found automatically | Paths to `fnx`, the renderer folder and node. |

## Security notes

- The server listens on 127.0.0.1 by default. If you expose it, set `FNX_ADMIN_TOKEN` and put it behind HTTPS. It
  refuses to take a public address without one.
- Platform tokens, app secrets and webhook secrets are stored encrypted (AES-GCM) in `data/integrations.json`; API
  keys are stored only as hashes. Back up `data/secret.key` with `data/`, or set `FNX_SECRET_KEY`.
- Public video links are signed and expire after 48 hours. OAuth sign-ins check a one-time state value.
- Never commit `.env` or the `data/` folder; both are in `.gitignore`.
- Uploaded file names are cleaned, uploads are capped at 200 MB, and only text, image, audio and video files are kept.
- Web pages are fetched over http or https only, with a 20 second timeout and a 5 MB cap.

## Licences

- **Remotion is not free for every company.** It is free for individuals and small companies; larger companies need
  a paid Remotion company licence. Because this app renders on your machine, you are the one who needs the licence
  that fits your company. Check the current terms at https://www.remotion.dev/license before you use it commercially.
- Only use music, fonts, voices and images you are allowed to use commercially.
- Only make videos about products and sites you own or are allowed to show.

## Not built yet

- Scheduling one particular post for a later time (Automations make and post new videos on a schedule; for a
  set time per post use your automation tool's scheduler with the API).
- Direct LinkedIn, X, Threads and Pinterest posting (use a webhook account to Zapier, Make, n8n or Buffer).
- Kokoro voices in languages other than English.
- The other items in [docs/motion-coverage.md](docs/motion-coverage.md), "Not built".
- Automatic screenshots of a live site with a headless browser. Upload screenshots for now.
- More than one user or workspace on one server.

## Development

```sh
make test     # cargo test, go vet and go test, tsc
make check    # also runs the guardrail on the example plan
make sample   # renders the example reel to out/rosterly-reel.mp4
make samples  # stills from every example plan, a storyboard, three more videos, a transparent WebM and an audiogram
```

The GitHub Actions workflow in `.github/workflows/ci.yml` builds and tests all three parts, renders stills from every
example plan, a storyboard and six sample videos on every push to main, and keeps them as a build artifact.
