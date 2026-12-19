//! `fnx`: the terminal side of Fortnix Remotion Wrap.
//!
//! Two jobs:
//!   * `fnx guard` / `fnx render-local`: work on plan files directly, no server
//!     needed. This is what Claude Code uses from a terminal.
//!   * everything else: talk to a running `fortnix-wrap` server.

use anyhow::{bail, Context, Result};
use clap::{Parser, Subcommand};
use fnx::client::Client;
use fnx::guard::{self, Report, Rules, Severity};
use serde_json::{json, Value};
use std::io::{BufRead, BufReader};
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::thread::sleep;
use std::time::Duration;

#[derive(Parser)]
#[command(
    name = "fnx",
    version,
    about = "Fortnix Remotion Wrap: turn your product material into motion videos"
)]
struct Cli {
    /// Server address.
    #[arg(
        long,
        env = "FNX_SERVER",
        default_value = "http://127.0.0.1:8787",
        global = true
    )]
    server: String,
    /// Admin token, if the server was started with FNX_ADMIN_TOKEN.
    #[arg(long, env = "FNX_ADMIN_TOKEN", global = true, hide_env_values = true)]
    token: Option<String>,
    /// Print raw JSON instead of a summary.
    #[arg(long, global = true)]
    json: bool,
    #[command(subcommand)]
    cmd: Cmd,
}

#[derive(Subcommand)]
enum Cmd {
    /// Check a plan against the source text. Exits 1 when a claim is not backed.
    Guard {
        #[arg(long)]
        plan: PathBuf,
        /// Source text file(s). Several are joined.
        #[arg(long, required = true, num_args = 1..)]
        corpus: Vec<PathBuf>,
        /// Optional rules JSON: {"deny_terms":[],"competitors":[],"allow_terms":[]}
        #[arg(long)]
        rules: Option<PathBuf>,
    },
    /// Guard and render a plan file locally with the Remotion renderer (no server).
    RenderLocal {
        #[arg(long)]
        plan: PathBuf,
        #[arg(long, required = true, num_args = 1..)]
        corpus: Vec<PathBuf>,
        /// Folder holding the files the plan names as "asset:NAME".
        #[arg(long)]
        assets: Option<PathBuf>,
        #[arg(long, short)]
        out: PathBuf,
        #[arg(long)]
        rules: Option<PathBuf>,
        /// Path to the renderer package.
        #[arg(long, env = "FNX_RENDERER", default_value = "renderer")]
        renderer: PathBuf,
    },
    /// Check the server is up and show which AI backend it uses.
    Health,
    /// List projects.
    Projects,
    /// Create a project.
    New {
        name: String,
        /// Product website to read as source text.
        #[arg(long)]
        url: Option<String>,
    },
    /// Show a project: sources, assets and videos.
    Show { project: String },
    /// Upload files. Text files (.md .txt .csv .json) become source text; images and audio become assets.
    Add {
        project: String,
        files: Vec<PathBuf>,
    },
    /// Add pasted text or a web page as source material.
    Source {
        project: String,
        #[arg(long)]
        url: Option<String>,
        #[arg(long)]
        text: Option<String>,
        #[arg(long, default_value = "Notes")]
        title: String,
    },
    /// Ask the planner for a new video.
    /// Kinds: flythrough, reel, spotlight, release, promo, howto, stats, quote.
    Plan {
        project: String,
        #[arg(long, default_value = "reel")]
        kind: String,
        /// What the video should be about, in a sentence.
        #[arg(long, default_value = "")]
        brief: String,
        /// landscape, portrait, square or feed.
        #[arg(long)]
        format: Option<String>,
        /// Style preset: fortnix, minimal, bold, neon, editorial, sunset.
        #[arg(long)]
        preset: Option<String>,
        /// Transition: none, fade, slide, wipe, flip, cube, clock, iris, push, zoom.
        #[arg(long)]
        transition: Option<String>,
        /// Text motion: fade, rise, typewriter, blur, pop, cascade, highlight.
        #[arg(long)]
        text: Option<String>,
        /// Background: aurora, particles, waves, grid, solid.
        #[arg(long)]
        background: Option<String>,
        /// Wait for the plan and print it.
        #[arg(long)]
        wait: bool,
    },
    /// Show a video: status, plan and guardrail report.
    Video { video: String },
    /// Replace a video's plan with a JSON file ({"props":{...}} or bare props); re-runs the guardrail.
    Edit { video: String, plan: PathBuf },
    /// Approve a video so it can be rendered.
    Approve { video: String },
    /// Render an approved video.
    Render {
        video: String,
        #[arg(long)]
        wait: bool,
    },
    /// Render one frame from each part and have Claude look for visual problems.
    Storyboard { video: String },
    /// Plan the video again to fix the problems the visual check found.
    Fix { video: String },
    /// Generate narration for scenes with voice-over text (needs an ElevenLabs key in Settings).
    Voiceover { video: String },
    /// Download a rendered video.
    Download {
        video: String,
        #[arg(long, short)]
        out: PathBuf,
    },
    /// List the accounts you can publish to.
    Accounts,
    /// Run as an MCP server on stdio, for Claude Code, Claude Desktop, Cursor and other MCP clients.
    Mcp,
    /// Publish a rendered video to one or more accounts.
    Publish {
        video: String,
        /// Account ids (see `fnx accounts`).
        #[arg(long = "to", required = true)]
        to: Vec<String>,
        /// Caption; checked against your sources. Empty uses the video's own copy.
        #[arg(long, default_value = "")]
        caption: String,
    },
}

