# Accessibility

Plenum is built to be used by everyone in the room: participants on their own phones (often with screen readers, zoom or switch access), presenters at a keyboard or a clicker, and people reading the big screen from the back row. This page states what Plenum aims for, how that is checked, what is known not to work yet, and gives a statement template that public-sector operators can fill in.

- [Conformance target](#conformance-target)
- [What is covered](#what-is-covered)
- [How it is tested](#how-it-is-tested)
- [Known limitations](#known-limitations)
- [Operator responsibilities](#operator-responsibilities)
- [Accessibility statement template (Swedish)](#tillgänglighetsredogörelse-mall-på-svenska)
- [Accessibility statement template (English)](#accessibility-statement-template-english)

## Conformance target

* **WCAG 2.1 level AA** for every view: participant, join and login pages, editor, presenter console, big screen, results, account and administration.
* **EN 301 549 v3.2.1**, chapter 9 (web content, which incorporates WCAG 2.1 AA) and the applicable parts of chapters 5 (generic requirements) and 11 (software, for the installable web app).
* This is the level required of public-sector websites and apps by the **EU Web Accessibility Directive** (Directive (EU) 2016/2102) and, in Sweden, by the **DOS law** (*lag (2018:1937) om tillgänglighet till digital offentlig service*), supervised by Myndigheten för digital förvaltning (**DIGG**). Norway (*likestillings- og diskrimineringsloven* with *forskrift om universell utforming av IKT-løsninger*, supervised by Digdir/Uutilsynet), Denmark (*webtilgængelighedsloven*, Digitaliseringsstyrelsen) and Finland (*laki digitaalisten palvelujen tarjoamisesta* 306/2019, see saavutettavuusvaatimukset.fi) implement the same directive with the same technical standard.

The status today is **partially compliant**: automated tests pass with no serious or critical violations, the design follows WCAG 2.1 AA ([DESIGN.md](DESIGN.md#accessibility-wcag-21-aa)), and an external audit is still open ([ROADMAP.md](ROADMAP.md), v0.2). The [known limitations](#known-limitations) are listed below.

## What is covered

The rules Plenum follows are described in [DESIGN.md](DESIGN.md#accessibility-wcag-21-aa). In short:

* semantic landmarks (`header`, `main`, `nav`, `footer`), headings in order, and a label for every control;
* full keyboard operation with a visible focus ring, including drag-free alternatives: arrow keys move pins and matrix items, rankings have up and down buttons;
* `aria-live` announcements for confirmations, new slides and result updates (throttled), and results as tables for screen readers;
* touch targets of at least 44 × 44 px and layouts from 320 px phones to 4K projectors, usable at 200 % zoom and 400 % reflow;
* **resize text (1.4.4) and reflow (1.4.10) on the phone:** a text size control in the participant view (80–200 %, labelled − / + / reset buttons, the new size announced in a live region, remembered on the device) on top of browser and pinch zoom; the layout uses `rem` units and container queries, so at 200 % text on a 320 px wide screen nothing scrolls sideways (checked on every slide type by the automated run); on wide screens the participant page widens and enlarges text and touch targets instead of staying a narrow column;
* **big screen zoom** in steps from 50 to 300 % for the back row (console buttons, `+` / `-` / `0`, the phone remote, and controls on the screen itself that appear on mouse movement or keyboard focus), announced to screen readers;
* every theme checked for 4.5:1 text contrast and 3:1 non-text contrast (`web/tests/color.test.ts`), plus a high-contrast theme and the Atkinson Hyperlegible font;
* **countdowns** on slides have a text alternative (`role="timer"` with "2:05 left" or "Time is up – voting is closed") and are announced politely at a few points (every five minutes on long countdowns, each minute in the last five, at 30, 10 and 5 seconds and at zero), never every second; the last-seconds pulse stops with reduced motion; time limits can be extended or turned off (see [Known limitations](#known-limitations));
* `prefers-reduced-motion` honoured, `lang` set for the UI and for presentation content, specific error messages linked to their fields;
* the UI in English, Swedish, Norwegian, Danish and Finnish; everything the audience sees (big screen, phones, embeds, shared results), including accessible names, tables and announcements, is in the presentation's language and marked with its `lang` (language of parts, 3.1.2), while the presenter's own controls stay in the presenter's language;
* sound (soundtracks and effects) is not meant to carry information on its own: every cue goes with something visible (a new slide, the countdown, the reveal). Phones are silent until the participant turns sound on; every device that plays sound has mute (which stops tracks) and a volume control independent of the system volume (1.4.2 Audio Control); spoken tracks can have a transcript shown next to the controls (1.2.1); the big screen asks for one click when the browser blocks autoplay, with the button focused.

## How it is tested

### Automated: axe-core in a real browser

`web/a11y/run.mjs` starts a real Plenum server with the built web app, drives it with Playwright (Chromium) and runs [axe-core](https://github.com/dequelabs/axe-core) with the WCAG 2.0/2.1 A and AA rule sets on:

| Area | Views checked |
|---|---|
| Public | join page (empty and with an error), login |
| Operator | dashboard and its *Templates*, *Slides → questions* and *Import file* dialogs; editor (poll, form and quiz slides selected); presenter console (first and last slide); results; account; administration |
| Big screen | multiple choice, word cloud, scale, quiz and Q&A slides |
| LMS (LTI 1.3) | *Admin → LMS (LTI)* and its platform form; the launch view's error, blocked-cookie, deep linking picker, unlinked and linked teacher states (server answers mocked); the results' grades panel with the course roster; the participant page of an LMS-only presentation |
| Zoom | the console's big screen zoom; the big screen at 200 % from the console and at 250 % with its own zoom controls; the participant with the text size panel open at 200 % on a 320 px phone and every main slide type at that size (plus a check that no slide scrolls sideways); every main slide type and the side-by-side results on a 1440 px wide participant screen |
| Progress meter | the editor's progress settings with every design selected (radio cards with previews and the themed phone preview); the meter on a phone in every design, at the top and the bottom; the big-screen meter; a self-paced survey with skip logic (estimated total); a self-paced phone offline past its read-ahead (the next question loads once back online) |
| Participant (phone viewport, touch) | the nickname dialog, then every slide type of the test deck: content, multiple choice (single and multi-select), image choice, word cloud, open text, scale, ranking, 100 points, number, slider, two-axis positioning (also with its sliders open), pin on image, form (all nine field kinds), yes/no, NPS, fill in the blanks, categorise, every quiz kind (also with a confidence rating), quadrant brainstorming, prediction and its reflection, before/after in both phases, best–worst, pairwise comparison, leaderboard and Q&A — plus the *answered* and *revealed* states, an answer waiting for the connection and one sent but not yet saved, and joining with a QR link, from an LMS course or with exam-mode sign-in |
| Presenting | follow-up dialog (with suggestions and errors), change code dialog, join QR on the console, big screen and phone remote, the grading queue, breakdowns on the console and big screen, the v0.7 slide types on the big screen and console, rehearsal (start dialog, console, big screen, phone banner, paused, end and summary) and the QR-only big screen |
| Q&A moderation | the console's moderation panel, the moderator view (replies, labels, assignment, follow-up list and its export formats) and the speaker view; Q&A before the event and after it |
| Results and sharing | results with more export formats and the report builder, breakdowns, analytics with two sessions, result links (list and dialog in several languages) and the recipients' page live, frozen, revoked, invalid and expired |
| Catalogue, scheduling and integrations | the catalogue page, item details and dialogs; the schedule dialog, upcoming starts, the countdown before a scheduled start and the unsubscribe page; **Use in…**, the integration set-up checks, the Google Slides import and the PowerPoint add-in's states; the themed confirmation dialog |
| Audience language | the big screen and a phone with a Finnish audience under an English interface |
| Countdown | the editor's countdown options on a question and on a content slide; a phone with a running and an expired countdown on a content slide; the big screen with a countdown on a content slide (a break) and on a question; the console with a countdown shown on phones only; a self-paced question with a running countdown and after the participant's time is up |
| Sound | the editor's slide sound and presentation sound settings, the presenter console's sound card, the big screen's enable-sound overlay and its sound controls with a transcript, and the phone's sound opt-in, sound on and muted-by-presenter states |
| Help | `?` on the dashboard and in the presenter console (the console's shortcuts first), every tab (shortcuts, tutorial, usage guide, FAQ, what's new) moved with the arrow keys at desktop size and by tapping at 320 px, with a check that nothing scrolls sideways at 320 px; a FAQ search with matches and one without (a `?` typed into it does not close the help); the user menu's entry and the Account card, with the focus back on the button after Escape |

Every view is checked in the light and (with `A11Y_THEME=dark`) the dark UI theme. Violations with impact **serious** or **critical** fail the run; *moderate* and *minor* ones are printed as warnings (`A11Y_FAIL_ON=moderate` makes those fail too).

```bash
cd web
npm run a11y                       # build the app and server, check every view (light theme)
A11Y_THEME=dark npm run a11y       # light and dark
A11Y_SCREENSHOTS=/tmp/shots npm run a11y:only   # reuse the last build, save a screenshot per view
A11Y_REPORT=a11y.json npm run a11y:only         # machine-readable report
PLENUM_URL=https://plenum.example.org PLENUM_EMAIL=… PLENUM_PASSWORD=… npm run a11y:only  # a running server
```

It needs Go (to build the server) and Chromium for Playwright (`npx playwright install --with-deps chromium`). The CI job *Accessibility* runs it on every push and uploads the JSON report ([TESTS.md](TESTS.md#accessibility-tests)).

The first run found and fixed these issues: keyboard focus could reach the hidden big-screen preview in the editor; the participant nickname dialog did not keep focus inside it; the Q&A upvote button's accessible name did not contain its visible count; dimmed wrong answers in quiz and number results fell below 4.5:1 contrast; the "Live" and "Active" badges were slightly below 4.5:1; and the presenter console lacked a `main` landmark.

Automated tools find roughly a third of accessibility problems. They complement, and do not replace, the manual checks below.

### Manual checks before each release

* **Keyboard only**: join, answer every question type, ask and upvote a question; present a whole deck with the keyboard and a clicker (see the shortcuts in [USAGE.md](USAGE.md#keyboard-shortcuts-presenter-console-and-big-screen)); build a deck in the editor.
* **Screen readers**: VoiceOver on iOS (Safari) and TalkBack on Android (Chrome) for participants; NVDA with Firefox and VoiceOver on macOS for the operator views. Check that new slides, confirmations and "voting closed" are announced once.
* **Zoom and reflow**: 200 % browser zoom and a 320 CSS px wide viewport without horizontal scrolling; text spacing overrides (WCAG 1.4.12).
* **Contrast and motion**: Windows high-contrast/forced colours, `prefers-reduced-motion`, each custom brand colour an operator configures.

## Known limitations

| Limitation | WCAG | Workaround / plan |
|---|---|---|
| A slide's own picture (the image of a content or question slide, and the image under *Pin on image*) has no text alternative field and is treated as decorative (`alt=""`). Option pictures have one, and it is required for image choice and for picture items in positioning, best–worst, pairwise and matching pairs. | 1.1.1 | Describe the slide picture in the slide text. A text alternative field for slide pictures is still open. |
| *Pin on image* asks where on a picture something is. Pins can be placed and moved with the keyboard, but the task itself depends on seeing the picture. | 1.1.1, 1.3.3 | Offer the same question as multiple choice when the audience may include blind participants. |
| Quiz questions have a time limit set by the presenter (5–300 s; graded free text up to 900 s). Live quizzes fall under WCAG's real-time exception, but short limits can exclude participants who need more time. | 2.2.1 | Use a generous time limit, or a multiple-choice slide with *reveal* instead of a timed quiz. |
| A slide [countdown](USAGE.md#countdown) (10 s–30 min) can close answers at zero, in presenter pace for everyone and in a self-paced survey for each participant. In presenter pace this is a live event (real-time exception), and the presenter can extend it at any time: **+30 s** (repeatable, up to 30 minutes), **Pause timer**, **Reset timer** or **Restart timer**, also after zero, which reopens voting, and **Open voting** after it closed. In a self-paced survey the participant cannot extend their own time while it runs. | 2.2.1 | Choose a generous time, or **At zero: Only show the clock** (answers stay open; the clock only informs), or no countdown at all. In a self-paced survey, a longer countdown, *Only show the clock* or no countdown, saved in the editor while the survey runs, applies at once to everyone, also to participants whose time had run out (their answers are accepted again). Phones say *Your time for this question is over* and let the participant continue. |
| The word cloud on the big screen is a visual layout. | 1.3.1 | Screen-reader users get the words and counts as a table; the presenter can also show results as a list. |
| Operators can set any brand colours and background images, and Plenum cannot check every combination. | 1.4.3, 1.4.11 | Check custom colours (see [operator responsibilities](#operator-responsibilities)); the built-in themes are tested. |
| Results exports (XLSX, CSV, Word, RTF, SVG, JPG) and documents generated from them have not been audited for accessibility; PDF reports declare their language but are not tagged (PDF/UA). | – | Use the results page with assistive technology; an audit is planned together with the external audit of the app. |
| Imported content (PowerPoint, spreadsheets, Markdown) keeps whatever structure the author gave it; Plenum cannot add missing alternative texts or fix unclear wording. | 1.1.1, 2.4.6 | Review imported slides in the editor before presenting. |
| Spoken audio has a transcript field but no synchronised captions. | 1.2.1 | Write the full transcript; for synchronised captions use a video with a WebVTT track instead. |
| No external audit yet. | all | On the roadmap since v0.2 and still open ([ROADMAP.md](ROADMAP.md)). |

Report problems via your operator's contact address or as an issue in the Plenum repository; please include the view, the device, the browser and the assistive technology you use.

## Operator responsibilities

Accessibility of a Plenum installation also depends on how it is run and what is presented:

* Keep the built-in themes, or check that custom `primary_color`, `accent_color` and background images keep 4.5:1 contrast for text.
* Write meaningful slide titles and options; describe information-carrying pictures in the slide text.
* Prefer generous quiz time limits and countdowns (or countdowns that only show the clock), extend them with **+30 s** when someone needs more time, and enable Q&A so participants can ask in writing.
* Publish an accessibility statement for your installation (below) and link it from your privacy or support page (`branding.support_url`).

## Tillgänglighetsredogörelse (mall på svenska)

Mallen följer DIGG:s rekommenderade struktur och EU-kommissionens förlaga (genomförandebeslut (EU) 2018/1523). Ersätt allt inom [hakparentes]. Publicera redogörelsen på en tillgänglig webbsida och länka till den från tjänsten.

---

### Tillgänglighetsredogörelse för [tjänstens namn, t.ex. Plenum på plenum.exempel.se]

[Organisationens namn] står bakom den här tjänsten. Vi vill att så många som möjligt ska kunna använda den. Det här dokumentet beskriver hur [tjänstens namn] uppfyller lagen om tillgänglighet till digital offentlig service, eventuella kända tillgänglighetsproblem och hur du kan rapportera brister till oss så att vi kan åtgärda dem.

#### Hur tillgänglig är tjänsten?

Vi vet att vissa delar av tjänsten inte är helt tillgängliga. Se avsnittet om innehåll som inte är tillgängligt nedan.

#### Vad kan du göra om du inte kan använda delar av tjänsten?

Om du behöver innehåll från [tjänstens namn] i ett alternativt format, till exempel frågorna i förväg som text, kan du kontakta oss:

* e-post: [tillganglighet@exempel.se]
* telefon: [000-000 00 00]

Vi svarar normalt inom [antal] arbetsdagar.

#### Rapportera brister i tjänstens tillgänglighet

Vi strävar hela tiden efter att förbättra tjänstens tillgänglighet. Om du upptäcker problem som inte beskrivs här, eller om du anser att vi inte uppfyller lagens krav, kontakta oss på [e-post eller formulär] så att vi får veta att problemet finns.

#### Tillsyn

Myndigheten för digital förvaltning (DIGG) har ansvaret för tillsyn av lagen om tillgänglighet till digital offentlig service. Om du inte är nöjd med hur vi hanterar dina synpunkter kan du kontakta DIGG och påtala det: [digg.se/tdosanmalan](https://www.digg.se/tdosanmalan).

#### Teknisk information om tjänstens tillgänglighet

Tjänsten är delvis förenlig med lagen om tillgänglighet till digital offentlig service, på grund av de brister som beskrivs nedan.

#### Innehåll som inte är tillgängligt

Det innehåll som beskrivs nedan är på ett eller annat sätt inte helt tillgängligt.

**Bristande förenlighet med lagkraven**

* Bilder på bilder och svarsalternativ saknar textalternativ och behandlas som dekoration. Information som bara finns i en bild når därför inte den som använder skärmläsare (WCAG 1.1.1). [Beskriv hur ni hanterar det, t.ex. att bildens innehåll alltid beskrivs i texten.]
* Frågetypen ”pin på bild” förutsätter att man kan se bilden, även om nålar kan placeras med tangentbordet (WCAG 1.1.1, 1.3.3).
* Tidsbegränsade quizfrågor och nedräkningar som stänger svaren kan vara svåra för den som behöver mer tid. Tidsgränsen sätts av presentatören, som under en presentation kan förlänga den eller välja att bara visa klockan; i en enkät i egen takt kan deltagaren inte själv förlänga tiden (WCAG 2.2.1).
* Exporterade resultatfiler (Excel, CSV) har inte granskats för tillgänglighet.
* [Lägg till brister som gäller er installation, t.ex. egna färger, logotyper eller innehåll.]

**Oskäligt betungande anpassning**

[Ange här om ni åberopar undantaget för oskäligt betungande anpassning för något innehåll, och motivera det. Ta annars bort avsnittet.]

**Innehållet omfattas inte av lagstiftningen**

* Direktsända presentationer som inte sparas, och innehåll som deltagare själva skickar in (fritextsvar och frågor), omfattas inte av lagen. [Anpassa efter er bedömning.]
* [Tredjepartsinnehåll som ni inte finansierar, utvecklar eller kontrollerar.]

#### Hur vi testat tjänsten

Leverantören av programvaran testar varje version automatiskt med axe-core mot WCAG 2.1 nivå AA i alla vyer, både med ljust och mörkt tema, och manuellt med tangentbord, skärmläsare och förstoring. [Vi har själva granskat installationen den [datum] genom [egen granskning / extern granskning av organisation].]

Senaste bedömningen gjordes den [datum].

Redogörelsen uppdaterades senast den [datum].

---

## Accessibility statement template (English)

This template follows the model accessibility statement of the European Commission (Implementing Decision (EU) 2018/1523). Replace everything in [square brackets]. In Sweden, publish the Swedish version above; elsewhere, adapt the enforcement section to your national supervisory body.

---

### Accessibility statement for [service name, e.g. Plenum at plenum.example.org]

[Organisation name] is committed to making [service name] accessible, in accordance with [national legislation transposing Directive (EU) 2016/2102, e.g. the Swedish Act (2018:1937) on accessibility to digital public services].

This accessibility statement applies to [service name and address].

#### Compliance status

[Service name] is **partially compliant** with EN 301 549 v3.2.1 and WCAG 2.1 level AA, due to the non-compliances listed below.

#### Non-accessible content

The content listed below is non-accessible for the following reasons.

**Non-compliance with the accessibility regulations**

* Pictures on slides and answer options have no text alternative and are treated as decorative, so information shown only in a picture is not available to screen-reader users (WCAG 1.1.1). [Describe your mitigation, e.g. picture content is always described in the slide text.]
* The "pin on image" question type depends on seeing the picture, although pins can be placed with the keyboard (WCAG 1.1.1, 1.3.3).
* Timed quiz questions and countdowns that close answers can be hard for people who need more time. The presenter sets the limit and can extend it while presenting, or only show the clock; in a self-paced survey participants cannot extend their own time (WCAG 2.2.1).
* Exported results files (Excel, CSV) have not been evaluated for accessibility.
* [Add issues specific to your installation, e.g. custom colours, logos or content.]

**Disproportionate burden**

[State any content for which you claim disproportionate burden, with your justification, or remove this section.]

**Content that is not within the scope of the applicable legislation**

* Live presentations that are not recorded, and content submitted by participants (free-text answers and questions). [Adapt to your assessment.]
* [Third-party content that is neither funded, developed nor controlled by you.]

#### Preparation of this accessibility statement

This statement was prepared on [date]. It was last reviewed on [date].

The software supplier tests every release automatically with axe-core against WCAG 2.1 AA on all views, in light and dark themes, and manually with keyboard, screen readers and magnification. [This installation was evaluated on [date] by [self-assessment / an external audit by organisation].]

#### Feedback and contact information

If you need content from [service name] in an accessible format, or notice accessibility problems, contact us:

* e-mail: [accessibility@example.org]
* phone: [+00 000 000 000]

We usually respond within [number] working days.

#### Enforcement procedure

If you are not satisfied with our response, you can contact the enforcement body: [in Sweden: Myndigheten för digital förvaltning (DIGG), www.digg.se/tdosanmalan; in Norway: Uutilsynet (Digdir); in Denmark: Digitaliseringsstyrelsen; in Finland: the national accessibility supervisor, see www.saavutettavuusvaatimukset.fi].

---
