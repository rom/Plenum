// Zoom in steps, for the big screen and for the participant's phone.
//
// The big screen's zoom is the presentation setting projector_scale: the
// console and the phone remote change it for every open screen. A screen
// can also be zoomed on its own (hover controls or + / − / 0 on that
// window); that local zoom is remembered on the device, per presentation,
// until the presenter changes the shared zoom again.
//
// The participant's text size is a device preference that applies to every
// presentation joined on it.

import type { Store } from './storage';

/** Zoom steps of the big screen, in percent. */
export const SCREEN_STEPS = [50, 67, 80, 90, 100, 110, 125, 150, 175, 200, 250, 300] as const;
/** Text size steps of the participant view, in percent (WCAG 1.4.4 asks for 200 %). */
export const PHONE_STEPS = [80, 90, 100, 110, 125, 150, 175, 200] as const;
export const ZOOM_DEFAULT = 100;
/** Svelte context key: a function returning the big screen's zoom factor (1 = 100 %). */
export const ZOOM_CONTEXT = 'plenum:screen-zoom';

function num(v: unknown): number {
  return typeof v === 'number' ? v : typeof v === 'string' && v.trim() !== '' ? Number(v) : NaN;
}

/** Clamps a zoom to the range of the steps (rounded); junk gives 100. */
export function clampZoom(steps: readonly number[], v: unknown): number {
  const n = num(v);
  if (!Number.isFinite(n)) return ZOOM_DEFAULT;
  return Math.min(steps[steps.length - 1], Math.max(steps[0], Math.round(n)));
}

/**
 * The next step up (dir 1) or down (dir -1) from current. Values between
 * steps snap to the neighbouring step in that direction; the ends stay put.
 */
export function stepZoom(steps: readonly number[], current: unknown, dir: 1 | -1): number {
  const cur = clampZoom(steps, current);
  if (dir > 0) return steps.find((s) => s > cur) ?? steps[steps.length - 1];
  for (let i = steps.length - 1; i >= 0; i--) if (steps[i] < cur) return steps[i];
  return steps[0];
}

/** The screen zoom steps for a picker, plus the current value when it lies between steps. */
export function zoomChoices(current: unknown): number[] {
  const cur = clampZoom(SCREEN_STEPS, current);
  return SCREEN_STEPS.includes(cur as (typeof SCREEN_STEPS)[number]) ? [...SCREEN_STEPS] : [...SCREEN_STEPS, cur].sort((a, b) => a - b);
}

/** A local zoom of one screen: z, set while the shared zoom was base. */
export interface LocalZoom {
  z: number;
  base: number;
}

const screenKey = (id: string) => 'zoom:screen:' + id;
const PHONE_KEY = 'zoom:phone';

/** Reads the local zoom of a presentation's screen on this device. */
export function readLocalZoom(kv: Store, id: string): LocalZoom | null {
  if (!id) return null;
  const v = kv.getJSON<unknown>(screenKey(id), null);
  if (!v || typeof v !== 'object') return null;
  const { z, base } = v as Record<string, unknown>;
  if (typeof z !== 'number' || typeof base !== 'number' || !Number.isFinite(z) || !Number.isFinite(base)) return null;
  return { z: clampZoom(SCREEN_STEPS, z), base: clampZoom(SCREEN_STEPS, base) };
}

/** Saves (or with null removes) the local zoom of a presentation's screen. */
export function writeLocalZoom(kv: Store, id: string, z: LocalZoom | null): void {
  if (!id) return;
  if (z) kv.setJSON(screenKey(id), z);
  else kv.remove(screenKey(id));
}

/**
 * Whether a local zoom still applies: only while the shared zoom is the one
 * it was set against. A newer change from the console or remote wins.
 */
export function localApplies(local: LocalZoom | null, shared: unknown): local is LocalZoom {
  return !!local && local.base === clampZoom(SCREEN_STEPS, shared);
}

/** The zoom a screen shows: its local zoom if that still applies, else the shared one. */
export function effectiveZoom(shared: unknown, local: LocalZoom | null): number {
  return localApplies(local, shared) ? local.z : clampZoom(SCREEN_STEPS, shared);
}

/** The participant's text size on this device (100 when unset). */
export function readPhoneZoom(kv: Store): number {
  const raw = kv.get(PHONE_KEY);
  return raw == null ? ZOOM_DEFAULT : clampZoom(PHONE_STEPS, raw);
}

export function writePhoneZoom(kv: Store, z: number): void {
  const v = clampZoom(PHONE_STEPS, z);
  if (v === ZOOM_DEFAULT) kv.remove(PHONE_KEY);
  else kv.set(PHONE_KEY, String(v));
}

/**
 * How much the big screen's chrome (join bar, logo, controls) grows with the
 * zoom: less than the content, so a zoomed-in slide keeps its space and a
 * zoomed-out one keeps a readable join code.
 */
export function chromeScale(zoom: number): number {
  const f = Math.sqrt(clampZoom(SCREEN_STEPS, zoom) / 100);
  return Math.round(Math.min(1.5, Math.max(0.8, f)) * 1000) / 1000;
}

/** Holder of a screen's local zoom; components pass a $state object so changes render. */
export interface ZoomSlot {
  local: LocalZoom | null;
}

/** The local zoom of one big screen window (screen view, embed). */
export interface ScreenZoom {
  /** Loads the local zoom remembered for a presentation (no-op for the same id). */
  load(id: string): void;
  /** Drops the local zoom once the shared zoom changed (the presenter zoomed). */
  follow(shared: unknown): void;
  /** The zoom to show. */
  zoom(shared: unknown): number;
  /** True while this screen shows its own zoom instead of the presenter's. */
  isLocal(shared: unknown): boolean;
  step(shared: unknown, dir: 1 | -1): void;
  /** Back to the presenter's zoom. */
  reset(): void;
}

export function createScreenZoom(kv: Store, slot: ZoomSlot): ScreenZoom {
  let id = '';
  const save = (v: LocalZoom | null) => {
    slot.local = v;
    writeLocalZoom(kv, id, v);
  };
  return {
    load(next) {
      if (next === id) return;
      id = next;
      slot.local = readLocalZoom(kv, id);
    },
    follow(shared) {
      if (slot.local && !localApplies(slot.local, shared)) save(null);
    },
    zoom(shared) {
      return effectiveZoom(shared, slot.local);
    },
    isLocal(shared) {
      return localApplies(slot.local, shared);
    },
    step(shared, dir) {
      const base = clampZoom(SCREEN_STEPS, shared);
      const z = stepZoom(SCREEN_STEPS, effectiveZoom(shared, slot.local), dir);
      save(z === base ? null : { z, base });
    },
    reset() {
      save(null);
    },
  };
}

