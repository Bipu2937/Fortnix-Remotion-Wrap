import React from "react";
import { AbsoluteFill, Img, useCurrentFrame, useVideoConfig } from "remotion";
import { noise2D } from "@remotion/noise";
import type { Brand } from "../types";
import type { ResolvedStyle } from "../styles";
import { resolveAsset } from "../kit";

const Aurora: React.FC<{ brand: Brand }> = ({ brand }) => {
  const frame = useCurrentFrame();
  const a = Math.sin(frame / 90) * 8;
  const b = Math.cos(frame / 110) * 10;
  return (
    <AbsoluteFill
      style={{
        background: `radial-gradient(circle at ${28 + a}% ${18 + b}%, ${brand.primary}3d, transparent 46%),
                     radial-gradient(circle at ${76 - a}% ${84 - b}%, ${brand.accent}47, transparent 52%),
                     radial-gradient(circle at ${60 + b}% ${30 - a}%, ${brand.accent}1f, transparent 40%)`,
      }}
    />
  );
};

const Grid: React.FC<{ brand: Brand }> = ({ brand }) => {
  const frame = useCurrentFrame();
  return (
    <AbsoluteFill
      style={{
        backgroundImage: `linear-gradient(${brand.text}12 1px, transparent 1px), linear-gradient(90deg, ${brand.text}12 1px, transparent 1px)`,
        backgroundSize: "72px 72px",
        backgroundPosition: `${frame * 0.6}px ${frame * 0.6}px`,
        maskImage: "radial-gradient(ellipse at center, black 35%, transparent 80%)",
        WebkitMaskImage: "radial-gradient(ellipse at center, black 35%, transparent 80%)",
      }}
    />
  );
};

const Particles: React.FC<{ brand: Brand }> = ({ brand }) => {
  const frame = useCurrentFrame();
  const { width, height } = useVideoConfig();
  const dots = Array.from({ length: 70 }, (_, i) => {
    const x = (noise2D("x" + i, i * 0.37, frame / 400) * 0.5 + 0.5) * width;
    const y = (((i * 97) % height) - frame * (0.4 + (i % 5) * 0.15) + height * 4) % height;
    const r = 2 + (i % 4) * 1.6;
    const tw = 0.35 + 0.65 * (noise2D("t" + i, frame / 50, i) * 0.5 + 0.5);
    return { x, y, r, o: tw, c: i % 3 === 0 ? brand.accent : brand.primary };
  });
  return (
    <AbsoluteFill>
      <svg width={width} height={height}>
        {dots.map((d, i) => (
          <circle key={i} cx={d.x} cy={d.y} r={d.r} fill={d.c} opacity={d.o * 0.8} style={{ filter: `drop-shadow(0 0 ${d.r * 3}px ${d.c})` }} />
        ))}
      </svg>
    </AbsoluteFill>
  );
};

const Waves: React.FC<{ brand: Brand }> = ({ brand }) => {
  const frame = useCurrentFrame();
  const { width, height } = useVideoConfig();
  const wave = (k: number, amp: number, base: number, speed: number) => {
    const pts: string[] = [];
    for (let x = 0; x <= width; x += width / 48) {
      const y = base + Math.sin(x / (width / (2 + k)) + frame / speed + k) * amp + noise2D("w" + k, x / 600, frame / 200) * amp * 0.4;
      pts.push(`${x.toFixed(1)},${y.toFixed(1)}`);
    }
    return `M0,${height} L${pts.join(" L")} L${width},${height} Z`;
  };
  return (
    <AbsoluteFill>
      <svg width={width} height={height}>
        <defs>
          <linearGradient id="wv" x1="0" y1="0" x2="1" y2="0">
            <stop offset="0" stopColor={brand.primary} />
            <stop offset="1" stopColor={brand.accent} />
          </linearGradient>
        </defs>
        <path d={wave(0, height * 0.05, height * 0.72, 40)} fill="url(#wv)" opacity={0.18} />
        <path d={wave(1, height * 0.06, height * 0.8, 55)} fill="url(#wv)" opacity={0.24} />
        <path d={wave(2, height * 0.04, height * 0.88, 70)} fill="url(#wv)" opacity={0.32} />
      </svg>
    </AbsoluteFill>
  );
};