fn main() {
    let cli = Cli::parse();
    if let Err(e) = run(cli) {
        eprintln!("fnx: {e:#}");
        std::process::exit(2);
    }
}

fn read_corpus(paths: &[PathBuf]) -> Result<String> {
    let mut s = String::new();
    for p in paths {
        s.push_str(
            &std::fs::read_to_string(p).with_context(|| format!("reading {}", p.display()))?,
        );
        s.push('\n');
    }
    Ok(s)
}

fn read_rules(p: &Option<PathBuf>) -> Result<Rules> {
    match p {
        Some(p) => Ok(serde_json::from_str(&std::fs::read_to_string(p)?)
            .context("rules file is not valid JSON")?),
        None => Ok(Rules::default()),
    }
}

fn print_report(r: &Report) {
    if r.issues.is_empty() {
        println!("guardrail: passed ({} strings checked)", r.checked_strings);
        return;
    }
    println!(
        "guardrail: {} ({} errors, {} warnings, {} strings checked)",
        if r.ok {
            "passed with warnings"
        } else {
            "FAILED"
        },
        r.errors,
        r.warnings,
        r.checked_strings
    );
    for i in &r.issues {
        let tag = if i.severity == Severity::Error {
            "error"
        } else {
            "warn "
        };
        println!("  {tag} [{}] {}: {}", i.rule, i.path, i.detail);
    }
}

fn pretty(v: &Value) {
    println!("{}", serde_json::to_string_pretty(v).unwrap_or_default());
}

fn s(v: &Value, k: &str) -> String {
    v.get(k).and_then(|x| x.as_str()).unwrap_or("").to_string()
}

