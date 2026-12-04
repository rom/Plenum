// Export formats offered next to every download (see
// internal/export/doc.go). Table exports (CSV/Excel) also come as a
// document (PDF, Word, RTF) or as pictures (SVG, JPG: one per slide or
// table page, several in a ZIP file).

/** Document and picture formats every table export also offers. */
export const extraFormats = ['pdf', 'docx', 'rtf', 'svg', 'jpg'] as const;
export type ExtraFormat = (typeof extraFormats)[number];

/** Formats of a slide-content export (the deck as a document). */
export const contentFormats = ['pdf', 'pptx', 'docx', 'rtf', 'svg', 'jpg'] as const;

/** Formats of a table export: the spreadsheet formats plus extraFormats. */
export type TableFormat = 'csv' | 'xlsx' | ExtraFormat;

/** i18n key of a format's label. */
export function formatLabel(f: string): string {
  return 'export.fmt.' + f;
}

/** Picture formats: several pages download as a ZIP file. */
export function isImageFormat(f: string): boolean {
  return f === 'svg' || f === 'jpg';
}

/** Adds or replaces the format query parameter of a URL. */
export function withFormat(url: string, format: string): string {
  const [path, query = ''] = url.split('?', 2);
  const q = new URLSearchParams(query);
  q.set('format', format);
  return `${path}?${q.toString()}`;
}
