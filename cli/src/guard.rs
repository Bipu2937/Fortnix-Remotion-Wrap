//! Claims guardrail.
//!
//! The product promise: every claim in a video comes from the customer's own
//! source text. This module is the deterministic half of that promise. It walks
//! every on-screen string in a plan and checks that numbers, prices,
//! percentages, versions, domains, quotes, competitor names and risky offer
//! terms all appear in the corpus. It also refuses emoji. The Go server runs a
//! second, independent AI check after this one passes.
//!
//! What it promises is "nothing here that is not in your text", not "nothing
//! false": it cannot tell whether the corpus itself is right.

use regex::Regex;
use serde::{Deserialize, Serialize};
use serde_json::Value;
use std::collections::HashSet;
use std::sync::OnceLock;

/// Per-project rules. Everything is optional; defaults are applied on top.
#[derive(Debug, Clone, Default, Deserialize, Serialize)]
pub struct Rules {
    /// Extra phrases that must not appear unless the corpus says them.
    #[serde(default, deserialize_with = "null_as_empty")]
    pub deny_terms: Vec<String>,
    /// Competitor names. A competitor may only be named if the corpus names it.
    #[serde(default, deserialize_with = "null_as_empty")]
    pub competitors: Vec<String>,
    /// Phrases that are always fine even if missing from the corpus
    /// (for example the product's own name written differently).
    #[serde(default, deserialize_with = "null_as_empty")]
    pub allow_terms: Vec<String>,
    /// Turn off the built-in deny list (not recommended).
    #[serde(default)]
    pub no_default_deny: bool,
}

fn null_as_empty<'de, D: serde::Deserializer<'de>>(d: D) -> Result<Vec<String>, D::Error> {
    Ok(Option::<Vec<String>>::deserialize(d)?.unwrap_or_default())
}

/// Offer and superlative phrases that small companies get in trouble for.
pub const DEFAULT_DENY: &[&str] = &[
    "free trial",
    "free forever",
    "forever free",
    "money-back",
    "money back",
    "guarantee",
    "guaranteed",
    "risk-free",
    "no credit card",
    "award-winning",
    "award winning",
    "best",
    "#1",
    "number one",
    "no. 1",
    "fastest",
    "cheapest",
    "leading",
    "certified",
    "compliant",
    "accredited",
    "trusted by",
    "used by",
    "unlimited",
    "lifetime",
    "discount",
    "% off",
    "testimonial",
    "5-star",
    "five-star",
];

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
#[serde(rename_all = "lowercase")]
pub enum Severity {
    Error,
    Warning,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Issue {
    pub severity: Severity,
    pub rule: String,
    /// JSON path of the string, e.g. "props.scenes[1].body".
    pub path: String,
    pub text: String,
    pub detail: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Report {
    pub ok: bool,
    pub checked_strings: usize,
    pub errors: usize,
    pub warnings: usize,
    pub issues: Vec<Issue>,
}

// Keys whose values are not on-screen text.
const SKIP_KEYS: &[&str] = &[
    "image",
    "focus",
    "logo",
    "music",
    "voice",
    "assetBase",
    "primary",
    "accent",
    "background",
    "fontFamily",
    "kind",
    "type",
    "musicVolume",
    "sceneSeconds",
    "id",
    "format",
    "style",
    "layout",
    "camera",
    "lottie",
    "seconds",
    "device",
    "language",
    "filename",
    "highlight",
    "narration",
    "video",
    "beats",
    "musicSeconds",
    "storyboard",
];

fn re(cell: &'static OnceLock<Regex>, pat: &str) -> &'static Regex {
    cell.get_or_init(|| Regex::new(pat).expect("valid regex"))
}

fn number_re() -> &'static Regex {
    static R: OnceLock<Regex> = OnceLock::new();
    // currency? digits (with , or . groups) then an optional unit.
    re(
        &R,
        r"(?i)(?P<cur>[$€£¥]|aud|usd)?\s?(?P<num>\d[\d,]*(?:\.\d+)?)\s?(?P<unit>%|x\b|k\b|m\b|\+)?",
    )
}

fn version_re() -> &'static Regex {
    static R: OnceLock<Regex> = OnceLock::new();
    re(&R, r"(?i)\bv?\d+(?:\.\d+){1,3}\b")
}

fn domain_re() -> &'static Regex {
    static R: OnceLock<Regex> = OnceLock::new();
    re(
        &R,
        r"(?i)\b(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}\b",
    )
}

