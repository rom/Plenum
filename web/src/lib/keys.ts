// Presenter keyboard shortcuts.

export type ShortcutAction =
  | 'next'
  | 'prev'
  | 'toggle_results'
  | 'hide_results'
  | 'toggle_lock'
  | 'fullscreen'
  | 'toggle_qa'
  | 'help'
  | 'close'
  | 'start_stop'
  | 'toggle_timer'
  | 'toggle_projector'
  | 'text_bigger'
  | 'text_smaller'
  | 'zoom_reset'
  | 'toggle_join_qr'
  | 'special_start'
  | 'special_pause'
  | 'special_end'
  | `goto:${number}`;

export interface KeyLike {
  key: string;
  ctrlKey?: boolean;
  metaKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
  target?: unknown;
}

const TYPING = new Set(['INPUT', 'TEXTAREA', 'SELECT']);

/** True when the event comes from a text field, where shortcuts must not fire. */
export function isTyping(target: unknown): boolean {
  if (!target || typeof target !== 'object') return false;
  const t = target as { tagName?: string; isContentEditable?: boolean; type?: string };
  if (t.isContentEditable) return true;
  const tag = (t.tagName ?? '').toUpperCase();
  if (tag === 'INPUT') return !['button', 'checkbox', 'radio', 'range', 'submit'].includes((t.type ?? 'text').toLowerCase());
  return TYPING.has(tag);
}

export function shortcutFor(e: KeyLike): ShortcutAction | null {
  if (e.ctrlKey || e.metaKey || e.altKey) return null;
  if (isTyping(e.target)) return e.key === 'Escape' ? 'close' : null;
  const k = e.key;
  switch (k) {
    case 'ArrowRight':
    case 'PageDown':
    case ' ':
    case 'n':
    case 'N':
      return 'next';
    case 'ArrowLeft':
    case 'PageUp':
    case 'p':
    case 'P':
      return 'prev';
    case 'r':
    case 'R':
      return 'toggle_results';
    case 'h':
    case 'H':
      return 'hide_results';
    case 'l':
    case 'L':
      return 'toggle_lock';
    case 'f':
    case 'F':
      return 'fullscreen';
    case 'q':
    case 'Q':
      return 'toggle_qa';
    case '?':
      return 'help';
    case 'Escape':
      return 'close';
    case 's':
    case 'S':
      return 'start_stop';
    case 't':
    case 'T':
      return 'toggle_timer';
    case 'c':
    case 'C':
      return 'toggle_projector';
    case 'j':
    case 'J':
      return 'toggle_join_qr';
    case 'w':
    case 'W':
      return 'special_start';
    case 'b':
    case 'B':
      return 'special_pause';
    case 'e':
    case 'E':
      return 'special_end';
    case '+':
    case '=':
      return 'text_bigger';
    case '-':
    case '_':
      return 'text_smaller';
    case '0':
      return 'zoom_reset';
  }
  if (/^[1-9]$/.test(k)) return `goto:${parseInt(k, 10) - 1}`;
  return null;
}

/** Shortcut list for the help overlay (i18n keys). */
export const shortcutHelp: Array<[string, string]> = [
  ['→ / Space / PgDn', 'shortcut.next'],
  ['← / PgUp', 'shortcut.prev'],
  ['R', 'shortcut.results'],
  ['H', 'shortcut.hide'],
  ['L', 'shortcut.lock'],
  ['S', 'shortcut.startStop'],
  ['T', 'shortcut.timer'],
  ['F', 'shortcut.fullscreen'],
  ['Q', 'shortcut.qa'],
  ['C', 'shortcut.projector'],
  ['J', 'shortcut.joinQR'],
  ['W', 'shortcut.specialStart'],
  ['B', 'shortcut.specialPause'],
  ['E', 'shortcut.specialEnd'],
  ['+ / − / 0', 'shortcut.textSize'],
  ['1–9', 'shortcut.goto'],
  ['Esc', 'shortcut.unzoom'],
  ['?', 'shortcut.help'],
];

/** Shortcuts that work everywhere in the signed-in app (help, i18n keys). */
export const appShortcutHelp: Array<[string, string]> = [
  ['?', 'shortcut.openHelp'],
  ['Esc', 'shortcut.closeDialog'],
  ['Ctrl+Z / ⌘Z', 'shortcut.undo'],
  ['Ctrl+Shift+Z / Ctrl+Y', 'shortcut.redo'],
  ['← / → / Home / End', 'shortcut.tabs'],
];
