<script lang="ts">
  // Countdown of a slide (big screen, presenter console and phones): a
  // voting countdown that locks answers at zero, or a clock that is only
  // shown (content slides, timer_end "show"). The server owns the deadline;
  // this only displays it.
  import { formatClock, timerMilestone, timerSecondsLeft } from '../lib/timer';
  import type { TimerView } from '../lib/types';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // skew (server clock minus this device's clock, ms) replaces the
  // serverTime correction when the caller knows it (a participant's own
  // countdown in a self-paced survey).
  let { timer, serverTime, skew, big = false, announce = true }: { timer: TimerView; serverTime: number; skew?: number; big?: boolean; announce?: boolean } = $props();

  // Client clock reading when this frame's server_time arrived.
  const clientAt = $derived.by(() => {
    void serverTime;
    return Date.now();
  });
  let now = $state(Date.now());
  $effect(() => {
    if (!timer.running) return;
    const id = setInterval(() => (now = Date.now()), 250);
    return () => clearInterval(id);
  });
  const left = $derived(skew === undefined ? timerSecondsLeft(timer, serverTime, clientAt, now) : timerSecondsLeft(timer, skew, 0, now));
  const frac = $derived(timer.duration > 0 ? Math.min(1, left / timer.duration) : 0);
  const low = $derived(timer.running && left <= 10 && left > 0);
  const locks = $derived(!!timer.lock);
  const label = $derived(
    timer.expired || left === 0 ? (locks ? ta('timer.up') : ta('timer.upShow')) : timer.running ? ta('timer.left', { time: formatClock(left) }) : ta('timer.paused', { time: formatClock(left) }),
  );

  // Screen readers hear milestones only (each minute, 30/10/5 s, time up),
  // never every second.
  let spoken = $state('');
  $effect(() => {
    if (!announce) return;
    if (timer.expired) spoken = locks ? ta('timer.up') : ta('timer.upShow');
    else if (timer.running && timerMilestone(left)) spoken = label;
  });
</script>

<div class="tm" class:big class:low class:paused={!timer.running && !timer.expired} class:up={timer.expired} role="timer" aria-label={label}>
  <svg viewBox="0 0 40 40" aria-hidden="true">
    <circle cx="20" cy="20" r="17" class="bg" />
    <circle cx="20" cy="20" r="17" class="fg" stroke-dasharray="{frac * 106.8} 106.8" transform="rotate(-90 20 20)" />
  </svg>
  <span class="val" aria-hidden="true">
    {#if timer.expired && locks}<Icon name="lock" size={big ? 32 : 18} />{:else}{formatClock(left)}{/if}
  </span>
  {#if !timer.running && !timer.expired}<span class="pz" aria-hidden="true"><Icon name="pause" size={big ? 18 : 12} /></span>{/if}
</div>
{#if announce}<span class="sr-only" aria-live="polite">{spoken}</span>{/if}

<style>
  .tm { position: relative; width: 3.6rem; height: 3.6rem; display: grid; place-items: center; font-weight: 900; font-variant-numeric: tabular-nums; font-size: 0.85rem; flex: none; }
  .tm.big { width: clamp(4.5rem, 9vw, 10rem); height: clamp(4.5rem, 9vw, 10rem); font-size: clamp(1.1rem, 2.6vw, 3rem); }
  svg { position: absolute; inset: 0; width: 100%; height: 100%; }
  circle { fill: none; stroke-width: 4; }
  .bg { stroke: var(--surface-3); }
  .fg { stroke: var(--primary); stroke-linecap: round; transition: stroke-dasharray 0.25s linear; }
  .paused .fg { stroke: var(--muted); }
  .low .fg, .up .fg { stroke: var(--danger); }
  .low .val { color: var(--danger); animation: pulse 1s infinite; }
  .up .val { color: var(--danger); }
  .pz { position: absolute; bottom: 12%; color: var(--muted); }
  @media (prefers-reduced-motion: reduce) {
    .low .val { animation: none; }
    .fg { transition: none; }
  }
</style>
