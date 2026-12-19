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
  switch (layout) {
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

export const buildTimeline = (p: VideoProps) => {
  const style = resolveStyle(p);
  const format = resolveFormat(p);
  const pace = PACE[style.pace];
  const t = transitionFrames(style.transition);
  const segs: Segment[] = [{ type: "cover", length: s((format === "portrait" ? 2.2 : 2.6) * pace) + t }];
  effectiveScenes(p).forEach((scene, index) => {
    const layout = resolveLayout(scene, p.kind);
    const secs = Math.max(2.4, sceneSeconds(p, scene, layout) * pace);
    segs.push({ type: "scene", length: s(secs) + t, scene, layout, index });
  });
  segs.push({ type: "end", length: s(3.5) + t });
  const total = segs.reduce((n, x) => n + x.length, 0) - t * (segs.length - 1);
  return { segments: segs, transitionFrames: t, total, style, format };
};
