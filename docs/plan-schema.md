# Plan format

A plan is the JSON props object every Remotion template takes. The Go planner, Claude Code and anyone editing by
hand all write this shape. The source of truth is `renderer/src/types.ts`.

A plan file for `fnx guard` and `fnx render-local` can be the bare props, or `{ "kind": "...", "props": { ... } }`.
`fnx guard` also checks a single caption: `{ "caption": "text of a social post" }`.
`fnx edit` and the API's `PUT /api/videos/{id}/plan` take `{ "props": { ... } }`.

```jsonc
{
  "kind": "reel",                       // flythrough reel spotlight release promo howto stats quote (or "auto"
                                        // when creating a video: the offline engine picks from the media)
                                        // demo logo lowerthird audiogram
  "props": {
    "format": "portrait",               // landscape | portrait | square | feed (optional; the kind sets a default)
    "style": {                          // all optional; a preset fills the rest
      "preset": "fortnix",              // fortnix | minimal | bold | neon | editorial | sunset
      "transition": "slide",            // none fade slide wipe flip cube clock iris push zoom glitch
      "text": "rise",                   // fade rise typewriter blur pop cascade highlight wave bounce glitch
      "background": "aurora",           // aurora mesh particles waves grid dots solid image transparent
      "backgroundImage": "asset:bg.jpg",
      "card": "glass",                  // glass solid outline none
      "pace": "normal",                 // relaxed normal snappy
      "headingFont": "Georgia, serif",
      "uppercase": false, "progressBar": true, "watermark": true,
      // Finishing layers, drawn over the content in this order: grade, light leaks, grain, vignette.
      "grade": "filmic",                // none filmic warm cool mono vivid
      "lightLeaks": false,
      "grain": 0.06,                    // 0 to 1
      "vignette": 0.35,                 // 0 to 1
      "camera": "drift",                // static drift push: slow move over every scene for a one-take feel
      "titleEffect": "gradient",        // none gradient extrude glow outline
      "captions": true,                 // word-by-word captions of the voice-over
      "beatSync": true                  // cut scenes on the beat of props.audio.music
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
                                         // terminal code kinetic video audiogram logo lowerthird
        "headline": "Build the roster",  // required, keep under about 6 words
        "body": "One sentence from the source.",
        "bullets": ["Up to 4", "short items"],   // steps: up to 6, in order
        "image": "asset:roster.png",     // screenshot layout
        "caption": "Roster builder",     // callout on the image
        "camera": "tilt",                // zoom pan tilt orbit parallax none
        "device": "laptop",              // browser laptop phone none: a frame around the image
        "focus": { "x": 0.7, "y": 0.6 }, // where the detail is (0..1); the camera moves toward it
        "voiceover": "One sentence the narrator says, from the source.",
        "seconds": 4                     // optional fixed length
      },
      { "layout": "stat", "headline": "What cafes say", "stat": { "value": "3 hours", "label": "less on rosters each week" } },
      { "layout": "chart", "headline": "Results", "chart": { "type": "bar", "items": [{ "label": "Approved same day", "value": "98%" }] } },
                                         // chart.type: bar line donut
      { "layout": "terminal", "headline": "Install", "terminal": { "title": "zsh", "lines": [{ "cmd": "npm i -g your-cli", "out": "added 1 package" }] } },
      { "layout": "code", "headline": "Call the API", "code": { "language": "ts", "filename": "app.ts", "code": "...", "highlight": [3] } },
      { "layout": "kinetic", "headline": "Short phrase", "bullets": ["Up to 6", "short phrases", "slammed in"] },
      { "layout": "video", "headline": "Over B-roll", "video": "asset:clip.mp4" },
      { "layout": "audiogram", "headline": "Episode title", "body": "Guest name" },
      { "layout": "logo", "headline": "Brand name", "body": "Tagline" },
      { "layout": "lowerthird", "headline": "Mia", "body": "cafe owner" },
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

The server adds `scenes[].narration` (`{ audio, words: [{ w, start, end }], duration }`) after a voice-over is
generated, and only when its words are exactly the scene's checked `voiceover` line. At render time the render
script adds `beats`, `musicSeconds` and `storyboard`; don't write those by hand.

Files: `asset:NAME` is a file in the product's assets folder. `.lottie` uploads are unpacked to `NAME.lottie.json`.
Every video is rendered as `output`: `mp4` (H.264, CRF 17), `webm` (VP9 with alpha), `prores` (ProRes 4444 with
alpha, `.mov`) or `gif`. Use `webm` or `prores` with `background: "transparent"` for overlays such as lower thirds.

Rules every plan has to meet (the guardrail enforces the first four):

- Every number, price, percentage, version, web address and quote appears in the source text. That includes stat
  values, chart values and the full text of a quote scene, which must appear word for word.
- No risky marketing words the source does not use, nothing on the project's "never say" list, no competitor names.
- No emoji.
- Terminal commands and code are copied exactly from the sources; the guardrail checks them like any other text.
- A title, at least one scene with a headline, and for release videos a version and at least one item.
- Images are `asset:NAME` files that exist in the assets folder, or https URLs you are allowed to use.

Lengths the templates are designed for: title up to about 8 words, headline up to about 6, body one sentence,
bullets up to 4 of a few words each, 3 to 5 scenes for reels and spotlights, one scene per screenshot for
fly-throughs.
