import React from "react";
import { Composition, type CalculateMetadataFunction } from "remotion";
import { Story } from "./engine";
import { sampleProps, withDefaults } from "./theme";
import { buildTimeline } from "./timeline";
import { FORMATS, KIND_DEFAULTS, resolveFormat, resolveStyle } from "./styles";
import { resolveAsset } from "./kit";
import { analyseAudio } from "./beats";
import { FPS, KINDS, type Kind, type VideoProps } from "./types";

const meta =
  (kind: Kind): CalculateMetadataFunction<VideoProps> =>
  async ({ props }) => {
    let p = withDefaults({ ...props, kind });
    const style = resolveStyle(p);
    // Beat sync and audiograms need the music itself.
    const music = resolveAsset(p.audio?.music ?? (kind === "audiogram" ? p.audio?.voice : undefined), p.assetBase);
    if (music && (style.beatSync || kind === "audiogram")) {
      try {
        const a = await analyseAudio(music);
        p = { ...p, beats: a.beats, musicSeconds: a.seconds };
      } catch {
        // No beats: cuts keep their reading-time lengths.
      }
    }
    const f = FORMATS[resolveFormat(p)];
    const tl = buildTimeline(p);
    // Frames where each cut starts, so short previews can show a transition.
    const cuts: number[] = [];
    let at = 0;
    tl.segments.forEach((g, i) => {
      if (i < tl.segments.length - 1) {
        at += g.length - tl.transitionFrames;
        cuts.push(at);
      }
    });
    return { durationInFrames: tl.total, width: f.width, height: f.height, props: { ...p, storyboard: tl.storyboard, cuts } };
  };

// The composition ids are the "kind" values in a plan. Every kind uses the same
// engine; the kind sets the default size, pace and scene layouts, and the
// plan's "format" and "style" override them.
export const Root: React.FC = () => (
  <>
    {KINDS.map((kind) => {
      const f = FORMATS[KIND_DEFAULTS[kind].format];
      return (
        <Composition
          key={kind}
          id={kind}
          component={Story}
          width={f.width}
          height={f.height}
          fps={FPS}
          durationInFrames={300}
          defaultProps={{ ...sampleProps, kind }}
          calculateMetadata={meta(kind)}
        />
      );
    })}
  </>
);