fn quote_re() -> &'static Regex {
    static R: OnceLock<Regex> = OnceLock::new();
    re(&R, "[\"\u{201C}]([^\"\u{201D}]{4,})[\"\u{201D}]")
}

/// Lowercase, straight quotes, single spaces.
pub fn normalise(s: &str) -> String {
    let s = s
        .replace(['\u{2018}', '\u{2019}'], "'")
        .replace(['\u{201C}', '\u{201D}'], "\"")
        .replace(['\u{2013}', '\u{2014}'], "-")
        .to_lowercase();
    s.split_whitespace().collect::<Vec<_>>().join(" ")
}

#[derive(Debug, Clone, PartialEq, Eq, Hash)]
struct NumTok {
    currency: bool,
    unit: String,
    value: String,
}

fn numbers(s: &str) -> Vec<(NumTok, String)> {
    let mut out = Vec::new();
    for c in number_re().captures_iter(s) {
        let raw = c
            .get(0)
            .map(|m| m.as_str().trim().to_string())
            .unwrap_or_default();
        let num = c.name("num").map(|m| m.as_str()).unwrap_or("");
        let value = num.replace(',', "");
        let value = value.trim_end_matches('.').to_string();
        out.push((
            NumTok {
                currency: c.name("cur").is_some(),
                unit: c
                    .name("unit")
                    .map(|m| m.as_str().to_lowercase())
                    .unwrap_or_default(),
                value,
            },
            raw,
        ));
    }
    out
}

fn has_emoji(s: &str) -> bool {
    s.chars().any(|c| {
        let u = c as u32;
        (0x1F000..=0x1FAFF).contains(&u)
            || (0x2600..=0x27BF).contains(&u)
            || (0x1F900..=0x1F9FF).contains(&u)
            || u == 0xFE0F
            || u == 0x200D
    })
}

fn contains_term(haystack: &str, term: &str) -> bool {
    let t = normalise(term);
    if t.is_empty() {
        return false;
    }
    // Whole-word match where the term starts/ends with a word character.
    let starts_word = t
        .chars()
        .next()
        .map(|c| c.is_alphanumeric())
        .unwrap_or(false);
    let ends_word = t
        .chars()
        .last()
        .map(|c| c.is_alphanumeric())
        .unwrap_or(false);
    let pat = format!(
        "{}{}{}",
        if starts_word { r"\b" } else { "" },
        regex::escape(&t),
        if ends_word { r"\b" } else { "" }
    );
    Regex::new(&pat)
        .map(|r| r.is_match(haystack))
        .unwrap_or(false)
}

/// Collect (path, text) for every on-screen string in the plan.
pub fn texts(plan: &Value) -> Vec<(String, String)> {
    fn walk(v: &Value, path: String, parent: &str, out: &mut Vec<(String, String)>) {
        match v {
            Value::String(s) => {
                if !s.trim().is_empty() {
                    out.push((path, s.clone()));
                }
            }
            Value::Array(a) => {
                for (i, x) in a.iter().enumerate() {
                    walk(x, format!("{path}[{i}]"), parent, out);
                }
            }
            Value::Object(m) => {
                for (k, x) in m {
                    if SKIP_KEYS.contains(&k.as_str()) {
                        continue;
                    }
                    // brand.text is a colour, not copy.
                    if parent == "brand" && k == "text" {
                        continue;
                    }
                    let p = if path.is_empty() {
                        k.clone()
                    } else {
                        format!("{path}.{k}")
                    };
                    walk(x, p, k, out);
                }
            }
            _ => {}
        }
    }
    let mut out = Vec::new();
    walk(plan, String::new(), "", &mut out);
    out
}

