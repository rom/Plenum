<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import { barWidth, busiestSlides, deckProblems, duration, estimateSeconds, notShown, paceOf, rehearsalTips, runBase, shownSlides, skillKey, SPEEDS, summaryCSV, type RehearsalSummary } from '../lib/rehearsal';
  import type { RehearsalView, Slide } from '../lib/types';
  import AvatarImg from './AvatarImg.svelte';
  import { errorText, navigate, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import { formatTime } from '../lib/format';
  import Icon from './Icon.svelte';
  import Modal from './Modal.svelte';
  import RehearsalBanner from './RehearsalBanner.svelte';

  // Rehearsal controls on the presenter console: the persistent banner, the
  // simulated audience (pause, speed), and "End rehearsal" with its summary.
  let { view, participants, slides = [], summary = $bindable(null) }: { view: RehearsalView; participants: number; slides?: Slide[]; summary?: RehearsalSummary | null } = $props();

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
  const estimate = $derived(summary ? estimateSeconds(summary) : 0);
  const missing = $derived(summary ? notShown(summary) : { hidden: [], skipped: [] });
  const problems = $derived(deckProblems(slides));
  const tips = $derived(summary ? rehearsalTips(summary, problems) : []);
  const overBy = $derived(summary && estimate > 0 ? Math.round(((summary.seconds - estimate) / estimate) * 100) : 0);
  const slideName = (s: { index: number; title: string }) => s.title || t('present.slideOf', { n: s.index + 1, total: summary?.slides.length ?? 0 });

  let csvURL = $state('');
  $effect(() => {
    if (!summary || typeof URL === 'undefined' || !URL.createObjectURL) return;
    const u = URL.createObjectURL(new Blob([summaryCSV(summary)], { type: 'text/csv;charset=utf-8' }));
    csvURL = u;
    return () => URL.revokeObjectURL(u);
  });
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
      {#if estimate > 0}
        <p>{t('rehearsal.estimate', { time: duration(estimate) })} <strong>{overBy > 25 ? t('rehearsal.estimateOver', { pct: overBy }) : overBy < -50 ? t('rehearsal.estimateUnder', { pct: -overBy }) : t('rehearsal.estimateOk')}</strong></p>
      {/if}
      <ul class="facts">
        <li><b>{summary.stats.joined}</b> {t('rehearsal.factJoined')}</li>
        <li><b>{summary.real_participants}</b> {t('rehearsal.factReal')}</li>
        <li><b>{summary.stats.answers}</b> {t('rehearsal.factAnswers')}</li>
        <li><b>{summary.stats.questions}</b> {t('rehearsal.factQuestions')}</li>
        <li><b>{summary.stats.reactions}</b> {t('rehearsal.factReactions')}</li>
      </ul>
      {#if busiest.length}
        <h3>{t('rehearsal.busiest')}</h3>
        <ol>{#each busiest as s (s.id)}<li>{slideName(s)}</li>{/each}</ol>
      {/if}
      <h3 id="{uid}-tps">{t('rehearsal.timePerSlide')}</h3>
      {#if shown.length}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable table must be reachable by keyboard) -->
        <div class="tablewrap" role="region" aria-labelledby="{uid}-tps" tabindex="0">
          <table aria-labelledby="{uid}-tps">
            <thead><tr><th scope="col">#</th><th scope="col">{t('rehearsal.colSlide')}</th><th scope="col">{t('rehearsal.colTime')}</th><th scope="col">{t('rehearsal.colPlanned')}</th><th scope="col">{t('rehearsal.colResponses')}</th><th scope="col">{t('rehearsal.colResult')}</th></tr></thead>
            <tbody>
              {#each shown as s (s.id)}
                {@const pace = paceOf(s.seconds, s.planned ?? 0)}
                <tr>
                  <td>{s.index + 1}</td>
                  <th scope="row">{slideName(s)}{#if s.hidden} <small class="tag">{t('rehearsal.hiddenTag')}</small>{/if}</th>
                  <td><span class="bar" style:width="{(barWidth(s, shown) / 100) * 5}rem" aria-hidden="true"></span>{duration(s.seconds)}</td>
                  <td>{#if s.planned}{duration(s.planned)}{#if pace === 'over' || pace === 'under'} <small class="tag {pace}">{t('rehearsal.pace.' + pace)}</small>{/if}{:else}<span class="muted">{t('rehearsal.noPlan')}</span>{/if}</td>
                  <td>{s.responses}</td>
                  <td>
                    {#if s.mini?.length}
                      <ul class="mini">{#each s.mini as m, i (i)}<li><span class="ml">{m.label}{#if m.correct} <small class="tag ok">{t('rehearsal.correct')}</small>{/if}</span> <b>{m.count}</b></li>{/each}</ul>
                    {:else}<span class="muted">–</span>{/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <p class="muted">{t('rehearsal.noSlides')}</p>
      {/if}
      {#if missing.skipped.length || missing.hidden.length}
        <h3>{t('rehearsal.notShown')}</h3>
        <ul>
          {#each missing.skipped as s (s.id)}<li>{t('rehearsal.skipped', { slide: s.index + 1, title: slideName(s) })}</li>{/each}
          {#each missing.hidden as s (s.id)}<li>{t('rehearsal.hiddenSlide', { slide: s.index + 1, title: slideName(s) })}</li>{/each}
        </ul>
      {/if}
      {#if summary.leaders?.length}
        <h3>{t('rehearsal.leaders')}</h3>
        <ol class="leaders">
          {#each summary.leaders as e (e.rank + e.nickname)}<li><span class="rk">{e.rank}.</span> {#if e.avatar}<AvatarImg id={e.avatar} size="1.6em" /> {/if}<span>{e.nickname}</span> <b>{t('rehearsal.points', { count: e.score })}</b></li>{/each}
        </ol>
      {/if}
      <h3>{t('rehearsal.problems')}</h3>
      {#if problems.length}
        <ul class="probs">
          {#each problems as p (p.id)}
            <li><strong>{t('rehearsal.problemSlide', { slide: p.index + 1, title: p.title || t('editor.untitled') })}</strong>
              <ul>{#each p.keys as k (k)}<li>{t(k)}</li>{/each}</ul>
            </li>
          {/each}
        </ul>
      {:else}
        <p>{slides.length ? t('rehearsal.noProblems') : t('rehearsal.problemsUnknown')}</p>
      {/if}
      <h3>{t('rehearsal.tips')}</h3>
      <ul>{#each tips as k (k)}<li>{t(k)}</li>{/each}</ul>
      <p class="muted" role="note">{t('rehearsal.discarded')}</p>
    </div>
  {/if}
  {#snippet footer()}
    {#if csvURL}<a class="btn" href={csvURL} download="rehearsal-summary.csv"><Icon name="download" size={16} />{t('rehearsal.downloadCSV')}</a>{/if}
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
  th[scope='row'] { font-weight: 600; }
  .tablewrap { overflow-x: auto; }
  .tablewrap:focus-visible { outline: 3px solid var(--focus, var(--primary)); outline-offset: 2px; }
  .tag { display: inline-block; padding: 0 0.4em; border-radius: 4px; border: 1px solid currentColor; font-size: 0.75rem; font-weight: 700; }
  .mini { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.1rem; font-size: 0.85rem; }
  .mini li { display: flex; justify-content: space-between; gap: 0.5rem; }
  .ml { overflow-wrap: anywhere; }
  .leaders { margin: 0; display: grid; gap: 0.2rem; }
  .leaders li { display: flex; align-items: center; gap: 0.4rem; }
  .probs > li { margin-bottom: 0.3rem; }
  .bar { display: inline-block; height: 0.6rem; margin-inline-end: 0.4rem; border-radius: 3px; background: var(--primary); vertical-align: middle; }
</style>
