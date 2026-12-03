import { beforeEach, describe, expect, it, vi } from 'vitest';
import { joinTarget, qrImage, resetQRCache, showsCode } from '../src/lib/joinqr';
import { shortcutFor, shortcutHelp } from '../src/lib/keys';

describe('join QR images', () => {
  beforeEach(() => resetQRCache());

  it('posts the link in the body and caches per link', async () => {
    const post = vi.fn(async (_p: string, body?: unknown) => ({ qr: 'data:' + (body as { url: string }).url }));
    const api = { post } as unknown as Parameters<typeof qrImage>[0];
    expect(await qrImage(api, 'https://x.test/q#abcdefghijkmnpqr')).toBe('data:https://x.test/q#abcdefghijkmnpqr');
    expect(await qrImage(api, 'https://x.test/q#abcdefghijkmnpqr')).toBe('data:https://x.test/q#abcdefghijkmnpqr');
    expect(post).toHaveBeenCalledTimes(1);
    expect(post).toHaveBeenCalledWith('/api/v1/qr', { url: 'https://x.test/q#abcdefghijkmnpqr' });
    await qrImage(api, 'https://x.test/j/ABC123');
    expect(post).toHaveBeenCalledTimes(2);
  });

  it('forgets failures so the next frame retries', async () => {
    let fail = true;
    const post = vi.fn(async () => {
      if (fail) throw new Error('offline');
      return { qr: 'data:ok' };
    });
    const api = { post } as unknown as Parameters<typeof qrImage>[0];
    await expect(qrImage(api, 'https://x.test/j/1234')).rejects.toThrow('offline');
    await Promise.resolve();
    fail = false;
    expect(await qrImage(api, 'https://x.test/j/1234')).toBe('data:ok');
    expect(post).toHaveBeenCalledTimes(2);
  });

  it('bounds the cache', async () => {
    const post = vi.fn(async () => ({ qr: 'data:x' }));
    const api = { post } as unknown as Parameters<typeof qrImage>[0];
    for (let i = 0; i < 40; i++) await qrImage(api, 'https://x.test/j/' + (1000 + i));
    await qrImage(api, 'https://x.test/j/1000');
    expect(post).toHaveBeenCalledTimes(41);
  });

  it('picks the QR link over the code link', () => {
    expect(joinTarget(undefined, 'https://x.test/j/1234')).toBe('https://x.test/j/1234');
    expect(joinTarget({ qr_only: true, url: 'https://x.test/q#abcdefghijkmnpqr' }, 'https://x.test/j/1234')).toBe('https://x.test/q#abcdefghijkmnpqr');
    expect(showsCode(undefined)).toBe(true);
    expect(showsCode({ qr_only: false })).toBe(true);
    expect(showsCode({ qr_only: true, url: 'u' })).toBe(false);
  });
});

describe('join QR shortcut', () => {
  it('maps J', () => {
    expect(shortcutFor({ key: 'j' })).toBe('toggle_join_qr');
    expect(shortcutFor({ key: 'J' })).toBe('toggle_join_qr');
    expect(shortcutFor({ key: 'j', ctrlKey: true })).toBeNull();
    expect(shortcutFor({ key: 'j', target: { tagName: 'INPUT' } })).toBeNull();
    expect(shortcutHelp.map((h) => h[1])).toContain('shortcut.joinQR');
  });
});
