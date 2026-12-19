import React from "react";
import { AbsoluteFill, random, useCurrentFrame, useVideoConfig } from "remotion";
import type { Brand, Grade } from "../types";

// The finishing stack every frame gets, in this order over the content:
// colour grade -> light leaks -> film grain -> vignette.

const GRADES: Record<Exclude<Grade, "none">, { filter: string; tint: string; blend: React.CSSProperties["mixBlendMode"] }> = {
  filmic: { filter: "contrast(1.06) saturate(1.05)", tint: "linear-gradient(180deg, #0b2a3a22, #3a1f0b22)", blend: "soft-light" },
  warm: { filter: "contrast(1.04) saturate(1.08) sepia(0.08)", tint: "linear-gradient(180deg, #ff9a3c22, #ff5e6215)", blend: "soft-light" },
  cool: { filter: "contrast(1.05) saturate(1.02) hue-rotate(-6deg)", tint: "linear-gradient(180deg, #3c8cff22, #14e0c812)", blend: "soft-light" },
  mono: { filter: "grayscale(1) contrast(1.12)", tint: "transparent", blend: "normal" },
  vivid: { filter: "contrast(1.1) saturate(1.25)", tint: "transparent", blend: "normal" },
};

/** CSS filter for the content layer under a grade. */
export const gradeFilter = (g: Grade) => (g === "none" ? undefined : GRADES[g].filter);

export const GradeTint: React.FC<{ grade: Grade }> = ({ grade }) => {
  if (grade === "none" || GRADES[grade].tint === "transparent") return null;
  return <AbsoluteFill style={{ background: GRADES[grade].tint, mixBlendMode: GRADES[grade].blend, pointerEvents: "none" }} />;
};

/** Soft drifting light leaks, drawn with gradients (no WebGL). */
export const LightLeaks: React.FC<{ brand: Brand }> = ({ brand }) => {
  const frame = useCurrentFrame();
  const a = (Math.sin(frame / 45) + 1) / 2;
  const b = (Math.cos(frame / 61) + 1) / 2;
  return (
    <AbsoluteFill
      style={{
        mixBlendMode: "screen",
        opacity: 0.35 + a * 0.25,
        background: `radial-gradient(ellipse at ${-10 + a * 30}% ${10 + b * 20}%, #ffb34788, transparent 45%),
                     radial-gradient(ellipse at ${110 - b * 30}% ${90 - a * 25}%, ${brand.accent}66, transparent 50%)`,
        pointerEvents: "none",
      }}
    />
  );
};

/** Animated film grain: SVG turbulence with a new seed every two frames. */
export const Grain: React.FC<{ amount: number }> = ({ amount }) => {
  const frame = useCurrentFrame();
  const { width, height } = useVideoConfig();
  if (amount <= 0) return null;
  const seed = Math.floor(random(`grain-${Math.floor(frame / 2)}`) * 1000);
  return (
    <AbsoluteFill style={{ opacity: Math.min(0.3, amount * 2), mixBlendMode: "overlay", pointerEvents: "none" }}>
      <svg width={width} height={height}>
        <filter id={`g${seed}`}>
          <feTurbulence type="fractalNoise" baseFrequency="0.9" numOctaves="2" seed={seed} stitchTiles="stitch" />
          <feColorMatrix type="saturate" values="0" />
        </filter>
        <rect width="100%" height="100%" filter={`url(#g${seed})`} />
      </svg>
    </AbsoluteFill>
  );
};

export const Vignette: React.FC<{ amount: number }> = ({ amount }) => {
  if (amount <= 0) return null;
  return (
    <AbsoluteFill
      style={{ background: `radial-gradient(ellipse at center, transparent 55%, rgba(0,0,0,${Math.min(0.85, amount)}) 100%)`, pointerEvents: "none" }}
    />
  );
};
