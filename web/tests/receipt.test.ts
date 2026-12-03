import { describe, expect, it } from 'vitest';
import { isSaved, receiptState, settles } from '../src/lib/receipt';

describe('settles', () => {
  it('keeps durable answers that are not saved yet', () => {
    expect(settles('respond', { durability: 'durable', saved: false })).toBe(false);
    expect(settles('respond', { durability: 'durable', saved: true })).toBe(true);
    expect(settles('respond', { durability: 'fast', saved: false })).toBe(true);
    // Older servers send neither field: accepted is all they promise.
    expect(settles('respond', { slide_id: 's' })).toBe(true);
    expect(settles('respond', null)).toBe(true);
    expect(settles('ask', { durability: 'durable', saved: false })).toBe(true);
  });
  it('only durable saved receipts count as saved', () => {
    expect(isSaved({ durability: 'durable', saved: true })).toBe(true);
    expect(isSaved({ durability: 'fast', saved: true })).toBe(false);
    expect(isSaved({ durability: 'durable', saved: false })).toBe(false);
    expect(isSaved(undefined)).toBe(false);
  });
});

describe('receiptState', () => {
  const base = { slideId: 's1', round: 2, queued: 0, accepted: 0 };
  it('waiting while on the phone, sent once accepted', () => {
    expect(receiptState({ ...base, queued: 1, savedRound: 2 })).toBe('waiting');
    expect(receiptState({ ...base, accepted: 1, savedRound: 2 })).toBe('sent');
  });
  it('saved only when the server confirmed it', () => {
    expect(receiptState({ ...base, savedRound: 2 })).toBe('saved');
    expect(receiptState({ ...base, confirmedRound: 2 })).toBe('sent');
    expect(receiptState({ ...base, confirmedRound: 1, savedRound: 1 })).toBeNull();
    expect(receiptState(base)).toBeNull();
  });
  it('uses the server view after a reload', () => {
    const answers = { s1: { choices: ['a'] } };
    expect(receiptState({ ...base, mine: { answers, entries: {}, durability: 'durable' } })).toBe('saved');
    expect(receiptState({ ...base, mine: { answers, entries: {}, durability: 'durable', unsaved: ['s1'] } })).toBe('sent');
    expect(receiptState({ ...base, mine: { answers, entries: {}, durability: 'fast' } })).toBe('sent');
    expect(receiptState({ ...base, mine: { answers: {}, entries: { s1: 2 }, durability: 'durable' } })).toBe('saved');
    expect(receiptState({ ...base, mine: { answers: {}, entries: {}, durability: 'durable' } })).toBeNull();
    // Fast mode never says saved, whatever the phone remembers.
    expect(receiptState({ ...base, confirmedRound: 2, mine: { answers, entries: {}, durability: 'fast' } })).toBe('sent');
  });
});
