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

/** Navy backdrop with two slow colour glows and a faint grid. */
export const Backdrop: React.FC<{ brand: Brand }> = ({ brand }) => {
  const frame = useCurrentFrame();
  const drift = Math.sin(frame / 90) * 60;
  return (
    <AbsoluteFill style={{ backgroundColor: brand.background, overflow: "hidden" }}>
      <AbsoluteFill
        style={{
          background: `radial-gradient(circle at ${30 + drift / 20}% 20%, ${brand.primary}33, transparent 45%),
                       radial-gradient(circle at ${75 - drift / 20}% 85%, ${brand.accent}40, transparent 50%)`,
        }}
      />
      <AbsoluteFill
        style={{
          backgroundImage: `linear-gradient(${brand.text}0d 1px, transparent 1px), linear-gradient(90deg, ${brand.text}0d 1px, transparent 1px)`,
          backgroundSize: "64px 64px",
          backgroundPosition: `${drift}px ${frame * 0.4}px`,
          maskImage: "radial-gradient(ellipse at center, black 30%, transparent 75%)",
          WebkitMaskImage: "radial-gradient(ellipse at center, black 30%, transparent 75%)",
        }}
      />
    </AbsoluteFill>
  );
};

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

export const GlassCard: React.FC<{
  brand: Brand;
  style?: React.CSSProperties;
  children: React.ReactNode;
}> = ({ brand, style, children }) => (
  <div
    style={{
      background: `linear-gradient(160deg, ${brand.text}1a, ${brand.text}08)`,
      border: `1px solid ${brand.text}26`,
      borderRadius: 28,
      boxShadow: `0 30px 80px ${brand.background}cc, inset 0 1px 0 ${brand.text}22`,
      backdropFilter: "blur(18px)",
      padding: 40,
      ...style,
    }}
  >
    {children}
  </div>
);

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

/** End card: logo, call to action, optional disclosure line. */
export const EndCard: React.FC<{ props: VideoProps; vertical?: boolean }> = ({ props, vertical }) => {
  const { brand } = props;
  const s = useSpring(0);
  const line = useEnter(10, 20);
  const big = vertical ? 92 : 84;
  return (
    <AbsoluteFill style={{ alignItems: "center", justifyContent: "center", fontFamily: brand.fontFamily }}>
      <div style={{ transform: `scale(${0.85 + s * 0.15})`, opacity: s, display: "flex", flexDirection: "column", alignItems: "center", gap: 48 }}>
        <Logo brand={brand} size={vertical ? 130 : 110} assetBase={props.assetBase} />
        {props.cta?.text ? (
          <div
            style={{
              fontSize: big * 0.62,
              fontWeight: 800,
              color: brand.background,
              background: gradient(brand),
              padding: "26px 56px",
              borderRadius: 999,
              opacity: line,
              transform: `translateY(${(1 - line) * 30}px)`,
              maxWidth: vertical ? 900 : 1500,
              textAlign: "center",
            }}
          >
            {props.cta.text}
          </div>
        ) : null}
        {props.cta?.url ? (
          <div style={{ color: `${brand.text}cc`, fontSize: big * 0.42, opacity: line }}>{props.cta.url}</div>
        ) : null}
      </div>
      {props.disclosure ? (
        <div style={{ position: "absolute", bottom: vertical ? 260 : 60, color: `${brand.text}88`, fontSize: 26 }}>
          {props.disclosure}
        </div>
      ) : null}
    </AbsoluteFill>
  );
};

/**
 * Opening cover. It is fully drawn at frame 0 (social grids show the first
 * frame), then animates away at the end of its slot.
 */
export const Cover: React.FC<{ props: VideoProps; length: number; vertical?: boolean }> = ({
  props,
  length,
  vertical,
}) => {
  const { brand } = props;
  const frame = useCurrentFrame();
  const exit = useExit(length, 12);
  const push = interpolate(frame, [0, length], [1, 1.06]);
  return (
    <AbsoluteFill
      style={{
        alignItems: "center",
        justifyContent: "center",
        fontFamily: brand.fontFamily,
        opacity: exit,
        transform: `scale(${push})`,
        padding: vertical ? "0 90px" : "0 160px",
      }}
    >
      <div style={{ display: "flex", flexDirection: "column", alignItems: "center", gap: vertical ? 60 : 44, textAlign: "center" }}>
        <Logo brand={brand} size={vertical ? 96 : 80} assetBase={props.assetBase} />
        <div
          style={{
            fontSize: vertical ? 112 : 104,
            lineHeight: 1.02,
            fontWeight: 900,
            letterSpacing: -2,
            color: brand.text,
          }}
        >
          <GradientText brand={brand}>{props.title}</GradientText>
        </div>
        {props.subtitle ? (
          <div style={{ fontSize: vertical ? 50 : 44, color: `${brand.text}cc`, fontWeight: 500, maxWidth: 1300 }}>
            {props.subtitle}
          </div>
        ) : null}
      </div>
    </AbsoluteFill>
  );
};

export const sec = (s: number, fps: number) => Math.round(s * fps);
