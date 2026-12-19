# Keys and accounts: where to get each one

Made from `server/internal/guide/keys.go`; the app shows the same guide under Settings > How to get each key,
and `fnx keys` prints it. Nothing here is needed to make videos: the offline engine works with no key.

## Start here

### Nothing at all (offline engine)

Plans videos from your pictures, clips, logo and text with the built-in engine. No AI, no account.

- **Needed:** Nothing to set up.
- **Cost:** Free.

1. Open the app, give your product a name and drop in screenshots, a logo or some text.
2. Leave Video type on Let the app choose and press Make my video.

**Where it goes:** Settings > Who plans your videos > Offline planner (the default when no key is set).

**CLI:** `fnx settings --backend offline`

## Who plans your videos

### Anthropic API key (Claude)

Lets Claude write the script and check each video's frames for problems.

- **Needed:** Optional. Without it the offline engine plans the videos.
- **Cost:** Pay as you go on your own Anthropic account; add credit under Billing in the Claude Console first.
- **Where:** https://platform.claude.com/keys/api-keys

1. Sign in or sign up at platform.claude.com (the Claude Console).
2. Open Billing and add credit; the key does nothing without it.
3. Open API keys (platform.claude.com/keys/api-keys) and press Create key. If it offers other ways to connect, choose Somewhere else.
4. Give it a name such as Fortnix Wrap, keep Linked account as yourself, and create it.
5. Copy the key straight away: the Console shows it only once. It starts with sk-ant-api.

**Where it goes:** Settings > Who plans your videos > Claude with an Anthropic API key, then paste it into Anthropic API key.

**Environment variable:** `ANTHROPIC_API_KEY`

**CLI:** `fnx settings --backend anthropic --api-key sk-ant-api...`

> A Claude Pro or Max sign-in is not an API key and cannot be used here; Anthropic does not allow other apps to use it.

> Keep the key private. If it leaks, delete it on the same page and make a new one.

### Claude Code on this machine

Uses the claude command that is already signed in on the machine running the server. No key is stored in the app.

- **Needed:** Optional, instead of an API key.
- **Cost:** Whatever your Claude Code sign-in uses.
- **Where:** https://code.claude.com/docs/en/setup

1. Install Claude Code on the machine that runs the server (see the setup page).
2. Run claude once in a terminal and sign in.
3. Check it works: claude -p "say hi" should answer.

**Where it goes:** Settings > Who plans your videos > Claude Code on this machine. If claude is not on the PATH, give its full path in Claude Code command.

**CLI:** `fnx settings --backend claude-cli`

## Voice-over

### Kokoro voice (free, on your device)

Reads each scene's voice-over line aloud with the open Kokoro-82M model, on this machine. Captions follow the words.

- **Needed:** Optional. Used for voice-overs when no ElevenLabs key is set, or when you pick it.
- **Cost:** Free. About 90 MB to download once, then it works offline.
- **Where:** https://huggingface.co/onnx-community/Kokoro-82M-v1.0-ONNX

1. On a computer: run make voice in the project folder (it runs npm ci in voice/).
2. In Termux: run bash termux/setup.sh --voice (it installs Kokoro inside the Debian that renders).
3. Make your first voice-over: the model downloads then, so be online that once.
4. Pick a voice in Settings > Voice-over. Heart (af_heart) is the default; names starting a are American, b British.

**Where it goes:** Settings > Voice-over > Kokoro. Nothing to paste.

**CLI:** `fnx settings --voice-engine kokoro --kokoro-voice af_heart   (try one: fnx speak --text "Hello" --out hello.wav)`

> Kokoro speaks English. It gives no word timings, so captions are timed by word length.

### ElevenLabs API key and voice ID

Studio-quality narration with exact word timings for captions, in many languages.

- **Needed:** Optional. Kokoro is the free alternative.
- **Cost:** ElevenLabs has a free tier with a monthly character allowance; paid plans add more.
- **Where:** https://elevenlabs.io/app/developers/api-keys

1. Sign in at elevenlabs.io.
2. Open MCP and API in the sidebar, then the API Keys tab (elevenlabs.io/app/developers/api-keys), and create a key.
3. Name it Fortnix Wrap. If you restrict its scope, allow Text to Speech. Leave Expire After on Never, create it and copy the key.
4. For a voice ID: open Voices > My Voices, press the three dots on a voice and choose Copy voice ID. Leave it empty to use the default voice.

**Where it goes:** Settings > Voice-over > ElevenLabs: paste the key, and the voice ID if you have one.

**Environment variable:** `ELEVENLABS_API_KEY`

**CLI:** `fnx settings --voice-engine elevenlabs --elevenlabs-key KEY --voice-id VOICE_ID`

## Running it on the internet

### Admin token (FNX_ADMIN_TOKEN)

A password for your server. Needed before the server can have a public address.

- **Needed:** Required for posting to Instagram or TikTok and for any address the internet can reach.
- **Cost:** Free.

1. Make a long random token: openssl rand -hex 32 (in Termux: pkg install openssl-tool first).
2. Put it in .env in the project folder as FNX_ADMIN_TOKEN=the-token.
3. Restart the server. The web app asks for the token once.

**Where it goes:** .env, then the web app's token screen.

**Environment variable:** `FNX_ADMIN_TOKEN`

