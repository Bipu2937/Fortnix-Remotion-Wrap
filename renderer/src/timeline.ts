import { FPS, type Kind, type Layout, type Scene, type VideoProps } from "./types";
import { PACE, resolveFormat, resolveStyle } from "./styles";
import { transitionFrames } from "./motion/transitions";

const s = (x: number) => Math.round(x * FPS);
const wordCount = (t?: string) => (t ? t.trim().split(/\s+/).filter(Boolean).length : 0);

/** Reading time: about 2.6 words a second, between 3 and 9 seconds. */
export const readingSeconds = (...parts: (string | undefined)[]) => {
  const words = parts.reduce((n, p) => n + wordCount(p), 0);
  return Math.max(3, Math.min(9, words / 2.6 + 1.2));
};

/** Picks a layout for a scene that says "auto" or nothing. */
export const resolveLayout = (sc: Scene, kind: Kind | undefined): Exclude<Layout, "auto"> => {
  if (sc.layout && sc.layout !== "auto") return sc.layout;
  if (kind === "logo") return "logo";
  if (kind === "lowerthird") return "lowerthird";
  if (kind === "audiogram") return "audiogram";
  if (sc.terminal?.lines?.length) return "terminal";
  if (sc.code?.code) return "code";
  if (sc.video) return "video";
  if (sc.lottie) return "lottie";
  if (sc.quote?.text) return "quote";
  if (sc.chart?.items?.length) return "chart";
  if (sc.stat?.value) return "stat";
  if (sc.image || kind === "flythrough") return "screenshot";
  if (sc.bullets?.length && kind === "howto") return "steps";
  if (sc.bullets?.length || sc.body) return "feature";
  return "headline";
};

export type Segment =
  | { type: "cover"; length: number }
  | { type: "scene"; length: number; scene: Scene; layout: Exclude<Layout, "auto">; index: number }
  | { type: "end"; length: number };

export const sceneSeconds = (p: VideoProps, sc: Scene, layout: Exclude<Layout, "auto">) => {
  if (sc.seconds && sc.seconds > 0) return sc.seconds;
  // A recorded voice-over sets the pace: the scene lasts as long as the narration.
  const vo = sc.narration?.duration ? sc.narration.duration + 0.6 : sc.voiceover ? readingSeconds(sc.voiceover) : 0;
  return Math.max(vo, layoutSeconds(p, sc, layout));
};

const layoutSeconds = (p: VideoProps, sc: Scene, layout: Exclude<Layout, "auto">) => {
  switch (layout) {
    case "terminal": {
      const chars = (sc.terminal?.lines ?? []).reduce((n, l) => n + (l.cmd?.length ?? 0), 0);
      return Math.min(14, 2.5 + chars / 30 + (sc.terminal?.lines.length ?? 0) * 0.5);
    }
    case "code":
      return Math.min(14, 4 + (sc.code?.code.split("\n").length ?? 0) * 0.35);
    case "kinetic":
      return Math.max(2.5, (1 + (sc.bullets?.length ?? 0)) * 1.1);
    case "video":
      return Math.max(p.sceneSeconds ?? 4, readingSeconds(sc.headline, sc.body) - 0.5);
    case "audiogram":
      return Math.min(60, Math.max(8, p.musicSeconds ?? 15));
    case "logo":
      return 3.2;
    case "lowerthird":
      return 6;
    case "screenshot":
      return Math.max(p.sceneSeconds ?? 4, readingSeconds(sc.headline, sc.caption) - 1);
    case "stat":
      return 3.8;
    case "chart":
      return 3 + (sc.chart?.items.length ?? 0) * 0.6;
    case "quote":
      return readingSeconds(sc.quote?.text, sc.quote?.author) + 1;
    case "steps":
      return 2 + (sc.bullets?.length ?? 1) * 1.4;
    case "changes":
      return 2 + (p.release?.items.length ?? 0) * 0.9 + 1.5;
    case "lottie":
      return 4;
    default:
      return Math.max(p.sceneSeconds && layout === "feature" ? p.sceneSeconds : 0, readingSeconds(sc.headline, sc.body, ...(sc.bullets ?? [])));
  }
};

/** The scenes a video will show, with the release change list added for release videos. */
export const effectiveScenes = (p: VideoProps): Scene[] => {
  const scenes = p.scenes ?? [];
  if (p.kind === "release" && p.release?.items?.length && !scenes.some((sc) => sc.layout === "changes")) {
    const [first, ...rest] = scenes.length ? scenes : [{ headline: "What is new" }];
    return [{ ...first, layout: "changes" }, ...rest];
  }
  return scenes;
};

/** Kinds that are a single piece with no cover or end card. */
const BARE = new Set(["logo", "lowerthird", "audiogram"]);

/**
 * Moves a cut to the nearest beat within 0.4 s, so scene changes land on the
 * music. Cuts never move earlier than the scene's minimum length.
 */
const snapToBeat = (at: number, beats: number[], min: number) => {
  let best = at;
  let gap = 0.4;
  for (const b of beats) {
    const d = Math.abs(b - at);
    if (d < gap && b >= min) {
      gap = d;
      best = b;
    }
  }
  return best;
};

export const buildTimeline = (p: VideoProps) => {
  const style = resolveStyle(p);
  const format = resolveFormat(p);
  const pace = PACE[style.pace];
  const bare = BARE.has(p.kind ?? "");
  const t = bare ? 0 : transitionFrames(style.transition);
  const segs: Segment[] = [];
  if (!bare) segs.push({ type: "cover", length: s((format === "portrait" ? 2.2 : 2.6) * pace) + t });
  let scenes = effectiveScenes(p);
  if (bare && !scenes.length) scenes = [{ headline: p.title }];
  if (bare) scenes = scenes.slice(0, 1);
  scenes.forEach((scene, index) => {
    const layout = resolveLayout(scene, p.kind);
    const fixed = scene.seconds || scene.narration?.duration || layout === "audiogram" || layout === "logo" || layout === "lowerthird";
    const secs = Math.max(2.4, sceneSeconds(p, scene, layout) * (fixed ? 1 : pace));
    segs.push({ type: "scene", length: s(secs) + t, scene, layout, index });
  });
  if (!bare) segs.push({ type: "end", length: s(3.5) + t });

  // Beat sync: walk the cuts and land each one on a beat.
  if (style.beatSync && p.beats && p.beats.length > 4 && segs.length > 1) {
    let at = 0;
    for (let i = 0; i < segs.length - 1; i++) {
      const visible = segs[i].length - t;
      const cut = (at + visible) / FPS;
      const snapped = snapToBeat(cut, p.beats, (at + s(1.6)) / FPS);
      const delta = Math.round(snapped * FPS) - (at + visible);
      segs[i].length += delta;
      at += segs[i].length - t;
    }
  }

  const total = segs.reduce((n, x) => n + x.length, 0) - t * (segs.length - 1);
  // Middle frame of each part, for storyboards and visual checks.
  const storyboard: { frame: number; label: string }[] = [];
  let at = 0;
  segs.forEach((g, i) => {
    const visible = g.length - (i < segs.length - 1 ? t : 0);
    const label = g.type === "scene" ? `Scene ${g.index + 1}: ${g.layout}` : g.type === "cover" ? "Cover" : "End card";
    storyboard.push({ frame: Math.min(total - 1, Math.round(at + visible * (g.type === "scene" ? 0.62 : 0.5))), label });
    at += g.length - t;
  });
  return { segments: segs, transitionFrames: t, total, style, format, storyboard };
};
