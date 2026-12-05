// The organisation's template gallery (client side helpers).

/** Gallery categories; labels are translated as `gallery.cat.<name>`. */
export const templateCategories = ['education', 'event', 'icebreaker', 'meeting', 'other', 'quiz', 'retrospective', 'survey', 'training', 'workshop'];

export interface GalleryFilter {
  query: string;
  category: string;
  language: string;
}

/** The query string for GET /api/v1/gallery ("" when unfiltered). */
export function galleryQuery(f: GalleryFilter): string {
  const p = new URLSearchParams();
  const q = f.query.trim().slice(0, 100);
  if (q) p.set('q', q);
  if (f.category) p.set('category', f.category);
  if (f.language) p.set('language', f.language);
  const s = p.toString();
  return s ? '?' + s : '';
}
