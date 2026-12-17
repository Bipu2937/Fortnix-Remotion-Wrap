# What already exists in the Fortnix project

Source: the owner's local `fortnix-daily` folder (its `README.md` is the operating guide). This page says what is
proven there, what is not, and where each piece would land in this product. Nothing has been copied.

## Proven

| Piece | Where it is | Lands in | Notes |
|---|---|---|---|
| Claims guardrail | `pipeline/validate.py`, `pipeline/selftest.py` | `packages/facts` | Deterministic; ties prices, numbers, plans, competitors, conditional offers to the corpus. The core differentiator. Rules are Fortnix-specific today (plan parser, deny terms) and must be made per-project. |
| Script generation | `pipeline/script_gen.py` | `packages/engine` + `providers/llm` | Calls headless `claude -p` today; a product needs the API, retries, cost metering. Falls back to a vetted bank after 3 failures. |
| Second-opinion fact check | `script_gen.llm_verify` | `packages/facts` | Independent LLM call over the same corpus. |
| Voice with word timings | `pipeline/voice_kokoro.py`, `voice-lab/` | `providers/tts` | Kokoro (Apache-2.0) gives per-word timings straight from the model. Number/domain-to-speech normalisation is reusable. |
| Vertical reel renderer | `src/` | `packages/engine` | Remotion, 1080x1920, captions from word timings, cover rule (frame 0 is a finished cover), safe-area rules for Facebook and Instagram crops. |
| Feature film renderer | `motion/` | `packages/engine` | UI-mockup motion graphics, beat-synced to the music. `motion/kit.tsx` is the shared easing and type kit. |
| Site fly-through renderer | `hero/` | `packages/engine` | CSS-3D world, spline camera, lifted layers with cast shadows, light-to-dark ripple, projected callouts, Lottie check marks. Needs hand-drawn layer boxes today (see "Not yet automatic"). |
| Config-driven site films | `site-films/` | `packages/engine` | 2026-12-15. One engine, one `site.json` per site (pages in light and optional dark, layer boxes, camera stops, callouts with quotes). Seven sites built this way in a day (one to two pages, 3,100 to 10,300 px tall, one with light/dark and a cursor click). The same json also drives a Kokoro voice: each stop is retimed to its spoken line, the music ducks under it, and a build refuses a film longer than the music bed. A `say` override lets the voice shorten or respell a card but not add numbers the card lacks (checked). The camera, lift timing, recap and end card are derived from the stops, so a new site is data, not code. `prep_site.py` repairs the capture, slices tall pages and cuts the layers; its edge snapping fixes most boxes but picks a neighbour's edge on translucent or tightly spaced cards, so a person still checks every box. Each callout quote is checked against a transcription of the screenshot (`check_site_copy.py`). The DSA film in `hero/` was left untouched. |
| Vertical voiced film | `hero/reel/` | `packages/engine` + `providers/tts` | 9:16 cut of the fly-through (2026-12-14). Every stop lasts as long as its Kokoro line needs, rounded up to music beats, so re-voicing retimes camera, lifts and captions; captions light up word by word; music ducks under the voice. The voice is built only from the checked copy (`narration.json` over `copy.json`). Camera shots per stop are still hand-set. Shares the world, spline camera and lifts with the 16:9 film (parametrised, 16:9 output verified byte-identical). |
| Publisher | `pipeline/post.py` | `packages/publishers` | Facebook Page Reels and Instagram Reels (Graph API), retries uploads, never repeats a publish call. |
| Approval and control | `pipeline/bot.py`, `actions.py`, `store.py` | `apps/web` inbox + Telegram | Post, Cancel, Delete, New reel, Site film. History writes are locked so two taps cannot double-post. |
| Job guard | `daily.py` lock, `site_film.py` | `apps/worker` | One heavy render at a time; saved-copy reuse by content fingerprint. |
| Copy checkers | `check_film_copy.py`, `check_hero_copy.py`, `check_site_copy.py` | `packages/facts` | Every on-screen string names its source (site text or screenshot text). |
| Motion guidance | `.claude/skills` (55 skills) | `packages/skills` | Third-party packs, audited before install, used as reference only. Their licences and any author-specific preferences need review before shipping inside a product. |

## Measured

- Reels: about 7 minutes each on the shared mail server (1.5 CPU, 3 GB cap). Three a day.
- Site film (30.8 s, 1080p): about 40 s on the 12-thread desktop. On the shared server (one render worker): 7.0 min at 1440x810 and 11.8 min at 1920x1080, peak about 1.2 cores and 1 GB.
- Config-driven site films (31 to 35 s, 1080p, seven sites): 40 to 50 s each on the desktop, 22 to 39 MB at full HD. The 10,300 px NT Car Wash page renders fine.
- Vertical voiced film (50.8 s, 1080x1920): 1 minute to render on the desktop. Mix peak 0.86, voice windows about -19.6 dB, each voice line lands 0 ms from where the film expects it (cross-correlated against the final file). Not rendered on the server yet; estimated about 20 minutes there.
- Remotion inside a capped container sees only the container's CPU allowance, so one worker.

## Not yet automatic (the gaps this product has to close)

1. **Layers from a screenshot.** A person still reads the screenshot, draws the rectangles and writes the stops and callouts
   (now as one `site.json` per site, with edge snapping and a copy checker to help). Automatic capture of element boxes plus a
   planner that writes the stops is the main build (`architecture.md`, 3). Reading and boxing a site took most of the time
   per film in the seven built so far; the engine itself took one pass.
2. **Voice-over and vertical cuts are prototypes, not a system.** `hero/reel/` shows the pattern (voice line durations drive
   the timeline) but the shots, callouts and cut points are written by hand for one site. The planner has to produce them.
3. **Per-format captions and safe areas.** The 9:16 film hard-codes a caption card position and the cover layout; a product
   needs these as templates per platform and aspect ratio.
4. **Channels beyond Meta.** LinkedIn needs profile-level or approved company access; YouTube, TikTok, X untested.
5. **Taking posts down.** The bot can delete server files, not a published post.
6. **Multi-tenant everything.** One site, one owner, one Meta account, one Telegram chat today.
7. **Music licensing.** One music bed is reused everywhere; its licence terms for a product need confirming.

## Rules the Fortnix owner set that should survive into the product

- Claims only from the source text. No invented prices, results or timeframes.
- No emoji in videos, titles or hashtags; at most one in a caption.
- Frame 0 is a finished cover (Instagram grids show the first frame).
- Keep content mid-centred and inside the platform safe areas.
- Nothing publishes without a tap unless autopilot is switched on.
- Humour reels are switched off in the current setup (information reels only).
