import React from "react";
import { AbsoluteFill, Sequence, interpolate, useCurrentFrame } from "remotion";
import { Backdrop, Cover, EndCard, GlassCard, GradientText, Soundtrack, gradient, useExit, useSpring } from "../kit";
import { releaseTimeline } from "../timeline";
import type { ReleaseItem, VideoProps } from "../types";

// Release video (16:9). A changelog or git tag becomes "what is new": version
// badge, then each change slides in under its group.

const LABEL: Record<ReleaseItem["type"], string> = { new: "New", improved: "Improved", fixed: "Fixed" };

const Changes: React.FC<{ props: VideoProps; length: number }> = ({ props, length }) => {
  const { brand } = props;
  const frame = useCurrentFrame();
  const badge = useSpring(0, 14);
  const exit = useExit(length, 10);
  const items = props.release?.items ?? [];
  const order: ReleaseItem["type"][] = ["new", "improved", "fixed"];
  let k = 0;
  return (
    <AbsoluteFill style={{ fontFamily: brand.fontFamily, opacity: exit, padding: "90px 140px", flexDirection: "row", gap: 90 }}>
      <div style={{ width: 520, display: "flex", flexDirection: "column", justifyContent: "center", gap: 26 }}>
        <div style={{ fontSize: 30, letterSpacing: 5, textTransform: "uppercase", color: `${brand.text}aa` }}>What is new</div>
        <div style={{ fontSize: 150, fontWeight: 900, lineHeight: 1, transform: `scale(${0.7 + badge * 0.3})`, transformOrigin: "left center", opacity: badge }}>
          <GradientText brand={brand}>{props.release?.version ?? ""}</GradientText>
        </div>
        {props.release?.date ? <div style={{ fontSize: 36, color: `${brand.text}cc` }}>{props.release.date}</div> : null}
        <div style={{ fontSize: 40, fontWeight: 700, color: brand.text }}>{props.brand.name}</div>
      </div>
      <div style={{ flex: 1, display: "flex", flexDirection: "column", justifyContent: "center", gap: 26 }}>
        {order.map((type) => {
          const group = items.filter((it) => it.type === type);
          if (!group.length) return null;
          return (
            <GlassCard key={type} brand={brand} style={{ padding: "26px 36px" }}>
              <div style={{ fontSize: 26, fontWeight: 800, letterSpacing: 4, textTransform: "uppercase", marginBottom: 14 }}>
                <GradientText brand={brand}>{LABEL[type]}</GradientText>
              </div>
              {group.map((it, i) => {
                const at = 40 + k++ * 27;
                const r = interpolate(frame, [at, at + 14], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
                return (
                  <div key={i} style={{ display: "flex", gap: 20, alignItems: "center", fontSize: 40, color: brand.text, opacity: r, transform: `translateX(${(1 - r) * 60}px)`, padding: "8px 0" }}>
                    <div style={{ width: 16, height: 16, borderRadius: 4, background: gradient(brand) }} />
                    {it.text}
                  </div>
                );
              })}
            </GlassCard>
          );
        })}
      </div>
    </AbsoluteFill>
  );
};

export const Release: React.FC<VideoProps> = (props) => {
  const tl = releaseTimeline(props);
  return (
    <AbsoluteFill>
      <Backdrop brand={props.brand} />
      <Sequence durationInFrames={tl.cover.length}>
        <Cover props={props} length={tl.cover.length} />
      </Sequence>
      <Sequence from={tl.scenes[0].from} durationInFrames={tl.scenes[0].length}>
        <Changes props={props} length={tl.scenes[0].length} />
      </Sequence>
      <Sequence from={tl.end.from} durationInFrames={tl.end.length}>
        <EndCard props={props} />
      </Sequence>
      <Soundtrack props={props} />
    </AbsoluteFill>
  );
};
