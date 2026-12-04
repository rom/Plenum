# Integrations: PowerPoint, Google Slides, Teams, Zoom and learning platforms (LTI)

Plenum ships everything needed to use it from presentation tools and meeting apps, but it cannot publish to the vendors' stores for you. This guide covers what is built into the server, how to configure it, and the registration steps for each vendor.

| Integration | What it does | Lives in | Served at |
|---|---|---|---|
| **Embed links** | The big screen of one presentation, read-only and without app chrome, for iframes | `web/src/views/Embed.svelte`, `internal/server/embed.go` | `/embed#<token>`, `/embed/j/<code>` |
| **PowerPoint add-in** | A content add-in that shows the embed link on a slide and moves Plenum along with the slide show ("advance together") | `integrations/powerpoint/` | `/integrations/powerpoint/…` |
| **Google Slides add-on** | Apps Script editor add-on: inserts the join QR code and link, opens the presenter, "Present in Plenum" | `integrations/google-slides/` | `/integrations/google-slides/plenum-google-slides.zip` |
| **Present in Plenum** | `/present-from?url=<Google Slides or .pptx link>` imports a deck from an allow-listed host | `internal/integrations/fetch.go`, `web/src/views/PresentFrom.svelte` | `/present-from` |
| **Signed-in Google import** | Imports a Google Slides deck the presenter can open, without public link sharing (OAuth 2.0 with PKCE, Drive export) | `internal/integrations/google.go`, `internal/server/googleimport.go`, `web/src/views/GoogleImport.svelte` | `/import/google` |
| **Microsoft Teams meeting app** | Side panel with the participant view (joined automatically), meeting stage with the big screen | `integrations/teams/` | `/integrations/teams/plenum-teams.zip` |
| **Zoom App** | Participant view or big screen inside a Zoom meeting | `integrations/zoom/` | `/integrations/zoom/index.html` |
| **LMS (LTI 1.3)** | Moodle, Canvas and other LTI 1.3 platforms: course activities, deep linking, grade passback (AGS), course roster (NRPS) | `internal/lti/`, `internal/server/lti*.go`, `web/src/views/LtiLaunch.svelte` | `/lti/login`, `/lti/launch`, `/lti/jwks`, `/embed/lti` |

