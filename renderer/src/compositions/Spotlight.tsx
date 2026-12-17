import React from "react";
import { AbsoluteFill, Sequence, interpolate, useCurrentFrame } from "remotion";
import { Backdrop, Cover, EndCard, GlassCard, GradientText, Screenshot, Soundtrack, gradient, resolveAsset, useEnter, useExit, useSpring } from "../kit";
import { spotlightTimeline } from "../timeline";
import type { VideoProps } from "../types";

// Feature spotlight film (16:9). UI-mockup motion graphics: big type on one
// side, a glass card stack or screenshot on the other, slow camera pushes.

const SpotScene: React.FC<{ props: VideoProps; index: number; length: number }> = ({ props, index, length }) => {
  const sc = props.scenes[index];
  const { brand } = props;
  const frame = useCurrentFrame();
  const t = useEnter(0, 22);
  const card = useSpring(8, 20);
  const exit = useExit(length, 10);
  const push = interpolate(frame, [0, length], [1.04, 1.12]);
  const flip = index % 2 === 1;
  const side = (
    <div style={{ flex: 1, display: "flex", alignItems: "center", justifyContent: "center", perspective: 1600 }}>
      <div style={{ transform: `rotateY(${(flip ? 1 : -1) * (14 - card * 8)}deg) rotateX(6deg) scale(${push * (0.8 + card * 0.2)})`, opacity: card }}>
        {sc.image ? (
          <Screenshot brand={brand} src={resolveAsset(sc.image, props.assetBase)} width={860} height={560} />
        ) : (
          <div style={{ position: "relative", width: 760, height: 540 }}>
            {[2, 1, 0].map((k) => (
              <GlassCard key={k} brand={brand} style={{ position: "absolute", inset: 0, transform: `translate(${k * 38}px, ${-k * 38}px)`, opacity: 1 - k * 0.3 }}>
                {k === 0 ? (
                  <div style={{ display: "flex", flexDirection: "column", gap: 24 }}>
                    <div style={{ fontSize: 26, letterSpacing: 3, textTransform: "uppercase", color: `${brand.text}aa` }}>{sc.caption ?? brand.name}</div>
                    {(sc.bullets?.length ? sc.bullets : [sc.headline]).slice(0, 4).map((b, i) => {
                      const r = interpolate(frame, [16 + i * 7, 28 + i * 7], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
                      return (
                        <div key={i} style={{ display: "flex", alignItems: "center", gap: 18, fontSize: 36, color: brand.text, opacity: r }}>
                          <div style={{ width: 34, height: 34, borderRadius: 17, background: gradient(brand), display: "flex", alignItems: "center", justifyContent: "center", color: brand.background, fontSize: 22, fontWeight: 900 }}>
                            {"\u2713"}
                          </div>
                          {b}
                        </div>
                      );
                    })}
                  </div>
                ) : null}
              </GlassCard>
            ))}
          </div>
        )}
      </div>
    </div>
  );
  return (
    <AbsoluteFill style={{ fontFamily: brand.fontFamily, opacity: exit, padding: "0 110px", flexDirection: flip ? "row-reverse" : "row", alignItems: "center", gap: 80 }}>
      <div style={{ flex: 1, opacity: t, transform: `translateY(${(1 - t) * 50}px)` }}>
        <div style={{ fontSize: 28, fontWeight: 800, letterSpacing: 5, textTransform: "uppercase", marginBottom: 24 }}>
          <GradientText brand={brand}>{sc.caption ?? `Feature ${index + 1}`}</GradientText>
        </div>
        <div style={{ fontSize: 88, fontWeight: 900, lineHeight: 1.02, letterSpacing: -2, color: brand.text }}>{sc.headline}</div>
        {sc.body ? <div style={{ fontSize: 38, lineHeight: 1.35, marginTop: 30, color: `${brand.text}cc` }}>{sc.body}</div> : null}
      </div>
      {side}
    </AbsoluteFill>
  );
};

export const Spotlight: React.FC<VideoProps> = (props) => {
  const tl = spotlightTimeline(props);
  return (
    <AbsoluteFill>
      <Backdrop brand={props.brand} />
      <Sequence durationInFrames={tl.cover.length}>
        <Cover props={props} length={tl.cover.length} />
      </Sequence>
      {tl.scenes.map((slot, i) => (
        <Sequence key={i} from={slot.from} durationInFrames={slot.length}>
          <SpotScene props={props} index={i} length={slot.length} />
        </Sequence>
      ))}
      <Sequence from={tl.end.from} durationInFrames={tl.end.length}>
        <EndCard props={props} />
      </Sequence>
      <Soundtrack props={props} />
    </AbsoluteFill>
  );
};
