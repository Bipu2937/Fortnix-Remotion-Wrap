import React from "react";
import { AbsoluteFill, Img, OffthreadVideo, interpolate, spring, useCurrentFrame, useVideoConfig } from "remotion";
import { useAudioData, visualizeAudio } from "@remotion/media-utils";
import type { Scene, Word } from "./types";
import { Body, Heading, SafeArea, clamp, useCtx, useFrameInfo } from "./layouts";
import { Logo, XMark, ease, gradient, resolveAsset } from "./kit";
import { isRTL } from "./motion/text";

// ---------------------------------------------------------------------------
// Terminal session: commands type out, output appears line by line.

export const TerminalScene: React.FC<{ scene: Scene; length: number }> = ({ scene, length }) => {
  const { brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const lines = (scene.terminal?.lines ?? []).slice(0, 12);
  // Time budget: commands type at 30 characters a second, output lands at once.
  const cps = 30 / fps;
  let t = 14;
  const timed = lines.map((l) => {
    const start = t;
    const typeLen = l.cmd ? Math.ceil(l.cmd.length / cps) : 0;
    t += typeLen + (l.out ? 8 : 0) + 6;
    return { ...l, start, typeEnd: start + typeLen };
  });
  // Stretch or squeeze so the session ends a second before the scene does.
  const k = Math.min(1, (length - fps) / Math.max(1, t));
  const size = (portrait ? 30 : 28) * u;
  return (
    <SafeArea style={{ alignItems: "center" }}>
      <div style={{ margin: "auto 0", width: "100%", display: "flex", flexDirection: "column", gap: 36 * u }}>
        {scene.headline ? <Heading text={scene.headline} size={(portrait ? 76 : 64) * u} /> : null}
        <div style={{ borderRadius: 18 * u, overflow: "hidden", background: "#0d1117", boxShadow: `0 ${40 * u}px ${90 * u}px #00000088, 0 0 0 1px #ffffff1a` }}>
          <div style={{ height: 44 * u, display: "flex", alignItems: "center", gap: 10 * u, padding: `0 ${18 * u}px`, background: "#161b22" }}>
            {["#ff5f57", "#febc2e", "#28c840"].map((c) => (
              <div key={c} style={{ width: 13 * u, height: 13 * u, borderRadius: 7 * u, background: c }} />
            ))}
            <div style={{ marginLeft: 14 * u, color: "#8b949e", fontSize: 17 * u }}>{scene.terminal?.title ?? "terminal"}</div>
          </div>
          <div style={{ padding: 30 * u, fontFamily: "'JetBrains Mono', 'Fira Code', Menlo, Consolas, monospace", fontSize: size, lineHeight: 1.55, minHeight: (portrait ? 700 : 420) * u }}>
            {timed.map((l, i) => {
              const s = l.start * k;
              const e = l.typeEnd * k;
              if (frame < s) return null;
              const shown = l.cmd ? Math.min(l.cmd.length, Math.floor(((frame - s) / Math.max(1, e - s)) * l.cmd.length)) : 0;
              const typing = l.cmd && shown < l.cmd.length;
              const caret = Math.floor(frame / 15) % 2 === 0;
              return (
                <div key={i}>
                  {l.cmd !== undefined ? (
                    <div style={{ color: "#e6edf3", whiteSpace: "pre-wrap" }}>
                      <span style={{ color: brand.primary }}>$ </span>
                      {l.cmd.slice(0, shown)}
                      {typing || (i === timed.length - 1 && caret) ? <span style={{ background: "#e6edf3" }}> </span> : null}
                    </div>
                  ) : null}
                  {l.out && frame >= e + 6 * k ? <div style={{ color: "#8b949e", whiteSpace: "pre-wrap" }}>{l.out}</div> : null}
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </SafeArea>
  );
};

// ---------------------------------------------------------------------------
// Code walkthrough with a small built-in highlighter (no network, no WASM).

const KEYWORDS = new Set(
  (
    "const let var function return if else for while switch case break continue import export from default class extends new " +
    "await async try catch finally throw typeof instanceof in of interface type enum public private protected static readonly " +
    "def lambda pass yield with as None True False elif is not and or func package go defer chan map struct range select " +
    "fn let mut impl trait pub use mod match where self Self crate true false null undefined void echo then fi do done"
  ).split(" "),
);

type Tok = { t: string; c: string };

export const highlight = (line: string, lang: string, colours: Record<string, string>): Tok[] => {
  const out: Tok[] = [];
  const commentStart = lang === "python" || lang === "bash" || lang === "sh" || lang === "shell" || lang === "yaml" || lang === "ruby" ? "#" : "//";
  const re = /("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|`(?:[^`\\]|\\.)*`)|(\/\/.*$|#.*$)|(\b\d[\d_.]*\b)|([A-Za-z_$][\w$]*)|(\s+)|(.)/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(line))) {
    if (m[1]) out.push({ t: m[1], c: colours.string });
    else if (m[2]) {
      if (m[2].startsWith(commentStart)) {
        out.push({ t: m[2], c: colours.comment });
      } else {
        // Not a comment in this language: treat the first character as punctuation and carry on.
        out.push({ t: m[2][0], c: colours.punct });
        re.lastIndex = m.index + 1;
      }
    } else if (m[3]) out.push({ t: m[3], c: colours.number });
    else if (m[4]) {
      const next = line.slice(re.lastIndex).trimStart()[0];
      out.push({ t: m[4], c: KEYWORDS.has(m[4]) ? colours.keyword : next === "(" ? colours.fn : /^[A-Z]/.test(m[4]) ? colours.type : colours.text });
    } else out.push({ t: m[5] ?? m[6], c: m[5] ? colours.text : colours.punct });
  }
  return out;
};

export const CodeScene: React.FC<{ scene: Scene; length: number }> = ({ scene, length }) => {
  const { brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const code = (scene.code?.code ?? "").replace(/\t/g, "  ").split("\n").slice(0, portrait ? 22 : 16);
  const hl = new Set(scene.code?.highlight ?? []);
  const lang = (scene.code?.language ?? "").toLowerCase();
  const colours = { keyword: "#ff7b72", string: "#a5d6ff", comment: "#8b949e", number: "#79c0ff", fn: "#d2a8ff", type: "#ffa657", text: "#e6edf3", punct: "#c9d1d9" };
  const reveal = Math.max(1, (length * 0.45) / Math.max(1, code.length));
  // After the code is in, the highlighted lines light up and the rest dims.
  const focus = interpolate(frame, [length * 0.5, length * 0.6], [0, 1], { ...clamp, easing: ease });
  const size = (portrait ? 26 : 26) * u;
  return (
    <SafeArea style={{ alignItems: "center" }}>
      <div style={{ margin: "auto 0", width: "100%", display: "flex", flexDirection: portrait ? "column" : "row", gap: 50 * u, alignItems: portrait ? "stretch" : "center" }}>
        <div style={{ flex: portrait ? undefined : 0.8, display: "flex", flexDirection: "column", gap: 24 * u }}>
          <Heading text={scene.headline} size={(portrait ? 76 : 64) * u} />
          {scene.body ? <Body text={scene.body} size={(portrait ? 40 : 34) * u} /> : null}
        </div>
        <div style={{ flex: 1.4, borderRadius: 18 * u, overflow: "hidden", background: "#0d1117", boxShadow: `0 ${40 * u}px ${90 * u}px #00000088, 0 0 0 1px #ffffff1a` }}>
          <div style={{ height: 44 * u, display: "flex", alignItems: "center", padding: `0 ${20 * u}px`, background: "#161b22", color: "#8b949e", fontSize: 17 * u, gap: 12 * u }}>
            <div style={{ width: 10 * u, height: 10 * u, borderRadius: 5 * u, background: gradient(brand) }} />
            {scene.code?.filename ?? lang}
          </div>
          <div style={{ padding: `${24 * u}px ${26 * u}px`, fontFamily: "'JetBrains Mono', 'Fira Code', Menlo, Consolas, monospace", fontSize: size, lineHeight: 1.6 }}>
            {code.map((line, i) => {
              const p = interpolate(frame - 10 - i * reveal, [0, 10], [0, 1], { ...clamp, easing: ease });
              const lit = hl.has(i + 1);
              const dim = hl.size ? (lit ? 1 : 1 - focus * 0.6) : 1;
              return (
                <div key={i} style={{ display: "flex", opacity: p * dim, transform: `translateX(${(1 - p) * 20}px)`, background: lit ? `rgba(20, 224, 200, ${0.12 * focus})` : undefined, borderLeft: `${4 * u}px solid ${lit ? `rgba(20,224,200,${focus})` : "transparent"}`, paddingLeft: 10 * u }}>
                  <span style={{ width: 44 * u, color: "#484f58", flex: "0 0 auto" }}>{i + 1}</span>
                  <span style={{ whiteSpace: "pre" }}>
                    {highlight(line, lang, colours).map((tk, j) => (
                      <span key={j} style={{ color: tk.c }}>
                        {tk.t}
                      </span>
                    ))}
                  </span>
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </SafeArea>
  );
};

// ---------------------------------------------------------------------------
// Kinetic typography: a run of short phrases, each slamming in and morphing out.

export const KineticScene: React.FC<{ scene: Scene; length: number }> = ({ scene, length }) => {
  const { brand, style } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const phrases = [scene.headline, ...(scene.bullets ?? [])].filter(Boolean).slice(0, 7);
  const each = length / phrases.length;
  const i = Math.min(phrases.length - 1, Math.floor(frame / each));
  const local = frame - i * each;
  const inP = spring({ frame: local, fps, config: { damping: 13, mass: 0.7 } });
  const out = interpolate(local, [each - 8, each], [0, 1], clamp);
  const last = i === phrases.length - 1;
  const t = phrases[i];
  const big = (portrait ? 150 : 150) * u * Math.max(0.45, Math.min(1, 14 / Math.max(6, t.length)));
  return (
    <AbsoluteFill style={{ alignItems: "center", justifyContent: "center", padding: 80 * u }}>
      <div
        style={{
          fontSize: big,
          lineHeight: 1,
          fontWeight: 900,
          textAlign: "center",
          letterSpacing: -big * 0.03,
          fontFamily: style.headingFont || brand.fontFamily,
          textTransform: style.uppercase ? "uppercase" : "none",
          direction: isRTL(t) ? "rtl" : undefined,
          opacity: last ? inP : inP * (1 - out),
          filter: `blur(${last ? 0 : out * 18}px)`,
          transform: `scale(${(0.6 + inP * 0.4) * (last ? 1 : 1 + out * 0.25)}) translateY(${(1 - inP) * 40}px)`,
          color: i % 2 === 0 ? brand.text : "transparent",
          backgroundImage: i % 2 === 1 ? gradient(brand, 100) : undefined,
          WebkitBackgroundClip: i % 2 === 1 ? "text" : undefined,
          backgroundClip: i % 2 === 1 ? "text" : undefined,
        }}
      >
        {t}
      </div>
    </AbsoluteFill>
  );
};

// ---------------------------------------------------------------------------
// B-roll: an uploaded clip fills the frame, with the text on a scrim.

export const VideoScene: React.FC<{ scene: Scene; length: number }> = ({ scene, length }) => {
  const { props, brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const src = resolveAsset(scene.video, props.assetBase);
  const zoom = interpolate(frame, [0, length], [1.04, 1.12]);
  return (
    <AbsoluteFill>
      {src ? <OffthreadVideo src={src} muted style={{ width: "100%", height: "100%", objectFit: "cover", transform: `scale(${zoom})` }} /> : null}
      {scene.headline || scene.body ? (
        <>
          <AbsoluteFill style={{ background: `linear-gradient(${portrait ? 180 : 90}deg, ${brand.background}ee 0%, ${brand.background}66 55%, transparent 100%)` }} />
          <SafeArea style={{ alignItems: portrait ? "flex-end" : "center" }}>
            <div style={{ marginTop: "auto", marginBottom: portrait ? 0 : "auto", maxWidth: portrait ? "100%" : "55%", display: "flex", flexDirection: "column", gap: 24 * u }}>
              {scene.headline ? <Heading text={scene.headline} size={(portrait ? 96 : 84) * u} gradientText /> : null}
              {scene.body ? <Body text={scene.body} size={(portrait ? 44 : 38) * u} /> : null}
            </div>
          </SafeArea>
        </>
      ) : null}
    </AbsoluteFill>
  );
};

// ---------------------------------------------------------------------------
// Audiogram: the music (or voice) drawn as live bars.

const N_BARS = 64;

const Bars: React.FC<{ vals: number[] }> = ({ vals }) => {
  const { brand } = useCtx();
  const { u, portrait, width } = useFrameInfo();
  const barW = (width * (portrait ? 0.8 : 0.7)) / N_BARS;
  const maxH = (portrait ? 360 : 300) * u;
  return (
    <div style={{ display: "flex", alignItems: "center", gap: barW * 0.3, height: maxH }}>
      {vals.map((v, i) => {
        const h = Math.max(6 * u, Math.min(1, v * 4) * maxH);
        return <div key={i} style={{ width: barW * 0.7, height: h, borderRadius: barW, background: gradient(brand, 180) }} />;
      })}
    </div>
  );
};

/** Only mounted when there is a file, because loading audio data waits for it. */
const LiveBars: React.FC<{ src: string }> = ({ src }) => {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const data = useAudioData(src);
  const vals = data ? visualizeAudio({ audioData: data, frame, fps, numberOfSamples: N_BARS, optimizeFor: "speed" }) : new Array(N_BARS).fill(0);
  return <Bars vals={vals} />;
};

export const AudiogramScene: React.FC<{ scene: Scene }> = ({ scene }) => {
  const { props, brand } = useCtx();
  const { u, portrait } = useFrameInfo();
  const frame = useCurrentFrame();
  const src = resolveAsset(props.audio?.voice ?? props.audio?.music, props.assetBase);
  const idle = Array.from({ length: N_BARS }, (_, i) => (Math.sin(frame / 6 + i / 3) + 1) / 6);
  return (
    <SafeArea style={{ alignItems: "center", justifyContent: "center" }}>
      <div style={{ margin: "auto", display: "flex", flexDirection: "column", alignItems: "center", gap: 50 * u }}>
        <Logo brand={brand} size={80 * u} assetBase={props.assetBase} />
        <Heading text={scene.headline} size={(portrait ? 84 : 72) * u} align="center" gradientText />
        {src ? <LiveBars src={src} /> : <Bars vals={idle} />}
        {scene.body ? <Body text={scene.body} size={(portrait ? 42 : 36) * u} align="center" /> : null}
      </div>
    </SafeArea>
  );
};

// ---------------------------------------------------------------------------
// Logo sting: the mark assembles, flashes, and the name writes on.

export const LogoScene: React.FC<{ scene: Scene }> = ({ scene }) => {
  const { props, brand } = useCtx();
  const { u } = useFrameInfo();
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const src = resolveAsset(brand.logo, props.assetBase);
  const s = spring({ frame: frame - 4, fps, config: { damping: 10, mass: 0.8, stiffness: 120 } });
  const spin = interpolate(frame, [0, 24], [-90, 0], { ...clamp, easing: ease });
  const flash = interpolate(frame, [18, 24, 36], [0, 0.9, 0], clamp);
  const name = interpolate(frame, [22, 40], [0, 1], { ...clamp, easing: ease });
  const ring = interpolate(frame, [16, 46], [0, 1], { ...clamp, easing: ease });
  const size = 220 * u;
  const text = scene.headline || brand.name;
  return (
    <AbsoluteFill style={{ alignItems: "center", justifyContent: "center" }}>
      <div style={{ position: "relative", display: "flex", flexDirection: "column", alignItems: "center", gap: 40 * u }}>
        <div style={{ position: "absolute", top: size / 2, left: "50%", width: size * 3 * ring, height: size * 3 * ring, marginLeft: (-size * 3 * ring) / 2, marginTop: (-size * 3 * ring) / 2, borderRadius: "50%", border: `${3 * u}px solid ${brand.primary}`, opacity: 1 - ring }} />
        <div style={{ transform: `scale(${s}) rotate(${spin}deg)`, filter: `drop-shadow(0 0 ${40 * u * flash}px ${brand.primary})` }}>
          {src ? <Img src={src} style={{ height: size, width: "auto" }} /> : <XMark brand={brand} size={size} />}
        </div>
        <div style={{ fontSize: 96 * u, fontWeight: 900, letterSpacing: -2 * u, color: brand.text, clipPath: `inset(0 ${(1 - name) * 100}% 0 0)` }}>{text}</div>
        {scene.body ? <div style={{ fontSize: 40 * u, color: `${brand.text}bb`, opacity: interpolate(frame, [36, 50], [0, 1], clamp) }}>{scene.body}</div> : null}
      </div>
      <AbsoluteFill style={{ background: brand.text, opacity: flash * 0.15, pointerEvents: "none" }} />
    </AbsoluteFill>
  );
};

// ---------------------------------------------------------------------------
// Lower third: name and role bar for interviews and talking-head footage.
// Rendered on a transparent background as ProRes 4444 or WebM to lay over video.

export const LowerThirdScene: React.FC<{ scene: Scene; length: number }> = ({ scene, length }) => {
  const { brand } = useCtx();
  const { u, portrait, height, width } = useFrameInfo();
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const inP = spring({ frame: frame - 2, fps, config: { damping: 16 } });
  const outP = interpolate(frame, [length - 12, length - 2], [0, 1], clamp);
  const bar = interpolate(frame, [0, 14], [0, 1], { ...clamp, easing: ease });
  const x = portrait ? width * 0.08 : width * 0.07;
  return (
    <AbsoluteFill>
      <div style={{ position: "absolute", left: x, bottom: portrait ? height * 0.24 : height * 0.12, transform: `translateX(${(1 - inP) * -60 - outP * 60}px)`, opacity: Math.min(inP, 1 - outP) }}>
        <div style={{ display: "flex", alignItems: "stretch", gap: 18 * u }}>
          <div style={{ width: 10 * u, borderRadius: 6 * u, background: gradient(brand, 180), transform: `scaleY(${bar})`, transformOrigin: "bottom" }} />
          <div style={{ background: `${brand.background}e6`, padding: `${18 * u}px ${30 * u}px`, borderRadius: 12 * u, boxShadow: `0 ${20 * u}px ${40 * u}px #00000055` }}>
            <div style={{ fontSize: 54 * u, fontWeight: 900, color: brand.text, letterSpacing: -1 }}>{scene.headline}</div>
            {scene.body ? <div style={{ fontSize: 32 * u, color: brand.primary, fontWeight: 600, marginTop: 4 * u }}>{scene.body}</div> : null}
          </div>
        </div>
      </div>
    </AbsoluteFill>
  );
};

// ---------------------------------------------------------------------------
// Word-by-word captions for the voice-over (TikTok style).

const estimateWords = (text: string, seconds: number): Word[] => {
  const ws = text.split(/\s+/).filter(Boolean);
  const total = ws.reduce((a, w) => a + w.length + 2, 0);
  let t = 0.3;
  const span = Math.max(0.5, seconds - 0.6);
  return ws.map((w) => {
    const d = ((w.length + 2) / total) * span;
    const out = { w, start: t, end: t + d };
    t += d;
    return out;
  });
};

export const Captions: React.FC<{ scene: Scene; length: number }> = ({ scene, length }) => {
  const { brand } = useCtx();
  const { u, portrait, height } = useFrameInfo();
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();
  const text = scene.voiceover;
  if (!text) return null;
  const words = scene.narration?.words?.length ? scene.narration.words : estimateWords(text, length / fps);
  const now = frame / fps;
  // Show three or four words at a time, the spoken one highlighted.
  const idx = Math.max(0, words.findIndex((w) => now < w.end));
  const cur = idx === -1 ? words.length - 1 : idx;
  const group = Math.floor(cur / 4) * 4;
  const chunk = words.slice(group, group + 4);
  if (!chunk.length || now < words[0].start - 0.1) return null;
  return (
    <AbsoluteFill style={{ pointerEvents: "none" }}>
      <div style={{ position: "absolute", left: "6%", right: "6%", bottom: portrait ? height * 0.24 : height * 0.08, display: "flex", justifyContent: "center", flexWrap: "wrap", gap: `0 ${18 * u}px`, direction: isRTL(text) ? "rtl" : undefined }}>
        {chunk.map((w, i) => {
          const active = group + i === cur;
          const pop = active ? spring({ frame: frame - Math.round(w.start * fps), fps, config: { damping: 12 } }) : 1;
          return (
            <span
              key={i}
              style={{
                fontSize: (portrait ? 74 : 56) * u,
                fontWeight: 900,
                color: active ? brand.background : brand.text,
                background: active ? brand.primary : "transparent",
                padding: `0 ${10 * u}px`,
                borderRadius: 10 * u,
                transform: `scale(${0.9 + pop * 0.1})`,
                textShadow: active ? "none" : `0 ${4 * u}px ${14 * u}px #000000cc`,
                WebkitTextStroke: active ? undefined : `${1.5 * u}px #000000aa`,
              }}
            >
              {w.w}
            </span>
          );
        })}
      </div>
    </AbsoluteFill>
  );
};

// ---------------------------------------------------------------------------
// Exit choreography and one-take camera drift around every scene.

export const SceneMotion: React.FC<{ length: number; drift: "static" | "drift" | "push"; children: React.ReactNode; index: number }> = ({ length, drift, children, index }) => {
  const frame = useCurrentFrame();
  // Exits are quicker than entrances (8 frames against 16) and clear the frame before the cut.
  const out = interpolate(frame, [length - 14, length - 6], [0, 1], { ...clamp, easing: ease });
  const p = frame / Math.max(1, length);
  const dir = index % 2 === 0 ? 1 : -1;
  const move =
    drift === "push" ? `scale(${1 + p * 0.05})` : drift === "drift" ? `translate(${dir * (p - 0.5) * 1.2}%, ${(0.5 - p) * 0.8}%) scale(${1.01 + p * 0.02})` : "none";
  return (
    <AbsoluteFill style={{ transform: `${move} translateY(${-out * 24}px)`, opacity: 1 - out * 0.9 }}>
      {children}
    </AbsoluteFill>
  );
};

