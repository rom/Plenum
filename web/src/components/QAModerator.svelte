<script lang="ts">
  import { ask } from '../state/ask.svelte';
  // Moderator list of Q&A questions: approve, hide, mark answered, delete,
  // written replies (public answers or private notes), labels, assignment
  // to a speaker, follow-up status, and merging duplicates. Used by the
  // presenter console (compact) and the moderator / speaker view.
  import type { FollowStatus, LabelView, QuestionView } from '../lib/types';
  import { filterQuestions, followStatuses, followupOf, labelsOf, type Person, type QAFilter } from '../lib/qa';
  import { personLabel } from '../lib/sharing';
  import Icon from './Icon.svelte';
  import { t, lang } from '../state/i18n.svelte';
  import { formatDateTime } from '../lib/format';

  let {
    questions,
    labels = [],
    people = [],
    me = '',
    mine = false,
    compact = false,
    send,
  }: {
    questions: QuestionView[];
    labels?: LabelView[];
    people?: Person[];
    me?: string;
    /** Speaker view: only questions assigned to me. */
    mine?: boolean;
    compact?: boolean;
    send: (action: string, extra?: Record<string, unknown>) => Promise<string | undefined>;
  } = $props();

  let filter = $state<QAFilter>({ text: '', status: '', label: '', assignee: '', followup: '' });
  let selected = $state<string[]>([]);
  let primary = $state('');
  let replyFor = $state('');
  let replyBody = $state('');
  let replyPublic = $state(true);
  let replyAnswered = $state(true);
  let editing = $state<{ q: string; r: string; body: string } | null>(null);
  let status = $state('');

  const shown = $derived(filterQuestions(questions, { ...filter, assignee: mine ? me : filter.assignee }));
  const byId = $derived(new Map(questions.map((q) => [q.id, q])));
  const nameOf = (id: string | undefined) => {
    if (!id) return '';
    const p = people.find((x) => x.id === id);
    return p ? personLabel(p) : t('qa.someone');
  };
  const when = (ms: number) => formatDateTime(ms, lang(), 'short');

  async function run(action: string, extra: Record<string, unknown>, done?: string) {
    const out = await send(action, extra);
    if (done) status = done;
    return out;
  }

  function toggleSelect(id: string, on: boolean) {
    selected = on ? [...selected, id] : selected.filter((x) => x !== id);
    if (!selected.includes(primary)) primary = selected[0] ?? '';
  }

  async function merge() {
    const p = primary || selected[0];
    const ids = selected.filter((x) => x !== p);
    if (!p || ids.length === 0) return;
    await run('merge', { target: p, ids }, t('qa.mergedAnnounce', { count: ids.length }));
    selected = [];
    primary = '';
  }

  function openReply(id: string) {
    replyFor = replyFor === id ? '' : id;
    replyBody = '';
    replyPublic = true;
    replyAnswered = true;
  }

  async function postReply(e: SubmitEvent, id: string) {
    e.preventDefault();
    if (!replyBody.trim()) return;
    const ok = await run('reply', { target: id, body: replyBody, visibility: replyPublic ? 'public' : 'private', mark_answered: replyPublic && replyAnswered });
    if (ok) {
      status = replyPublic ? t('qa.replyPublished') : t('qa.noteSaved');
      replyFor = '';
      replyBody = '';
    }
  }

  async function saveEdit(e: SubmitEvent) {
    e.preventDefault();
    if (!editing || !editing.body.trim()) return;
    await run('reply_edit', { target: editing.q, reply: editing.r, body: editing.body }, t('common.saved'));
    editing = null;
  }

  function toggleLabel(q: QuestionView, id: string, on: boolean) {
    const cur = q.labels ?? [];
    run('labels', { target: q.id, labels: on ? [...cur, id] : cur.filter((x) => x !== id) });
  }

  async function del(q: QuestionView) {
    if (await ask(t('qa.confirmDelete'), { danger: true })) run('delete', { target: q.id }, t('qa.deleted'));
  }
</script>