**Admin → Integrations** starts with the **set-up checks** (see [Troubleshooting](#troubleshooting)) and lists every integration with its status (enabled in the configuration, manifest valid), the download links of the packages with your server's address filled in, the domain to register and where to register it.

Presenters find everything they need in **Use in…** (presenter console and editor): one tab each for PowerPoint, Google Slides, Teams and Zoom, with numbered steps, copy buttons for the embed, participant, presenter and join links, the join QR code, the package downloads for the administrator and a status line (link valid until…, expiring soon, revoked, integration turned off). It creates the embed link the same way as **Embed link** does.

What is **not** done: Plenum is not listed in Microsoft AppSource, the Google Workspace Marketplace (public listing) or the Zoom App Marketplace, and no vendor certification (Microsoft 365 App Compliance, Google OAuth verification of restricted scopes for external users, Zoom app review) has been obtained. Each organisation registers the packages for its own tenant, as described below.

## Quick start

Do [Before you start](#before-you-start) once, open **Admin → Integrations** and fix every failing set-up check. Then, per vendor:

**PowerPoint**

1. Admin: download `manifest.xml` and upload it in the Microsoft 365 admin center → Settings → Integrated apps → Upload custom apps.
2. Presenter: **Use in… → PowerPoint**, copy the embed link.
3. In PowerPoint: Home → Add-ins → Plenum on the slide, paste the link, **Save**. Start the presentation in Plenum, then the slide show.

**Google Slides**

1. Admin: download `plenum-google-slides.zip`, create the Apps Script project and deploy it for your domain ([details](#google-slides-add-on-and-present-in-plenum)). Optional: set up the [signed-in Google import](#signed-in-google-import).
2. Presenter: **Use in… → Google Slides**; in the deck, Extensions → Plenum → Open Plenum, type the join code, **Save**, **Insert join QR code**.
3. To run the deck itself in Plenum: Dashboard → Import file → Google Slides.

**Microsoft Teams**

1. Admin: download `plenum-teams.zip` and upload it in the Teams admin center → Teams apps → Manage apps.
2. Presenter: **Use in… → Teams**, copy the embed link.
3. In the meeting: Apps (+) → Plenum → paste the link → **Save**; **Share to stage** from the side panel.

**Zoom**

1. Admin: create a Zoom App with the home URL shown in **Use in… → Zoom** ([details](#zoom-app)).
2. Presenter: **Use in… → Zoom**, copy the embed link.
3. In the meeting: Apps → Plenum → paste the link once; switch to the big screen and share it.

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

**What the add-in shows.** Before it shows the big screen, the add-in checks the embed link with Plenum and shows a message instead of an empty frame when:

* the link has **expired or was revoked** (HTTP 401) — create a new one in **Use in…** and paste it in Settings;
* **embedding is turned off** on the server (HTTP 404, `integrations.embed.enabled: false`);
* **Plenum cannot be reached** (no answer, or a proxy error) — with a **Try again** button;
* the presentation is **not running** — a notice next to the Settings button (not during the slide show); the big screen follows as soon as the presenter starts.

When an administrator turns the add-in off (`integrations.powerpoint.enabled: false`), its pages answer with a short localised "turned off" page instead of the add-in. The same applies to the Teams and Zoom pages. The texts are in English, Swedish, Norwegian, Danish and Finnish, chosen from the Office, Teams or browser language, and every control is a native button or form field.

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

The sidebar asks Plenum's public status probe (`GET /api/v1/integrations/status?code=<join code>`, no credentials) whether the server can be reached, whether the add-on is turned on and whether the presentation with the saved join code is running, and shows one of: running, not running, unknown join code, Plenum unreachable (with **Check again**), add-on turned off by the administrator (the buttons are then disabled), or Present in Plenum turned off. The request is made by the sidebar in the browser, so the add-on needs no `script.external_request` scope. Its texts follow the Google account's language (English, Swedish, Norwegian, Danish or Finnish).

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

## Signed-in Google import

"Present in Plenum" needs a deck shared with anyone who has the link. With the signed-in import, presenters import any deck they can open in Google, including decks shared only inside the organisation. It is off until you configure an OAuth client; without it, **Dashboard → Import file → Google Slides** falls back to "Present in Plenum".

**Set up.**

1. In the Google Cloud console, pick the project of your Workspace (or create one) and enable the **Google Drive API**.
2. OAuth consent screen: user type **Internal** (only your Workspace's users can sign in, and Google does not require verification); add the scope `https://www.googleapis.com/auth/drive.readonly` (or `drive.file`, see below).
3. Credentials → Create credentials → OAuth client ID → **Web application**. Authorised redirect URI: `https://<host>/import/google` (shown in the `google_oauth` set-up check).
4. Configure Plenum and restart:

   ```yaml
   integrations:
     google:
       client_id: 123456789012-abc.apps.googleusercontent.com
       client_secret_file: /run/secrets/google_client_secret   # or client_secret: ${GOOGLE_CLIENT_SECRET}
       scope: drive.readonly        # or drive.file
   ```

5. Admin → Integrations → set-up checks → **Test** next to "Signed-in Google import is set up": Plenum sends Google a code that cannot work and reports whether Google rejected the client (`invalid_client`) or only the code (the client is fine).

**Which scope.** Google's Slides API cannot export a whole deck, and the only export that keeps text, notes and pictures is the Drive export to `.pptx`, so the import needs a Drive scope:

| Scope | What presenters can import | Google's rules |
|---|---|---|
| `drive.readonly` (default) | Any deck they can open, by pasting its link | A *restricted* scope: fine for an **Internal** app; an external app needs Google's verification and a security assessment |
| `drive.file` | Only decks opened with Plenum from Google Drive's **Open with** menu (needs a Drive UI integration in the Cloud project, with the open URL `https://<host>/import/google`) | Not restricted; no verification needed |

The Google Picker would allow `drive.file` with pasted links, but it needs Google's JavaScript on Plenum's pages, which the content security policy keeps out; it is not used.

**How it works.**

1. The presenter chooses **Import file → Google Slides**, pastes the link and chooses **Continue with Google**. Plenum checks the link (Google Slides or Drive file links, or a bare file id), stores a random **state** (hashed, bound to the user and the login session, single-use, 10 minutes, at most 20 pending per user) and redirects to Google's consent page with a PKCE S256 challenge and `access_type=online` (no refresh token).
2. Google returns to `/import/google?code=…&state=…`. The page removes the code from the address bar and posts code and state to `POST /api/v1/integrations/google/finish` with the session's CSRF token. A state from another login session, an expired or reused state, or a forged callback is refused (`state_invalid`); the session cookie never has to be sent cross-site.
3. Plenum redeems the code with the PKCE verifier, reads the file's metadata (it must be a Google Slides presentation), exports it as `.pptx` (at most `integrations.present_from.max_bytes`) and imports it like a PowerPoint file. The token is used only in memory for this one import and revoked straight after, whatever the outcome.

All requests to Google go through the same SSRF-safe downloader as "Present in Plenum", limited to `accounts.google.com`, `oauth2.googleapis.com`, `www.googleapis.com` and `*.googleusercontent.com`; the access token is not sent along when Google redirects the download to another host. Starts are rate-limited like "Present in Plenum" (6 per minute per user) and audited as `google_import.start`, `google_import.finish` (refusals) and `google_import.fetch` (with the outcome).

When the presenter is not signed in to Plenum, a Drive **Open with** goes through the login page (password, MFA or single sign-on) and then continues with the import: the login page keeps the address with its Google parameters as the return address (see [SECURITY.md](SECURITY.md#return-address-after-sign-in)).

**Limits.** Decks over `integrations.present_from.max_bytes` fail with `too_large`; decks that Google refuses to export (Google has its own export size limit) fail with `fetch_failed` or `google_no_access`.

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

## LMS (LTI 1.3)

Plenum is an **LTI 1.3 tool** with the LTI Advantage services. A teacher adds a Plenum activity to a course in Moodle, Canvas, Brightspace, Blackboard or any other LTI 1.3 platform; learners open it from the course page and join the presentation inside the course, without a code and without a Plenum account; their quiz scores go to the course gradebook.

> **Certification.** Plenum implements the 1EdTech (IMS Global) LTI 1.3 Core, Deep Linking 2.0, Assignment and Grade Services 2.0, Names and Role Provisioning Services 2.0 and Dynamic Registration 1.0 specifications and is tested against a simulated platform in its test suite. It has **not** been through 1EdTech conformance certification and is not listed as certified. Platforms that only accept certified tools need an exception from their administrator.

| Message or service | What Plenum does |
|---|---|
| Resource link launch | Teachers (Instructor, Teaching Assistant, Content Developer and Administrator roles of the course) get the presenter; learners join the presentation linked to the activity |
| Deep linking 2.0 | The teacher picks one of their presentations; Plenum returns a signed `ltiResourceLink` with a line item (gradebook column) |
| Assignment and Grade Services 2.0 | Finds or creates the line item and posts a score per learner at the end of the session or on **Send grades to LMS** |
| Names and Role Provisioning 2.0 | Course roster in the results (opt-in per platform) |
| Dynamic Registration 1.0 | One-time registration link for Moodle 4.x and other platforms that support it |

### Set up

1. Turn the integration on in the configuration: `lti.enabled: true` (see [CONFIG.md](CONFIG.md#lti)). `server.public_url` must be https.
2. In Plenum, open **Admin → LMS (LTI)**. It shows the values to paste into the platform:

   | Value | URL |
   |---|---|
   | Login initiation URL (OIDC login) | `https://<host>/lti/login` |
   | Launch / redirect URL (target link URI) | `https://<host>/lti/launch` |
   | Deep linking URL (content selection) | `https://<host>/lti/launch` |
   | Public keyset URL (JWKS) | `https://<host>/lti/jwks` (also `https://<host>/.well-known/jwks.json`) |
   | Domain | `<host>` |

   plus a **JSON configuration** (the IMS dynamic registration client metadata) and a **Canvas developer key** JSON.
3. Register the tool in the platform (below), then **Register a platform** in Plenum with the values the platform shows: issuer (platform ID), client ID, deployment ID(s), authorization URL, platform keyset URL and access token URL. The form can prefill the endpoints of Moodle, Canvas, Brightspace and Blackboard. Choose the **unit** new teacher accounts belong to and what the course's teachers may do with a presentation linked to their course (**edit and present**, **view**, or **owner only**).
4. Leave **Store names and e-mail addresses** and **Link teachers to existing accounts by e-mail** off unless you need them (see *Accounts and privacy*).

The same API is available for automation: [API.md](API.md#lms-lti-13).

#### Moodle (4.x)

*With dynamic registration* (recommended): in Plenum, **Admin → LMS (LTI) → Create registration link**. In Moodle, **Site administration → Plugins → Activity modules → External tool → Manage tools**, paste the link into **Tool URL** and choose **Add LTI Advantage**. Moodle registers Plenum, Plenum stores the platform, and the tool shows as *pending* in Moodle until you activate it. If Moodle did not send a deployment id, the platform is stored disabled with the deployment `pending`: copy the **Deployment ID** from Moodle's tool details into the platform in Plenum and enable it.

*Manually*: **Manage tools → configure a tool manually**:

* **Tool URL**: the launch URL; **LTI version**: LTI 1.3; **Public key type**: Keyset URL; **Public keyset**: the JWKS URL; **Initiate login URL**: the login URL; **Redirection URI(s)**: the launch URL.
* **Supports Deep Linking (Content-Item Message)**: on; **Content Selection URL**: the deep linking URL.
* **Services**: *IMS LTI Assignment and Grade Services*: "Use this service for grade sync and column management"; *IMS LTI Names and Role Provisioning*: "Use this service to retrieve members' information as per privacy settings" (only if you enable the roster in Plenum).
* **Privacy**: *Share launcher's name with tool* and *Share launcher's email with tool*: "Never", unless you turn on **Store names** in Plenum.
* **Default launch container**: *Embed, without blocks* (or *New window*).

Save, open **View configuration details** (the list icon) and copy *Platform ID* (the issuer, your Moodle address), *Client ID*, *Deployment ID*, *Public keyset URL*, *Access token URL* and *Authentication request URL* into **Register a platform** in Plenum (the *Moodle* preset fills the endpoints from your Moodle address).

Teachers add the activity with **Add an activity or resource → External tool**, choose Plenum, **Select content** (deep linking), pick a presentation and save.

#### Canvas

1. **Admin → Developer Keys → + Developer Key → + LTI Key**. **Method**: *Paste JSON*; paste the **Canvas developer key** JSON from Plenum; **Redirect URIs**: the launch URL. Save and switch the key **ON**. The number in the *Details* column is the **client ID**.
2. **Admin → Settings → Apps → View App Configurations → + App**, **Configuration Type**: *By Client ID*, enter the client ID and install. The app's settings (gear) show the **Deployment Id**.
3. In Plenum, **Register a platform** with the *Canvas* preset (issuer `https://canvas.instructure.com`, endpoints on `sso.canvaslms.com`; *Canvas (test)* for test and beta instances), the client ID and the deployment id. Add your Canvas address (for example `https://school.instructure.com`) under **Additional frame origins** so that Canvas may show Plenum in its iframe.

The JSON uses `privacy_level: anonymous`: Canvas sends only an opaque user id. Change it to `public` in the developer key only if you also enable **Store names** in Plenum. Teachers add Plenum to a module (**+ → External Tool → Plenum**) or as an assignment (**Submission type: External Tool → Find**); both open Plenum's picker (deep linking), and assignments get their gradebook column from the deep linking response.

#### Other platforms

Brightspace (D2L) and Blackboard Learn work the same way: register the tool with the URLs above, then the platform in Plenum (the presets fill the documented endpoints; Brightspace also needs the *token audience* `https://api.brightspace.com/auth/token`). Any LTI 1.3 platform that publishes a JWKS and an OAuth 2 token endpoint should work.

### What teachers and learners see

* **Teachers** who open an activity land in Plenum inside the course page. The first launch creates a presenter account in the platform's unit (or links an existing one, see *Accounts and privacy*). An activity that is not linked to a presentation yet shows a picker of the teacher's presentations; afterwards the activity opens its presentation. Presenting and editing open in a **new window** (**Open the presenter**): a third-party iframe cannot keep a Plenum session cookie (it is `SameSite=Strict`), so a single-use hand-off ticket signs the teacher in there. The course's other teachers get the access chosen in the registration.
* **Learners** go straight to the participant view of the linked presentation, inside the course page. Their participant id is a pseudonym derived from the presentation, the platform and the platform's user id, so rejoining keeps one answer set per learner, as in exam mode, and their answers always get durable receipts. A learner who opens an activity whose teacher has not picked a presentation yet sees "not set up yet".
* A presentation whose **Who can take part** is *Only learners who open it from a course* (`participant_access: lti`) refuses the join code: participants must come through the LMS.

### Grades

Grades measure **correctness, not speed**: each visible quiz question is worth its points, an answer earns its credit (partial credit where the question type allows it) times the points, and the leaderboard's speed bonus is left out, so the maximum is reachable. The maximum is the sum of the points of the visible quiz questions.

* At the **end of a session** (Stop), Plenum queues the grade of every learner who answered, for every gradable link (an activity added by deep linking with a gradebook column, or marked gradable by the teacher).
* **Results → Grades in the learning platform → Send grades to LMS** queues them again at any time, for example after grading free-text answers.
* Graded free-text answers that are not graded yet are sent with `gradingProgress: PendingManual` (the gradebook shows "needs grading"); once they are graded, the next send replaces the score with a `FullyGraded` one.
* A background worker sends queued grades with an OAuth token from the platform (client credentials with a signed JWT assertion) and creates the line item if the link has none. Failures are retried with exponential backoff (15 s, doubling up to 1 h, with jitter) up to `lti.grade_max_attempts`; 4xx answers other than 401 and 429, and links that cannot be graded (registration switched off, no gradebook access), fail at once. The panel shows each learner's status (*Sending*, *In the gradebook*, *Not delivered*) with the reason in plain words, when a failed attempt is tried again ("Attempt 2 of 8 failed. Next try at …") and the platform's error; **Retry failed grades** queues the grades that were not delivered again with the score they had.
* **Delivery survives restarts and crashes.** The queue is in the database (`lti_learners`), not in memory. The worker runs as soon as the server starts and then every 5 seconds. Before sending, a node claims the grade for 2 minutes and counts the attempt; if the node dies while sending, the grade is due again when the claim runs out (attempts cut short by restarts count towards the limit, so a grade cannot loop forever). A node that shuts down normally hands its claims back at once. In a cluster each grade is claimed by exactly one node. A grade queued again while an older score is being sent (for example **Send grades to LMS** right after the session ended) is never marked as delivered with the old score: the newer score is sent next.
* **Sending twice is safe.** An AGS score replaces the learner's result on the line item; it is not added to it. If a node dies after the platform accepted a score but before Plenum recorded it, the same score is posted again after the restart and the gradebook shows the same grade. Each attempt carries its own timestamp (platforms ignore or refuse a score older than the result they hold, and some compare with the time they stored it). If the platform answers `409` because it already holds a newer result, the grade is marked *Not delivered* ("already has a newer grade") and **Retry failed grades** sends it again as the newest.

### Embedding and cookies

`/embed/lti` (the launch view) and `/embed/j/<code>` (the learner view) may be framed by the **issuer, authorization URL and additional frame origins** of every enabled platform, besides `integrations.frame_ancestors` when embed links are enabled. Every other page keeps `frame-ancestors 'none'`. `form-action` allows the registered platforms so that the deep linking response can be posted back.

The OIDC login state is bound to the browser with a short-lived cookie `plenum_lti_state` (`SameSite=None; Secure; HttpOnly; Partitioned`, path `/lti/`). Browsers that block third-party cookies even when partitioned do not send it back into the iframe; Plenum then shows **Continue in a new window**, which repeats the login at the platform in a top-level window where the cookie works. (The LTI client-side storage extension, which replaces the cookie with `postMessage` storage in the platform's frame, is not implemented.) Learner and teacher views inside the iframe need no cookie: they authenticate with tokens in request headers.

```mermaid
sequenceDiagram
  accTitle: LTI 1.3 resource link launch
  accDescr: The learning platform starts a third-party login at Plenum, Plenum stores state and nonce, sets a state cookie and redirects to the platform's authorization endpoint, the platform posts a signed id token to the launch URL, Plenum validates it, records the nonce and redirects to the launch view with a one-time ticket, which the view exchanges for a participant token or a teacher context.
  participant B as Browser (course iframe)
  participant L as Learning platform
  participant P as Plenum
  B->>L: open the activity
  L-->>B: login initiation: iss, login_hint, target_link_uri, lti_message_hint
  B->>P: GET or POST /lti/login
  P->>P: check platform, deployment and target URL, store state and nonce
  P-->>B: Set-Cookie plenum_lti_state, redirect to the authorization URL
  B->>L: OIDC authentication request (state, nonce, prompt=none, form_post)
  L-->>B: auto-submitted form with id_token and state
  B->>P: POST /lti/launch
  P->>P: cookie matches state, state used once
  P->>L: GET platform JWKS (cached, refetched on an unknown kid)
  P->>P: verify signature, iss, aud, azp, exp, iat, nonce, deployment, version, message type, record nonce once
  P-->>B: 303 to /embed/lti#t=one-time ticket
  B->>P: POST /api/v1/lti/session with the ticket
  P-->>B: learner: participant token, teacher: context token
```

```mermaid
sequenceDiagram
  accTitle: Deep linking and grade passback
  accDescr: A teacher launches deep linking and picks a presentation; Plenum signs a deep linking response that the browser posts back to the platform, which creates the activity and its gradebook column. After the session Plenum gets an access token with a signed client assertion and posts each learner's score to the line item.
  participant T as Teacher's browser
  participant L as Learning platform
  participant P as Plenum
  T->>P: deep linking launch (as above)
  T->>P: GET /api/v1/lti/presentations (X-LTI-Context)
  T->>P: POST /api/v1/lti/deeplink with presentation and gradable
  P-->>T: LtiDeepLinkingResponse JWT (ltiResourceLink and lineItem), signed with the tool key
  T->>L: POST JWT to deep_link_return_url
  L->>L: create the activity and its gradebook column
  Note over P: session ends, or Send grades to LMS
  P->>L: token URL: client_credentials with a JWT client assertion
  L-->>P: access token with the AGS scopes
  P->>L: find or create the line item
  P->>L: POST scores: userId, scoreGiven, scoreMaximum, activityProgress, gradingProgress
```

### Accounts and privacy

* **Minimal claims.** Plenum asks for `iss` and `sub` only and uses the platform's user id to derive pseudonyms. Names and e-mail addresses are stored only if the platform sends them **and** the admin enables **Store names and e-mail addresses** for that platform. Otherwise learners are listed under their generated nickname, and teacher accounts get a generic name and a non-deliverable address (`…@lti.invalid`).
* **Accounts.** A teacher's LMS identity is linked to one Plenum account (the platform plus a keyed hash of the platform user id). A first launch never takes over an existing account by e-mail address alone: it links to an account with the same address only if both the registration (**Link teachers … by e-mail**) and the single sign-on rules (`auth.oidc.link_by_email`) allow it, and never to an administrator or a disabled account; otherwise it stops with "account exists". If MFA is required for presenters, a teacher who opens the presenter window is asked to set it up like any other user.
* **Roster.** The course roster is fetched from the platform when a teacher opens it, only if the admin enabled it for that platform, and is not stored.
* **Retention and erasure.** Learner records (`lti_learners`: pseudonym, platform user id, grade status, and names only with Store names) follow the results: **Erase results**, `privacy.retention`, the compliance purge and deleting the presentation remove them. Deleting a user removes their LMS account links; deleting a platform registration removes its course links, learner records and account links.
* **Audit.** Platform registration, update and deletion (dynamic registration included), key rotation, every teacher launch and every failed launch, account creation and linking decisions, deep linking, grade queueing and sending, and roster reads.

### Security notes

* id_token validation uses go-oidc with the platform's JWKS (cached; an unknown `kid` triggers at most one refetch per 30 s) and accepts only asymmetric algorithms (RS256/384/512, PS256, ES256/384), so `alg: none` and HS256 signed with the public key are rejected. The tests cover bad signatures, a wrong audience, expiry, replayed form posts and nonces, unknown deployments, `alg: none` and HS256 confusion.
* The tool's RSA key pair is generated on first use and stored sealed with AES-GCM under a key derived from the master secret, so every node of a cluster signs with the same key. **Rotate key** activates a new key at once; the previous one stays in the JWKS for `lti.key_overlap`.
* The launch ticket, the teacher context token and the hand-off ticket are HMAC-signed and short-lived (5 minutes, 2 hours and 2 minutes); launch and hand-off tickets are single-use. The custom parameter that binds a deep-linked activity to a presentation is signed and bound to the platform.
* Login initiation, launches and the LTI API are rate-limited per client address (`lti.launches_per_minute_per_ip`).

## Troubleshooting

**Admin → Integrations → Set-up checks** runs the checks below on the server whenever the page is opened (or **Check again**). They read the configuration and build the packages in memory; they make **no** network requests. Two checks have a **Test** button that makes one short outbound request (5 s timeout) when the administrator asks for it: `public_url` fetches `<public_url>/healthz` and compares the clocks, and `google_oauth` asks Google's token endpoint whether it knows the client. Every test is audited as `integrations.check_test`. Each check links to the matching section of this guide.

| Check | Shown as | Status when wrong | Fix |
|---|---|---|---|
| `public_url` | Public address uses https | fail | Set `server.public_url` to the https address users open. **Test**: `unreachable` (DNS, firewall, proxy), `HTTP <n>` (a proxy answers instead of Plenum), clock skew over 2 minutes (NTP). |
| `hsts` | HSTS is on | warn | Turn on `server.hsts` once https works. |
| `clock` | Clock is plausible | fail | The clock is before the build date (or 2026-01-01): turn on NTP. Signed links and sign-ins depend on it. |
| `tls_cert` | TLS certificate is valid long enough | warn under 30 days, fail under 7 days; warn (or worse) when renewed files could not be loaded | Reports the certificate Plenum is serving, not just the file. Renew the files; no restart needed ([TLS certificate](#tls-certificate)). Passes when TLS ends at a proxy. |
| `embed_links` | Embed links are on | fail | `integrations.embed.enabled: true`. PowerPoint, Teams and Zoom show the big screen through embed links. |
| `sources` | Integration files are built in | fail | The binary was built without `integrations/`; use a release or `make build`. |
| `powerpoint_enabled`, `google_slides_enabled`, `teams_enabled`, `zoom_enabled` | … is on | warn | Turned off in `integrations.<vendor>.enabled`; the vendor's other checks are skipped. |
| `powerpoint_frame`, `teams_frame`, `zoom_frame` | … may show the app | fail | `integrations.frame_ancestors` lacks the vendor's hosts ([Who may frame Plenum](#who-may-frame-plenum)); the detail lists the missing ones. |
| `google_slides_frame` | Google may frame Plenum | warn | Same, for `https://docs.google.com`; only pages shown inside Google need it. |
| `powerpoint_manifest` | Add-in manifest is valid | fail | The generated manifest is invalid for your address; the detail names the problem. |
| `powerpoint_id` | Add-in id is pinned | warn | Copy the derived id into `integrations.powerpoint.addin_id`, so a new address does not orphan installed add-ins. |
| `google_slides_package` | Add-on package is valid | fail | The Apps Script package is broken or does not point at `server.public_url`. |
| `present_from` | Present in Plenum can fetch Google decks | warn | `integrations.present_from.enabled: true` with `docs.google.com` in `allowed_hosts`. |
| `google_oauth` | Signed-in Google import is set up | warn when not configured or the client id looks wrong, fail without https | [Signed-in Google import](#signed-in-google-import); the detail is the redirect URI to register. **Test**: `invalid_client` (wrong id or secret), `unreachable`. |
| `teams_package` | Teams package is valid | fail | The package fails the Teams schema rules (manifest, icons, `validDomains`). |
| `teams_ids` | Teams app ids are pinned | warn | Pin `integrations.teams.app_id`; set `integrations.teams.entra_app_id` for Share to stage. |
| `zoom_page` | Zoom App page has the required headers | fail | The Zoom page lacks HSTS or CSP; usually a proxy strips them. |
| `zoom_https` | Zoom gets https with HSTS | fail | https `server.public_url` and `server.hsts: true`. |
| `lti_https` | Learning platforms get https | fail | LTI 1.3 needs https (only shown with `lti.enabled`). |
| `lti_platforms` | A learning platform is registered | warn | Register the LMS under Admin → LMS (LTI) ([Set up](#set-up)). |

### TLS certificate

Only when Plenum terminates TLS itself (`server.tls.cert_file` and `key_file`); with a reverse proxy the check passes and the proxy's certificate is the one to watch.

The check looks at the files first (so a renewal written a moment ago is loaded now) and then reports the certificate that handshakes actually get:

* **Expires in *n* days** (warn under 30, fail under 7): renew it, for example with certbot or your ACME client. Plenum loads the new files within 30 seconds, or at once on `systemctl reload plenum` (`SIGHUP`); there is no need to restart.
* **The certificate files changed but cannot be loaded** (warn, or fail when the served certificate has under 7 days left): the detail is the reason, for example `tls: private key does not match public key` (the certificate and key are from different renewals, or the key was not written yet), `permission denied` (the `plenum` user cannot read the new key; certbot writes keys readable by root only, so give the group read access or copy the pair with a deploy hook), or `no such file or directory`. Plenum keeps serving the previous certificate and tries again every 30 seconds; the log has the same error (`tls: the certificate files changed but cannot be loaded`). Fix the files and select **Check again**.
* **Cannot be read**: the certificate file could not be read and no pair is loaded; check the path and its permissions.

With a sandbox (AppArmor, SELinux, Landlock), the certificate's directory and the directory its symlink leads to must stay readable; see `deploy/apparmor/README.md` and `deploy/selinux/README.md`.

What presenters see, and why:

| Message | Where | Cause | Fix |
|---|---|---|---|
| Link expired or revoked | PowerPoint, Teams, Zoom | Embed link past `integrations.embed_ttl`, revoked, or its creator lost the right to present | Create a new link in **Use in…** |
| Embedding is turned off | PowerPoint, Teams, Zoom, **Use in…** | `integrations.embed.enabled: false` (`embed_links` check) | Turn embedding on |
| Plenum cannot be reached | add-ins, add-on | Network, proxy, or a wrong `PLENUM_URL` in an old add-on download (`public_url` test) | Fix the network; download the add-on again after a move |
| Presentation not running | PowerPoint, Google Slides add-on | Not started in the presenter console | Start it |
| Turned off by the administrator | add-in pages, add-on, **Use in…** | `integrations.<vendor>.enabled: false` (`<vendor>_enabled` check) | Turn it on, or use another integration |
| Unknown join code | Google Slides add-on | Code changed or presentation deleted | Copy the code again |
| `google_no_access` | Google import | The Google account cannot open the deck, or the scope is `drive.file` and the deck was not opened with Plenum | Share the deck with the presenter, or use Drive's Open with |
| `unsupported` | Google import | The link is not a Google Slides presentation | Use the deck's link |
| `state_invalid` | Google import | Import started in another browser or login session, took over 10 minutes, or the page was reloaded | Start again from the dashboard |

## Security summary

* Embed links: HMAC-signed (purpose `embed`, distinct from remote and participant tokens), expiring, revocable per presentation, re-checked on every request against the user and `auth.Allowed`; read-only redacted frames.
* Advance together: through the existing remote link (expiry, revocation, allow-listed actions, same-origin check for `POST`).
* CSP: `frame-ancestors 'none'` on every non-embed route; third-party script origins only on the vendor's own pages; Google Slides sources and packages are served as sandboxed downloads.
* LMS (LTI 1.3): platform-signed id tokens validated against the platform's keys with nonce and state replay protection; frame-ancestors only for registered platforms on the LTI views; tool keys sealed at rest; minimal claims; see the section above.
* Present in Plenum: authenticated and CSRF-protected (`POST /api/v1/present-from` needs `presentation.create`), SSRF-safe downloader, rate-limited, audited.
* Signed-in Google import: authorization code flow with PKCE (S256); state hashed at rest, bound to user and login session, single-use, 10-minute TTL; online access only, token in memory for one import and revoked; Google hosts allow-listed in the SSRF-safe downloader; file type and size checked before conversion; audited (AB85–AB87).
* Set-up checks: system administrators only; no outbound request except the two tests an administrator starts (5 s timeout, audited) (AB88).
* Status probe `GET /api/v1/integrations/status`: public, no credentials, only on/off flags and, for a join code, running or not; code lookups share the join rate limit and the wrong-code limit (AB89).

See [SECURITY.md](SECURITY.md) and [THREATMODEL.md](THREATMODEL.md) for the threat analysis and [API.md](API.md#integrations) for the endpoints.
