# Picture library: origin and licence

The icons, clipart, avatars and animations in this directory were
drawn for Plenum by hand, as SVG written directly in a text editor (the
background pictures are described in their own section below):

- `icons.json`: the stroke paths of the 354 slide icons (24 × 24 view box,
  2 px round strokes, the style of the interface icons in
  `web/src/components/Icon.svelte`, some of whose paths it reuses).
- `clipart/*.svg`: the 101 flat illustrations (120 × 120 view box). Their
  colours are CSS custom properties with fallbacks
  (`fill="var(--art-1,#3b5bdb)"`) so they follow the presentation theme.
- `clipart.json`: names and search keywords in English, Swedish, Norwegian
  Bokmål, Danish and Finnish.
- `avatars/*.svg` and `avatars.json`: the 112 avatars (people, animals,
  characters and patterns), drawn like the clipart.
- `animations.json` and `anim/*.svg`: the 53 animations. Most move an icon
  or illustration of the library; `anim/` holds the few drawn for
  animation, whose top-level groups move one after another. The files are
  still pictures in the same SVG subset: the motion is added by
  `web/src/lib/artanim.ts` from a fixed table.
- `emoji.json`: 456 Unicode emoji by code point with names and keywords
  written for Plenum. Emoji are characters drawn by each viewer's own emoji
  font; no emoji artwork is included.

No third-party icon set, clipart, font outline or generated artwork was
copied, traced or adapted for this SVG artwork. It is part of Plenum and
is covered by the repository's licence (see `LICENSE` in the repository
root).

## Background pictures

- `backgrounds/abstract/` (50 pictures) and `backgrounds/photorealistic/`
  (150 pictures): PNG files of about 1672 × 941 pixels. They were added
  to the repository by its owner, who supplied them for use in Plenum;
  they are distributed with Plenum under the same terms as the rest of the
  repository. They are not drawn by hand like the SVG artwork above and
  are kept exactly as added.
- `backgrounds-web/`: WebP versions made from them by
  `scripts/backgrounds.py` (`make backgrounds`): `full/` at most 1920
  pixels wide, `thumb/` 400 pixels wide, and `sources.json` with the
  SHA-256 of every source and output and the encoder used. Only these are
  embedded in the binary.
- `backgrounds.json`: the manifest. The English name is derived from the
  file name; the names in Swedish, Norwegian Bokmål, Danish and Finnish,
  the search keywords and the categories were written for Plenum. The
  size, average colour, tone and brightness range are computed by the
  script.

## Rules for changes

- Ids are stable: presentations refer to items as `icon:<id>`,
  `clipart:<id>`, `anim:<id>`, `avatar:<id>`, `emoji:<code points>` and
  `bg:<id>`. Never rename or remove an item; add a new one instead. A
  background picture's id comes from its file name, so do not rename the
  files in `backgrounds/`.
- A new background picture: put the PNG in `backgrounds/abstract/` or
  `backgrounds/photorealistic/`, run `make backgrounds`, then fill in its
  category, names and keywords in `backgrounds.json` (the Go tests and
  `make backgrounds-check` fail until the manifest and the WebP files
  match the sources).
- Illustrations use only `svg`, `g`, `path`, `circle`, `ellipse`, `rect`,
  `line`, `polyline` and `polygon` with plain geometry, `fill`, `stroke`,
  `stroke-width` and `opacity`; every colour is `none` or
  `var(--art-…,#rrggbb)`, and a property has the same fallback everywhere.
  No text, transforms, gradients, filters, styles, links, images, scripts or
  external references. `internal/art` and `web/tests/artlib.test.ts` check
  this.
- Themed properties: `--art-1` (primary), `--art-2` (accent), `--art-3` and
  `--art-4` (third and fourth chart colour), `--art-muted` and `--art-soft`
  (a light tint of the primary). The others (`--art-dark`, `--art-skin`,
  `--art-leaf`, `--art-sun`, …) keep their fallback colour.
- Every item needs a name and keywords in all five languages.
- To review artwork, render contact sheets:
  `PLENUM_ART_SHEETS=/some/dir go test ./internal/art -run ContactSheet`.
