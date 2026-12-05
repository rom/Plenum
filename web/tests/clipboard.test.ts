import { describe, expect, it, vi } from 'vitest';
import { codeCopyText, copyText } from '../src/lib/clipboard';

describe('copyText', () => {
  it('writes through the Clipboard API', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    expect(await copyText('123456', { clipboard: { writeText } })).toBe(true);
    expect(writeText).toHaveBeenCalledWith('123456');
  });

  it('reports false when the browser refuses', async () => {
    const writeText = vi.fn().mockRejectedValue(new Error('denied'));
    expect(await copyText('x', { clipboard: { writeText } })).toBe(false);
  });

  it('reports false without a Clipboard API', async () => {
    expect(await copyText('x', {})).toBe(false);
    expect(await copyText('x', { clipboard: {} })).toBe(false);
    expect(await copyText('x', undefined)).toBe(false);
  });

  it('keeps the clipboard object as this', async () => {
    const clip = {
      seen: '',
      writeText(this: { seen: string }, s: string) {
        this.seen = s;
        return Promise.resolve();
      },
    };
    expect(await copyText('abc', { clipboard: clip })).toBe(true);
    expect(clip.seen).toBe('abc');
  });
});

describe('codeCopyText', () => {
  it('copies the bare code without grouping spaces', () => {
    expect(codeCopyText('123 456', false, 'https://x/j/123456')).toBe('123456');
    expect(codeCopyText('math101', false, '')).toBe('MATH101');
  });

  it('copies the link for QR-only presentations', () => {
    expect(codeCopyText('123456', true, 'https://x/q#abc')).toBe('https://x/q#abc');
  });

  it('falls back to the raw value for odd codes', () => {
    expect(codeCopyText('?', false, '')).toBe('?');
  });
});