/** Slowly drifting gradient mesh: four soft colour fields that move independently. */
const Mesh: React.FC<{ brand: Brand }> = ({ brand }) => {
  const frame = useCurrentFrame();
  const pt = (seed: string, sx: number, sy: number) => ({
    x: 50 + noise2D(seed + "x", frame / 300, 0) * sx,
    y: 50 + noise2D(seed + "y", 0, frame / 300) * sy,
  });
  const p1 = pt("a", 45, 40);
  const p2 = pt("b", 45, 40);
  const p3 = pt("c", 40, 45);
  return (
    <AbsoluteFill
      style={{
        filter: "blur(40px)",
        background: `radial-gradient(circle at ${p1.x}% ${p1.y}%, ${brand.primary}55, transparent 42%),
                     radial-gradient(circle at ${p2.x}% ${p2.y}%, ${brand.accent}5a, transparent 45%),
                     radial-gradient(circle at ${p3.x}% ${p3.y}%, ${brand.primary}2e, transparent 40%)`,
      }}
    />
  );
};

/** Dot grid whose dots swell in a travelling wave. */
const Dots: React.FC<{ brand: Brand }> = ({ brand }) => {
  const frame = useCurrentFrame();
  const { width, height } = useVideoConfig();
  const gap = Math.round(Math.min(width, height) / 22);
  const cols = Math.ceil(width / gap) + 1;
  const rows = Math.ceil(height / gap) + 1;
  const dots: React.ReactNode[] = [];
  for (let y = 0; y < rows; y++) {
    for (let x = 0; x < cols; x++) {
      const d = Math.sqrt((x - cols / 2) ** 2 + (y - rows / 2) ** 2);
      const r = 1.2 + (Math.sin(d / 2.2 - frame / 12) + 1) * 1.6;
      dots.push(<circle key={`${x}-${y}`} cx={x * gap} cy={y * gap} r={r} fill={(x + y) % 7 === 0 ? brand.accent : brand.primary} opacity={0.22} />);
    }
  }
  return (
    <AbsoluteFill style={{ maskImage: "radial-gradient(ellipse at center, black 30%, transparent 78%)", WebkitMaskImage: "radial-gradient(ellipse at center, black 30%, transparent 78%)" }}>
      <svg width={width} height={height}>{dots}</svg>
    </AbsoluteFill>
  );
};

/** The full-frame background for a style. */
export const StyleBackground: React.FC<{ brand: Brand; style: ResolvedStyle; assetBase?: string }> = ({ brand, style, assetBase }) => {
  const img = style.background === "image" ? resolveAsset(style.backgroundImage, assetBase) : undefined;
  const frame = useCurrentFrame();
  if (style.background === "transparent") return null;
  return (
    <AbsoluteFill style={{ backgroundColor: brand.background, overflow: "hidden" }}>
      {img ? (
        <>
          <Img src={img} style={{ width: "100%", height: "100%", objectFit: "cover", transform: `scale(${1.05 + frame / 6000})` }} />
          <AbsoluteFill style={{ background: `linear-gradient(180deg, ${brand.background}99, ${brand.background}dd)` }} />
        </>
      ) : null}
      {style.background === "aurora" ? <Aurora brand={brand} /> : null}
      {style.background === "mesh" ? <Mesh brand={brand} /> : null}
      {style.background === "dots" ? (
        <>
          <Aurora brand={brand} />
          <Dots brand={brand} />
        </>
      ) : null}
      {style.background === "grid" ? (
        <>
          <Aurora brand={brand} />
          <Grid brand={brand} />
        </>
      ) : null}
      {style.background === "particles" ? (
        <>
          <AbsoluteFill style={{ background: `radial-gradient(circle at 50% 40%, ${brand.accent}26, transparent 60%)` }} />
          <Particles brand={brand} />
        </>
      ) : null}
      {style.background === "waves" ? (
        <>
          <AbsoluteFill style={{ background: `radial-gradient(circle at 20% 10%, ${brand.primary}22, transparent 50%)` }} />
          <Waves brand={brand} />
        </>
      ) : null}
    </AbsoluteFill>
  );
};
