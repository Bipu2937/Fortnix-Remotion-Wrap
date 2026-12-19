// Fortnix Wrap web app. Plain JavaScript, no build step.
// All text that came from uploads or from the planner is rendered with
// textContent (never innerHTML), because it is untrusted data.
"use strict";

const KINDS = {
  auto: { label: "Let the app choose", ratio: "auto", hint: "Looks at your pictures, clips, logo, music and text, then picks the type, size, colours and style. Works with no AI." },
  flythrough: { label: "Product fly-through", ratio: "16:9", hint: "Glides over your screenshots with a callout on each." },
  reel: { label: "Explainer reel", ratio: "9:16", hint: "Vertical story for Instagram, Facebook and TikTok." },
  spotlight: { label: "Feature spotlight", ratio: "16:9", hint: "Three to five features, each with a few bullets." },
  release: { label: "Release video", ratio: "16:9", hint: "What is new in your latest version, from a changelog." },
  promo: { label: "Promo ad", ratio: "9:16", hint: "About 15 seconds: a hook, two or three punchy scenes, then your call to action." },
  howto: { label: "How-to steps", ratio: "16:9", hint: "Your own numbered steps, animated one by one." },
  stats: { label: "Stats highlight", ratio: "1:1", hint: "Counters and bar charts, using only numbers your sources state." },
  quote: { label: "Customer quote", ratio: "1:1", hint: "Quotes copied word for word from your sources." },
  demo: { label: "Developer demo", ratio: "16:9", hint: "Terminal sessions and code from your docs, typed out and highlighted." },
  logo: { label: "Logo sting", ratio: "16:9", hint: "Two to four seconds of your logo and tagline, for intros and outros." },
  lowerthird: { label: "Lower third", ratio: "16:9", hint: "A name-and-title bar on a transparent background, to lay over your own footage." },
  audiogram: { label: "Audiogram", ratio: "1:1", hint: "Waveform bars that move with your audio, for podcasts and voice notes." },
};
const OUTPUTS = {
  mp4: "MP4 (H.264, high quality)",
  webm: "WebM with transparency",
  prores: "ProRes 4444 .mov with transparency",
  gif: "GIF",
};
const FORMATS = {
  landscape: "16:9 YouTube, LinkedIn, website",
  portrait: "9:16 Reels, TikTok, Shorts",
  square: "1:1 feeds",
  feed: "4:5 Instagram and Facebook feed",
};
const PRESETS = {
  fortnix: "Fortnix: aurora glow, slide, words rise",
  minimal: "Minimal: plain, fades",
  bold: "Bold: grid, push cuts, words pop, capitals",
  neon: "Neon: particles, iris, blur in",
  editorial: "Editorial: serif, wipes, typewriter",
  sunset: "Sunset: waves, clock wipe, letters cascade",
};
const STYLE_CHOICES = {
  transition: ["none", "fade", "slide", "wipe", "flip", "cube", "clock", "iris", "push", "zoom", "glitch"],
  text: ["fade", "rise", "typewriter", "blur", "pop", "cascade", "highlight", "wave", "bounce", "glitch"],
  background: ["aurora", "mesh", "particles", "waves", "grid", "dots", "solid", "image", "transparent"],
  card: ["glass", "solid", "outline", "none"],
  pace: ["relaxed", "normal", "snappy"],
  grade: ["none", "filmic", "warm", "cool", "mono", "vivid"],
  camera: ["static", "drift", "push"],
  titleEffect: ["none", "gradient", "extrude", "glow", "outline"],
};
const TRANSITION_HINTS = {
  none: "Straight cut", fade: "Cross-fade", slide: "Slides in from the side", wipe: "A hard edge sweeps across", flip: "Flips over like a card",
  cube: "Turns like a cube", clock: "Sweeps round like a clock hand", iris: "Opens out of a circle", push: "The new scene pushes the old one out",
  zoom: "Zooms through to the next scene", glitch: "A digital glitch cut",
};
const TEXT_HINTS = {
  fade: "Fades in", rise: "Words rise into place", typewriter: "Typed letter by letter", blur: "Comes into focus", pop: "Words pop in",
  cascade: "Letters fall into place", highlight: "A marker sweeps behind", wave: "Letters ripple in", bounce: "Words bounce in", glitch: "Flickers in",
};
const cap = (s) => s.charAt(0).toUpperCase() + s.slice(1);
const STYLE_LABELS = { transition: "Transition", text: "Text motion", background: "Background", card: "Cards", pace: "Pace", grade: "Colour grade", camera: "Camera drift", titleEffect: "Headline effect" };
const LAYOUTS = ["auto", "headline", "feature", "screenshot", "stat", "chart", "quote", "steps", "lottie", "terminal", "code", "kinetic", "video", "audiogram", "logo", "lowerthird"];
const CAMERAS = ["", "zoom", "pan", "tilt", "orbit", "parallax", "none"];
const DEVICES = ["", "browser", "laptop", "phone", "none"];
const PLATFORM_LABEL = { facebook: "Facebook Page", instagram: "Instagram", youtube: "YouTube", tiktok: "TikTok", webhook: "Webhook" };
const BUSY = new Set(["planning", "queued", "rendering"]);

// ---------- tiny helpers ----------

const pick = (list) => list[Math.floor(Math.random() * list.length)];
const between = (lo, hi) => lo + Math.random() * (hi - lo);

function hslHex(hue, sat, light) {
  const s = sat / 100, l = light / 100;
  const a = s * Math.min(l, 1 - l);
  const f = (n) => {
    const k = (n + hue / 30) % 12;
    const c = l - a * Math.max(-1, Math.min(k - 3, 9 - k, 1));
    return Math.round(255 * c).toString(16).padStart(2, "0");
  };
  return "#" + f(0) + f(8) + f(4);
}

function luminance(hex) {
  const v = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2];
}

function contrast(a, b) {
  const [x, y] = [luminance(a), luminance(b)].sort((m, n) => n - m);
  return (x + 0.05) / (y + 0.05);
}

// A random brand palette that still reads well: text at least 7:1 on the background,
// both brand colours at least 3:1, mostly dark themes like the Fortnix look.
function randomPalette() {
  for (let tries = 0; tries < 50; tries++) {
    const hue = Math.floor(Math.random() * 360);
    const accentHue = (hue + pick([30, 150, 180, 210, 300, 330])) % 360;
    const dark = Math.random() < 0.7;
    const bgHue = pick([hue, accentHue, 225]);
    const p = dark
      ? { primary: hslHex(hue, between(70, 95), between(52, 62)), accent: hslHex(accentHue, between(65, 90), between(55, 66)),
          background: hslHex(bgHue, between(25, 50), between(5, 10)), text: hslHex(bgHue, between(20, 40), between(95, 98)) }
      : { primary: hslHex(hue, between(70, 90), between(36, 44)), accent: hslHex(accentHue, between(60, 85), between(38, 46)),
          background: hslHex(bgHue, between(20, 40), between(95, 98)), text: hslHex(bgHue, between(30, 50), between(8, 13)) };
    if (contrast(p.text, p.background) >= 7 && contrast(p.primary, p.background) >= 3 && contrast(p.accent, p.background) >= 3) return p;
  }
  return { primary: "#14e0c8", accent: "#8b5cf6", background: "#0a0f24", text: "#f5f7ff" };
}

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === false || v == null) continue;
    if (k === "class") el.className = v;
    else if (k === "onclick" && (tag === "button" || attrs.class === "btn")) {
      // Any button whose handler returns a promise shows it is working and can't be pressed twice.
      el.addEventListener("click", (e) => {
        if (el.classList.contains("busy")) return;
        const r = v(e);
        if (r && typeof r.then === "function") {
          el.classList.add("busy");
          el.setAttribute("aria-busy", "true");
          r.finally(() => { el.classList.remove("busy"); el.removeAttribute("aria-busy"); });
        }
      });
    } else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "value") el.value = v;
    else if (k === "checked") el.checked = !!v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const kid of kids.flat()) {
    if (kid == null || kid === false) continue;
    el.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
  }
  return el;
}
const $app = () => document.getElementById("app");
function mount(...nodes) {
  const app = $app();
  app.replaceChildren(...nodes);
}
let toastTimer;
function toast(msg, err) {
  const t = document.getElementById("toast");
  t.textContent = msg;
  t.className = "show" + (err ? " err" : "");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.className = ""), err ? 6000 : 2800);
}
function fmtTime(s) {
  if (!s) return "";
  return new Date(s).toLocaleString();
}
function fmtSize(n) {
  if (n > 1 << 20) return (n / (1 << 20)).toFixed(1) + " MB";
  if (n > 1024) return Math.round(n / 1024) + " KB";
  return n + " B";
}
function statusText(s) {
  return {
    planning: "Planning", planned: "Ready to approve", blocked: "Needs edits", approved: "Approved",
    queued: "Waiting to render", rendering: "Rendering", rendered: "Ready", render_failed: "Render failed", failed: "Planning failed",
  }[s] || s;
}

// ---------- API ----------

