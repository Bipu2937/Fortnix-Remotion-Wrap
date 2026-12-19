// Screenshots of the web app at phone and desktop sizes, plus a layout check.
//
//   node scripts/ui-shots.mjs --url http://127.0.0.1:8787 --out ../out/ui [--log]
//
// Uses the same Chrome Headless Shell as the renderer. For every screen and size it saves a
// JPEG and reports anything wider than the screen (the page scrolling sideways, or a single
// element sticking out). It exits with an error when something overflows. --log also prints
// each picture as base64 between markers, so a build log alone is enough to look at them.

import { openBrowser } from "@remotion/renderer";
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";

const args = Object.fromEntries(
  process.argv.slice(2).reduce((acc, a, i, all) => {
    if (a.startsWith("--")) acc.push([a.slice(2), all[i + 1] && !all[i + 1].startsWith("--") ? all[i + 1] : true]);
    return acc;
  }, []),
);
const base = String(args.url ?? "http://127.0.0.1:8787").replace(/\/$/, "");
const out = resolve(String(args.out ?? "out/ui"));
mkdirSync(out, { recursive: true });

const sizes = [
  { name: "phone", width: 360, height: 780 },
  { name: "desktop", width: 1366, height: 900 },
];

// --seed DIR: make a product from an example folder (website.md and media/) with one planned
// video, so every screen has something on it.
if (args.seed) {
  const dir = resolve(String(args.seed));
  const api = async (method, path, body) => {
    const res = await fetch(base + "/api" + path, body instanceof FormData ? { method, body } : { method, headers: { "Content-Type": "application/json" }, body: body && JSON.stringify(body) });
    if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${await res.text()}`);
    return res.json();
  };
  const p = await api("POST", "/projects", { name: "Rosterly" });
  await api("POST", `/projects/${p.id}/sources`, { kind: "text", title: "Website", text: readFileSync(join(dir, "website.md"), "utf8") });
  const fd = new FormData();
  for (const f of readdirSync(join(dir, "media")).filter((n) => n.endsWith(".png"))) {
    fd.append("file", new Blob([readFileSync(join(dir, "media", f))], { type: "image/png" }), f);
  }
  await api("POST", `/projects/${p.id}/assets`, fd);
  const v = await api("POST", `/projects/${p.id}/videos`, { kind: "auto" });
  await api("POST", "/automations", { name: "Monday promo", projectId: p.id, trigger: { type: "weekly", weekday: 1, at: "09:00" }, kind: "promo", autoRender: true });
  await api("POST", "/automations", { projectId: p.id, trigger: { type: "manual" }, kind: "auto" });
  for (let i = 0; i < 60; i++) {
    const cur = await api("GET", `/videos/${v.id}`);
    if (cur.status !== "planning") break;
    await new Promise((r) => setTimeout(r, 500));
  }
}

const projects = await (await fetch(base + "/api/projects")).json();
const routes = [["home", "#/"]];
if (projects.length) {
  routes.push(["product", "#/p/" + projects[0].id]);
  const p = await (await fetch(base + "/api/projects/" + projects[0].id)).json();
  if (p.videos?.length) routes.push(["video", "#/v/" + p.videos[0].id]);
}
routes.push(["settings", "#/settings"], ["integrations", "#/integrations"], ["automations", "#/automations"], ["keys", "#/keys/kokoro"]);

const browser = await openBrowser("chrome", { logLevel: "error", browserExecutable: process.env.REMOTION_BROWSER_EXECUTABLE ?? null });
const page = await browser.newPage({ context: () => null, logLevel: "error", indent: false, pageIndex: 0, onBrowserLog: null, onLog: () => {} });
const cdp = page._client();
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

let problems = 0;
for (const size of sizes) {
  await page.setViewport({ width: size.width, height: size.height, deviceScaleFactor: 1 });
  for (const [name, hash] of routes) {
    await page.goto({ url: base + "/" + hash, timeout: 30000 });
    await sleep(1200);
    // Anything wider than the screen: the page itself, and the widest elements that stick out.
    const check = await page.evaluate(() => {
      const vw = document.documentElement.clientWidth;
      const wide = [];
      for (const el of document.querySelectorAll("body *")) {
        const r = el.getBoundingClientRect();
        if (r.width === 0 || getComputedStyle(el).position === "fixed") continue;
        if (r.right > vw + 1 || r.left < -1) {
          const id = el.tagName.toLowerCase() + (el.className && typeof el.className === "string" ? "." + el.className.trim().split(/\s+/).join(".") : "");
          wide.push(`${id} (${Math.round(r.left)}..${Math.round(r.right)})`);
        }
      }
      return { vw, scrollWidth: document.documentElement.scrollWidth, height: document.documentElement.scrollHeight, wide: wide.slice(0, 8) };
    });
    const overflow = check.scrollWidth > check.vw + 1 || check.wide.length > 0;
    if (overflow) problems++;
    console.log(JSON.stringify({ screen: name, size: size.name, ok: !overflow, ...check }));

    const height = Math.min(check.height, size.name === "phone" ? 3200 : 2400);
    const shot = await cdp.send("Page.captureScreenshot", {
      format: "jpeg",
      quality: 55,
      captureBeyondViewport: true,
      clip: { x: 0, y: 0, width: size.width, height, scale: 1 },
    });
    // Remotion's connection wraps the CDP answer as { value }.
    const data = shot?.value?.data ?? shot?.data;
    if (!data) throw new Error("no screenshot data from Chrome");
    const file = `${size.name}-${name}.jpg`;
    writeFileSync(join(out, file), Buffer.from(data, "base64"));
    // Short lines, so the build log keeps every one of them.
    if (args.log) console.log(`UISHOT-BEGIN ${file}\n${data.match(/.{1,4000}/g).join("\n")}\nUISHOT-END ${file}`);
  }
}
await browser.close({ silent: true });
if (problems) {
  console.error(`${problems} screen(s) are wider than the window`);
  process.exit(1);
}
