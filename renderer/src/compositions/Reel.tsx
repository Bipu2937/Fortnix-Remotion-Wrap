import React from "react";
import { AbsoluteFill, Sequence, interpolate, useCurrentFrame } from "remotion";
import { Backdrop, Cover, EndCard, Screenshot, Soundtrack, gradient, resolveAsset, useEnter, useExit, useSpring } from "../kit";
import { reelTimeline } from "../timeline";
import type { VideoProps } from "../types";

// Vertical explainer reel (9:16). One idea per scene, big type, captions that
// light up word by word. Text is kept inside the middle of the frame so the
// Instagram and Facebook overlays (top 14%, bottom 20%) never cover it.

const SAFE_TOP = 270;
const SAFE_BOTTOM = 400;

const Words: React.FC<{ text: string; start: number; perWord: number; color: string; dim: string }> = ({ text, start, perWord, color, dim }) => {
  const frame = useCurrentFrame();
  const words = text.split(/\s+/).filter(Boolean);
  return (
    <span>
      {words.map((w, i) => {
        const on = frame >= start + i * perWord;
        return (
          <span key={i} style={{ color: on ? color : dim, transition: "none" }}>
            {w}
            {i < words.length - 1 ? " " : ""}
          </span>
        );
      })}
    </span>
  );
};

const ReelScene: React.FC<{ props: VideoProps; index: number; length: number }> = ({ props, index, length }) => {
  const sc = props.scenes[index];
  const { brand } = props;
  const pop = useSpring(0, 16);
  const img = useEnter(6, 20);
  const exit = useExit(length, 8);
  const frame = useCurrentFrame();
  const bodyWords = (sc.body ?? "").split(/\s+/).filter(Boolean).length;
  const perWord = bodyWords ? Math.max(3, Math.floor((length * 0.7) / bodyWords)) : 4;
  const hasImage = Boolean(sc.image);
  const float = Math.sin(frame / 20) * 8;
  return (
    <AbsoluteFill style={{ fontFamily: brand.fontFamily, opacity: exit, padding: `${SAFE_TOP}px 80px ${SAFE_BOTTOM}px` }}>
      <div style={{ display: "flex", flexDirection: "column", height: "100%", gap: 44, justifyContent: "center" }}>
        <div style={{ fontSize: 30, fontWeight: 800, letterSpacing: 4, color: brand.primary }}>
          {String(index + 1).padStart(2, "0")} / {String(props.scenes.length).padStart(2, "0")}
        </div>
        <div style={{ fontSize: 92, fontWeight: 900, lineHeight: 1.02, letterSpacing: -1.5, color: brand.text, transform: `scale(${0.9 + pop * 0.1})`, transformOrigin: "left center", opacity: pop }}>
          {sc.headline}
        </div>
        {hasImage || sc.caption ? (
          <div style={{ opacity: img, transform: `translateY(${(1 - img) * 60 + float}px) rotate(-2deg)` }}>
            <Screenshot brand={brand} src={resolveAsset(sc.image, props.assetBase)} label={sc.caption} width={920} height={hasImage ? 620 : 520} />
          </div>
        ) : null}
        {sc.body ? (
          <div style={{ fontSize: 50, lineHeight: 1.25, fontWeight: 650 }}>
            <Words text={sc.body} start={10} perWord={perWord} color={brand.text} dim={`${brand.text}40`} />
          </div>
        ) : null}
        {sc.bullets?.length ? (
          <div style={{ display: "flex", flexDirection: "column", gap: 18 }}>
            {sc.bullets.map((b, i) => {
              const t = interpolate(frame, [14 + i * 8, 26 + i * 8], [0, 1], { extrapolateLeft: "clamp", extrapolateRight: "clamp" });
              return (
                <div key={i} style={{ display: "flex", gap: 22, alignItems: "center", fontSize: 44, color: brand.text, opacity: t, transform: `translateX(${(1 - t) * 40}px)` }}>
                  <div style={{ width: 22, height: 22, borderRadius: 6, background: gradient(brand) }} />
                  {b}
                </div>
              );
            })}
          </div>
        ) : null}
      </div>
    </AbsoluteFill>
  );
};

const Progress: React.FC<{ props: VideoProps; total: number }> = ({ props, total }) => {
  const frame = useCurrentFrame();
  return (
    <div style={{ position: "absolute", left: 80, right: 80, top: 200, height: 8, borderRadius: 4, background: `${props.brand.text}22` }}>
      <div style={{ width: `${(frame / total) * 100}%`, height: "100%", borderRadius: 4, background: gradient(props.brand, 90) }} />
    </div>
  );
};

export const Reel: React.FC<VideoProps> = (props) => {
  const tl = reelTimeline(props);
  return (
    <AbsoluteFill>
      <Backdrop brand={props.brand} />
      <Sequence durationInFrames={tl.cover.length}>
        <Cover props={props} length={tl.cover.length} vertical />
      </Sequence>
      {tl.scenes.map((slot, i) => (
        <Sequence key={i} from={slot.from} durationInFrames={slot.length}>
          <ReelScene props={props} index={i} length={slot.length} />
        </Sequence>
      ))}
      <Sequence from={tl.end.from} durationInFrames={tl.end.length}>
        <EndCard props={props} vertical />
      </Sequence>
      <Sequence from={tl.cover.length}>
        <Progress props={props} total={tl.total - tl.cover.length} />
      </Sequence>
      <Soundtrack props={props} />
    </AbsoluteFill>
  );
};

