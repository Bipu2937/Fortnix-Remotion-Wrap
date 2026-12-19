// The props every template accepts. The Go server, the Rust CLI and Claude Code
// all write this shape (see ../../docs/plan-schema.md). Keep it in sync with
// server/internal/planner/planner.go (schemaFor) and cli/src/guard.rs.

export const KINDS = ["flythrough", "reel", "spotlight", "release", "promo", "howto", "stats", "quote"] as const;
export type Kind = (typeof KINDS)[number];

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

/** Output size. landscape 1920x1080, portrait 1080x1920, square 1080x1080, feed 1080x1350. */
export type Format = "landscape" | "portrait" | "square" | "feed";

export type Layout =
  | "auto"
  | "headline"
  | "feature"
  | "screenshot"
  | "stat"
  | "chart"
  | "quote"
  | "steps"
  | "lottie"
  | "changes";

export type Camera = "none" | "zoom" | "pan" | "tilt" | "orbit";

export type Scene = {
  layout?: Layout;
  headline: string;
  body?: string;
  bullets?: string[];
  /** Screenshot or image: "asset:file.png" or an https URL. */
  image?: string;
  /** Short label shown on the image (fly-through callout). */
  caption?: string;
  /** How the camera moves over the image. */
  camera?: Camera;
  /** A number that counts up, e.g. { value: "12 hours", label: "saved each week" }. Must come from the sources. */
  stat?: { value: string; label?: string };
  /** Bars that grow. Values are strings so the guardrail can check them, e.g. "40%". */
  chart?: { items: { label: string; value: string }[] };
  /** A quote copied word for word from the sources. */
  quote?: { text: string; author?: string };
  /** A Lottie animation file: "asset:anim.lottie.json" or an https URL. */
  lottie?: string;
  /** Override the scene length in seconds. */
  seconds?: number;
};

export type ReleaseItem = {
  type: "new" | "improved" | "fixed";
  text: string;
};

export type Transition = "none" | "fade" | "slide" | "wipe" | "flip" | "cube" | "clock" | "iris" | "push" | "zoom";
export type TextMotion = "fade" | "rise" | "typewriter" | "blur" | "pop" | "cascade" | "highlight";
export type Background = "aurora" | "particles" | "waves" | "grid" | "solid" | "image";
export type Card = "glass" | "solid" | "outline" | "none";
export type Pace = "relaxed" | "normal" | "snappy";
export type Preset = "fortnix" | "minimal" | "bold" | "neon" | "editorial" | "sunset";

export type Style = {
  preset?: Preset;
  transition?: Transition;
  text?: TextMotion;
  background?: Background;
  /** For background "image": "asset:bg.jpg" or an https URL. */
  backgroundImage?: string;
  card?: Card;
  pace?: Pace;
  /** Font for headlines; brand.fontFamily is used for body text. */
  headingFont?: string;
  uppercase?: boolean;
  /** A thin progress bar along the bottom. */
  progressBar?: boolean;
  /** The logo in a corner on every scene. */
  watermark?: boolean;
};

export type VideoProps = {
  kind?: Kind;
  format?: Format;
  style?: Style;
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
