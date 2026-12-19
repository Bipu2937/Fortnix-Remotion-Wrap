import React, { createContext, useContext, useEffect, useState } from "react";
import { AbsoluteFill, Img, continueRender, delayRender, interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { Lottie, type LottieAnimationData } from "@remotion/lottie";
import type { Brand, Camera, Layout, Scene, VideoProps } from "./types";
import type { ResolvedStyle } from "./styles";
import { AnimatedText } from "./motion/text";
import { GradientText, Logo, MockWindow, ease, gradient, resolveAsset } from "./kit";
import { AudiogramScene, CodeScene, KineticScene, LogoScene, LowerThirdScene, TerminalScene, VideoScene } from "./scenes2";

// ---------------------------------------------------------------------------
// Shared context and sizing
// ---------------------------------------------------------------------------

type Ctx = { props: VideoProps; style: ResolvedStyle; brand: Brand };
export const VideoCtx = createContext<Ctx | null>(null);
export const useCtx = () => {
  const c = useContext(VideoCtx);
  if (!c) throw new Error("VideoCtx missing");
  return c;
};

export const clamp = { extrapolateLeft: "clamp", extrapolateRight: "clamp" } as const;

/** Frame size helpers. u scales type so 1080 px on the short side is 1. */
export const useFrameInfo = () => {
  const { width, height } = useVideoConfig();
  const portrait = height > width * 1.2;
  const wide = width > height * 1.2;
  const u = Math.min(width, height) / 1080;
  // Safe areas: social apps draw buttons and captions over the edges of vertical video.
  const pad = portrait
    ? { top: height * 0.12, bottom: height * 0.2, side: width * 0.08 }
    : wide
      ? { top: height * 0.1, bottom: height * 0.1, side: width * 0.075 }
      : { top: height * 0.09, bottom: height * 0.11, side: width * 0.08 };
  return { width, height, portrait, wide, u, pad };
};

export const SafeArea: React.FC<{ children: React.ReactNode; style?: React.CSSProperties }> = ({ children, style }) => {
  const { pad } = useFrameInfo();
  return (
    <AbsoluteFill style={{ padding: `${pad.top}px ${pad.side}px ${pad.bottom}px`, ...style }}>
      <div style={{ position: "relative", width: "100%", height: "100%", display: "flex" }}>{children}</div>
    </AbsoluteFill>
  );
};

export const useEnterAt = (delay: number, len = 16) => {
  const frame = useCurrentFrame();
  return interpolate(frame - delay, [0, len], [0, 1], { ...clamp, easing: ease });
};

// ---------------------------------------------------------------------------
// Type and cards

/** Extruded 3D, neon glow or outlined headlines. */
export const titleEffectCss = (fx: ResolvedStyle["titleEffect"], brand: Brand, size: number): React.CSSProperties => {
  const d = Math.max(1, Math.round(size / 40));
  switch (fx) {
    case "extrude":
      return { textShadow: Array.from({ length: 6 }, (_, i) => `${(i + 1) * d}px ${(i + 1) * d}px 0 ${i < 5 ? brand.accent : "#00000066"}`).join(", ") };
    case "glow":
      return { textShadow: `0 0 ${size * 0.12}px ${brand.primary}cc, 0 0 ${size * 0.35}px ${brand.primary}66` };
    case "outline":
      return { WebkitTextStroke: `${Math.max(2, size / 40)}px ${brand.text}`, color: "transparent" };
    default:
      return {};
  }
};
// ---------------------------------------------------------------------------

export const Heading: React.FC<{ text: string; size: number; delay?: number; align?: "left" | "center"; gradientText?: boolean }> = ({
  text,
  size,
  delay = 0,
  align = "left",
  gradientText,
}) => {
  const { style, brand } = useCtx();
  const css: React.CSSProperties = {
    fontFamily: style.headingFont || brand.fontFamily,
    fontSize: size,
    fontWeight: style.headingFont ? 700 : 900,
    lineHeight: 1.04,
    letterSpacing: style.uppercase ? 1 : -size * 0.025,
    textTransform: style.uppercase ? "uppercase" : "none",
    color: brand.text,
    textAlign: align,
    position: "relative",
  };
  const fx = style.titleEffect;
  if (gradientText && fx === "gradient" && style.text !== "highlight" && style.text !== "typewriter" && style.text !== "glitch") {
    css.backgroundImage = gradient(brand, 100);
    css.WebkitBackgroundClip = "text";
    css.backgroundClip = "text";
    css.color = "transparent";
  }
  Object.assign(css, titleEffectCss(fx, brand, size));
  return <AnimatedText text={text} motion={style.text} delay={delay} style={css} accent={style.text === "highlight" ? `${brand.primary}88` : brand.primary} />;
};

export const Body: React.FC<{ text: string; size: number; delay?: number; align?: "left" | "center"; color?: string }> = ({ text, size, delay = 10, align = "left", color }) => {
  const { brand } = useCtx();
  const p = useEnterAt(delay, 18);
  return (
    <div style={{ fontSize: size, lineHeight: 1.35, color: color ?? `${brand.text}d0`, fontWeight: 500, textAlign: align, opacity: p, transform: `translateY(${(1 - p) * 20}px) scale(${0.97 + p * 0.03})`, transformOrigin: align === "center" ? "50% 50%" : "0 50%" }}>
      {text}
    </div>
  );
};

export const Card: React.FC<{ children: React.ReactNode; style?: React.CSSProperties }> = ({ children, style }) => {
  const { style: st, brand } = useCtx();
  const { u } = useFrameInfo();
  const looks: Record<ResolvedStyle["card"], React.CSSProperties> = {
    glass: {
      background: `linear-gradient(160deg, ${brand.text}1c, ${brand.text}08)`,
      border: `1px solid ${brand.text}26`,
      boxShadow: `0 30px 80px ${brand.background}cc, inset 0 1px 0 ${brand.text}22`,
      borderRadius: 28 * u,
      padding: 40 * u,
    },
    solid: { background: `${brand.text}10`, borderLeft: `${10 * u}px solid ${brand.primary}`, borderRadius: 8 * u, padding: 40 * u },
    outline: { border: `${2 * u}px solid ${brand.primary}`, boxShadow: `0 0 ${40 * u}px ${brand.primary}44, inset 0 0 ${30 * u}px ${brand.primary}22`, borderRadius: 24 * u, padding: 40 * u },
    none: { padding: 0 },
  };
  return <div style={{ ...looks[st.card], ...style }}>{children}</div>;
};

// ---------------------------------------------------------------------------
// Numbers (stat counters and charts)
// ---------------------------------------------------------------------------

/** Splits "$1,200/mo" into prefix "$", number 1200, suffix "/mo", keeping its format. */
export const parseFigure = (v: string) => {
  const m = v.match(/-?\d[\d,]*(\.\d+)?/);
  if (!m || m.index === undefined) return null;
  const raw = m[0];
  return {
    prefix: v.slice(0, m.index),
    suffix: v.slice(m.index + raw.length),
    value: parseFloat(raw.replace(/,/g, "")),
    decimals: m[1] ? m[1].length - 1 : 0,
    commas: raw.includes(","),
  };
};

const formatFigure = (f: NonNullable<ReturnType<typeof parseFigure>>, x: number) => {
  let s = x.toFixed(f.decimals);
  if (f.commas) {
    const [a, b] = s.split(".");
    s = a.replace(/\B(?=(\d{3})+(?!\d))/g, ",") + (b ? "." + b : "");
  }
  return f.prefix + s + f.suffix;
};

/** Counts from 0 up to the figure, then shows the source text exactly. */
export const Counter: React.FC<{ value: string; delay: number; len?: number }> = ({ value, delay, len = 40 }) => {
  const frame = useCurrentFrame();
  const f = parseFigure(value);
  if (!f) return <>{value}</>;
  const p = interpolate(frame - delay, [0, len], [0, 1], { ...clamp, easing: ease });
  return <>{p >= 1 ? value : formatFigure(f, f.value * p)}</>;
};

// ---------------------------------------------------------------------------
// Layouts
// ---------------------------------------------------------------------------

const HeadlineScene: React.FC<{ scene: Scene }> = ({ scene }) => {
  const { u, portrait } = useFrameInfo();
  return (
    <SafeArea style={{ alignItems: "center", justifyContent: "center" }}>
      <div style={{ margin: "auto", display: "flex", flexDirection: "column", gap: 36 * u, alignItems: "center", maxWidth: portrait ? "100%" : "82%" }}>
        <Heading text={scene.headline} size={(portrait ? 112 : 110) * u} align="center" gradientText />
        {scene.body ? <Body text={scene.body} size={(portrait ? 50 : 44) * u} align="center" delay={14} /> : null}
      </div>
    </SafeArea>
  );
};

const Bullets: React.FC<{ items: string[]; size: number; delay: number }> = ({ items, size, delay }) => {
  const { brand } = useCtx();
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: size * 0.55 }}>
      {items.map((b, i) => {
        const p = spring({ frame: frame - delay - i * 7, fps, config: { damping: 16 } });
        return (
          <div key={i} style={{ display: "flex", alignItems: "center", gap: size * 0.6, opacity: p, transform: `translateX(${(1 - p) * 40}px)` }}>
            <div style={{ width: size * 0.5, height: size * 0.5, borderRadius: size, background: gradient(brand), flex: "0 0 auto" }} />
            <div style={{ fontSize: size, color: brand.text, fontWeight: 600 }}>{b}</div>
          </div>
        );
      })}
    </div>
  );
};

