# Publishing and automation

Fortnix Wrap posts finished videos with **your own** platform apps and sign-ins. It has no
shared app of its own, so nothing is posted under anyone else's name and you stay inside each
platform's rules. Nothing is posted until you press **Publish** on a video, unless you tick
**Auto-publish** on an account and turn on autopilot, or an API call asks for it.

Every caption is checked against your sources by the same guardrail as the video, so a post
cannot claim a price, number or offer your material does not state.

## Before you start

1. Run the server behind HTTPS on an address the internet can reach (a reverse proxy such as
   Caddy, nginx or a Cloudflare Tunnel in front of `127.0.0.1:8787`).
2. Set `FNX_ADMIN_TOKEN` in `.env` (the server refuses a public address without it).
3. Set the public address in **Settings** (or `FNX_PUBLIC_URL`), for example
   `https://videos.yourdomain.com`.
4. Open **Integrations**. It lists the exact redirect address to give each platform app.

Instagram and TikTok download the MP4 from this server through a signed link that expires
after 48 hours (`/media/<video>.mp4?exp=...&sig=...`). Facebook and YouTube receive the file
directly.

## Facebook Pages and Instagram (one Meta app)

1. Create an app at developers.facebook.com (type: Business).
2. Add **Facebook Login for Business** and set the valid OAuth redirect URI to the address shown
   in Integrations (`<public address>/api/oauth/meta/callback`).
3. Ask for these permissions: `pages_show_list`, `pages_read_engagement`, `pages_manage_posts`,
   `business_management`, `instagram_basic`, `instagram_content_publish`.
4. Link each Instagram professional account to a Facebook Page.
5. Paste the app id and secret into Integrations, then press **Connect Facebook and Instagram**.
   Every Page you manage, and the Instagram account linked to it, appears as an account.

While the app is in development mode it only works for people with a role on the app. To post
for other businesses, Meta's app review must approve the permissions above.

Instagram allows 100 API posts per account per 24 hours. Reels go to the feed too.

## YouTube

1. In Google Cloud, create a project, enable **YouTube Data API v3**, configure the OAuth
   consent screen and create an OAuth client (type: Web application).
2. Add the redirect address from Integrations (`<public address>/api/oauth/google/callback`).
3. Paste the client id and secret into Integrations and press **Connect YouTube**.

Uploads from an unverified Google project are locked to private by YouTube until the project
passes Google's audit. Choose public, unlisted or private per channel in Integrations.
Vertical videos under three minutes show as Shorts.

## TikTok

1. Create an app at developers.tiktok.com with **Login Kit** and the **Content Posting API**
   (Direct Post), scopes `user.info.basic` and `video.publish`.
2. Add the redirect address from Integrations (`<public address>/api/oauth/tiktok/callback`).
3. Verify your public address's domain (or URL prefix) in the TikTok app; TikTok only pulls
   videos from verified addresses.
4. Paste the client key and secret into Integrations and press **Connect TikTok**.

Until TikTok audits your app, posts can only be private (`SELF_ONLY`), which is the default.
After the audit, choose another privacy level per account. Posts are labelled as AI-generated
content unless you set the account option `aiLabel` to `false`.

## Any other platform (LinkedIn, X, Threads, Pinterest...)

Add a **webhook** account pointing at Zapier, Make, n8n, Buffer or your own code. On Publish it
receives:

```json
{
  "id": "evt_...",
  "type": "publish.request",
  "createdAt": "2026-12-18T10:00:00Z",
  "data": {
    "video": { "id": "vid_...", "title": "...", "kind": "reel", "format": "portrait", "duration": 18.5,
               "url": "https://videos.example.com/media/vid_....mp4?exp=...&sig=..." },
    "caption": "...",
    "platform": "",
    "account": "Zapier to LinkedIn"
  }
}
```

The `url` is present when the server has a public address. Answer with any 2xx status.

## Signatures

Every webhook delivery, callback and publish request carries:

```
X-Fnx-Event: video.rendered
X-Fnx-Delivery: dlv_...
X-Fnx-Signature: t=1766052000,v1=5f2c...
```

`v1` is the hex HMAC-SHA256 of `"<t>.<raw body>"` with the secret you were shown when you
added the webhook (or the callback secret in Integrations for `callbackUrl`). Reject requests
older than five minutes. In Node:

```js
import crypto from "node:crypto";
function verify(secret, header, rawBody) {
  const parts = Object.fromEntries(header.split(",").map((p) => p.split("=")));
  const mac = crypto.createHmac("sha256", secret).update(`${parts.t}.${rawBody}`).digest("hex");
  const fresh = Math.abs(Date.now() / 1000 - Number(parts.t)) < 300;
  return fresh && crypto.timingSafeEqual(Buffer.from(mac), Buffer.from(parts.v1));
}
```

## Events

| Event | When |
|---|---|
| `video.planned` | The plan passed both checks and waits for approval (or was auto-approved). |
| `video.blocked` | A check failed; `data.guard` and `data.aiCheck` say which lines. |
| `video.failed` | Planning could not run. |
| `video.approved` | Approved, by you or automatically. |
| `video.rendered` | The MP4 is ready; `data.video.publicUrl` is a 48-hour link when available. |
| `video.render_failed` | The render did not finish. |
| `video.published` | One account posted it; `data.url` is the post. |
| `video.publish_failed` | One account failed; `data.error` says why. |

## The automation API

Create an API key in Integrations and send it as `Authorization: Bearer fnx_...`.
The full reference is served at `/openapi.yaml`.

```sh
curl -X POST https://videos.example.com/api/v1/videos \
  -H "Authorization: Bearer fnx_..." -H "Content-Type: application/json" \
  -d '{
    "projectName": "Rosterly",
    "sources": [{ "url": "https://rosterly.example.com" }, { "title": "Notes", "text": "..." }],
    "kind": "promo",
    "format": "portrait",
    "style": { "preset": "neon", "progressBar": true },
    "autoApprove": true,
    "publish": [{ "accountId": "acc_..." }],
    "callbackUrl": "https://n8n.example.com/webhook/fortnix"
  }'
```

Without `autoApprove` the video waits for you; approve it in the app or with
`POST /api/v1/videos/{id}/approve {"render": true}`. Then follow it with
`GET /api/v1/videos/{id}`, the `callbackUrl`, or your webhooks.

### n8n, Zapier and Make

- **Trigger a video**: an HTTP Request node / Webhooks by Zapier "POST" / Make HTTP module
  calling `POST /api/v1/videos`.
- **React to a finished video**: add a webhook in Integrations pointing at the tool's
  catch-hook address, with the events you need.
- **Post somewhere new**: add a webhook account and build the posting step in the tool.

### GitHub releases

Add `<public address>/api/v1/hooks/github/<projectId>` as a repository webhook (content type
`application/json`, the GitHub secret from Integrations, only **Releases** events). Each
published release becomes a release video waiting for approval. Add `?autoApprove=1` and
`&publish=acc_1,acc_2` to the address to render and post it without waiting.
