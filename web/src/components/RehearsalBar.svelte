<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import { barWidth, busiestSlides, duration, runBase, shownSlides, skillKey, SPEEDS, type RehearsalSummary } from '../lib/rehearsal';
  import type { RehearsalView } from '../lib/types';
  import { errorText, navigate, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import { formatTime } from '../lib/format';
  import Icon from './Icon.svelte';
  import Modal from './Modal.svelte';
  import RehearsalBanner from './RehearsalBanner.svelte';

  // Rehearsal controls on the presenter console: the persistent banner, the
  // simulated audience (pause, speed), and "End rehearsal" with its summary.
  let { view, participants, summary = $bindable(null) }: { view: RehearsalView; participants: number; summary?: RehearsalSummary | null } = $props();

  const uid = 'rhb-' + Math.random().toString(36).slice(2, 8);
  let paused = $state(untrack(() => view.paused));
  let speed = $state(untrack(() => view.speed || 1));
  let ending = $state(false);
  let summaryOpen = $state(false);
  $effect(() => {
    paused = view.paused;
    speed = view.speed || 1;
  });
  $effect(() => {
    if (summary) summaryOpen = true;
  });

  const real = $derived(Math.max(0, participants - view.joined));
  const until = $derived(formatTime(view.expires_at, lang()));

  async function sim(change: { paused?: boolean; speed?: number }) {
    try {
      await api.post(runBase(view.id) + '/sim', change);
      if (change.paused !== undefined) paused = change.paused;
      if (change.speed !== undefined) speed = change.speed;
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function end() {
    if (ending || !(await ask(t('rehearsal.endConfirm'), { danger: true, confirm: t('rehearsal.end') }))) return;
    ending = true;
    try {
      summary = await api.del<RehearsalSummary>(runBase(view.id));
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      ending = false;
    }
  }

  // Closing the summary leaves the console: the run no longer exists.
  $effect(() => {
    if (summary && !summaryOpen) untrack(() => navigate('/dashboard'));
  });

  const shown = $derived(summary ? shownSlides(summary) : []);
  const busiest = $derived(summary ? busiestSlides(summary) : []);
</script>

<div class="rbar {view.mode}" role="region" aria-label={view.mode === 'demo' ? t('rehearsal.badgeDemo') : t('rehearsal.badge')}>
  <RehearsalBanner mode={view.mode} />
  <span class="txt">{view.mode === 'demo' ? t('rehearsal.consoleDemo') : t('rehearsal.console')}</span>
  <span class="stat"><Icon name="users" size={16} />{t('rehearsal.simulated', { joined: view.joined, total: view.synthetic })}</span>
  {#if view.allow_join}<span class="stat"><Icon name="phone" size={16} />{t('rehearsal.realPhones', { count: real })}</span>{/if}
  <span class="stat muted">{t('rehearsal.skillShort', { skill: t('rehearsal.skill.' + skillKey(view.skill)) })}</span>
  <span class="spacer"></span>
  <button class="btn sm" onclick={() => sim({ paused: !paused })}>
    <Icon name={paused ? 'play' : 'pause'} size={16} />{paused ? t('rehearsal.resume') : t('rehearsal.pause')}
  </button>
  <span class="speed">
    <label for="{uid}-speed">{t('rehearsal.speed')}</label>
    <select id="{uid}-speed" class="sm" value={speed} onchange={(e) => sim({ speed: parseFloat((e.currentTarget as HTMLSelectElement).value) })}>
      {#each SPEEDS as s (s)}<option value={s}>{s}×</option>{/each}
    </select>
  </span>
  <span class="muted until">{t('rehearsal.until', { time: until })}</span>
  <button class="btn sm danger" onclick={end} disabled={ending}><Icon name="stop" size={16} />{t('rehearsal.end')}</button>
</div>

<Modal bind:open={summaryOpen} title={t('rehearsal.summary')} wide>
  {#if summary}
    <div class="stack sum">
      <p>{t('rehearsal.summaryIntro', { time: duration(summary.seconds) })}</p>
      <ul class="facts">
        <li><b>{summary.stats.joined}</b> {t('rehearsal.factJoined')}</li>
        <li><b>{summary.real_participants}</b> {t('rehearsal.factReal')}</li>
        <li><b>{summary.stats.answers}</b> {t('rehearsal.factAnswers')}</li>
        <li><b>{summary.stats.questions}</b> {t('rehearsal.factQuestions')}</li>
        <li><b>{summary.stats.reactions}</b> {t('rehearsal.factReactions')}</li>
      </ul>
      {#if busiest.length}
        <h3>{t('rehearsal.busiest')}</h3>
        <ol>{#each busiest as s (s.id)}<li>{s.title || t('present.slideOf', { n: s.index + 1, total: summary.slides.length })}</li>{/each}</ol>
      {/if}
      <h3>{t('rehearsal.timePerSlide')}</h3>
      {#if shown.length}
        <table>
          <thead><tr><th scope="col">#</th><th scope="col">{t('rehearsal.colSlide')}</th><th scope="col">{t('rehearsal.colTime')}</th><th scope="col">{t('rehearsal.colResponses')}</th></tr></thead>
          <tbody>
            {#each shown as s (s.id)}
              <tr>
                <td>{s.index + 1}</td>
                <td>{s.title}</td>
                <td><span class="bar" style:width="{(barWidth(s, shown) / 100) * 5}rem" aria-hidden="true"></span>{duration(s.seconds)}</td>
                <td>{s.responses}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      {:else}
        <p class="muted">{t('rehearsal.noSlides')}</p>
      {/if}
      <p class="muted" role="note">{t('rehearsal.discarded')}</p>
    </div>
  {/if}
  {#snippet footer()}
    <button class="btn primary" onclick={() => (summaryOpen = false)}>{t('rehearsal.done')}</button>
  {/snippet}
</Modal>

<style>
  .rbar { display: flex; align-items: center; gap: 0.7rem; flex-wrap: wrap; padding: 0.5rem 1rem; background: #fff4e5; color: #3b1d00; border-bottom: 2px solid #7a2e00; }
  .rbar.demo { background: #efeaff; color: #1f1452; border-bottom-color: #3d2a8c; }
  .rbar .muted { color: inherit; opacity: 0.85; }
  .txt { font-weight: 650; }
  .stat { display: inline-flex; align-items: center; gap: 0.3rem; font-weight: 700; font-size: 0.9rem; }
  /* The label and its select stay together and the select only as wide as its options (forms make selects full width). */
  .speed { display: inline-flex; align-items: center; gap: 0.4rem; font-weight: 650; font-size: 0.9rem; }
  select.sm { width: auto; min-height: 36px; padding: 0.2rem 0.4rem; border-radius: var(--radius-sm); border: 1px solid currentColor; background: #fff; color: #1a1a1a; font: inherit; }
  .until { font-size: 0.85rem; }
  .facts { display: flex; flex-wrap: wrap; gap: 0.5rem 1.2rem; list-style: none; padding: 0; margin: 0; }
  .sum h3 { font-size: 1rem; margin: 0.5rem 0 0; }
  .sum ol { margin: 0; }
  table { width: 100%; border-collapse: collapse; font-size: 0.92rem; }
  th, td { text-align: start; padding: 0.35rem 0.5rem; border-bottom: 1px solid var(--border); }
  td:nth-child(3) { position: relative; min-width: 8rem; }
  .bar { display: inline-block; height: 0.6rem; margin-inline-end: 0.4rem; border-radius: 3px; background: var(--primary); vertical-align: middle; }
</style>
