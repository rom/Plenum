# Design

## Product position: be honest about differentiation

Mentimeter is Swedish, well known, polished and cheap at the entry level. Plenum does **not** try to beat it on breadth of features. Plenum targets the niche where hosted SaaS tools are weak:

> **Privacy-first, self-hosted interaction for the Nordic public sector, schools, universities and regulated organisations.**

* **Data sovereignty.** You run it on your own servers or on a Swedish/EU host. There are no third-party processors, no CDN, no analytics and no outbound calls. This makes data protection impact assessments (DPIA) and processor agreements (*PUB-avtal*) simple, and data residency inside Sweden is a deployment choice, not a sales negotiation.
* **No participant data.** Participants have no accounts and no stored IP addresses, and exports are pseudonymous. Retention is configurable and automatic.
* **Hardened by default.** Landlock, seccomp, capability dropping, a systemd sandbox, AppArmor and SELinux profiles, and audit logs. This is what IT security teams in municipalities and regions ask about.
* **Procurement-ready accessibility.** WCAG 2.1 AA themes are machine-checked. A high-contrast theme and a hyperlegible font are built in.
* **Nordic languages first.** The interface, generated questions and profanity filtering work in Swedish, Norwegian, Danish and Finnish, not just English.
* **Open source and single-binary.** There is no lock-in. Schools and IT departments can run it on a small VM.

Where Mentimeter will remain stronger: polish across many question types, integrations, a large template library, and zero-ops hosting. The [roadmap](ROADMAP.md) closes the most important gaps (PowerPoint and Teams integration) without giving up the niche.

## UX principles (from the brief)

| Principle | How Plenum implements it |
|---|---|
| **Vote in under ten seconds** | Scan the QR code → the answer screen opens directly (`/j/<code>`) → one tap → "Your answer is saved" (only after the database commit; "Sent" or "Waiting for connection" before that). There is no name prompt (nicknames are optional and only offered for quizzes) and no cookie wall. The code tolerates `123 456` and `123-456`. |
| **One thing per screen, big tap targets** | The participant view shows only the current question. Options are full-width buttons at least 56 px high. In self-paced surveys, questions come one at a time with clear progress. |
| **Readable from the back row** | The big screen uses very large type (the question at roughly 5 % of viewport height), high-contrast themes, few words, a join bar with a large code and QR code, and no chrome. Test on a real projector: projectors wash out mid-tones, so the `contrast` and `midnight` themes are recommended in bright rooms. |
| **Results that feel alive** | Bars grow with spring easing. The word cloud grows: new words fade and scale in, and existing words resize smoothly without jumping. Counters tick. Reactions float up. The 250 ms server pacing keeps animation fluid instead of jittery. |
| **The presenter feels in control** | A separate presenter console shows exactly what participants see, the next slide, notes, response counts and who is online. Keyboard shortcuts work. Results stay hidden until you choose to show them, and you can lock voting and reset. |
| **Fast editing** | A new presentation opens with a starter question. Pressing Enter adds an option. The preview updates live and saves automatically. There are templates and an importer from slides. Good defaults matter more than many settings. |
| **Confirmation instead of uncertainty** | "Your answer is saved", "Waiting for connection", "Waiting for the next question", "Waiting for the presenter", "Reconnecting…" (with the vote kept), and "Sent — waiting for approval" when moderation is on. Never an empty screen. |
| **No login for participants by default** | Enforced by the API design: in the default `open` mode participant endpoints have no authentication beyond the anonymous signed token. The only exceptions are opt-in per presentation: exam mode (`participant_access: sso`) and learners launched from an LMS (`participant_access: lti`), both pseudonymous. |

## Visual language

* **Logo:** a stylised assembly — several dots, the participants, forming a speech bubble or semicircle, a nod to a parliament's plenary hall (*plenum*). Assets are in `assets/` (logo, wordmark, favicon). The logo has a single brand colour and works in monochrome.
* **Shape:** rounded corners, generous white space, and cards with soft shadows on light themes and subtle borders on dark themes.
* **Colour:** set entirely by the theme. Every theme defines `bg`, `gradient`, `surface`, `text`, `muted`, `primary`, `on_primary`, `accent`, `border`, `success`, `danger`, six `chart` colours and a decoration motif (dots, stars, blossoms, snow, waves, camo, …). Brand colours can override `primary` and `accent` per presentation.
* **Charts:** bars (default), columns, donut, pie and dots. Option labels are always printed next to the values, so colour is never the only signal. Correct quiz answers are marked with a ✓ and an outline in addition to colour.

