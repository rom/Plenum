# Plenum — Initial Requirements

This document is the initial, authoritative set of requirements for Plenum.
Every requirement has a stable ID so it can be referenced from code, tests,
`MVP.md`, `ROADMAP.md` and issues. Status values: **MVP** (in the first
release), **Partial** (MVP covers part, rest on the roadmap), **Roadmap**.

Requirements given in Swedish are kept verbatim (section 12) and translated
into the numbered requirements below.

---

## 1. Product vision

| ID | Requirement | Status |
|----|-------------|--------|
| PV-1 | A tool for cooperative work during classes and trainings, similar to Mentimeter: surveys, collecting answers during workshops, live polls, filling in forms, quizzes. | MVP |
| PV-2 | Works well for all-hands meetings, classrooms, workshops and remote meetings. | MVP |
| PV-3 | Great, user-friendly interface for both the moderator and people who seldom use the tool; easy to get started; a magnificent user experience. | MVP |
| PV-4 | Turn slides into questions (outline / Markdown / PowerPoint → interactive deck). | MVP (heuristic), AI on roadmap |
| PV-5 | Turn conversations into slides (transcripts, Q&A and open answers → summary deck). | MVP (heuristic), AI on roadmap |
| PV-6 | Responsive design for computers, tablets and mobile phones. | MVP |
| PV-7 | Start with an MVP, followed by a roadmap. | MVP |

## 2. Interaction types

| ID | Requirement | Status |
|----|-------------|--------|
| IT-1 | Multiple choice (poll) with live charts (bars, columns, donut, pie, dots). | MVP |
| IT-2 | Live word clouds, word clouds and tag clouds. | MVP |
| IT-3 | Open-ended answers shown live. | MVP |
| IT-4 | Scales / ratings ("word scales") with distribution and average. | MVP |
| IT-5 | Rankings. | MVP |
| IT-6 | Anonymous Q&A with upvoting and moderation. | MVP |
| IT-7 | Live graphs, graphs and statistics. | MVP |
| IT-8 | Forms (several fields at once). | MVP |
| IT-9 | Quiz with points, time limit and leaderboard. | MVP |
| IT-10 | Images and video in questions. | MVP (images, https video links), Roadmap (uploaded video) |
| IT-11 | Asynchronous (self-paced) mode where participants answer when they want. | MVP |

## 3. Core experience ("Need to have")

| ID | Requirement | Status |
|----|-------------|--------|
| NH-1 | Join without logging in, with a code and a QR code, directly in the browser and without an app. This is the whole idea. | MVP |
| NH-2 | Core question types: multiple choice, word cloud, open answers, scale/rating and ranking. | MVP |
| NH-3 | Live Q&A with upvoting of questions and moderation. | MVP |
| NH-4 | Real-time results that update live on the big screen. | MVP |
| NH-5 | Presenter controls: next and previous question, hide results until you choose to show them, lock voting and reset. | MVP |
| NH-6 | Three views: the edit view, the presenter view and the participant view on the phone. (Plenum adds a separate audience/big-screen view.) | MVP |
| NH-7 | Anonymous by default, with simple protection against double voting. | MVP |
| NH-8 | Export of results to CSV or Excel. | MVP |
| NH-9 | Works alongside other tools; initially it is enough to switch between windows next to PowerPoint or Teams. | MVP |

## 4. Nice to have

| ID | Requirement | Status |
|----|-------------|--------|
| NTH-1 | Quiz with points, timing and leaderboard. | MVP |
| NTH-2 | Integrations with PowerPoint, Google Slides, Teams and Zoom. | Roadmap (window side-by-side + PPTX import in MVP) |
| NTH-3 | Templates and ready-made presentations. | MVP |
| NTH-4 | AI that generates questions and summarises open answers. | Partial (deterministic heuristics in MVP, pluggable LLM on roadmap) |
| NTH-5 | Branding with logo, colours and custom domain. | MVP |
| NTH-6 | Images and video in questions. | Partial (see IT-10) |
| NTH-7 | Team features: shared presentations and SSO (required for enterprise and public sector). | Partial (SSO/OIDC in MVP, sharing on roadmap) |
| NTH-8 | Analytics over time and comparison between sessions. | Partial (session history + per-session results in MVP) |
| NTH-9 | Asynchronous mode. | MVP |
| NTH-10 | Multilingual interface. | MVP (see I18N) |

## 5. Platform, technology and operations

