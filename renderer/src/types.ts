// The props every template accepts. The Go server, the Rust CLI and Claude Code
// all write this shape (see ../../docs/plan-schema.md). Keep it in sync with
// server/internal/planner/planner.go (schemaFor).

export type Brand = {
  name: string;
  tagline?: string;
  /** Main brand colour, used for gradients and highlights. */
  primary: string;
  /** Second brand colour, the other end of the gradient. */
  accent: string;
  /** Page background. */
  background: string;
  /** Main text colour. */
  text: string;
  /** Logo image: "asset:logo.png", an https URL, or empty for the built-in mark. */
  logo?: string;
  fontFamily?: string;
};

export type Scene = {
  headline: string;
  body?: string;
  bullets?: string[];
  /** Screenshot or image: "asset:file.png" or an https URL. */
  image?: string;
  /** Short label shown on the image (fly-through callout). */
  caption?: string;
};

export type ReleaseItem = {
  type: "new" | "improved" | "fixed";
  text: string;
};

export type VideoProps = {
  brand: Brand;
  title: string;
  subtitle?: string;
  scenes: Scene[];
  cta?: { text: string; url?: string };
  release?: { version: string; date?: string; items: ReleaseItem[] };
  audio?: { music?: string; voice?: string; musicVolume?: number };
  /** Seconds per scene (fly-through and spotlight). */
  sceneSeconds?: number;
  /** Optional line such as "Made with AI" shown small on the end card. */
  disclosure?: string;
  /** Set by the render script: where "asset:" files are served from. */
  assetBase?: string;
};

export const FPS = 30;
