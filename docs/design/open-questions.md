# Open questions

Decide these in order. Each has a recommendation to argue with, not a decision. Record decisions at the bottom
once made.

## A. Business shape

1. **Who pays and for what?** Candidates: per video, per month with a video allowance, or per project.
   Recommendation: monthly plan with a video allowance per project, plus a free sample film so a visitor sees their
   own site animated before paying (the strongest demo this product can have).
2. **First customer.** Recommendation: agencies and freelancers who build sites for clients (Fortnix is one).
   They have many products, repeat need, and an obvious use for a showcase film. Individual developers come second.
3. **Bring your own AI keys, or credits?** BYO is cheap to run and hard to onboard. Credits are easy for customers
   and need metering and margin. Recommendation: credits by default, BYO for advanced users later.

## B. Hard blockers to check first

4. **Remotion commercial licence.** Confirm what applies when a service renders videos for customers, and what it
   costs at the intended scale. If it is a poor fit, the alternatives are a different renderer, or a render engine
   built on the same ideas (HTML/CSS scenes captured with a browser and encoded with ffmpeg).
5. **Platform rules for auto-posting.** Meta app review for posting on behalf of other businesses, LinkedIn
   Community Management API approval, TikTok and YouTube audit requirements. Some of these take weeks.
6. **Music and voice licensing.** A licensed music library, and a written check that each TTS model allows
   commercial use and redistribution of its output.
7. **Rights to show a site.** A customer should confirm they own, or are allowed to showcase, the site they submit.

## C. Product

8. **Templates or generated layouts?** Recommendation: a small number of excellent templates (fly-through,
   reel, feature film, release video) filled by the planner, not free-form generation. Quality is the product.
9. **How automatic is capture?** Playwright element boxes (best, needs a reachable URL) versus screenshot-only with a
   vision model (works offline, less exact). Recommendation: build the Playwright path first.
10. **Where does a human edit?** Recommendation: copy and timing editable in a simple form, layout not editable.
11. **Which channels first?** Recommendation: whatever the first ten target customers actually use; Meta is done.

## D. Technical

12. **One language or two?** Python (guardrail, Kokoro, bot) plus TypeScript (renderer, dashboard) works today.
    A single TypeScript codebase is simpler to staff. Recommendation: keep both at first, behind a clean job
    interface, and move only what hurts.
13. **Where do renders run?** The shared mail server is not a render farm. Options: a dedicated VM pool,
    serverless render (Remotion Lambda or similar), or per-job containers on a cloud with GPU/CPU burst.
    Recommendation: start with one dedicated render VM and a queue; measure before buying more.
14. **Database and queue.** Recommendation: Postgres for everything including the queue at first; add a broker only
    when volume demands it.
15. **Auth and tenancy.** Recommendation: a managed auth provider, workspace-scoped rows everywhere, tokens encrypted
    with a key held outside the database.
16. **Observability.** Per video: the corpus version, prompts, guardrail report, render log, cost. Needed for support
    and for trust.

## E. Trust and safety

17. **What does the guardrail promise, exactly?** "No claim that is not in your text" is checkable. "No false claim"
    is not. Say only the first.
18. **Disclosure.** When must a video say it is AI-made or synthetically voiced? Check each channel's policy.
19. **Abuse.** Impersonation, fake reviews, misleading ads. Define what the product refuses and how it detects it.

## Decisions made

| Date | Decision |
|---|---|
| 2026-12-13 | The product is named Fortnix Daily. |
| 2026-12-13 | It is a web app for small startups and developers to publish motion videos about their software, built from the Fortnix pipeline. |
| 2026-12-13 | This repo starts in design phase with no application code until the questions above are answered. |
| 2026-12-17 | The owner asked to start building. The first build is a self-hosted app (Fortnix Remotion Wrap) that one business runs for its own product, not the hosted multi-customer service. This sidesteps billing, tenancy and platform review for now (questions 1, 3, 5, 15). |
| 2026-12-17 | Languages: Go for the server and job queue, Rust for the claims guardrail and the `fnx` terminal client, TypeScript only for the Remotion templates, because Remotion compositions must be React (question 12). |
| 2026-12-17 | Templates, not free-form layouts: four kinds (fly-through, reel, feature spotlight, release video) filled from a JSON plan. Copy and timing are editable in a form; layout is not (questions 8 and 10). |
| 2026-12-17 | Claude access is bring-your-own: an Anthropic API key, or the Claude Code CLI already signed in on the server. Claude.ai subscription sign-in tokens are refused, because Anthropic does not allow third-party apps to use them. An offline planner works with no AI at all. |
| 2026-12-17 | The guardrail promises only "no claim that is not in your text" (question 17). It runs in code on every plan, and a second Claude check runs when a Claude backend is set. |
| 2026-12-17 | Nothing renders without the owner's approval unless they switch autopilot on. Publishing to social channels is not built yet. |
| 2026-12-17 | Storage is JSON files on disk with an in-process queue, one machine. Postgres and a broker wait until there is more than one user (questions 13 and 14). |
| 2026-12-17 | Rendering runs on the owner's machine, so each owner needs the Remotion licence that fits their company size (question 4). |
| 2026-12-18 | Every video kind uses one scene engine, so styles (presets, transitions, text motion, backgrounds) and sizes (16:9, 9:16, 1:1, 4:5) apply to all kinds. Four kinds added: promo, how-to, stats, quote. |
| 2026-12-18 | Automation: API keys, a one-call `/api/v1/videos` endpoint, signed webhooks with retries, and a GitHub release trigger, so the app fits n8n, Zapier and Make (question 16). |
| 2026-12-18 | Publishing uses each owner's own platform apps and sign-ins: Facebook Pages, Instagram Reels, YouTube and TikTok directly, everything else through a webhook to an automation tool. Posts wait for the owner unless they turn on auto-publish (question 5). |
| 2026-12-18 | Social captions go through the same guardrail as the video. Tokens are encrypted at rest; a public address requires the admin token. |
| 2026-12-19 | Craft rules from motion-design practice are built into the templates, not left to the planner: eased entrances on 2 or 3 properties, staggered reveals, faster exits, a finishing stack (grade, light leaks, grain, vignette), a slow camera drift, safe areas. Four kinds added: developer demo, logo sting, lower third, audiogram. |
| 2026-12-19 | Render, look, fix: a storyboard of one frame per part is rendered before the full video, Claude reviews the frames with vision, and a fix re-plans with that feedback through both claim checks again. |
| 2026-12-19 | Voice-over is bring-your-own ElevenLabs. Narration is only used when its words match the scene's checked line exactly, so audio cannot say more than the guardrail allowed. |
| 2026-12-19 | Output types: MP4 (H.264 CRF 17), WebM and ProRes 4444 with transparency, GIF. Only MP4 is published. |
| 2026-12-19 | `fnx mcp` exposes the server to Claude Code, Claude Desktop and Cursor over MCP. Publishing through it is still only on the user's request. |
| 2026-12-19 | Not built: bridges to desktop apps (After Effects, Blender, DaVinci Resolve), paid avatar and lip-sync services, other engines (Manim, Motion Canvas, Theatre.js, Rive), 3D and maps. See docs/motion-coverage.md. |
