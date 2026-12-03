import { describe, expect, it } from 'vitest';
import { acceptFor, documentType, importFormats, isTextFile, isZip, issueWhere, titleFromFileName } from '../src/lib/importfmt';

describe('documentType', () => {
  it('uses the file extension first', () => {
    expect(documentType('{', 'a.JSON')).toBe('application/json');
    expect(documentType('title: x', 'deck.md')).toBe('text/markdown');
    expect(documentType('# x', 'deck.markdown')).toBe('text/markdown');
    expect(documentType('# x', 'deck.yml')).toBe('application/yaml');
    expect(documentType('# x', 'deck.yaml')).toBe('application/yaml');
  });
  it('sniffs pasted text', () => {
    expect(documentType('\uFEFF  {"title":"x"}')).toBe('application/json');
    expect(documentType('# Title\n\n## Question?\n- a')).toBe('text/markdown');
    expect(documentType('---\nsettings:\n  theme: dark\n---\n## Q')).toBe('text/markdown');
    expect(documentType('---\ntitle: T\n---\n## Q')).toBe('text/markdown');
    expect(documentType('title: Deck\nslides: []')).toBe('application/yaml');
    expect(documentType('# a comment\ntitle: Deck')).toBe('application/yaml');
    expect(documentType('')).toBe('application/yaml');
    expect(documentType('#hashtag only')).toBe('application/yaml');
  });
});

describe('file helpers', () => {
  it('suggests titles from file names', () => {
    expect(titleFromFileName('C:\\Users\\me\\Kahoot_quiz_åäö.xlsx')).toBe('Kahoot quiz åäö');
    expect(titleFromFileName('/tmp/my  deck.final.csv')).toBe('my deck.final');
    expect(titleFromFileName('noext')).toBe('noext');
    expect(titleFromFileName('x'.repeat(300) + '.csv')).toHaveLength(120);
  });
  it('recognises outlines and zips', () => {
    expect(isTextFile('a.md')).toBe(true);
    expect(isTextFile('a.TXT')).toBe(true);
    expect(isTextFile('a.pptx')).toBe(false);
    expect(isZip(new Uint8Array([0x50, 0x4b, 3, 4, 0]))).toBe(true);
    expect(isZip(new Uint8Array([0x50, 0x4b]))).toBe(false);
    expect(isZip(new Uint8Array([0x23, 0x20, 0x41, 0x42]))).toBe(false);
  });
  it('lists accepted files per format', () => {
    expect(importFormats).toEqual(['document', 'csv', 'kahoot', 'mentimeter']);
    expect(acceptFor('document')).toContain('.md');
    expect(acceptFor('csv')).toContain('.xlsx');
    expect(acceptFor('kahoot')).toContain('.xlsx');
    expect(acceptFor('mentimeter')).toContain('.csv');
  });
  it('describes where an issue is', () => {
    const row = (n: number) => `row ${n}`;
    expect(issueWhere({ message: 'x' }, row)).toBe('');
    expect(issueWhere({ row: 3, column: 'correct', message: 'x' }, row)).toBe('row 3, correct');
    expect(issueWhere({ sheet: 'By Question', row: 2, message: 'x' }, row)).toBe('By Question, row 2');
  });
});
