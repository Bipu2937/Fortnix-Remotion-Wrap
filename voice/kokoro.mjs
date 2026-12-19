#!/usr/bin/env node
// Kokoro text to speech on this machine: no API key, no account. The first run downloads the
// Kokoro-82M model (about 90 MB) from Hugging Face into voice/.models/; after that it works
// offline.
//
//   node kokoro.mjs --text "Hello there" --out hello.wav [--voice af_heart] [--speed 1]
//   node kokoro.mjs --jobs jobs.json --outdir DIR [--voice af_heart] [--speed 1]
//        jobs.json: [{"id": "vo-01", "text": "..."}, ...]  ->  DIR/vo-01.wav, ...
//   node kokoro.mjs --voices
//
// Progress is printed as JSON lines:
//   {"event":"loading"}  {"event":"done","id":"vo-01","file":"/abs/vo-01.wav","seconds":3.2}
//   {"event":"error","message":"..."}

import { mkdirSync, readFileSync, writeSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const emit = (o) => writeSync(1, JSON.stringify(o) + "\n");
const fail = (message) => {
  emit({ event: "error", message });
  process.exit(1);
};

const args = {};
const argv = process.argv.slice(2);
for (let i = 0; i < argv.length; i++) {
  if (!argv[i].startsWith("--")) continue;
  const next = argv[i + 1];
  if (next === undefined || next.startsWith("--")) args[argv[i].slice(2)] = true;
  else args[argv[i].slice(2)] = argv[++i];
}

// The voices Kokoro ships with (American and British English). The first letter is the accent
// (a American, b British), the second the voice (f female, m male).
export const VOICES = {
  af_heart: "Heart (US, female, warm)", af_bella: "Bella (US, female)", af_nicole: "Nicole (US, female, soft)", af_sarah: "Sarah (US, female)",
  af_sky: "Sky (US, female)", am_michael: "Michael (US, male)", am_fenrir: "Fenrir (US, male, deep)", am_puck: "Puck (US, male, lively)",
  bf_emma: "Emma (UK, female)", bf_isabella: "Isabella (UK, female)", bm_george: "George (UK, male)", bm_fable: "Fable (UK, male)",
};

if (args.voices) {
  for (const [id, label] of Object.entries(VOICES)) emit({ voice: id, label });
  process.exit(0);
}

const voice = String(args.voice ?? "af_heart");
if (!VOICES[voice]) fail(`unknown voice "${voice}"; run with --voices to list them`);
const speed = args.speed ? Math.max(0.5, Math.min(2, Number(args.speed))) : 1;

let jobs;
if (args.jobs) {
  try {
    jobs = JSON.parse(readFileSync(resolve(String(args.jobs)), "utf8"));
  } catch (e) {
    fail(`could not read jobs: ${e.message}`);
  }
} else if (args.text && args.out) {
  jobs = [{ id: null, text: String(args.text), out: resolve(String(args.out)) }];
} else {
  fail('usage: kokoro.mjs --text "..." --out file.wav  |  --jobs jobs.json --outdir DIR  |  --voices');
}
const outdir = args.outdir ? resolve(String(args.outdir)) : null;
if (outdir) mkdirSync(outdir, { recursive: true });

let KokoroTTS;
let env;
try {
  ({ KokoroTTS } = await import("kokoro-js"));
  ({ env } = await import("@huggingface/transformers"));
} catch (e) {
  fail(`Kokoro is not installed: run "npm ci" in voice/ (or "make voice"). ${e.message}`);
}
env.cacheDir = process.env.FNX_KOKORO_MODELS || join(here, ".models");

emit({ event: "loading" });
let tts;
try {
  tts = await KokoroTTS.from_pretrained("onnx-community/Kokoro-82M-v1.0-ONNX", { dtype: "q8", device: "cpu" });
} catch (e) {
  fail(
    "Could not load the Kokoro model. The first voice-over downloads it (about 90 MB) from huggingface.co, " +
      `so this machine needs internet once. ${e.message}`,
  );
}

for (const job of jobs) {
  const text = String(job.text ?? "").trim();
  if (!text) continue;
  const out = job.out ?? join(outdir, `${job.id}.wav`);
  try {
    const audio = await tts.generate(text, { voice, speed });
    await audio.save(out);
    emit({ event: "done", id: job.id, file: out, seconds: audio.audio.length / audio.sampling_rate });
  } catch (e) {
    fail(`could not speak "${text.slice(0, 40)}": ${e.message}`);
  }
}
