# Example: Rosterly

Rosterly is a made-up product. These files show the kind of material Fortnix Remotion Wrap works from:

- `website.md`: the product's website copy (the source of truth for every claim)
- `CHANGELOG.md`: a changelog, used by release videos
- `plan.reel.json`: a hand-written plan that passes the guardrail

Try it without the server:

    fnx guard --plan examples/rosterly/plan.reel.json --corpus examples/rosterly/website.md
    fnx render-local --plan examples/rosterly/plan.reel.json --corpus examples/rosterly/website.md -o out/rosterly-reel.mp4

Screenshots are optional. Without them the templates draw a neutral app window.
