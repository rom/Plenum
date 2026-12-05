// The theme and language library pictures are previewed in, set by the
// editor for the picture pickers it contains (ImageField, option editors).

export const artContext = $state({ theme: 'light', font: '', primary: '', accent: '', lang: 'en' });

export function setArtContext(c: { theme?: string; font?: string; primary_color?: string; accent_color?: string; language?: string }) {
  artContext.theme = c.theme || 'light';
  artContext.font = c.font || '';
  artContext.primary = c.primary_color || '';
  artContext.accent = c.accent_color || '';
  artContext.lang = c.language || 'en';
}
