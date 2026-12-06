// Helpers for merged word cloud entries and open text themes. The merging
// and theme detection itself runs on the server (internal/wordgroup); these
// functions only shape the results for display.

import type { EntryView, TextTheme, WordCount } from './types';

export interface MergedGroup {
  text: string;
  count: number;
  /** The other spellings merged into `text`, most frequent first. */
  others: { text: string; count: number }[];
}

/** Words that absorbed other spellings, largest first. */
export function mergedGroups(words: WordCount[] | undefined): MergedGroup[] {
  const out: MergedGroup[] = [];
  for (const w of words ?? []) {
    const others = (w.variants ?? []).filter((v) => v.text !== w.text);
    if (others.length) out.push({ text: w.text, count: w.count, others });
  }
  return out.sort((a, b) => b.count - a.count || (a.text < b.text ? -1 : a.text > b.text ? 1 : 0));
}

export interface ThemeView {
  label: string;
  keywords: string[];
  count: number;
  samples: string[];
}

/**
 * Pairs each theme with up to `perTheme` of its answers. Answers are looked
 * up among `entries` (ids that are no longer shown are skipped). `other`
 * counts the shown, non-hidden answers that belong to no theme (a grouped
 * reply counts as many answers as it stands for).
 */
export function themeViews(themes: TextTheme[] | undefined, entries: EntryView[] | undefined, perTheme = 3): { themes: ThemeView[]; other: number } {
  const byID = new Map((entries ?? []).map((e) => [e.id, e]));
  const inTheme = new Set<string>();
  const views: ThemeView[] = [];
  for (const th of themes ?? []) {
    const samples: string[] = [];
    for (const id of th.ids ?? []) {
      inTheme.add(id);
      const e = byID.get(id);
      if (e && samples.length < perTheme) samples.push(e.body);
    }
    views.push({ label: th.label, keywords: th.keywords ?? [], count: th.count, samples });
  }
  let other = 0;
  for (const e of entries ?? []) if (e.status !== 'hidden' && !inTheme.has(e.id)) other += Math.max(1, e.count ?? 1);
  return { themes: views, other };
}

export type ReportFormat = 'csv' | 'xlsx' | 'pdf' | 'pptx' | 'md' | 'docx' | 'rtf' | 'svg' | 'jpg';

/** Download formats offered on the results page, in display order. */
export const reportFormats: { format: ReportFormat; label: string }[] = [
  { format: 'pdf', label: 'results.exportPDF' },
  { format: 'pptx', label: 'results.exportPPTX' },
  { format: 'md', label: 'results.exportMD' },
  { format: 'csv', label: 'results.exportCSV' },
  { format: 'xlsx', label: 'results.exportXLSX' },
];

/** Further formats of the results export, under "More formats". */
export const moreReportFormats: ReportFormat[] = ['docx', 'rtf', 'svg', 'jpg'];

export function exportURL(id: string, format: ReportFormat): string {
  return `/api/v1/presentations/${encodeURIComponent(id)}/results/export/${format}`;
}