const FeatureScene: React.FC<{ scene: Scene }> = ({ scene }) => {
  const { u, portrait } = useFrameInfo();
  const bullets = (scene.bullets ?? []).slice(0, 5);
  return (
    <SafeArea style={{ alignItems: "center" }}>
      <div style={{ margin: "auto 0", width: "100%", display: "flex", flexDirection: portrait ? "column" : "row", gap: 60 * u, alignItems: portrait ? "stretch" : "center" }}>
        <div style={{ flex: 1.2, display: "flex", flexDirection: "column", gap: 30 * u }}>
          <Heading text={scene.headline} size={(portrait ? 100 : 92) * u} gradientText />
          {scene.body ? <Body text={scene.body} size={(portrait ? 46 : 40) * u} /> : null}
        </div>
        {bullets.length ? (
          <Card style={{ flex: 1 }}>
            <Bullets items={bullets} size={(portrait ? 44 : 38) * u} delay={16} />
          </Card>
        ) : null}
      </div>
    </SafeArea>
  );
};

const cameraTransform = (camera: Camera, p: number) => {
  switch (camera) {
    case "zoom":
      return `scale(${1 + p * 0.12})`;
    case "pan":
      return `scale(1.12) translateX(${(0.5 - p) * 7}%)`;
    case "tilt":
      return `rotateX(${18 - p * 14}deg) rotateY(${-14 + p * 10}deg) scale(${0.9 + p * 0.1})`;
    case "orbit":
      return `rotateY(${-22 + p * 44}deg) scale(0.92)`;
    case "parallax":
      return `translate3d(${(0.5 - p) * 6}%, ${(0.5 - p) * 2}%, ${p * 80}px)`;
    default:
      return "none";
  }
};

