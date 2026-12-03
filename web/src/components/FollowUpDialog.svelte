<script lang="ts">
  // "Ask follow-up": a small dialog that creates an open-text or multiple
  // choice question and inserts it after the current slide, optionally
  // showing it at once with voting open. AI suggestions (console only) just
  // prefill the form; nothing is inserted until the presenter confirms.
  import { tick } from 'svelte';
  import { api } from '../lib/api';
  import { aiFollowUps, metaKey, type AIFollowUp, type AIMeta } from '../lib/ai';
  import {
    MAX_OPTION,
    MAX_OPTIONS,
    MAX_TITLE,
    MIN_OPTIONS,
    draftFromSuggestion,
    emptyDraft,
    newRequestId,
    originFrom,
    requestBody,
    usableSuggestions,
    validateDraft,
    type DraftError,
    type DraftOrigin,
    type FollowUpBody,
    type FollowUpDraft,
    type FollowUpResult,
  } from '../lib/followup';
  import { errorText } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import Modal from './Modal.svelte';

  let {
    open = $bindable(false),
    current,
    ai = null,
    send,
    oninserted,
  }: {
    open?: boolean;
    /** The slide to insert after (the console's current slide). */
    current: { id: string; index: number; title: string } | null;
    /** AI suggestions: on when the server has AI and the presentation did not opt out. */
    ai?: { presId: string; optOut: boolean } | null;
    send: (body: FollowUpBody) => Promise<FollowUpResult>;
    oninserted: (r: FollowUpResult) => void;
  } = $props();

  const uid = 'fu-' + Math.random().toString(36).slice(2, 8);
  let draft = $state<FollowUpDraft>(emptyDraft());
  let origin = $state<DraftOrigin | null>(null);
  let requestId = newRequestId();
  let shown = $state<DraftError[]>([]);
  let busy = $state(false);
  let error = $state('');
  let status = $state('');
  let suggestions = $state<AIFollowUp[] | null>(null);
  let meta = $state<AIMeta | null>(null);
  let suggesting = $state(false);
  let includeQA = $state(false);
  let titleEl = $state<HTMLInputElement>();
  let formEl = $state<HTMLFormElement>();

  // Every opening starts a fresh question (and a fresh request id).
  let wasOpen = false;
  $effect(() => {
    if (open && !wasOpen) {
      draft = emptyDraft(draft.type);
      origin = null;
      shown = [];
      error = '';
      status = '';
      suggestions = null;
      meta = null;
      requestId = newRequestId();
      tick().then(() => titleEl?.focus());
    }
    wasOpen = open;
  });

  const errFor = (field: string) => shown.find((e) => e.field === field);

  async function addOption() {
    if (draft.options.length >= MAX_OPTIONS) return;
    draft.options.push('');
    await tick();
    formEl?.querySelector<HTMLInputElement>(`#${uid}-o${draft.options.length - 1}`)?.focus();
  }
  async function removeOption(i: number) {
    if (draft.options.length <= MIN_OPTIONS) return;
    draft.options.splice(i, 1);
    await tick();
    formEl?.querySelector<HTMLInputElement>(`#${uid}-o${Math.max(0, i - 1)}`)?.focus();
  }

  async function suggest() {
    if (!ai || !current) return;
    suggesting = true;
    error = '';
    status = t('ai.working');
    try {
      const r = await aiFollowUps(api, ai.presId, { slide: current.id, qa: includeQA });
      meta = r.ai;
      suggestions = usableSuggestions(r.suggestions);
      status = suggestions.length ? t('followup.suggestionsReady', { count: suggestions.length }) : t('ai.none');
    } catch (e) {
      error = errorText(e, t('common.error'));
      status = '';
    } finally {
      suggesting = false;
    }
  }

  async function use(s: AIFollowUp) {
    const d = draftFromSuggestion(s, draft);
    if (!d || !meta) return;
    draft = d;
    origin = originFrom(meta, d);
    shown = [];
    status = t('followup.prefilled');
    await tick();
    titleEl?.focus();
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    shown = validateDraft(draft);
    if (shown.length) {
      await tick();
      formEl?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
      return;
    }
    busy = true;
    error = '';
    try {
      const r = await send(requestBody(draft, { requestId, after: current?.id, afterIndex: current?.index, origin }));
      requestId = newRequestId();
      open = false;
      oninserted(r);
    } catch (err) {
      // The request id is kept: trying again cannot insert twice.
      error = errorText(err, t('common.error'));
    } finally {
      busy = false;
    }
  }
