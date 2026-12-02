export interface Toast { id: number; text: string; kind: 'info' | 'ok' | 'error' }
export const toasts = $state<Toast[]>([]);
let n = 0;
export function toast(text: string, kind: Toast['kind'] = 'info', ms = 3800) {
  const id = ++n;
  toasts.push({ id, text, kind });
  setTimeout(() => {
    const i = toasts.findIndex((t) => t.id === id);
    if (i >= 0) toasts.splice(i, 1);
  }, ms);
}
