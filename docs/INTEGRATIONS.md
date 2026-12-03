# Integrations: PowerPoint, Google Slides, Teams and Zoom

Plenum ships everything needed to use it from presentation tools and meeting apps, but it cannot publish to the vendors' stores for you. This guide covers what is built into the server, how to configure it, and the registration steps for each vendor.

| Integration | What it does | Lives in | Served at |
|---|---|---|---|
| **Embed links** | The big screen of one presentation, read-only and without app chrome, for iframes | `web/src/views/Embed.svelte`, `internal/server/embed.go` | `/embed#<token>`, `/embed/j/<code>` |
| **PowerPoint add-in** | A content add-in that shows the embed link on a slide and moves Plenum along with the slide show ("advance together") | `integrations/powerpoint/` | `/integrations/powerpoint/…` |
| **Google Slides add-on** | Apps Script editor add-on: inserts the join QR code and link, opens the presenter, "Present in Plenum" | `integrations/google-slides/` | `/integrations/google-slides/plenum-google-slides.zip` |
| **Present in Plenum** | `/present-from?url=<Google Slides or .pptx link>` imports a deck from an allow-listed host | `internal/integrations/fetch.go`, `web/src/views/PresentFrom.svelte` | `/present-from` |
| **Microsoft Teams meeting app** | Side panel with the participant view (joined automatically), meeting stage with the big screen | `integrations/teams/` | `/integrations/teams/plenum-teams.zip` |
| **Zoom App** | Participant view or big screen inside a Zoom meeting | `integrations/zoom/` | `/integrations/zoom/index.html` |

**Admin → Integrations** lists every integration with its status (enabled in the configuration, manifest valid), the download links of the packages with your server's address filled in, the domain to register and where to register it.

## Before you start

* `server.public_url` must be an **https** address reachable by your users (and, for the Google Slides QR image, by Google). Microsoft, Google and Zoom refuse plain http. Turn on `server.hsts` (Zoom checks for it).
* The manifests are generated from your configuration: the server's address, `branding.product_name` and stable ids derived from the address (override them with `integrations.powerpoint.addin_id` and `integrations.teams.app_id`). Changing `server.public_url` changes the derived ids, so register again after a move or pin the ids in the configuration.
* Packages can be built offline too: `make integrations CONFIG=/etc/plenum/plenum.yaml` (or `PUBLIC_URL=https://plenum.example.org`) validates every manifest and writes `bin/integrations/plenum-teams.zip`, `plenum-powerpoint.xml` and `plenum-google-slides.zip`.

## Embed links

A presenter opens **Embed link** in the presenter console. The dialog shows:

* the **embed link** `https://<host>/embed#<token>` — the big screen (results, word clouds, Q&A wall, join code), for PowerPoint, the Teams stage, Zoom, an intranet page or an LMS;
* the **participant view** `https://<host>/embed/j/<code>` — the phone view, for side panels;
* a ready-made `<iframe>` snippet.

Embed links are **display-only**: they cannot change slides or moderate anything. The server sends a redacted big-screen frame — no speaker notes, no next slide, no correct answers before they are revealed, no results the presenter has not shown, no hidden or pending Q&A questions. A link expires after `integrations.embed_ttl` (30 days by default) and **Revoke all embed links** invalidates every link of the presentation at once (also after a restart). Revoking embed links does not affect phone remote links and vice versa. A link stops working as soon as the person who created it is disabled or loses the right to present the presentation.

The token travels in the URL fragment, which browsers never send to the server, so it does not appear in access logs or `Referer` headers. No cookie is needed or set: the session cookie stays `SameSite=Strict` and is never sent from third-party frames.

### Who may frame Plenum

Every page sends `Content-Security-Policy: frame-ancestors 'none'` (`server.frame_ancestors`), except the embed routes (`/embed`, `/embed/…`) and the integration pages (`/integrations/…`), which allow `'self'` plus `integrations.frame_ancestors`. The default list contains the hosts the vendors document for add-ins and meeting apps:

| Vendor | Default hosts |
|---|---|
| Office on the web (PowerPoint add-ins) | `https://*.officeapps.live.com`, `https://*.office.com`, `https://*.office365.com`, `https://*.sharepoint.com`, `https://*.microsoft365.com`, `https://*.cloud.microsoft` |
| Microsoft Teams | `https://teams.microsoft.com`, `https://*.teams.microsoft.com`, `https://teams.live.com`, `https://*.skype.com` |
| Google Slides / Apps Script sidebars | `https://docs.google.com`, `https://*.googleusercontent.com` |
| Zoom web client | `https://*.zoom.us`, `https://*.zoom.com` |

Add your intranet or LMS (`https://intranet.example.org`) or remove vendors you do not use. Desktop PowerPoint, Teams and Zoom run add-ins in embedded browsers whose pages are top-level or framed by Plenum's own pages, so they need no extra entries.

