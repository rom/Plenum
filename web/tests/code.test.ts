import { describe, expect, it } from 'vitest';
import { displayHost, displayURL, formatCode, isQRToken, joinURL, normalizeCode, qrTokenFromHash, sanitizeTyping } from '../src/lib/code';

describe('normalizeCode', () => {
  it('accepts plain and grouped codes', () => {
    expect(normalizeCode('123456')).toBe('123456');
    expect(normalizeCode('123 456')).toBe('123456');
    expect(normalizeCode(' 123-456 ')).toBe('123456');
    expect(normalizeCode('123 456')).toBe('123456');
    expect(normalizeCode('123–456')).toBe('123456');
  });
  it('accepts full-width digits (encoding)', () => {
    expect(normalizeCode('１２３４５６')).toBe('123456');
  });
  it('extracts the code from a pasted join URL', () => {
    expect(normalizeCode('https://plenum.example/j/123456')).toBe('123456');
    expect(normalizeCode('https://plenum.example/j/123 456/')).toBe('123456');
  });
  it('accepts presenter-chosen codes with letters, in any case', () => {
    expect(normalizeCode('math101')).toBe('MATH101');
    expect(normalizeCode('Math 101')).toBe('MATH101');
    expect(normalizeCode('12a456')).toBe('12A456');
    expect(normalizeCode('https://plenum.example/j/MATH101')).toBe('MATH101');
  });
  it('rejects malformed input (negative)', () => {
    for (const bad of ['', '   ', 'abc', 'KÖLN', '123', '1234567890123', '12 3x!', null, undefined, '<script>', '١٢٣٤٥٦', 'ab_cd']) {
      expect(normalizeCode(bad as string)).toBe('');
    }
  });
  it('enforces boundaries 4..12', () => {
    expect(normalizeCode('1234')).toBe('1234');
    expect(normalizeCode('123456789012')).toBe('123456789012');
    expect(normalizeCode('123')).toBe('');
    expect(normalizeCode('1234567890123')).toBe('');
  });
});

describe('formatCode', () => {
  it('groups digits', () => {
    expect(formatCode('123456')).toBe('123 456');
    expect(formatCode('12345678')).toBe('1234 5678');
    expect(formatCode('1234567')).toBe('123 456 7');
    expect(formatCode('1234')).toBe('123 4');
  });
  it('shows codes with letters as they are', () => {
    expect(formatCode('math101')).toBe('MATH101');
  });
  it('returns invalid input unchanged', () => {
    expect(formatCode('abc')).toBe('abc');
    expect(formatCode(undefined as unknown as string)).toBe('');
  });
});

describe('sanitizeTyping', () => {
  it('keeps letters, digits and single spaces, upper-cases, truncates', () => {
    expect(sanitizeTyping('12a 3  4!5')).toBe('12A 3 45');
    expect(sanitizeTyping('math-101')).toBe('MATH101');
    expect(sanitizeTyping('1'.repeat(40))).toHaveLength(15);
  });
});

describe('urls', () => {
  it('builds join URLs and hosts', () => {
    expect(joinURL('https://x.example/', '123 456')).toBe('https://x.example/j/123456');
    expect(joinURL('https://x.example///', '123456')).toBe('https://x.example/j/123456');
    expect(displayHost('https://plenum.example.com:8443/path')).toBe('plenum.example.com:8443');
    expect(displayHost('not a url')).toBe('not a url');
    expect(displayURL('https://live.example.org/q#abcdefghijkmnpqr')).toBe('live.example.org/q#abcdefghijkmnpqr');
  });
});

describe('QR join tokens', () => {
  it('reads a token from the hash', () => {
    expect(qrTokenFromHash('#abcdefghijkmnpqr')).toBe('abcdefghijkmnpqr');
    expect(qrTokenFromHash('abcdefghijkmnpq2')).toBe('abcdefghijkmnpq2');
  });
  it('rejects anything else (negative)', () => {
    for (const bad of ['', '#', '#short', '#ABCDEFGHIJKMNPQR', '#abcdefghijklmnop', '#abcdefghijkmnpqr0', '#abcdefghijkmnpq1', '#<script>alert(1)']) {
      expect(qrTokenFromHash(bad)).toBeNull();
    }
    expect(isQRToken(42)).toBe(false);
  });
});
