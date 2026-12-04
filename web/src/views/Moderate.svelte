<script lang="ts">
  import { ask } from '../state/ask.svelte';
  // Q&A moderator view (/moderate/:id) and speaker view (/speaker/:id,
  // "my questions"). Works with the moderator share role: it uses only the
  // Q&A moderation endpoints, never the presenter controls.
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../lib/api';
  import { formatCode } from '../lib/code';
  import { followStatuses, followupCounts, followupOf, labelColors, labelsOf, publicReplies, qaStatus, type Person } from '../lib/qa';
  import { personLabel } from '../lib/sharing';
  import type { FollowStatus, LabelView } from '../lib/types';
  import { app } from '../state/app.svelte';
  import { t, lang } from '../state/i18n.svelte';
  import { presenterLive } from '../state/presenter.svelte';
  import Shell from '../components/Shell.svelte';
  import QAModerator from '../components/QAModerator.svelte';
  import Icon from '../components/Icon.svelte';
  import MoreFormats from '../components/MoreFormats.svelte';
  import { extraFormats } from '../lib/exportformats';

  let props: { id: string } = $props();
  const id = untrack(() => props.id);
  const speaker = untrack(() => app.route.name === 'speaker');
  const live = presenterLive(id, { moderator: true });
  onDestroy(() => live.stop());

  let tab = $state<'questions' | 'followup' | 'labels'>('questions');
  let people = $state<Person[]>([]);
  let now = $state(Date.now());
  const clock = setInterval(() => (now = Date.now()), 30000);
  onDestroy(() => clearInterval(clock));

  const f = $derived(live.frame);
  const me = $derived(app.me?.user.id ?? '');
  const labels = $derived(f?.labels ?? []);
  const mineQs = $derived((f?.questions ?? []).filter((q) => !speaker || q.assignee === me));
  const counts = $derived(followupCounts(mineQs));
  const pending = $derived((f?.questions ?? []).filter((q) => q.status === 'pending').length);
  const openLine = $derived(f ? qaStatus(f.settings, now, lang()) : null);
  const base = `/api/v1/presentations/${id}/qa`;

  async function loadPeople() {
    try {
      people = await api.get<Person[]>(base + '/assignees');
    } catch {
      /* the list only names people; moderation still works */
    }
  }
  loadPeople();
  // Someone new was assigned (by another moderator): refresh the names.
  $effect(() => {
    const unknown = (f?.questions ?? []).some((q) => q.assignee && !people.some((p) => p.id === q.assignee));
    if (unknown) untrack(loadPeople);
  });

  const ownerName = (uid: string | undefined) => {
    if (!uid) return '';
    const p = people.find((x) => x.id === uid);
    return p ? personLabel(p) : t('qa.someone');
  };

  // Labels tab.
  let newName = $state('');
  let newColor = $state<string>('blue');
  async function addLabel(e: SubmitEvent) {
    e.preventDefault();
    if (!newName.trim()) return;
    if (await live.qa('label_create', { name: newName, color: newColor })) newName = '';
  }
  function renameLabel(l: LabelView, name: string) {
    if (name.trim() && name !== l.name) live.qa('label_update', { label: l.id, name });
  }
  async function deleteLabel(l: LabelView) {
    if (await ask(t('qa.confirmDeleteLabel', { name: l.name }), { danger: true })) live.qa('label_delete', { label: l.id });
  }
</script>

