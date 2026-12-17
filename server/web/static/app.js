// Fortnix Wrap web app. Plain JavaScript, no build step.
// All text that came from uploads or from the planner is rendered with
// textContent (never innerHTML), because it is untrusted data.
"use strict";

const KINDS = {
  flythrough: { label: "Product fly-through", ratio: "16:9", hint: "Glides over your screenshots with a callout on each." },
  reel: { label: "Explainer reel", ratio: "9:16", hint: "Vertical story for Instagram, Facebook and TikTok." },
  spotlight: { label: "Feature spotlight", ratio: "16:9", hint: "Three to five features, each with a few bullets." },
  release: { label: "Release video", ratio: "16:9", hint: "What is new in your latest version, from a changelog." },
};
const BUSY = new Set(["planning", "queued", "rendering"]);

// ---------- tiny helpers ----------

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === false || v == null) continue;
    if (k === "class") el.className = v;
    else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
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
  return { render_failed: "render failed" }[s] || s;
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
  const parts = location.hash.replace(/^#\/?/, "").split("/").filter(Boolean);
  try {
    if (parts[0] === "token") return viewToken();
    if (parts[0] === "settings") return await viewSettings();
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
    document.getElementById("backend").textContent = names[hl.backend] || hl.backend;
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

// ---------- projects ----------

async function viewProjects() {
  const projects = await api("GET", "/projects");
  const name = h("input", { placeholder: "Product name, for example Rosterly" });
  const create = async (e) => {
    e.preventDefault();
    if (!name.value.trim()) return toast("Give the product a name", true);
    try {
      const p = await api("POST", "/projects", { name: name.value.trim() });
      location.hash = "#/p/" + p.id;
    } catch (err) {
      toast(err.message, true);
    }
  };
  mount(
    h("section", { class: "card hero" },
      h("h1", {}, "Motion videos about ", h("span", {}, "your product"), "."),
      h("p", { class: "muted", style: "max-width:720px" },
        "Upload your website copy, screenshots, docs or changelog. Claude plans a Remotion video from that material only, a guardrail checks every claim against it, and you approve before anything renders. Everything stays on your server."),
      h("form", { class: "row", style: "margin-top:16px;max-width:620px", onsubmit: create },
        h("div", { style: "flex:1" }, name),
        h("button", { class: "primary", type: "submit" }, "New product"))),
    h("h3", {}, "Products"),
    projects.length
      ? h("div", { class: "grid projects" }, projects.map((p) =>
          h("a", { class: "card project-card", href: "#/p/" + p.id },
            h("div", { class: "row" },
              h("span", { style: `width:14px;height:14px;border-radius:4px;background:${safeColour(p.brand.primary)}` }),
              h("span", { style: `width:14px;height:14px;border-radius:4px;background:${safeColour(p.brand.accent)}` }),
              h("h2", { style: "margin:0" }, p.name)),
            h("p", { class: "muted small" },
              `${p.sources.length} source${p.sources.length === 1 ? "" : "s"}, ${p.assets.length} asset${p.assets.length === 1 ? "" : "s"}, ${p.videoCount} video${p.videoCount === 1 ? "" : "s"}`),
            h("p", { class: "muted small" }, "Updated " + fmtTime(p.updatedAt)))))
      : h("p", { class: "muted" }, "No products yet. Create one above, then upload what you have about it."));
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
    h("h2", {}, "What Claude may use"),
    h("p", { class: "muted small" }, "Videos only say what these sources say. Nothing else is invented."),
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
      : h("p", { class: "muted" }, "Nothing yet."),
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
    h("div", { class: "row", style: "margin-top:12px" },
      ...["primary", "accent", "background", "text"].map((k) =>
        h("div", {}, h("label", { style: "margin-top:0" }, k), f[k]))),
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
  const rulesCard = h("div", { class: "card" },
    h("h2", {}, "Claim rules"),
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
  let kind = "flythrough";
  const kindBtns = Object.entries(KINDS).map(([k, v]) => {
    const el = h("button", { class: "kind" + (k === kind ? " on" : ""), type: "button", onclick: () => {
      kind = k;
      kindBtns.forEach((x) => x.classList.remove("on"));
      el.classList.add("on");
    } }, h("b", {}, v.label), h("span", { class: "muted small" }, `${v.ratio} · ${v.hint}`));
    return el;
  });
  const brief = h("textarea", { style: "min-height:70px", placeholder: "Optional: what this video should focus on, for example the new rostering screen" });
  const newCard = h("div", { class: "card" },
    h("h2", {}, "Make a video"),
    h("div", { class: "kinds" }, kindBtns),
    h("label", {}, "Brief"), brief,
    h("div", { style: "margin-top:14px" }, h("button", { class: "primary", disabled: !p.sources.length, onclick: async () => {
      try {
        const v = await api("POST", `/projects/${id}/videos`, { kind, brief: brief.value });
        location.hash = "#/v/" + v.id;
      } catch (e) { toast(e.message, true); }
    } }, p.sources.length ? "Plan this video" : "Add a source first")));

  // Videos
  const videosCard = h("div", {},
    h("h3", { style: "margin-top:26px" }, "Videos"),
    p.videos && p.videos.length
      ? h("div", { class: "grid videos" }, p.videos.map(videoCard))
      : h("p", { class: "muted" }, "No videos yet."));

  mount(
    h("div", { class: "spread", style: "margin-bottom:20px" },
      h("div", {}, h("a", { href: "#/", class: "small" }, "All products"), h("h1", {}, p.name)),
      h("button", { class: "danger", onclick: async () => {
        if (!confirm(`Delete ${p.name} with all its sources, assets and videos?`)) return;
        await api("DELETE", "/projects/" + id).catch((e) => toast(e.message, true));
        location.hash = "#/";
      } }, "Delete product")),
    h("div", { class: "cols" },
      h("div", {}, brandCard, rulesCard),
      h("div", {}, newCard, sourcesCard, assetsCard, videosCard)));

  if (p.videos && p.videos.some((v) => BUSY.has(v.status))) pollTimer = setTimeout(reload, 3000);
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

  function actions() {
    const out = [];
    if (v.status === "planned") out.push(h("button", { class: "primary", onclick: () => act("approve", "Approved") }, "Approve"));
    if (v.status === "approved" || v.status === "rendered" || v.status === "render_failed")
      out.push(h("button", { class: v.status === "approved" ? "primary" : "", onclick: () => act("render", "Render queued") }, v.status === "approved" ? "Render video" : "Render again"));
    if (!BUSY.has(v.status)) out.push(h("button", { onclick: () => act("replan", "Planning again") }, "Plan again"));
    if (v.hasFile) out.push(h("a", { class: "btn", href: withToken(`/api/videos/${id}/file?download=1`) }, "Download MP4"));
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
  if (v.hasFile && v.status !== "rendering") {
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

  mount(header, h("div", { class: "cols" }, h("div", {}, checks), h("div", {}, stage, editCard)));
  if (BUSY.has(v.status)) pollTimer = setTimeout(reload, 2000);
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
    : h("input", { value: obj[key] || "", placeholder: opts.placeholder || "", oninput: (e) => (obj[key] = e.target.value || undefined) });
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
      parts.push(h("div", { class: "row" }, h("div", { style: "flex:1" }, field("Version", rel, "version")), h("div", { style: "flex:1" }, field("Date", rel, "date"))));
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
      const bullets = h("textarea", { style: "min-height:56px", placeholder: "One bullet per line",
        oninput: (e) => { const b = e.target.value.split("\n").map((x) => x.trim()).filter(Boolean); s.bullets = b.length ? b : undefined; } },
        (s.bullets || []).join("\n"));
      parts.push(h("div", { class: "scene" },
        h("div", { class: "spread" }, h("b", {}, `Scene ${i + 1}`),
          h("div", { class: "row" },
            i > 0 ? h("button", { class: "link", onclick: () => { plan.scenes.splice(i - 1, 0, plan.scenes.splice(i, 1)[0]); draw(); } }, "Up") : null,
            plan.scenes.length > 1 ? h("button", { class: "link", onclick: () => { plan.scenes.splice(i, 1); draw(); } }, "Remove") : null)),
        field("Headline", s, "headline"),
        field("Body", s, "body", { area: true }),
        h("div", {}, h("label", {}, "Bullets"), bullets),
        h("div", { class: "row" },
          h("div", { style: "flex:1" }, field("Image", s, "image", { placeholder: "asset:screenshot.png" })),
          h("div", { style: "flex:1" }, field("Caption", s, "caption")))));
    });
    if (plan.cta) parts.push(h("div", { class: "row" },
      h("div", { style: "flex:1" }, field("Call to action", plan.cta, "text")),
      h("div", { style: "flex:1" }, field("Link shown", plan.cta, "url"))));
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

// ---------- settings ----------

async function viewSettings() {
  const s = await api("GET", "/settings");
  let backend = s.backend;
  const key = h("input", { type: "password", autocomplete: "off", placeholder: s.apiKeySet ? `Saved (${s.apiKeyHint}, from ${s.apiKeySource})` : "sk-ant-api..." });
  const model = h("input", { value: s.model });
  const claudePath = h("input", { value: s.claudePath || "", placeholder: "claude (found on PATH)" });
  const autopilot = h("input", { type: "checkbox", checked: s.autopilot });
  const disclosure = h("input", { value: s.disclosure || "", placeholder: "For example: Made with AI from our product docs" });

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
    const body = { backend, model: model.value, claudePath: claudePath.value, autopilot: autopilot.checked, disclosure: disclosure.value };
    if (key.value.trim()) body.apiKey = key.value.trim();
    try {
      await api("PUT", "/settings", body);
      toast("Settings saved");
      refreshBackend();
      viewSettings();
    } catch (e) { toast(e.message, true); }
  };

  mount(
    h("h1", {}, "Settings"),
    h("div", { class: "cols" },
      h("div", { class: "card" },
        h("h2", {}, "Who plans your videos"),
        choiceEls,
        h("label", {}, "Anthropic API key"), key,
        s.apiKeySource === "settings" ? h("button", { class: "link", onclick: async () => {
          await api("PUT", "/settings", { clearApiKey: true }).catch((e) => toast(e.message, true));
          viewSettings();
        } }, "Remove saved key") : null,
        h("p", { class: "note", style: "margin-top:12px" },
          "Why not a Claude.ai sign-in token? Anthropic does not allow Claude Pro or Max sign-in tokens to be used by other apps, so this app never asks for one. Use an API key, or let it call Claude Code that is already signed in on this machine."),
        h("label", {}, "Model"), model,
        h("label", {}, "Claude Code command"), claudePath),
      h("div", { class: "card" },
        h("h2", {}, "Publishing"),
        h("label", { class: "row", style: "color:var(--text);font-size:15px" }, autopilot, "Autopilot: approve and render plans that pass both checks"),
        h("p", { class: "muted small" }, "Off by default. With it off, nothing renders until you press Approve."),
        h("label", {}, "Disclosure line on every video"), disclosure,
        h("div", { style: "margin-top:20px" }, h("button", { class: "primary", onclick: save }, "Save settings")))));
}