## PowerPoint add-in

A **content add-in** (`integrations/powerpoint/manifest.xml`, add-in-only XML manifest, `xsi:type="ContentApp"`, permission `ReadDocument`). The add-in page loads Office.js from Microsoft's CDN, which Microsoft requires; the CSP of `/integrations/powerpoint/` allows only that origin (`https://appsforoffice.microsoft.com`) in addition to `'self'`. Microsoft updates Office.js in place, so it cannot be pinned with Subresource Integrity.

The unified JSON manifest (Microsoft 365 app manifest) is not provided: content add-ins for PowerPoint are not supported by it at the time of writing. When they are, the Teams manifest generator is the place to add it.

**Using it.** Insert the add-in on a slide (Home → Add-ins → Plenum). In its settings paste:

1. the **embed link** (required) — saved in the document, so the deck shows the poll wherever it is opened;
2. optionally your **remote link** (presenter console → Phone remote → Copy) — kept in this computer's local storage only, never in the file, because it can control the presentation;
3. the **mapping** "PowerPoint slide number → Plenum slide" (the list of Plenum slides comes from the remote link).

During the slide show the add-in listens for slide changes (`DocumentSelectionChanged` with the slide range) and, when the PowerPoint slide is in the mapping, sends `goto` to `POST /api/v1/remote/control` with the remote link. The call is same-origin (the add-in page is served by Plenum), carries no cookie and is subject to the remote link's checks: expiry, revocation, the presenter's rights and the allow-listed remote actions.

**Registering.**

* *Try it yourself (sideloading):* download the manifest from Admin → Integrations. In PowerPoint on the web: Home → Add-ins → More add-ins → My add-ins → Upload my add-in. On Windows: put the manifest on a network share and add the share as a trusted add-in catalog (File → Options → Trust Center → Trusted Add-in Catalogs). On macOS: copy it to `~/Library/Containers/com.microsoft.Powerpoint/Data/Documents/wef`.
* *For the organisation:* Microsoft 365 admin center (`admin.microsoft.com`) → Settings → Integrated apps → Upload custom apps → "Office Add-in" → upload `manifest.xml`, choose who gets it. It appears under Home → Add-ins → Admin managed within a few hours.
* *AppSource* (public store) needs a Partner Center account, a privacy policy and terms on your domain, and Microsoft's validation; set `branding.privacy_url`/`support_url` first.

## Google Slides add-on and "Present in Plenum"

**The add-on** (`integrations/google-slides/`): `appsscript.json` (V8, scopes `presentations.currentonly` and `script.container.ui` only), `Code.gs` (with `PLENUM_URL` filled in when downloaded) and `Sidebar.html`. From the sidebar a presenter can:

* save the join code and the presenter console address in the document properties;
* **Insert join QR code**: a linked QR image (`/api/v1/qr/<code>.png`, fetched by Google) and the join link on the current slide;
* **Open presenter**: the Plenum presenter console in a new tab;
* **Present in Plenum**: opens `/present-from?url=<this deck>`.

**Registering.**

1. Download `plenum-google-slides.zip` from Admin → Integrations and unzip it.
2. Open a Google Slides deck → Extensions → Apps Script. Replace the project's files with `Code.gs` and `Sidebar.html`; in Project Settings tick "Show appsscript.json in editor" and replace it too. (With [clasp](https://github.com/google/clasp): `clasp create --type slides`, copy the files, `clasp push`.)
3. Test: Deploy → Test deployments → Editor add-on, choose a deck.
4. For your Google Workspace domain: create a Google Cloud project, link it in Project Settings, configure the OAuth consent screen (internal), deploy a versioned deployment and publish it in the Google Workspace Marketplace SDK with visibility "private" (your domain). An admin can then install it for everyone from the Admin console → Apps → Google Workspace Marketplace apps.

**Present in Plenum** (`/present-from?url=…`). A signed-in presenter confirms, then Plenum downloads the deck and creates a presentation from its slides (the same conversion as the PowerPoint import, with suggested polls and pictures), and opens the presenter console or the editor. Google Slides links (`https://docs.google.com/presentation/d/<id>/…`) are converted to their PowerPoint export; other links must point at a `.pptx` file. The deck must be shared with "anyone with the link" (Plenum does not sign in to Google).

The download is SSRF-safe:

