// Package guide holds the step-by-step guide to every key and account the app can use: where to
// get it, what it costs, where to paste it, and the CLI command that sets it. The web app shows
// it (GET /api/guide/keys), `fnx keys` prints it, and docs/keys.md is made from it.
package guide

import (
	"fmt"
	"strings"
)

type Key struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	What    string   `json:"what"`            // what it does in this app
	Need    string   `json:"need"`            // required, optional, or what needs it
	Cost    string   `json:"cost"`            // what it costs
	Where   string   `json:"where,omitempty"` // where to get it
	Steps   []string `json:"steps"`           // how, one step a line
	Paste   string   `json:"paste"`           // where it goes in the app
	Env     string   `json:"env,omitempty"`   // environment variable, if any
	CLI     string   `json:"cli,omitempty"`   // fnx command that sets or uses it
	Notes   []string `json:"notes,omitempty"` // limits and catches
	Section string   `json:"section"`         // group heading
}

// Keys is the guide, in the order a new user usually needs them.
var Keys = []Key{
	{
		ID: "none", Section: "Start here", Title: "Nothing at all (offline engine)",
		What: "Plans videos from your pictures, clips, logo and text with the built-in engine. No AI, no account.",
		Need: "Nothing to set up.", Cost: "Free.",
		Steps: []string{
			"Open the app, give your product a name and drop in screenshots, a logo or some text.",
			"Leave Video type on Let the app choose and press Make my video.",
		},
		Paste: "Settings > Who plans your videos > Offline planner (the default when no key is set).",
		CLI:   "fnx settings --backend offline",
	},
	{
		ID: "anthropic", Section: "Who plans your videos", Title: "Anthropic API key (Claude)",
		What:  "Lets Claude write the script and check each video's frames for problems.",
		Need:  "Optional. Without it the offline engine plans the videos.",
		Cost:  "Pay as you go on your own Anthropic account; add credit under Billing in the Claude Console first.",
		Where: "https://platform.claude.com/keys/api-keys",
		Steps: []string{
			"Sign in or sign up at platform.claude.com (the Claude Console).",
			"Open Billing and add credit; the key does nothing without it.",
			"Open API keys (platform.claude.com/keys/api-keys) and press Create key. If it offers other ways to connect, choose Somewhere else.",
			"Give it a name such as Fortnix Wrap, keep Linked account as yourself, and create it.",
			"Copy the key straight away: the Console shows it only once. It starts with sk-ant-api.",
		},
		Paste: "Settings > Who plans your videos > Claude with an Anthropic API key, then paste it into Anthropic API key.",
		Env:   "ANTHROPIC_API_KEY",
		CLI:   "fnx settings --backend anthropic --api-key sk-ant-api...",
		Notes: []string{
			"A Claude Pro or Max sign-in is not an API key and cannot be used here; Anthropic does not allow other apps to use it.",
			"Keep the key private. If it leaks, delete it on the same page and make a new one.",
		},
	},
	{
		ID: "claude-code", Section: "Who plans your videos", Title: "Claude Code on this machine",
		What: "Uses the claude command that is already signed in on the machine running the server. No key is stored in the app.",
		Need: "Optional, instead of an API key.", Cost: "Whatever your Claude Code sign-in uses.",
		Where: "https://code.claude.com/docs/en/setup",
		Steps: []string{
			"Install Claude Code on the machine that runs the server (see the setup page).",
			"Run claude once in a terminal and sign in.",
			"Check it works: claude -p \"say hi\" should answer.",
		},
		Paste: "Settings > Who plans your videos > Claude Code on this machine. If claude is not on the PATH, give its full path in Claude Code command.",
		CLI:   "fnx settings --backend claude-cli",
	},
	{
		ID: "kokoro", Section: "Voice-over", Title: "Kokoro voice (free, on your device)",
		What:  "Reads each scene's voice-over line aloud with the open Kokoro-82M model, on this machine. Captions follow the words.",
		Need:  "Optional. Used for voice-overs when no ElevenLabs key is set, or when you pick it.",
		Cost:  "Free. About 90 MB to download once, then it works offline.",
		Where: "https://huggingface.co/onnx-community/Kokoro-82M-v1.0-ONNX",
		Steps: []string{
			"On a computer: run make voice in the project folder (it runs npm ci in voice/).",
			"In Termux: run bash termux/setup.sh --voice (it installs Kokoro inside the Debian that renders).",
			"Make your first voice-over: the model downloads then, so be online that once.",
			"Pick a voice in Settings > Voice-over. Heart (af_heart) is the default; names starting a are American, b British.",
		},
		Paste: "Settings > Voice-over > Kokoro. Nothing to paste.",
		CLI:   "fnx settings --voice-engine kokoro --kokoro-voice af_heart   (try one: fnx speak --text \"Hello\" --out hello.wav)",
		Notes: []string{"Kokoro speaks English. It gives no word timings, so captions are timed by word length."},
	},
	{
		ID: "elevenlabs", Section: "Voice-over", Title: "ElevenLabs API key and voice ID",
		What:  "Studio-quality narration with exact word timings for captions, in many languages.",
		Need:  "Optional. Kokoro is the free alternative.",
		Cost:  "ElevenLabs has a free tier with a monthly character allowance; paid plans add more.",
		Where: "https://elevenlabs.io/app/developers/api-keys",
		Steps: []string{
			"Sign in at elevenlabs.io.",
			"Open MCP and API in the sidebar, then the API Keys tab (elevenlabs.io/app/developers/api-keys), and create a key.",
			"Name it Fortnix Wrap. If you restrict its scope, allow Text to Speech. Leave Expire After on Never, create it and copy the key.",
			"For a voice ID: open Voices > My Voices, press the three dots on a voice and choose Copy voice ID. Leave it empty to use the default voice.",
		},
		Paste: "Settings > Voice-over > ElevenLabs: paste the key, and the voice ID if you have one.",
		Env:   "ELEVENLABS_API_KEY",
		CLI:   "fnx settings --voice-engine elevenlabs --elevenlabs-key KEY --voice-id VOICE_ID",
	},
	{
		ID: "admin-token", Section: "Running it on the internet", Title: "Admin token (FNX_ADMIN_TOKEN)",
		What: "A password for your server. Needed before the server can have a public address.",
		Need: "Required for posting to Instagram or TikTok and for any address the internet can reach.",
		Cost: "Free.",
		Steps: []string{
			"Make a long random token: openssl rand -hex 32 (in Termux: pkg install openssl-tool first).",
			"Put it in .env in the project folder as FNX_ADMIN_TOKEN=the-token.",
			"Restart the server. The web app asks for the token once.",
		},
		Paste: ".env, then the web app's token screen.", Env: "FNX_ADMIN_TOKEN",
		CLI: "fnx --token the-token ...  (or set FNX_ADMIN_TOKEN in the shell)",
	},
	{
		ID: "public-address", Section: "Running it on the internet", Title: "Public HTTPS address",
		What:  "How the internet reaches your server: Meta, Google and TikTok send you back here after you sign in, and Instagram and TikTok fetch videos from it.",
		Need:  "Required for Facebook, Instagram, YouTube and TikTok posting. Not needed for making videos.",
		Cost:  "Free with a Cloudflare quick tunnel; a fixed address needs a domain.",
		Where: "https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/do-more-with-tunnels/trycloudflare/",
		Steps: []string{
			"Set the admin token first (see above).",
			"Install cloudflared (Termux: pkg install cloudflared; computers: see the Cloudflare page).",
			"Run cloudflared tunnel --url http://127.0.0.1:8787 and copy the https://....trycloudflare.com address it prints.",
			"A quick tunnel's address changes every time it starts. For one that stays, make a named tunnel on your own domain (for example videos.fortnix.app) in the Cloudflare dashboard.",
		},
		Paste: "Settings > Public address.", Env: "FNX_PUBLIC_URL",
		CLI: "fnx settings --public-url https://videos.example.com",
	},
	{
		ID: "meta", Section: "Posting to social media", Title: "Meta app (Facebook Pages and Instagram)",
		What: "Your own Meta app, so the server can post to Pages you manage and the Instagram accounts linked to them.",
		Need: "Only for posting to Facebook or Instagram.", Cost: "Free.",
		Where: "https://developers.facebook.com/apps",
		Steps: []string{
			"Set up the admin token and public address first.",
			"At developers.facebook.com/apps press Create app. If it asks for a use case, choose Other, then pick Business as the app type and finish the form.",
			"Add the product Facebook Login for Business. Under its settings, add the redirect address shown in Integrations (your address + /api/oauth/meta/callback) to Valid OAuth Redirect URIs.",
			"Request the permissions pages_show_list, pages_read_engagement, pages_manage_posts, business_management, instagram_basic and instagram_content_publish.",
			"Make each Instagram account a professional (Business or Creator) account and link it to a Facebook Page.",
			"Open App settings > Basic and copy the App ID and App secret.",
		},
		Paste: "Integrations > Your platform apps > Meta, then press Connect Facebook and Instagram.",
		CLI:   "fnx apps --meta-id ID --meta-secret SECRET",
		Notes: []string{"In development mode the app only works for people with a role on it. To post for other businesses, Meta's App Review must approve the permissions."},
	},
	{
		ID: "google", Section: "Posting to social media", Title: "Google OAuth client (YouTube)",
		What: "Your own Google Cloud project, so the server can upload to your YouTube channel.",
		Need: "Only for posting to YouTube.", Cost: "Free within YouTube's daily quota.",
		Where: "https://console.cloud.google.com/apis/library/youtube.googleapis.com",
		Steps: []string{
			"Set up the admin token and public address first.",
			"At console.cloud.google.com create a project.",
			"Open APIs & Services > Library, find YouTube Data API v3 and press Enable.",
			"Open the OAuth consent screen (Google Auth Platform), choose External, fill in the app name and your email, and add yourself as a test user.",
			"Open Credentials > Create credentials > OAuth client ID, type Web application. Under Authorised redirect URIs add the address from Integrations (your address + /api/oauth/google/callback).",
			"Copy the Client ID and Client secret.",
		},
		Paste: "Integrations > Your platform apps > Google, then press Connect YouTube.",
		CLI:   "fnx apps --google-id ID --google-secret SECRET",
		Notes: []string{"Uploads from a Google project that has not passed Google's audit are kept private by YouTube until it does."},
	},
	{
		ID: "tiktok", Section: "Posting to social media", Title: "TikTok app (Content Posting API)",
		What: "Your own TikTok developer app, so the server can post to your TikTok account.",
		Need: "Only for posting to TikTok.", Cost: "Free.",
		Where: "https://developers.tiktok.com/apps",
		Steps: []string{
			"Set up the admin token and public address first.",
			"Sign in at developers.tiktok.com, open Manage apps and press Connect an app.",
			"Add the products Login Kit and Content Posting API, and turn on Direct Post.",
			"Add the scopes user.info.basic and video.publish.",
			"Add the redirect address from Integrations (your address + /api/oauth/tiktok/callback) to Login Kit's redirect URIs.",
			"Verify your public address's domain or URL prefix in the app; TikTok only pulls videos from verified addresses.",
			"Copy the Client key and Client secret from the app's page, then submit the app for review.",
		},
		Paste: "Integrations > Your platform apps > TikTok, then press Connect TikTok.",
		CLI:   "fnx apps --tiktok-key KEY --tiktok-secret SECRET",
		Notes: []string{"Until TikTok audits your app, every post is private (SELF_ONLY)."},
	},
	{
		ID: "api-key", Section: "Automation", Title: "Fortnix Wrap API key (for your scripts, n8n, Zapier, Make)",
		What: "Lets your own tools call this server's automation API.",
		Need: "Only when another tool calls the server.", Cost: "Free.",
		Steps: []string{
			"Open Integrations > API keys, give the key a name and press Create key.",
			"Copy it: it is shown once.",
			"Send it as the header Authorization: Bearer <key>.",
		},
		Paste: "In the other tool.", CLI: "fnx keys api-key  (prints these steps)",
	},
	{
		ID: "github", Section: "Automation", Title: "GitHub release webhook",
		What: "Makes a release video waiting for your approval each time you publish a GitHub release.",
		Need: "Optional.", Cost: "Free.",
		Steps: []string{
			"Open Integrations and copy the GitHub address for your product and the GitHub secret.",
			"In your repository open Settings > Webhooks > Add webhook.",
			"Paste the address into Payload URL, set Content type to application/json and paste the secret.",
			"Choose Let me select individual events, tick only Releases, and save.",
		},
		Paste: "Your GitHub repository's webhook settings.",
	},
}