/// Run every deterministic check. `plan` is either {kind, props} or bare props.
pub fn check(plan: &Value, corpus: &str, rules: &Rules) -> Report {
    let corpus_n = normalise(corpus);
    let corpus_nums: HashSet<NumTok> = numbers(&corpus_n).into_iter().map(|(t, _)| t).collect();
    let corpus_values: HashSet<String> = corpus_nums.iter().map(|t| t.value.clone()).collect();
    let allow: Vec<String> = rules.allow_terms.iter().map(|a| normalise(a)).collect();

    let mut deny: Vec<String> = rules.deny_terms.clone();
    if !rules.no_default_deny {
        deny.extend(DEFAULT_DENY.iter().map(|s| s.to_string()));
    }

    let mut issues = Vec::new();
    let mut push = |sev: Severity, rule: &str, path: &str, text: &str, detail: String| {
        issues.push(Issue {
            severity: sev,
            rule: rule.into(),
            path: path.into(),
            text: text.into(),
            detail,
        });
    };

    // A bare {"caption": "..."} checks one piece of copy, such as a social post.
    let caption_only = plan.get("props").is_none()
        && plan.get("title").is_none()
        && plan.get("caption").map(|c| c.is_string()).unwrap_or(false);
    let props = plan.get("props").unwrap_or(plan);
    if corpus_n.trim().is_empty() {
        push(Severity::Error, "empty-corpus", "", "", "There is no source text, so no claim can be checked. Add your website, docs or changelog first.".into());
    }
    if !caption_only {
        match props.get("title").and_then(|t| t.as_str()) {
            Some(t) if !t.trim().is_empty() => {}
            _ => push(
                Severity::Error,
                "schema",
                "props.title",
                "",
                "The plan needs a title (it is the cover frame).".into(),
            ),
        }
        let kind = plan
            .get("kind")
            .and_then(|k| k.as_str())
            .or_else(|| props.get("kind").and_then(|k| k.as_str()))
            .unwrap_or("");
        let scenes = props
            .get("scenes")
            .and_then(|s| s.as_array())
            .map(|a| a.len())
            .unwrap_or(0);
        if kind != "release" && scenes == 0 {
            push(
                Severity::Error,
                "schema",
                "props.scenes",
                "",
                "The plan needs at least one scene.".into(),
            );
        }
        if kind == "release"
            && props
                .pointer("/release/items")
                .and_then(|i| i.as_array())
                .map(|a| a.is_empty())
                .unwrap_or(true)
        {
            push(
                Severity::Error,
                "schema",
                "props.release.items",
                "",
                "A release video needs at least one change.".into(),
            );
        }
    }

    let strings = texts(props);
    for (path, text) in &strings {
        let path = format!("props.{path}");
        let tn = normalise(text);
        let allowed = |s: &str| {
            allow
                .iter()
                .any(|a| a.contains(s) || s.contains(a.as_str()))
        };

        if has_emoji(text) {
            push(
                Severity::Error,
                "no-emoji",
                &path,
                text,
                "Emoji are not allowed in videos.".into(),
            );
        }

        // Versions first, so "1.4" is not also judged as a number.
        let mut seen_versions = HashSet::new();
        for m in version_re().find_iter(&tn) {
            let v = m.as_str().trim_start_matches('v').to_string();
            seen_versions.insert(v.clone());
            if !corpus_n.contains(&v) && !allowed(&v) {
                push(
                    Severity::Error,
                    "version",
                    &path,
                    text,
                    format!("Version \"{}\" is not in the source text.", m.as_str()),
                );
            }
        }

        for (tok, raw) in numbers(&tn) {
            if seen_versions.contains(&tok.value) || allowed(&raw) {
                continue;
            }
            let found = if tok.currency || tok.unit == "%" {
                corpus_nums.iter().any(|c| {
                    c.value == tok.value
                        && c.currency == tok.currency
                        && (tok.unit != "%" || c.unit == "%")
                })
            } else {
                corpus_values.contains(&tok.value)
            };
            if !found {
                let small = !tok.currency
                    && tok.unit.is_empty()
                    && tok.value.parse::<f64>().map(|n| n <= 10.0).unwrap_or(false);
                let what = if tok.currency {
                    "Price"
                } else if tok.unit == "%" {
                    "Percentage"
                } else {
                    "Number"
                };
                push(
                    if small {
                        Severity::Warning
                    } else {
                        Severity::Error
                    },
                    if tok.currency { "price" } else { "number" },
                    &path,
                    text,
                    format!("{what} \"{raw}\" is not in the source text."),
                );
            }
        }

        for m in domain_re().find_iter(&tn) {
            let d = m.as_str().trim_start_matches("www.");
            // Skip things like "e.g" or decimals that slipped through.
            if d.chars().all(|c| c.is_ascii_digit() || c == '.') {
                continue;
            }
            if !corpus_n.contains(d) && !allowed(d) {
                push(
                    Severity::Error,
                    "domain",
                    &path,
                    text,
                    format!("Web address \"{d}\" is not in the source text."),
                );
            }
        }

        // A quote scene must be copied word for word from the sources.
        if path.ends_with(".quote.text") {
            let q =
                normalise(text.trim_matches(|c| c == '"' || c == '\u{201C}' || c == '\u{201D}'));
            if !corpus_n.contains(&q) {
                push(
                    Severity::Error,
                    "quote",
                    &path,
                    text,
                    "This quote does not appear word for word in the source text.".into(),
                );
            }
        }

        for c in quote_re().captures_iter(text) {
            let q = normalise(&c[1]);
            if !corpus_n.contains(&q) {
                push(
                    Severity::Error,
                    "quote",
                    &path,
                    text,
                    format!(
                        "Quoted words \"{}\" do not appear word for word in the source text.",
                        &c[1]
                    ),
                );
            }
        }

        for term in &deny {
            if contains_term(&tn, term)
                && !contains_term(&corpus_n, term)
                && !allowed(&normalise(term))
            {
                push(
                    Severity::Error,
                    "deny-term",
                    &path,
                    text,
                    format!("\"{term}\" is a claim the source text does not make."),
                );
            }
        }

        for comp in &rules.competitors {
            if contains_term(&tn, comp) && !contains_term(&corpus_n, comp) {
                push(
                    Severity::Error,
                    "competitor",
                    &path,
                    text,
                    format!(
                        "Competitor \"{comp}\" is named, but the source text does not mention it."
                    ),
                );
            }
        }

        if path.ends_with(".headline") && text.chars().count() > 60 {
            push(
                Severity::Warning,
                "length",
                &path,
                text,
                "Headline is long for a video (over 60 characters).".into(),
            );
        }
    }

    let errors = issues
        .iter()
        .filter(|i| i.severity == Severity::Error)
        .count();
    let warnings = issues.len() - errors;
    Report {
        ok: errors == 0,
        checked_strings: strings.len(),
        errors,
        warnings,
        issues,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    const CORPUS: &str = "Fortnix HCM. Rostering for hospitality. Plans start at $29 per month. \
        Release v1.4 (December 2026): shift swaps. 98% of timesheets approved same day. Visit fortnix.com.au. \
        \"Rosters in minutes, not hours\". Works with Xero.";

    fn plan(scenes: Value) -> Value {
        json!({"kind":"reel","props":{"title":"Rosters in minutes","brand":{"name":"Fortnix","text":"#FFFFFF","primary":"#14E0C8"},"scenes":scenes,"cta":{"text":"Try it","url":"fortnix.com.au"}}})
    }

    #[test]
    fn clean_plan_passes() {
        let r = check(
            &plan(
                json!([{"headline":"Plans from $29 per month","body":"98% approved same day. Works with Xero."}]),
            ),
            CORPUS,
            &Rules::default(),
        );
        assert!(r.ok, "{:?}", r.issues);
    }

    #[test]
    fn style_and_layout_fields_are_not_checked() {
        let mut p = plan(
            json!([{"layout":"stat","headline":"Approved same day","stat":{"value":"98%","label":"of timesheets"},"camera":"tilt","seconds":4}]),
        );
        p["props"]["style"] =
            json!({"preset":"neon","transition":"iris","headingFont":"Best Font 2000"});
        p["props"]["format"] = json!("square");
        let r = check(&p, CORPUS, &Rules::default());
        assert!(r.ok, "{:?}", r.issues);
    }

    #[test]
    fn stat_and_chart_numbers_are_checked() {
        let r = check(
            &plan(
                json!([{"layout":"chart","headline":"Results","chart":{"items":[{"label":"Approved same day","value":"99%"}]}}]),
            ),
            CORPUS,
            &Rules::default(),
        );
        assert!(!r.ok);
        assert!(r
            .issues
            .iter()
            .any(|i| i.path.contains("chart.items[0].value")));
    }

    #[test]
    fn quote_scene_must_be_verbatim() {
        let ok = check(
            &plan(
                json!([{"layout":"quote","headline":"Customers","quote":{"text":"Rosters in minutes, not hours"}}]),
            ),
            CORPUS,
            &Rules::default(),
        );
        assert!(ok.ok, "{:?}", ok.issues);
        let bad = check(
            &plan(
                json!([{"layout":"quote","headline":"Customers","quote":{"text":"Rosters in seconds, not hours"}}]),
            ),
            CORPUS,
            &Rules::default(),
        );
        assert!(bad.issues.iter().any(|i| i.rule == "quote"));
    }

    #[test]
    fn caption_only_checks_the_text() {
        let ok = check(
            &json!({"caption":"Plans start at $29 per month. Visit fortnix.com.au #rostering"}),
            CORPUS,
            &Rules::default(),
        );
        assert!(ok.ok, "{:?}", ok.issues);
        let bad = check(
            &json!({"caption":"The best rostering app, free trial today"}),
            CORPUS,
            &Rules::default(),
        );
        assert!(!bad.ok);
    }

    #[test]
    fn terminal_and_code_must_come_from_sources() {
        let corpus = "Install with npm install acme-sdk. Then call acme.init() with your key.";
        let ok = check(
            &plan(
                json!([{"layout":"terminal","headline":"Install","terminal":{"lines":[{"cmd":"npm install acme-sdk"}]}},{"layout":"code","headline":"Use it","code":{"language":"ts","filename":"index.ts","code":"acme.init()"}}]),
            ),
            corpus,
            &Rules::default(),
        );
        assert!(
            ok.issues
                .iter()
                .all(|i| !i.path.contains("terminal") && !i.path.contains("code")),
            "{:?}",
            ok.issues
        );
        let bad = check(
            &plan(
                json!([{"layout":"code","headline":"Use it","code":{"code":"acme.connect(\"api.acme.io\", 8080)"}}]),
            ),
            corpus,
            &Rules::default(),
        );
        assert!(
            bad.issues.iter().any(|i| i.path.contains("code.code")),
            "{:?}",
            bad.issues
        );
    }

    #[test]
    fn invented_price_fails() {
        let r = check(
            &plan(json!([{"headline":"Only $19 a month"}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(!r.ok);
        assert!(r.issues.iter().any(|i| i.rule == "price"));
    }

    #[test]
    fn number_without_currency_does_not_match_price() {
        let r = check(
            &plan(json!([{"headline":"Save $98 today"}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(r.issues.iter().any(|i| i.rule == "price"));
    }

    #[test]
    fn invented_percentage_fails() {
        let r = check(
            &plan(json!([{"headline":"50% faster payroll"}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(!r.ok);
    }

    #[test]
    fn deny_terms_and_superlatives() {
        let r = check(
            &plan(json!([{"headline":"The best rostering app, free trial"}])),
            CORPUS,
            &Rules::default(),
        );
        let rules: Vec<_> = r.issues.iter().map(|i| i.rule.as_str()).collect();
        assert_eq!(rules.iter().filter(|r| **r == "deny-term").count(), 2);
        // "best" inside another word is fine.
        let r = check(
            &plan(json!([{"headline":"Bestow rosters"}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(r.ok, "{:?}", r.issues);
    }

    #[test]
    fn emoji_fails() {
        let r = check(
            &plan(json!([{"headline":"Rosters \u{1F680}"}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(r.issues.iter().any(|i| i.rule == "no-emoji"));
    }

    #[test]
    fn version_and_domain() {
        let ok = check(
            &plan(json!([{"headline":"New in v1.4","body":"See fortnix.com.au"}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(ok.ok, "{:?}", ok.issues);
        let bad = check(
            &plan(json!([{"headline":"New in v2.0","body":"See fortnix.io"}])),
            CORPUS,
            &Rules::default(),
        );
        let rules: Vec<_> = bad.issues.iter().map(|i| i.rule.as_str()).collect();
        assert!(
            rules.contains(&"version") && rules.contains(&"domain"),
            "{rules:?}"
        );
    }

    #[test]
    fn quotes_must_be_verbatim() {
        let ok = check(
            &plan(json!([{"headline":"\u{201C}Rosters in minutes, not hours\u{201D}"}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(ok.ok, "{:?}", ok.issues);
        let bad = check(
            &plan(json!([{"headline":"\"Saved us ten hours a week\""}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(bad.issues.iter().any(|i| i.rule == "quote"));
    }

    #[test]
    fn competitors() {
        let rules = Rules {
            competitors: vec!["Deputy".into(), "Xero".into()],
            ..Default::default()
        };
        let r = check(
            &plan(json!([{"headline":"Better than Deputy","body":"Works with Xero"}])),
            CORPUS,
            &rules,
        );
        let c: Vec<_> = r.issues.iter().filter(|i| i.rule == "competitor").collect();
        assert_eq!(c.len(), 1);
    }

    #[test]
    fn brand_colour_is_not_copy() {
        let r = check(
            &plan(json!([{"headline":"Works with Xero"}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(!r.issues.iter().any(|i| i.text == "#FFFFFF"));
    }

    #[test]
    fn small_numbers_warn_only() {
        let r = check(
            &plan(json!([{"headline":"3 steps to a roster"}])),
            CORPUS,
            &Rules::default(),
        );
        assert!(r.ok);
        assert_eq!(r.warnings, 1);
    }

    #[test]
    fn empty_corpus_fails_closed() {
        let r = check(
            &plan(json!([{"headline":"Rosters"}])),
            "",
            &Rules::default(),
        );
        assert!(!r.ok);
    }
}
