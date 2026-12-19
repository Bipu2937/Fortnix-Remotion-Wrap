import React from "react";
import {
  AbsoluteFill,
  Audio,
  Img,
  Easing,
  interpolate,
  spring,
  staticFile,
  useCurrentFrame,
  useVideoConfig,
} from "remotion";
import type { Brand, VideoProps } from "./types";

// ---------------------------------------------------------------------------
// Assets
// ---------------------------------------------------------------------------

/**
 * Turns a plan's asset reference into a URL the renderer can load.
 * "asset:shot.png" -> served by the render script (or public/ in Studio).
 * https:// and data: URLs pass through unchanged.
 */
export const resolveAsset = (ref: string | undefined, base?: string) => {
  if (!ref) return undefined;
  if (ref.startsWith("video:")) {
    const name = ref.slice("video:".length);
    return base ? `${base.replace(/\/$/, "")}/_v/${encodeURIComponent(name)}` : staticFile(name);
  }
  if (ref.startsWith("asset:")) {
    const name = ref.slice("asset:".length);
    if (base) return `${base.replace(/\/$/, "")}/${encodeURIComponent(name)}`;
    return staticFile(name);
  }
  if (/^(https?:|data:)/.test(ref)) return ref;
  return staticFile(ref);
};

// ---------------------------------------------------------------------------
// Motion helpers
// ---------------------------------------------------------------------------

export const ease = Easing.bezier(0.22, 1, 0.36, 1);

export const useEnter = (delay = 0, durationInFrames = 18) => {
  const frame = useCurrentFrame();
  return interpolate(frame - delay, [0, durationInFrames], [0, 1], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
    easing: ease,
  });
};

/** 1 while the scene runs, fading to 0 over the last `out` frames. */
export const useExit = (sceneLength: number, out = 10) => {
  const frame = useCurrentFrame();
  return interpolate(frame, [sceneLength - out, sceneLength], [1, 0], {
    extrapolateLeft: "clamp",
    extrapolateRight: "clamp",
  });
};

export const useSpring = (delay = 0, damping = 18) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  return spring({ frame: frame - delay, fps, config: { damping, mass: 0.8 } });
};

export const gradient = (b: Brand, angle = 120) =>
  `linear-gradient(${angle}deg, ${b.primary}, ${b.accent})`;

// ---------------------------------------------------------------------------
// Pieces
// ---------------------------------------------------------------------------

/** The geometric X mark in the brand gradient, used when no logo is uploaded. */
export const XMark: React.FC<{ brand: Brand; size: number }> = ({ brand, size }) => {
  const id = `xg-${brand.primary.replace("#", "")}-${brand.accent.replace("#", "")}`;
  return (
    <svg width={size} height={size} viewBox="0 0 100 100">
      <defs>
        <linearGradient id={id} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor={brand.primary} />
          <stop offset="100%" stopColor={brand.accent} />
        </linearGradient>
      </defs>
      <polygon points="8,8 30,8 92,92 70,92" fill={`url(#${id})`} />
      <polygon points="70,8 92,8 30,92 8,92" fill={`url(#${id})`} opacity={0.85} />
    </svg>
  );
};

export const Logo: React.FC<{ brand: Brand; size: number; assetBase?: string; showName?: boolean }> = ({
  brand,
  size,
  assetBase,
  showName = true,
}) => {
  const src = resolveAsset(brand.logo, assetBase);
  return (
    <div style={{ display: "flex", alignItems: "center", gap: size * 0.35 }}>
      {src ? (
        <Img src={src} style={{ height: size, width: "auto", objectFit: "contain" }} />
      ) : (
        <XMark brand={brand} size={size} />
      )}
      {showName ? (
        <span style={{ color: brand.text, fontSize: size * 0.62, fontWeight: 800, letterSpacing: -0.5 }}>
          {brand.name}
        </span>
      ) : null}
    </div>
  );
};

export const GradientText: React.FC<{
  brand: Brand;
  children: React.ReactNode;
  style?: React.CSSProperties;
}> = ({ brand, children, style }) => (
  <span
    style={{
      backgroundImage: gradient(brand, 100),
      WebkitBackgroundClip: "text",
      backgroundClip: "text",
      color: "transparent",
      ...style,
    }}
  >
    {children}
  </span>
);

/** Placeholder "app window" drawn when a scene has no screenshot. */
export const MockWindow: React.FC<{ brand: Brand; label?: string; width: number; height: number }> = ({
  brand,
  label,
  width,
  height,
}) => (
  <div
    style={{
      width,
      height,
      borderRadius: 24,
      background: `linear-gradient(170deg, #ffffff12, #ffffff05)`,
      border: `1px solid ${brand.text}22`,
      overflow: "hidden",
      display: "flex",
      flexDirection: "column",
    }}
  >
    <div style={{ height: 44, display: "flex", gap: 10, alignItems: "center", padding: "0 18px", background: `${brand.text}10` }}>
      {["#ff5f57", "#febc2e", "#28c840"].map((c) => (
        <div key={c} style={{ width: 13, height: 13, borderRadius: 7, background: c }} />
      ))}
      <div style={{ marginLeft: 16, color: `${brand.text}99`, fontSize: 18 }}>{label ?? brand.name}</div>
    </div>
    <div style={{ flex: 1, display: "flex", gap: 22, padding: 26 }}>
      <div style={{ width: "22%", display: "flex", flexDirection: "column", gap: 14 }}>
        {[0, 1, 2, 3, 4].map((i) => (
          <div key={i} style={{ height: 22, borderRadius: 8, background: i === 1 ? gradient(brand) : `${brand.text}14` }} />
        ))}
      </div>
      <div style={{ flex: 1, display: "grid", gridTemplateColumns: "1fr 1fr", gap: 18 }}>
        {[0, 1, 2, 3].map((i) => (
          <div key={i} style={{ borderRadius: 16, background: `${brand.text}0f`, border: `1px solid ${brand.text}14`, padding: 16 }}>
            <div style={{ width: "45%", height: 14, borderRadius: 6, background: `${brand.text}30` }} />
            <div style={{ marginTop: 14, width: "70%", height: 30, borderRadius: 8, background: i === 0 ? gradient(brand) : `${brand.text}1c` }} />
          </div>
        ))}
      </div>
    </div>
  </div>
);

export const Screenshot: React.FC<{
  brand: Brand;
  src?: string;
  label?: string;
  width: number;
  height: number;
  style?: React.CSSProperties;
}> = ({ brand, src, label, width, height, style }) => (
  <div
    style={{
      width,
      height,
      borderRadius: 24,
      overflow: "hidden",
      boxShadow: `0 60px 120px #00000088, 0 0 0 1px ${brand.text}22`,
      background: brand.background,
      ...style,
    }}
  >
    {src ? (
      <Img src={src} style={{ width: "100%", height: "100%", objectFit: "cover", objectPosition: "top center" }} />
    ) : (
      <MockWindow brand={brand} label={label} width={width} height={height} />
    )}
  </div>
);

/** Music and voice tracks, if the plan names them. */
export const Soundtrack: React.FC<{ props: VideoProps }> = ({ props }) => {
  const music = resolveAsset(props.audio?.music, props.assetBase);
  const voice = resolveAsset(props.audio?.voice, props.assetBase);
  const vol = props.audio?.musicVolume ?? (voice ? 0.25 : 0.6);
  return (
    <>
      {music ? <Audio src={music} volume={vol} /> : null}
      {voice ? <Audio src={voice} /> : null}
    </>
  );
};

export const sec = (s: number, fps: number) => Math.round(s * fps);
