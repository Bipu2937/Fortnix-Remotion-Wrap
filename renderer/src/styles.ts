import type { Background, Card, CameraDrift, Format, Grade, Kind, Pace, Preset, Style, TextMotion, TitleEffect, Transition, VideoProps } from "./types";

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
  demo: { format: "landscape", pace: "normal", label: "Developer demo" },
  logo: { format: "landscape", pace: "normal", label: "Logo sting" },
  lowerthird: { format: "landscape", pace: "normal", label: "Lower third overlay" },
  audiogram: { format: "square", pace: "normal", label: "Audiogram" },
};

export type ResolvedStyle = Required<Omit<Style, "backgroundImage" | "preset">> & {
  preset: Preset;
  backgroundImage?: string;
};

type PresetLook = Omit<ResolvedStyle, "pace" | "preset" | "progressBar" | "watermark" | "captions" | "beatSync">;

const base = { lightLeaks: false, grain: 0.06, vignette: 0.35, grade: "filmic" as Grade, camera: "drift" as CameraDrift, titleEffect: "gradient" as TitleEffect };

const PRESETS: Record<Preset, PresetLook> = {
  fortnix: { ...base, transition: "slide", text: "rise", background: "aurora", card: "glass", headingFont: "", uppercase: false },
  minimal: { ...base, grain: 0, vignette: 0.15, grade: "none", camera: "static", titleEffect: "none", transition: "fade", text: "fade", background: "solid", card: "none", headingFont: "", uppercase: false },
  bold: { ...base, grade: "vivid", camera: "push", titleEffect: "extrude", transition: "push", text: "pop", background: "grid", card: "solid", headingFont: "", uppercase: true },
  neon: { ...base, grade: "cool", grain: 0.08, titleEffect: "glow", transition: "iris", text: "blur", background: "particles", card: "outline", headingFont: "", uppercase: false },
  editorial: {
    ...base,
    grade: "warm",
    grain: 0.1,
    titleEffect: "none",
    transition: "wipe",
    text: "typewriter",
    background: "solid",
    card: "none",
    headingFont: "Georgia, 'Times New Roman', serif",
    uppercase: false,
  },
  sunset: { ...base, grade: "warm", lightLeaks: true, transition: "clock", text: "cascade", background: "waves", card: "glass", headingFont: "", uppercase: false },
};

export const PRESET_NAMES = Object.keys(PRESETS) as Preset[];
export const TRANSITIONS: Transition[] = ["none", "fade", "slide", "wipe", "flip", "cube", "clock", "iris", "push", "zoom", "glitch"];
export const TEXT_MOTIONS: TextMotion[] = ["fade", "rise", "typewriter", "blur", "pop", "cascade", "highlight", "wave", "bounce", "glitch"];
export const BACKGROUNDS: Background[] = ["aurora", "mesh", "particles", "waves", "grid", "dots", "solid", "image", "transparent"];
export const CARDS: Card[] = ["glass", "solid", "outline", "none"];
export const GRADES: Grade[] = ["none", "filmic", "warm", "cool", "mono", "vivid"];
export const CAMERA_DRIFTS: CameraDrift[] = ["static", "drift", "push"];
export const TITLE_EFFECTS: TitleEffect[] = ["none", "gradient", "extrude", "glow", "outline"];

const num = (v: unknown, fallback: number) => (typeof v === "number" && v >= 0 && v <= 1 ? v : fallback);

const pick = <T extends string>(v: unknown, allowed: readonly T[], fallback: T): T =>
  typeof v === "string" && (allowed as readonly string[]).includes(v) ? (v as T) : fallback;

export const resolveStyle = (p: VideoProps): ResolvedStyle => {
  const s = p.style ?? {};
  const preset = pick(s.preset, PRESET_NAMES, "fortnix");
  const look = PRESETS[preset];
  const kind = p.kind ?? "spotlight";
  // Overlays for footage need a see-through background.
  const defaultBg = kind === "lowerthird" ? "transparent" : look.background;
  return {
    preset,
    grade: pick(s.grade, GRADES, kind === "lowerthird" ? "none" : look.grade),
    lightLeaks: s.lightLeaks ?? (kind === "lowerthird" ? false : look.lightLeaks),
    grain: num(s.grain, kind === "lowerthird" ? 0 : look.grain),
    vignette: num(s.vignette, kind === "lowerthird" ? 0 : look.vignette),
    camera: pick(s.camera, CAMERA_DRIFTS, look.camera),
    titleEffect: pick(s.titleEffect, TITLE_EFFECTS, look.titleEffect),
    captions: s.captions ?? false,
    beatSync: s.beatSync ?? false,
    transition: pick(s.transition, TRANSITIONS, look.transition),
    text: pick(s.text, TEXT_MOTIONS, look.text),
    background: pick(s.background, BACKGROUNDS, defaultBg),
    backgroundImage: s.backgroundImage,
    card: pick(s.card, CARDS, look.card),
    pace: pick(s.pace, ["relaxed", "normal", "snappy"] as const, KIND_DEFAULTS[kind]?.pace ?? "normal"),
    headingFont: s.headingFont || look.headingFont,
    uppercase: s.uppercase ?? look.uppercase,
    progressBar: s.progressBar ?? false,
    watermark: s.watermark ?? false,
  };
};

export const resolveFormat = (p: VideoProps): Format => {
  if (p.format && p.format in FORMATS) return p.format;
  return KIND_DEFAULTS[p.kind ?? "spotlight"]?.format ?? "landscape";
};

export const PACE: Record<Pace, number> = { relaxed: 1.25, normal: 1, snappy: 0.75 };