<div class="qam" class:compact>
  {#if !compact}
    <fieldset class="filters">
      <legend class="sr-only">{t('qa.filters')}</legend>
      <label class="f"><span>{t('qa.search')}</span><input type="search" bind:value={filter.text} /></label>
      <label class="f"><span>{t('qa.status')}</span>
        <select bind:value={filter.status}>
          <option value="">{t('qa.all')}</option>
          {#each ['pending', 'visible', 'answered', 'hidden'] as s (s)}<option value={s}>{t('qa.mod.' + s)}</option>{/each}
        </select>
      </label>
      <label class="f"><span>{t('qa.followup')}</span>
        <select bind:value={filter.followup}>
          <option value="">{t('qa.all')}</option>
          {#each followStatuses as s (s)}<option value={s}>{t('qa.follow.' + s)}</option>{/each}
        </select>
      </label>
      {#if labels.length}
        <label class="f"><span>{t('qa.label')}</span>
          <select bind:value={filter.label}>
            <option value="">{t('qa.all')}</option>
            {#each labels as l (l.id)}<option value={l.id}>{l.name}</option>{/each}
          </select>
        </label>
      {/if}
      {#if !mine}
        <label class="f"><span>{t('qa.assignee')}</span>
          <select bind:value={filter.assignee}>
            <option value="">{t('qa.anyone')}</option>
            {#if me}<option value={me}>{t('qa.me')}</option>{/if}
            <option value="none">{t('qa.unassigned')}</option>
            {#each people.filter((p) => p.id !== me) as p (p.id)}<option value={p.id}>{personLabel(p)}</option>{/each}
          </select>
        </label>
      {/if}
    </fieldset>
  {/if}

  {#if selected.length > 1}
    <div class="mergebar card" role="group" aria-label={t('qa.merge')}>
      <label class="f"><span>{t('qa.mergeInto')}</span>
        <select bind:value={primary}>
          {#each selected as id (id)}<option value={id}>{byId.get(id)?.body.slice(0, 80)}</option>{/each}
        </select>
      </label>
      <button class="btn primary sm" type="button" onclick={merge}><Icon name="link" size={16} />{t('qa.mergeCount', { count: selected.length - 1 })}</button>
      <button class="btn sm ghost" type="button" onclick={() => ((selected = []), (primary = ''))}>{t('common.cancel')}</button>
    </div>
  {/if}

  <p class="sr-only" role="status" aria-live="polite">{status}</p>

  {#if shown.length === 0}
    <p class="empty muted">{mine ? t('qa.noneMine') : t('part.noQuestions')}</p>
  {:else}
    <ul class="list">
      {#each shown as q (q.id)}
        {@const fu = followupOf(q)}
        {@const qLabels = labelsOf(q, labels)}
        <li class="item" class:pending={q.status === 'pending'} class:hidden={q.status === 'hidden'} aria-labelledby="q-{q.id}">
          <div class="head">
            <span class="votes" aria-label="{q.votes} {t('a11y.votes')}"><Icon name="thumbs-up" size={16} />{q.votes}</span>
            <p class="body" id="q-{q.id}">{q.body}</p>
            <label class="sel"><input type="checkbox" checked={selected.includes(q.id)} onchange={(e) => toggleSelect(q.id, (e.currentTarget as HTMLInputElement).checked)} /><span class="sr-only">{t('qa.selectForMerge')}: {q.body}</span></label>
          </div>
          <div class="meta">
            {#if q.nickname}<span>{q.nickname}</span>{/if}
            {#if q.pinned}<span class="pill"><Icon name="pin" size={12} />{t('qa.pinned')}</span>{/if}
            <span class="pill">{t('qa.mod.' + q.status)}</span>
            <span class="pill fu-{fu}">{t('qa.follow.' + fu)}</span>
            {#each qLabels as l (l.id)}<span class="chip" style:background={l.bg} style:color={l.fg}><Icon name="tag" size={12} />{l.name}</span>{/each}
            {#if q.assignee}<span class="pill"><Icon name="user" size={12} /><span class="sr-only">{t('qa.assignee')}:</span> {nameOf(q.assignee)}</span>{/if}
            {#if q.merged?.length}<span class="pill"><Icon name="link" size={12} />{t('qa.mergedCount', { count: q.merged.length })}</span>{/if}
          </div>

          <div class="row acts">
            {#if q.status !== 'visible' && q.status !== 'answered'}<button class="btn sm" type="button" onclick={() => run('status', { target: q.id, status: 'visible' }, t('qa.approved'))}><Icon name="check" size={16} />{q.status === 'pending' ? t('present.approve') : t('present.show')}</button>{/if}
            {#if q.status !== 'answered'}<button class="btn sm" type="button" onclick={() => run('status', { target: q.id, status: 'answered' }, t('qa.markedAnswered'))}><Icon name="check" size={16} />{t('present.markAnswered')}</button>{/if}
            {#if q.status !== 'hidden'}<button class="btn sm" type="button" onclick={() => run('status', { target: q.id, status: 'hidden' }, t('qa.hidden'))}><Icon name="eye-off" size={16} />{t('present.hide')}</button>{/if}
            {#if q.pinned}<button class="btn sm" type="button" onclick={() => run('unpin', {}, t('qa.unpinnedDone'))}><Icon name="pin" size={16} />{t('qa.unpin')}</button>
            {:else if q.status === 'visible'}<button class="btn sm" type="button" onclick={() => run('pin', { target: q.id }, t('qa.pinnedDone'))}><Icon name="pin" size={16} />{t('qa.pin')}</button>{/if}
            <button class="btn sm" type="button" aria-expanded={replyFor === q.id} aria-controls="reply-{q.id}" onclick={() => openReply(q.id)}><Icon name="chat" size={16} />{t('qa.reply')}</button>
            <button class="btn sm danger icon" type="button" aria-label="{t('present.deleteQuestion')}: {q.body}" onclick={() => del(q)}><Icon name="trash" size={16} /></button>
          </div>

          {#if replyFor === q.id}
            <form class="reply" id="reply-{q.id}" onsubmit={(e) => postReply(e, q.id)}>
              <label class="field"><span>{t('qa.replyText')}</span><textarea rows="3" maxlength="2000" bind:value={replyBody} required></textarea></label>
              <fieldset class="vis">
                <legend>{t('qa.visibility')}</legend>
                <label class="check"><input type="radio" name="vis-{q.id}" checked={replyPublic} onchange={() => (replyPublic = true)} />{t('qa.public')}</label>
                <label class="check"><input type="radio" name="vis-{q.id}" checked={!replyPublic} onchange={() => (replyPublic = false)} />{t('qa.private')}</label>
              </fieldset>
              {#if replyPublic}<label class="check"><input type="checkbox" bind:checked={replyAnswered} />{t('qa.markAnsweredToo')}</label>{/if}
              <div class="row"><button class="btn primary sm" type="submit" disabled={!replyBody.trim()}><Icon name="send" size={16} />{replyPublic ? t('qa.publish') : t('qa.saveNote')}</button>
                <button class="btn sm ghost" type="button" onclick={() => (replyFor = '')}>{t('common.cancel')}</button></div>
            </form>
          {/if}

          {#if q.replies?.length}
            <ul class="replies" aria-label={t('qa.replies')}>
              {#each q.replies as r (r.id)}
                <li class:private={r.visibility === 'private'}>
                  <p class="rmeta"><strong>{r.visibility === 'private' ? t('qa.privateNote') : t('qa.publicAnswer')}</strong> · {r.author_name} · {when(r.created_at)}</p>
                  {#if editing?.r === r.id}
                    <form onsubmit={saveEdit}>
                      <label class="field"><span>{t('qa.replyText')}</span><textarea rows="3" maxlength="2000" bind:value={editing.body}></textarea></label>
                      <div class="row"><button class="btn sm primary" type="submit">{t('common.save')}</button><button class="btn sm ghost" type="button" onclick={() => (editing = null)}>{t('common.cancel')}</button></div>
                    </form>
                  {:else}
                    <p class="rbody">{r.body}</p>
                    <div class="row">
                      <button class="btn sm ghost" type="button" onclick={() => (editing = { q: q.id, r: r.id, body: r.body })}><Icon name="edit" size={14} />{t('qa.edit')}</button>
                      <button class="btn sm ghost" type="button" onclick={() => run('reply_edit', { target: q.id, reply: r.id, visibility: r.visibility === 'private' ? 'public' : 'private' }, t('common.saved'))}>{r.visibility === 'private' ? t('qa.makePublic') : t('qa.makePrivate')}</button>
                      <button class="btn sm ghost" type="button" aria-label="{t('qa.deleteReply')}: {r.body.slice(0, 40)}" onclick={() => run('reply_delete', { target: q.id, reply: r.id }, t('qa.deleted'))}><Icon name="trash" size={14} /></button>
                    </div>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}

          <details class="more">
            <summary>{t('qa.organize')}</summary>
            <div class="grid">
              <label class="f"><span>{t('qa.followup')}</span>
                <select value={fu} onchange={(e) => run('followup', { target: q.id, status: (e.currentTarget as HTMLSelectElement).value as FollowStatus }, t('common.saved'))}>
                  {#each followStatuses as s (s)}<option value={s}>{t('qa.follow.' + s)}</option>{/each}
                </select>
              </label>
              <label class="f"><span>{t('qa.assignee')}</span>
                <select value={q.assignee ?? ''} onchange={(e) => run('assign', { target: q.id, assignee: (e.currentTarget as HTMLSelectElement).value }, t('common.saved'))}>
                  <option value="">{t('qa.unassigned')}</option>
                  {#each people as p (p.id)}<option value={p.id}>{p.id === me ? t('qa.meName', { name: personLabel(p) }) : personLabel(p)}</option>{/each}
                </select>
              </label>
              {#if labels.length}
                <fieldset class="labs">
                  <legend>{t('qa.labels')}</legend>
                  {#each labels as l (l.id)}
                    <label class="check"><input type="checkbox" checked={(q.labels ?? []).includes(l.id)} onchange={(e) => toggleLabel(q, l.id, (e.currentTarget as HTMLInputElement).checked)} /><span class="chip" style:background={l.bg} style:color={l.fg}>{l.name}</span></label>
                  {/each}
                </fieldset>
              {/if}
            </div>
            {#if q.merged?.length}
              <h4>{t('qa.mergedOriginals')}</h4>
              <ul class="merged">
                {#each q.merged as m (m.id)}
                  <li>
                    <span>{m.body}</span>
                    <span class="muted small">{t('qa.mergedAt', { when: when(m.merged_at), votes: m.votes })}</span>
                    <button class="btn sm ghost" type="button" onclick={() => run('unmerge', { target: m.id }, t('qa.unmerged'))}><Icon name="undo" size={14} />{t('qa.unmerge')}</button>
                  </li>
                {/each}
              </ul>
            {/if}
          </details>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .qam { display: grid; gap: 0.8rem; }
  .filters { display: flex; flex-wrap: wrap; gap: 0.6rem; border: 0; padding: 0; margin: 0; }
  .f { display: grid; gap: 0.2rem; font-size: 0.85rem; font-weight: 650; }
  .f select, .f input { min-width: 9rem; }
  .mergebar { display: flex; flex-wrap: wrap; align-items: end; gap: 0.6rem; padding: 0.7rem; }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.7rem; }
  .item { background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); padding: 0.8rem 1rem; display: grid; gap: 0.45rem; }
  .item.pending { border-style: dashed; }
  .item.hidden { opacity: 0.75; }
  .head { display: grid; grid-template-columns: auto 1fr auto; gap: 0.7rem; align-items: start; }
  .votes { display: inline-flex; align-items: center; gap: 0.25rem; font-weight: 800; }
  .body { margin: 0; font-weight: 650; overflow-wrap: anywhere; white-space: pre-line; }
  .sel input { width: 1.2rem; height: 1.2rem; }
  .meta { display: flex; flex-wrap: wrap; gap: 0.4rem; align-items: center; color: var(--muted); font-size: 0.85rem; }
  .chip { display: inline-flex; align-items: center; gap: 0.25em; padding: 0.1rem 0.55rem; border-radius: 999px; font-size: 0.8rem; font-weight: 700; border: 1px solid currentColor; }
  .acts { flex-wrap: wrap; gap: 0.35rem; }
  .reply, .replies { display: grid; gap: 0.4rem; }
  .replies { list-style: none; margin: 0; padding: 0; }
  .replies li { border-left: 3px solid var(--primary); padding: 0.3rem 0.7rem; background: var(--surface-2); border-radius: var(--radius-sm); }
  .replies li.private { border-left-style: dashed; border-left-color: var(--muted); }
  .rmeta { margin: 0; font-size: 0.8rem; color: var(--muted); }
  .rbody { margin: 0.2rem 0; white-space: pre-line; overflow-wrap: anywhere; }
  .vis, .labs { border: 0; padding: 0; margin: 0; display: flex; flex-wrap: wrap; gap: 0.8rem; }
  .vis legend, .labs legend { font-weight: 650; font-size: 0.85rem; margin-bottom: 0.2rem; }
  .more summary { cursor: pointer; font-weight: 650; font-size: 0.9rem; }
  .more .grid { display: flex; flex-wrap: wrap; gap: 0.8rem; margin-top: 0.5rem; }
  .merged { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.3rem; }
  .merged li { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; }
  h4 { margin: 0.6rem 0 0.3rem; font-size: 0.9rem; }
  .empty { text-align: center; padding: 1.5em 1em; }
  .compact .item { padding: 0.6rem 0.75rem; }
  @media (prefers-reduced-motion: reduce) { .item { transition: none; } }
</style>
