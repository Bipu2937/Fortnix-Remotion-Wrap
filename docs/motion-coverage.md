# Motion design coverage

The owner shared a research report on making motion graphics with Claude and asked that the app do what it
describes. This page lists each capability from that report and where it lives in the app, then what is not
built and why.

## Built

| From the report | In the app |
|---|---|
| Remotion as the engine, props-driven templates, one composition per video type | One scene engine (`renderer/src/engine.tsx`) behind twelve kinds. |
| Claude plans from your own material | Planner in `server/internal/planner`; Claude API, Claude Code CLI or offline. |
| Skills and project instructions for Claude Code | `CLAUDE.md` and `.claude/skills/fortnix-motion/SKILL.md`, now with a pre-production checklist and ten craft rules. |
| MCP so an agent can drive the tool | `fnx mcp`: plan, edit, storyboard, visual check, fix, voice-over, approve, render, publish, check_plan. |
| Easing, never linear; 2 or 3 properties per entrance; stagger | `renderer/src/motion/text.tsx`, `layouts.tsx`. |
| Exits faster than entrances | `SceneMotion` in `renderer/src/scenes2.tsx`. |
| Continuous camera for a one-take feel, parallax | `style.camera` (drift, push), scene camera `parallax`. |
| Layer stack: background, content, grade, grain, vignette | `renderer/src/motion/atmosphere.tsx`; light leaks too. |
| Colour grading | `style.grade`: filmic, warm, cool, mono, vivid. |
| Kinetic typography, squash and stretch, glitch, wave | `kinetic` layout; text motions `bounce`, `glitch`, `wave`. |
| 3D-looking type | `style.titleEffect`: extrude, glow, outline, gradient. |
| Gradient mesh and dot backgrounds | `background`: `mesh`, `dots`. |
| Glitch transition | `transition: glitch`. |
| Device mockups | `scene.device`: browser, laptop, phone. |
| Terminal and code walkthroughs for developer products | `terminal` and `code` layouts; `demo` kind; commands and code are checked against the docs. |
| Data visualisation | Bar, line and donut charts; stat counters. |
| B-roll | `video` layout (`asset:clip.mp4`) behind text. |
| Logo animation, lower thirds | `logo` and `lowerthird` kinds. |
| Audio-reactive visuals | `audiogram` kind with live bars from the audio. |
| Beat sync | `style.beatSync`: scene cuts snap to detected beats of `audio.music`. |
| Voice-over and word-level captions | ElevenLabs with timestamps (your key), `style.captions`. |
| Lottie and dotLottie | `lottie` layout; `.lottie` uploads unpacked to JSON. |
| Safe zones per platform, 16:9, 9:16, 1:1, 4:5 | `SafeArea` and the four formats. |
| Right-to-left languages | Detected per line; laid out right to left with word-level motion. |
| Render, inspect, fix loop | Storyboard frames, Claude vision check, Fix re-plan (`server/internal/pipeline/studio.go`). |
| Delivery formats: high-quality H.264, transparent ProRes 4444 and WebM, GIF | `output`: mp4, prores, webm, gif. |
| Automation, webhooks, posting | API, signed webhooks, Facebook, Instagram, YouTube, TikTok, webhook accounts. |

## Not built, and why

| From the report | Why not |
|---|---|
| After Effects, Blender, DaVinci Resolve, Premiere through MCP bridges | They are desktop apps on the user's own machine with their own licences; a self-hosted server cannot drive them. Use the WebM or ProRes export and finish in them. |
| AI avatars, lip-sync, "claymation" or style-transfer restyles | Paid third-party video services, each needing the user's own account and terms. Could be added as bring-your-own integrations later. |
| Manim, Motion Canvas, HyperFrames, Theatre.js, Rive as engines | Each is a separate renderer. The app stays on one engine (Remotion) so every style works in every kind. Lottie covers designer-made animation. |
| 3D scenes (Three.js), globes and maps, physics, character rigs | Heavy WebGL work that the headless renderer in CI cannot check yet, and maps need tile tokens from a paid provider. |
| Shader (GL) transitions | Need WebGL in the renderer; CSS transitions cover the same looks for now. |
| Bar-race charts and other long data stories | Possible later; needs a timeline data format beyond a few values. |
| Analysing any video to copy its style | Would mean downloading and studying other people's videos; not something to automate. |
| 60 fps output | Every template is timed at 30 fps; changing it means retiming all motion. |
| Free local text-to-speech | No good open model ships in this stack yet; upload a voice file or use ElevenLabs. |

What has only been checked in CI and not against real services: ElevenLabs voice-over, the Claude vision check,
and posting to each social network all need the owner's own keys and accounts.
