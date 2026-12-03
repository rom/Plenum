<script lang="ts">
  import type { Grade, GradeItem } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // The presenter's grading queue of a graded free-text quiz: mark each
  // answer correct, partly correct (with points) or incorrect, with an
  // optional comment that the participant sees. Answers are pseudonymous.
  let {
    slideId,
    items,
    points = 1000,
    act,
  }: {
    slideId: string;
    items: GradeItem[];
    points?: number;
    act: (action: string, extra: Record<string, unknown>) => Promise<unknown> | unknown;
  } = $props();

  let filter = $state<'todo' | 'all'>('todo');
  let drafts = $state<Record<string, { status: Grade['status']; points: number; comment: string }>>({});
  let busy = $state('');
  let error = $state('');

  const shown = $derived(filter === 'todo' ? items.filter((i) => !i.grade || i.grade.auto) : items);
  const todo = $derived(items.filter((i) => !i.grade).length);

  function draft(it: GradeItem) {
    return drafts[it.key] ?? { status: it.grade?.status ?? 'correct', points: it.grade?.status === 'partial' ? it.grade.points : Math.round(points / 2), comment: it.grade?.comment ?? '' };
  }
  function edit(it: GradeItem, patch: Partial<{ status: Grade['status']; points: number; comment: string }>) {
    drafts = { ...drafts, [it.key]: { ...draft(it), ...patch } };
  }
  async function save(it: GradeItem, status?: Grade['status']) {
    const d = { ...draft(it), ...(status ? { status } : {}) };
    busy = it.key;
    error = '';
    try {
      await act('grade', { slide: slideId, target: it.key, status: d.status, points: d.status === 'partial' ? d.points : 0, comment: d.comment.trim() });
      const next = { ...drafts };
      delete next[it.key];
      drafts = next;
    } catch {
      error = t('grading.failed');
    } finally {
      busy = '';
    }
  }
  const statuses: Grade['status'][] = ['correct', 'partial', 'incorrect'];
</script>

<div class="gq">
  <div class="head">
    <p class="muted" aria-live="polite">{t('grading.todo', { count: todo, total: items.length })}</p>
    <div class="seg" role="group" aria-label={t('grading.filter')}>
      <button class="btn sm" class:on={filter === 'todo'} aria-pressed={filter === 'todo'} onclick={() => (filter = 'todo')}>{t('grading.toGrade')}</button>
      <button class="btn sm" class:on={filter === 'all'} aria-pressed={filter === 'all'} onclick={() => (filter = 'all')}>{t('grading.all')}</button>
    </div>
  </div>
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  {#if shown.length === 0}
    <p class="muted">{t('grading.empty')}</p>
  {/if}
  <ul>
    {#each shown as it (it.key)}
      {@const d = draft(it)}
      <li>
        <p class="answer">{it.text}</p>
        {#if it.grade}
          <p class="state {it.grade.status}">{t('grading.status.' + it.grade.status)}{it.grade.status === 'partial' ? ` · ${it.grade.points}` : ''}{it.grade.auto ? ` · ${t('grading.auto')}` : ''}</p>
        {/if}
        <fieldset>
          <legend class="sr-only">{t('grading.gradeAnswer', { answer: it.text.slice(0, 60) })}</legend>
          <div class="seg">
            {#each statuses as s (s)}
              <label class="pick" class:on={d.status === s}>
                <input type="radio" name="g-{it.key}" value={s} checked={d.status === s} onchange={() => edit(it, { status: s })} />
                <Icon name={s === 'correct' ? 'check' : s === 'incorrect' ? 'x' : 'minus'} size={14} />{t('grading.status.' + s)}
              </label>
            {/each}
          </div>
          {#if d.status === 'partial'}
            <label class="field small"><span>{t('grading.points', { max: points - 1 })}</span>
              <input type="number" min="1" max={points - 1} value={d.points} oninput={(e) => edit(it, { points: Number((e.currentTarget as HTMLInputElement).value) })} />
            </label>
          {/if}
          <label class="field"><span>{t('grading.comment')} <small class="muted">({t('common.optional')})</small></span>
            <input value={d.comment} maxlength="500" oninput={(e) => edit(it, { comment: (e.currentTarget as HTMLInputElement).value })} />
          </label>
          <button class="btn sm primary" disabled={busy === it.key || (d.status === 'partial' && !(d.points >= 1 && d.points < points))} onclick={() => save(it)}>{t('grading.save')}</button>
        </fieldset>
      </li>
    {/each}
  </ul>
</div>

<style>
  .gq { display: grid; gap: 0.6rem; }
  .head { display: flex; justify-content: space-between; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .muted { color: var(--muted); margin: 0; }
  .err { color: var(--danger); margin: 0; }
  ul { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.6rem; }
  li { border: 1px solid var(--border); border-radius: var(--radius); padding: 0.6rem 0.7rem; background: var(--surface); display: grid; gap: 0.4rem; }
  .answer { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  .state { margin: 0; font-size: 0.85rem; font-weight: 700; }
  .state.correct { color: var(--success); }
  .state.incorrect { color: var(--danger); }
  fieldset { border: 0; padding: 0; margin: 0; display: grid; gap: 0.4rem; }
  .seg { display: flex; flex-wrap: wrap; gap: 0.3rem; }
  .pick { position: relative; display: inline-flex; align-items: center; gap: 0.25rem; padding: 0.3rem 0.6rem; border: 1px solid var(--border); border-radius: 999px; cursor: pointer; font-size: 0.9rem; font-weight: 650; }
  .pick input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: pointer; }
  .pick:focus-within { box-shadow: var(--focus); }
  .pick.on, .btn.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .field { margin: 0; }
</style>
