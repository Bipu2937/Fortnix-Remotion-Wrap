import React from "react";
import { Composition, type CalculateMetadataFunction } from "remotion";
import { Flythrough } from "./compositions/Flythrough";
import { Reel } from "./compositions/Reel";
import { Release } from "./compositions/Release";
import { Spotlight } from "./compositions/Spotlight";
import { sampleProps, withDefaults } from "./theme";
import { flythroughTimeline, reelTimeline, releaseTimeline, spotlightTimeline, type Timeline } from "./timeline";
import { FPS, type VideoProps } from "./types";

const meta =
  (tl: (p: VideoProps) => Timeline): CalculateMetadataFunction<VideoProps> =>
  ({ props }) => {
    const p = withDefaults(props);
    return { durationInFrames: tl(p).total, props: p };
  };

// The composition ids are the "kind" values in a plan: flythrough, reel,
// spotlight, release.
export const Root: React.FC = () => (
  <>
    <Composition id="flythrough" component={Flythrough} width={1920} height={1080} fps={FPS} durationInFrames={300} defaultProps={sampleProps} calculateMetadata={meta(flythroughTimeline)} />
    <Composition id="reel" component={Reel} width={1080} height={1920} fps={FPS} durationInFrames={300} defaultProps={sampleProps} calculateMetadata={meta(reelTimeline)} />
    <Composition id="spotlight" component={Spotlight} width={1920} height={1080} fps={FPS} durationInFrames={300} defaultProps={sampleProps} calculateMetadata={meta(spotlightTimeline)} />
    <Composition id="release" component={Release} width={1920} height={1080} fps={FPS} durationInFrames={300} defaultProps={sampleProps} calculateMetadata={meta(releaseTimeline)} />
  </>
);
