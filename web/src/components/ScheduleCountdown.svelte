<script lang="ts">
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import { crossedMilestone, formatCountdown, milestoneText, type ParticipantSchedule } from '../lib/schedule';
  import { formatDateTime } from '../lib/format';
  import { audienceLang, audienceT } from '../state/audience.svelte';
  const ta = audienceT();
  const alang = audienceLang();

  // The waiting page of a scheduled start: when it starts (in the
  // audience's language), a visible countdown and, for screen readers,
  // announcements at a few milestones only (not every second).
  let { code, headers, initial }: { code: string; headers: () => Record<string, string>; initial: ParticipantSchedule } = $props();

  let sched = $state<ParticipantSchedule>(untrack(() => initial));
  let skew = $state(untrack(() => initial.server_time - Date.now()));
  let now = $state(Date.now());
  let said = $state('');
  let prev: number | undefined;

  async function refresh() {
    try {
      const r = await api.get<{ schedule: ParticipantSchedule | null }>(`/api/v1/live/${encodeURIComponent(code)}/schedule`, headers());
      if (r.schedule) {
        sched = r.schedule;
        skew = r.schedule.server_time - Date.now();
      }
    } catch {
      // Keep counting with what we have; the live stream shows the start.
    }
  }

  $effect(() => {
    const tick = setInterval(() => (now = Date.now()), 1000);
    // Refresh now and then (a skipped or moved start), more often near it.
    let poll: ReturnType<typeof setTimeout>;
    const next = () => {
      const left = sched.starts_at - (Date.now() + skew);
      poll = setTimeout(async () => {
        await refresh();
        next();
      }, left > 600_000 ? 120_000 : left > 0 ? 30_000 : 10_000);
    };
    next();
    return () => {
      clearInterval(tick);
      clearTimeout(poll);
    };
  });

  const left = $derived(Math.max(0, sched.starts_at - (now + skew)));
  const secs = $derived(Math.ceil(left / 1000));
  $effect(() => {
    const s = secs;
    const m = crossedMilestone(prev, s);
    prev = s;
    if (m !== null) {
      const x = milestoneText(m);
      said = ta(x.key, x.params);
    }
  });
</script>

<div class="sched">
  {#if sched.status === 'upcoming'}
    <p class="when">{ta('schedule.startsAt', { when: formatDateTime(sched.starts_at, alang()) })}</p>
    <p class="clock" role="timer" aria-live="off"><span class="sr-only">{ta('schedule.timeLeft')} </span>{left > 0 ? formatCountdown(left, ta('schedule.dayUnit')) : ta('schedule.startingNow')}</p>
    <p class="muted">{ta('schedule.noAnswersYet')}</p>
  {:else if sched.ends_at}
    <p class="when">{ta('schedule.openUntil', { when: formatDateTime(sched.ends_at, alang()) })}</p>
  {/if}
  <p class="sr-only" aria-live="polite" aria-atomic="true">{said}</p>
</div>

<style>
  .sched { display: grid; gap: 0.3rem; justify-items: center; text-align: center; }
  .when { font-weight: 650; margin: 0; }
  .clock { font-size: clamp(2rem, 9vw, 3.4rem); font-weight: 900; font-variant-numeric: tabular-nums; margin: 0.2rem 0; }
</style>
