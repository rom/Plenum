// Turns a validated theme config into CSS custom properties. The server
// validates every value against strict allow-lists (no CSS injection).

export interface Theme {
  background: { type: string; color?: string; gradient?: string[]; angle?: number; image?: string; overlay?: number; pattern?: string; blur?: number };
  text_color: string;
  muted_color?: string;
  primary: string;
  accent: string;
  palette: string[];
  font_heading: string;
  font_body: string;
  font_url?: string;
  font_url_body?: string;
  frame: string;
  layout: string;
  radius: number;
  logo?: string;
  logo_position?: string;
  animation: string;
  join_bar: string;
  card_color?: string;
  dark: boolean;
}

export const fallbackTheme: Theme = {
  background: { type: 'mesh', gradient: ['#1B1446', '#3B22A8', '#8E2A5E'], angle: 140, pattern: 'none' },
  text_color: '#FFFFFF', muted_color: '#D9D4FF', primary: '#A897FF', accent: '#FF8AB3',
  palette: ['#7C5CFF', '#FF5C8A', '#22C3A6', '#FFB443', '#3BA5FF', '#B86BFF', '#FF7A45', '#5AD17A'],
  font_heading: 'Inter', font_body: 'Inter', frame: 'glass', layout: 'center', radius: 20,
  animation: 'lively', join_bar: 'top', dark: true,
};

const loadedFonts = new Set<string>();

function fontFamily(name: string, url: string | undefined, slot: string): string {
  const base = `"${name || 'Inter'}", "Inter Variable", Inter, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif`;
  if (!url) return base;
  const fam = 'PlenumCustom' + slot;
  const key = fam + url;
  if (!loadedFonts.has(key) && 'FontFace' in window) {
    loadedFonts.add(key);
    const ff = new FontFace(fam, `url(${url})`, { display: 'swap' });
    ff.load().then((f) => (document as any).fonts.add(f)).catch(() => loadedFonts.delete(key));
  }
  return `"${fam}", ${base}`;
}

function patternLayer(p: string | undefined, dark: boolean): string {
  const ink = dark ? 'rgba(255,255,255,0.07)' : 'rgba(20,16,60,0.07)';
  switch (p) {
    case 'dots':
      return `radial-gradient(${ink} 1.5px, transparent 1.6px) 0 0/26px 26px`;
    case 'grid':
      return `linear-gradient(${ink} 1px, transparent 1px) 0 0/40px 40px, linear-gradient(90deg, ${ink} 1px, transparent 1px) 0 0/40px 40px`;
    case 'waves':
      return `repeating-radial-gradient(circle at 0 100%, transparent 0 38px, ${ink} 39px 40px)`;
    case 'confetti':
      return `radial-gradient(circle at 12% 18%, rgba(255,92,138,.25) 0 5px, transparent 6px), radial-gradient(circle at 78% 12%, rgba(59,165,255,.25) 0 4px, transparent 5px), radial-gradient(circle at 88% 70%, rgba(255,180,67,.3) 0 6px, transparent 7px), radial-gradient(circle at 22% 82%, rgba(34,195,166,.25) 0 5px, transparent 6px), radial-gradient(circle at 52% 40%, rgba(124,92,255,.18) 0 4px, transparent 5px)`;
    case 'noise':
      return `repeating-conic-gradient(${ink} 0 0.0004turn, transparent 0 0.0012turn)`;
  }
  return '';
}

export function backgroundCSS(t: Theme): string {
  const b = t.background;
  const pattern = patternLayer(b.pattern, t.dark);
  const layers: string[] = [];
  if (pattern) layers.push(pattern);
  const g = b.gradient && b.gradient.length ? b.gradient : [b.color || '#000000'];
  switch (b.type) {
    case 'gradient':
      layers.push(`linear-gradient(${b.angle ?? 135}deg, ${g.length > 1 ? g.join(', ') : g[0] + ', ' + g[0]})`);
      break;
    case 'mesh': {
      const [a, c = a, d = c] = g;
      layers.push(`radial-gradient(at 15% 20%, ${c} 0, transparent 55%)`, `radial-gradient(at 85% 80%, ${d} 0, transparent 55%)`, `linear-gradient(${b.angle ?? 135}deg, ${a}, ${a})`);
      break;
    }
    case 'image':
      if (b.image) {
        const o = b.overlay ?? 0.35;
        const shade = t.dark ? `rgba(0,0,0,${o})` : `rgba(255,255,255,${o})`;
        layers.push(`linear-gradient(${shade}, ${shade})`, `url("${b.image}") center/cover no-repeat`);
      }
      layers.push(b.color || (t.dark ? '#111' : '#fff'));
      break;
    default:
      layers.push(b.color || '#ffffff');
  }
  return layers.join(', ');
}

/** CSS custom properties for a theme, as an inline style string. */
export function themeVars(t: Theme | null | undefined): string {
  const th = t || fallbackTheme;
  const vars: Record<string, string> = {
    '--t-bg': backgroundCSS(th),
    '--t-text': th.text_color,
    '--t-muted': th.muted_color || th.text_color,
    '--t-primary': th.primary,
    '--t-accent': th.accent,
    '--t-card': th.card_color || (th.dark ? 'rgba(255,255,255,0.08)' : 'rgba(255,255,255,0.85)'),
    '--t-radius': (th.radius ?? 16) + 'px',
    '--t-font-heading': fontFamily(th.font_heading, th.font_url, 'H'),
    '--t-font-body': fontFamily(th.font_body, th.font_url_body || th.font_url, 'B'),
    '--t-on-primary': readableOn(th.primary),
  };
  th.palette.forEach((c, i) => (vars['--c' + i] = c));
  return Object.entries(vars).map(([k, v]) => `${k}:${v}`).join(';');
}

export function hexToRgb(hex: string): [number, number, number] {
  const h = hex.replace('#', '').slice(0, 6);
  return [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16)];
}

/** WCAG relative luminance. */
export function luminance(hex: string): number {
  const ch = hexToRgb(hex).map((v) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2];
}

export function contrast(a: string, b: string): number {
  const [l1, l2] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (l1 + 0.05) / (l2 + 0.05);
}

/** Black or white, whichever reads better on the given colour. */
export function readableOn(bg: string): string {
  return contrast(bg, '#000000') >= contrast(bg, '#FFFFFF') ? '#0B0B14' : '#FFFFFF';
}

export function paletteColor(t: Theme | null | undefined, i: number): string {
  const p = (t || fallbackTheme).palette;
  return p[i % p.length];
}
