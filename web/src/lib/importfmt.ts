// Helpers for the dashboard's import dialog: which formats exist, which
// files each accepts, and how to tell YAML, JSON and Markdown documents
// apart.

export type ImportFormat = 'document' | 'csv' | 'kahoot' | 'mentimeter';

export const importFormats: ImportFormat[] = ['document', 'csv', 'kahoot', 'mentimeter'];

/** File types offered by the file picker for each format. */
export function acceptFor(format: ImportFormat): string {
  switch (format) {
    case 'document':
      return '.yaml,.yml,.json,.md,.markdown,application/json,application/yaml,text/yaml,text/markdown';
    case 'csv':
      return '.csv,.tsv,.txt,.xlsx,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';
    default:
      return '.xlsx,.csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv';
  }
}

/** The Content-Type to send for a Plenum document (YAML, JSON or Markdown). */
export function documentType(text: string, fileName = ''): string {
  const name = fileName.toLowerCase();
  if (name.endsWith('.json')) return 'application/json';
  if (name.endsWith('.md') || name.endsWith('.markdown')) return 'text/markdown';
  if (name.endsWith('.yaml') || name.endsWith('.yml')) return 'application/yaml';
  const s = text.replace(/^\uFEFF/, '').trim();
  if (s.startsWith('{')) return 'application/json';
  // YAML exports start with "title:" (after optional comments); Markdown
  // has "# " headings and no top-level "title:" key.
  if (/^#{1,2} \S/m.test(s) && (!/^title:/m.test(s) || s.startsWith('---'))) return 'text/markdown';
  return 'application/yaml';
}

/** A presentation title suggested by an uploaded file's name. */
export function titleFromFileName(name: string): string {
  const base = name.replace(/^.*[\\/]/, '').replace(/\.[A-Za-z0-9]{1,8}$/, '');
  return base.replace(/[_]+/g, ' ').replace(/\s+/g, ' ').trim().slice(0, 120);
}

/** Whether a file picked in the slide converter is text (an outline). */
export function isTextFile(name: string): boolean {
  return /\.(md|markdown|txt)$/i.test(name);
}

/** Whether bytes look like a zip archive (.pptx or .xlsx). */
export function isZip(bytes: Uint8Array): boolean {
  return bytes.length >= 4 && bytes[0] === 0x50 && bytes[1] === 0x4b && bytes[2] === 0x03 && bytes[3] === 0x04;
}

export interface ImportIssue {
  row?: number;
  sheet?: string;
  column?: string;
  message: string;
}

/** Where an issue is, e.g. "By Question, row 4, correct". */
export function issueWhere(i: ImportIssue, rowLabel: (n: number) => string): string {
  const parts: string[] = [];
  if (i.sheet) parts.push(i.sheet);
  if (i.row) parts.push(rowLabel(i.row));
  if (i.column) parts.push(i.column);
  return parts.join(', ');
}