fn run(cli: Cli) -> Result<()> {
    let c = Client::new(&cli.server, cli.token.clone());
    match cli.cmd {
        Cmd::Guard {
            plan,
            corpus,
            rules,
        } => {
            let plan: Value = serde_json::from_str(&std::fs::read_to_string(&plan)?)
                .context("plan is not valid JSON")?;
            let report = guard::check(&plan, &read_corpus(&corpus)?, &read_rules(&rules)?);
            if cli.json {
                println!("{}", serde_json::to_string(&report)?);
            } else {
                print_report(&report);
            }
            if !report.ok {
                std::process::exit(1);
            }
        }
        Cmd::RenderLocal {
            plan,
            corpus,
            assets,
            out,
            rules,
            renderer,
        } => {
            let parsed: Value = serde_json::from_str(&std::fs::read_to_string(&plan)?)
                .context("plan is not valid JSON")?;
            let report = guard::check(&parsed, &read_corpus(&corpus)?, &read_rules(&rules)?);
            print_report(&report);
            if !report.ok {
                bail!("not rendering: fix the guardrail errors above first");
            }
            render_local(&renderer, &plan, assets.as_deref(), &out)?;
        }
        Cmd::Health => pretty(&c.get("/api/health")?),
        Cmd::Projects => {
            let v = c.get("/api/projects")?;
            if cli.json {
                pretty(&v);
            } else {
                for p in v.as_array().into_iter().flatten() {
                    println!(
                        "{}  {}  ({} videos)",
                        s(p, "id"),
                        s(p, "name"),
                        p["videoCount"].as_u64().unwrap_or(0)
                    );
                }
            }
        }
        Cmd::New { name, url } => {
            let v = c.send("POST", "/api/projects", &json!({ "name": name }))?;
            let id = s(&v, "id");
            if let Some(u) = url {
                c.send(
                    "POST",
                    &format!("/api/projects/{id}/sources"),
                    &json!({"kind":"url","url":u}),
                )?;
            }
            println!("{id}");
        }
        Cmd::Show { project } => {
            let v = c.get(&format!("/api/projects/{project}"))?;
            if cli.json {
                pretty(&v);
            } else {
                println!("{} ({})", s(&v, "name"), s(&v, "id"));
                println!("sources:");
                for x in v["sources"].as_array().into_iter().flatten() {
                    println!(
                        "  {}  {}  {} chars",
                        s(x, "id"),
                        s(x, "title"),
                        x["chars"].as_u64().unwrap_or(0)
                    );
                }
                println!("assets:");
                for x in v["assets"].as_array().into_iter().flatten() {
                    println!("  asset:{}  ({})", s(x, "name"), s(x, "kind"));
                }
                println!("videos:");
                for x in v["videos"].as_array().into_iter().flatten() {
                    println!(
                        "  {}  {:<10} {:<12} {}",
                        s(x, "id"),
                        s(x, "kind"),
                        s(x, "status"),
                        s(x, "title")
                    );
                }
            }
        }
        Cmd::Add { project, files } => {
            for f in files {
                let name = f
                    .file_name()
                    .and_then(|n| n.to_str())
                    .context("bad file name")?
                    .to_string();
                let bytes =
                    std::fs::read(&f).with_context(|| format!("reading {}", f.display()))?;
                let v = c.upload(&format!("/api/projects/{project}/assets"), &name, &bytes)?;
                println!("added {name} as {}", s(&v, "as"));
            }
        }
        Cmd::Source {
            project,
            url,
            text,
            title,
        } => {
            let body = match (url, text) {
                (Some(u), _) => json!({"kind":"url","url":u}),
                (None, Some(t)) => json!({"kind":"text","title":title,"text":t}),
                _ => bail!("give --url or --text"),
            };
            let v = c.send("POST", &format!("/api/projects/{project}/sources"), &body)?;
            println!(
                "added source {} ({} chars)",
                s(&v, "id"),
                v["chars"].as_u64().unwrap_or(0)
            );
        }
        Cmd::Plan {
            project,
            kind,
            brief,
            format,
            preset,
            transition,
            text,
            background,
            wait,
        } => {
            let mut style = serde_json::Map::new();
            for (k, v) in [
                ("preset", preset),
                ("transition", transition),
                ("text", text),
                ("background", background),
            ] {
                if let Some(v) = v {
                    style.insert(k.into(), Value::String(v));
                }
            }
            let mut body = json!({"kind": kind, "brief": brief});
            if let Some(f) = format {
                body["format"] = Value::String(f);
            }
            if !style.is_empty() {
                body["style"] = Value::Object(style);
            }
            let v = c.send("POST", &format!("/api/projects/{project}/videos"), &body)?;
            let id = s(&v, "id");
            println!("{id}");
            if wait {
                let v = wait_for(&c, &id, &["planning"])?;
                show_video(&v, cli.json);
            }
        }
        Cmd::Mcp => fnx::mcp::serve(&c)?,
        Cmd::Accounts => {
            let v = c.get("/api/v1/accounts")?;
            if cli.json {
                pretty(&v);
            } else {
                for a in v.as_array().into_iter().flatten() {
                    println!(
                        "{}  {:<9}  {}{}",
                        s(a, "id"),
                        s(a, "platform"),
                        s(a, "name"),
                        if a["autoPublish"].as_bool().unwrap_or(false) {
                            "  (auto-publish)"
                        } else {
                            ""
                        }
                    );
                }
            }
        }
        Cmd::Publish { video, to, caption } => {
            let v = c.send(
                "POST",
                &format!("/api/v1/videos/{video}/publish"),
                &json!({"accountIds": to, "caption": caption}),
            )?;
            if cli.json {
                pretty(&v);
            } else {
                println!(
                    "publishing {video} to {} account(s); `fnx video {video}` shows progress",
                    to.len()
                );
            }
        }
        Cmd::Video { video } => show_video(&c.get(&format!("/api/videos/{video}"))?, cli.json),
        Cmd::Edit { video, plan } => {
            let p: Value = serde_json::from_str(&std::fs::read_to_string(&plan)?)
                .context("plan is not valid JSON")?;
            let props = p.get("props").cloned().unwrap_or(p);
            let v = c.send(
                "PUT",
                &format!("/api/videos/{video}/plan"),
                &json!({ "props": props }),
            )?;
            show_video(&v, cli.json);
        }
        Cmd::Storyboard { video } => show_video(
            &c.send(
                "POST",
                &format!("/api/videos/{video}/storyboard"),
                &json!({}),
            )?,
            cli.json,
        ),
        Cmd::Fix { video } => show_video(
            &c.send("POST", &format!("/api/videos/{video}/fix"), &json!({}))?,
            cli.json,
        ),
        Cmd::Voiceover { video } => show_video(
            &c.send(
                "POST",
                &format!("/api/videos/{video}/voiceover"),
                &json!({}),
            )?,
            cli.json,
        ),
        Cmd::Approve { video } => show_video(
            &c.send("POST", &format!("/api/videos/{video}/approve"), &json!({}))?,
            cli.json,
        ),
        Cmd::Render { video, wait } => {
            let v = c.send("POST", &format!("/api/videos/{video}/render"), &json!({}))?;
            let v = if wait {
                wait_for(&c, &video, &["queued", "rendering"])?
            } else {
                v
            };
            show_video(&v, cli.json);
        }
        Cmd::Download { video, out } => {
            let bytes = c.download(&format!("/api/videos/{video}/file"))?;
            std::fs::write(&out, &bytes)?;
            println!("saved {} ({} bytes)", out.display(), bytes.len());
        }
    }
    Ok(())
}

