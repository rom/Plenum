// Keyboard movement in a grid of options (picture pickers): arrow keys move
// by one cell or one row, Home and End to the first and last option,
// Page Up and Page Down by three rows.

/** The index the key moves to from i in a grid of n items and cols columns, or null for other keys. */
export function gridMove(i: number, key: string, cols: number, n: number): number | null {
  if (n <= 0) return null;
  const c = Math.max(1, Math.floor(cols));
  const clamp = (x: number) => Math.min(n - 1, Math.max(0, x));
  const from = clamp(i);
  switch (key) {
    case 'ArrowRight':
      return clamp(from + 1);
    case 'ArrowLeft':
      return clamp(from - 1);
    case 'ArrowDown':
      return from + c < n ? from + c : from;
    case 'ArrowUp':
      return from - c >= 0 ? from - c : from;
    case 'Home':
      return 0;
    case 'End':
      return n - 1;
    case 'PageDown':
      return clamp(from + 3 * c);
    case 'PageUp':
      return clamp(from - 3 * c);
  }
  return null;
}

/** Counts the columns of a CSS grid from its computed grid-template-columns. */
export function gridColumns(template: string): number {
  const n = template.trim().split(/\s+(?![^(]*\))/).filter((x) => x && x !== 'none').length;
  return Math.max(1, n);
}
