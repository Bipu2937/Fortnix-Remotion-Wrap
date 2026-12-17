# Vision

## One sentence

Fortnix Daily turns what a software team already has (a website, screenshots, docs, a changelog) into motion videos
that are accurate, on brand and published on a schedule, without anyone on the team learning video.

## Who it is for

- Developers and small startups who ship software but have no marketing or video person.
- Agencies and freelancers who build sites for clients and want a showcase film for each one (this is exactly how
  Fortnix uses it today).

## What they get

Four kinds of video, all of which already exist in some form in the Fortnix project:

1. **Product fly-through.** A drone passes over the product's page, lifts the real cards, photos and forms off it,
   switches light to dark, ends on a call to action. Built from screenshots. Used as a website hero video.
2. **Daily explainer reels.** Vertical, voiced, captioned, one simple story per video, several a day. Used for
   Facebook and Instagram Reels.
3. **Feature spotlight film.** UI-mockup motion graphics: glass cards, big type, camera pushes. Music only.
4. **Release video** (new). A changelog or a git tag becomes a short "what is new" video.

Around the videos:

- **Approval before anything goes public.** A person taps Post. Nothing publishes on its own unless the owner turns
  full autopilot on.
- **Publishing** to the channels the product's audience uses.
- **A brand kit** (logo, colours, fonts, music) so every video looks like the same company.

## The promise that makes it different

**Every claim in a video comes from the product's own text.** Prices, plan names, numbers and competitor mentions
are checked against the source material by code, then by a second independent AI check, before a video can render.
If it cannot be traced to the source, it does not ship. A generic AI video tool cannot offer this, and for a small
company one invented price in a public video is a real problem.

## "Everything for any sort of AI needs"

The product should not be tied to one AI vendor or one modality. Language, vision, voice, music, image and video
models are swappable providers behind stable interfaces, so a new model is an adapter, not a rewrite. The detail is
in `architecture.md` ("Provider layer").

## What it will not do (proposed, to confirm)

- Invent claims, prices, results, testimonials or timeframes.
- Post anywhere without the owner's connected account and approval setting.
- Use voices, music or models whose licence forbids commercial use.
- Pretend to be a person (no fake reviews, no impersonation of real people or companies).
- Scrape or show a third party's site without the owner's right to do so.

## How we will know it works

Not decided yet (see `open-questions.md`). Candidates: time from "paste my URL" to "first approved video",
share of videos approved without edits, videos published per customer per week.
