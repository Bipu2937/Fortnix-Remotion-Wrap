#!/usr/bin/env node
// Render a plan to a video with Remotion.
//
//   node scripts/render.mjs --plan plan.json --out out.mp4 [--assets DIR]
//                           [--thumb cover.jpg] [--browser PATH] [--concurrency N]
//   node scripts/render.mjs --bundle-only
//
// plan.json is { "kind": "<kind>", "props": {...} }; kinds: flythrough reel spotlight release promo howto stats quote.
// --scale 0.5 renders smaller; --stills DIR writes six JPEG frames instead of a video;
// --storyboard DIR writes one frame from the middle of each part (cover, each scene, end card);
// FNX_RENDER_CONCURRENCY sets how many frames render at once. On phones and other low-memory
// machines (FNX_LOW_MEMORY=1, Termux, or under 6 GB of RAM) it renders one frame at a time with
// smaller caches, and if Chrome still runs out of memory it tries again more gently.
// --output mp4|webm|gif|prores|preview picks the file type; --clip A-B renders seconds A to B,
// and --clip cut:N:SECONDS renders SECONDS around the Nth cut (0.8 s before it); --extra DIR serves files named "video:NAME".
// (see docs/plan-schema.md). Files named "asset:NAME" in the props are served
// from --assets. Progress is printed as JSON lines on stdout so the Go server
// and the Rust CLI can follow it:
//   {"event":"progress","progress":0.42}
//   {"event":"done","out":"/abs/out.mp4","frames":540,"seconds":18}
//   {"event":"error","message":"..."}

import { createHash } from "node:crypto";
import { createReadStream, existsSync, mkdirSync, readFileSync, readdirSync, statSync, statfsSync, writeFileSync, writeSync } from "node:fs";
import { freemem, tmpdir, totalmem } from "node:os";
import { createServer } from "node:http";
import { basename, extname, join, resolve, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, "..");
const KINDS = new Set(["flythrough", "reel", "spotlight", "release", "promo", "howto", "stats", "quote", "demo", "logo", "lowerthird", "audiogram"]);

// Output types. prores and webm keep a transparent background (for overlays such as lower thirds).
const OUTPUTS = {
  mp4: { codec: "h264", crf: 17 },
  webm: { codec: "vp9", crf: 28, imageFormat: "png", pixelFormat: "yuva420p" },
  gif: { codec: "gif", everyNthFrame: 2 },
  prores: { codec: "prores", proResProfile: "4444", imageFormat: "png", pixelFormat: "yuva444p10le" },
  // Small looping clips for the app's pickers.
  preview: { codec: "vp8", crf: 38, imageFormat: "jpeg", jpegQuality: 75, muted: true },
};

// Written straight to the file descriptor, so nothing is lost when an error ends the process.
const emit = (obj) => writeSync(1, JSON.stringify(obj) + "\n");
const fail = (message) => {
  emit({ event: "error", message });
  process.exit(1);
};

process.on("uncaughtException", (e) => fail(e?.message ?? String(e)));
process.on("unhandledRejection", (e) => fail(e?.message ?? String(e)));

const args = {};
const argv = process.argv.slice(2);
for (let i = 0; i < argv.length; i++) {
  const a = argv[i];
  if (!a.startsWith("--")) continue;
  const key = a.slice(2);
  const next = argv[i + 1];
  if (next === undefined || next.startsWith("--")) args[key] = true;
  else {
    args[key] = next;
    i++;
  }
}

// ---------------------------------------------------------------------------
// Bundle once, reuse until the template sources change.
// ---------------------------------------------------------------------------

const hashDir = (dir, h) => {
  for (const name of readdirSync(dir).sort()) {
    const p = join(dir, name);
    const st = statSync(p);
    if (st.isDirectory()) hashDir(p, h);
    else {
      h.update(p.slice(root.length));
      h.update(readFileSync(p));
    }
  }
};

const ensureBundle = async () => {
  const h = createHash("sha256");
  hashDir(join(root, "src"), h);
  h.update(readFileSync(join(root, "package.json")));
  const key = h.digest("hex").slice(0, 16);
  const outDir = join(root, ".bundle", key);
  if (existsSync(join(outDir, "index.html"))) return outDir;
  const { bundle } = await import("@remotion/bundler");
  emit({ event: "bundling" });
  mkdirSync(join(root, ".bundle"), { recursive: true });
  await bundle({ entryPoint: join(root, "src", "index.ts"), outDir, publicDir: join(root, "public") });
  return outDir;
};