| ID | Requirement | Status |
|----|-------------|--------|
| TE-1 | Server written in Go; client-side framework for graphics, charts, widgets, icons and animations. | MVP (Go + Svelte) |
| TE-2 | Target Linux; development must also work on macOS. | MVP |
| TE-3 | Databases: SQLite, MariaDB and PostgreSQL. | MVP |
| TE-4 | Configuration file in YAML; `config/` directory with sample configs. | MVP |
| TE-5 | Health, monitoring and overview APIs. | MVP |
| TE-6 | RBAC, OIDC, MFA and audit trails. | MVP |
| TE-7 | Load peaks: everyone joins and votes within seconds of a question change. Use WebSockets or SSE, aggregate votes on the server and broadcast tallied results at a fixed cadence (e.g. every 200–500 ms) instead of one update per vote. Load test with thousands of concurrent clients early. | MVP (SSE, 250 ms tick, `plenum-loadtest`) |
| TE-8 | Unstable networks (conference wifi): participants must reconnect automatically without losing their vote; the client must be light. | MVP |
| TE-9 | State: the presentation's current state has a single source of truth on the server so a new participant immediately sees the right question. | MVP |
| TE-10 | `examples/` directory with various example uses. | MVP |
| TE-11 | Favicon and logotype. | MVP |

## 6. Security

| ID | Requirement | Status |
|----|-------------|--------|
| SE-1 | SELinux policy. | MVP |
| SE-2 | AppArmor policy. | MVP |
| SE-3 | seccomp. | MVP |
| SE-4 | Landlock. | MVP |
| SE-5 | Capabilities (drop everything not required). | MVP |
| SE-6 | systemd security hardening. | MVP |
| SE-7 | Other hardening (headers, CSP, rate limits, privilege drop, secret files). | MVP |
| SE-8 | Defensive programming. | MVP |
| SE-9 | Profanity filter and moderation for word clouds and Q&A — someone will write something inappropriate on the big screen. | MVP |
| SE-10 | Rate limiting and protection against scripted vote fraud without requiring login. A real trade-off. | MVP |
| SE-11 | Security tests. | MVP |

## 7. Legal and trust

| ID | Requirement | Status |
|----|-------------|--------|
| LT-1 | GDPR: data minimisation, retention/erasure, a data processing agreement (DPA) and control over where data is stored. Public sector and schools often require storage within the EU or Sweden. | MVP (self-hosted, minimisation, retention jobs); DPA template on roadmap |
| LT-2 | Accessibility: WCAG 2.1 AA is often a requirement in public procurement. | MVP |

## 8. Internationalisation and accessibility

| ID | Requirement | Status |
|----|-------------|--------|
| I18N-1 | Language support for English, Swedish, Norwegian (Bokmål), Danish and Finnish. | MVP |
| A11Y-1 | A11y support and WCAG 2.1 AA. | MVP |

## 9. Branding and themes

| ID | Requirement | Status |
|----|-------------|--------|
| BR-1 | Branding, customisations, custom backgrounds, custom frames, custom fonts and layouts, templates, previews. | MVP |
| BR-2 | Themes: dark mode, light mode, spring, autumn, sky, rainbow, camouflage and at least 10 more. | MVP (25 built-in themes) |

## 10. Documentation

| ID | Requirement | Status |
|----|-------------|--------|
| DOC-1 | `docs/` with API.md, TESTS.md, USAGE.md, ARCHITECTURE.md, ASR.md, DESIGN.md, SECURITY.md, THREATMODEL.md, CONFIG.md, MVP.md, ROADMAP.md. | MVP |

## 11. Testing

| ID | Requirement | Status |
|----|-------------|--------|
| TS-1 | Code coverage tests with a floor of 90 %. | MVP (enforced by `make coverage`) |
| TS-2 | Negative tests. | MVP |
| TS-3 | Logical tests. | MVP |
| TS-4 | Regression tests. | MVP |
| TS-5 | Boundary-value tests. | MVP |
| TS-6 | Malformed-input tests. | MVP |
| TS-7 | Truncation tests. | MVP |
| TS-8 | Unexpected-data tests. | MVP |
| TS-9 | Encoding tests. | MVP |
| TS-10 | Whitespace tests. | MVP |
| TS-11 | Size/resource tests. | MVP |
| TS-12 | Concurrency tests. | MVP |
| TS-13 | Determinism tests. | MVP |
| TS-14 | Corpus tests. | MVP |
| TS-15 | Edge tests. | MVP |
| TS-16 | Resilience / graceful-degradation tests. | MVP |
| TS-17 | Security tests. | MVP |

## 12. Design principles ("what good design is")

| ID | Principle |
|----|-----------|
| DP-1 | A voter is done in under ten seconds: scan the QR code, tap, and see that the vote was registered. One thing per screen, large tap targets. |
| DP-2 | The big-screen view works for the reader in the back row: very large text, high contrast, little text. Test on a real projector, not just your own screen. |
| DP-3 | Results feel alive: smoothly animated bars and a word cloud that grows. That feeling is a large part of why Mentimeter works and is worth investing in. |
| DP-4 | The presenter feels in control: clear what participants see right now, keyboard shortcuts, and a presenter view separate from the big screen. |
| DP-5 | Fast editing: from empty presentation to first question in under a minute. Good defaults matter more than many settings. |
| DP-6 | Confirmation instead of uncertainty: show "Your vote is registered" and "Waiting for the next question" instead of an empty screen. |
| DP-7 | No login for participants, ever. Every extra step costs a large share of the participants. |

