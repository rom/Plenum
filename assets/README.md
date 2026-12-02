# Plenum brand assets

| File | Use |
|---|---|
| `logo.svg` | Primary logo (mark + wordmark) on light backgrounds |
| `logo-dark.svg` | Logo for dark backgrounds (lighter indigo, light wordmark) |
| `logo-mark.svg` | Symbol only — app icons, avatars, tight spaces |
| `favicon.svg`, `favicon.ico` (16/32/48) | Browser tab icons |
| `apple-touch-icon.png` (180) | iOS home screen |
| `icon-192.png`, `icon-512.png` | PWA manifest icons |
| `icon-maskable-512.png` | Android adaptive icon (mark inside the 80% safe zone) |

Copies used by the web app live in `web/public/`.

## Concept
A speech bubble — the voice of the room — holding a small live bar chart.
The tallest bar is still "rising" (translucent) with a coral dot on top: the
moment a result comes in. Plenary + conversation + live data.

## Colours
| Name | Hex | Use |
|---|---|---|
| Plenum Indigo | `#5B5BF7` | Mark, primary actions |
| Indigo (dark bg) | `#7C7CFF` | Mark on dark backgrounds |
| Live Coral | `#FF7A59` | The "live" dot, accents — never for body text |
| Ink | `#14142B` | Wordmark on light |
| Snow | `#F4F4FB` | Wordmark on dark |

## Clear space and size
* Keep clear space around the logo equal to the height of the coral dot ×2
  (≈ 1/6 of the mark height) on all sides.
* Minimum size: mark 16 px (favicon), full logo 96 px wide.
* Don't recolour the coral dot, rotate, stretch, add shadows or place the
  light logo on busy photos — use `logo-dark.svg` or the mark on a solid tile.

## Typography
The wordmark is set in Inter Bold (−1 letter spacing). The SVG uses live
text with a system-font fallback; convert to outlines if you need pixel-exact
reproduction in print.

Regenerate PNG renders with `cd assets && node ../scripts/render-assets.js`