// ---------------------------------------------------------------------------
// Serve the project's uploaded files to the headless browser.
// ---------------------------------------------------------------------------

const MIME = {
  ".json": "application/json",
  ".png": "image/png",
  ".jpg": "image/jpeg",
  ".jpeg": "image/jpeg",
  ".webp": "image/webp",
  ".gif": "image/gif",
  ".svg": "image/svg+xml",
  ".mp3": "audio/mpeg",
  ".wav": "audio/wav",
  ".m4a": "audio/mp4",
  ".ogg": "audio/ogg",
  ".mp4": "video/mp4",
  ".webm": "video/webm",
};

// Serves the project's assets at / and, with --extra, the video's own files
// (such as its voice-over) at /_v/. Paths cannot leave either folder.
const serveAssets = (dir, extraDir) =>
  new Promise((ok) => {
    const assetsBase = dir ? resolve(dir) : null;
    const extraBase = extraDir ? resolve(extraDir) : null;
    const server = createServer((req, res) => {
      let name = decodeURIComponent((req.url ?? "/").split("?")[0].replace(/^\/+/, ""));
      let base = assetsBase;
      if (name.startsWith("_v/")) {
        base = extraBase;
        name = name.slice(3);
      }
      // CORS on every answer, so a missing file reads as a 404 in the browser, not as a CORS error.
      const cors = { "Access-Control-Allow-Origin": "*" };
      if (!base) {
        res.writeHead(404, cors).end();
        return;
      }
      const file = resolve(base, name);
      if (!file.startsWith(base + "/") || !existsSync(file) || !statSync(file).isFile()) {
        console.error(`asset not found: ${name}`);
        res.writeHead(404, cors).end();
        return;
      }
      res.writeHead(200, {
        "Content-Type": MIME[extname(file).toLowerCase()] ?? "application/octet-stream",
        "Access-Control-Allow-Origin": "*",
      });
      createReadStream(file).pipe(res);
    });
    server.listen(0, "127.0.0.1", () => ok(server));
  });

// ---------------------------------------------------------------------------

