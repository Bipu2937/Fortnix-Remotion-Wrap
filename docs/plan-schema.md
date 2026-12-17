# Plan format

A plan is the JSON props object every Remotion template takes. The Go planner, Claude Code and anyone editing by
hand all write this shape. The source of truth is `renderer/src/types.ts`.

A plan file for `fnx guard` and `fnx render-local` can be the bare props, or `{ "kind": "...", "props": { ... } }`.
`fnx edit` and the API's `PUT /api/videos/{id}/plan` take `{ "props": { ... } }`.

```jsonc
{
  "kind": "reel",                       // flythrough | reel | spotlight | release (file wrapper only)
  "props": {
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
        "headline": "Build the roster",  // required, keep under about 6 words
        "body": "One sentence from the source.",
        "bullets": ["Up to 4", "short items"],
        "image": "asset:roster.png",     // optional screenshot (fly-through uses one per scene)
        "caption": "Roster builder"      // optional callout on the image
      }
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

- Every number, price, percentage, version, web address and quote appears in the source text.
- No risky marketing words the source does not use, nothing on the project's "never say" list, no competitor names.
- No emoji.
- A title, at least one scene with a headline, and for release videos a version and at least one item.
- Images are `asset:NAME` files that exist in the assets folder, or https URLs you are allowed to use.

Lengths the templates are designed for: title up to about 8 words, headline up to about 6, body one sentence,
bullets up to 4 of a few words each, 3 to 5 scenes for reels and spotlights, one scene per screenshot for
fly-throughs.
