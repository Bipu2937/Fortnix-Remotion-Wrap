import React from "react";
import { AbsoluteFill, Easing, Sequence, interpolate, useCurrentFrame } from "remotion";
import { Backdrop, Cover, EndCard, GlassCard, GradientText, Screenshot, Soundtrack, resolveAsset, useEnter, useExit } from "../kit";
import { flythroughTimeline } from "../timeline";
import type { VideoProps } from "../types";

// Product fly-through (16:9). Screenshots lie on a tilted plane; the camera
// glides from one to the next, the current one lifts toward the viewer and a
// callout card names what is on screen.

const SHOT_W = 1180;
const SHOT_H = 740;
const GAP = 1500;
const e = Easing.bezier(0.45, 0, 0.2, 1);

const World: React.FC<{ props: VideoProps }> = ({ props }) => {
  const frame = useCurrentFrame();
  const tl = flythroughTimeline(props);
  const n = props.scenes.length;

  // Camera keyframes: start far and steep before scene 0, then for each scene
  // travel during its first 35% and hold (with a slow push) for the rest.
  const xs: number[] = [tl.scenes[0].from - 20];
  const camX: number[] = [0];
  const tilt: number[] = [62];
  const depth: number[] = [-900];
  tl.scenes.forEach((slot, i) => {
    const arrive = slot.from + Math.round(slot.length * 0.35);
    xs.push(Math.max(arrive, xs[xs.length - 1] + 1));
    camX.push(i * GAP);
    tilt.push(14);
    depth.push(0);
    const leave = slot.from + slot.length - 1;
    xs.push(Math.max(leave, xs[xs.length - 1] + 1));
    camX.push(i * GAP + 60);
    tilt.push(i === n - 1 ? 30 : 22);
    depth.push(i === n - 1 ? -500 : 80);
  });
  const opt = { extrapolateLeft: "clamp" as const, extrapolateRight: "clamp" as const, easing: e };
  const cx = interpolate(frame, xs, camX, opt);
  const rx = interpolate(frame, xs, tilt, opt);
  const tz = interpolate(frame, xs, depth, opt);
  const current = Math.round(cx / GAP);

  return (
    <AbsoluteFill style={{ perspective: 1800, perspectiveOrigin: "50% 40%" }}>
      <AbsoluteFill
        style={{
          transformStyle: "preserve-3d",
          transform: `translateZ(${tz}px) rotateX(${rx}deg) translateX(${-cx}px)`,
        }}
      >
        {props.scenes.map((sc, i) => {
          const near = Math.max(0, 1 - Math.abs(cx - i * GAP) / GAP);
          const lift = i === current ? near : 0;
          return (
            <div
              key={i}
              style={{
                position: "absolute",
                left: 960 - SHOT_W / 2 + i * GAP,
                top: 540 - SHOT_H / 2 - 40,
                transformStyle: "preserve-3d",
                transform: `translateZ(${lift * 140}px)`,
                opacity: 0.35 + near * 0.65,
              }}
            >
              <Screenshot
                brand={props.brand}
                src={resolveAsset(sc.image, props.assetBase)}
                label={sc.caption ?? sc.headline}
                width={SHOT_W}
                height={SHOT_H}
                style={{ boxShadow: `0 ${40 + lift * 80}px ${80 + lift * 120}px #000000${lift > 0.5 ? "aa" : "66"}` }}
              />
            </div>
          );
        })}
      </AbsoluteFill>
    </AbsoluteFill>
  );
};

const Callout: React.FC<{ props: VideoProps; index: number; length: number }> = ({ props, index, length }) => {
  const sc = props.scenes[index];
  const { brand } = props;
  const enter = useEnter(Math.round(length * 0.3), 16);
  const exit = useExit(length, 10);
  return (
    <AbsoluteFill style={{ fontFamily: brand.fontFamily, pointerEvents: "none" }}>
      <div style={{ position: "absolute", left: 90, bottom: 80, opacity: enter * exit, transform: `translateY(${(1 - enter) * 40}px)` }}>
        <GlassCard brand={brand} style={{ maxWidth: 820, padding: "30px 40px", background: `${brand.background}d9` }}>
          {sc.caption ? (
            <div style={{ fontSize: 24, fontWeight: 700, letterSpacing: 3, textTransform: "uppercase", marginBottom: 10 }}>
              <GradientText brand={brand}>{sc.caption}</GradientText>
            </div>
          ) : null}
          <div style={{ fontSize: 52, fontWeight: 850, color: brand.text, lineHeight: 1.08 }}>{sc.headline}</div>
          {sc.body ? <div style={{ fontSize: 30, color: `${brand.text}cc`, marginTop: 14, lineHeight: 1.3 }}>{sc.body}</div> : null}
        </GlassCard>
      </div>
      <div style={{ position: "absolute", right: 90, bottom: 96, display: "flex", gap: 10, opacity: exit }}>
        {props.scenes.map((_, i) => (
          <div key={i} style={{ width: i === index ? 46 : 14, height: 14, borderRadius: 7, background: i === index ? brand.primary : `${brand.text}44` }} />
        ))}
      </div>
    </AbsoluteFill>
  );
};

export const Flythrough: React.FC<VideoProps> = (props) => {
  const tl = flythroughTimeline(props);
  const frame = useCurrentFrame();
  const worldIn = interpolate(frame, [tl.cover.length - 14, tl.cover.length + 6], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  const worldOut = interpolate(frame, [tl.end.from, tl.end.from + 14], [1, 0], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
  return (
    <AbsoluteFill>
      <Backdrop brand={props.brand} />
      <AbsoluteFill style={{ opacity: worldIn * worldOut }}>
        <World props={props} />
      </AbsoluteFill>
      <Sequence durationInFrames={tl.cover.length}>
        <Cover props={props} length={tl.cover.length} />
      </Sequence>
      {tl.scenes.map((slot, i) => (
        <Sequence key={i} from={slot.from} durationInFrames={slot.length}>
          <Callout props={props} index={i} length={slot.length} />
        </Sequence>
      ))}
      <Sequence from={tl.end.from} durationInFrames={tl.end.length}>
        <EndCard props={props} />
      </Sequence>
      <Soundtrack props={props} />
    </AbsoluteFill>
  );
};