## Themes

There are 39 built-in themes:

* **Colour and nature (22):** `light`, `dark`, `spring`, `summer`, `autumn`, `winter`, `sky`, `ocean`, `forest`, `rainbow`, `camouflage`, `sunset`, `midnight`, `nordic`, `sakura`, `desert`, `aurora`, `candy`, `coffee`, `contrast`, `mono`, `lavender`.
* **Style (17: 10 light and 7 dark), each with a matching template:**

| Theme | Look | Font | Frame / layout |
|---|---|---|---|
| `professional` | Light; navy and teal, thin accent rule | IBM Plex Sans | card |
| `executive` | Dark charcoal with gold | Source Serif 4 | rounded |
| `corporate` | Light; confident brand blue, orange accent | Work Sans | card |
| `minimal` | White, near-black, one red accent, no decoration | Inter | none / minimal |
| `academic` | Parchment, Oxford blue and burgundy, paper grain | Lora | card |
| `technical` | Dark IDE palette on a blueprint grid | IBM Plex Mono | none |
| `artisan` | Kraft paper, terracotta and olive | Caveat | rounded |
| `studio` | Off-white with electric blue and vermilion, grid | Outfit | none / split |
| `gallery` | White walls, black type, rust accent | Raleway | polaroid / split |
| `playful` | Pastel yellow–cyan–pink with confetti | Nunito | rounded |
| `bold` | Black with hot pink and yellow, stripes | Montserrat | none |
| `elegant` | Deep plum with champagne, sparkles | Playfair Display | rounded |
| `classic` | Ivory, navy and burgundy | EB Garamond | card |
| `retro` | 80s synthwave purple, pink and cyan | Space Grotesk | neon |
| `futuristic` | Deep space with cyan and violet, grid | Orbitron | glass |
| `cinematic` | Black with amber and teal, letterbox vignette | Oswald | none / focus |
| `organic` | Sage, moss and clay, leaves | Fraunces | rounded |

A theme can carry optional `font`, `frame` and `layout` suggestions. The editor applies them when the theme is picked, but only to values that are still the default or the previous theme's suggestion, and never to a value the user picked by hand.

They are defined once in Go (`internal/theme`), served as CSS custom properties at `/theme.css`, and checked in unit tests:

* text and muted text ≥ 4.5:1 against the background, the surface and every gradient stop;
* text on primary ≥ 4.5:1;
* primary, accent, success, danger and all chart colours ≥ 3:1 against the surface (WCAG 1.4.11, non-text contrast).

A theme that fails the checks cannot be merged.

## Typography

| Font | Use |
|---|---|
| **Inter** (variable) | The default; neutral and very legible |
| **Atkinson Hyperlegible**, **Lexend** | Extra legible: designed for low-vision readers and reading fluency; recommended for schools |
| **Montserrat**, **Work Sans**, **IBM Plex Sans**, **Outfit**, **Raleway**, **Space Grotesk** | Sans serifs for business, studio and event decks |
| **Nunito** | Rounded and friendly, for children and playful sessions |
| **Lora**, **Source Serif 4**, **EB Garamond**, **Fraunces**, **Playfair Display** | Serifs, from readable academic text to formal and elegant display |
| **Oswald**, **Orbitron** | Condensed poster and futuristic display faces |
| **Caveat** | Handwriting, for crafts and informal sessions (best at large sizes) |
| **JetBrains Mono**, **IBM Plex Mono** | Monospace, for technical audiences |
| System UI | No download at all |

All fonts are OFL-licensed and self-hosted from `@fontsource` packages. Only the Latin and Latin Extended subsets are bundled (they cover å, ä, ö, æ, ø and Finnish). `web/scripts/gen-fonts.mjs` generates `web/src/fonts.css` from the font list in `web/src/lib/fonts.ts`; every `@font-face` has a `unicode-range`, and the build never inlines fonts as `data:` URIs, so a browser only downloads the files for fonts that are actually shown. Font ids are shared with the server (`model.Fonts`) and checked by tests on both sides. The big screen scales type with the viewport (`clamp()` sizes). Line length is limited on phones.

## Motion