fn wait_for(c: &Client, id: &str, busy: &[&str]) -> Result<Value> {
    let mut last = String::new();
    loop {
        let v = c.get(&format!("/api/videos/{id}"))?;
        let st = s(&v, "status");
        let line = format!("{st} {:.0}%", v["progress"].as_f64().unwrap_or(0.0) * 100.0);
        if line != last {
            eprintln!("  {line}");
            last = line;
        }
        if !busy.contains(&st.as_str()) {
            return Ok(v);
        }
        sleep(Duration::from_millis(1500));
    }
}

fn show_video(v: &Value, raw: bool) {
    if raw {
        pretty(v);
        return;
    }
    println!("{}  {}  {}", s(v, "id"), s(v, "kind"), s(v, "status"));
    if !s(v, "error").is_empty() {
        println!("error: {}", s(v, "error"));
    }
    if let Some(r) = v.get("guard").filter(|g| !g.is_null()) {
        if let Ok(r) = serde_json::from_value::<Report>(r.clone()) {
            print_report(&r);
        }
    }
    if let Some(ai) = v.get("aiCheck").filter(|g| !g.is_null()) {
        let state = if ai["skipped"].as_bool().unwrap_or(false) {
            "skipped (no AI backend set)"
        } else if ai["ok"].as_bool().unwrap_or(false) {
            "passed"
        } else {
            "flagged"
        };
        println!("second check: {state}");
        if let Some(n) = ai["note"].as_str().filter(|n| !n.is_empty()) {
            println!("  {n}");
        }
        for i in ai["issues"].as_array().into_iter().flatten() {
            println!("  - {}", i.as_str().unwrap_or(""));
        }
    }
    if let Some(sb) = v.get("storyboard").filter(|g| !g.is_null()) {
        println!(
            "storyboard: {} ({} frames){}",
            s(sb, "status"),
            sb["shots"].as_array().map(|a| a.len()).unwrap_or(0),
            if s(sb, "error").is_empty() {
                String::new()
            } else {
                format!(" {}", s(sb, "error"))
            }
        );
    }
    if let Some(vc) = v.get("visualCheck").filter(|g| !g.is_null()) {
        let state = if vc["skipped"].as_bool().unwrap_or(false) {
            "skipped"
        } else if vc["ok"].as_bool().unwrap_or(false) {
            "passed"
        } else {
            "found problems (fnx fix VIDEO re-plans them)"
        };
        println!("visual check: {state}");
        if let Some(n) = vc["note"].as_str().filter(|n| !n.is_empty()) {
            println!("  {n}");
        }
        for i in vc["issues"].as_array().into_iter().flatten() {
            println!("  - {}: {}", s(i, "label"), s(i, "problem"));
        }
    }
    if let Some(vo) = v.get("voiceOver").filter(|g| !g.is_null()) {
        println!("voice-over: {} {}", s(vo, "status"), s(vo, "error"));
    }
    for p in v["posts"].as_array().into_iter().flatten() {
        println!(
            "post: {} {} {} {}{}",
            s(p, "platform"),
            s(p, "accountName"),
            s(p, "status"),
            s(p, "url"),
            if s(p, "error").is_empty() {
                String::new()
            } else {
                format!(" ({})", s(p, "error"))
            }
        );
    }
    if let Some(p) = v.get("plan").filter(|g| !g.is_null()) {
        println!("plan:");
        pretty(p);
    }
}

