//! `fnx mcp`: a Model Context Protocol server over stdio, so Claude Code,
//! Claude Desktop, Cursor or any MCP client can drive Fortnix Wrap: add
//! sources, plan a video, look at the storyboard and visual check, fix,
//! approve, render and (when the user asks) publish.
//!
//! Every tool calls the running fortnix-wrap server, so the same guardrail,
//! approvals and permissions apply as in the web app.

use crate::client::Client;
use crate::guard::{self, Rules};
use serde_json::{json, Value};
use std::io::{BufRead, Write};

const PROTOCOL: &str = "2025-06-18";

fn tool(name: &str, description: &str, props: Value, required: &[&str]) -> Value {
    json!({
        "name": name,
        "description": description,
        "inputSchema": { "type": "object", "properties": props, "required": required }
    })
}

fn tools() -> Vec<Value> {
    let s = |d: &str| json!({ "type": "string", "description": d });
    vec![
        tool("list_options", "Video kinds, sizes, style presets, transitions, text motions, backgrounds, scene layouts and outputs this server supports.", json!({}), &[]),
        tool("list_projects", "List products (projects) with their sources, assets and video counts.", json!({}), &[]),
        tool("create_project", "Create a product to make videos about.", json!({ "name": s("Product name") }), &["name"]),
        tool("get_project", "Show one product: brand, default look, sources, assets and videos.", json!({ "project": s("Project id") }), &["project"]),
        tool(
            "add_source",
            "Add material the videos may use: pasted text (website copy, docs, changelog, README) or a web page to read. Videos only state what sources say.",
            json!({ "project": s("Project id"), "title": s("Title for pasted text"), "text": s("Text to add"), "url": s("Web page to read instead of text") }),
            &["project"],
        ),
        tool(
            "plan_video",
            "Plan a new video from the product's sources. The plan is checked by the guardrail (and by Claude when configured) and then waits for approval.",
            json!({
                "project": s("Project id"),
                "kind": s("flythrough, reel, spotlight, release, promo, howto, stats, quote, demo, logo, lowerthird or audiogram"),
                "brief": s("What the video should focus on"),
                "format": s("landscape, portrait, square or feed"),
                "output": s("mp4 (default), webm, gif or prores"),
                "style": { "type": "object", "description": "Style options, e.g. {\"preset\":\"neon\",\"transition\":\"glitch\",\"captions\":true}" }
            }),
            &["project", "kind"],
        ),
        tool("get_video", "Status, plan, guardrail report, second check, storyboard, visual check, voice-over and posts of a video.", json!({ "video": s("Video id") }), &["video"]),
        tool(
            "edit_plan",
            "Replace a video's plan (the props object). It is checked again and needs approval again.",
            json!({ "video": s("Video id"), "props": { "type": "object", "description": "The full props object, see docs/plan-schema.md" } }),
            &["video", "props"],
        ),
        tool("storyboard", "Render one still from each part of the video and have Claude inspect them for overflow, contrast, safe-area and layout problems. Check get_video for the result.", json!({ "video": s("Video id") }), &["video"]),
        tool("fix_visual_problems", "Re-plan the video to fix the problems the visual check found, keeping the same facts.", json!({ "video": s("Video id") }), &["video"]),
        tool("make_voiceover", "Generate the narration for scenes that have voice-over text (needs the owner's ElevenLabs key), with word timings for captions.", json!({ "video": s("Video id") }), &["video"]),
        tool("approve_video", "Approve a plan that passed every check. Only do this when the user has looked at it or asked you to approve.", json!({ "video": s("Video id") }), &["video"]),
        tool("render_video", "Render an approved video. Check get_video for progress.", json!({ "video": s("Video id") }), &["video"]),
        tool("list_accounts", "Social accounts and automation webhooks the owner connected.", json!({}), &[]),
        tool(
            "publish_video",
            "Post a rendered MP4 to connected accounts. Public and hard to undo: only call this when the user has asked for this exact post.",
            json!({ "video": s("Video id"), "accountIds": { "type": "array", "items": { "type": "string" } }, "caption": s("Caption, checked against the sources; empty uses the video's own copy") }),
            &["video", "accountIds"],
        ),
        tool(
            "check_plan",
            "Run the claims guardrail on a plan and source text locally, without the server.",
            json!({ "plan": { "type": "object", "description": "Plan props or {kind, props}" }, "corpus": s("All source text") }),
            &["plan", "corpus"],
        ),
    ]
}

fn arg<'a>(a: &'a Value, k: &str) -> anyhow::Result<&'a str> {
    a.get(k)
        .and_then(|v| v.as_str())
        .filter(|s| !s.is_empty())
        .ok_or_else(|| anyhow::anyhow!("missing \"{k}\""))
}

