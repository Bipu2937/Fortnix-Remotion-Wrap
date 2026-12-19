import type { Background, Card, Format, Kind, Pace, Preset, Style, TextMotion, Transition, VideoProps } from "./types";

export const FORMATS: Record<Format, { width: number; height: number; label: string }> = {
  landscape: { width: 1920, height: 1080, label: "16:9 YouTube, LinkedIn, X, website" },
  portrait: { width: 1080, height: 1920, label: "9:16 Reels, TikTok, Shorts, Stories" },
  square: { width: 1080, height: 1080, label: "1:1 feeds, LinkedIn" },
  feed: { width: 1080, height: 1350, label: "4:5 Instagram and Facebook feed" },
};

/** Default size and scene layout for each kind of video. */
export const KIND_DEFAULTS: Record<Kind, { format: Format; pace: Pace; label: string }> = {
  flythrough: { format: "landscape", pace: "normal", label: "Product fly-through" },
  reel: { format: "portrait", pace: "normal", label: "Explainer reel" },
  spotlight: { format: "landscape", pace: "normal", label: "Feature spotlight" },
  release: { format: "landscape", pace: "normal", label: "Release video" },
  promo: { format: "portrait", pace: "snappy", label: "Promo ad" },
  howto: { format: "landscape", pace: "relaxed", label: "How-to steps" },
  stats: { format: "square", pace: "normal", label: "Stats highlight" },
  quote: { format: "square", pace: "relaxed", label: "Customer quote" },
};

export type ResolvedStyle = Required<Omit<Style, "backgroundImage" | "preset">> & {
  preset: Preset;
  backgroundImage?: string;
};

const PRESETS: Record<Preset, Omit<ResolvedStyle, "pace" | "preset" | "progressBar" | "watermark">> = {
  fortnix: { transition: "slide", text: "rise", background: "aurora", card: "glass", headingFont: "", uppercase: false },
  minimal: { transition: "fade", text: "fade", background: "solid", card: "none", headingFont: "", uppercase: false },
  bold: { transition: "push", text: "pop", background: "grid", card: "solid", headingFont: "", uppercase: true },
  neon: { transition: "iris", text: "blur", background: "particles", card: "outline", headingFont: "", uppercase: false },
  editorial: {
    transition: "wipe",
    text: "typewriter",
    background: "solid",
    card: "none",
    headingFont: "Georgia, 'Times New Roman', serif",
    uppercase: false,
  },
  sunset: { transition: "clock", text: "cascade", background: "waves", card: "glass", headingFont: "", uppercase: false },
};

export const PRESET_NAMES = Object.keys(PRESETS) as Preset[];
export const TRANSITIONS: Transition[] = ["none", "fade", "slide", "wipe", "flip", "cube", "clock", "iris", "push", "zoom"];
export const TEXT_MOTIONS: TextMotion[] = ["fade", "rise", "typewriter", "blur", "pop", "cascade", "highlight"];
export const BACKGROUNDS: Background[] = ["aurora", "particles", "waves", "grid", "solid", "image"];
export const CARDS: Card[] = ["glass", "solid", "outline", "none"];

const pick = <T extends string>(v: unknown, allowed: readonly T[], fallback: T): T =>
  typeof v === "string" && (allowed as readonly string[]).includes(v) ? (v as T) : fallback;

export const resolveStyle = (p: VideoProps): ResolvedStyle => {
  const s = p.style ?? {};
  const preset = pick(s.preset, PRESET_NAMES, "fortnix");
  const base = PRESETS[preset];
  const kind = p.kind ?? "spotlight";
  return {
    preset,
    transition: pick(s.transition, TRANSITIONS, base.transition),
    text: pick(s.text, TEXT_MOTIONS, base.text),
    background: pick(s.background, BACKGROUNDS, base.background),
    backgroundImage: s.backgroundImage,
    card: pick(s.card, CARDS, base.card),
    pace: pick(s.pace, ["relaxed", "normal", "snappy"] as const, KIND_DEFAULTS[kind]?.pace ?? "normal"),
    headingFont: s.headingFont || base.headingFont,
    uppercase: s.uppercase ?? base.uppercase,
    progressBar: s.progressBar ?? false,
    watermark: s.watermark ?? false,
  };
};

export const resolveFormat = (p: VideoProps): Format => {
  if (p.format && p.format in FORMATS) return p.format;
  return KIND_DEFAULTS[p.kind ?? "spotlight"]?.format ?? "landscape";
};

export const PACE: Record<Pace, number> = { relaxed: 1.25, normal: 1, snappy: 0.75 };