const main = async () => {
  const serveUrl = await ensureBundle();
  if (args["bundle-only"]) {
    emit({ event: "bundled", dir: serveUrl });
    return;
  }
  if (!args.plan || (!args.out && !args.stills && !args.storyboard)) fail("usage: render.mjs --plan plan.json --out out.mp4 [--assets DIR]");

  let plan;
  try {
    plan = JSON.parse(readFileSync(resolve(String(args.plan)), "utf8"));
  } catch (e) {
    fail(`could not read plan: ${e.message}`);
  }
  const kind = String(args.kind ?? plan.kind ?? "");
  if (!KINDS.has(kind)) fail(`unknown kind "${kind}", expected one of ${[...KINDS].join(", ")}`);
  const inputProps = { ...(plan.props ?? {}), kind };
  if (args.format) inputProps.format = String(args.format);

  let server;
  if (args.assets || args.extra) {
    server = await serveAssets(args.assets ? String(args.assets) : null, args.extra ? String(args.extra) : null);
    inputProps.assetBase = `http://127.0.0.1:${server.address().port}`;
  }

  // Remotion and Chrome keep frames in the temp folder. Make sure it has room, or move it next
  // to the output, before either starts (both read TMPDIR when they need it).
  const outDir = dirname(resolve(String(args.out ?? args.stills ?? args.storyboard ?? "out.mp4")));
  const freeIn = (dir) => {
    try {
      const st = statfsSync(dir);
      return st.bavail * st.bsize;
    } catch {
      return Infinity;
    }
  };
  const GB = 1024 ** 3;
  if (freeIn(tmpdir()) < 1.5 * GB) {
    const alt = join(outDir, ".render-tmp");
    mkdirSync(alt, { recursive: true });
    if (freeIn(alt) > freeIn(tmpdir())) {
      process.env.TMPDIR = alt;
      emit({ event: "note", message: `temp folder was nearly full; using ${alt}` });
    }
  }
  if (freeIn(tmpdir()) < 0.5 * GB) {
    fail(`Not enough free storage to render: ${(freeIn(tmpdir()) / GB).toFixed(1)} GB left in ${tmpdir()}. Free up at least 1 GB and try again.`);
  }

  const lowMemory = process.env.FNX_LOW_MEMORY === "1" || !!process.env.TERMUX_VERSION || /com\.termux/.test(process.env.PREFIX ?? "") ||
    !!process.env.FNX_TERMUX || totalmem() < 6 * GB || freemem() < 1.5 * GB;
  if (lowMemory) emit({ event: "note", message: "low-memory mode: one frame at a time, smaller caches" });

  const { ensureBrowser, renderMedia, renderStill, selectComposition } = await import("@remotion/renderer");
  const browserExecutable = args.browser ?? process.env.REMOTION_BROWSER_EXECUTABLE ?? null;
  try {
    await ensureBrowser({ browserExecutable });
  } catch (e) {
    fail(
      `no headless browser: ${e?.message ?? e}. Run "npx remotion browser ensure" in renderer/ on a machine that can reach remotion.media, ` +
        "or set REMOTION_BROWSER_EXECUTABLE to a Chrome Headless Shell binary.",
    );
  }
  const common = {
    serveUrl,
    inputProps,
    browserExecutable,
    chromiumOptions: { gl: "swangle" },
    logLevel: "error",
  };
  try {
    const composition = await selectComposition({ ...common, id: kind });
    const out = resolve(String(args.out ?? "out.mp4"));
    if (!args.stills) mkdirSync(dirname(out), { recursive: true });
    if (args.thumb) {
      // Frame 0 is the finished cover.
      await renderStill({ ...common, composition, output: resolve(String(args.thumb)), frame: 0, imageFormat: "jpeg", jpegQuality: 85 });
      emit({ event: "thumb", out: resolve(String(args.thumb)) });
    }
    const scale = args.scale ? Number(args.scale) : 1;
    if (args.storyboard) {
      const dir = resolve(String(args.storyboard));
      mkdirSync(dir, { recursive: true });
      const frames = composition.props.storyboard ?? [];
      const list = [];
      for (let i = 0; i < frames.length; i++) {
        const output = join(dir, `${String(i).padStart(2, "0")}.jpg`);
        await renderStill({ ...common, composition, output, frame: frames[i].frame, imageFormat: "jpeg", jpegQuality: 80, scale: args.scale ? Number(args.scale) : 0.5 });
        list.push({ file: `${String(i).padStart(2, "0")}.jpg`, frame: frames[i].frame, label: frames[i].label, seconds: frames[i].frame / composition.fps });
        emit({ event: "still", out: output, frame: frames[i].frame });
      }
      writeFileSync(join(dir, "storyboard.json"), JSON.stringify({ fps: composition.fps, frames: composition.durationInFrames, width: composition.width, height: composition.height, shots: list }));
      emit({ event: "done", out: dir, frames: composition.durationInFrames, seconds: composition.durationInFrames / composition.fps });
      return;
    }
    if (args.stills) {
      mkdirSync(resolve(String(args.stills)), { recursive: true });
      const n = composition.durationInFrames;
      for (let i = 0; i < 6; i++) {
        const frame = Math.min(n - 1, Math.round(((i + 0.5) / 6) * n));
        const stem = basename(String(args.plan)).replace(/\.json$/, "").replace(/^plan\./, "") || kind;
        const output = resolve(String(args.stills), `${stem}-${String(i).padStart(2, "0")}.jpg`);
        await renderStill({ ...common, composition, output, frame, imageFormat: "jpeg", jpegQuality: 80, scale });
        emit({ event: "still", out: output, frame });
      }
      emit({ event: "done", out: resolve(String(args.stills)), frames: n, seconds: n / composition.fps });
      return;
    }
    const kindOut = String(args.output ?? "mp4");
    const outCfg = OUTPUTS[kindOut];
    if (!outCfg) fail(`unknown output "${kindOut}", expected ${Object.keys(OUTPUTS).join(", ")}`);
    let frameRange = null;
    if (args.clip) {
      const spec = String(args.clip);
      const n = composition.durationInFrames;
      const fps = composition.fps;
      const m = /^cut:(\d+):([\d.]+)(?::([\d.]+))?$/.exec(spec);
      let a;
      let b;
      if (m) {
        const cuts = composition.props.cuts ?? [];
        const cut = cuts[Math.min(Number(m[1]), cuts.length - 1)];
        const before = m[3] !== undefined ? Number(m[3]) : 0.8;
        a = cut === undefined ? 0 : Math.max(0, Math.round(cut - before * fps));
        b = a + Math.round(Number(m[2]) * fps);
      } else {
        const [x, y] = spec.split("-").map(Number);
        a = Math.round(x * fps);
        b = Math.round(y * fps);
      }
      a = Math.max(0, Math.min(a, n - 2));
      b = Math.max(a + 1, Math.min(b, n - 1));
      frameRange = [a, b];
    }
    // Encoders want whole, even frame sizes: step the scale down until both sides are.
    const fitScale = (want) => {
      if (want >= 1) return want;
      for (let x = Math.round(want * 1000); x > 50; x -= 5) {
        const sc = x / 1000;
        const w = composition.width * sc;
        const hgt = composition.height * sc;
        if (Number.isInteger(w) && Number.isInteger(hgt) && w % 2 === 0 && hgt % 2 === 0) return sc;
      }
      return want;
    };
    let last = -1;
    const asked = args.concurrency ? Number(args.concurrency) : process.env.FNX_RENDER_CONCURRENCY ? Number(process.env.FNX_RENDER_CONCURRENCY) : null;
    const MB = 1024 ** 2;
    // Each try is gentler on memory than the one before. Chrome is started fresh for each.
    const tries = [
      { concurrency: lowMemory ? 1 : asked, scale, gentle: lowMemory },
      { concurrency: 1, scale, gentle: true },
      { concurrency: 1, scale: Math.min(scale, 0.75), gentle: true },
    ];
    const outOfMemory = (e) => /ran out of memory|Unable to capture screenshot|Target closed|Page crashed|ENOSPC|no space left/i.test(e?.message ?? String(e));
    let used = tries[0];
    for (let t = 0; t < tries.length; t++) {
      const tr = tries[t];
      used = tr;
      try {
        await renderMedia({
          ...common,
          composition,
          ...outCfg,
          scale: fitScale(tr.scale),
          frameRange,
          outputLocation: out,
          overwrite: true,
          concurrency: tr.concurrency,
          ...(tr.gentle
            ? {
                jpegQuality: 70,
                offthreadVideoCacheSizeInBytes: 64 * MB,
                mediaCacheSizeInBytes: 64 * MB,
                offthreadVideoThreads: 1,
                disallowParallelEncoding: true,
              }
            : {}),
          onProgress: ({ progress }) => {
            const p = Math.floor(progress * 100);
            if (p !== last) {
              last = p;
              emit({ event: "progress", progress: p / 100 });
            }
          },
        });
        break;
      } catch (e) {
        if (!outOfMemory(e)) throw e;
        if (t === tries.length - 1) {
          fail(
            "Chrome ran out of memory while rendering, even one frame at a time at 75% size. " +
              "Close other apps and try again, pick a smaller size (Square or Landscape instead of 9:16), " +
              `or make sure there is at least 1 GB free storage (${(freeIn(tmpdir()) / GB).toFixed(1)} GB free now).`,
          );
        }
        const next = tries[t + 1];
        emit({
          event: "note",
          message: next.scale < tr.scale
            ? "Chrome ran out of memory; trying again at 75% size, one frame at a time"
            : "Chrome ran out of memory; trying again one frame at a time with smaller caches",
        });
        last = -1;
      }
    }
    emit({ event: "done", out, frames: composition.durationInFrames, seconds: composition.durationInFrames / composition.fps, scale: used.scale });
    if (args["write-meta"]) {
      writeFileSync(String(args["write-meta"]), JSON.stringify({ frames: composition.durationInFrames, fps: composition.fps, width: composition.width, height: composition.height }));
    }
  } finally {
    server?.close();
  }
};

main().catch((e) => fail(e?.message ?? String(e)));
