//! Small blocking client for the Go server's HTTP API.

use anyhow::{anyhow, Context, Result};
use serde_json::Value;
use std::io::Read;
use std::time::Duration;

pub struct Client {
    pub base: String,
    token: Option<String>,
    agent: ureq::Agent,
}

impl Client {
    pub fn new(base: &str, token: Option<String>) -> Self {
        let agent = ureq::AgentBuilder::new()
            .timeout_connect(Duration::from_secs(5))
            .timeout_read(Duration::from_secs(600))
            .build();
        Client {
            base: base.trim_end_matches('/').to_string(),
            token,
            agent,
        }
    }

    fn req(&self, method: &str, path: &str) -> ureq::Request {
        let r = self
            .agent
            .request(method, &format!("{}{}", self.base, path));
        match &self.token {
            Some(t) if !t.is_empty() => r.set("Authorization", &format!("Bearer {t}")),
            _ => r,
        }
    }

    fn handle(res: Result<ureq::Response, ureq::Error>) -> Result<Value> {
        match res {
            Ok(r) => {
                let text = r.into_string()?;
                if text.trim().is_empty() {
                    return Ok(Value::Null);
                }
                Ok(
                    serde_json::from_str(&text)
                        .context("server sent something that is not JSON")?,
                )
            }
            Err(ureq::Error::Status(code, r)) => {
                let body = r.into_string().unwrap_or_default();
                let msg = serde_json::from_str::<Value>(&body)
                    .ok()
                    .and_then(|v| v.get("error").and_then(|e| e.as_str()).map(String::from))
                    .unwrap_or(body);
                Err(anyhow!("server answered {code}: {msg}"))
            }
            Err(e) => Err(anyhow!(
                "could not reach the server: {e}. Is `fortnix-wrap` running?"
            )),
        }
    }

    pub fn get(&self, path: &str) -> Result<Value> {
        Self::handle(self.req("GET", path).call())
    }

    pub fn delete(&self, path: &str) -> Result<Value> {
        Self::handle(self.req("DELETE", path).call())
    }

    pub fn send(&self, method: &str, path: &str, body: &Value) -> Result<Value> {
        Self::handle(self.req(method, path).send_json(body.clone()))
    }

    pub fn upload(&self, path: &str, name: &str, bytes: &[u8]) -> Result<Value> {
        let p = format!("{path}?name={}", urlencode(name));
        Self::handle(
            self.req("POST", &p)
                .set("Content-Type", "application/octet-stream")
                .send_bytes(bytes),
        )
    }

    pub fn download(&self, path: &str) -> Result<Vec<u8>> {
        match self.req("GET", path).call() {
            Ok(r) => {
                let mut buf = Vec::new();
                r.into_reader().read_to_end(&mut buf)?;
                Ok(buf)
            }
            Err(ureq::Error::Status(code, _)) => Err(anyhow!("server answered {code}")),
            Err(e) => Err(anyhow!("could not reach the server: {e}")),
        }
    }
}

fn urlencode(s: &str) -> String {
    s.bytes()
        .map(|b| match b {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'-' | b'_' | b'.' | b'~' => {
                (b as char).to_string()
            }
            _ => format!("%{b:02X}"),
        })
        .collect()
}
