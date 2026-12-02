import { api } from './api';

/** Keyboard map shared by the presenter and big-screen windows (works with clickers). */
export function controlForKey(e: KeyboardEvent, snap: any): any | null {
  const tag = (e.target as HTMLElement)?.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || e.metaKey || e.ctrlKey || e.altKey) return null;
  switch (e.key) {
    case 'ArrowRight':
    case 'PageDown':
    case ' ':
    case 'n':
      return { action: 'next' };
    case 'ArrowLeft':
    case 'PageUp':
    case 'p':
      return { action: 'prev' };
    case 'r':
    case 'R':
      return { action: snap?.revealed ? 'hide' : 'reveal' };
    case 'l':
    case 'L':
      return { action: snap?.locked ? 'unlock' : 'lock' };
    case 'b':
    case 'B':
    case '.':
      return { action: 'blank' };
    case 'j':
    case 'J':
      return { action: 'join' };
    case 'c':
    case 'C':
      return snap?.slide?.type === 'quiz' ? { action: 'show_correct' } : null;
  }
  return null;
}

export function sendControl(sessionId: string, c: any) {
  return api.post(`/api/v1/sessions/${sessionId}/control`, c);
}

export const shortcuts: [string, string][] = [
  ['→ / Space / PgDn', 'kbd.next'],
  ['← / PgUp', 'kbd.prev'],
  ['R', 'kbd.reveal'],
  ['L', 'kbd.lock'],
  ['B / .', 'kbd.blank'],
  ['J', 'kbd.join'],
  ['C', 'kbd.correct'],
  ['F', 'kbd.fullscreen'],
  ['?', 'kbd.help'],
];