fn call(c: &Client, name: &str, a: &Value) -> anyhow::Result<Value> {
    Ok(match name {
        "list_options" => c.get("/api/options")?,
        "list_projects" => c.get("/api/projects")?,
        "create_project" => c.send("POST", "/api/projects", &json!({ "name": arg(a, "name")? }))?,
        "get_project" => c.get(&format!("/api/projects/{}", arg(a, "project")?))?,
        "add_source" => {
            let p = arg(a, "project")?;
            let body = if let Some(u) = a.get("url").and_then(|v| v.as_str()).filter(|s| !s.is_empty()) {
                json!({ "kind": "url", "url": u })
            } else {
                json!({ "kind": "text", "title": a.get("title").cloned().unwrap_or(json!("")), "text": arg(a, "text")? })
            };
            c.send("POST", &format!("/api/projects/{p}/sources"), &body)?
        }
        "plan_video" => {
            let p = arg(a, "project")?;
            let mut body = json!({ "kind": arg(a, "kind")?, "brief": a.get("brief").cloned().unwrap_or(json!("")) });
            for k in ["format", "output", "style"] {
                if let Some(v) = a.get(k).filter(|v| !v.is_null()) {
                    body[k] = v.clone();
                }
            }
            c.send("POST", &format!("/api/projects/{p}/videos"), &body)?
        }
        "get_video" => c.get(&format!("/api/videos/{}", arg(a, "video")?))?,
        "edit_plan" => c.send("PUT", &format!("/api/videos/{}/plan", arg(a, "video")?), &json!({ "props": a.get("props").cloned().unwrap_or(json!({})) }))?,
        "storyboard" => c.send("POST", &format!("/api/videos/{}/storyboard", arg(a, "video")?), &json!({}))?,
        "fix_visual_problems" => c.send("POST", &format!("/api/videos/{}/fix", arg(a, "video")?), &json!({}))?,
        "make_voiceover" => c.send("POST", &format!("/api/videos/{}/voiceover", arg(a, "video")?), &json!({}))?,
        "approve_video" => c.send("POST", &format!("/api/videos/{}/approve", arg(a, "video")?), &json!({}))?,
        "render_video" => c.send("POST", &format!("/api/videos/{}/render", arg(a, "video")?), &json!({}))?,
        "list_accounts" => c.get("/api/v1/accounts")?,
        "publish_video" => c.send(
            "POST",
            &format!("/api/v1/videos/{}/publish", arg(a, "video")?),
            &json!({ "accountIds": a.get("accountIds").cloned().unwrap_or(json!([])), "caption": a.get("caption").cloned().unwrap_or(json!("")) }),
        )?,
        "check_plan" => {
            let plan = a.get("plan").cloned().unwrap_or(json!({}));
            let report = guard::check(&plan, arg(a, "corpus")?, &Rules::default());
            serde_json::to_value(report)?
        }
        other => anyhow::bail!("unknown tool {other}"),
    })
}

/// Runs the server until stdin closes.
pub fn serve(c: &Client) -> anyhow::Result<()> {
    let stdin = std::io::stdin();
    let mut out = std::io::stdout();
    for line in stdin.lock().lines() {
        let line = line?;
        if line.trim().is_empty() {
            continue;
        }
        let msg: Value = match serde_json::from_str(&line) {
            Ok(v) => v,
            Err(e) => {
                writeln!(
                    out,
                    "{}",
                    json!({ "jsonrpc": "2.0", "id": null, "error": { "code": -32700, "message": e.to_string() } })
                )?;
                out.flush()?;
                continue;
            }
        };
        let id = msg.get("id").cloned();
        let method = msg.get("method").and_then(|m| m.as_str()).unwrap_or("");
        // Notifications get no reply.
        let Some(id) = id else { continue };
        let result: Result<Value, (i64, String)> = match method {
            "initialize" => {
                let v = msg
                    .pointer("/params/protocolVersion")
                    .and_then(|v| v.as_str())
                    .unwrap_or(PROTOCOL);
                Ok(json!({
                    "protocolVersion": v,
                    "capabilities": { "tools": {} },
                    "serverInfo": { "name": "fortnix-wrap", "version": env!("CARGO_PKG_VERSION") },
                    "instructions": "Make motion videos about the user's product from their own material. Every claim must come from the sources; the guardrail enforces it. Plan, then storyboard and read the visual check, fix, and only approve, render or publish when the user asked."
                }))
            }
            "ping" => Ok(json!({})),
            "tools/list" => Ok(json!({ "tools": tools() })),
            "tools/call" => {
                let name = msg
                    .pointer("/params/name")
                    .and_then(|v| v.as_str())
                    .unwrap_or("");
                let args = msg
                    .pointer("/params/arguments")
                    .cloned()
                    .unwrap_or(json!({}));
                match call(c, name, &args) {
                    Ok(v) => Ok(
                        json!({ "content": [{ "type": "text", "text": serde_json::to_string_pretty(&v).unwrap_or_default() }], "isError": false }),
                    ),
                    Err(e) => Ok(
                        json!({ "content": [{ "type": "text", "text": format!("{e:#}") }], "isError": true }),
                    ),
                }
            }
            _ => Err((-32601, format!("method not found: {method}"))),
        };
        let reply = match result {
            Ok(r) => json!({ "jsonrpc": "2.0", "id": id, "result": r }),
            Err((code, m)) => {
                json!({ "jsonrpc": "2.0", "id": id, "error": { "code": code, "message": m } })
            }
        };
        writeln!(out, "{reply}")?;
        out.flush()?;
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn every_tool_has_a_schema_and_publish_is_explicit() {
        let list = tools();
        assert!(list.len() >= 15);
        for t in &list {
            assert_eq!(t["inputSchema"]["type"], "object", "{}", t["name"]);
            assert!(!t["description"].as_str().unwrap_or("").is_empty());
        }
        let publish = list.iter().find(|t| t["name"] == "publish_video").unwrap();
        assert!(publish["description"]
            .as_str()
            .unwrap()
            .to_lowercase()
            .contains("only"));
    }

    #[test]
    fn check_plan_runs_without_a_server() {
        let c = Client::new("http://127.0.0.1:9", None);
        let out = call(
            &c,
            "check_plan",
            &json!({ "plan": { "title": "Plans from $9", "scenes": [{ "headline": "Hi" }] }, "corpus": "Plans from $29" }),
        )
        .unwrap();
        assert_eq!(out["errors"], 1);
    }
}