* only `https`, port 443, no user info, no IP literals;
* the host and every redirect target must match `integrations.present_from.allowed_hosts` (default `docs.google.com` and `*.googleusercontent.com`, the hosts of Google's export redirect); `*.example.org` matches sub-domains only;
* every address the host resolves to must be public unicast — loopback, RFC 1918, link-local (cloud metadata), CGNAT, ULA, multicast, documentation and other reserved ranges are refused — and the connection is made to the checked address, so DNS rebinding cannot redirect it;
* at most 5 redirects, `integrations.present_from.timeout` (30 s) for the whole download, `integrations.present_from.max_bytes` (50 MiB, never more than the PowerPoint import limit), environment proxies are ignored;
* the answer must be a PowerPoint file; nothing the remote server sent is echoed back; every attempt is audited as `present_from.fetch` with the host and the outcome; at most 6 imports per minute per user.

To allow decks from SharePoint or a file server, add their hosts, for example `contoso.sharepoint.com` (the link must be a direct download link).

## Microsoft Teams meeting app

The package (`plenum-teams.zip`) contains `manifest.json` (schema v1.19) with one configurable tab for the contexts `meetingSidePanel`, `meetingStage`, `meetingChatTab` and `meetingDetailsTab`, the resource-specific permission `MeetingStage.Write.Chat` (for "Share to stage"), `validDomains` = your host, and the icons `color.png` (192×192, from `assets/icon-192.png`) and `outline.png` (32×32, white on transparent).

* **Configuration page** (`/integrations/teams/config.html`): the organiser pastes the presentation's embed link; Teams saves `/integrations/teams/tab.html?embed=<token>` as the tab's content URL.
* **Side panel**: the participant view, joined with the presentation's code, so attendees answer without leaving the meeting. When the organiser may share to the stage, a **Share to stage** button appears.
* **Meeting stage** (and chat/details tabs): the big screen.

The Teams JavaScript library is loaded only on these pages, from Microsoft's CDN, pinned to one version with Subresource Integrity (`integrity="sha384-…"`); the CSP of `/integrations/teams/` allows exactly that file. The main app makes no third-party requests.

**Registering.**

1. Download `plenum-teams.zip` from Admin → Integrations (or `make integrations`).
2. Optional: validate it in the Teams Developer Portal (`dev.teams.microsoft.com`) → Apps → Import app.
3. Teams admin center (`admin.teams.microsoft.com`) → Teams apps → Manage apps → Upload new app → upload the zip. Check that custom apps are allowed (Permission policies, Setup policies) for the users who will add it.
4. For "Share to stage" with resource-specific consent, Teams may ask for a Microsoft Entra app registration: create one (no secrets needed), put its client id in `integrations.teams.entra_app_id` and download the package again (it adds `webApplicationInfo`).
5. In a meeting: Apps (+) → Plenum → paste the embed link → Save. The app appears in the meeting's side panel; share it to the stage from there.

## Zoom App

`/integrations/zoom/index.html` with the Zoom Apps SDK 0.16.43 self-hosted (`integrations/zoom/vendor/`, MIT licence in the file header; Zoom offers no versioned CDN URL to pin with SRI). Inside a meeting it shows the participant view; the host can switch to the big screen (to share it). The embed link is pasted once and kept in local storage on that computer.

Zoom requires the OWASP secure headers on every page of a Zoom App. Plenum sends them on all pages; on `/integrations/zoom/` HSTS is always sent:

| Header | Value |
|---|---|
| `Strict-Transport-Security` | `max-age=31536000; includeSubDomains` (other pages: when `server.hsts` is on) |
| `X-Content-Type-Options` | `nosniff` |
| `Content-Security-Policy` | `default-src 'self'; script-src 'self'; …; frame-ancestors 'self' <integrations.frame_ancestors>` |
| `Referrer-Policy` | `strict-origin-when-cross-origin` |

**Registering** (Zoom App Marketplace, `marketplace.zoom.us` → Develop → Build App → General App, "Zoom App" surface):

1. *Basic information*: app name, OAuth redirect URL `https://<host>/integrations/zoom/index.html` (Plenum does not use Zoom OAuth, but the field is required), and add your host to the OAuth allow list.
2. *Surface*: select **Meetings**; Home URL `https://<host>/integrations/zoom/index.html`; Domain allow list: your host.
3. *Zoom App SDK*: add the APIs `getRunningContext` and `getUserContext`.
4. *Scopes*: none beyond what the SDK APIs above add automatically.
5. Local test: "Add app now" installs it for your account. For the organisation: publish it as a private (unlisted) app in your Zoom account, or submit it for Marketplace review.

## Security summary

* Embed links: HMAC-signed (purpose `embed`, distinct from remote and participant tokens), expiring, revocable per presentation, re-checked on every request against the user and `auth.Allowed`; read-only redacted frames.
* Advance together: through the existing remote link (expiry, revocation, allow-listed actions, same-origin check for `POST`).
* CSP: `frame-ancestors 'none'` on every non-embed route; third-party script origins only on the vendor's own pages; Google Slides sources and packages are served as sandboxed downloads.
* Present in Plenum: authenticated and CSRF-protected (`POST /api/v1/present-from` needs `presentation.create`), SSRF-safe downloader, rate-limited, audited.

See [SECURITY.md](SECURITY.md) and [THREATMODEL.md](THREATMODEL.md) for the threat analysis and [API.md](API.md#integrations) for the endpoints.
