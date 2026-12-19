import React from "react";
import { AbsoluteFill, interpolate } from "remotion";
import type { TransitionPresentation, TransitionPresentationComponentProps } from "@remotion/transitions";
import { fade } from "@remotion/transitions/fade";
import { slide } from "@remotion/transitions/slide";
import { wipe } from "@remotion/transitions/wipe";
import { flip } from "@remotion/transitions/flip";
import { cube } from "@remotion/transitions/cube";
import { clockWipe } from "@remotion/transitions/clock-wipe";
import { iris } from "@remotion/transitions/iris";
import { pushCut } from "@remotion/transitions/push-cut";
import type { Transition } from "../types";

type ZoomProps = Record<string, never>;

const ZoomPresentation: React.FC<TransitionPresentationComponentProps<ZoomProps>> = ({
  children,
  presentationDirection,
  presentationProgress,
}) => {
  const p = presentationProgress;
  const entering = presentationDirection === "entering";
  const scale = entering ? interpolate(p, [0, 1], [0.86, 1]) : interpolate(p, [0, 1], [1, 1.18]);
  const opacity = entering ? interpolate(p, [0, 0.6], [0, 1], { extrapolateRight: "clamp" }) : interpolate(p, [0.3, 1], [1, 0], { extrapolateLeft: "clamp" });
  const blur = entering ? (1 - p) * 10 : p * 10;
  return <AbsoluteFill style={{ transform: `scale(${scale})`, opacity, filter: `blur(${blur}px)` }}>{children}</AbsoluteFill>;
};

const zoom = (): TransitionPresentation<ZoomProps> => ({ component: ZoomPresentation, props: {} as ZoomProps });

/** RGB-split glitch cut: the outgoing scene tears and jumps, the incoming one snaps in. */
const GlitchPresentation: React.FC<TransitionPresentationComponentProps<ZoomProps>> = ({ children, presentationDirection, presentationProgress }) => {
  const p = presentationProgress;
  const entering = presentationDirection === "entering";
  const strength = entering ? 1 - p : p;
  const step = Math.floor(p * 8);
  const dx = (Math.sin(step * 91.7) * 40) * strength;
  const visible = entering ? p > 0.45 : p < 0.55;
  return (
    <AbsoluteFill style={{ opacity: visible ? 1 : 0, transform: `translateX(${dx}px)`, filter: `drop-shadow(${8 * strength}px 0 0 #ff2a6d) drop-shadow(${-8 * strength}px 0 0 #05d9e8)`,
      clipPath: strength > 0.2 ? `inset(${(step * 13) % 40}% 0 ${(step * 7) % 30}% 0)` : undefined }}>
      {children}
    </AbsoluteFill>
  );
};

const glitch = (): TransitionPresentation<ZoomProps> => ({ component: GlitchPresentation, props: {} as ZoomProps });

/** Transition between scene `index` and the next one. Directions alternate so a video does not feel repetitive. */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const presentationFor = (t: Transition, index: number, width: number, height: number): TransitionPresentation<any> | null => {
  const dirs = ["from-right", "from-bottom", "from-left", "from-top"] as const;
  const d = dirs[index % dirs.length];
  switch (t) {
    case "none":
      return null;
    case "fade":
      return fade();
    case "slide":
      return slide({ direction: d });
    case "wipe":
      return wipe({ direction: d });
    case "flip":
      return flip({ direction: d });
    case "cube":
      return cube({ direction: d });
    case "clock":
      return clockWipe({ width, height });
    case "iris":
      return iris({ width, height });
    case "push":
      return pushCut();
    case "zoom":
      return zoom();
    case "glitch":
      return glitch();
    default:
      return fade();
  }
};

/** Frames each transition takes. */
export const transitionFrames = (t: Transition) => (t === "none" ? 0 : t === "glitch" ? 10 : t === "clock" || t === "iris" || t === "cube" ? 22 : 16);
