// WCAG colour maths for branding overrides: when a presentation sets its own
// primary colour we pick black or white text on it, whichever contrasts more.

export function parseHex(c: string): [number, number, number] | null {
  const m = /^#([0-9a-f]{6}|[0-9a-f]{3})$/i.exec((c ?? '').trim());
  if (!m) return null;
  let h = m[1];
  if (h.length === 3) h = h.split('').map((x) => x + x).join('');
  const v = parseInt(h, 16);
  return [(v >> 16) & 255, (v >> 8) & 255, v & 255];
}

const ch = (v: number) => {
  const c = v / 255;
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
};

export function luminance(c: string): number | null {
  const rgb = parseHex(c);
  if (!rgb) return null;
  return 0.2126 * ch(rgb[0]) + 0.7152 * ch(rgb[1]) + 0.0722 * ch(rgb[2]);
}

export function contrast(a: string, b: string): number | null {
  const la = luminance(a);
  const lb = luminance(b);
  if (la === null || lb === null) return null;
  const [hi, lo] = la > lb ? [la, lb] : [lb, la];
  return (hi + 0.05) / (lo + 0.05);
}

export function readableOn(bg: string): '#000000' | '#FFFFFF' {
  const w = contrast(bg, '#FFFFFF') ?? 0;
  const k = contrast(bg, '#000000') ?? 0;
  return k >= w ? '#000000' : '#FFFFFF';
}

/** CSS custom properties for a presentation's branding overrides. */
export function brandingVars(primary?: string, accent?: string): Record<string, string> {
  const out: Record<string, string> = {};
  if (primary && parseHex(primary)) {
    out['--primary'] = primary;
    out['--on-primary'] = readableOn(primary);
    out['--chart-1'] = primary;
  }
  if (accent && parseHex(accent)) {
    out['--accent'] = accent;
    out['--chart-2'] = accent;
  }
  return out;
}

export function styleString(vars: Record<string, string>): string {
  return Object.entries(vars)
    .map(([k, v]) => `${k}:${v}`)
    .join(';');
}
