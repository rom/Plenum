import { describe, expect, it } from 'vitest';
import { createAsker, type AskSlot } from '../src/lib/ask';

function setup() {
  const slot: AskSlot = { current: null };
  return { slot, asker: createAsker(slot) };
}

describe('ask', () => {
  it('shows the question and resolves true when confirmed', async () => {
    const { slot, asker } = setup();
    const p = asker.ask('Delete "Quiz"?', { danger: true, confirm: 'Delete' });
    expect(slot.current?.message).toBe('Delete "Quiz"?');
    expect(slot.current?.opts).toEqual({ danger: true, confirm: 'Delete' });
    expect(slot.current?.text).toBeUndefined();
    slot.current!.resolve(true);
    await expect(p).resolves.toBe(true);
    expect(slot.current).toBeNull();
  });

  it('resolves false when cancelled, and defaults the options', async () => {
    const { slot, asker } = setup();
    const p = asker.ask('Sure?');
    expect(slot.current?.opts).toEqual({});
    asker.cancel();
    await expect(p).resolves.toBe(false);
    expect(slot.current).toBeNull();
    asker.cancel(); // nothing open: no-op
  });

  it('only counts an explicit true as confirmation', async () => {
    const { slot, asker } = setup();
    const p = asker.ask('Sure?');
    slot.current!.resolve('yes');
    await expect(p).resolves.toBe(false);
  });

  it('cancels an open question when a new one is asked', async () => {
    const { slot, asker } = setup();
    const first = asker.ask('First?');
    const second = asker.ask('Second?');
    await expect(first).resolves.toBe(false);
    expect(slot.current?.message).toBe('Second?');
    slot.current!.resolve(true);
    await expect(second).resolves.toBe(true);
  });

  it('ignores a second answer and keeps a newer question open', async () => {
    const { slot, asker } = setup();
    const first = asker.ask('First?');
    const stale = slot.current!;
    const second = asker.ask('Second?');
    stale.resolve(true);
    await expect(first).resolves.toBe(false);
    expect(slot.current?.message).toBe('Second?');
    asker.cancel();
    await expect(second).resolves.toBe(false);
  });
});

describe('askText', () => {
  it('resolves the trimmed text', async () => {
    const { slot, asker } = setup();
    const p = asker.askText('Why?', { label: 'Reason', confirm: 'Release' });
    expect(slot.current?.text).toEqual({ label: 'Reason' });
    slot.current!.resolve('  audit closed  ');
    await expect(p).resolves.toBe('audit closed');
  });

  it('resolves null when cancelled, empty or not text', async () => {
    const { slot, asker } = setup();
    let p = asker.askText('Why?', { label: 'Reason' });
    asker.cancel();
    await expect(p).resolves.toBeNull();
    p = asker.askText('Why?', { label: 'Reason' });
    slot.current!.resolve('   ');
    await expect(p).resolves.toBeNull();
    p = asker.askText('Why?', { label: 'Reason' });
    slot.current!.resolve(true);
    await expect(p).resolves.toBeNull();
  });

  it('passes the initial text to the dialog', async () => {
    const { slot, asker } = setup();
    const p = asker.askText('How long?', { label: 'Minutes', value: '15' });
    expect(slot.current?.text).toEqual({ label: 'Minutes', value: '15' });
    slot.current!.resolve('20');
    await expect(p).resolves.toBe('20');
  });

  it('is cancelled with null when replaced by a yes/no question', async () => {
    const { asker } = setup();
    const p = asker.askText('Why?', { label: 'Reason' });
    void asker.ask('Sure?');
    await expect(p).resolves.toBeNull();
  });
});
