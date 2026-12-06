<script lang="ts">
  import { api, ApiError } from '../lib/api';
  import type { AccessList, ShareGrant, UserMatch } from '../lib/types';
  import {
    MAX_SHARE_TOKENS,
    bulkOK,
    isBulkInput,
    leftover,
    moveActive,
    parseShareTokens,
    personLabel,
    replaceWord,
    searchReady,
    shareRoles,
    cohostCaps,
    defaultCohostCaps,
    toggleCap,
    tokenText,
    wordAt,
    type BulkPerson,
    type BulkResult,
    type CohostCap,
    type ShareRole,
  } from '../lib/sharing';
  import { app, errorText } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Modal from './Modal.svelte';
  import Icon from './Icon.svelte';
  import ShareGroups from './ShareGroups.svelte';

  let { open = $bindable(false), presentationId, title }: { open?: boolean; presentationId: string; title: string } = $props();

  let access = $state<AccessList | null>(null);
  let loadError = $state('');
  let email = $state('');
  let role = $state<ShareRole>('editor');
  // Co-host capabilities for new co-hosts (role co-host only).
  let caps = $state<CohostCap[]>([...defaultCohostCaps]);
  let notify = $state(true);
  let busy = $state(false);
  let error = $state('');
  let status = $state('');
  let suggestions = $state<UserMatch[]>([]);
  let active = $state(-1);
  let expanded = $state(false);
  // The word at the caret the suggestions are for ("@ada" or an address).
  let word = $state<ReturnType<typeof wordAt>>(null);
  let input: HTMLInputElement | undefined = $state();
  let results = $state<BulkResult[]>([]);
  let timer: ReturnType<typeof setTimeout> | undefined;
  let seq = 0;

  const base = $derived('/api/v1/presentations/' + presentationId + '/access');

  async function load() {
    loadError = '';
    try {
      access = await api.get<AccessList>(base);
    } catch (e) {
      loadError = errorText(e, t('common.error'));
    }
  }

  $effect(() => {
    if (open) {
      access = null;
      email = '';
      error = '';
      status = '';
      results = [];
      load();
    }
  });

  function onInput() {
    error = '';
    active = -1;
    clearTimeout(timer);
    word = wordAt(email, input?.selectionStart ?? email.length);
    const q = word?.query ?? '';
    if (!searchReady(q, access?.user_search ?? 'prefix')) {
      suggestions = [];
      expanded = false;
      return;
    }
    timer = setTimeout(async () => {
      const mine = ++seq;
      try {
        const list = await api.get<UserMatch[]>('/api/v1/users/search?q=' + encodeURIComponent(q.trim()));
        if (mine !== seq) return;
        const taken = new Set([access?.owner.id, ...(access?.grants ?? []).map((g) => g.user_id)]);
        suggestions = list.filter((u) => !taken.has(u.id));
        expanded = suggestions.length > 0;
      } catch {
        suggestions = [];
        expanded = false;
      }
    }, 250);
  }

  // Picking a suggestion for "@name" shares at once with the chosen
  // access; for a typed address it fills in the address.
  async function pick(u: UserMatch) {
    const w = word;
    suggestions = [];
    expanded = false;
    active = -1;
    word = null;
    if (w?.mention) {
      const rest = replaceWord(email, w.start, w.end, '');
      if (await shareOne(u)) email = rest.value;
      input?.focus();
      return;
    }
    if (!w) {
      email = u.email;
      return;
    }
    const r = replaceWord(email, w.start, w.end, u.email);
    email = r.value;
    queueMicrotask(() => input?.setSelectionRange(r.caret, r.caret));
  }

  function onKey(e: KeyboardEvent) {
    if (!expanded) return;
    if (['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) {
      e.preventDefault();
      active = moveActive(active, suggestions.length, e.key);
    } else if (e.key === 'Enter' && active >= 0) {
      e.preventDefault();
      pick(suggestions[active]);
    } else if (e.key === 'Tab' && !e.shiftKey && suggestions.length > 0 && (active >= 0 || word?.mention)) {
      e.preventDefault();
      pick(suggestions[Math.max(active, 0)]);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      expanded = false;
      active = -1;
    }
  }

  function explain(e: unknown): string {
    if (e instanceof ApiError) {
      if (e.code === 'no_user') return t('share.noUser');
      if (e.code === 'role_not_allowed') return t('share.roleNotAllowed');
      if (e.code === 'owner') return t('share.isOwner');
      if (e.code === 'self') return t('share.self');
    }
    return errorText(e, t('common.error'));
  }

  /** Shares with one person by address; true when it worked. */
  async function shareOne(u: { email: string }): Promise<boolean> {
    error = '';
    try {
      const g = await api.post<{ email: string; name: string }>(base, { email: u.email, role, ...capsBody(), notify: notify && !!access?.notify });
      status = t('share.added', { name: personLabel(g) });
      await load();
      return true;
    } catch (err) {
      error = explain(err);
      return false;
    }
  }

  async function add(e: SubmitEvent) {
    e.preventDefault();
    const toks = parseShareTokens(email);
    if (!toks.length) return;
    if (toks.length > MAX_SHARE_TOKENS) {
      error = t('share.tooMany', { max: MAX_SHARE_TOKENS });
      return;
    }
    busy = true;
    error = '';
    suggestions = [];
    expanded = false;
    try {
      if (!isBulkInput(email)) {
        results = [];
        if (await shareOne({ email: toks[0].value })) email = '';
        return;
      }
      const r = await api.post<{ results: BulkResult[] }>(base + '/bulk', { tokens: toks.map(tokenText), role, ...capsBody(), notify: notify && !!access?.notify });
      results = r.results;
      email = leftover(r.results);
      status = t('share.bulkDone', { count: r.results.filter((x) => bulkOK(x.status)).length, total: r.results.length });
      await load();
    } catch (err) {
      error = explain(err);
    } finally {
      busy = false;
    }
  }

  // An ambiguous "@name": the person picked one of the matches.
  async function choose(i: number, c: BulkPerson) {
    if (await shareOne(c)) results[i] = { ...results[i], status: 'shared', user: c, candidates: [] };
  }

  function resultText(r: BulkResult): string {
    const name = r.user ? personLabel(r.user) : r.token;
    switch (r.status) {
      case 'shared':
        return t('share.added', { name });
      case 'updated':
        return t('share.updated', { name });
      case 'owner':
        return t('share.isOwner');
      case 'self':
        return t('share.self');
      case 'role_not_allowed':
        return t('share.roleNotAllowed');
      default:
        return t('share.res.' + r.status, { name });
    }
  }

  async function change(g: ShareGrant, r: string) {
    try {
      await api.put(base + '/' + g.user_id, { role: r });
      status = t('share.updated', { name: personLabel(g) });
    } catch (err) {
      status = explain(err);
    }
    await load();
  }

  // Only co-host grants carry capabilities.
  const capsBody = () => (role === 'co-host' ? { caps } : {});

  async function setCap(g: ShareGrant, cap: CohostCap, on: boolean) {
    try {
      await api.put(base + '/' + g.user_id, { role: 'co-host', caps: toggleCap(g.caps, cap, on) });
      status = t('share.capsChanged', { name: personLabel(g) });
    } catch (err) {
      status = explain(err);
    }
    await load();
  }

  async function remove(g: ShareGrant) {
    try {
      await api.del(base + '/' + g.user_id);
      status = t('share.removed', { name: personLabel(g) });
    } catch (err) {
      status = explain(err);
    }
    await load();
  }
</script>

<Modal bind:open title={t('share.title', { title })}>
  {#if loadError}
    <p class="error-text" role="alert">{loadError}</p>
  {:else if !access}
    <div class="center"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
  {:else}
    <form class="add" onsubmit={add}>
      <h3>{t('share.add')}</h3>
      <div class="combo">
        <label class="field">
          <span>{t('share.emailLabel')}</span>
          <input
            bind:this={input}
            type="text"
            inputmode="email"
            autocomplete="off"
            spellcheck="false"
            role="combobox"
            aria-autocomplete="list"
            aria-expanded={expanded}
            aria-controls="share-suggestions"
            aria-activedescendant={active >= 0 ? 'share-opt-' + active : undefined}
            aria-describedby="share-hint"
            maxlength="4000"
            required
            bind:value={email}
            oninput={onInput}
            onkeydown={onKey}
            onblur={() => setTimeout(() => (expanded = false), 150)}
          />
        </label>
        <p id="share-hint" class="muted small">{access.user_search === 'exact' ? t('share.hintExact') + ' ' + t('share.hintManyExact') : t('share.hint') + ' ' + t('share.hintMany')}</p>
        {#if expanded}
          <ul id="share-suggestions" role="listbox" class="suggest card" aria-label={t('share.suggestions')}>
            {#each suggestions as u, i (u.id)}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <li id="share-opt-{i}" role="option" aria-selected={i === active} class:active={i === active} onmousedown={(e) => e.preventDefault()} onclick={() => pick(u)}>
                <strong>{u.name || u.email}</strong>{#if u.name}<small class="muted">{u.email}</small>{/if}
              </li>
            {/each}
          </ul>
        {/if}
      </div>
      <div class="row2">
        <label class="field"><span>{t('share.role')}</span>
          <select bind:value={role}>{#each shareRoles as r (r)}<option value={r}>{t('share.role.' + r)}</option>{/each}</select>
        </label>
        <button class="btn primary" type="submit" disabled={busy || !email.trim()}><Icon name="share" size={18} />{t('share.submit')}</button>
      </div>
      {#if role === 'co-host'}
        <fieldset class="caps" aria-describedby="share-cohost-hint">
          <legend>{t('share.caps')}</legend>
          {#each cohostCaps as c (c)}
            <label class="check"><input type="checkbox" checked={caps.includes(c)} onchange={(e) => (caps = toggleCap(caps, c, (e.currentTarget as HTMLInputElement).checked))} />{t('share.cap.' + c)}</label>
          {/each}
          <p id="share-cohost-hint" class="muted small">{t('share.cohostHint')}</p>
        </fieldset>
      {/if}
      {#if access.notify}<label class="check"><input type="checkbox" bind:checked={notify} />{t('share.notify')}</label>{/if}
      {#if error}<p class="error-text" role="alert">{error}</p>{/if}
    </form>
    {#if results.length}
      <section class="results" aria-labelledby="share-res-title">
        <h3 id="share-res-title">{t('share.res.title')}</h3>
        <ul>
          {#each results as r, i (i)}
            <li>
              <span class="mark" aria-hidden="true"><Icon name={bulkOK(r.status) ? 'check' : r.status === 'ambiguous' ? 'question' : 'x'} size={16} /></span>
              <span class="tok">{r.token}</span>
              <span class="what">{resultText(r)}</span>
              {#if r.status === 'ambiguous' && r.candidates?.length}
                <ul class="choices" aria-label={t('share.res.choose', { name: r.token })}>
                  {#each r.candidates as c (c.id)}
                    <li><button class="btn sm" type="button" onclick={() => choose(i, c)}>{t('share.shareWith', { name: personLabel(c) })}</button></li>
                  {/each}
                </ul>
              {/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    <h3>{t('share.people')}</h3>
    <ul class="people">
      <li>
        <span class="who"><Icon name="user" size={18} /><span>{personLabel(access.owner) || '—'}</span></span>
        <span class="pill">{t('share.owner')}</span>
      </li>
      {#each access.grants as g (g.user_id)}
        <li>
          <span class="who"><Icon name="user" size={18} /><span>{personLabel(g)}{#if g.disabled} <small class="muted">{t('share.disabled')}</small>{/if}</span></span>
          {#if g.user_id === app.me?.user.id}
            <span class="pill">{t('share.role.' + g.role)}</span>
          {:else}
            <label class="sr-only" for="role-{g.user_id}">{t('share.accessFor', { name: personLabel(g) })}</label>
            <select id="role-{g.user_id}" value={g.role} onchange={(e) => change(g, (e.currentTarget as HTMLSelectElement).value)}>
              {#each shareRoles as r (r)}<option value={r}>{t('share.role.' + r)}</option>{/each}
            </select>
          {/if}
          <button class="btn ghost icon" type="button" aria-label={t('share.remove', { name: personLabel(g) })} title={t('share.remove', { name: personLabel(g) })} onclick={() => remove(g)}><Icon name="x" size={18} /></button>
          {#if g.role === 'co-host'}
            <fieldset class="caps grantcaps" disabled={g.user_id === app.me?.user.id}>
              <legend>{t('share.capsFor', { name: personLabel(g) })}</legend>
              {#each cohostCaps as c (c)}
                <label class="check"><input type="checkbox" checked={(g.caps ?? []).includes(c)} onchange={(e) => setCap(g, c, (e.currentTarget as HTMLInputElement).checked)} />{t('share.cap.' + c)}</label>
              {/each}
              {#if !(g.caps ?? []).length}<p class="muted small">{t('share.capsNone')}</p>{/if}
            </fieldset>
          {/if}
        </li>
      {:else}
        <li class="muted">{t('share.nobody')}</li>
      {/each}
    </ul>
    <ShareGroups {base} grants={access.groups ?? []} reload={load} />
  {/if}
  <p class="sr-only" role="status" aria-live="polite">{status}</p>
  {#if status}<p class="muted small" aria-hidden="true">{status}</p>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.close')}</button>
  {/snippet}
</Modal>

<style>
  h3 { font-size: 1rem; margin: 0.6rem 0 0.4rem; }
  .add { display: grid; gap: 0.4rem; margin-bottom: 1rem; }
  .combo { position: relative; }
  .small { font-size: 0.85rem; margin: 0.2rem 0 0; }
  .suggest { position: absolute; z-index: 5; left: 0; right: 0; top: calc(100% - 1.2rem); list-style: none; margin: 0; padding: 0.3rem; max-height: 260px; overflow: auto; box-shadow: var(--shadow-lg); }
  .suggest li { display: grid; padding: 0.55rem 0.7rem; min-height: 44px; border-radius: var(--radius-sm); cursor: pointer; }
  .suggest li.active, .suggest li:hover { background: var(--primary-soft); }
  .results > ul { list-style: none; margin: 0 0 1rem; padding: 0; display: grid; gap: 0.3rem; }
  .results > ul > li { display: grid; grid-template-columns: auto auto minmax(0, 1fr); gap: 0.2rem 0.5rem; align-items: start; padding: 0.35rem 0; border-bottom: 1px solid var(--border); }
  .results .tok { font-weight: 650; overflow-wrap: anywhere; }
  .results .what { overflow-wrap: break-word; }
  .results .mark { display: inline-flex; padding-top: 0.15rem; }
  .results .choices { grid-column: 1 / -1; list-style: none; margin: 0; display: flex; flex-wrap: wrap; gap: 0.4rem; padding: 0 0 0 1.5rem; }
  .row2 { display: flex; gap: 0.6rem; align-items: flex-end; flex-wrap: wrap; }
  .row2 .field { flex: 1; min-width: 12rem; margin: 0; }
  .row2 .btn { min-height: 44px; }
  .people { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.3rem; }
  .people li { display: flex; align-items: center; gap: 0.5rem; padding: 0.35rem 0; border-bottom: 1px solid var(--border); min-height: 48px; flex-wrap: wrap; }
  /* break-word (not anywhere) keeps the name's min-content width, so it wraps between words and the role select moves to the next line instead. */
  .who { display: flex; align-items: center; gap: 0.5rem; flex: 1 1 14rem; min-width: 0; overflow-wrap: break-word; }
  .who > span { min-width: 0; }
  .people select { min-height: 44px; width: auto; max-width: 100%; }
  .caps { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.3rem 0.8rem 0.5rem; margin: 0; display: grid; gap: 0; }
  .caps legend { font-weight: 650; padding: 0 0.3rem; }
  .grantcaps { flex: 1 1 100%; margin: 0 0 0.4rem; }
</style>