// Find returns the entry with this id.
func Find(id string) (Key, bool) {
	for _, k := range Keys {
		if k.ID == id {
			return k, true
		}
	}
	return Key{}, false
}

// Markdown renders the guide for docs/keys.md.
func Markdown() string {
	var b strings.Builder
	b.WriteString("# Keys and accounts: where to get each one\n\n")
	b.WriteString("Made from `server/internal/guide/keys.go`; the app shows the same guide under Settings > How to get each key,\nand `fnx keys` prints it. Nothing here is needed to make videos: the offline engine works with no key.\n")
	section := ""
	for _, k := range Keys {
		if k.Section != section {
			section = k.Section
			fmt.Fprintf(&b, "\n## %s\n", section)
		}
		fmt.Fprintf(&b, "\n### %s\n\n%s\n\n", k.Title, k.What)
		fmt.Fprintf(&b, "- **Needed:** %s\n- **Cost:** %s\n", k.Need, k.Cost)
		if k.Where != "" {
			fmt.Fprintf(&b, "- **Where:** %s\n", k.Where)
		}
		b.WriteString("\n")
		for i, s := range k.Steps {
			fmt.Fprintf(&b, "%d. %s\n", i+1, s)
		}
		fmt.Fprintf(&b, "\n**Where it goes:** %s\n", k.Paste)
		if k.Env != "" {
			fmt.Fprintf(&b, "\n**Environment variable:** `%s`\n", k.Env)
		}
		if k.CLI != "" {
			fmt.Fprintf(&b, "\n**CLI:** `%s`\n", k.CLI)
		}
		for _, n := range k.Notes {
			fmt.Fprintf(&b, "\n> %s\n", n)
		}
	}
	return b.String()
}
