import React from "react";
import { Composition, type CalculateMetadataFunction } from "remotion";
import { Story } from "./engine";
import { sampleProps, withDefaults } from "./theme";
import { buildTimeline } from "./timeline";
import { FORMATS, KIND_DEFAULTS, resolveFormat } from "./styles";
import { FPS, KINDS, type Kind, type VideoProps } from "./types";

const meta =
  (kind: Kind): CalculateMetadataFunction<VideoProps> =>
  ({ props }) => {
    const p = withDefaults({ ...props, kind });
    const f = FORMATS[resolveFormat(p)];
    return { durationInFrames: buildTimeline(p).total, width: f.width, height: f.height, props: p };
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
