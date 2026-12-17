# Architecture (draft v0)

Everything below is a proposal to debate. Sections marked **proven** describe something that already runs in the
Fortnix project; sections marked **proposed** are new.

## 1. The pipeline (proven, in one tenant)

    Source material -> Facts -> Plan -> Guardrail -> Voice -> Render -> Review -> Publish
       (ingest)      (corpus)  (LLM)   (code + LLM)  (TTS)   (video)   (human)   (APIs)

| Stage | What happens | Fortnix implementation today |
|---|---|---|
| Ingest | Read the product's site, docs, changelog, screenshots | `refresh_facts.py` re-reads the site each run |
| Facts | One plain-text corpus is the only source of truth | `facts/corpus.txt` |
| Plan | An LLM writes a script or storyboard from the corpus only | `script_gen.py` (headless Claude), 45-75 words, one story |
| Guardrail | Code ties every number, price, plan and competitor to the corpus, then a second LLM re-checks | `validate.py` (460 lines), `llm_verify` |
| Voice | Text to speech with exact word timings for captions | `voice_kokoro.py` (Kokoro), Edge TTS as fallback |
| Render | Remotion composes the video | `src/` (reels), `motion/` (film), `hero/` (fly-through) |
| Review | Owner approves, cancels or deletes | Telegram bot, `bot.py`, `actions.py` |
| Publish | Facebook Page + Instagram via the Meta Graph API | `post.py` |

Design rule carried over: **a stage can fail closed.** If the guardrail fails three times the run falls back to a
vetted script bank; if nothing is safe, nothing posts.

## 2. Provider layer (proposed)

The "any sort of AI" requirement is met by capability interfaces with swappable adapters, not by hard-coding vendors.

| Capability | Used for | Candidates (to evaluate, not decided) |
|---|---|---|
| `llm.generate` | scripts, storyboards, fact checks, caption writing | Claude API, others behind the same interface |
| `vision.analyse` | find the cards, buttons, images and sections in a screenshot (replaces hand-drawn layer boxes) | a vision-capable LLM, or DOM capture (see 3) |
| `tts.speak` | narration plus word timings | Kokoro (self-hosted), Edge, paid APIs |
| `stt.transcribe` | captions from user-supplied audio | Whisper family |
| `image.generate` | backgrounds, illustrations | image models |
| `music.select` | licensed background music | a curated, licensed library first |
| `video.generate` | optional AI-generated shots | later, behind a flag |
| `embed.search` | find the right source passage for a claim | embeddings |

Each adapter declares: cost model, commercial-use licence, data-retention terms, region, latency. The planner can
then be told "commercial use only" or "nothing leaves our servers", and the router honours it. The Fortnix project
already needed this: free tiers that forbid commercial use were ruled out for business posts.

Two key modes to decide between: customers bring their own keys, or the platform resells usage with credits.

## 3. Capture: the biggest single upgrade (proposed)

Today the fly-through film needs a person to draw rectangles around each card and photo on a full-page screenshot
(`hero/layers.json`). A headless browser (Playwright) can open the live page, capture it in light and dark, and
read the **exact boxes of every element** from the page itself. That makes layers automatic, makes the film
repeatable for any site, and is the step that turns a one-off craft into a product. Fallback for sites that block
bots, or customers who only have screenshots: the `vision.analyse` capability.

Note: in the Fortnix project, Remotion's own headless Chrome could not load the live site (it hung), which is
another reason to capture with a separate browser step.

## 4. Rendering (proven small, proposed at scale)

- Engine: Remotion (React). Compositions are code; a "template" is a composition plus a props schema.
- Proven numbers: a 30 s 1080p fly-through renders in about 40 s on a 12-thread desktop. On the shared Fortnix mail
  server, capped to 1.5 CPU cores, Remotion uses a single worker and the same film takes much longer (see
  `from-fortnix-daily.md`). A product needs a real worker fleet and a job queue.
- Proposed: render jobs are queued, run in isolated containers with CPU and memory limits, retried once, and
  always write a content fingerprint, so an identical request is answered from the saved copy. The Fortnix bot
  already does this for site films.
- Licence: Remotion has its own commercial terms. Check them before selling a service that renders for customers.
  This is a blocker-level question (see `open-questions.md`).

## 5. Tenancy and data (proposed)

    Workspace (a company)
      Project (one product; has a source URL, a corpus, a brand kit)
        Source snapshot   (versioned text + screenshots + captures)
        Video             (kind, script, guardrail report, render, status)
        Schedule          (how often, which kinds, which channels)
        Connected account (Facebook Page, Instagram, ...; tokens encrypted)
        Approval setting  (every video | autopilot)

- Corpus and guardrail report are stored with every video, so "why did it say that?" is always answerable.
- Platform tokens are encrypted at rest and never shown to the model.
- One workspace can never read another's sources, renders or tokens.

## 6. Publishing (proven for Meta, proposed for the rest)

- Proven: Facebook Page Reels and Instagram Reels through the official Graph API, with retries and a rule that a
  publish call is never repeated. Instagram's upload server fails intermittently; the retry logic exists for that.
- Proposed: a `Publisher` interface per channel. Candidates: LinkedIn, YouTube, TikTok, X. Each has its own
  approval and review requirements (for example LinkedIn company pages need API approval). Choose by where the
  target customers' audience is.
- Approval inbox: Telegram today; a web inbox plus email/Telegram notifications here.

## 7. Safety (proposed, partly proven)

- Source text is untrusted. A product's own website can contain instructions aimed at the AI. Treat all ingested
  text as data, never as instructions to the planner.
- Third-party "skills" and prompt packs are reference material, audited before use. The Fortnix project audited 20
  such repos for network and credential access before installing any.
- Claims guardrail: prices, numbers, plan names, competitors, "free trial" style offers must all be traceable.
  Terms the source does not state (for example a free trial that appears only in a site footer) are deny-listed.
- Disclosure: videos made by AI, voiced by synthetic voices, should say so where a platform requires it.

## 8. Proposed repository layout (not created yet)

    apps/
      web/          customer dashboard (projects, approvals, schedule)
      worker/       job runner: ingest, plan, render, publish
    packages/
      engine/       Remotion compositions and the props schemas (reels, fly-through, feature film)
      facts/        corpus building and the claims guardrail (port of validate.py)
      providers/    capability interfaces and adapters (llm, vision, tts, ...)
      publishers/   one adapter per channel
      brand/        brand kit loading and validation
      skills/       curated motion-design guidance used by the planner

Language split is an open question: the Fortnix pipeline is Python (guardrail, voice, bot) with a Node/Remotion
renderer. A single-language TypeScript product is simpler to hire for; keeping Python for the guardrail and voice
is cheaper to ship. See `open-questions.md`.