const ScreenshotScene: React.FC<{ scene: Scene; length: number }> = ({ scene, length }) => {
  const { props, brand } = useCtx();
  const { u, portrait, width, height } = useFrameInfo();
  const frame = useCurrentFrame();
  const p = interpolate(frame, [0, length], [0, 1], { ...clamp, easing: ease });
  const enter = useEnterAt(0, 20);
  const calloutIn = useEnterAt(18);
  const camera: Camera = scene.camera ?? (props.kind === "flythrough" ? "tilt" : "zoom");
  const src = resolveAsset(scene.image, props.assetBase);
  // With no words to show, the picture gets the whole stage.
  const bare = !scene.headline && !scene.body && !scene.caption;
  const imgW = portrait ? width * 0.84 : width * (bare ? 0.78 : 0.56);
  const imgH = portrait ? height * (bare ? 0.6 : 0.36) : height * (bare ? 0.74 : 0.62);
  const fx = Math.max(0, Math.min(1, scene.focus?.x ?? 0.5));
  const fy = Math.max(0, Math.min(1, scene.focus?.y ?? 0));
  const origin = `${(fx * 100).toFixed(1)}% ${(fy * 100).toFixed(1)}%`;
  const device = scene.device ?? "none";
  const phone = device === "phone";
  const w = phone ? Math.min(imgW, imgH * 0.5) : imgW;
  const hgt = phone ? Math.min(imgH * 1.25, w * 2.05) : imgH;
  const inner = src ? (
    <Img src={src} style={{ width: "100%", height: "100%", objectFit: "cover", objectPosition: scene.focus ? origin : "top center" }} />
  ) : (
    <MockWindow brand={brand} label={scene.caption} width={w} height={hgt} />
  );
  const shot = (
    <div style={{ perspective: 1800 * u, opacity: enter }}>
      <div style={{ transform: cameraTransform(camera, p), transformStyle: "preserve-3d", transformOrigin: scene.focus ? origin : "50% 50%" }}>
        <DeviceFrame device={device} width={w} height={hgt} u={u} brand={brand} label={scene.caption}>
          {inner}
        </DeviceFrame>
      </div>
    </div>
  );
  const callout = scene.caption ? (
    <div style={{ alignSelf: "flex-start", fontSize: 30 * u, fontWeight: 800, color: brand.background, background: gradient(brand), padding: `${12 * u}px ${26 * u}px`, borderRadius: 999, opacity: calloutIn }}>
      {scene.caption}
    </div>
  ) : null;
  return (
    <SafeArea style={{ alignItems: "center" }}>
      <div style={{ margin: "auto", width: "100%", display: "flex", flexDirection: portrait ? "column" : "row", gap: 56 * u, alignItems: "center" }}>
        {bare ? null : (
          <div style={{ flex: 1, display: "flex", flexDirection: "column", gap: 26 * u, order: portrait ? 2 : 0 }}>
            {callout}
            {scene.headline ? <Heading text={scene.headline} size={(portrait ? 84 : 76) * u} /> : null}
            {scene.body ? <Body text={scene.body} size={(portrait ? 42 : 36) * u} /> : null}
          </div>
        )}
        {shot}
      </div>
    </SafeArea>
  );
};

