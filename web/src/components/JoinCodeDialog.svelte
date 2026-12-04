<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { api, ApiError } from '../lib/api';
  import { displayURL, formatCode, normalizeCode } from '../lib/code';
  import type { JoinInfo } from '../lib/types';
  import { errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import JoinQRImage from './JoinQRImage.svelte';
  import Modal from './Modal.svelte';
  import { provideQRZoom } from '../state/qrzoom';

  // Change the session code (or draw a random one) and, for QR-only
  // presentations, rotate the QR join link. Offered to people who may
  // present the presentation (owners, editors, presenter roles).
  let { open = $bindable(false), presId, onchange }: { open?: boolean; presId: string; onchange?: (info: JoinInfo) => void } = $props();
  provideQRZoom();

  let info = $state<JoinInfo | null>(null);
  let value = $state('');
  let busy = $state(false);
  let error = $state('');
  let suggestions = $state<string[]>([]);

  $effect(() => {
    if (!open) return;
    error = '';
    suggestions = [];
    api
      .get<JoinInfo>(`/api/v1/presentations/${presId}/join`)
      .then((i) => {
        info = i;
        value = i.code;
      })
      .catch((e) => (error = errorText(e, t('common.error'))));
  });

  function done(i: JoinInfo) {
    info = i;
    value = i.code;
    suggestions = [];
    error = '';
    onchange?.(i);
  }

  async function save(body: { code?: string; random?: boolean }) {
    busy = true;
    error = '';
    suggestions = [];
    try {
      const i = await api.put<JoinInfo>(`/api/v1/presentations/${presId}/join/code`, body);
      done(i);
      toast(t('joincode.saved', { code: formatCode(i.code) }));
    } catch (e) {
      if (e instanceof ApiError && e.code === 'code_taken') {
        error = t('joincode.taken', { code: formatCode(normalizeCode(body.code ?? '') || body.code || '') });
        suggestions = ((e.data as { suggestions?: string[] } | null)?.suggestions ?? []).slice(0, 5);
      } else if (e instanceof ApiError && e.code === 'custom_codes_disabled') {
        error = t('joincode.disabled');
      } else {
        error = errorText(e, t('common.error'));
      }
    } finally {
      busy = false;
    }
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!value.trim()) return;
    save({ code: value });
  }

  async function rotate() {
    if (!(await ask(t('joincode.rotateConfirm'), { confirm: t('joincode.rotate') }))) return;
    busy = true;
    try {
      done(await api.post<JoinInfo>(`/api/v1/presentations/${presId}/join/qr`, {}));
      toast(t('joincode.rotated'));
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }
</script>

<Modal bind:open title={t('joincode.title')}>
  {#if !info}
    {#if error}<p class="error-text" role="alert">{error}</p>{:else}<span class="spinner" aria-hidden="true"></span>{/if}
  {:else}
    <p class="cur">{t('joincode.current', { code: formatCode(info.code) })}</p>
    {#if info.custom_codes}
      <form onsubmit={submit} novalidate>
        <label class="field">
          <span>{t('joincode.label')}</span>
          <input
            class="input codein"
            bind:value
            maxlength="24"
            autocomplete="off"
            autocapitalize="characters"
            spellcheck="false"
            aria-describedby="jc-rules{error ? ' jc-err' : ''}"
            aria-invalid={error ? 'true' : undefined}
          />
          <small id="jc-rules" class="muted">{t('joincode.rules')}</small>
        </label>
        {#if error}<p id="jc-err" class="error-text" role="alert">{error}</p>{/if}
        {#if suggestions.length}
          <div class="sugg">
            <span>{t('joincode.suggestions')}</span>
            {#each suggestions as s (s)}
              <button type="button" class="btn sm ghost" disabled={busy} aria-label={t('joincode.useSuggestion', { code: formatCode(s) })} onclick={() => save({ code: s })}>{formatCode(s)}</button>
            {/each}
          </div>
        {/if}
        <div class="row">
          <button class="btn primary" type="submit" disabled={busy || !value.trim()}>{t('joincode.save')}</button>
          <button class="btn ghost" type="button" disabled={busy} onclick={() => save({ random: true })}>{t('joincode.random')}</button>
        </div>
      </form>
    {:else}
      <p class="muted">{t('joincode.disabled')}</p>
      {#if error}<p class="error-text" role="alert">{error}</p>{/if}
      <button class="btn" type="button" disabled={busy} onclick={() => save({ random: true })}>{t('joincode.random')}</button>
    {/if}
    <p class="muted note">{t('joincode.liveNote')}</p>
    {#if info.qr_only && info.qr_url}
      <section class="qr" aria-labelledby="jc-qr-h">
        <h3 id="jc-qr-h">{t('joincode.qrLink')}</h3>
        <JoinQRImage url={info.qr_url} size={160} />
        <p class="link">{displayURL(info.qr_url)}</p>
        <button class="btn sm" type="button" disabled={busy} onclick={rotate}>{t('joincode.rotate')}</button>
      </section>
    {/if}
  {/if}
</Modal>

<style>
  .cur { font-weight: 700; margin-top: 0; }
  .codein { font-family: var(--font-mono); letter-spacing: 0.08em; text-transform: uppercase; font-size: 1.2rem; }
  .row { display: flex; flex-wrap: wrap; gap: 0.6rem; }
  .sugg { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem; margin-bottom: 0.8rem; }
  .note { font-size: 0.9rem; }
  .qr { border-top: 1px solid var(--border); padding-top: 0.8rem; display: grid; gap: 0.5rem; justify-items: start; }
  .qr h3 { margin: 0; font-size: 1rem; }
  .link { margin: 0; font-family: var(--font-mono); overflow-wrap: anywhere; }
</style>