<Shell wide>
  {#if live.error}
    <p class="error-text" role="alert">{live.error}</p>
  {:else if !f}
    <div class="center pad" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
  {:else}
    <div class="head">
      <div>
        <h1>{speaker ? t('qa.speakerTitle') : t('qa.moderatorTitle')}</h1>
        <p class="muted">
          {f.title} · {t('dash.code', { code: formatCode(f.code) })}
          · {#if f.state.active}<span class="pill live">{t('dash.live')}</span>{:else}<span class="pill">{t('qa.notLive')}</span>{/if}
          {#if openLine} · <span>{t(openLine.key, openLine.params)}</span>{/if}
          {#if !f.settings.qa_enabled} · <span class="pill">{t('qa.disabled')}</span>{/if}
        </p>
      </div>
      <span class="spacer"></span>
      {#if speaker}
        <a class="btn sm" href="/moderate/{id}"><Icon name="list" size={16} />{t('qa.allQuestions')}</a>
      {:else}
        <a class="btn sm" href="/speaker/{id}"><Icon name="user" size={16} />{t('qa.myQuestions')}</a>
      {/if}
    </div>

    <div class="tabs" role="tablist" aria-label={t('qa.moderatorTitle')}>
      <button role="tab" id="tab-q" aria-controls="panel" aria-selected={tab === 'questions'} onclick={() => (tab = 'questions')}><Icon name="question" size={16} />{t('qa.questions')}{#if pending && !speaker}<span class="badge" aria-label={t('qa.pendingCount', { count: pending })}>{pending}</span>{/if}</button>
      <button role="tab" id="tab-f" aria-controls="panel" aria-selected={tab === 'followup'} onclick={() => (tab = 'followup')}><Icon name="clipboard" size={16} />{t('qa.followupList')}</button>
      {#if !speaker}<button role="tab" id="tab-l" aria-controls="panel" aria-selected={tab === 'labels'} onclick={() => (tab = 'labels')}><Icon name="tag" size={16} />{t('qa.labels')}</button>{/if}
    </div>

    <div id="panel" class="card panel" role="tabpanel" aria-labelledby={tab === 'questions' ? 'tab-q' : tab === 'followup' ? 'tab-f' : 'tab-l'}>
      {#if tab === 'questions'}
        <QAModerator questions={f.questions} {labels} {people} {me} mine={speaker} send={live.qa} />
      {:else if tab === 'followup'}
        <div class="fuhead">
          <p class="muted">{#each followStatuses as s, i (s)}{i ? ' · ' : ''}{t('qa.follow.' + s)}: <strong>{counts[s]}</strong>{/each}</p>
          <span class="spacer"></span>
          <a class="btn sm" href="{base}/followup/export/csv" download><Icon name="download" size={16} />CSV</a>
          <a class="btn sm" href="{base}/followup/export/xlsx" download><Icon name="download" size={16} />Excel</a>
          <MoreFormats small formats={extraFormats} href={(f) => `${base}/followup/export/${f}`} />
        </div>
        {#if f.settings.qa_publish_followup}<p class="hint"><Icon name="globe" size={16} /> {t('qa.followupPublished')}</p>{/if}
        <div class="tablewrap">
          <table>
            <caption class="sr-only">{t('qa.followupList')}</caption>
            <thead><tr><th scope="col">{t('qa.question')}</th><th scope="col">{t('a11y.votes')}</th><th scope="col">{t('qa.owner')}</th><th scope="col">{t('qa.status')}</th><th scope="col">{t('qa.answer')}</th></tr></thead>
            <tbody>
              {#each mineQs.filter((q) => q.status !== 'hidden') as q (q.id)}
                <tr>
                  <td>{q.body}{#each labelsOf(q, labels) as l (l.id)} <span class="chip" style:background={l.bg} style:color={l.fg}>{l.name}</span>{/each}</td>
                  <td>{q.votes}</td>
                  <td>{ownerName(q.assignee) || '—'}</td>
                  <td>
                    <label class="sr-only" for="fu-{q.id}">{t('qa.status')}: {q.body}</label>
                    <select id="fu-{q.id}" value={followupOf(q)} onchange={(e) => live.qa('followup', { target: q.id, status: (e.currentTarget as HTMLSelectElement).value as FollowStatus })}>
                      {#each followStatuses as s (s)}<option value={s}>{t('qa.follow.' + s)}</option>{/each}
                    </select>
                  </td>
                  <td>{publicReplies(q.replies).map((r) => r.body).join('\n\n') || '—'}</td>
                </tr>
              {:else}
                <tr><td colspan="5" class="muted">{t('part.noQuestions')}</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <form class="newlabel" onsubmit={addLabel}>
          <label class="field"><span>{t('qa.labelName')}</span><input bind:value={newName} maxlength="40" required /></label>
          <label class="field"><span>{t('qa.labelColor')}</span>
            <select bind:value={newColor}>{#each labelColors as c (c)}<option value={c}>{t('qa.color.' + c)}</option>{/each}</select>
          </label>
          <button class="btn primary" type="submit" disabled={!newName.trim()}><Icon name="plus" size={16} />{t('qa.addLabel')}</button>
        </form>
        {#if labels.length === 0}<p class="muted">{t('qa.noLabels')}</p>{/if}
        <ul class="labels">
          {#each labels as l (l.id)}
            <li>
              <span class="chip" style:background={l.bg} style:color={l.fg}><Icon name="tag" size={12} />{l.name}</span>
              <label class="sr-only" for="ln-{l.id}">{t('qa.labelName')}: {l.name}</label>
              <input id="ln-{l.id}" value={l.name} maxlength="40" onchange={(e) => renameLabel(l, (e.currentTarget as HTMLInputElement).value)} />
              <label class="sr-only" for="lc-{l.id}">{t('qa.labelColor')}: {l.name}</label>
              <select id="lc-{l.id}" value={l.color} onchange={(e) => live.qa('label_update', { label: l.id, color: (e.currentTarget as HTMLSelectElement).value })}>
                {#each labelColors as c (c)}<option value={c}>{t('qa.color.' + c)}</option>{/each}
              </select>
              <button class="btn sm danger icon" type="button" aria-label="{t('qa.deleteLabel')}: {l.name}" onclick={() => deleteLabel(l)}><Icon name="trash" size={16} /></button>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  {/if}
</Shell>

<style>
  .pad { padding: 3rem; }
  .head { display: flex; align-items: flex-end; gap: 0.6rem; flex-wrap: wrap; margin-bottom: 1rem; }
  .head h1 { margin: 0 0 0.2rem; }
  .head p { margin: 0; }
  .tabs { display: flex; gap: 0.3rem; flex-wrap: wrap; margin-bottom: 0.6rem; }
  .tabs button { display: inline-flex; align-items: center; gap: 0.4rem; min-height: 44px; padding: 0.4rem 0.9rem; border-radius: var(--radius-sm); border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; font-weight: 650; cursor: pointer; }
  .tabs button[aria-selected='true'] { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .badge { background: var(--danger); color: #fff; border-radius: 999px; padding: 0 0.45em; font-size: 0.8em; }
  .panel { padding: 1rem; }
  .fuhead { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .tablewrap { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; }
  th, td { text-align: left; padding: 0.5rem; border-bottom: 1px solid var(--border); vertical-align: top; white-space: pre-line; }
  .chip { display: inline-flex; align-items: center; gap: 0.25em; padding: 0.1rem 0.55rem; border-radius: 999px; font-size: 0.8rem; font-weight: 700; border: 1px solid currentColor; }
  .newlabel { display: flex; flex-wrap: wrap; gap: 0.6rem; align-items: end; }
  .labels { list-style: none; padding: 0; margin: 1rem 0 0; display: grid; gap: 0.5rem; }
  .labels li { display: flex; gap: 0.5rem; align-items: center; flex-wrap: wrap; }
  .hint { display: flex; gap: 0.4rem; align-items: center; }
</style>
