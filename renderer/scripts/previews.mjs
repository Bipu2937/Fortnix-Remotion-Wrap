#!/usr/bin/env node
// Render the short looping clips the web app shows on its pickers: one per video type, style
// preset, transition and text motion, made from the real compositions and the Rosterly example.
//
//   node scripts/previews.mjs [--out DIR] [--only kind-promo,transition-iris] [--log]
//
// Files are named kind-<kind>.webm, preset-<preset>.webm, transition-<name>.webm and
// text-<name>.webm. The app ships them in server/web/static/previews/. --log also prints each
// file as base64 between PREVIEW-BEGIN and PREVIEW-END lines, so a build log can carry them.

import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, "..");
const repo = resolve(root, "..");
const ex = join(repo, "examples", "rosterly");

const args = {};
const argv = process.argv.slice(2);
for (let i = 0; i < argv.length; i++) {
  if (!argv[i].startsWith("--")) continue;
  const next = argv[i + 1];
  if (next === undefined || next.startsWith("--")) args[argv[i].slice(2)] = true;
  else args[argv[i].slice(2)] = argv[++i];
}
const out = resolve(String(args.out ?? join(repo, "out", "previews")));
const only = args.only ? new Set(String(args.only).split(",")) : null;
const work = join(out, ".plans");
mkdirSync(work, { recursive: true });

// The lists come from the renderer's own sources, so a new type or style gets a preview.
const styles = readFileSync(join(root, "src", "styles.ts"), "utf8");
const types = readFileSync(join(root, "src", "types.ts"), "utf8");
const list = (src, name) => [...(new RegExp(`${name}[^=]*=\\s*\\[([^\\]]*)\\]`).exec(src)?.[1] ?? "").matchAll(/"([a-z]+)"/g)].map((m) => m[1]);
const KINDS = list(types, "export const KINDS");
const PRESETS = [...styles.slice(styles.indexOf("const PRESETS"), styles.indexOf("export const PRESET_NAMES")).matchAll(/^  ([a-z]+): \{/gm)].map((m) => m[1]);
const TRANSITIONS = list(styles, "export const TRANSITIONS").filter((t) => t !== "none");
const TEXT_MOTIONS = list(styles, "export const TEXT_MOTIONS");
if (!KINDS.length || !PRESETS.length || !TRANSITIONS.length || !TEXT_MOTIONS.length) throw new Error("could not read the option lists from src/");
const BARE = new Set(["logo", "lowerthird", "audiogram"]);

const read = (f) => JSON.parse(readFileSync(f, "utf8"));
const launch = read(join(ex, "plan.launch.json"));
// A plain base for style previews: the launch plan without its own look or music.
const base = () => {
  const p = structuredClone(launch);
  delete p.props.style;
  delete p.props.audio;
  p.props.format = "landscape";
  return p;
};

const jobs = [];
for (const k of KINDS) {
  const file = join(ex, `plan.${k}.json`);
  let plan;
  if (existsSync(file)) plan = read(file);
  else {
    plan = base();
    delete plan.props.format;
  }
  plan.kind = k;
  jobs.push({ name: `kind-${k}`, plan, clip: BARE.has(k) ? "0-4" : "cut:0:3.6:1.2", assets: join(ex, "assets") });
}
const auto = join(repo, "out", "plan.auto.json");
if (existsSync(auto)) jobs.push({ name: "kind-auto", plan: read(auto), clip: "cut:0:3.6:1.2", assets: join(ex, "media") });
else console.error("out/plan.auto.json is missing (make samples writes it); skipping kind-auto");
for (const preset of PRESETS) {
  const plan = base();
  plan.props.style = { preset };
  jobs.push({ name: `preset-${preset}`, plan, clip: "cut:0:3.6:1.2", assets: join(ex, "assets") });
}
for (const transition of TRANSITIONS) {
  const plan = base();
  plan.props.style = { preset: "minimal", transition, background: "mesh" };
  jobs.push({ name: `transition-${transition}`, plan, clip: "cut:0:2.6:0.9", assets: join(ex, "assets") });
}
for (const text of TEXT_MOTIONS) {
  const plan = base();
  // One big headline, so the text motion is what you see.
  plan.props.scenes = [{ layout: "headline", headline: "Rosters done in minutes" }];
  plan.props.style = { preset: "minimal", text, transition: "none", background: "mesh" };
  jobs.push({ name: `text-${text}`, plan, clip: "cut:0:2.6:0", assets: join(ex, "assets") });
}

if (args.list) {
  console.log(jobs.map((j) => j.name).join("\n"));
  process.exit(0);
}
let failed = 0;
for (const job of jobs) {
  if (only && !only.has(job.name)) continue;
  const planFile = join(work, `${job.name}.json`);
  writeFileSync(planFile, JSON.stringify(job.plan));
  const file = join(out, `${job.name}.webm`);
  const t0 = Date.now();
  const r = spawnSync(
    process.execPath,
    [join(here, "render.mjs"), "--plan", planFile, "--out", file, "--assets", job.assets, "--output", "preview", "--scale", "0.25", "--clip", job.clip,
      ...(args.concurrency ? ["--concurrency", String(args.concurrency)] : [])],
    { cwd: root, encoding: "utf8", maxBuffer: 64 * 1024 * 1024 },
  );
  const err = (r.stdout ?? "").split("\n").map((l) => { try { return JSON.parse(l); } catch { return null; } }).find((e) => e?.event === "error");
  if (r.status !== 0 || !existsSync(file)) {
    failed++;
    console.error(`${job.name}: FAILED ${err?.message ?? r.stderr?.slice(-800) ?? ""}`);
    continue;
  }
  const bytes = readFileSync(file);
  console.log(JSON.stringify({ preview: job.name, kb: Math.round(bytes.length / 1024), seconds: (Date.now() - t0) / 1000 }));
  if (args.log) {
    // Short lines, so the build log keeps every one of them.
    const b64 = bytes.toString("base64").match(/.{1,4000}/g).join("\n");
    console.log(`PREVIEW-BEGIN ${job.name}.webm\n${b64}\nPREVIEW-END ${job.name}.webm`);
  }
}
if (failed) {
  console.error(`${failed} preview(s) failed`);
  // Not process.exit: that would cut off the output still waiting to be written to the log.
  process.exitCode = 1;
}
