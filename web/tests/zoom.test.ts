import { describe, expect, it } from 'vitest';
import { pickStorage, Store } from '../src/lib/storage';
import {
  chromeScale,
  clampZoom,
  createScreenZoom,
  effectiveZoom,
  localApplies,
  PHONE_STEPS,
  readLocalZoom,
  readPhoneZoom,
  SCREEN_STEPS,
  stepZoom,
  writeLocalZoom,
  writePhoneZoom,
  zoomChoices,
  type ZoomSlot,
} from '../src/lib/zoom';

const mem = () => new Store(pickStorage());

describe('zoom steps', () => {
  it('has the documented steps', () => {
    expect([...SCREEN_STEPS]).toEqual([50, 67, 80, 90, 100, 110, 125, 150, 175, 200, 250, 300]);
    expect([...PHONE_STEPS]).toEqual([80, 90, 100, 110, 125, 150, 175, 200]);
  });
  it('clamps and rounds', () => {
    expect(clampZoom(PHONE_STEPS, 300)).toBe(200);
    expect(clampZoom(PHONE_STEPS, 10)).toBe(80);
    expect(clampZoom(PHONE_STEPS, '124.6')).toBe(125);
    for (const v of [undefined, null, 'x', '', NaN, -Infinity, {}]) expect(clampZoom(SCREEN_STEPS, v)).toBe(100);
  });
  it('steps through every value in both directions', () => {
    let z = 50;
    const up = [z];
    while (z < 300) up.push((z = stepZoom(SCREEN_STEPS, z, 1)));
    expect(up).toEqual([...SCREEN_STEPS]);
    const down = [z];
    while (z > 50) down.push((z = stepZoom(SCREEN_STEPS, z, -1)));
    expect(down).toEqual([...SCREEN_STEPS].reverse());
    expect(stepZoom(PHONE_STEPS, 200, 1)).toBe(200);
    expect(stepZoom(PHONE_STEPS, 80, -1)).toBe(80);
    expect(stepZoom(PHONE_STEPS, 'junk', 1)).toBe(110);
  });
  it('offers the steps plus an in-between current value', () => {
    expect(zoomChoices(125)).toEqual([...SCREEN_STEPS]);
    expect(zoomChoices(undefined)).toEqual([...SCREEN_STEPS]);
    expect(zoomChoices(130)).toEqual([50, 67, 80, 90, 100, 110, 125, 130, 150, 175, 200, 250, 300]);
    expect(zoomChoices(999)).toEqual([...SCREEN_STEPS]);
  });
  it('grows the chrome less than the content', () => {
    expect(chromeScale(100)).toBe(1);
    expect(chromeScale(200)).toBe(1.414);
    expect(chromeScale(300)).toBe(1.5);
    expect(chromeScale(67)).toBe(0.819);
    expect(chromeScale(50)).toBe(0.8);
  });
});

describe('local screen zoom', () => {
  it('is stored per presentation and validated on read', () => {
    const kv = mem();
    expect(readLocalZoom(kv, 'p1')).toBeNull();
    writeLocalZoom(kv, 'p1', { z: 150, base: 100 });
    expect(readLocalZoom(kv, 'p1')).toEqual({ z: 150, base: 100 });
    expect(readLocalZoom(kv, 'p2')).toBeNull();
    expect(readLocalZoom(kv, '')).toBeNull();
    writeLocalZoom(kv, '', { z: 150, base: 100 });
    expect(kv.get('zoom:screen:')).toBeNull();
    for (const junk of ['nope', '"x"', '{"z":"150","base":100}', '{"z":150}', '{"z":1e999,"base":100}', 'null', '[1,2]']) {
      kv.set('zoom:screen:p3', junk);
      expect(readLocalZoom(kv, 'p3')).toBeNull();
    }
    kv.set('zoom:screen:p3', '{"z":9000,"base":-4}');
    expect(readLocalZoom(kv, 'p3')).toEqual({ z: 300, base: 50 });
    writeLocalZoom(kv, 'p1', null);
    expect(readLocalZoom(kv, 'p1')).toBeNull();
  });
  it('applies only while the shared zoom is unchanged', () => {
    const local = { z: 175, base: 100 };
    expect(localApplies(local, 100)).toBe(true);
    expect(localApplies(local, undefined)).toBe(true);
    expect(localApplies(local, 125)).toBe(false);
    expect(localApplies(null, 100)).toBe(false);
    expect(effectiveZoom(100, local)).toBe(175);
    expect(effectiveZoom(125, local)).toBe(125);
    expect(effectiveZoom(400, null)).toBe(300);
  });
});

describe('screen zoom controller', () => {
  it('zooms one screen, remembers it and yields to the presenter', () => {
    const kv = mem();
    const slot: ZoomSlot = { local: null };
    const zc = createScreenZoom(kv, slot);
    zc.load('p1');
    expect(zc.zoom(100)).toBe(100);
    expect(zc.isLocal(100)).toBe(false);
    zc.step(100, 1);
    zc.step(100, 1);
    expect(zc.zoom(100)).toBe(125);
    expect(zc.isLocal(100)).toBe(true);
    expect(slot.local).toEqual({ z: 125, base: 100 });

    // Another window on this device (or a reload) finds it again.
    const again = createScreenZoom(kv, { local: null });
    again.load('p1');
    expect(again.zoom(100)).toBe(125);

    // Loading the same id again keeps the in-memory value.
    zc.load('p1');
    expect(zc.zoom(100)).toBe(125);

    // The presenter zooms (shared value changes): the local zoom is dropped.
    zc.follow(100);
    expect(slot.local).not.toBeNull();
    zc.follow(150);
    expect(slot.local).toBeNull();
    expect(zc.zoom(150)).toBe(150);
    expect(readLocalZoom(kv, 'p1')).toBeNull();
  });
  it('stepping back to the shared zoom and reset clear the local zoom', () => {
    const kv = mem();
    const slot: ZoomSlot = { local: null };
    const zc = createScreenZoom(kv, slot);
    zc.load('p1');
    zc.step(150, -1);
    expect(zc.zoom(150)).toBe(125);
    zc.step(150, 1);
    expect(slot.local).toBeNull();
    zc.step(150, 1);
    expect(zc.zoom(150)).toBe(175);
    zc.reset();
    expect(zc.zoom(150)).toBe(150);
    expect(readLocalZoom(kv, 'p1')).toBeNull();
  });
  it('keeps presentations apart', () => {
    const kv = mem();
    const slot: ZoomSlot = { local: null };
    const zc = createScreenZoom(kv, slot);
    zc.load('a');
    zc.step(100, -1);
    zc.load('b');
    expect(zc.zoom(100)).toBe(100);
    zc.load('a');
    expect(zc.zoom(100)).toBe(90);
  });
});

describe('participant text size', () => {
  it('defaults to 100 and is stored on the device', () => {
    const kv = mem();
    expect(readPhoneZoom(kv)).toBe(100);
    writePhoneZoom(kv, 150);
    expect(readPhoneZoom(kv)).toBe(150);
    expect(kv.get('zoom:phone')).toBe('150');
    writePhoneZoom(kv, 500);
    expect(readPhoneZoom(kv)).toBe(200);
    writePhoneZoom(kv, 100);
    expect(kv.get('zoom:phone')).toBeNull();
    kv.set('zoom:phone', 'huge');
    expect(readPhoneZoom(kv)).toBe(100);
  });
});