function token() {
  return localStorage.getItem("fnx.token") || "";
}
function withToken(url) {
  const t = token();
  if (!t) return url;
  return url + (url.includes("?") ? "&" : "?") + "token=" + encodeURIComponent(t);
}
async function api(method, path, body, raw) {
  const opts = { method, headers: {} };
  if (token()) opts.headers.Authorization = "Bearer " + token();
  if (body instanceof FormData) opts.body = body;
  else if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const res = await fetch("/api" + path, opts);
  if (res.status === 401) {
    askToken();
    throw new Error("This server needs its admin token.");
  }
  if (raw) {
    if (!res.ok) throw new Error(await res.text());
    return res.text();
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}
function askToken() {
  if (location.hash.startsWith("#/token")) return;
  location.hash = "#/token";
}

// ---------- router ----------

let pollTimer = null;
function stopPolling() {
  clearTimeout(pollTimer);
  pollTimer = null;
}
async function route() {
  stopPolling();
  const parts = location.hash.replace(/^#\/?/, "").split("?")[0].split("/").filter(Boolean);
  // Mark the current section in the sidebar and the bottom tabs.
  const section = parts[0] === "integrations" || parts[0] === "automations" ? parts[0] : parts[0] === "settings" || parts[0] === "keys" ? "settings" : "";
  for (const a of document.querySelectorAll("[data-nav]")) {
    if (a.dataset.nav === section) a.setAttribute("aria-current", "page");
    else a.removeAttribute("aria-current");
  }
  window.scrollTo(0, 0);
  const crumb = parts[0] === "keys" ? "Settings / Key guide" : { "": "Products", integrations: "Integrations", automations: "Automations", settings: "Settings" }[section];
  for (const el of document.querySelectorAll("[data-crumb]")) el.textContent = parts[0] === "p" || parts[0] === "v" ? "Products / " + (parts[0] === "p" ? "Product" : "Video") : crumb;
  try {
    if (parts[0] === "token") return viewToken();
    if (parts[0] === "settings") return await viewSettings();
    if (parts[0] === "integrations") return await viewIntegrations();
    if (parts[0] === "automations") return await viewAutomations();
    if (parts[0] === "keys") return await viewKeys(parts[1]);
    if (parts[0] === "p" && parts[1]) return await viewProject(parts[1]);
    if (parts[0] === "v" && parts[1]) return await viewVideo(parts[1]);
    return await viewProjects();
  } catch (e) {
    mount(h("div", { class: "card" }, h("h2", {}, "Something went wrong"), h("p", { class: "muted" }, e.message)));
  }
}
window.addEventListener("hashchange", route);
window.addEventListener("DOMContentLoaded", async () => {
  refreshBackend();
  route();
});
async function refreshBackend() {
  try {
    const hl = await api("GET", "/health");
    const names = { offline: "Offline planner", anthropic: "Claude via API key", "claude-cli": "Claude Code on this machine" };
    for (const el of document.querySelectorAll("[data-backend]")) el.textContent = names[hl.backend] || hl.backend;
  } catch {
    /* health is public; ignore */
  }
}

// ---------- token ----------

function viewToken() {
  const input = h("input", { type: "password", placeholder: "FNX_ADMIN_TOKEN", autocomplete: "off" });
  mount(
    h("div", { class: "card", style: "max-width:520px" },
      h("h2", {}, "Admin token"),
      h("p", { class: "muted" }, "This server was started with FNX_ADMIN_TOKEN. Enter the same value. It is kept in this browser only."),
      input,
      h("div", { class: "row", style: "margin-top:14px" },
        h("button", { class: "primary", onclick: () => { localStorage.setItem("fnx.token", input.value.trim()); location.hash = "#/"; } }, "Save"),
        h("button", { onclick: () => { localStorage.removeItem("fnx.token"); toast("Token removed"); } }, "Forget token"))));
}

// ---------- motion previews ----------

// Short looping clips of each video type and look, made by the build from the real templates
// (renderer/scripts/previews.mjs). They play while on screen and pause when scrolled away.
const reducedMotion = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
const previewWatcher = "IntersectionObserver" in window
  ? new IntersectionObserver((entries) => {
      for (const e of entries) {
        const v = e.target;
        if (e.isIntersecting && !reducedMotion) v.play().catch(() => {});
        else v.pause();
      }
    }, { rootMargin: "80px" })
  : null;

function previewBox(file, placeholder, tag) {
  const box = h("div", { class: "pv none" }, h("span", { class: "ph" }, placeholder), tag ? h("span", { class: "tag" }, tag) : null);
  if (!file) return box;
  const v = document.createElement("video");
  v.muted = true;
  v.loop = true;
  v.playsInline = true;
  v.setAttribute("playsinline", "");
  v.setAttribute("aria-hidden", "true");
  v.preload = "metadata";
  v.addEventListener("loadeddata", () => box.classList.remove("none"));
  v.addEventListener("error", () => box.classList.add("none"));
  v.src = "/previews/" + file;
  box.prepend(v);
  if (previewWatcher) previewWatcher.observe(v);
  else if (!reducedMotion) v.autoplay = true;
  if (reducedMotion) {
    box.addEventListener("mouseenter", () => v.play().catch(() => {}));
    box.addEventListener("mouseleave", () => v.pause());
  }
  return box;
}

// A grid of cards to pick one option from, each with its preview. It behaves like a select:
// read or set .value, and it fires "change". items: [{ value, label, hint, tag }].
function cardPicker(prefix, items, value, opts = {}) {
  const el = h("div", { class: "picker" + (opts.small ? " small" : ""), role: "radiogroup" });
  let current = value ?? "";
  const cards = items.map((it) => {
    const card = h("button", { type: "button", class: "pcard", role: "radio", "aria-checked": "false", title: it.hint || it.label, onclick: () => set(it.value, true) },
      previewBox(it.noPreview ? null : it.value ? `${prefix}-${it.value}.webm` : opts.defaultFile || null, it.label, it.tag),
      h("div", { class: "tx" }, h("b", {}, it.label), it.hint ? h("span", {}, it.hint) : null));
    card.dataset.value = it.value;
    return card;
  });
  const set = (v, fire) => {
    current = v ?? "";
    // A choice behind "Show all" opens the whole list, so the chosen card is always in view.
    if (cards.some((c) => c.hidden && c.dataset.value === current)) {
      cards.forEach((c) => (c.hidden = false));
      el.querySelector(":scope > .link")?.remove();
    }
    for (const c of cards) {
      const on = c.dataset.value === current;
      c.classList.toggle("on", on);
      c.setAttribute("aria-checked", on ? "true" : "false");
    }
    if (fire) el.dispatchEvent(new Event("change"));
  };
  Object.defineProperty(el, "value", { get: () => current, set: (v) => set(v, false) });
  const limit = opts.limit && cards.length > opts.limit + 1 ? opts.limit : 0;
  if (limit) {
    cards.forEach((c, i) => { if (i >= limit) c.hidden = true; });
    const more = h("button", { type: "button", class: "link", style: "grid-column:1/-1;justify-self:start", onclick: () => {
      cards.forEach((c) => (c.hidden = false));
      more.remove();
    } }, `Show all ${cards.length}`);
    el.append(...cards, more);
  } else el.append(...cards);
  set(current, false);
  return el;
}

const kindItems = (list) => list.map((k) => ({ value: k, label: KINDS[k].label, hint: KINDS[k].hint, tag: KINDS[k].ratio === "auto" ? "Auto" : KINDS[k].ratio }));

// ---------- projects ----------

// The kinds people pick most, first in the quick start.
const QUICK_KINDS = ["auto", "promo", "reel", "spotlight", "demo", "release", "flythrough", "howto", "stats", "quote", "logo", "audiogram", "lowerthird"];

async function viewProjects() {
  const projects = await api("GET", "/projects");
  const name = h("input", { placeholder: "Product name, for example Rosterly", required: true });
  const url = h("input", { type: "url", placeholder: "https://yourproduct.com (optional)" });
  const text = h("textarea", { style: "min-height:90px", placeholder: "Or paste your website copy, a feature list or release notes" });
  const files = h("input", { type: "file", multiple: true, accept: "image/*,video/*,audio/*,.lottie,.json,.md,.txt" });
  const fileNote = h("p", { class: "hint" }, "Screenshots, clips, your logo and music. With no AI set, the app builds the video from these on its own.");
  files.addEventListener("change", () => {
    const n = files.files.length;
    fileNote.textContent = n ? `${n} file${n === 1 ? "" : "s"} ready to upload.` : "Screenshots, clips, your logo and music.";
  });
  const kind = cardPicker("kind", kindItems(QUICK_KINDS), "auto", { limit: 6 });
  const hint = h("p", { class: "muted small", style: "margin:8px 0 0" }, KINDS.auto.hint);
  kind.addEventListener("change", () => (hint.textContent = KINDS[kind.value].hint));

  const quick = async (e) => {
    e.preventDefault();
    const productName = name.value.trim();
    if (!productName) return toast("Give your product a name", true);
    if (!url.value.trim() && !text.value.trim() && !files.files.length) {
      return toast("Add some media, your website address, or some text about the product", true);
    }
    const btn = e.submitter || e.target.querySelector("button[type=submit]");
    btn.disabled = true;
    const step = (t) => (btn.textContent = t);
    try {
      // Reuse a product with the same name, so a second video goes to the same place.
      const existing = (await api("GET", "/projects")).find((p) => p.name.toLowerCase() === productName.toLowerCase());
      const p = existing || (await api("POST", "/projects", { name: productName }));
      if (files.files.length) {
        step(`Uploading ${files.files.length} file${files.files.length === 1 ? "" : "s"}...`);
        const fd = new FormData();
        for (const f of files.files) fd.append("file", f, f.name);
        await api("POST", `/projects/${p.id}/assets`, fd);
      }
      if (url.value.trim()) {
        step("Reading your site...");
        await api("POST", `/projects/${p.id}/sources`, { kind: "url", url: url.value.trim() });
      }
      if (text.value.trim()) await api("POST", `/projects/${p.id}/sources`, { kind: "text", title: "Pasted text", text: text.value.trim() });
      step("Planning...");
      const v = await api("POST", `/projects/${p.id}/videos`, { kind: kind.value });
      location.hash = "#/v/" + v.id;
    } catch (err) {
      toast(err.message, true);
      btn.disabled = false;
      step("Make my video");
    }
  };
  const create = async (e) => {
    e.preventDefault();
    if (!emptyName.value.trim()) return toast("Give the product a name", true);
    try {
      const p = await api("POST", "/projects", { name: emptyName.value.trim() });
      location.hash = "#/p/" + p.id;
    } catch (err) { toast(err.message, true); }
  };
  const emptyName = h("input", { placeholder: "Product name" });

  mount(
    h("section", { class: "card hero" },
      h("h1", {}, "Motion videos about ", h("span", {}, "your product"), "."),
      h("p", { class: "muted", style: "max-width:720px" },
        "Drop in your screenshots, clips, logo and music, or give it your website or some text. Claude plans the video, or the built-in engine does it with no AI. Every claim is checked against your material, and nothing renders until you approve."),
      h("form", { class: "quick", onsubmit: quick },
        h("label", {}, "Product"), name,
        h("label", {}, "Video type"), kind, hint,
        h("label", {}, "Media"), files, fileNote,
        h("label", {}, "Website"), url,
        h("label", {}, "Text"), text,
        h("div", { class: "row", style: "margin-top:14px" },
          h("button", { class: "primary", type: "submit" }, "Make my video"),
          h("span", { class: "muted small" }, "Any one of media, website or text is enough.")))),
    h("div", { class: "spread" }, h("h3", { style: "margin:0" }, "Products"),
      h("details", { class: "inline" }, h("summary", { class: "muted small" }, "Add a product without a video"),
        h("form", { class: "row", style: "margin-top:8px", onsubmit: create }, h("div", {}, emptyName),
          h("button", { type: "submit" }, "Add product")))),
    projects.length
      ? h("div", { class: "grid projects", style: "margin-top:12px" }, projects.map((p) =>
          h("a", { class: "card project-card", href: "#/p/" + p.id },
            h("div", { class: "row" },
              h("span", { style: `width:14px;height:14px;border-radius:4px;background:${safeColour(p.brand.primary)}` }),
              h("span", { style: `width:14px;height:14px;border-radius:4px;background:${safeColour(p.brand.accent)}` }),
              h("h2", { style: "margin:0" }, p.name)),
            h("p", { class: "muted small" },
              `${p.videoCount} video${p.videoCount === 1 ? "" : "s"} · ${p.sources.length} source${p.sources.length === 1 ? "" : "s"} · ${p.assets.length} file${p.assets.length === 1 ? "" : "s"}`),
            h("p", { class: "muted small" }, "Updated " + fmtTime(p.updatedAt)))))
      : h("p", { class: "muted", style: "margin-top:12px" }, "Your products show up here after your first video."));
}
function safeColour(c) {
  return /^#[0-9a-fA-F]{6}$/.test(c || "") ? c : "#263063";
}

// ---------- one project ----------

async function viewProject(id) {
  const p = await api("GET", "/projects/" + id);
  const reload = () => viewProject(id);

  // Sources
  const srcTitle = h("input", { placeholder: "Title (optional)" });
  const srcText = h("textarea", { placeholder: "Paste website copy, a feature list, release notes, FAQs..." });
  const srcUrl = h("input", { type: "url", placeholder: "https://yourproduct.com" });
  const addText = async () => {
    try {
      await api("POST", `/projects/${id}/sources`, { kind: "text", title: srcTitle.value, text: srcText.value });
      toast("Text added");
      reload();
    } catch (e) { toast(e.message, true); }
  };
  const addUrl = async (btn) => {
    btn.disabled = true;
    try {
      await api("POST", `/projects/${id}/sources`, { kind: "url", url: srcUrl.value });
      toast("Page read and added");
      reload();
    } catch (e) { toast(e.message, true); btn.disabled = false; }
  };
  const fileInput = h("input", { type: "file", multiple: true, style: "display:none", onchange: (e) => upload(e.target.files) });
  const drop = h("div", { class: "drop", onclick: () => fileInput.click() },
    h("b", {}, "Drop files here or click to choose"),
    h("div", { class: "small" }, "Text, Markdown, HTML, CSV and JSON become source text. Images, audio and video become assets. Name your logo logo.png or logo.svg."));
  drop.addEventListener("dragover", (e) => { e.preventDefault(); drop.classList.add("over"); });
  drop.addEventListener("dragleave", () => drop.classList.remove("over"));
  drop.addEventListener("drop", (e) => { e.preventDefault(); drop.classList.remove("over"); upload(e.dataTransfer.files); });
  async function upload(files) {
    if (!files || !files.length) return;
    const fd = new FormData();
    for (const f of files) fd.append("file", f, f.name);
    drop.querySelector("b").textContent = "Uploading...";
    try {
      const res = await api("POST", `/projects/${id}/assets`, fd);
      toast(`Added ${res.length} file${res.length === 1 ? "" : "s"}`);
      reload();
    } catch (e) { toast(e.message, true); reload(); }
  }

  const sourcesCard = h("div", { class: "card" },
    h("h2", {}, "Your material"),
    h("p", { class: "muted small" }, "Videos only say what this material says. Add more to give Claude more to work with."),
    p.sources.length
      ? h("ul", { class: "list" }, p.sources.map((s) =>
          h("li", {},
            h("div", {},
              h("div", {}, s.title),
              h("div", { class: "muted small" }, `${s.kind}${s.url ? " · " + s.url : ""} · ${s.chars.toLocaleString()} characters`)),
            h("div", { class: "row" },
              h("button", { class: "link", onclick: () => showSource(id, s) }, "View"),
              h("button", { class: "link", onclick: async () => {
                if (!confirm(`Remove "${s.title}"?`)) return;
                await api("DELETE", `/projects/${id}/sources/${s.id}`).catch((e) => toast(e.message, true));
                reload();
              } }, "Remove")))))
      : h("p", { class: "note" }, "Add your website address, paste some text or drop a file. That's all a first video needs."),
    h("div", { class: "tabs", style: "margin-top:16px" }, ...sourceTabs()),
    h("div", { id: "srcpane" }));

  function sourceTabs() {
    const panes = {
      Files: () => h("div", {}, drop, fileInput),
      Paste: () => h("div", {}, srcTitle, h("div", { style: "height:8px" }), srcText,
        h("div", { style: "margin-top:10px" }, h("button", { class: "primary", onclick: addText }, "Add text"))),
      "Web page": () => h("div", {}, srcUrl,
        h("div", { style: "margin-top:10px" }, h("button", { class: "primary", onclick: (e) => addUrl(e.target) }, "Read page"))),
    };
    const btns = Object.keys(panes).map((k, i) => {
      const b = h("button", { class: i === 0 ? "on" : "", onclick: () => {
        btns.forEach((x) => x.classList.remove("on"));
        b.classList.add("on");
        document.getElementById("srcpane").replaceChildren(panes[k]());
      } }, k);
      return b;
    });
    queueMicrotask(() => document.getElementById("srcpane")?.replaceChildren(panes.Files()));
    return btns;
  }

  // Assets
  const assetsCard = h("div", { class: "card" },
    h("h2", {}, "Screenshots and media"),
    p.assets.length
      ? h("div", { class: "assets" }, p.assets.map((a) =>
          h("div", { class: "asset", title: `${a.name} (${fmtSize(a.size)})` },
            a.kind === "image"
              ? h("img", { src: withToken(`/api/projects/${id}/assets/${encodeURIComponent(a.name)}`), alt: a.name, loading: "lazy" })
              : h("div", { class: "thumb", style: "height:70px;aspect-ratio:auto" }, a.kind),
            h("div", { class: "nm" }, a.name),
            h("button", { class: "link x", title: "Remove", onclick: async () => {
              if (!confirm(`Remove ${a.name}?`)) return;
              await api("DELETE", `/projects/${id}/assets/${encodeURIComponent(a.name)}`).catch((e) => toast(e.message, true));
              reload();
            } }, "x"))))
      : h("p", { class: "muted small" }, "Upload screenshots for fly-throughs. Without them, a clean drawn window is used instead."));

  // Brand kit
  const b = p.brand;
  const f = {
    name: h("input", { value: b.name }),
    tagline: h("input", { value: b.tagline || "", placeholder: "Short line under the name" }),
    primary: h("input", { type: "color", value: safeColour(b.primary) }),
    accent: h("input", { type: "color", value: safeColour(b.accent) }),
    background: h("input", { type: "color", value: safeColour(b.background) }),
    text: h("input", { type: "color", value: safeColour(b.text) }),
    logo: h("select", {}, h("option", { value: "" }, "Automatic (an asset named logo)"),
      p.assets.filter((a) => a.kind === "image").map((a) => h("option", { value: "asset:" + a.name }, a.name))),
  };
  f.logo.value = b.logo || "";
  const brandCard = h("div", { class: "card" },
    h("h2", {}, "Brand kit"),
    h("label", {}, "Name on screen"), f.name,
    h("label", {}, "Tagline"), f.tagline,
    h("div", { class: "swatches" },
      ...[["primary", "Main"], ["accent", "Accent"], ["background", "Background"], ["text", "Text"]].map(([k, label]) =>
        h("div", {}, h("label", { style: "margin-top:0" }, label), f[k]))),
    h("button", { class: "link", style: "color:var(--teal);margin-top:8px", type: "button", onclick: () => {
      const pal = randomPalette();
      for (const k of ["primary", "accent", "background", "text"]) f[k].value = pal[k];
      toast("New colours picked. Save brand to keep them.");
    } }, "Pick colours for me"),
    h("label", {}, "Logo"), f.logo,
    h("div", { style: "margin-top:14px" }, h("button", { onclick: async () => {
      try {
        await api("PATCH", "/projects/" + id, { brand: {
          name: f.name.value, tagline: f.tagline.value, primary: f.primary.value, accent: f.accent.value,
          background: f.background.value, text: f.text.value, logo: f.logo.value, fontFamily: b.fontFamily || "" } });
        toast("Brand kit saved");
      } catch (e) { toast(e.message, true); }
    } }, "Save brand")));

  // Rules
  const r = p.rules || {};
  const deny = h("textarea", { style: "min-height:60px", placeholder: "One per line" }, (r.deny_terms || []).join("\n"));
  const comp = h("textarea", { style: "min-height:60px", placeholder: "One per line" }, (r.competitors || []).join("\n"));
  const allow = h("textarea", { style: "min-height:60px", placeholder: "One per line" }, (r.allow_terms || []).join("\n"));
  const lines = (t) => t.value.split("\n").map((s) => s.trim()).filter(Boolean);
  const rulesCard = h("details", { class: "card" },
    h("summary", {}, h("b", {}, "Claim rules"), h("span", { class: "muted small" }, "  optional")),
    h("p", { class: "muted small" }, "On top of the built-in list (free trial, guarantee, best, #1, cheapest and similar), which blocks a word unless your sources use it."),
    h("label", {}, "Never say"), deny,
    h("label", {}, "Competitors never to name"), comp,
    h("label", {}, "Always allowed"), allow,
    h("div", { style: "margin-top:14px" }, h("button", { onclick: async () => {
      try {
        await api("PATCH", "/projects/" + id, { rules: { deny_terms: lines(deny), competitors: lines(comp), allow_terms: lines(allow), no_default_deny: !!r.no_default_deny } });
        toast("Rules saved");
      } catch (e) { toast(e.message, true); }
    } }, "Save rules")));

  // New video
  let kind = "auto";
  const kindHint = h("p", { class: "muted small", style: "margin:8px 0 0" }, KINDS[kind].hint);
  const kindPick = cardPicker("kind", kindItems(Object.keys(KINDS)), kind);
  kindPick.addEventListener("change", () => {
    kind = kindPick.value;
    kindHint.textContent = KINDS[kind].hint;
  });
  const brief = h("textarea", { style: "min-height:70px", placeholder: "Optional: what this video should focus on, for example the new rostering screen" });
  const look = styleControls(p.defaults?.style || {}, p.defaults?.format || "", true);
  const output = h("select", {}, Object.entries(OUTPUTS).map(([k, v]) => h("option", { value: k }, v)));
  const newCard = h("div", { class: "card" },
    h("h2", {}, "Make a video"),
    h("p", { class: "muted small" }, "Pick a type, then Plan. You'll see the script before anything renders."),
    kindPick, kindHint,
    h("label", {}, "Brief"), brief,
    h("details", { style: "margin-top:12px" }, h("summary", { class: "muted small" }, "Size, style and file type for this video"), look.el,
      h("label", {}, "File type"), output,
      h("p", { class: "muted small" }, "WebM and ProRes keep a transparent background (pick background: transparent), for laying over other footage in an editor.")),
    h("div", { style: "margin-top:14px" }, h("button", { class: "primary", disabled: !p.sources.length && !p.assets.length, onclick: async () => {
      try {
        const v = await api("POST", `/projects/${id}/videos`, { kind, brief: brief.value, output: output.value, ...look.value() });
        location.hash = "#/v/" + v.id;
      } catch (e) { toast(e.message, true); }
    } }, p.sources.length || p.assets.length ? "Plan this video" : "Add your material first")));

  // Default look for every new video of this product
  const defaults = styleControls(p.defaults?.style || {}, p.defaults?.format || "", true);
  const lookCard = h("details", { class: "card" },
    h("summary", {}, h("b", {}, "Default look"), h("span", { class: "muted small" }, "  optional")),
    h("p", { class: "muted small" }, "New videos start with this size and style. You can change it per video."),
    defaults.el,
    h("div", { style: "margin-top:14px" }, h("button", { onclick: async () => {
      try {
        const v = defaults.value();
        await api("PATCH", "/projects/" + id, { defaults: { format: v.format || "", style: v.style || {} } });
        toast("Default look saved");
      } catch (e) { toast(e.message, true); }
    } }, "Save default look")));

  // Videos
  const hasVideos = !!(p.videos && p.videos.length);
  const videosCard = h("div", { class: hasVideos ? "videos-block first" : "videos-block" },
    h("h3", {}, "Videos"),
    p.videos && p.videos.length
      ? h("div", { class: "grid videos" }, p.videos.map(videoCard))
      : h("p", { class: "muted" }, "No videos yet. Pick a type above and press Plan this video."));

  mount(
    h("div", { class: "spread", style: "margin-bottom:20px" },
      h("div", {}, h("a", { href: "#/", class: "small" }, "All products"), h("h1", {}, p.name)),
      h("button", { class: "danger", onclick: async () => {
        if (!confirm(`Delete ${p.name} with all its sources, assets and videos?`)) return;
        await api("DELETE", "/projects/" + id).catch((e) => toast(e.message, true));
        location.hash = "#/";
      } }, "Delete product")),
    h("div", { class: "cols" },
      h("div", {}, brandCard, lookCard, rulesCard),
      h("div", {}, hasVideos ? videosCard : null, newCard, sourcesCard, assetsCard, hasVideos ? null : videosCard)));

  if (p.videos && p.videos.some((v) => BUSY.has(v.status))) pollTimer = setTimeout(reload, 3000);
}

// Size and style pickers. Empty choices mean "use the default for the kind or preset".
function styleControls(style, format, allowDefault) {
  const sel = (choices, value, labels) => {
    const el = h("select", {}, allowDefault ? h("option", { value: "" }, "Default") : null,
      choices.map((c) => h("option", { value: c }, labels ? labels[c] : c)));
    el.value = value || "";
    return el;
  };
  const deflt = allowDefault ? [{ value: "", label: "Default", hint: "Whatever the preset uses" }] : [];
  const f = {
    format: sel(Object.keys(FORMATS), format, FORMATS),
    preset: cardPicker("preset", [...(allowDefault ? [{ value: "", label: "Default", hint: "Fortnix look" }] : []),
      ...Object.entries(PRESETS).map(([k, v]) => ({ value: k, label: v.split(":")[0], hint: (v.split(":")[1] || "").trim() }))],
      style.preset || (allowDefault ? "" : "fortnix"), { small: true, defaultFile: "preset-fortnix.webm" }),
  };
  for (const [k, list] of Object.entries(STYLE_CHOICES)) f[k] = sel(list, style[k]);
  f.transition = cardPicker("transition", [...deflt, ...STYLE_CHOICES.transition.filter((t) => t !== "none").map((t) => ({ value: t, label: cap(t), hint: TRANSITION_HINTS[t] })),
    { value: "none", label: "None", hint: TRANSITION_HINTS.none, noPreview: true }], style.transition || "", { small: true, limit: 6 });
  f.text = cardPicker("text", [...deflt, ...STYLE_CHOICES.text.map((t) => ({ value: t, label: cap(t), hint: TEXT_HINTS[t] }))], style.text || "", { small: true, limit: 6 });
  const bgImage = h("input", { value: style.backgroundImage || "", placeholder: "asset:background.jpg" });
  const font = h("input", { value: style.headingFont || "", placeholder: "Georgia, serif" });
  const checks = {};
  for (const [k, label] of [["uppercase", "Capital headlines"], ["progressBar", "Progress bar"], ["watermark", "Logo in the corner"],
    ["lightLeaks", "Light leaks"], ["captions", "Word-by-word captions"], ["beatSync", "Cut on the beat"]]) {
    checks[k] = h("input", { type: "checkbox", checked: !!style[k] });
    checks[k].dataset.label = label;
  }
  const slider = (v) => {
    const el = h("input", { type: "number", min: "0", max: "1", step: "0.05", placeholder: "Default" });
    if (typeof v === "number") el.value = String(v);
    return el;
  };
  const grain = slider(style.grain);
  const vignette = slider(style.vignette);
  const field = (label, el) => h("div", { style: "flex:1;min-width:140px" }, h("label", {}, label), el);
  // "Pick for me": a new random look on every tap. Size, captions, beat sync, progress bar and
  // watermark stay as they are, because those depend on where the video goes, not on taste.
  const randomise = () => {
    f.preset.value = pick(Object.keys(PRESETS));
    f.transition.value = pick(STYLE_CHOICES.transition.filter((t) => t !== "none"));
    f.text.value = pick(STYLE_CHOICES.text);
    f.background.value = pick(STYLE_CHOICES.background.filter((b) => b !== "transparent" && (b !== "image" || bgImage.value.trim())));
    f.card.value = pick(STYLE_CHOICES.card);
    f.grade.value = pick(STYLE_CHOICES.grade);
    f.camera.value = pick(STYLE_CHOICES.camera);
    f.titleEffect.value = pick(STYLE_CHOICES.titleEffect);
    f.pace.value = allowDefault && Math.random() < 0.5 ? "" : pick(STYLE_CHOICES.pace);
    font.value = pick(["", "", "Georgia, serif", "Trebuchet MS, sans-serif", "Verdana, sans-serif", "Courier New, monospace", "Impact, sans-serif"]);
    grain.value = between(0.02, 0.14).toFixed(2);
    vignette.value = between(0.15, 0.5).toFixed(2);
    checks.uppercase.checked = Math.random() < 0.3;
    checks.lightLeaks.checked = Math.random() < 0.35;
    toast(`Picked: ${f.preset.value}, ${f.transition.value}, ${f.text.value} text, ${f.background.value}`);
  };
  const el = h("div", {},
    h("div", { class: "spread" }, h("span", { class: "muted small" }, "Leave any choice on Default, or let the app choose."),
      h("button", { type: "button", onclick: randomise }, "Pick for me")),
    field("Size", f.format),
    h("label", {}, "Style preset"), f.preset,
    h("label", {}, "Transition between scenes"), f.transition,
    h("label", {}, "Text motion"), f.text,
    h("div", { class: "row" }, field("Background", f.background)),
    h("div", { class: "row" }, field("Cards", f.card), field("Pace", f.pace), field("Headline font", font)),
    h("div", { class: "row" }, field("Colour grade", f.grade), field("Camera drift", f.camera), field("Headline effect", f.titleEffect)),
    h("div", { class: "row" }, field("Film grain (0 to 1)", grain), field("Vignette (0 to 1)", vignette)),
    field("Background image (for background: image)", bgImage),
    h("div", { class: "row", style: "margin-top:10px" }, Object.values(checks).map((c) =>
      h("label", { class: "row", style: "margin:0;color:var(--text);font-size:14px;gap:6px" }, c, c.dataset.label))));
  return {
    el,
    value() {
      const st = {};
      if (f.preset.value) st.preset = f.preset.value;
      for (const k of Object.keys(STYLE_CHOICES)) if (f[k].value) st[k] = f[k].value;
      if (bgImage.value.trim()) st.backgroundImage = bgImage.value.trim();
      if (font.value.trim()) st.headingFont = font.value.trim();
      for (const [k, el] of [["grain", grain], ["vignette", vignette]]) if (el.value !== "") st[k] = Math.max(0, Math.min(1, Number(el.value)));
      for (const [k, c] of Object.entries(checks)) if (c.checked) st[k] = true;
      const out = { style: st };
      if (f.format.value) out.format = f.format.value;
      return out;
    },
  };
}

function videoCard(v) {
  const k = KINDS[v.kind] || { label: v.kind };
  return h("a", { class: "card vcard", href: "#/v/" + v.id },
    h("div", { class: "thumb" }, v.hasThumb ? h("img", { src: withToken(`/api/videos/${v.id}/thumb?t=${Date.parse(v.updatedAt)}`), alt: "" }) : k.label),
    h("div", { class: "meta" },
      h("div", { class: "spread" }, h("b", {}, v.title || k.label), h("span", { class: "badge s-" + v.status }, statusText(v.status))),
      h("div", { class: "muted small" }, k.label + " · " + fmtTime(v.createdAt))));
}

async function showSource(pid, s) {
  try {
    const text = await api("GET", `/projects/${pid}/sources/${s.id}`, undefined, true);
    const dlg = h("dialog", { style: "max-width:820px;width:90vw;background:var(--panel);color:var(--text);border:1px solid var(--line);border-radius:14px" },
      h("div", { class: "spread" }, h("h2", {}, s.title), h("button", { onclick: () => dlg.close() }, "Close")),
      h("pre", { style: "max-height:60vh;white-space:pre-wrap" }, text));
    document.body.append(dlg);
    dlg.addEventListener("close", () => dlg.remove());
    dlg.showModal();
  } catch (e) { toast(e.message, true); }
}

// ---------- one video ----------

async function viewVideo(id) {
  const v = await api("GET", "/videos/" + id);
  const k = KINDS[v.kind] || { label: v.kind, ratio: "" };
  const reload = () => viewVideo(id);
  let plan = v.plan ? JSON.parse(JSON.stringify(v.plan)) : null;

  const header = h("div", { class: "spread", style: "margin-bottom:20px" },
    h("div", {},
      h("a", { href: "#/p/" + v.projectId, class: "small" }, "Back to product"),
      h("h1", {}, v.title || k.label),
      h("div", { class: "row" },
        h("span", { class: "badge s-" + v.status }, statusText(v.status)),
        h("span", { class: "muted small" }, `${k.label} · ${k.ratio}${v.duration ? " · " + v.duration.toFixed(1) + " s" : ""} · planned by ${v.planner || "..."}`))),
    h("div", { class: "row" }, actions()));

  // Where this video is, as five steps, with a plain sentence on what happens next.
  const STEPS = ["Plan", "Check", "Approve", "Render", "Share"];
  const at = { planning: 0, failed: 0, blocked: 1, planned: 2, approved: 3, queued: 3, rendering: 3, render_failed: 3, rendered: 4 }[v.status] ?? 0;
  const nextLine = {
    planning: "Claude is writing the script from your material. This page updates by itself.",
    failed: "Planning stopped. The reason is below; Plan again usually fixes it.",
    blocked: "Some lines say things your material doesn't. Edit them in the script below, then save.",
    planned: "Read the script below. If it looks right, approve and render.",
    approved: "Approved. Press Render video when you're ready.",
    queued: "Waiting for the renderer.",
    rendering: "Rendering. You can leave this page; it keeps going.",
    render_failed: "The render stopped. The log is below; Render again often works.",
    rendered: "Your video is ready. Download it or post it below.",
  }[v.status] || "";
  const stepper = h("div", { class: "card steps-card" },
    h("ol", { class: "steps" }, STEPS.map((name, i) =>
      h("li", { class: i < at ? "done" : i === at ? (["failed", "render_failed", "blocked"].includes(v.status) ? "now bad" : "now") : "" }, name))),
    nextLine ? h("p", { class: "small", style: "margin:10px 0 0" }, nextLine) : null);

  function actions() {
    const out = [];
    if (v.status === "planned") {
      out.push(h("button", { class: "primary", onclick: async () => {
        try {
          await api("POST", `/v1/videos/${id}/approve`, { render: true });
          toast("Approved. Rendering now.");
          reload();
        } catch (e) { toast(e.message, true); }
      } }, "Approve and render"));
      out.push(h("button", { onclick: () => act("approve", "Approved") }, "Approve only"));
    }
    if (v.status === "blocked") out.push(h("button", { class: "primary", onclick: () => editCard.scrollIntoView({ behavior: "smooth" }) }, "Fix the script"));
    if (v.status === "approved" || v.status === "rendered" || v.status === "render_failed")
      out.push(h("button", { class: v.status === "approved" ? "primary" : "", onclick: () => act("render", "Render queued") }, v.status === "approved" ? "Render video" : "Render again"));
    if (!BUSY.has(v.status)) out.push(h("button", { onclick: () => act("replan", "Planning again") }, "Plan again"));
    if (v.hasFile) out.push(h("a", { class: "btn", href: withToken(`/api/videos/${id}/file?download=1`) }, "Download " + ({ webm: "WebM", gif: "GIF", prores: "ProRes" }[v.output] || "MP4")));
    if (v.status !== "rendering") out.push(h("button", { class: "danger", onclick: async () => {
      if (!confirm("Delete this video?")) return;
      await api("DELETE", "/videos/" + id).catch((e) => toast(e.message, true));
      location.hash = "#/p/" + v.projectId;
    } }, "Delete"));
    return out;
  }
  async function act(what, msg) {
    try {
      await api("POST", `/videos/${id}/${what}`);
      toast(msg);
      reload();
    } catch (e) { toast(e.message, true); }
  }

  // Player / progress
  let stage;
  if (v.hasFile && v.status !== "rendering" && (v.output === "gif" || v.output === "prores")) {
    stage = h("div", { class: "card" },
      v.output === "gif" ? h("img", { src: withToken(`/api/videos/${id}/file?t=${Date.parse(v.updatedAt)}`), alt: "", style: "width:100%" })
        : h("p", { class: "muted" }, "ProRes files do not play in a browser. Download it and open it in your editor."));
  } else if (v.hasFile && v.status !== "rendering") {
    stage = h("div", { class: "card" },
      h("video", { controls: true, preload: "metadata", src: withToken(`/api/videos/${id}/file?t=${Date.parse(v.updatedAt)}`),
        poster: v.hasThumb ? withToken(`/api/videos/${id}/thumb?t=${Date.parse(v.updatedAt)}`) : null }));
  } else if (BUSY.has(v.status)) {
    const pct = Math.round((v.progress || 0) * 100);
    stage = h("div", { class: "card" },
      h("h2", {}, v.status === "planning" ? "Planning from your sources..." : v.status === "queued" ? "Waiting for the renderer..." : `Rendering ${pct}%`),
      h("div", { class: "progress" }, h("div", { style: `width:${v.status === "rendering" ? pct : v.status === "planning" ? 30 : 5}%` })),
      v.log && v.log.length ? h("pre", { style: "margin-top:14px" }, v.log.slice(-8).join("\n")) : null);
  } else if (v.error) {
    stage = h("div", { class: "card" },
      h("h2", {}, v.status === "render_failed" ? "The render did not finish" : "Planning did not finish"),
      h("pre", { style: "white-space:pre-wrap" }, v.error),
      v.log && v.log.length ? h("details", {}, h("summary", { class: "muted small" }, "Log"), h("pre", {}, v.log.join("\n"))) : null);
  }

  // Checks
  const decided = v.decisions && v.decisions.length
    ? h("div", { class: "card" }, h("h2", {}, "What the app decided"),
        h("ul", { class: "decisions" }, v.decisions.map((d) => h("li", { class: "small" }, d))),
        h("p", { class: "hint" }, "Change any of it in Size and style, the brand kit or the script."))
    : null;
  const checks = h("div", { class: "card" }, h("h2", {}, "Claim checks"), guardView(v.guard), aiView(v.aiCheck),
    v.status === "blocked" ? h("p", { class: "note", style: "margin-top:12px" }, "This plan is blocked until every error is fixed. Edit the text below so it only says what your sources say, then save.") : null);

  // Editor
  const editor = plan ? planEditor(plan, v) : h("p", { class: "muted" }, "The plan appears here once it is ready.");
  const editCard = h("div", { class: "card" },
    h("div", { class: "spread" }, h("h2", { style: "margin:0" }, "Script"),
      plan && !BUSY.has(v.status) ? h("button", { onclick: async (e) => {
        e.target.disabled = true;
        try {
          await api("PUT", `/videos/${id}/plan`, { props: plan });
          toast("Saved and checked again");
          reload();
        } catch (err) { toast(err.message, true); e.target.disabled = false; }
      } }, "Save and re-check") : null),
    h("p", { class: "muted small" }, "Any edit is checked again against your sources before it can be approved."),
    editor);

  // Size and style of this video
  const look = styleControls(v.style || {}, v.format || "", true);
  const lookCard = h("details", { class: "card" }, h("summary", {}, h("b", {}, "Size and style"),
      h("span", { class: "muted small" }, `  ${v.format || "default size"} · ${(v.style && v.style.preset) || "default style"}`)),
    look.el,
    !BUSY.has(v.status) ? h("div", { style: "margin-top:14px" }, h("button", { onclick: async () => {
      try {
        const val = look.value();
        await api("PATCH", "/videos/" + id, { format: val.format || "", style: val.style || {} });
        toast("Saved. Approve again, then render.");
        reload();
      } catch (e) { toast(e.message, true); }
    } }, "Save size and style")) : null);

  const settings = await api("GET", "/settings").catch(() => null);
  const studioCard = plan ? studioPanel(v, reload, settings) : null;

  const posting = (v.posts || []).some((p) => p.status === "pending" || p.status === "posting");
  const publishCard = v.status === "rendered" ? await publishPanel(v) : null;

  mount(header, stepper, h("div", { class: "cols" }, h("div", {}, decided, checks, lookCard), h("div", {}, stage, publishCard, editCard, studioCard)));
  const studioBusy = v.storyboard?.status === "rendering" || v.voiceOver?.status === "generating";
  if (BUSY.has(v.status) || posting || studioBusy) pollTimer = setTimeout(reload, 2500);
}

// Storyboard, visual check and voice-over: look at the frames before the full render.
function studioPanel(v, reload, settings) {
  const id = v.id;
  // Say up front why voice-over can't run, instead of an error after the tap.
  const hasVoiceText = (v.plan?.scenes || []).some((s) => (s.voiceover || "").trim());
  const voiceBlocked = !settings?.voiceEngineInUse
    ? h("p", { class: "hint" }, "No voice is set up yet. Install Kokoro (free, on this device) or add an ElevenLabs key. ", howTo("kokoro", "How"))
    : !hasVoiceText ? h("p", { class: "hint" }, "Add a voice-over line to a scene in the script below, then save, to turn this on.") : null;
  const busy = BUSY.has(v.status);
  const sb = v.storyboard;
  const vc = v.visualCheck;
  const vo = v.voiceOver;
  const post = async (what, msg) => {
    try {
      await api("POST", `/videos/${id}/${what}`);
      toast(msg);
      reload();
    } catch (e) { toast(e.message, true); }
  };
  const shots = sb && sb.status === "ready" && sb.shots?.length
    ? h("div", { class: "grid", style: "grid-template-columns:repeat(auto-fill,minmax(150px,1fr));gap:10px;margin-top:12px" },
        sb.shots.map((s) => h("figure", { style: "margin:0" },
          h("img", { src: withToken(`/api/videos/${id}/storyboard/${encodeURIComponent(s.file)}?t=${Date.parse(sb.at)}`), alt: "", style: "width:100%;border-radius:8px;border:1px solid var(--line)" }),
          h("figcaption", { class: "muted small" }, `${s.label} · ${s.seconds.toFixed(1)} s`))))
    : null;
  let check = null;
  if (vc) {
    if (vc.skipped) check = h("p", { class: "muted small" }, vc.note || "The visual check was skipped.");
    else if (vc.ok && !(vc.issues || []).length) check = h("p", { class: "small", style: "color:var(--good, #3ddc97)" }, "Claude looked at every frame and found no visual problems.");
    else check = h("div", {},
      h("ul", { class: "list" }, (vc.issues || []).map((i) => h("li", {},
        h("div", {}, h("b", {}, i.label || `Frame ${i.frame}`), h("div", { class: "small" }, i.problem),
          i.fix ? h("div", { class: "muted small" }, "Fix: " + i.fix) : null)))),
      h("button", { disabled: busy, onclick: () => post("fix", "Planning again to fix these") }, "Fix these problems"));
  }
  return h("div", { class: "card" },
    h("h2", {}, "Storyboard and checks"),
    h("p", { class: "muted small" }, "Render one frame from each part, and have Claude look at them for overlaps, cut-off text, low contrast and empty frames before you render the whole video."),
    h("div", { class: "row" },
      h("button", { disabled: busy || sb?.status === "rendering", onclick: () => post("storyboard", "Making the storyboard") },
        sb?.status === "rendering" ? "Making storyboard..." : sb ? "Storyboard again" : "Make a storyboard"),
      h("button", { disabled: busy || vo?.status === "generating" || !!voiceBlocked, onclick: () => post("voiceover", "Generating the voice-over") },
        vo?.status === "generating" ? "Generating voice-over..." : vo?.status === "ready" ? "Voice-over again" : "Add voice-over")),
    voiceBlocked,
    sb?.status === "failed" ? h("pre", { style: "white-space:pre-wrap;margin-top:10px" }, sb.error || "The storyboard did not finish.") : null,
    vo?.status === "failed" ? h("pre", { style: "white-space:pre-wrap;margin-top:10px" }, vo.error || "The voice-over did not finish.") : null,
    vo?.status === "ready" ? h("p", { class: "muted small" }, `Voice-over ready for ${vo.scenes} scene(s). Approve and render to hear it.`) : null,
    shots, check);
}

async function publishPanel(v) {
  let accounts = [];
  try {
    accounts = (await api("GET", "/integrations")).accounts;
  } catch { /* shown below */ }
  const posts = (v.posts || []).slice().reverse();
  const list = posts.length
    ? h("ul", { class: "list" }, posts.map((p) => h("li", {},
        h("div", {}, h("b", {}, p.accountName), h("span", { class: "muted small" }, " " + (PLATFORM_LABEL[p.platform] || p.platform)),
          p.error ? h("div", { class: "small", style: "color:var(--bad)" }, p.error) : null),
        h("div", { class: "row" },
          h("span", { class: "badge " + ({ posted: "s-rendered", failed: "s-failed" }[p.status] || "s-rendering") }, p.status),
          p.url ? h("a", { href: p.url, target: "_blank", rel: "noopener noreferrer" }, "Open") : null))))
    : null;
  if (!accounts.length) {
    return h("div", { class: "card" }, h("h2", {}, "Publish"),
      h("p", { class: "muted" }, "Connect Facebook, Instagram, YouTube, TikTok or an automation webhook in ", h("a", { href: "#/integrations" }, "Integrations"), " to post this video."), list);
  }
  let caption = "";
  try { caption = (await api("GET", `/videos/${v.id}/caption`)).caption; } catch { /* empty */ }
  const text = h("textarea", { style: "min-height:110px" }, caption);
  const boxes = accounts.map((a) => {
    const c = h("input", { type: "checkbox", value: a.id });
    return { c, el: h("label", { class: "row", style: "margin:4px 0;color:var(--text);font-size:14px;gap:8px" }, c, `${a.name} (${PLATFORM_LABEL[a.platform] || a.platform})`) };
  });
  return h("div", { class: "card" },
    h("h2", {}, "Publish"),
    h("p", { class: "muted small" }, "The caption is checked against your sources before anything is posted."),
    boxes.map((b) => b.el),
    h("label", {}, "Caption"), text,
    h("div", { style: "margin-top:12px" }, h("button", { class: "primary", onclick: async (e) => {
      const ids = boxes.filter((b) => b.c.checked).map((b) => b.c.value);
      if (!ids.length) return toast("Choose where to post", true);
      if (!confirm(`Post this video to ${ids.length} account${ids.length === 1 ? "" : "s"}? This is public on those accounts.`)) return;
      e.target.disabled = true;
      try {
        await api("POST", `/videos/${v.id}/publish`, { accountIds: ids, caption: text.value });
        toast("Publishing started");
        viewVideo(v.id);
      } catch (err) { toast(err.message, true); e.target.disabled = false; }
    } }, "Publish")),
    list);
}

function guardView(g) {
  if (!g) return h("p", { class: "muted" }, "Not checked yet.");
  const head = g.ok
    ? h("p", {}, h("span", { class: "badge s-rendered" }, "passed"), ` ${g.checked_strings} lines checked against your sources.`)
    : h("p", {}, h("span", { class: "badge s-failed" }, `${g.errors} error${g.errors === 1 ? "" : "s"}`), ` in ${g.checked_strings} lines.`);
  const issues = (g.issues || []).map((i) =>
    h("li", { class: i.severity },
      h("div", {}, h("b", {}, i.rule), " ", i.detail),
      h("code", {}, i.path),
      i.text ? h("div", { class: "small muted" }, i.text) : null));
  return h("div", {}, h("h3", {}, "Guardrail"), head, issues.length ? h("ul", { class: "issues" }, issues) : null);
}

function aiView(a) {
  if (!a) return null;
  if (a.skipped) return h("div", { style: "margin-top:14px" }, h("h3", {}, "Second check by Claude"),
    h("p", { class: "muted small" }, a.note || "Skipped because no Claude backend is set. Add an API key or Claude Code in Settings to turn it on."));
  return h("div", { style: "margin-top:14px" }, h("h3", {}, "Second check by Claude"),
    a.ok ? h("p", {}, h("span", { class: "badge s-rendered" }, "agrees"), " Every claim is supported by your sources.")
      : h("p", {}, h("span", { class: "badge s-blocked" }, "concerns")),
    a.issues && a.issues.length ? h("ul", { class: "issues" }, a.issues.map((t) => h("li", { class: "warning" }, t))) : null,
    a.note ? h("p", { class: "muted small" }, a.note) : null);
}

function field(label, obj, key, opts = {}) {
  const el = opts.area
    ? h("textarea", { style: "min-height:60px", oninput: (e) => (obj[key] = e.target.value || undefined) }, obj[key] || "")
    : h("input", { value: obj[key] ?? "", placeholder: opts.placeholder || "", oninput: (e) => {
        const v = e.target.value;
        obj[key] = v === "" ? undefined : key === "seconds" ? Number(v) || undefined : v;
      } });
  return h("div", {}, h("label", {}, label), el);
}

function planEditor(plan, v) {
  const box = h("div", {});
  const draw = () => {
    const parts = [
      field("Title", plan, "title"),
      field("Subtitle", plan, "subtitle"),
    ];
    if (v.kind === "release" && plan.release) {
      const rel = plan.release;
      parts.push(h("div", { class: "row" }, h("div", {}, field("Version", rel, "version")), h("div", {}, field("Date", rel, "date"))));
      (rel.items || []).forEach((it, i) => {
        const sel = h("select", { onchange: (e) => (it.type = e.target.value) },
          ["new", "improved", "fixed"].map((t) => h("option", { value: t }, t)));
        sel.value = it.type;
        parts.push(h("div", { class: "scene row" }, h("div", { style: "flex:0 0 120px" }, sel),
          h("input", { value: it.text, oninput: (e) => (it.text = e.target.value) }),
          h("button", { class: "link", onclick: () => { rel.items.splice(i, 1); draw(); } }, "Remove")));
      });
    }
    (plan.scenes || []).forEach((s, i) => {
      const bullets = h("textarea", { style: "min-height:56px", placeholder: "One per line",
        oninput: (e) => { const b = e.target.value.split("\n").map((x) => x.trim()).filter(Boolean); s.bullets = b.length ? b : undefined; } },
        (s.bullets || []).join("\n"));
      const layout = h("select", { onchange: (e) => { s.layout = e.target.value === "auto" ? undefined : e.target.value; draw(); } },
        LAYOUTS.map((l) => h("option", { value: l }, l)), s.layout === "changes" ? h("option", { value: "changes" }, "changes") : null);
      layout.value = s.layout || "auto";
      const camera = h("select", { onchange: (e) => (s.camera = e.target.value || undefined) }, CAMERAS.map((c) => h("option", { value: c }, c || "default")));
      camera.value = s.camera || "";
      const lay = s.layout || "auto";
      const extra = [];
      if (lay === "stat") {
        s.stat = s.stat || { value: "" };
        extra.push(h("div", { class: "row" }, h("div", {}, field("Number (exactly as in your sources)", s.stat, "value")), h("div", { style: "flex:2 1 240px" }, field("What it counts", s.stat, "label"))));
      }
      if (lay === "quote") {
        s.quote = s.quote || { text: "" };
        extra.push(field("Quote (word for word from your sources)", s.quote, "text", { area: true }), field("Who said it", s.quote, "author"));
      }
      if (lay === "chart") {
        s.chart = s.chart || { items: [] };
        const rows = h("textarea", { style: "min-height:70px", placeholder: "Label | value, one bar per line, e.g. Approved same day | 98%",
          oninput: (e) => { s.chart.items = e.target.value.split("\n").map((l) => l.split("|")).filter((x) => x.length === 2 && x[0].trim() && x[1].trim()).map(([l, v]) => ({ label: l.trim(), value: v.trim() })); } },
          (s.chart.items || []).map((it) => `${it.label} | ${it.value}`).join("\n"));
        extra.push(h("div", {}, h("label", {}, "Bars"), rows));
      }
      if (lay === "chart") {
        const type = h("select", { onchange: (e) => (s.chart.type = e.target.value || undefined) }, ["", "bar", "line", "donut"].map((t) => h("option", { value: t }, t || "bars")));
        type.value = s.chart.type || "";
        extra.push(h("div", {}, h("label", {}, "Chart type"), type));
      }
      if (lay === "lottie") extra.push(field("Lottie file", s, "lottie", { placeholder: "asset:animation.lottie.json" }));
      if (lay === "terminal") {
        s.terminal = s.terminal || { lines: [] };
        const rows = h("textarea", { style: "min-height:90px;font-family:ui-monospace,monospace;font-size:13px", placeholder: "$ npm install your-cli\nOutput lines without a $\n$ your-cli login",
          oninput: (e) => {
            const out = [];
            for (const line of e.target.value.split("\n")) {
              if (line.startsWith("$ ")) out.push({ cmd: line.slice(2) });
              else if (line.trim()) {
                const last = out[out.length - 1];
                if (last && !last.out) last.out = line; else if (last) last.out += "\n" + line; else out.push({ out: line });
              }
            }
            s.terminal.lines = out;
          } },
          (s.terminal.lines || []).map((l) => [l.cmd ? "$ " + l.cmd : null, l.out || null].filter(Boolean).join("\n")).join("\n"));
        extra.push(field("Window title", s.terminal, "title", { placeholder: "zsh" }), h("div", {}, h("label", {}, "Commands (start with $) and their output, copied from your docs"), rows));
      }
      if (lay === "code") {
        s.code = s.code || { code: "" };
        const hl = h("input", { value: (s.code.highlight || []).join(", "), placeholder: "3, 4",
          oninput: (e) => { const n = e.target.value.split(/[ ,]+/).map(Number).filter((x) => x > 0); s.code.highlight = n.length ? n : undefined; } });
        extra.push(h("div", { class: "row" }, h("div", {}, field("File name", s.code, "filename")), h("div", {}, field("Language", s.code, "language", { placeholder: "ts" })),
            h("div", {}, h("label", {}, "Highlight lines"), hl)),
          h("div", {}, h("label", {}, "Code, copied from your docs"), h("textarea", { style: "min-height:120px;font-family:ui-monospace,monospace;font-size:13px", oninput: (e) => (s.code.code = e.target.value) }, s.code.code || "")));
      }
      if (lay === "video") extra.push(field("Video clip", s, "video", { placeholder: "asset:clip.mp4" }));
      if (lay === "screenshot" || lay === "feature" || lay === "auto") {
        const dev = h("select", { onchange: (e) => (s.device = e.target.value || undefined) }, DEVICES.map((d) => h("option", { value: d }, d || "no frame")));
        dev.value = s.device || "";
        extra.push(h("div", {}, h("label", {}, "Device frame"), dev));
      }
      extra.push(field("Voice-over (what the narrator says, from your sources)", s, "voiceover", { area: true }));
      parts.push(h("div", { class: "scene" },
        h("div", { class: "spread" }, h("b", {}, `Scene ${i + 1}`),
          h("div", { class: "scene-actions" },
            i > 0 ? h("button", { class: "link", onclick: () => { plan.scenes.splice(i - 1, 0, plan.scenes.splice(i, 1)[0]); draw(); } }, "Up") : null,
            plan.scenes.length > 1 ? h("button", { class: "link", onclick: () => { plan.scenes.splice(i, 1); draw(); } }, "Remove") : null)),
        h("div", { class: "row" }, h("div", {}, h("label", {}, "Layout"), layout), h("div", {}, h("label", {}, "Camera"), camera),
          h("div", {}, field("Seconds", s, "seconds", { placeholder: "auto" }))),
        field("Headline", s, "headline"),
        ["quote", "stat", "chart", "terminal", "code", "audiogram"].includes(lay) ? null : field("Body", s, "body", { area: true }),
        ...extra,
        lay === "feature" || lay === "steps" || lay === "auto" || lay === "kinetic" ? h("div", {}, h("label", {}, lay === "steps" ? "Steps, in order" : lay === "kinetic" ? "Phrases, one per line" : "Bullets"), bullets) : null,
        lay === "screenshot" || lay === "auto" || lay === "feature" ? h("div", { class: "row" },
          h("div", {}, field("Image", s, "image", { placeholder: "asset:screenshot.png" })),
          h("div", {}, field("Caption", s, "caption"))) : null));
    });
    parts.push(h("button", { class: "link", style: "color:var(--teal)", onclick: () => { plan.scenes = plan.scenes || []; plan.scenes.push({ headline: "" }); draw(); } }, "Add a scene"));
    if (plan.cta) parts.push(h("div", { class: "row" },
      h("div", {}, field("Call to action", plan.cta, "text")),
      h("div", {}, field("Link shown", plan.cta, "url"))));
    parts.push(h("details", { style: "margin-top:14px" }, h("summary", { class: "muted small" }, "Raw props (advanced)"),
      h("textarea", { style: "min-height:220px;font-family:ui-monospace,monospace;font-size:12px", onchange: (e) => {
        try {
          const next = JSON.parse(e.target.value);
          for (const key of Object.keys(plan)) delete plan[key];
          Object.assign(plan, next);
          draw();
        } catch { toast("That is not valid JSON", true); }
      } }, JSON.stringify(plan, null, 2))));
    box.replaceChildren(...parts);
  };
  draw();
  return box;
}

// ---------- automations ----------

const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

function triggerText(t) {
  switch (t.type) {
    case "daily": return `Every day at ${t.at}`;
    case "weekly": return `Every ${WEEKDAYS[t.weekday || 0]} at ${t.at}`;
    case "hours": return t.hours === 1 ? "Every hour" : `Every ${t.hours} hours`;
    case "folder": return `When new files land in ${t.folder}`;
  }
  return "Only when you run it";
}

async function viewAutomations() {
  const [list, projects, ig] = await Promise.all([api("GET", "/automations"), api("GET", "/projects"), api("GET", "/integrations").catch(() => ({ accounts: [] }))]);
  const reload = () => viewAutomations();

  // The form to add one.
  const name = h("input", { placeholder: "For example: Monday promo" });
  const product = h("select", {}, projects.map((p) => h("option", { value: p.id }, p.name)));
  const ttype = h("select", {},
    h("option", { value: "daily" }, "Every day"), h("option", { value: "weekly" }, "Every week"),
    h("option", { value: "hours" }, "Every few hours"), h("option", { value: "folder" }, "When new files land in a folder"),
    h("option", { value: "manual" }, "Only when I run it"));
  const at = h("input", { type: "time", value: "09:00" });
  const weekday = h("select", {}, WEEKDAYS.map((d, i) => h("option", { value: String(i) }, d)));
  weekday.value = "1";
  const hours = h("input", { type: "number", min: "1", max: "720", value: "24" });
  const folder = h("input", { placeholder: "/data/data/com.termux/files/home/storage/pictures/Fortnix" });
  const atBox = h("div", {}, h("label", {}, "Time (this device's clock)"), at);
  const dayBox = h("div", {}, h("label", {}, "Day"), weekday);
  const hoursBox = h("div", {}, h("label", {}, "Every how many hours"), hours);
  const folderBox = h("div", { style: "flex-basis:100%" }, h("label", {}, "Folder on this device"), folder,
    h("p", { class: "hint" }, "New pictures, clips, audio and text files in it are added to the product, then a video is made. Files already there are left alone. In Termux, run termux-setup-storage once to reach your phone's folders."));
  const showTrigger = () => {
    const t = ttype.value;
    atBox.hidden = !(t === "daily" || t === "weekly");
    dayBox.hidden = t !== "weekly";
    hoursBox.hidden = t !== "hours";
    folderBox.hidden = t !== "folder";
  };
  ttype.addEventListener("change", showTrigger);
  showTrigger();
  const kind = h("select", {}, Object.entries(KINDS).map(([k, v]) => h("option", { value: k }, v.label)));
  const preset = h("select", {}, h("option", { value: "" }, "Product default"), Object.entries(PRESETS).map(([k, v]) => h("option", { value: k }, v.split(":")[0])));
  const brief = h("input", { placeholder: "Optional: what each video should focus on" });
  const render = h("input", { type: "checkbox" });
  const accBoxes = (ig.accounts || []).map((a) => ({ a, c: h("input", { type: "checkbox", value: a.id }) }));
  const pubBox = h("div", { class: "checkgrid" }, accBoxes.map(({ a, c }) => h("label", { class: "row", style: "margin:0;font-weight:500" }, c, `${a.name} (${PLATFORM_LABEL[a.platform] || a.platform})`)));
  const add = async (e) => {
    e.preventDefault();
    const trigger = { type: ttype.value };
    if (trigger.type === "daily" || trigger.type === "weekly") trigger.at = at.value;
    if (trigger.type === "weekly") trigger.weekday = Number(weekday.value);
    if (trigger.type === "hours") trigger.hours = Number(hours.value);
    if (trigger.type === "folder") trigger.folder = folder.value.trim();
    const publish = accBoxes.filter((x) => x.c.checked).map((x) => ({ accountId: x.a.id }));
    try {
      await api("POST", "/automations", { name: name.value.trim(), projectId: product.value, trigger, kind: kind.value,
        style: preset.value ? { preset: preset.value } : undefined, brief: brief.value.trim(), autoRender: render.checked, publish });
      toast("Automation added");
      reload();
    } catch (err) { toast(err.message, true); }
  };
  const form = projects.length
    ? h("form", { class: "card", onsubmit: add },
        h("h2", {}, "New automation"),
        h("p", { class: "muted small" }, "Runs on this device while the server is on. Each run makes a new video about the product from its latest material."),
        h("div", { class: "row" }, h("div", {}, h("label", {}, "Name"), name), h("div", {}, h("label", {}, "Product"), product)),
        h("div", { class: "row" }, h("div", {}, h("label", {}, "When"), ttype), atBox, dayBox, hoursBox, folderBox),
        h("div", { class: "row" }, h("div", {}, h("label", {}, "Video type"), kind), h("div", {}, h("label", {}, "Look"), preset)),
        h("label", {}, "Brief"), brief,
        h("label", { class: "row", style: "margin-top:14px;font-weight:500" }, render, "Approve and render on its own when the claim checks pass"),
        accBoxes.length ? h("div", {}, h("label", {}, "Then post to (needs the box above)"), pubBox) : h("p", { class: "hint" }, "Connect accounts in Integrations to post automatically."),
        h("div", { style: "margin-top:16px" }, h("button", { class: "primary", type: "submit" }, "Add automation")))
    : h("div", { class: "card" }, h("h2", {}, "New automation"), h("p", { class: "muted" }, "Add a product first, then come back here."), h("a", { class: "btn", href: "#/" }, "Add a product"));

  const cards = list.map((a) => {
    const lastRun = a.runs[0];
    const toggle = h("button", { onclick: async () => {
      await api("PATCH", "/automations/" + a.id, { enabled: !a.enabled }).catch((e) => toast(e.message, true));
      reload();
    } }, a.enabled ? "Pause" : "Resume");
    const runNow = h("button", { class: "primary", onclick: async () => {
      try {
        const r = await api("POST", `/automations/${a.id}/run`);
        toast("Making a video");
        const vid = r.runs[0]?.videoId;
        if (vid) location.hash = "#/v/" + vid;
        else reload();
      } catch (e) { toast(e.message, true); }
    } }, "Run now");
    const del = h("button", { class: "danger", onclick: async () => {
      if (!confirm(`Delete the automation "${a.name}"? Its videos stay.`)) return;
      await api("DELETE", "/automations/" + a.id).catch((e) => toast(e.message, true));
      reload();
    } }, "Delete");
    const history = a.runs.length
      ? h("ul", { class: "list" }, a.runs.slice(0, 8).map((r) => h("li", {},
          h("div", {}, h("div", { class: "small" }, fmtTime(r.at)), h("div", { class: "muted small" }, r.reason)),
          r.error ? h("span", { class: "badge s-failed" }, r.error)
            : r.videoId ? h("a", { href: "#/v/" + r.videoId }, h("span", { class: "badge s-" + (r.status || "") }, statusText(r.status) || r.status)) : null)))
      : h("p", { class: "muted small" }, "No runs yet.");
    return h("div", { class: "card auto-card" },
      h("div", { class: "spread" },
        h("div", {}, h("h2", { style: "margin:0" }, a.name), h("div", { class: "muted small" }, `${a.product || "Deleted product"} · ${KINDS[a.kind]?.label || a.kind}${a.autoRender ? " · renders on its own" : " · waits for your approval"}${a.publish?.length ? ` · posts to ${a.publish.length} account${a.publish.length === 1 ? "" : "s"}` : ""}`)),
        h("span", { class: "badge " + (a.enabled ? "s-rendered" : "") }, a.enabled ? "On" : "Paused")),
      h("div", { class: "facts", style: "margin-top:12px" },
        h("div", {}, h("span", {}, "When"), triggerText(a.trigger)),
        a.nextRun ? h("div", {}, h("span", {}, "Next run"), fmtTime(a.nextRun)) : null,
        lastRun ? h("div", {}, h("span", {}, "Last run"), fmtTime(lastRun.at)) : null),
      h("div", { class: "row", style: "margin-top:12px" }, runNow, toggle, del),
      h("details", { style: "margin-top:12px" }, h("summary", { class: "muted small" }, `History (${a.runs.length})`), history));
  });

  mount(
    h("div", { class: "spread", style: "margin-bottom:6px" }, h("h1", { style: "margin:0" }, "Automations"),
      h("span", { class: "muted small" }, "CLI: fnx auto list, fnx auto add, fnx auto run")),
    h("p", { class: "muted", style: "max-width:760px" }, "Videos about your products, made on this device on a schedule or when new files arrive. Nothing is posted unless you tick accounts below."),
    h("div", { class: "cols" },
      form,
      h("div", {}, cards.length ? cards : h("div", { class: "card" }, h("h2", {}, "No automations yet"),
        h("p", { class: "muted" }, "Add one to get a fresh promo every Monday, or a video each time you save new screenshots to a folder.")))));
  if (list.some((a) => a.runs.some((r) => BUSY.has(r.status)))) pollTimer = setTimeout(reload, 4000);
}

// ---------- key guide ----------

// A small "How to get this" link to the step-by-step guide for one key.
const howTo = (id, text = "How to get this") => h("a", { class: "howto", href: "#/keys/" + id }, text);

// The same Kokoro voices as voice/kokoro.mjs.
const KOKORO_VOICES = {
  af_heart: "Heart (US, female, warm)", af_bella: "Bella (US, female)", af_nicole: "Nicole (US, female, soft)", af_sarah: "Sarah (US, female)",
  af_sky: "Sky (US, female)", am_michael: "Michael (US, male)", am_fenrir: "Fenrir (US, male, deep)", am_puck: "Puck (US, male, lively)",
  bf_emma: "Emma (UK, female)", bf_isabella: "Isabella (UK, female)", bm_george: "George (UK, male)", bm_fable: "Fable (UK, male)",
};

async function viewKeys(open) {
  const list = await api("GET", "/guide/keys");
  const sections = [];
  let cur = null;
  for (const { key: k, done } of list) {
    if (!cur || cur.name !== k.section) {
      cur = { name: k.section, items: [] };
      sections.push(cur);
    }
    const body = h("div", { class: "guide-body" },
      h("p", {}, k.what),
      h("div", { class: "facts" },
        h("div", {}, h("span", {}, "Needed"), k.need),
        h("div", {}, h("span", {}, "Cost"), k.cost),
        k.where ? h("div", {}, h("span", {}, "Where"), h("a", { href: k.where, target: "_blank", rel: "noopener noreferrer" }, k.where.replace(/^https:\/\//, ""))) : null),
      h("ol", { class: "guide-steps" }, k.steps.map((st) => h("li", {}, st))),
      h("p", { class: "small" }, h("b", {}, "Where it goes: "), k.paste),
      k.env ? h("p", { class: "small" }, h("b", {}, "Environment variable: "), h("code", {}, k.env)) : null,
      k.cli ? h("div", { class: "small" }, h("b", {}, "CLI"), h("pre", {}, k.cli)) : null,
      ...(k.notes || []).map((n) => h("p", { class: "note small", style: "margin-top:10px" }, n)));
    const det = h("details", { class: "card guide", id: "key-" + k.id, open: k.id === open },
      h("summary", {}, h("b", {}, k.title), h("span", { class: "badge " + (done ? "s-rendered" : "") }, done ? "Set up" : "Not set")), body);
    cur.items.push(det);
  }
  mount(
    h("div", { class: "spread", style: "margin-bottom:8px" }, h("div", {}, h("a", { href: "#/settings", class: "small" }, "Settings"), h("h1", {}, "Where to get each key"))),
    h("p", { class: "muted", style: "max-width:760px" }, "None of these are needed to make videos: the offline engine works with no key. Open one for the steps. The same guide is in docs/keys.md, and fnx keys prints it."),
    ...sections.map((sec) => h("section", { style: "margin-top:22px" }, h("h3", {}, sec.name), ...sec.items)));
  if (open) document.getElementById("key-" + open)?.scrollIntoView({ block: "start" });
}

// ---------- settings ----------

async function viewSettings() {
  const s = await api("GET", "/settings");
  let backend = s.backend;
  const key = h("input", { type: "password", autocomplete: "off", placeholder: s.apiKeySet ? `Saved (${s.apiKeyHint}, from ${s.apiKeySource})` : "sk-ant-api..." });
  const model = h("input", { value: s.model });
  const claudePath = h("input", { value: s.claudePath || "", placeholder: "claude (found on PATH)" });
  const autopilot = h("input", { type: "checkbox", checked: s.autopilot });
  const disclosure = h("input", { value: s.disclosure || "", placeholder: "For example: Made with AI from our product docs" });
  const publicUrl = h("input", { value: s.publicUrl || "", placeholder: "https://videos.yourdomain.com" });
  const voiceKey = h("input", { type: "password", autocomplete: "off", placeholder: s.elevenLabsKeySet ? "Saved" : "ElevenLabs API key" });
  const voiceId = h("input", { value: s.voiceId || "", placeholder: "Voice ID from your ElevenLabs voice library" });
  const ttsModel = h("input", { value: s.ttsModel || "", placeholder: "eleven_multilingual_v2" });
  let voiceEngine = s.voiceEngine || "";
  const kokoroVoice = h("select", {}, Object.entries(KOKORO_VOICES).map(([k, v]) => h("option", { value: k }, v)));
  kokoroVoice.value = s.kokoroVoice || "af_heart";
  const kokoroSpeed = h("input", { type: "number", min: "0.5", max: "2", step: "0.05", value: s.kokoroSpeed || 1 });
  const engineChoices = [
    ["", "Automatic", "ElevenLabs when a key is saved, otherwise Kokoro."],
    ["kokoro", "Kokoro on this device", "Free, no account. Runs here and works offline after a 90 MB download the first time."],
    ["elevenlabs", "ElevenLabs", "Your ElevenLabs account, billed there. Many languages, exact word timings."],
  ];
  const engineEls = engineChoices.map(([val, title, desc]) => {
    const radio = h("input", { type: "radio", name: "voiceEngine", value: val, checked: val === voiceEngine });
    const el = h("label", { class: "choice" + (val === voiceEngine ? " on" : ""), style: "color:var(--text);font-size:15px;font-weight:400" },
      radio, h("div", {}, h("b", {}, title), h("div", { class: "muted small" }, desc)));
    radio.addEventListener("change", () => {
      voiceEngine = val;
      engineEls.forEach((x) => x.classList.remove("on"));
      el.classList.add("on");
    });
    return el;
  });
  const engineNow = { kokoro: "Kokoro", elevenlabs: "ElevenLabs" }[s.voiceEngineInUse];

  const choices = [
    ["anthropic", "Claude with an Anthropic API key", "Best quality. Uses a key from the Claude Console (it starts with sk-ant-api). Billed per use on that account."],
    ["claude-cli", "Claude Code on this machine", "Uses the claude command already installed and signed in on the server. No key is stored here."],
    ["offline", "Offline planner", "No AI. Picks sentences straight from your sources. Good for trying the app and for release videos."],
  ];
  const choiceEls = choices.map(([val, title, desc]) => {
    const radio = h("input", { type: "radio", name: "backend", value: val, checked: val === backend });
    const el = h("label", { class: "choice" + (val === backend ? " on" : ""), style: "color:var(--text);font-size:15px;font-weight:400" },
      radio, h("div", {}, h("b", {}, title), h("div", { class: "muted small" }, desc)));
    radio.addEventListener("change", () => {
      backend = val;
      choiceEls.forEach((x) => x.classList.remove("on"));
      el.classList.add("on");
    });
    return el;
  });

  const save = async () => {
    const body = { backend, model: model.value, claudePath: claudePath.value, autopilot: autopilot.checked, disclosure: disclosure.value, publicUrl: publicUrl.value };
    if (key.value.trim()) body.apiKey = key.value.trim();
    if (voiceKey.value.trim()) body.elevenLabsApiKey = voiceKey.value.trim();
    body.voiceId = voiceId.value.trim();
    body.ttsModel = ttsModel.value.trim();
    body.voiceEngine = voiceEngine;
    body.kokoroVoice = kokoroVoice.value;
    body.kokoroSpeed = Number(kokoroSpeed.value) || 0;
    try {
      await api("PUT", "/settings", body);
      toast("Settings saved");
      refreshBackend();
      viewSettings();
    } catch (e) { toast(e.message, true); }
  };

  mount(
    h("div", { class: "spread", style: "margin-bottom:16px" }, h("h1", { style: "margin:0" }, "Settings"),
      h("a", { class: "btn", href: "#/keys" }, "Where to get each key")),
    h("div", { class: "cols" },
      h("div", { class: "card" },
        h("h2", {}, "Publishing"),
        h("label", { class: "row", style: "color:var(--text);font-size:15px" }, autopilot, "Autopilot: approve and render plans that pass both checks"),
        h("p", { class: "muted small" }, "Off by default. With it off, nothing renders until you press Approve. With it on, accounts marked Auto-publish also get each new video."),
        h("label", {}, "Disclosure line on every video"), disclosure,
        h("div", { class: "label-row" }, h("label", {}, "Public address"), howTo("public-address")), publicUrl,
        h("p", { class: "muted small" }, s.adminTokenSet
          ? "The HTTPS address the internet reaches this server at. Instagram and TikTok download videos from it, and platform sign-ins return to it."
          : "Set FNX_ADMIN_TOKEN and restart before adding a public address, so strangers cannot use this server. ", s.adminTokenSet ? null : howTo("admin-token", "How")),
        h("div", { style: "margin-top:20px" }, h("button", { class: "primary", onclick: save }, "Save settings"))),
      h("div", {},
      h("div", { class: "card" },
        h("h2", {}, "Who plans your videos"),
        choiceEls,
        h("div", { class: "label-row" }, h("label", {}, "Anthropic API key"), howTo("anthropic")), key,
        s.apiKeySource === "settings" ? h("button", { class: "link", onclick: async () => {
          await api("PUT", "/settings", { clearApiKey: true }).catch((e) => toast(e.message, true));
          viewSettings();
        } }, "Remove saved key") : null,
        h("p", { class: "note", style: "margin-top:12px" },
          "Why not a Claude.ai sign-in token? Anthropic does not allow Claude Pro or Max sign-in tokens to be used by other apps, so this app never asks for one. Use an API key, or let it call Claude Code that is already signed in on this machine."),
        h("label", {}, "Model"), model,
        h("div", { class: "label-row" }, h("label", {}, "Claude Code command"), howTo("claude-code", "Set up Claude Code")), claudePath),
      h("div", { class: "card" },
        h("h2", {}, "Voice-over"),
        h("p", { class: "muted small" }, "The narrator only says lines that passed the claim check, and captions follow the words. ",
          engineNow ? `Voice-overs use ${engineNow} now.` : "No voice is set up yet."),
        engineEls,
        h("p", { class: s.kokoroReady ? "hint" : "note small" }, s.kokoroReady
          ? "Kokoro is installed on this machine."
          : "Kokoro is not installed yet. On a computer run make voice; in Termux run bash termux/setup.sh --voice. ", s.kokoroReady ? null : howTo("kokoro", "Steps")),
        h("div", { class: "row" },
          h("div", {}, h("label", {}, "Kokoro voice"), kokoroVoice),
          h("div", {}, h("label", {}, "Speed (0.5 to 2)"), kokoroSpeed)),
        h("div", { class: "label-row" }, h("label", {}, "ElevenLabs API key"), howTo("elevenlabs")), voiceKey,
        s.elevenLabsKeySet ? h("button", { class: "link", onclick: async () => {
          await api("PUT", "/settings", { clearElevenLabsApiKey: true }).catch((e) => toast(e.message, true));
          viewSettings();
        } }, "Remove saved key") : null,
        h("label", {}, "ElevenLabs voice ID"), voiceId,
        h("label", {}, "ElevenLabs model"), ttsModel,
        h("div", { style: "margin-top:20px" }, h("button", { class: "primary", onclick: save }, "Save settings"))))));
}

// ---------- integrations ----------

function copyable(text) {
  return h("div", { class: "row", style: "flex-wrap:nowrap" },
    h("code", { style: "flex:1;overflow:auto;white-space:nowrap;background:var(--bg);padding:8px 10px;border-radius:8px;border:1px solid var(--line)" }, text),
    h("button", { onclick: () => navigator.clipboard?.writeText(text).then(() => toast("Copied")) }, "Copy"));
}

function showSecret(title, secret, note) {
  const dlg = h("dialog", { style: "max-width:640px;width:90vw;background:var(--panel);color:var(--text);border:1px solid var(--line);border-radius:14px" },
    h("h2", {}, title), h("p", { class: "muted small" }, note), copyable(secret),
    h("div", { style: "margin-top:14px" }, h("button", { class: "primary", onclick: () => dlg.close() }, "I saved it")));
  document.body.append(dlg);
  dlg.addEventListener("close", () => { dlg.remove(); viewIntegrations(); });
  dlg.showModal();
}

async function viewIntegrations() {
  const q = new URLSearchParams(location.hash.split("?")[1] || "");
  if (q.get("connected")) toast(`Connected ${q.get("connected")} account${q.get("connected") === "1" ? "" : "s"}`);
  if (q.get("error")) toast(q.get("error"), true);
  const ig = await api("GET", "/integrations");
  const projects = await api("GET", "/projects").catch(() => []);
  const base = ig.publicUrl || location.origin;
  const reload = () => viewIntegrations();

  // Accounts
  const connect = (provider, label) => h("button", { onclick: async () => {
    try {
      const r = await api("GET", `/oauth/${provider}/start?json=1`);
      location.href = r.url;
    } catch (e) { toast(e.message, true); }
  } }, label);
  const accountRows = ig.accounts.map((a) => {
    const auto = h("input", { type: "checkbox", checked: a.autoPublish, onchange: async (e) => {
      await api("PATCH", "/accounts/" + a.id, { autoPublish: e.target.checked }).catch((er) => toast(er.message, true));
    } });
    let privacy = null;
    if (a.platform === "youtube" || a.platform === "tiktok") {
      const opts = a.platform === "youtube" ? ["public", "unlisted", "private"] : ["SELF_ONLY", "PUBLIC_TO_EVERYONE", "MUTUAL_FOLLOW_FRIENDS", "FOLLOWER_OF_CREATOR"];
      privacy = h("select", { style: "width:auto", onchange: async (e) => {
        await api("PATCH", "/accounts/" + a.id, { options: { privacy: e.target.value } }).catch((er) => toast(er.message, true));
        toast("Saved");
      } }, opts.map((o) => h("option", { value: o }, o)));
      privacy.value = (a.options && a.options.privacy) || opts[a.platform === "youtube" ? 0 : 0];
    }
    return h("li", {},
      h("div", {}, h("b", {}, a.name), h("span", { class: "muted small" }, " " + (PLATFORM_LABEL[a.platform] || a.platform)),
        a.platform === "webhook" ? h("div", { class: "muted small" }, a.options?.url || "") : null,
        a.expiresAt && !a.refreshable && new Date(a.expiresAt) < new Date() ? h("div", { class: "small", style: "color:var(--warn)" }, "Sign-in expired; connect again") : null),
      h("div", { class: "row" }, privacy,
        h("label", { class: "row", style: "margin:0;gap:6px;color:var(--text);font-size:13px" }, auto, "Auto-publish"),
        h("button", { class: "link", onclick: async () => {
          if (!confirm(`Disconnect ${a.name}?`)) return;
          await api("DELETE", "/accounts/" + a.id).catch((e) => toast(e.message, true));
          reload();
        } }, "Remove")));
  });

  const mPlat = h("select", {}, ["webhook", "facebook", "instagram", "youtube", "tiktok"].map((p) => h("option", { value: p }, PLATFORM_LABEL[p])));
  const mName = h("input", { placeholder: "Name, for example Zapier to LinkedIn" });
  const mUrl = h("input", { placeholder: "https://hooks.zapier.com/... (webhook only)" });
  const mId = h("input", { placeholder: "Page id or Instagram user id (Facebook and Instagram)" });
  const mToken = h("input", { type: "password", autocomplete: "off", placeholder: "Access token (not for webhooks)" });
  const addManual = async () => {
    const body = { platform: mPlat.value, name: mName.value, externalId: mId.value, token: mToken.value, options: {} };
    if (mPlat.value === "webhook") body.options = { url: mUrl.value };
    try {
      const r = await api("POST", "/accounts", body);
      if (r.secret) showSecret("Webhook secret", r.secret, r.note);
      else reload();
    } catch (e) { toast(e.message, true); }
  };

  const accountsCard = h("div", { class: "card" },
    h("h2", {}, "Where videos are posted"),
    h("p", { class: "muted small" }, "Each account uses your own app and sign-in. Nothing is posted until you press Publish on a video, unless you tick Auto-publish and turn on autopilot."),
    h("div", { class: "row" }, connect("meta", "Connect Facebook and Instagram"), connect("google", "Connect YouTube"), connect("tiktok", "Connect TikTok")),
    ig.accounts.length ? h("ul", { class: "list", style: "margin-top:12px" }, accountRows) : h("p", { class: "muted", style: "margin-top:12px" }, "No accounts yet."),
    h("details", { style: "margin-top:12px" }, h("summary", { class: "muted small" }, "Add one by hand (a webhook to Zapier, Make, n8n or Buffer, or a token you already have)"),
      h("label", {}, "Platform"), mPlat, h("label", {}, "Name"), mName, h("label", {}, "Webhook address"), mUrl,
      h("label", {}, "Account id"), mId, h("label", {}, "Access token"), mToken,
      h("div", { style: "margin-top:12px" }, h("button", { onclick: addManual }, "Add account"))));

  // Apps
  const ap = ig.apps;
  const inp = (v, ph, secret) => h("input", { value: secret ? "" : v || "", type: secret ? "password" : "text", autocomplete: "off", placeholder: ph });
  const a = {
    metaAppId: inp(ap.metaAppId, "Meta app id"), metaAppSecret: inp("", ap.metaAppSecretSet ? "Saved; type to replace" : "Meta app secret", true),
    googleClientId: inp(ap.googleClientId, "Google OAuth client id"), googleClientSecret: inp("", ap.googleClientSecretSet ? "Saved; type to replace" : "Google client secret", true),
    tiktokClientKey: inp(ap.tiktokClientKey, "TikTok client key"), tiktokClientSecret: inp("", ap.tiktokClientSecretSet ? "Saved; type to replace" : "TikTok client secret", true),
  };
  const redirects = Object.entries(ig.redirectUrls || {});
  const appsCard = h("div", { class: "card" },
    h("h2", {}, "Your platform apps"),
    h("p", { class: "muted small" }, "Register an app with each platform you post to and paste its id and secret here. Secrets are stored encrypted."),
    ig.publicUrl ? h("div", {}, h("label", {}, "Redirect addresses to add to each app"), redirects.map(([p, u]) => h("div", { style: "margin-bottom:6px" }, h("span", { class: "muted small" }, p), copyable(u))))
      : h("p", { class: "note" }, "Set the public address in Settings first. Sign-in with Meta, Google and TikTok, and posting to Instagram and TikTok, need an HTTPS address the internet can reach."),
    h("div", { class: "label-row", style: "margin-top:14px" }, h("h3", { style: "margin:0" }, "Meta (Facebook and Instagram)"), howTo("meta")), a.metaAppId, h("div", { style: "height:8px" }), a.metaAppSecret,
    h("div", { class: "label-row", style: "margin-top:14px" }, h("h3", { style: "margin:0" }, "Google (YouTube)"), howTo("google")), a.googleClientId, h("div", { style: "height:8px" }), a.googleClientSecret,
    h("div", { class: "label-row", style: "margin-top:14px" }, h("h3", { style: "margin:0" }, "TikTok"), howTo("tiktok")), a.tiktokClientKey, h("div", { style: "height:8px" }), a.tiktokClientSecret,
    h("div", { style: "margin-top:14px" }, h("button", { onclick: async () => {
      const body = {};
      for (const [k, el] of Object.entries(a)) body[k] = el.value.trim();
      try { await api("PUT", "/integrations/apps", body); toast("Apps saved"); reload(); } catch (e) { toast(e.message, true); }
    } }, "Save apps")));

  // API keys
  const keyName = h("input", { placeholder: "Name, for example n8n" });
  const keysCard = h("div", { class: "card" },
    h("div", { class: "spread" }, h("h2", { style: "margin:0" }, "API keys"), howTo("api-key", "What these are for")),
    h("p", { class: "muted small" }, "For n8n, Zapier, Make or your own scripts. Send it as Authorization: Bearer <key>."),
    ig.apiKeys.length ? h("ul", { class: "list" }, ig.apiKeys.map((k) => h("li", {},
      h("div", {}, h("b", {}, k.name), h("div", { class: "muted small" }, `${k.prefix}... · last used ${k.lastUsed ? fmtTime(k.lastUsed) : "never"}`)),
      h("button", { class: "link", onclick: async () => {
        if (!confirm(`Delete the key ${k.name}? Anything using it stops working.`)) return;
        await api("DELETE", "/keys/" + k.id).catch((e) => toast(e.message, true));
        reload();
      } }, "Delete")))) : null,
    h("div", { class: "row", style: "margin-top:10px" }, h("div", {}, keyName),
      h("button", { onclick: async () => {
        try { const r = await api("POST", "/keys", { name: keyName.value }); showSecret("New API key", r.key, r.note); } catch (e) { toast(e.message, true); }
      } }, "Create key")));

  // Webhooks
  const events = ig.events || [];
  const whUrl = h("input", { placeholder: "https://your-automation.example.com/hook" });
  const evBoxes = events.map((e) => ({ e, c: h("input", { type: "checkbox", checked: true }) }));
  const hooksCard = h("div", { class: "card" },
    h("h2", {}, "Webhooks"),
    h("p", { class: "muted small" }, "We POST JSON here when a video changes state. Check the X-Fnx-Signature header with the secret you get when you add one."),
    ig.webhooks.length ? h("ul", { class: "list" }, ig.webhooks.map((w) => h("li", {},
      h("div", { style: "min-width:0" }, h("div", { style: "overflow:hidden;text-overflow:ellipsis" }, w.url),
        h("div", { class: "muted small" }, `${w.events && w.events.length ? w.events.join(", ") : "all events"} · ${w.active ? "on" : "off"}${w.lastStatus ? " · last: " + w.lastStatus : ""}`)),
      h("div", { class: "row" },
        h("button", { class: "link", onclick: async () => {
          const r = await api("POST", `/webhooks/${w.id}/test`).catch((e) => ({ status: e.message, ok: false }));
          toast(r.ok ? "Test delivered" : "Test failed: " + r.status, !r.ok);
          reload();
        } }, "Test"),
        h("button", { class: "link", onclick: async () => { await api("PATCH", "/webhooks/" + w.id, { active: !w.active }).catch((e) => toast(e.message, true)); reload(); } }, w.active ? "Pause" : "Resume"),
        h("button", { class: "link", onclick: async () => {
          if (!confirm("Delete this webhook?")) return;
          await api("DELETE", "/webhooks/" + w.id).catch((e) => toast(e.message, true));
          reload();
        } }, "Delete"))))) : null,
    h("label", {}, "Address"), whUrl,
    h("div", { class: "checkgrid" }, evBoxes.map(({ e, c }) => h("label", { class: "row", style: "margin:0;gap:6px;color:var(--text);font-size:13px" }, c, e))),
    h("div", { style: "margin-top:12px" }, h("button", { onclick: async () => {
      const chosen = evBoxes.filter((x) => x.c.checked).map((x) => x.e);
      try {
        const r = await api("POST", "/webhooks", { url: whUrl.value.trim(), events: chosen.length === events.length ? [] : chosen });
        showSecret("Webhook secret", r.secret, r.note);
      } catch (e) { toast(e.message, true); }
    } }, "Add webhook")));

  // Automation recipes
  const example = `curl -X POST ${base}/api/v1/videos \\
  -H "Authorization: Bearer fnx_..." -H "Content-Type: application/json" \\
  -d '{"projectName":"My product","kind":"reel","format":"portrait",
       "style":{"preset":"neon"},
       "sources":[{"url":"https://example.com"}],
       "autoApprove":true,
       "publish":[{"accountId":"acc_..."}],
       "callbackUrl":"https://your-automation.example.com/done"}'`;
  const autoCard = h("div", { class: "card" },
    h("h2", {}, "Automations"),
    h("p", { class: "muted small" }, "One call makes a video from your material, checks it, renders it and posts it. Without autoApprove it waits for you to approve. Full reference: ",
      h("a", { href: "/openapi.yaml", target: "_blank" }, "openapi.yaml"), "."),
    h("pre", { style: "white-space:pre-wrap" }, example),
    h("div", { class: "label-row", style: "margin-top:14px" }, h("h3", { style: "margin:0" }, "GitHub releases"), howTo("github", "Set it up")),
    h("p", { class: "muted small" }, "In your repository, add a webhook with this address, content type application/json, the secret below, and only Releases events. Each published release becomes a release video waiting for your approval."),
    projects.length ? projects.map((p) => h("div", { style: "margin-bottom:6px" }, h("span", { class: "muted small" }, p.name), copyable(`${base}/api/v1/hooks/github/${p.id}`)))
      : h("p", { class: "muted small" }, "Create a product first."),
    h("label", {}, "GitHub secret"), copyable(ig.githubSecret),
    h("label", {}, "Callback signing secret (for callbackUrl)"), copyable(ig.callbackSecret));

  mount(h("h1", {}, "Integrations"),
    h("div", { class: "cols" }, h("div", {}, keysCard, hooksCard, appsCard), h("div", {}, accountsCard, autoCard)));
}
