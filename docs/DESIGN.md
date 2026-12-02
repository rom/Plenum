# Plenum Design

Product and interaction design: principles, the three (four) views, visual
language, motion, accessibility and internationalisation. Engineering design
is in [ARCHITECTURE.md](ARCHITECTURE.md).

## Contents

1. [Design principles](#design-principles)
2. [Views](#views)
3. [Participant flow](#participant-flow)
4. [Presenter experience](#presenter-experience)
5. [Editor](#editor)
6. [Visual language](#visual-language)
7. [Motion: results that feel alive](#motion-results-that-feel-alive)
8. [Themes and branding](#themes-and-branding)
9. [Accessibility (WCAG 2.1 AA)](#accessibility-wcag-21-aa)
10. [Internationalisation](#internationalisation)
11. [Logo and favicon](#logo-and-favicon)
12. [Microcopy guidelines](#microcopy-guidelines)

## Design principles

| # | Principle | In practice |
|---|---|---|
| DP-1 | Done in under ten seconds | Scan → question is already on screen → one tap → green check. No splash, no name prompt (unless a quiz asks for one) |
| DP-2 | Readable from the back row | Titles at 7–14 % of screen height, high-contrast themes, few words, numbers in tabular figures |
| DP-3 | Results feel alive | Spring-eased bars, a word cloud that grows and re-flows, dots that pop in, counters that tick up |
| DP-4 | The presenter is in control | Separate presenter cockpit; "Audience sees" preview; badges for hidden results / closed voting / blank screen; keyboard and clicker shortcuts |
| DP-5 | First question in under a minute | New deck starts with a poll and the cursor in the question field; 3 empty options; autosave |
| DP-6 | Confirmation, not uncertainty | "Your vote is registered", "Waiting for the next question…", "Reconnecting…", "We'll send your answer when you're back online" |
| DP-7 | Never a login for participants | Device token issued silently |

## Views

| View | URL | Device | Purpose |
|---|---|---|---|
| Join / home | `/`, `/<code>` | Phone | Type the code; big numeric keypad input |
| Participant | `/j/<code>` | Phone, tablet, laptop | One question at a time |
| Editor | `/app/edit/<id>` | Laptop | Build and preview slides |
| Presenter | `/app/present/<session>` | Laptop | Controls, notes, moderation, what the audience sees |
| Big screen | `/app/screen/<session>` | Projector / shared window | Audience-facing display, fullscreen (`F`) |
| Results | `/app/results/<session>` | Laptop | Charts per slide, CSV/Excel export, turn answers into slides |

Working with other tools (NH-9): open the big screen in its own window and
put it on the projector or share it in Teams/Zoom; keep PowerPoint in another
window; the presenter view or a clicker drives both.

## Participant flow

```
QR / code ─▶ joining… (≤1 RTT) ─▶ question ─tap─▶ ✓ registered ─▶ waiting ─▶ next question
                                       │                    ▲
                                       └─ offline ─▶ queued ─┘ (sent automatically)
```

- One card per screen, 16 px minimum text, 60 px option buttons, letters A/B/C
  plus colour (never colour alone).
- Single-choice polls submit on tap; multi-select, scales, ranking and forms
  have one large Submit button at the end.
- Ranking: drag on touch/desktop **and** up/down buttons with live
  announcements for keyboard and screen-reader users.
- After answering: a green check animates in, then "Waiting for the next
  question…". If the presenter shows results on phones, a compact chart appears.
- Quiz: countdown ring; after the reveal: 🎉 "Correct! +850 points" or 😅 "Not quite".
- Ended: 🎉 "Thanks for taking part!" — never a blank page.
- Reconnecting banner is small and amber; it never blocks answering.

## Presenter experience

- **Top bar:** title, live badge, join host + code (click to copy link), participants and online count, shortcuts, *Open audience screen*, *End session*.
- **Stage preview:** exactly what the big screen renders, always with results visible to the presenter, plus badges when results are hidden from the room.
- **Controls:** previous, next (primary), show/hide results (R), close/open voting (L), reveal answer (C, quiz), reset (confirm), blank (B), join overlay (J).
- **Side panel:** speaker notes, Q&A moderation queue (approve / hide / mark answered / restore), QR card.
- **Slide strip:** every slide with live response counters; click to jump.

## Editor

Three columns (collapsing to one on small screens): slide list → live preview →
settings. The preview uses the real slide renderer with deterministic sample
results, so presenters see the final look while typing. The type picker shows
the ten types with icon, name and one-line description. Settings follow the
"good defaults" rule: only the question and options are visible by default;
image/video and result-visibility options are in collapsible sections.

## Visual language

- **Typeface:** Inter Variable (bundled, no external font CDN), with system fallbacks; Atkinson Hyperlegible in the high-contrast theme.
- **App chrome:** violet brand `#5B3DF5`, accent `#E0336E`, ink `#16133A` on `#F7F7FB`; 14 px radius cards; pill buttons ≥ 44 px.
- **Slide stage:** themed via CSS custom properties; sizes in container-query units (`cqh`/`cqw`) so the same slide scales from 240 px thumbnails (rendered at 1280×720 and scaled) to 4K projectors.
- **Charts:** horizontal bars by default (long labels stay readable), columns, donut, pie, dots (one dot per vote), word cloud/tags/bubbles, scale tracks with distribution and mean marker, ranking with animated reordering, idea wall, Q&A list, leaderboard with medals.
- **Icons:** a small in-house stroke icon set on a 24 px grid.

## Motion: results that feel alive

| Element | Motion |
|---|---|
| Bars | Width/height transitions with a slight overshoot spring (0.9 s) |
| Numbers | Tweened counters (0.7 s, cubic-out) |
| Word cloud | Deterministic spiral layout; new words scale in, existing words glide to new positions and sizes |
| Ranking & Q&A | FLIP re-ordering animations |
| Text wall | New notes pop in, old ones fly out |
| Dots | Each vote pops in with a stagger |
| Slide change | Content rises in (520 ms) on the big screen |
| Reactions | Emoji float up from the bottom |

Animation intensity is a theme property (`lively`, `smooth`, `calm`, `none`),
and all motion is disabled for `prefers-reduced-motion` or the account's
"Reduce motion" switch.

## Themes and branding

25 built-in themes: Aurora, Light, Dark, Spring, Summer, Autumn, Winter, Sky,
Rainbow, Camouflage, Ocean, Forest, Sunset, Desert, Nordic, Candy, Pastel,
Lavender, Coffee, Retro, Neon, Classroom, Corporate, Monochrome, High contrast.
Each defines background (solid, gradient, mesh or image + overlay, with
optional dots/grid/waves/confetti/noise pattern), text and muted colours,
primary/accent, an 8-colour chart palette, heading/body fonts, frame (card,
glass, outline, polaroid, neon, rounded, none), layout, corner radius,
animation level and join-bar position. Custom themes add uploaded fonts,
logos and background images. The theme designer previews live and warns when
text contrast drops below 4.5:1.

## Accessibility (WCAG 2.1 AA)

| Criterion | Implementation |
|---|---|
| 1.1.1 Non-text content | Charts have screen-reader lists/tables; decorative SVGs are `aria-hidden`; QR codes have labels |
| 1.3.1 Info and relationships | Native form controls, `fieldset`/`legend` for scales and forms, labelled inputs |
| 1.4.1 Use of colour | Options carry letters and labels, quiz answers a check icon |
| 1.4.3 Contrast (minimum) | Every built-in theme's text ≥ 4.5:1 against every background stop (unit-tested); designer warns for custom themes |
| 1.4.4 / 1.4.10 Resize & reflow | Fluid layouts down to 320 px; no fixed heights for text |
| 2.1.1 Keyboard | Everything operable by keyboard, including ranking (buttons) and presenter shortcuts |
| 2.2.2 Pause, stop, hide | Reduced-motion support; no auto-advancing content |
| 2.4.1 Bypass blocks | Skip link in the app shell |
| 2.4.7 Focus visible | 3 px focus ring on all interactive elements |
| 2.5.5 Target size (AAA, adopted) | ≥ 44 px touch targets |
| 3.1.1 / 3.1.2 Language | `<html lang>` follows the selected language |
| 3.3.1 / 3.3.2 Errors & labels | Inline error text with `role="alert"`, required markers |
| 4.1.3 Status messages | `aria-live` for vote confirmations, results, toasts and connection state |

Manual checks before each release: VoiceOver (iOS), TalkBack (Android), NVDA
(Windows), keyboard-only presenter run-through, 200 % zoom, and a real
projector in a lit room (DP-2).

## Internationalisation

- Languages: English, Svenska, Norsk (bokmål), Dansk, Suomi. Detection from the browser, overridable per device; the presenter can set a participant language per presentation.
- Dictionaries are flat key → string maps with `{placeholder}` interpolation and `.one`/`.other` plural keys; a test enforces identical key sets and placeholders across languages.
- Numbers and dates use `Intl` with the active locale.
- Audience text (word clouds, Q&A) is stored as typed; normalisation is Unicode-aware (Nordic letters, emoji, zero-width joiners).

## Logo and favicon

The mark is a speech bubble whose interior holds three rising bars — voices
turning into results — in a violet→pink gradient. Files in `assets/`:
`logo.svg` (wordmark, light backgrounds), `logo-dark.svg`, `logo-mark.svg`,
`logo-512.png`; web icons in `web/public/`: `favicon.svg`, `favicon.ico`
(16–256 px), `apple-touch-icon.png`, `icon-192.png`, `icon-512.png`,
`manifest.webmanifest`.

## Microcopy guidelines

- Talk to the participant as "you", short and warm: "You're in!", "Your vote is registered".
- Name the next step in every state ("Waiting for the next question…").
- Errors say what happened and what to do ("No connection — we'll send your answer as soon as you're back online").
- Never blame the user; never show technical codes to participants.