</script>

<Modal bind:open title={t('followup.title')}>
  <form bind:this={formEl} id="{uid}-form" class="fu" novalidate onsubmit={submit} aria-busy={busy}>
    {#if current}
      <p class="muted where"><Icon name="plus" size={16} />{t('followup.after', { n: current.index + 1, title: current.title })}</p>
    {/if}

    {#if ai}
      <section class="sug" aria-labelledby="{uid}-sug">
        <h3 id="{uid}-sug"><Icon name="sparkles" size={16} />{t('followup.suggestTitle')}</h3>
        {#if ai.optOut}
          <p class="muted">{t('ai.optedOut')}</p>
        {:else}
          <p class="muted small">{t('followup.suggestHint')}</p>
          <div class="row">
            <button class="btn sm" type="button" disabled={suggesting || busy || !current} onclick={suggest}><Icon name="sparkles" size={16} />{t('followup.suggest')}</button>
            <label class="check"><input type="checkbox" bind:checked={includeQA} />{t('followup.includeQA')}</label>
          </div>
          {#if meta && suggestions}
            <p class="note" class:gen={meta.source === 'ai'}><Icon name={meta.source === 'ai' ? 'sparkles' : 'shield'} size={14} />{t(metaKey(meta), { residency: meta.residency ?? '' })}</p>
            {#if suggestions.length}
              <ul class="list">
                {#each suggestions as s, i (i)}
                  <li>
                    <div class="sug-text">
                      <strong id="{uid}-s{i}">{s.slide.title}</strong>
                      <span class="pill">{t('type.' + s.slide.type)}</span>
                      {#if (s.slide.options ?? []).length}<span class="opts">{(s.slide.options ?? []).map((o) => o.label).join(' · ')}</span>{/if}
                      {#if s.rationale}<span class="muted small">{s.rationale}</span>{/if}
                    </div>
                    <button class="btn sm" type="button" aria-describedby="{uid}-s{i}" onclick={() => use(s)}>{t('followup.use')}</button>
                  </li>
                {/each}
              </ul>
            {/if}
          {/if}
        {/if}
      </section>
    {/if}

    <fieldset class="types">
      <legend>{t('followup.type')}</legend>
      <label class="radio"><input type="radio" name="{uid}-type" value="multiple_choice" bind:group={draft.type} /><Icon name="bars" size={16} />{t('type.multiple_choice')}</label>
      <label class="radio"><input type="radio" name="{uid}-type" value="open_text" bind:group={draft.type} /><Icon name="chat" size={16} />{t('type.open_text')}</label>
    </fieldset>

    <div class="field">
      <label for="{uid}-title">{t('followup.question')}</label>
      <input
        bind:this={titleEl}
        id="{uid}-title"
        type="text"
        maxlength={MAX_TITLE}
        bind:value={draft.title}
        aria-invalid={errFor('title') ? 'true' : undefined}
        aria-describedby={errFor('title') ? `${uid}-title-err` : undefined}
        autocomplete="off"
      />
      {#if errFor('title')}<p class="error-text" id="{uid}-title-err">{t(errFor('title')!.key)}</p>{/if}
      {#if origin}<p class="muted small"><Icon name="sparkles" size={14} /> {t(origin.source === 'ai' ? 'followup.fromAI' : 'followup.fromBuiltin')}</p>{/if}
    </div>

    {#if draft.type === 'multiple_choice'}
      <fieldset class="opts-set" aria-describedby={errFor('options') ? `${uid}-opts-err` : undefined}>
        <legend>{t('followup.options')}</legend>
        <ol>
          {#each draft.options as _, i (i)}
            {@const oe = errFor('options.' + i)}
            <li>
              <label class="sr-only" for="{uid}-o{i}">{t('followup.option', { n: i + 1 })}</label>
              <input
                id="{uid}-o{i}"
                type="text"
                maxlength={MAX_OPTION}
                bind:value={draft.options[i]}
                placeholder={t('followup.option', { n: i + 1 })}
                aria-invalid={oe ? 'true' : undefined}
                aria-describedby={oe ? `${uid}-o${i}-err` : undefined}
                autocomplete="off"
              />
              <button class="btn ghost icon sm" type="button" disabled={draft.options.length <= MIN_OPTIONS} aria-label={t('followup.removeOption', { n: i + 1 })} onclick={() => removeOption(i)}><Icon name="x" size={16} /></button>
              {#if oe}<p class="error-text" id="{uid}-o{i}-err">{t(oe.key)}</p>{/if}
            </li>
          {/each}
        </ol>
        {#if errFor('options')}<p class="error-text" id="{uid}-opts-err">{t(errFor('options')!.key)}</p>{/if}
        <button class="btn sm" type="button" disabled={draft.options.length >= MAX_OPTIONS} onclick={addOption}><Icon name="plus" size={16} />{t('followup.addOption')}</button>
        <label class="check"><input type="checkbox" bind:checked={draft.multiSelect} />{t('followup.multi')}</label>
      </fieldset>
    {:else}
      <div class="field narrow">
        <label for="{uid}-max">{t('followup.maxEntries')}</label>
        <input id="{uid}-max" type="number" min="1" max="10" step="1" bind:value={draft.maxEntries} />
      </div>
    {/if}

    <label class="check activate"><input type="checkbox" bind:checked={draft.activate} />{t('followup.activate')}</label>

    <p class="live" role="status" aria-live="polite">{#if suggesting}<span class="spinner" aria-hidden="true"></span>{/if}{status}</p>
    {#if error}<p class="error-text" role="alert">{error}</p>{/if}

    <div class="actions">
      <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
      <button class="btn primary" type="submit" disabled={busy}><Icon name={draft.activate ? 'play' : 'plus'} size={16} />{draft.activate ? t('followup.insertActivate') : t('followup.insert')}</button>
    </div>
  </form>
</Modal>

<style>
  .fu { display: grid; gap: 0.9rem; }
  .where { display: flex; gap: 0.4rem; align-items: center; margin: 0; overflow-wrap: anywhere; }
  .small { font-size: 0.88rem; }
  h3 { font-size: 1rem; margin: 0; display: flex; gap: 0.35rem; align-items: center; }
  .sug { display: grid; gap: 0.5rem; border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.7rem 0.8rem; }
  .sug p { margin: 0; }
  .row { display: flex; gap: 0.6rem; flex-wrap: wrap; align-items: center; }
  .note { display: flex; gap: 0.35rem; align-items: center; font-size: 0.88rem; font-weight: 700; color: var(--muted); }
  .note.gen { color: var(--text); }
  .list { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.4rem; }
  .list li { display: flex; gap: 0.6rem; align-items: center; justify-content: space-between; border-top: 1px solid var(--border); padding-top: 0.4rem; }
  .sug-text { display: grid; gap: 0.15rem; min-width: 0; overflow-wrap: anywhere; }
  .sug-text .pill { justify-self: start; }
  .opts { font-size: 0.9rem; }
  fieldset { border: 0; margin: 0; padding: 0; display: grid; gap: 0.45rem; }
  legend { font-weight: 700; margin-bottom: 0.35rem; padding: 0; }
  .types { display: flex; gap: 1rem; flex-wrap: wrap; }
  .types legend { width: 100%; }
  .radio, .check { display: inline-flex; gap: 0.45rem; align-items: center; min-height: 44px; cursor: pointer; }
  .field { display: grid; gap: 0.3rem; }
  .field label { font-weight: 700; }
  .field.narrow input { max-width: 8rem; }
  .field p { margin: 0; }
  .opts-set ol { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.4rem; }
  .opts-set li { display: grid; grid-template-columns: 1fr auto; gap: 0.4rem; align-items: center; }
  .opts-set li .error-text { grid-column: 1 / -1; margin: 0; }
  .opts-set .btn.sm { justify-self: start; }
  .opts-set .icon { min-width: 44px; min-height: 44px; }
  .live { min-height: 1.4em; margin: 0; display: flex; gap: 0.4rem; align-items: center; }
  .actions { display: flex; justify-content: flex-end; gap: 0.6rem; flex-wrap: wrap; }
  .actions .btn { min-height: 44px; }
</style>
