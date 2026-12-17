import { FPS, type VideoProps } from "./types";

export type Slot = { from: number; length: number };

export type Timeline = {
  cover: Slot;
  scenes: Slot[];
  end: Slot;
  total: number;
};

const s = (x: number) => Math.round(x * FPS);

const wordCount = (t?: string) => (t ? t.trim().split(/\s+/).filter(Boolean).length : 0);

/** Reading time for a scene: about 2.6 words a second, never under 3 s. */
export const readingSeconds = (headline: string, body?: string, bullets?: string[]) => {
  const words = wordCount(headline) + wordCount(body) + (bullets ?? []).reduce((n, b) => n + wordCount(b), 0);
  return Math.max(3, Math.min(9, words / 2.6 + 1.2));
};

const build = (coverSec: number, sceneLens: number[], endSec: number): Timeline => {
  const cover = { from: 0, length: s(coverSec) };
  let at = cover.length;
  const scenes = sceneLens.map((len) => {
    const slot = { from: at, length: len };
    at += len;
    return slot;
  });
  const end = { from: at, length: s(endSec) };
  return { cover, scenes, end, total: at + end.length };
};

export const flythroughTimeline = (p: VideoProps) =>
  build(2.5, p.scenes.map(() => s(p.sceneSeconds ?? 4)), 3.5);

export const spotlightTimeline = (p: VideoProps) =>
  build(2.5, p.scenes.map((sc) => s(Math.max(p.sceneSeconds ?? 3.5, readingSeconds(sc.headline, sc.body, sc.bullets) - 0.5))), 3.5);

export const reelTimeline = (p: VideoProps) =>
  build(2, p.scenes.map((sc) => s(readingSeconds(sc.headline, sc.body, sc.bullets))), 3.5);

export const releaseTimeline = (p: VideoProps) => {
  const items = p.release?.items.length ?? 0;
  // One "scene": the change list, revealed item by item.
  return build(2.5, [s(2 + items * 0.9 + 1.5)], 3.5);
};
