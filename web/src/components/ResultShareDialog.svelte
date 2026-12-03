<script lang="ts">
  // Create a result sharing link: what to share (sessions and sections),
  // live or frozen, expiry, and the options for the join code and
  // embedding. After creating, the link is shown once to copy.
  import { api } from '../lib/api';
  import { sessionName, type BreakdownOptions } from '../lib/breakdown';
  import {
    EXPIRY_CHOICES,
    LATEST,
    MAX_LEADERBOARD,
    MAX_SESSIONS,
    defaultShareInput,
    shareBody,
    shareProblems,
    type CreatedLink,
    type ShareInput,
  } from '../lib/resultshare';
  import { errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import Modal from './Modal.svelte';

  let {
    open = $bindable(false),
    id,
    embedEnabled = false,
    minGroup = 5,
    oncreated,
  }: { open?: boolean; id: string; embedEnabled?: boolean; minGroup?: number; oncreated?: () => void } = $props();

  let input = $state<ShareInput>(defaultShareInput());
  let opts = $state<BreakdownOptions | null>(null);
  let created = $state<CreatedLink | null>(null);
  let busy = $state(false);
  let error = $state('');
  let tried = $state(false);
  let problems = $derived(shareProblems(input));

  $effect(() => {
    if (open && !opts) {
      api
        .get<BreakdownOptions>(`/api/v1/presentations/${encodeURIComponent(id)}/breakdown/options`)
        .then((o) => (opts = o))
        .catch(() => (opts = { sources: [], targets: [], sessions: [], min_group: minGroup, org_min_group: minGroup, can_edit: false, can_present: false }));
    }
    if (!open) {
      created = null;
      error = '';
      tried = false;
      input = defaultShareInput();
    }
  });

  function setSession(s: string, on: boolean) {
    const set = new Set(input.sessions);
    if (on) set.add(s);
    else set.delete(s);
    const all = [LATEST, ...(opts?.sessions.map((x) => x.id) ?? [])];
    input.sessions = all.filter((x) => set.has(x));
  }

  function addBreakdown() {
    const src = opts?.sources[0]?.slide_id ?? '';
    const tgt = opts?.targets.find((x) => x.slide_id !== src)?.slide_id ?? '';
    input.breakdowns = [...input.breakdowns, { source: src, target: tgt }];
  }

  async function create(e: SubmitEvent) {
    e.preventDefault();
    tried = true;
    if (problems.length) return;
    busy = true;
    error = '';
    try {
      created = await api.post<CreatedLink>(`/api/v1/presentations/${encodeURIComponent(id)}/result-links`, shareBody(input));
      oncreated?.();
      queueMicrotask(() => document.getElementById('rs-url')?.focus());
    } catch (err) {
      error = errorText(err, t('common.error'));
    } finally {
      busy = false;
    }
  }

  function copy(text: string) {
    navigator.clipboard?.writeText(text).then(() => toast(t('present.copied')), () => {});
  }
</script>

<Modal bind:open title={t('rshare.create')} wide>
  {#if created}
    <div class="stack done">
      <p role="status">{t('rshare.created')}</p>
      <label for="rs-url">{t('rshare.link')}</label>
      <div class="copyrow">
        <input id="rs-url" readonly value={created.url} onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
        <button class="btn sm" type="button" onclick={() => copy(created!.url)}><Icon name="copy" size={16} />{t('common.copy')}</button>
      </div>
      <p class="note" role="note"><Icon name="shield" size={16} />{t('rshare.onlyOnce')}</p>
      <div class="row"><button class="btn primary" type="button" onclick={() => (open = false)}>{t('rshare.done')}</button></div>
    </div>
  {:else}
    <form class="stack" onsubmit={create} novalidate>
      <p class="muted">{t('rshare.dialogIntro')}</p>
      <label class="field">
        <span>{t('rshare.label')}</span>
        <input id="rs-label" maxlength="120" bind:value={input.label} required aria-invalid={tried && !input.label.trim()} />
      </label>

      <fieldset>
        <legend>{t('rshare.mode')}</legend>
        <label class="opt"><input type="radio" name="rs-mode" value="live" bind:group={input.mode} /> <span><strong>{t('rshare.live')}</strong><br /><span class="muted">{t('rshare.liveHint')}</span></span></label>
        <label class="opt"><input type="radio" name="rs-mode" value="frozen" bind:group={input.mode} /> <span><strong>{t('rshare.frozen')}</strong><br /><span class="muted">{t('rshare.frozenHint')}</span></span></label>
      </fieldset>

      <fieldset>
        <legend>{t('rshare.sessions')}</legend>
        <div class="checks">
          <label><input type="checkbox" checked={input.sessions.includes(LATEST)} onchange={(e) => setSession(LATEST, (e.currentTarget as HTMLInputElement).checked)} /> {t('rshare.latest')}</label>
          {#each opts?.sessions ?? [] as s (s.id)}
            <label><input type="checkbox" checked={input.sessions.includes(s.id)} onchange={(e) => setSession(s.id, (e.currentTarget as HTMLInputElement).checked)} /> {sessionName(s)}</label>
          {/each}
        </div>
        {#if input.sessions.length > MAX_SESSIONS}<p class="error-text">{t('rshare.tooManySessions')}</p>{/if}
      </fieldset>

      <fieldset>
        <legend>{t('rshare.include')}</legend>
        <div class="checks">
          <label><input type="checkbox" bind:checked={input.questions} /> {t('rshare.questions')}</label>
          <label><input type="checkbox" bind:checked={input.open_text} /> {t('rshare.openText')}</label>
          <label><input type="checkbox" bind:checked={input.qa} /> {t('rshare.qa')}</label>
        </div>
        <p class="hint">{t('rshare.approvedOnly', { n: opts?.min_group ?? minGroup })}</p>
      </fieldset>

      <fieldset>
        <legend>{t('rshare.leaderboard')}</legend>
        <div class="checks">
          <label><input type="radio" name="rs-lb" value="hidden" bind:group={input.leaderboard} /> {t('rshare.lbHidden')}</label>
          <label><input type="radio" name="rs-lb" value="top" bind:group={input.leaderboard} /> {t('rshare.lbTop')}</label>
          <label><input type="radio" name="rs-lb" value="anonymous" bind:group={input.leaderboard} /> {t('rshare.lbAnonymous')}</label>
        </div>
        {#if input.leaderboard !== 'hidden'}
          <label class="field narrow">
            <span>{t('rshare.lbSize')}</span>
            <input type="number" min="1" max={MAX_LEADERBOARD} bind:value={input.leaderboard_size} aria-invalid={problems.includes('rshare.badLeaderboard')} />
          </label>
        {/if}
      </fieldset>

      <fieldset>
        <legend>{t('rshare.breakdowns')}</legend>
        {#if !opts?.sources.length || (opts?.targets.length ?? 0) < 2}
          <p class="muted">{t('breakdown.none')}</p>
        {:else}
          {#if input.breakdowns.length}
            <ol class="pairs">
              {#each input.breakdowns as b, i (i)}
                <li>
                  <label class="field">
                    <span>{t('breakdown.by')}</span>
                    <select bind:value={b.source}>
                      {#each opts.sources as q (q.slide_id)}<option value={q.slide_id}>{q.number}. {q.title}</option>{/each}
                    </select>
                  </label>
                  <label class="field">
                    <span>{t('breakdown.question')}</span>
                    <select bind:value={b.target}>
                      {#each opts.targets.filter((x) => x.slide_id !== b.source) as q (q.slide_id)}<option value={q.slide_id}>{q.number}. {q.title}</option>{/each}
                    </select>
                  </label>
                  <button class="btn sm icon" type="button" aria-label={t('report.removeBreakdown', { n: i + 1 })} onclick={() => (input.breakdowns = input.breakdowns.filter((_, j) => j !== i))}><Icon name="trash" size={16} /></button>
                </li>
              {/each}
            </ol>
          {/if}
          {#if input.breakdowns.length < 10}
            <button class="btn sm" type="button" onclick={addBreakdown}><Icon name="plus" size={16} />{t('report.addBreakdown')}</button>
          {/if}
        {/if}
      </fieldset>

      <div class="controls">
        <label class="field">
          <span>{t('rshare.expiry')}</span>
          <select bind:value={input.expires_in_days}>
            {#each EXPIRY_CHOICES as d (d)}<option value={d}>{d === 0 ? t('rshare.never') : t('rshare.days', { count: d })}</option>{/each}
          </select>
        </label>
        <label class="check"><input type="checkbox" bind:checked={input.show_code} /> {t('rshare.showCode')}</label>
        {#if embedEnabled}
          <label class="check"><input type="checkbox" bind:checked={input.embed} /> {t('rshare.allowEmbed')}</label>
        {/if}
      </div>

      {#if tried && problems.length}
        <ul class="problems" role="alert">
          {#each problems as p (p)}<li>{t(p)}</li>{/each}
        </ul>
      {/if}
      {#if error}<p class="error-text" role="alert">{error}</p>{/if}
      <p class="note" role="note"><Icon name="shield" size={16} />{t('rshare.warning')}</p>
      <div class="row">
        <button class="btn primary" type="submit" disabled={busy}><Icon name="link" size={18} />{t('rshare.createButton')}</button>
        <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
      </div>
      <p class="sr-only" role="status" aria-live="polite">{busy ? t('common.loading') : ''}</p>
    </form>
  {/if}
</Modal>

<style>
  form, .done { display: grid; gap: 0.75rem; }
  form p, .done p { margin: 0; }
  fieldset { border: 1px solid var(--border); border-radius: var(--radius-sm, 8px); padding: 0.5rem 0.9rem 0.75rem; margin: 0; }
  legend { font-weight: 650; padding: 0 0.3rem; }
  .checks { display: flex; flex-wrap: wrap; gap: 0 1.25rem; }
  .checks label, .check { display: inline-flex; gap: 0.4rem; align-items: center; min-height: 44px; }
  .opt { display: flex; gap: 0.6rem; align-items: flex-start; padding: 0.4rem 0; min-height: 44px; }
  .opt input { margin-top: 0.3rem; }
  .narrow { max-width: 12rem; }
  .pairs { margin: 0 0 0.5rem; padding-left: 1.2rem; display: grid; gap: 0.5rem; }
  .pairs li { display: flex; flex-wrap: wrap; gap: 0 0.75rem; align-items: flex-end; }
  .pairs .field { flex: 1 1 12rem; margin-bottom: 0.5rem; }
  .pairs .btn { margin-bottom: 0.5rem; }
  .controls { display: flex; flex-wrap: wrap; gap: 0 1.25rem; align-items: flex-end; }
  .controls .field { min-width: 12rem; flex: 0 1 16rem; }
  .problems { color: var(--danger); margin: 0; padding-left: 1.2rem; }
  .note { display: flex; gap: 0.4rem; align-items: center; }
  .row { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .copyrow { display: flex; gap: 0.5rem; align-items: start; }
  .copyrow input { flex: 1; min-width: 0; font-family: var(--font-mono, monospace); font-size: 0.85rem; }
  .done label { font-weight: 650; }
</style>