/** Browser window, laptop or phone around a screenshot. */
const DeviceFrame: React.FC<{ device: string; width: number; height: number; u: number; brand: Brand; label?: string; children: React.ReactNode }> = ({
  device,
  width,
  height,
  u,
  brand,
  label,
  children,
}) => {
  const shadow = `0 ${60 * u}px ${120 * u}px #00000088`;
  if (device === "phone") {
    const bez = 16 * u;
    return (
      <div style={{ width, height, borderRadius: 54 * u, background: "#0b0b0f", padding: bez, boxShadow: `${shadow}, inset 0 0 0 ${2 * u}px #ffffff22` }}>
        <div style={{ position: "relative", width: "100%", height: "100%", borderRadius: 40 * u, overflow: "hidden", background: brand.background }}>
          {children}
          <div style={{ position: "absolute", top: 12 * u, left: "50%", transform: "translateX(-50%)", width: "30%", height: 30 * u, borderRadius: 20 * u, background: "#0b0b0f" }} />
        </div>
      </div>
    );
  }
  if (device === "laptop") {
    const screenH = height * 0.9;
    return (
      <div style={{ width, height, display: "flex", flexDirection: "column", alignItems: "center", filter: `drop-shadow(0 ${40 * u}px ${60 * u}px #00000077)` }}>
        <div style={{ width: width * 0.9, height: screenH, background: "#111", borderRadius: `${18 * u}px ${18 * u}px 0 0`, padding: 14 * u }}>
          <div style={{ width: "100%", height: "100%", overflow: "hidden", borderRadius: 4 * u }}>{children}</div>
        </div>
        <div style={{ width, height: height - screenH, background: "linear-gradient(180deg, #c9ccd6, #8d909a)", borderRadius: `0 0 ${24 * u}px ${24 * u}px` }} />
      </div>
    );
  }
  if (device === "browser") {
    const bar = 46 * u;
    return (
      <div style={{ width, height, borderRadius: 18 * u, overflow: "hidden", background: "#16182a", boxShadow: `${shadow}, 0 0 0 1px ${brand.text}22` }}>
        <div style={{ height: bar, display: "flex", alignItems: "center", gap: 10 * u, padding: `0 ${18 * u}px`, background: "#1f2238" }}>
          {["#ff5f57", "#febc2e", "#28c840"].map((c) => (
            <div key={c} style={{ width: 13 * u, height: 13 * u, borderRadius: 7 * u, background: c }} />
          ))}
          <div style={{ marginLeft: 18 * u, flex: 1, height: 26 * u, borderRadius: 13 * u, background: "#ffffff12", color: "#ffffff88", fontSize: 15 * u, display: "flex", alignItems: "center", paddingLeft: 14 * u }}>
            {label ?? ""}
          </div>
        </div>
        <div style={{ width: "100%", height: height - bar, overflow: "hidden" }}>{children}</div>
      </div>
    );
  }
  return <div style={{ width, height, borderRadius: 24 * u, overflow: "hidden", boxShadow: `${shadow}, 0 0 0 1px ${brand.text}22` }}>{children}</div>;
};