## 13. Business

| ID | Requirement |
|----|-------------|
| BU-1 | Be honest about differentiation. Mentimeter is Swedish, well known and cheap at the entry level. Do not compete on breadth; pick a niche where they are weak. Plenum's chosen niche: **self-hosted, security-hardened, data-sovereign** interaction for public sector, schools, regulated enterprises and internal all-hands (EU/Swedish data residency, SSO+MFA, audit trail, open configuration). See `ROADMAP.md`. |

---

## Appendix A — Original requirements as written (Swedish)

**Need to have**

1. Anslutning utan inloggning med kod och QR-kod, direkt i webbläsaren och utan app. Det här är hela grundidén.
2. Kärnfrågetyperna: flerval, ordmoln, öppna svar, skala/betyg och rangordning.
3. Live-Q&A med uppröstning av frågor och moderering.
4. Realtidsresultat som uppdateras live på storbildsskärmen.
5. Presentatörskontroller: nästa och föregående fråga, dölj resultat tills du väljer att visa dem, lås röstningen och nollställ.
6. Tre vyer: redigeringsläget, presentatörsvyn och deltagarvyn i mobilen.
7. Anonymitet som standard, med enkelt skydd mot dubbelröstning.
8. Export av resultat till CSV eller Excel.
9. Fungerar med andra verktyg. Det räcker i början att man kan växla mellan fönster bredvid PowerPoint eller Teams.

**Nice to have**

* Quiz med poäng, tidtagning och topplista
* Integrationer med PowerPoint, Google Slides, Teams och Zoom
* Mallar och färdiga presentationer
* AI som genererar frågor och sammanfattar öppna svar (det tas allt mer för givet)
* Varumärkesanpassning med logga, färger och egen domän
* Bilder och video i frågor
* Teamfunktioner: delade presentationer och SSO (krävs för företag och offentlig sektor)
* Analys över tid och jämförelse mellan tillfällen
* Asynkront läge, där deltagare kan svara när de vill
* Flerspråkigt gränssnitt

**Vad man ska tänka på — Teknik**

* Belastningstoppar: alla deltagare ansluter och röstar inom några sekunder när presentatören byter fråga. Använd WebSockets eller SSE, aggregera röster på servern och skicka ut sammanräknade resultat i takt, till exempel varje 200–500 ms, i stället för en uppdatering per röst. Lasttesta med tusentals samtidiga klienter tidigt.
* Instabila nätverk: konferens-wifi är dåligt. Deltagare måste kunna återansluta automatiskt utan att förlora sin röst, och klienten måste vara lätt.
* Tillstånd: presentationens aktuella läge måste ha en enda sanningskälla på servern, så att en ny deltagare direkt ser rätt fråga.

**Missbruk och moderering**

* Svordomsfilter och moderering för ordmoln och Q&A. Någon kommer att skriva något olämpligt på storbildsskärmen.
* Begränsning av antal anrop och skydd mot röstfusk med skript, utan att kräva inloggning. Det är en verklig avvägning.

**Juridik och förtroende**

* GDPR: dataminimering, gallring, ett personuppgiftsbiträdesavtal och var datan lagras. Offentlig sektor och skola ställer ofta krav på lagring inom EU eller Sverige.
* Tillgänglighet: WCAG 2.1 AA är ofta ett krav i offentlig upphandling.

**Affär**

* Var ärlig mot dig själv om differentieringen. Mentimeter är svenskt, välkänt och billigt i grundnivån. Konkurrera inte på bredd. Välj en nisch där de är svaga.

**Vad som är bra design**

* Den som röstar ska vara klar på under tio sekunder: skanna QR-koden, tryck och se att rösten registrerats. Gör en sak per skärm och använd stora tryckytor.
* Storbildsvyn ska fungera för läsaren längst bak: mycket stor text, hög kontrast och lite text. Testa på en riktig projektor, inte bara på din skärm.
* Resultaten ska kännas levande: mjukt animerade staplar och ett ordmoln som växer. Den känslan är en stor del av varför Mentimeter fungerar, och den är värd att lägga tid på.
* Presentatören ska känna kontroll: tydligt vad deltagarna ser just nu, kortkommandon och en presentatörsvy separat från storbilden.
* Snabb redigering: man ska kunna gå från tom presentation till första frågan på under en minut. Bra standardval är viktigare än många inställningar.
* Bekräftelse i stället för osäkerhet: visa "Din röst är registrerad" och "Väntar på nästa fråga" i stället för en tom skärm.
* Ingen inloggning för deltagare, aldrig. Varje extra steg kostar en stor andel av deltagarna.
