import { describe, expect, it } from 'vitest';
import { isTyping, shortcutFor, shortcutHelp } from '../src/lib/keys';

describe('shortcuts', () => {
  it('maps presenter keys', () => {
    const cases: [string, string][] = [
      ['ArrowRight', 'next'], [' ', 'next'], ['PageDown', 'next'], ['n', 'next'], ['N', 'next'],
      ['ArrowLeft', 'prev'], ['PageUp', 'prev'], ['p', 'prev'], ['P', 'prev'],
      ['r', 'toggle_results'], ['R', 'toggle_results'], ['h', 'hide_results'], ['H', 'hide_results'],
      ['l', 'toggle_lock'], ['L', 'toggle_lock'], ['f', 'fullscreen'], ['F', 'fullscreen'],
      ['q', 'toggle_qa'], ['Q', 'toggle_qa'], ['?', 'help'], ['Escape', 'close'], ['s', 'start_stop'], ['S', 'start_stop'],
      ['1', 'goto:0'], ['9', 'goto:8'],
    ];
    for (const [key, want] of cases) expect(shortcutFor({ key })).toBe(want);
  });
  it('ignores modifiers and unknown keys', () => {
    expect(shortcutFor({ key: 'r', ctrlKey: true })).toBeNull();
    expect(shortcutFor({ key: 'r', metaKey: true })).toBeNull();
    expect(shortcutFor({ key: 'r', altKey: true })).toBeNull();
    expect(shortcutFor({ key: 'x' })).toBeNull();
    expect(shortcutFor({ key: 't' })).toBe('toggle_timer');
    expect(shortcutFor({ key: 'T' })).toBe('toggle_timer');
    expect(shortcutFor({ key: '0' })).toBe('zoom_reset');
    expect(shortcutFor({ key: '0', ctrlKey: true })).toBeNull();
    expect(shortcutFor({ key: '' })).toBeNull();
  });
  it('does not fire while typing, except Escape', () => {
    expect(shortcutFor({ key: 'r', target: { tagName: 'INPUT' } })).toBeNull();
    expect(shortcutFor({ key: 'r', target: { tagName: 'textarea' } })).toBeNull();
    expect(shortcutFor({ key: 'Escape', target: { tagName: 'SELECT' } })).toBe('close');
    expect(shortcutFor({ key: 'r', target: { tagName: 'DIV', isContentEditable: true } })).toBeNull();
    expect(shortcutFor({ key: 'r', target: { tagName: 'INPUT', type: 'checkbox' } })).toBe('toggle_results');
    expect(shortcutFor({ key: 'r', target: { tagName: 'BUTTON' } })).toBe('toggle_results');
    expect(isTyping(null)).toBe(false);
    expect(isTyping('x')).toBe(false);
    expect(isTyping({})).toBe(false);
    expect(isTyping({ tagName: 'INPUT' })).toBe(true);
  });
  it('help lists every shortcut once', () => {
    expect(new Set(shortcutHelp.map((h) => h[1])).size).toBe(shortcutHelp.length);
  });
});