**CLI:** `fnx --token the-token ...  (or set FNX_ADMIN_TOKEN in the shell)`

### Public HTTPS address

How the internet reaches your server: Meta, Google and TikTok send you back here after you sign in, and Instagram and TikTok fetch videos from it.

- **Needed:** Required for Facebook, Instagram, YouTube and TikTok posting. Not needed for making videos.
- **Cost:** Free with a Cloudflare quick tunnel; a fixed address needs a domain.
- **Where:** https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/

1. Set the admin token first (see above).
2. Install cloudflared (Termux: pkg install cloudflared; computers: see the Cloudflare page).
3. Run cloudflared tunnel --url http://127.0.0.1:8787 and copy the https://....trycloudflare.com address it prints.
4. A quick tunnel's address changes every time it starts. For one that stays, make a named tunnel on your own domain (for example videos.fortnix.app) in the Cloudflare dashboard.

**Where it goes:** Settings > Public address.

**Environment variable:** `FNX_PUBLIC_URL`

**CLI:** `fnx settings --public-url https://videos.example.com`

## Posting to social media

### Meta app (Facebook Pages and Instagram)

Your own Meta app, so the server can post to Pages you manage and the Instagram accounts linked to them.

- **Needed:** Only for posting to Facebook or Instagram.
- **Cost:** Free.
- **Where:** https://developers.facebook.com/apps

1. Set up the admin token and public address first.
2. At developers.facebook.com/apps press Create app. If it asks for a use case, choose Other, then pick Business as the app type and finish the form.
3. Add the product Facebook Login for Business. Under its settings, add the redirect address shown in Integrations (your address + /api/oauth/meta/callback) to Valid OAuth Redirect URIs.
4. Request the permissions pages_show_list, pages_read_engagement, pages_manage_posts, business_management, instagram_basic and instagram_content_publish.
5. Make each Instagram account a professional (Business or Creator) account and link it to a Facebook Page.
6. Open App settings > Basic and copy the App ID and App secret.

**Where it goes:** Integrations > Your platform apps > Meta, then press Connect Facebook and Instagram.

**CLI:** `fnx apps --meta-id ID --meta-secret SECRET`

> In development mode the app only works for people with a role on it. To post for other businesses, Meta's App Review must approve the permissions.

### Google OAuth client (YouTube)

Your own Google Cloud project, so the server can upload to your YouTube channel.

- **Needed:** Only for posting to YouTube.
- **Cost:** Free within YouTube's daily quota.
- **Where:** https://console.cloud.google.com/apis/library/youtube.googleapis.com

1. Set up the admin token and public address first.
2. At console.cloud.google.com create a project.
3. Open APIs & Services > Library, find YouTube Data API v3 and press Enable.
4. Open the OAuth consent screen (Google Auth Platform), choose External, fill in the app name and your email, and add yourself as a test user.
5. Open Credentials > Create credentials > OAuth client ID, type Web application. Under Authorised redirect URIs add the address from Integrations (your address + /api/oauth/google/callback).
6. Copy the Client ID and Client secret.

**Where it goes:** Integrations > Your platform apps > Google, then press Connect YouTube.

**CLI:** `fnx apps --google-id ID --google-secret SECRET`

> Uploads from a Google project that has not passed Google's audit are kept private by YouTube until it does.

### TikTok app (Content Posting API)

Your own TikTok developer app, so the server can post to your TikTok account.

- **Needed:** Only for posting to TikTok.
- **Cost:** Free.
- **Where:** https://developers.tiktok.com/apps

1. Set up the admin token and public address first.
2. Sign in at developers.tiktok.com, open Manage apps and press Connect an app.
3. Add the products Login Kit and Content Posting API, and turn on Direct Post.
4. Add the scopes user.info.basic and video.publish.
5. Add the redirect address from Integrations (your address + /api/oauth/tiktok/callback) to Login Kit's redirect URIs.
6. Verify your public address's domain or URL prefix in the app; TikTok only pulls videos from verified addresses.
7. Copy the Client key and Client secret from the app's page, then submit the app for review.

**Where it goes:** Integrations > Your platform apps > TikTok, then press Connect TikTok.

**CLI:** `fnx apps --tiktok-key KEY --tiktok-secret SECRET`

> Until TikTok audits your app, every post is private (SELF_ONLY).

## Automation

### Fortnix Wrap API key (for your scripts, n8n, Zapier, Make)

Lets your own tools call this server's automation API.

- **Needed:** Only when another tool calls the server.
- **Cost:** Free.

1. Open Integrations > API keys, give the key a name and press Create key.
2. Copy it: it is shown once.
3. Send it as the header Authorization: Bearer <key>.

**Where it goes:** In the other tool.

**CLI:** `fnx keys api-key  (prints these steps)`

### GitHub release webhook

Makes a release video waiting for your approval each time you publish a GitHub release.

- **Needed:** Optional.
- **Cost:** Free.

1. Open Integrations and copy the GitHub address for your product and the GitHub secret.
2. In your repository open Settings > Webhooks > Add webhook.
3. Paste the address into Payload URL, set Content type to application/json and paste the secret.
4. Choose Let me select individual events, tick only Releases, and save.

**Where it goes:** Your GitHub repository's webhook settings.
