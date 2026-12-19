import React from "react";
import { interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import type { TextMotion } from "../types";
import { ease } from "../kit";

type Props = {
  text: string;
  motion: TextMotion;
  /** Frame the animation starts on, relative to the scene. */
  delay?: number;
  style?: React.CSSProperties;
  /** Colour or gradient used by "highlight" and the typewriter caret. */
  accent?: string;
  /** Frames between words (or letters for cascade). */
  stagger?: number;
};

const clamp = { extrapolateLeft: "clamp", extrapolateRight: "clamp" } as const;

/**
 * Kinetic typography. Every mode ends on the same finished text, so a still
 * taken late in the scene always reads cleanly.
 */
export const AnimatedText: React.FC<Props> = ({ text, motion, delay = 0, style, accent = "#14E0C8", stagger }) => {
  const frame = useCurrentFrame() - delay;
  const { fps } = useVideoConfig();
  const words = text.split(/(\s+)/);

  if (motion === "fade") {
    const o = interpolate(frame, [0, 14], [0, 1], { ...clamp, easing: ease });
    return <div style={{ ...style, opacity: o, transform: `translateY(${(1 - o) * 12}px)` }}>{text}</div>;
  }

  if (motion === "typewriter") {
    const cps = 28; // characters per second
    const shown = Math.max(0, Math.floor((frame / fps) * cps));
    const done = shown >= text.length;
    const caretOn = !done || Math.floor(frame / 15) % 2 === 0;
    return (
      <div style={style}>
        <span>{text.slice(0, shown)}</span>
        <span style={{ visibility: "hidden" }}>{text.slice(shown)}</span>
        <span
          style={{
            display: "inline-block",
            width: "0.08em",
            height: "0.9em",
            marginLeft: "0.05em",
            background: accent,
            verticalAlign: "-0.08em",
            opacity: caretOn && frame < fps * 4 ? 1 : 0,
            position: "absolute",
          }}
        />
      </div>
    );
  }

  if (motion === "highlight") {
    const o = interpolate(frame, [0, 10], [0, 1], clamp);
    const sweep = interpolate(frame, [8, 30], [0, 100], { ...clamp, easing: ease });
    return (
      <div style={{ ...style, opacity: o }}>
        <span
          style={{
            backgroundImage: `linear-gradient(${accent}, ${accent})`,
            backgroundSize: `${sweep}% 0.32em`,
            backgroundRepeat: "no-repeat",
            backgroundPosition: "0 88%",
            boxDecorationBreak: "clone",
            WebkitBoxDecorationBreak: "clone",
          }}
        >
          {text}
        </span>
      </div>
    );
  }

  if (motion === "cascade") {
    const step = stagger ?? 1.2;
    let i = 0;
    return (
      <div style={style}>
        {words.map((w, wi) =>
          /^\s+$/.test(w) ? (
            <span key={wi}>{w}</span>
          ) : (
            <span key={wi} style={{ display: "inline-block", whiteSpace: "nowrap" }}>
              {[...w].map((ch, ci) => {
                const t = frame - i++ * step;
                const p = spring({ frame: t, fps, config: { damping: 14, mass: 0.6 } });
                return (
                  <span key={ci} style={{ display: "inline-block", opacity: Math.min(1, p * 1.4), transform: `translateY(${(1 - p) * 0.6}em) rotate(${(1 - p) * 12}deg)` }}>
                    {ch}
                  </span>
                );
              })}
            </span>
          ),
        )}
      </div>
    );
  }

  // Word by word: rise, blur, pop.
  const step = stagger ?? 3;
  let n = 0;
  return (
    <div style={style}>
      {words.map((w, i) => {
        if (/^\s+$/.test(w)) return <span key={i}>{w}</span>;
        const t = frame - n++ * step;
        let css: React.CSSProperties;
        if (motion === "pop") {
          const p = spring({ frame: t, fps, config: { damping: 11, mass: 0.7 } });
          css = { opacity: Math.min(1, p * 2), transform: `scale(${0.4 + p * 0.6})` };
        } else if (motion === "blur") {
          const p = interpolate(t, [0, 16], [0, 1], { ...clamp, easing: ease });
          css = { opacity: p, filter: `blur(${(1 - p) * 14}px)`, transform: `scale(${1.08 - p * 0.08})` };
        } else {
          const p = interpolate(t, [0, 16], [0, 1], { ...clamp, easing: ease });
          css = { opacity: p, transform: `translateY(${(1 - p) * 0.7}em)` };
        }
        return (
          <span key={i} style={{ display: "inline-block", ...css }}>
            {w}
          </span>
        );
      })}
    </div>
  );
};
