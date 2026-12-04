<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { api } from '../lib/api';
  import { joinURL } from '../lib/code';
  import { createEmbedLink, needsEmbedLink, revokeEmbedLinks } from '../lib/embed';
  import { downloadsFor, linksFor, nextTab, USE_IN_STEPS, USE_IN_TABS, useInStatus, type UseInTab } from '../lib/integrations';
  import type { EmbedLink } from '../lib/types';
  import { app, errorText, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import { formatDate } from '../lib/format';
  import Modal from './Modal.svelte';
  import Icon from './Icon.svelte';
  import JoinQRImage from './JoinQRImage.svelte';
  import { provideQRZoom } from '../state/qrzoom';

  // "Use in…": how to show this presentation in PowerPoint, Google Slides,
  // Teams or Zoom, with the links to paste, the join QR code and the
  // packages to download. The embed link is created like the embed dialog
  // does (lib/embed.ts) and only when a tab needs it.
  let { open = $bindable(false), id, code, tab = $bindable<UseInTab>('powerpoint') }: { open?: boolean; id: string; code: string; tab?: UseInTab } = $props();
  provideQRZoom();

  let link = $state<EmbedLink | null>(null);
  let linkState = $state<'loading' | 'ready' | 'revoked' | 'error'>('loading');
  let busy = false;
  const flags = $derived(app.info?.integrations);
  const base = $derived((app.info?.public_url ?? location.origin).replace(/\/+$/, ''));
  const status = $derived(useInStatus(tab, flags, link, linkState, Date.now()));

  $effect(() => {
    if (open && tab !== 'google-slides' && flags?.embed !== false && linkState !== 'revoked' && linkState !== 'error' && needsEmbedLink(link, Date.now()) && !busy) create();
  });

  async function create() {
    busy = true;
    linkState = 'loading';
    try {
      link = await createEmbedLink<EmbedLink>(api, id);
      linkState = 'ready';
    } catch {
      linkState = 'error';
    } finally {
      busy = false;
    }
  }

  async function revoke() {
    if (!(await ask(t('embed.revokeConfirm'), { danger: true, confirm: t('embed.revoke') }))) return;
    try {
      await revokeEmbedLinks(api, id);
      link = null;
      linkState = 'revoked';
      toast(t('embed.revoked'));
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  function copy(text: string) {
    navigator.clipboard?.writeText(text).then(() => toast(t('present.copied')), () => {});
  }

  function onKey(e: KeyboardEvent) {
    const n = nextTab(USE_IN_TABS, tab, e.key);
    if (!n) return;
    e.preventDefault();
    tab = n;
    document.getElementById('usein-tab-' + n)?.focus();
  }

  const fmt = (ms: number) => formatDate(ms, lang());
  const join = $derived(code ? joinURL(base, code) : '');
  const urls = $derived<Record<string, string>>({
    embed: link?.url ?? '',
    participant: link?.participant_url ?? (code ? base + '/embed/j/' + code : ''),
    presenter: base + '/present/' + id,
    join,
  });
  const linkLabel: Record<string, string> = { embed: 'embed.link', participant: 'embed.participantLink', presenter: 'usein.presenterLink', join: 'usein.joinLink' };
  const off = $derived(status.kind === 'off');
</script>

<Modal bind:open title={t('usein.title')} wide id="usein-title">
  <p class="muted intro">{t('usein.intro')}</p>
  <div class="tabs" role="tablist" aria-label={t('usein.tabs')}>
    {#each USE_IN_TABS as tb (tb)}
      <button role="tab" type="button" id="usein-tab-{tb}" aria-controls="usein-panel" aria-selected={tab === tb} tabindex={tab === tb ? 0 : -1} onkeydown={onKey} onclick={() => (tab = tb)}>{t('usein.tab.' + tb)}</button>
    {/each}
  </div>
  <div class="panel" id="usein-panel" role="tabpanel" aria-labelledby="usein-tab-{tab}">
    <p class="status {status.kind}" role="status" aria-live="polite">
      {#if status.kind === 'loading'}<span class="spinner" aria-hidden="true"></span>{t('common.loading')}
      {:else if status.kind === 'off'}<Icon name="x" size={16} />{t('usein.statusOff', { name: t('integrations.' + tab) })}
      {:else if status.kind === 'embedOff'}<Icon name="x" size={16} />{t('usein.statusEmbedOff')}
      {:else if status.kind === 'revoked'}<Icon name="shield" size={16} />{t('usein.statusRevoked')}
      {:else if status.kind === 'error'}<Icon name="x" size={16} />{t('usein.statusError')}
      {:else if tab === 'google-slides'}<Icon name="check" size={16} />{t('usein.statusAddon')}
      {:else if status.soon}<Icon name="timer" size={16} />{t('usein.statusSoon', { time: fmt(status.until) })}
      {:else}<Icon name="check" size={16} />{t('usein.statusValid', { time: fmt(status.until) })}{/if}
    </p>
    <div class="cols">
      <div class="main">
        <h3>{t('usein.stepsTitle')}</h3>
        <ol class="steps">
          {#each Array.from({ length: USE_IN_STEPS[tab] }, (_, i) => i + 1) as n (n)}<li>{t('usein.' + tab + '.' + n)}</li>{/each}
        </ol>
        {#each linksFor(tab) as k (k)}
          {#if urls[k] || k === 'embed'}
            <label for="usein-{k}">{t(linkLabel[k])}</label>
            <div class="copyrow">
              <input id="usein-{k}" readonly value={urls[k]} placeholder={k === 'embed' ? '—' : ''} onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
              <button class="btn sm" type="button" disabled={!urls[k]} onclick={() => copy(urls[k])}><Icon name="copy" size={16} />{t('common.copy')}<span class="sr-only"> {t(linkLabel[k])}</span></button>
            </div>
          {/if}
        {/each}
        {#if !off && downloadsFor(tab).length}
          <div class="row">
            {#each downloadsFor(tab) as d (d.url)}<a class="btn sm" href={d.url} download={d.file}><Icon name="download" size={16} />{t(d.key)}</a>{/each}
          </div>
          <p class="muted small">{t('usein.adminNote')}</p>
        {/if}
        {#if tab === 'zoom' && !off}
          <label for="usein-zoomhome">{t('usein.zoomHome')}</label>
          <div class="copyrow">
            <input id="usein-zoomhome" readonly value={base + '/integrations/zoom/index.html'} onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
            <button class="btn sm" type="button" onclick={() => copy(base + '/integrations/zoom/index.html')}><Icon name="copy" size={16} />{t('common.copy')}<span class="sr-only"> {t('usein.zoomHome')}</span></button>
          </div>
        {/if}
        {#if tab !== 'google-slides' && flags?.embed !== false}
          <div class="row">
            {#if linkState === 'revoked' || linkState === 'error'}<button class="btn sm" type="button" onclick={create}><Icon name="link" size={16} />{t('usein.newLink')}</button>{/if}
            {#if link}<button class="btn sm danger" type="button" onclick={revoke}><Icon name="x" size={16} />{t('embed.revoke')}</button>{/if}
          </div>
        {/if}
      </div>
      {#if join}
        <figure class="qr">
          <JoinQRImage url={join} {code} size={160} />
          <figcaption>{t('usein.qrCaption')}</figcaption>
        </figure>
      {/if}
    </div>
  </div>
</Modal>

<style>
  .intro { margin: 0 0 0.6rem; }
  .tabs { display: flex; flex-wrap: wrap; gap: 0.25rem; border-bottom: 1px solid var(--border); margin-bottom: 0.8rem; }
  .tabs button { border: 0; background: none; color: var(--text); font: inherit; font-weight: 650; padding: 0.5rem 0.8rem; border-bottom: 3px solid transparent; cursor: pointer; }
  .tabs button[aria-selected='true'] { border-bottom-color: var(--primary); color: var(--primary-text, var(--text)); }
  .status { display: flex; gap: 0.45rem; align-items: center; margin: 0 0 0.6rem; font-weight: 650; }
  .status.off, .status.embedOff, .status.error { color: var(--danger); }
  .cols { display: grid; grid-template-columns: 1fr auto; gap: 1.2rem; align-items: start; }
  @media (max-width: 640px) { .cols { grid-template-columns: 1fr; } }
  .main { display: grid; gap: 0.45rem; }
  h3 { margin: 0; font-size: 1rem; }
  .steps { margin: 0 0 0.4rem; padding-inline-start: 1.4rem; display: grid; gap: 0.3rem; }
  label { font-weight: 650; margin-top: 0.3rem; }
  .copyrow { display: flex; gap: 0.5rem; }
  .copyrow input { flex: 1; min-width: 0; font-family: var(--font-mono, monospace); font-size: 0.85rem; }
  .row { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-top: 0.3rem; }
  .small { font-size: 0.85rem; margin: 0; }
  .qr { margin: 0; display: grid; gap: 0.3rem; justify-items: center; text-align: center; max-width: 180px; }
  .qr figcaption { font-size: 0.85rem; color: var(--muted); }
</style>
