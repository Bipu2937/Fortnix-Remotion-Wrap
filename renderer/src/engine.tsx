import React from "react";
import { AbsoluteFill, Audio, interpolate, useCurrentFrame, useVideoConfig } from "remotion";
import { TransitionSeries, linearTiming } from "@remotion/transitions";
import type { VideoProps } from "./types";
import { buildTimeline } from "./timeline";
import { presentationFor } from "./motion/transitions";
import { StyleBackground } from "./motion/backgrounds";
import { Cover, EndCard, SceneView, VideoCtx } from "./layouts";
import { Captions, SceneMotion } from "./scenes2";
import { GradeTint, Grain, LightLeaks, Vignette, gradeFilter } from "./motion/atmosphere";
import { Logo, Soundtrack, gradient, resolveAsset } from "./kit";
import { withDefaults } from "./theme";

const Overlays: React.FC<{ props: VideoProps; coverEnd: number; endStart: number; total: number; progressBar: boolean; watermark: boolean }> = ({
  props,
  coverEnd,
  endStart,
  total,
  progressBar,
  watermark,
}) => {
  const frame = useCurrentFrame();
  const { width, height } = useVideoConfig();
  const u = Math.min(width, height) / 1080;
  const portrait = height > width * 1.2;
  const wm = interpolate(frame, [coverEnd - 10, coverEnd, endStart - 10, endStart], [0, 0.85, 0.85, 0], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <AbsoluteFill style={{ pointerEvents: "none" }}>
      {watermark ? (
        <div style={{ position: "absolute", top: portrait ? height * 0.06 : 40 * u, right: 48 * u, opacity: wm }}>
          <Logo brand={props.brand} size={48 * u} assetBase={props.assetBase} showName={false} />
        </div>
      ) : null}
      {progressBar ? (
        <div style={{ position: "absolute", left: 0, bottom: 0, height: 8 * u, width: `${(frame / Math.max(1, total - 1)) * 100}%`, background: gradient(props.brand, 90) }} />
      ) : null}
    </AbsoluteFill>
  );
};

/** One engine for every kind of video: cover, scenes, end card, joined by the style's transition. */
export const Story: React.FC<VideoProps> = (raw) => {
  const props = withDefaults(raw);
  const { width, height } = useVideoConfig();
  const tl = buildTimeline(props);
  const { style } = tl;
  const brand = props.brand;
  const t = tl.transitionFrames;
  const children: React.ReactNode[] = [];
  tl.segments.forEach((seg, i) => {
    if (i > 0) {
      const pres = presentationFor(style.transition, i, width, height);
      if (pres && t > 0) {
        children.push(<TransitionSeries.Transition key={`t${i}`} presentation={pres} timing={linearTiming({ durationInFrames: t })} />);
      }
    }
    const body =
      seg.type === "cover" ? (
        <Cover length={seg.length} />
      ) : seg.type === "end" ? (
        <EndCard />
      ) : seg.layout === "lowerthird" || seg.layout === "logo" || seg.layout === "kinetic" ? (
        <SceneView scene={seg.scene} layout={seg.layout} length={seg.length} />
      ) : (
        <SceneMotion length={seg.length} drift={style.camera} index={seg.index}>
          <SceneView scene={seg.scene} layout={seg.layout} length={seg.length} />
        </SceneMotion>
      );
    children.push(
      <TransitionSeries.Sequence key={`s${i}`} durationInFrames={seg.length}>
        <AbsoluteFill style={{ fontFamily: brand.fontFamily, color: brand.text, filter: gradeFilter(style.grade) }}>
          <StyleBackground brand={brand} style={style} assetBase={props.assetBase} />
          {body}
        </AbsoluteFill>
        {seg.type === "scene" && seg.scene.narration?.audio ? <Audio src={resolveAsset(seg.scene.narration.audio, props.assetBase) ?? ""} /> : null}
        {seg.type === "scene" && style.captions ? <Captions scene={seg.scene} length={seg.length - t} /> : null}
      </TransitionSeries.Sequence>,
    );
  });
  const bare = tl.segments[0].type !== "cover";
  const coverEnd = bare ? 0 : tl.segments[0].length - t;
  const endStart = bare ? tl.total : tl.total - tl.segments[tl.segments.length - 1].length;
  const transparent = style.background === "transparent";
  return (
    <VideoCtx.Provider value={{ props, style, brand }}>
      <AbsoluteFill style={{ backgroundColor: transparent ? undefined : brand.background }}>
        <TransitionSeries>{children}</TransitionSeries>
        <GradeTint grade={style.grade} />
        {style.lightLeaks ? <LightLeaks brand={brand} /> : null}
        <Grain amount={style.grain} />
        <Vignette amount={style.vignette} />
        <Overlays props={props} coverEnd={coverEnd} endStart={endStart} total={tl.total} progressBar={style.progressBar} watermark={style.watermark} />
        <Soundtrack props={props} />
      </AbsoluteFill>
    </VideoCtx.Provider>
  );
};
