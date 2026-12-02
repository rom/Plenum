// Presentation fonts. Every font is self-hosted from an OFL-licensed
// @fontsource package; scripts/gen-fonts.mjs turns this list into
// src/fonts.css with only the Latin and Latin Extended subsets (enough for
// å ä ö æ ø and Finnish). Each @font-face carries a unicode-range, so a
// browser only downloads a font file when text in that font is rendered.
//
// The ids are stored in presentations and must match model.Fonts in Go.

export type FontCategory = 'sans' | 'serif' | 'display' | 'handwriting' | 'mono' | 'legible';

export interface FontDef {
  /** Stable id stored in presentation settings. */
  id: string;
  /** Human-readable name (a proper noun, not translated). */
  name: string;
  category: FontCategory;
  /** CSS font-family stack. */
  stack: string;
  /** npm package and the CSS files (all subsets) to extract Latin faces from. */
  pkg?: string;
  css?: string[];
}

export const fontCategories: FontCategory[] = ['sans', 'serif', 'display', 'handwriting', 'mono', 'legible'];

const SANS = "system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif";
const SERIF = "Georgia, 'Times New Roman', serif";
const MONO = "ui-monospace, 'SF Mono', Menlo, Consolas, monospace";

export const fonts: FontDef[] = [
  { id: 'inter', name: 'Inter', category: 'sans', stack: `'Inter Variable', 'Inter', ${SANS}`, pkg: '@fontsource-variable/inter', css: ['wght.css'] },
  { id: 'atkinson', name: 'Atkinson Hyperlegible', category: 'legible', stack: `'Atkinson Hyperlegible', ${SANS}`, pkg: '@fontsource/atkinson-hyperlegible', css: ['400.css', '700.css'] },
  { id: 'fraunces', name: 'Fraunces', category: 'serif', stack: `'Fraunces Variable', ${SERIF}`, pkg: '@fontsource-variable/fraunces', css: ['wght.css'] },
  { id: 'space', name: 'Space Grotesk', category: 'sans', stack: `'Space Grotesk Variable', ${SANS}`, pkg: '@fontsource-variable/space-grotesk', css: ['wght.css'] },
  { id: 'system', name: 'System UI', category: 'sans', stack: `system-ui, -apple-system, 'Segoe UI', Roboto, Ubuntu, sans-serif` },
  { id: 'mono', name: 'JetBrains Mono', category: 'mono', stack: `'JetBrains Mono', ${MONO}`, pkg: '@fontsource/jetbrains-mono', css: ['400.css', '700.css'] },
  { id: 'montserrat', name: 'Montserrat', category: 'sans', stack: `'Montserrat Variable', ${SANS}`, pkg: '@fontsource-variable/montserrat', css: ['wght.css'] },
  { id: 'nunito', name: 'Nunito', category: 'sans', stack: `'Nunito Variable', ${SANS}`, pkg: '@fontsource-variable/nunito', css: ['wght.css'] },
  { id: 'raleway', name: 'Raleway', category: 'sans', stack: `'Raleway Variable', ${SANS}`, pkg: '@fontsource-variable/raleway', css: ['wght.css'] },
  { id: 'plex', name: 'IBM Plex Sans', category: 'sans', stack: `'IBM Plex Sans Variable', ${SANS}`, pkg: '@fontsource-variable/ibm-plex-sans', css: ['wght.css'] },
  { id: 'outfit', name: 'Outfit', category: 'sans', stack: `'Outfit Variable', ${SANS}`, pkg: '@fontsource-variable/outfit', css: ['wght.css'] },
  { id: 'worksans', name: 'Work Sans', category: 'sans', stack: `'Work Sans Variable', ${SANS}`, pkg: '@fontsource-variable/work-sans', css: ['wght.css'] },
  { id: 'lora', name: 'Lora', category: 'serif', stack: `'Lora Variable', ${SERIF}`, pkg: '@fontsource-variable/lora', css: ['wght.css'] },
  { id: 'playfair', name: 'Playfair Display', category: 'serif', stack: `'Playfair Display Variable', ${SERIF}`, pkg: '@fontsource-variable/playfair-display', css: ['wght.css'] },
  { id: 'sourceserif', name: 'Source Serif 4', category: 'serif', stack: `'Source Serif 4 Variable', ${SERIF}`, pkg: '@fontsource-variable/source-serif-4', css: ['wght.css'] },
  { id: 'garamond', name: 'EB Garamond', category: 'serif', stack: `'EB Garamond Variable', 'Garamond', ${SERIF}`, pkg: '@fontsource-variable/eb-garamond', css: ['wght.css'] },
  { id: 'oswald', name: 'Oswald', category: 'display', stack: `'Oswald Variable', 'Arial Narrow', ${SANS}`, pkg: '@fontsource-variable/oswald', css: ['wght.css'] },
  { id: 'orbitron', name: 'Orbitron', category: 'display', stack: `'Orbitron Variable', ${SANS}`, pkg: '@fontsource-variable/orbitron', css: ['wght.css'] },
  { id: 'caveat', name: 'Caveat', category: 'handwriting', stack: `'Caveat Variable', 'Segoe Print', 'Bradley Hand', cursive`, pkg: '@fontsource-variable/caveat', css: ['wght.css'] },
  { id: 'plexmono', name: 'IBM Plex Mono', category: 'mono', stack: `'IBM Plex Mono', ${MONO}`, pkg: '@fontsource/ibm-plex-mono', css: ['400.css', '700.css'] },
  { id: 'lexend', name: 'Lexend', category: 'legible', stack: `'Lexend Variable', ${SANS}`, pkg: '@fontsource-variable/lexend', css: ['wght.css'] },
];

export const fontIds = fonts.map((f) => f.id);

export function fontById(id: string | undefined): FontDef {
  return fonts.find((f) => f.id === id) ?? fonts[0];
}

/** Fonts grouped by category, in category order, skipping empty groups. */
export function fontsByCategory(list: FontDef[] = fonts): { category: FontCategory; fonts: FontDef[] }[] {
  return fontCategories.map((category) => ({ category, fonts: list.filter((f) => f.category === category) })).filter((g) => g.fonts.length > 0);
}

/** Keeps only the Latin and Latin Extended @font-face blocks of a fontsource
 *  CSS file, drops legacy .woff sources and rewrites file URLs to `prefix`. */
export function latinFaces(css: string, prefix: string): string[] {
  const out: string[] = [];
  for (const m of css.matchAll(/\/\*\s*([\w-]+)\s*\*\/\s*(@font-face\s*\{[^}]*\})/g)) {
    if (!/-latin(-ext)?-(wght|\d+)-normal$/.test(m[1])) continue;
    let face = m[2]
      .replace(/,\s*url\([^)]*\.woff\)\s*format\('woff'\)/g, '')
      .replace(/url\(\.\/files\//g, `url(${prefix}/files/`);
    if (!/unicode-range/.test(face)) continue;
    face = face.replace(/\n\s*/g, ' ').replace(/\s+\}/, ' }');
    out.push(face);
  }
  return out;
}
