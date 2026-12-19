# Plan format

A plan is the JSON props object every Remotion template takes. The Go planner, Claude Code and anyone editing by
hand all write this shape. The source of truth is `renderer/src/types.ts`.

A plan file for `fnx guard` and `fnx render-local` can be the bare props, or `{ "kind": "...", "props": { ... } }`.
`fnx guard` also checks a single caption: `{ "caption": "text of a social post" }`.
`fnx edit` and the API's `PUT /api/videos/{id}/plan` take `{ "props": { ... } }`.

```jsonc
{
  "kind": "reel",                       // flythrough reel spotlight release promo howto stats quote
  "props": {
    "format": "portrait",               // landscape | portrait | square | feed (optional; the kind sets a default)
    "style": {                          // all optional; a preset fills the rest
      "preset": "fortnix",              // fortnix | minimal | bold | neon | editorial | sunset
      "transition": "slide",            // none fade slide wipe flip cube clock iris push zoom
      "text": "rise",                   // fade rise typewriter blur pop cascade highlight
      "background": "aurora",           // aurora particles waves grid solid image
      "backgroundImage": "asset:bg.jpg",
      "card": "glass",                  // glass solid outline none
      "pace": "normal",                 // relaxed normal snappy
      "headingFont": "Georgia, serif",
      "uppercase": false, "progressBar": true, "watermark": true
    },
    "brand": {
      "name": "Rosterly",
      "tagline": "",                    // optional
      "primary": "#14E0C8",             // #RRGGBB
      "accent": "#8B5CF6",
      "background": "#0A0F24",
      "text": "#F5F7FF",
      "logo": "asset:logo.svg"          // optional; empty draws the built-in mark
    },
    "title": "Rostering for cafes and small shops",
    "subtitle": "Rosters, clock-ons and timesheets in one place",
    "scenes": [
      {
        "layout": "feature",             // auto headline feature screenshot stat chart quote steps lottie changes
        "headline": "Build the roster",  // required, keep under about 6 words
        "body": "One sentence from the source.",
        "bullets": ["Up to 4", "short items"],   // steps: up to 6, in order
        "image": "asset:roster.png",     // screenshot layout
        "caption": "Roster builder",     // callout on the image
        "camera": "tilt",                // zoom pan tilt orbit none
        "seconds": 4                     // optional fixed length
      },
      { "layout": "stat", "headline": "What cafes say", "stat": { "value": "3 hours", "label": "less on rosters each week" } },
      { "layout": "chart", "headline": "Results", "chart": { "items": [{ "label": "Approved same day", "value": "98%" }] } },
      { "layout": "quote", "headline": "In their words", "quote": { "text": "Copied word for word", "author": "Mia, cafe owner" } },
      { "layout": "lottie", "headline": "Smooth", "lottie": "asset:wave.lottie.json" }
    ],
    "cta": { "text": "Visit rosterly.example.com", "url": "rosterly.example.com" },
    "release": {                         // release videos only
      "version": "v1.4",
      "date": "December 2026",
      "items": [{ "type": "new", "text": "Shift swap requests between staff" }]   // new | improved | fixed
    },
    "audio": { "music": "asset:track.mp3", "voice": "asset:voice.mp3", "musicVolume": 0.6 },
    "sceneSeconds": 4,                   // fly-through and spotlight
    "disclosure": "Made with AI from our product docs"
  }
}
```

Rules every plan has to meet (the guardrail enforces the first four):

- Every number, price, percentage, version, web address and quote appears in the source text. That includes stat
  values, chart values and the full text of a quote scene, which must appear word for word.
- No risky marketing words the source does not use, nothing on the project's "never say" list, no competitor names.
- No emoji.
- A title, at least one scene with a headline, and for release videos a version and at least one item.
- Images are `asset:NAME` files that exist in the assets folder, or https URLs you are allowed to use.

Lengths the templates are designed for: title up to about 8 words, headline up to about 6, body one sentence,
bullets up to 4 of a few words each, 3 to 5 scenes for reels and spotlights, one scene per screenshot for
fly-throughs.