const StatScene: React.FC<{ scene: Scene }> = ({ scene }) => {
  const { brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const pop = spring({ frame: useCurrentFrame(), fps: useVideoConfig().fps, config: { damping: 14 } });
  const value = scene.stat?.value ?? "";
  return (
    <SafeArea style={{ alignItems: "center", justifyContent: "center" }}>
      <div style={{ margin: "auto", display: "flex", flexDirection: "column", alignItems: "center", gap: 24 * u, textAlign: "center" }}>
        <Heading text={scene.headline} size={(portrait ? 70 : 60) * u} align="center" />
        <div style={{ fontSize: (portrait ? 260 : 240) * u, fontWeight: 900, lineHeight: 1, transform: `scale(${0.7 + pop * 0.3})`, letterSpacing: -6 * u }}>
          <GradientText brand={brand}>
            <Counter value={value} delay={8} />
          </GradientText>
        </div>
        {scene.stat?.label ? <Body text={scene.stat.label} size={(portrait ? 52 : 46) * u} align="center" delay={30} /> : null}
        {scene.body ? <Body text={scene.body} size={(portrait ? 40 : 34) * u} align="center" delay={40} color={`${brand.text}99`} /> : null}
      </div>
    </SafeArea>
  );
};

const LineChart: React.FC<{ items: { label: string; value: string }[]; nums: number[]; u: number; portrait: boolean }> = ({ items, nums, u, portrait }) => {
  const { brand } = useCtx();
  const frame = useCurrentFrame();
  const W = (portrait ? 860 : 1300) * u;
  const H = (portrait ? 620 : 460) * u;
  const max = Math.max(1, ...nums);
  const min = Math.min(0, ...nums);
  const pts = nums.map((n, i) => ({ x: (i / Math.max(1, nums.length - 1)) * (W - 80 * u) + 40 * u, y: H - 60 * u - ((n - min) / (max - min || 1)) * (H - 120 * u) }));
  const path = pts.map((p, i) => `${i ? "L" : "M"}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ");
  const len = pts.reduce((a, p, i) => (i ? a + Math.hypot(p.x - pts[i - 1].x, p.y - pts[i - 1].y) : 0), 0);
  const draw = interpolate(frame - 12, [0, 45], [0, 1], { ...clamp, easing: ease });
  return (
    <svg width={W} height={H}>
      <defs>
        <linearGradient id="lc" x1="0" y1="0" x2="1" y2="0">
          <stop offset="0" stopColor={brand.primary} />
          <stop offset="1" stopColor={brand.accent} />
        </linearGradient>
      </defs>
      <path d={path} fill="none" stroke="url(#lc)" strokeWidth={8 * u} strokeLinecap="round" strokeLinejoin="round" strokeDasharray={len} strokeDashoffset={len * (1 - draw)} />
      {pts.map((p, i) => {
        const on = draw >= i / Math.max(1, pts.length - 1) - 0.001;
        return (
          <g key={i} opacity={on ? 1 : 0}>
            <circle cx={p.x} cy={p.y} r={11 * u} fill={brand.background} stroke={brand.primary} strokeWidth={5 * u} />
            <text x={p.x} y={p.y - 26 * u} textAnchor="middle" fill={brand.text} fontSize={28 * u} fontWeight={800}>
              {items[i].value}
            </text>
            <text x={p.x} y={H - 14 * u} textAnchor="middle" fill={`${brand.text}aa`} fontSize={24 * u}>
              {items[i].label}
            </text>
          </g>
        );
      })}
    </svg>
  );
};

const Donut: React.FC<{ items: { label: string; value: string }[]; nums: number[]; u: number }> = ({ items, nums, u }) => {
  const { brand } = useCtx();
  const frame = useCurrentFrame();
  const colours = [brand.primary, brand.accent, `${brand.text}cc`, `${brand.primary}88`, `${brand.accent}88`, `${brand.text}55`];
  // A single percentage is drawn as a progress ring; several values as shares of their total.
  const single = items.length === 1 && /%/.test(items[0].value);
  const total = single ? 100 : nums.reduce((a, b) => a + Math.abs(b), 0) || 1;
  const R = 190 * u;
  const C = 2 * Math.PI * R;
  const grow = interpolate(frame - 10, [0, 40], [0, 1], { ...clamp, easing: ease });
  let acc = 0;
  return (
    <div style={{ display: "flex", alignItems: "center", gap: 60 * u, flexWrap: "wrap", justifyContent: "center" }}>
      <svg width={R * 2 + 60 * u} height={R * 2 + 60 * u} style={{ transform: "rotate(-90deg)" }}>
        <circle cx={R + 30 * u} cy={R + 30 * u} r={R} fill="none" stroke={`${brand.text}14`} strokeWidth={46 * u} />
        {nums.map((n, i) => {
          const share = (Math.abs(n) / total) * grow;
          const el = (
            <circle key={i} cx={R + 30 * u} cy={R + 30 * u} r={R} fill="none" stroke={colours[i % colours.length]} strokeWidth={46 * u}
              strokeDasharray={`${C * share} ${C}`} strokeDashoffset={-C * acc} strokeLinecap={single ? "round" : "butt"} />
          );
          acc += share;
          return el;
        })}
      </svg>
      <div style={{ display: "flex", flexDirection: "column", gap: 18 * u }}>
        {items.map((it, i) => (
          <div key={i} style={{ display: "flex", alignItems: "center", gap: 16 * u, fontSize: 34 * u, color: brand.text, fontWeight: 600 }}>
            <div style={{ width: 22 * u, height: 22 * u, borderRadius: 6 * u, background: colours[i % colours.length] }} />
            <span style={{ fontWeight: 900 }}>
              <Counter value={it.value} delay={10} len={40} />
            </span>
            <span style={{ color: `${brand.text}bb` }}>{it.label}</span>
          </div>
        ))}
      </div>
    </div>
  );
};

const ChartScene: React.FC<{ scene: Scene }> = ({ scene }) => {
  const { brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const items = (scene.chart?.items ?? []).slice(0, 6);
  const nums = items.map((it) => parseFigure(it.value)?.value ?? 0);
  const max = Math.max(1, ...nums.map(Math.abs));
  const type = scene.chart?.type ?? "bar";
  if (type === "line" || type === "donut") {
    return (
      <SafeArea style={{ alignItems: "center" }}>
        <div style={{ margin: "auto 0", width: "100%", display: "flex", flexDirection: "column", gap: 44 * u, alignItems: "center" }}>
          <Heading text={scene.headline} size={(portrait ? 84 : 76) * u} align="center" />
          {type === "line" ? <LineChart items={items} nums={nums} u={u} portrait={portrait} /> : <Donut items={items} nums={nums} u={u} />}
        </div>
      </SafeArea>
    );
  }
  return (
    <SafeArea style={{ alignItems: "center" }}>
      <div style={{ margin: "auto 0", width: "100%", display: "flex", flexDirection: "column", gap: 44 * u }}>
        <Heading text={scene.headline} size={(portrait ? 84 : 76) * u} />
        <Card>
          <div style={{ display: "flex", flexDirection: "column", gap: 30 * u }}>
            {items.map((it, i) => {
              const d = 14 + i * 8;
              const p = interpolate(frame - d, [0, 30], [0, 1], { ...clamp, easing: ease });
              return (
                <div key={i} style={{ display: "flex", flexDirection: "column", gap: 10 * u }}>
                  <div style={{ display: "flex", justifyContent: "space-between", fontSize: (portrait ? 38 : 32) * u, color: brand.text, fontWeight: 600 }}>
                    <span>{it.label}</span>
                    <span style={{ fontWeight: 900 }}>
                      <Counter value={it.value} delay={d} len={30} />
                    </span>
                  </div>
                  <div style={{ height: 26 * u, borderRadius: 999, background: `${brand.text}14`, overflow: "hidden" }}>
                    <div style={{ height: "100%", width: `${(Math.abs(nums[i]) / max) * 100 * p}%`, background: gradient(brand, 90), borderRadius: 999 }} />
                  </div>
                </div>
              );
            })}
          </div>
        </Card>
      </div>
    </SafeArea>
  );
};

const QuoteScene: React.FC<{ scene: Scene }> = ({ scene }) => {
  const { brand, style } = useCtx();
  const { u, portrait } = useFrameInfo();
  const mark = useEnterAt(0, 14);
  const text = scene.quote?.text ?? scene.headline;
  return (
    <SafeArea style={{ alignItems: "center", justifyContent: "center" }}>
      <Card style={{ margin: "auto", maxWidth: portrait ? "100%" : "84%" }}>
        <div style={{ fontSize: 220 * u, lineHeight: 0.6, height: 110 * u, fontWeight: 900, opacity: mark, fontFamily: "Georgia, serif" }}>
          <GradientText brand={brand}>{"\u201C"}</GradientText>
        </div>
        <AnimatedText
          text={text}
          motion={style.text === "cascade" ? "rise" : style.text}
          delay={8}
          stagger={2}
          style={{ fontSize: (portrait ? 64 : 58) * u, lineHeight: 1.25, color: brand.text, fontWeight: 600, fontFamily: style.headingFont || brand.fontFamily }}
          accent={style.text === "highlight" ? `${brand.primary}77` : brand.primary}
        />
        {scene.quote?.author ? <Body text={scene.quote.author} size={(portrait ? 40 : 34) * u} delay={30} color={brand.primary} /> : null}
      </Card>
    </SafeArea>
  );
};

const StepsScene: React.FC<{ scene: Scene; length: number }> = ({ scene, length }) => {
  const { brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const steps = (scene.bullets ?? []).slice(0, 6);
  const each = Math.max(12, (length - 40) / Math.max(1, steps.length));
  const size = (portrait ? 46 : 40) * u;
  return (
    <SafeArea style={{ alignItems: "center" }}>
      <div style={{ margin: "auto 0", width: "100%", display: "flex", flexDirection: "column", gap: 44 * u }}>
        <Heading text={scene.headline} size={(portrait ? 88 : 80) * u} />
        <div style={{ display: "flex", flexDirection: "column", gap: 26 * u, position: "relative" }}>
          {steps.map((st, i) => {
            const d = 16 + i * each;
            const p = spring({ frame: frame - d, fps, config: { damping: 15 } });
            const active = frame >= d && (i === steps.length - 1 || frame < d + each);
            return (
              <div key={i} style={{ display: "flex", alignItems: "center", gap: 30 * u, opacity: 0.25 + p * 0.75 * (active ? 1 : 0.8), transform: `translateY(${(1 - p) * 30}px)` }}>
                <div
                  style={{
                    width: size * 1.7,
                    height: size * 1.7,
                    borderRadius: size,
                    flex: "0 0 auto",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    fontSize: size * 0.85,
                    fontWeight: 900,
                    color: p > 0.5 ? brand.background : brand.text,
                    background: p > 0.5 ? gradient(brand) : `${brand.text}18`,
                    boxShadow: active ? `0 0 ${30 * u}px ${brand.primary}88` : "none",
                  }}
                >
                  {i + 1}
                </div>
                <div style={{ fontSize: size, color: brand.text, fontWeight: 600 }}>{st}</div>
              </div>
            );
          })}
        </div>
      </div>
    </SafeArea>
  );
};

const LottieScene: React.FC<{ scene: Scene }> = ({ scene }) => {
  const { props } = useCtx();
  const { u, portrait } = useFrameInfo();
  const [data, setData] = useState<LottieAnimationData | null>(null);
  const [handle] = useState(() => delayRender("Loading Lottie animation"));
  const src = resolveAsset(scene.lottie, props.assetBase);
  useEffect(() => {
    if (!src) {
      continueRender(handle);
      return;
    }
    fetch(src)
      .then((r) => r.json())
      .then((j) => setData(j as LottieAnimationData))
      .catch(() => setData(null))
      .finally(() => continueRender(handle));
  }, [src, handle]);
  return (
    <SafeArea style={{ alignItems: "center" }}>
      <div style={{ margin: "auto", width: "100%", display: "flex", flexDirection: portrait ? "column" : "row", gap: 50 * u, alignItems: "center" }}>
        <div style={{ flex: 1, display: "flex", flexDirection: "column", gap: 26 * u }}>
          <Heading text={scene.headline} size={(portrait ? 88 : 80) * u} gradientText />
          {scene.body ? <Body text={scene.body} size={(portrait ? 44 : 38) * u} /> : null}
        </div>
        <div style={{ flex: 1, height: portrait ? 700 * u : 640 * u }}>{data ? <Lottie animationData={data} loop style={{ width: "100%", height: "100%" }} /> : null}</div>
      </div>
    </SafeArea>
  );
};

const TYPE_LABEL = { new: "New", improved: "Improved", fixed: "Fixed" } as const;

const ChangesScene: React.FC<{ scene: Scene }> = ({ scene }) => {
  const { props, brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const rel = props.release;
  const items = (rel?.items ?? []).slice(0, portrait ? 8 : 6);
  const colours = { new: brand.primary, improved: brand.accent, fixed: `${brand.text}aa` };
  return (
    <SafeArea style={{ alignItems: "center" }}>
      <div style={{ margin: "auto 0", width: "100%", display: "flex", flexDirection: "column", gap: 36 * u }}>
        <div style={{ display: "flex", alignItems: "center", gap: 26 * u, flexWrap: "wrap" }}>
          {rel?.version ? (
            <div style={{ fontSize: 40 * u, fontWeight: 900, color: brand.background, background: gradient(brand), padding: `${10 * u}px ${28 * u}px`, borderRadius: 999 }}>{rel.version}</div>
          ) : null}
          {rel?.date ? <div style={{ fontSize: 34 * u, color: `${brand.text}aa` }}>{rel.date}</div> : null}
        </div>
        <Heading text={scene.headline || "What is new"} size={(portrait ? 88 : 80) * u} />
        <Card>
          <div style={{ display: "flex", flexDirection: "column", gap: 24 * u }}>
            {items.map((it, i) => {
              const p = spring({ frame: frame - 20 - i * 27, fps, config: { damping: 16 } });
              return (
                <div key={i} style={{ display: "flex", alignItems: "center", gap: 24 * u, opacity: p, transform: `translateY(${(1 - p) * 24}px)` }}>
                  <div style={{ flex: "0 0 auto", minWidth: 170 * u, textAlign: "center", fontSize: 24 * u, fontWeight: 800, letterSpacing: 1, textTransform: "uppercase", color: colours[it.type], border: `2px solid ${colours[it.type]}`, borderRadius: 999, padding: `${6 * u}px ${14 * u}px` }}>
                    {TYPE_LABEL[it.type] ?? it.type}
                  </div>
                  <div style={{ fontSize: (portrait ? 40 : 36) * u, color: brand.text, fontWeight: 600 }}>{it.text}</div>
                </div>
              );
            })}
          </div>
        </Card>
      </div>
    </SafeArea>
  );
};

export const SceneView: React.FC<{ scene: Scene; layout: Exclude<Layout, "auto">; length: number }> = ({ scene, layout, length }) => {
  switch (layout) {
    case "feature":
      return <FeatureScene scene={scene} />;
    case "screenshot":
      return <ScreenshotScene scene={scene} length={length} />;
    case "stat":
      return <StatScene scene={scene} />;
    case "chart":
      return <ChartScene scene={scene} />;
    case "quote":
      return <QuoteScene scene={scene} />;
    case "steps":
      return <StepsScene scene={scene} length={length} />;
    case "lottie":
      return <LottieScene scene={scene} />;
    case "changes":
      return <ChangesScene scene={scene} />;
    case "terminal":
      return <TerminalScene scene={scene} length={length} />;
    case "code":
      return <CodeScene scene={scene} length={length} />;
    case "kinetic":
      return <KineticScene scene={scene} length={length} />;
    case "video":
      return <VideoScene scene={scene} length={length} />;
    case "audiogram":
      return <AudiogramScene scene={scene} />;
    case "logo":
      return <LogoScene scene={scene} />;
    case "lowerthird":
      return <LowerThirdScene scene={scene} length={length} />;
    default:
      return <HeadlineScene scene={scene} />;
  }
};

// ---------------------------------------------------------------------------
// Cover and end card
// ---------------------------------------------------------------------------

/** Fully drawn at frame 0, so the first frame works as a thumbnail. */
export const Cover: React.FC<{ length: number }> = ({ length }) => {
  const { props, style, brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const push = interpolate(frame, [0, length], [1, 1.05]);
  return (
    <SafeArea style={{ alignItems: "center", justifyContent: "center" }}>
      <div style={{ margin: "auto", display: "flex", flexDirection: "column", alignItems: "center", gap: 44 * u, textAlign: "center", transform: `scale(${push})` }}>
        <Logo brand={brand} size={(portrait ? 96 : 80) * u} assetBase={props.assetBase} />
        <div
          style={{
            fontSize: (portrait ? 112 : 104) * u,
            lineHeight: 1.02,
            fontWeight: style.headingFont ? 700 : 900,
            fontFamily: style.headingFont || brand.fontFamily,
            letterSpacing: style.uppercase ? 2 : -2 * u,
            textTransform: style.uppercase ? "uppercase" : "none",
          }}
        >
          <GradientText brand={brand}>{props.title}</GradientText>
        </div>
        {props.subtitle ? <div style={{ fontSize: (portrait ? 50 : 44) * u, color: `${brand.text}cc`, fontWeight: 500, maxWidth: 1300 * u }}>{props.subtitle}</div> : null}
      </div>
    </SafeArea>
  );
};

export const EndCard: React.FC = () => {
  const { props, brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const s = spring({ frame, fps, config: { damping: 18, mass: 0.8 } });
  const line = interpolate(frame - 10, [0, 20], [0, 1], { ...clamp, easing: ease });
  return (
    <SafeArea style={{ alignItems: "center", justifyContent: "center" }}>
      <div style={{ margin: "auto", transform: `scale(${0.85 + s * 0.15})`, opacity: s, display: "flex", flexDirection: "column", alignItems: "center", gap: 48 * u }}>
        <Logo brand={brand} size={(portrait ? 130 : 110) * u} assetBase={props.assetBase} />
        {props.cta?.text ? (
          <div style={{ fontSize: (portrait ? 56 : 52) * u, fontWeight: 800, color: brand.background, background: gradient(brand), padding: `${26 * u}px ${56 * u}px`, borderRadius: 999, opacity: line, transform: `translateY(${(1 - line) * 30}px)`, textAlign: "center" }}>
            {props.cta.text}
          </div>
        ) : null}
        {props.cta?.url ? <div style={{ color: `${brand.text}cc`, fontSize: (portrait ? 40 : 36) * u, opacity: line }}>{props.cta.url}</div> : null}
      </div>
      {props.disclosure ? (
        <div style={{ position: "absolute", bottom: 0, left: 0, right: 0, textAlign: "center", color: `${brand.text}88`, fontSize: 26 * u }}>{props.disclosure}</div>
      ) : null}
    </SafeArea>
  );
};