* Purposeful only: results grow, words enter, slides cross-fade, and confirmations give a small check animation.
* Durations are 200–600 ms. Results use springs; the user interface uses ease-out.
* `prefers-reduced-motion: reduce` turns animations into instant updates. Floating reactions are suppressed.

## Accessibility (WCAG 2.1 AA)

* Semantic HTML landmarks, headings in order, and labels on every control.
* Full keyboard operation with a visible focus ring. Radio and checkbox semantics for options, a slider with `aria-valuetext` for scales, and drag-free reordering for rankings (up and down buttons as well as drag).
* `aria-live="polite"` regions announce confirmation messages and result updates, throttled so screen readers are not flooded.
* Touch targets are at least 44 × 44 px. Layouts are responsive from 320 px phones to 4K projectors, and support 200 % zoom without horizontal scrolling.
* Colour is never the only carrier of meaning. All themes meet the contrast rules above.
* Language is set via `lang`, both for the UI and for the presentation content.
* Error messages are specific ("Choose at most 2", "Time is up") and are linked to their fields.
* Every view is checked with axe-core in CI; conformance target, known limitations and an accessibility statement template are in [ACCESSIBILITY.md](ACCESSIBILITY.md).

## Internationalisation

* The UI is available in `en`, `sv`, `nb`, `da` and `fi`, in catalogues under `web/src/i18n/` with identical key sets (tested). The browser language is detected and can be switched in a menu. The presentation language sets the default for participants.
* Server-generated text (starter question, converted questions and recaps) is phrased per language in `internal/convert`.
* Dates and numbers use `Intl` with the active locale.

## Requirements traceability (the brief's "Need to have")

| # | Requirement | Where implemented |
|---|---|---|
| 1 | Join without login, by code and QR code, directly in the browser, no app | `POST /api/v1/join`, `GET /api/v1/qr/{code}`, `/j/<code>` route in the web app; numeric codes (`store.NewCode`) that tolerate spaces and hyphens (`normalizeCode`) |
| 2 | Core question types: multiple choice, word cloud, open answers, scale/rating, ranking | `model.SlideType` (`multiple_choice`, `word_cloud`, `open_text`, `scale`, `ranking`), plus quiz, leaderboard, Q&A and content; tallies in `live/results.go` |
| 3 | Live Q&A with upvoting and moderation | `Session.Ask`, `Session.Upvote`; presenter actions `question_status` and `question_delete`; `qa_moderation` pre-moderation |
| 4 | Real-time results that update live on the big screen | `live.Manager` ticker (250 ms), SSE presenter stream, big-screen view |
| 5 | Presenter controls: next/previous, hide results until revealed, lock voting, reset | `live.Control` actions `next`, `prev`, `goto`, `show_results`, `hide_results`, `lock`, `unlock`, `reset`, `reset_all`, `reveal` |
| 6 | Three views: editor, presenter view, participant view on mobile | Web app routes for editor, presenter console, big screen and participant (see [USAGE.md](USAGE.md#the-three-views)) |
| 7 | Anonymous by default with simple protection against double voting | Signed participant token, upsert per participant, quiz once-only, join and respond rate limits |
| 8 | Export results to CSV or Excel | `GET …/results/export/{csv,xlsx}` (`internal/export`) |
| 9 | Works with other tools: switch windows next to PowerPoint or Teams | Separate big-screen window, keyboard and clicker support, `frame_ancestors` for embedding |

Nice-to-haves already in the MVP:

* quiz with points, timer and leaderboard
* templates
* branding (logo, colours, background, fonts, frames, layouts)
* images in questions
* asynchronous mode (audience pace)
* a multilingual interface
* local, non-AI question generation from slides and recaps of conversations

The rest is planned in the [roadmap](ROADMAP.md).

## Things to watch (from the brief)

* **Load peaks:** server-side aggregation and paced broadcasts. Load-test early with `cmd/plenum-loadtest`.
* **Unreliable networks:** automatic reconnect, idempotent answers, and full-snapshot frames.
* **State:** a single source of truth on the server (`live.Session`).
* **Abuse:** profanity filter, moderation, rate limits. The trade-off of anonymous voting without login is documented in [THREATMODEL.md](THREATMODEL.md).
* **Legal and trust:** GDPR minimisation, retention, processor-agreement guidance and data residency ([SECURITY.md](SECURITY.md#privacy-and-gdpr)); WCAG 2.1 AA.
