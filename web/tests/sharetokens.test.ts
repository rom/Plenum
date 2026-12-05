import { describe, expect, it } from 'vitest';
import { MAX_SHARE_TOKENS, bulkOK, isBulkInput, leftover, parseShareTokens, replaceWord, tokenText, wordAt } from '../src/lib/sharing';

const kinds = (s: string) => parseShareTokens(s).map((t) => t.kind + ':' + t.value);

describe('parseShareTokens', () => {
  it('reads the example from the share dialog', () => {
    expect(kinds('@ada @bo carl@example.com')).toEqual(['mention:ada', 'mention:bo', 'email:carl@example.com']);
  });
  it('splits on spaces, commas, semicolons and new lines', () => {
    expect(kinds(' @ada,@bo;\ncarl@example.com\t@dora ')).toEqual(['mention:ada', 'mention:bo', 'email:carl@example.com', 'mention:dora']);
    expect(kinds('')).toEqual([]);
    expect(kinds('  , ; ')).toEqual([]);
    expect(parseShareTokens(undefined as unknown as string)).toEqual([]);
  });
  it('lower-cases and drops repeats', () => {
    expect(kinds('@Ada @ADA Carl@Example.com carl@example.com')).toEqual(['mention:ada', 'email:carl@example.com']);
  });
  it('keeps names with letters of any language, digits and . _ \' -', () => {
    expect(kinds("@åsa.öberg @o'neil @anna-lena @bo_2")).toEqual(["mention:åsa.öberg", "mention:o'neil", 'mention:anna-lena', 'mention:bo_2']);
  });
  it('an "@" before an address is just the address', () => {
    expect(kinds('@carl@example.com')).toEqual(['email:carl@example.com']);
    expect(kinds('@carl@')).toEqual(['invalid:@carl@']);
  });
  it('marks what is neither a name nor an address', () => {
    expect(kinds('@ hello @<b> @x/y')).toEqual(['invalid:@', 'invalid:hello', 'invalid:@<b>', 'invalid:@x/y']);
    expect(kinds('@' + 'a'.repeat(121))[0]).toMatch(/^invalid:/);
  });
  it('takes the address from "Name <address>" as mail programs copy it', () => {
    expect(kinds('Ada Lovelace <ada@x.org>, "Berg, Bo" <bo@x.org>; <carl@x.org>')).toEqual(['email:ada@x.org', 'email:bo@x.org', 'email:carl@x.org']);
    expect(kinds('@dora Ada Lovelace <ada@x.org> @eve')).toEqual(['mention:dora', 'email:ada@x.org', 'mention:eve']);
  });
  it('keeps the typed text', () => {
    const [m, e] = parseShareTokens('@Ada Bo@X.se');
    expect(m.raw).toBe('@Ada');
    expect(e.raw).toBe('Bo@X.se');
    expect(tokenText(m)).toBe('@ada');
    expect(tokenText(e)).toBe('bo@x.se');
    expect(tokenText(parseShareTokens('nope')[0])).toBe('nope');
  });
  it('limit matches the server', () => {
    expect(MAX_SHARE_TOKENS).toBe(20);
  });
});

describe('isBulkInput', () => {
  it('one address uses the single share; anything else the bulk share', () => {
    expect(isBulkInput('ada@x.org')).toBe(false);
    expect(isBulkInput(' ada@x.org ')).toBe(false);
    expect(isBulkInput('ada@x.org ada@x.org')).toBe(false);
    expect(isBulkInput('@ada')).toBe(true);
    expect(isBulkInput('ada@x.org bo@x.org')).toBe(true);
    expect(isBulkInput('ada')).toBe(true);
    expect(isBulkInput('')).toBe(false);
  });
});

describe('wordAt', () => {
  it('finds the word at the caret', () => {
    expect(wordAt('@ada @bo', 8)).toEqual({ start: 5, end: 8, query: 'bo', mention: true });
    expect(wordAt('@ada @bo', 2)).toEqual({ start: 0, end: 4, query: 'ada', mention: true });
    expect(wordAt('carl@x.org', 3)).toEqual({ start: 0, end: 10, query: 'carl@x.org', mention: false });
    expect(wordAt('@carl@x.org', 3)).toEqual({ start: 0, end: 11, query: '@carl@x.org', mention: false });
    expect(wordAt('ann,@bo', 7)).toEqual({ start: 4, end: 7, query: 'bo', mention: true });
  });
  it('null between words or in empty input', () => {
    expect(wordAt('@ada ', 5)).toBeNull();
    expect(wordAt('', 0)).toBeNull();
    expect(wordAt(undefined as unknown as string, 0)).toBeNull();
  });
  it('clamps the caret', () => {
    expect(wordAt('@ada', 99)?.query).toBe('ada');
    expect(wordAt('@ada', -3)?.query).toBe('ada');
  });
  it('a lone @ is a mention with an empty query', () => {
    expect(wordAt('x @', 3)).toEqual({ start: 2, end: 3, query: '', mention: true });
  });
});

describe('replaceWord', () => {
  it('replaces a word and keeps the rest', () => {
    expect(replaceWord('@ad @bo', 0, 3, 'ada@x.org')).toEqual({ value: 'ada@x.org @bo', caret: 9 });
    expect(replaceWord('@bo', 0, 3, 'bo@x.org')).toEqual({ value: 'bo@x.org', caret: 8 });
    expect(replaceWord('@ad@bo', 0, 3, 'x@y')).toEqual({ value: 'x@y @bo', caret: 4 });
  });
  it('removes a picked word with one separating space', () => {
    expect(replaceWord('@ada @bo', 0, 4, '')).toEqual({ value: '@bo', caret: 0 });
    expect(replaceWord('@ada @bo', 5, 8, '')).toEqual({ value: '@ada', caret: 4 });
    expect(replaceWord('@ada', 0, 4, '')).toEqual({ value: '', caret: 0 });
  });
});

describe('bulk results', () => {
  const results = [
    { token: '@ada', status: 'shared' },
    { token: '@bo', status: 'updated' },
    { token: 'c@x', status: 'unchanged' },
    { token: '@nobody', status: 'not_found' },
    { token: '@ann', status: 'ambiguous' },
    { token: '@x', status: 'too_short' },
    { token: '@ADA', status: 'duplicate' },
    { token: 'owner@x', status: 'owner' },
    { token: 'me@x', status: 'self' },
    { token: 'bad', status: 'invalid' },
    { token: '@ana', status: 'role_not_allowed' },
  ];
  it('bulkOK', () => {
    expect(results.filter((r) => bulkOK(r.status)).map((r) => r.token)).toEqual(['@ada', '@bo', 'c@x']);
  });
  it('leaves only the tokens that need fixing in the input', () => {
    expect(leftover(results)).toBe('@nobody @x bad @ana');
    expect(leftover([])).toBe('');
  });
});