fn render_local(renderer: &Path, plan: &Path, assets: Option<&Path>, out: &Path) -> Result<()> {
    let script = renderer.join("scripts").join("render.mjs");
    if !script.exists() {
        bail!(
            "renderer not found at {} (set --renderer or FNX_RENDERER)",
            renderer.display()
        );
    }
    let abs = |p: &Path| std::fs::canonicalize(p).unwrap_or_else(|_| p.to_path_buf());
    let out_abs = if out.is_absolute() {
        out.to_path_buf()
    } else {
        std::env::current_dir()?.join(out)
    };
    // NODE_BIN lets Termux run the renderer inside Debian (termux/node-in-debian).
    let node = std::env::var("NODE_BIN").unwrap_or_else(|_| "node".into());
    let mut cmd = Command::new(node);
    cmd.arg(&script)
        .arg("--plan")
        .arg(abs(plan))
        .arg("--out")
        .arg(&out_abs);
    if let Some(a) = assets {
        cmd.arg("--assets").arg(abs(a));
    }
    let mut child = cmd
        .stdout(Stdio::piped())
        .spawn()
        .context("could not start node; is Node.js 20+ installed?")?;
    let stdout = child.stdout.take().context("no stdout")?;
    let mut failed = None;
    for line in BufReader::new(stdout).lines() {
        let line = line?;
        match serde_json::from_str::<Value>(&line) {
            Ok(ev) => match ev["event"].as_str() {
                Some("progress") => eprint!(
                    "\rrendering {:>3.0}%",
                    ev["progress"].as_f64().unwrap_or(0.0) * 100.0
                ),
                Some("bundling") => eprintln!("bundling templates (first run only)..."),
                Some("done") => eprintln!("\nsaved {}", s(&ev, "out")),
                Some("error") => failed = Some(s(&ev, "message")),
                _ => {}
            },
            Err(_) => eprintln!("{line}"),
        }
    }
    let status = child.wait()?;
    if let Some(m) = failed {
        bail!("render failed: {m}");
    }
    if !status.success() {
        bail!("render failed");
    }
    Ok(())
}
