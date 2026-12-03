import { describe, expect, it } from 'vitest';
import { shortcutFor, shortcutHelp } from '../src/lib/keys';

describe('projector shortcuts', () => {
  it('maps contrast and text size keys', () => {
    const cases: [string, string][] = [
      ['c', 'toggle_projector'], ['C', 'toggle_projector'],
      ['+', 'text_bigger'], ['=', 'text_bigger'], ['-', 'text_smaller'], ['_', 'text_smaller'],
    ];
    for (const [key, want] of cases) expect(shortcutFor({ key })).toBe(want);
  });
  it('does not fire with modifiers (browser zoom) or while typing', () => {
    expect(shortcutFor({ key: '+', ctrlKey: true })).toBeNull();
    expect(shortcutFor({ key: '-', metaKey: true })).toBeNull();
    expect(shortcutFor({ key: 'c', target: { tagName: 'INPUT' } })).toBeNull();
  });
  it('is listed in the help', () => {
    const labels = shortcutHelp.map((h) => h[1]);
    expect(labels).toContain('shortcut.projector');
    expect(labels).toContain('shortcut.textSize');
  });
});
