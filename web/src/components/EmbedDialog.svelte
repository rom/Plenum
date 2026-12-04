<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { api } from '../lib/api';
  import { iframeSnippet, withSound } from '../lib/embed';
  import type { EmbedLink } from '../lib/types';
  import { errorText, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Modal from './Modal.svelte';
  import Icon from './Icon.svelte';

  // Embed link of a presentation: the big screen for iframes in PowerPoint,
  // Teams, Zoom or an intranet page. Display-only; revocable.
  let { open = $bindable(false), id, title }: { open?: boolean; id: string; title: string } = $props();

  let link = $state<EmbedLink | null>(null);
  let busy = $state(false);
  // Embeds are silent unless the link asks for sound (?sound=1).
  let sound = $state(false);
  const url = $derived(link ? withSound(link.url, sound) : '');

  $effect(() => {
    if (open && (!link || link.expires_at < Date.now() + 60_000) && !busy) create();
  });

  async function create() {
    busy = true;
    try {
      link = await api.post<EmbedLink>('/api/v1/presentations/' + id + '/embed', {});
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
      open = false;
    } finally {
      busy = false;
    }
  }

  async function revoke() {
    if (!(await ask(t('embed.revokeConfirm'), { danger: true, confirm: t('embed.revoke') }))) return;
    try {
      await api.del('/api/v1/presentations/' + id + '/embed');
      link = null;
      open = false;
      toast(t('embed.revoked'));
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  function copy(text: string) {
    navigator.clipboard?.writeText(text).then(() => toast(t('present.copied')), () => {});
  }

  const until = $derived(link ? new Intl.DateTimeFormat(lang(), { dateStyle: 'medium' }).format(link.expires_at) : '');
  const snippet = $derived(link ? iframeSnippet(url, title, sound) : '');
</script>

<Modal bind:open title={t('embed.open')}>
  {#if busy || !link}
    <div class="center" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
  {:else}
    <div class="stack embed-box">
      <p>{t('embed.intro')}</p>
      <label for="embed-url">{t('embed.link')}</label>
      <div class="copyrow">
        <input id="embed-url" readonly value={url} onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
        <button class="btn sm" onclick={() => copy(url)}><Icon name="copy" size={16} />{t('common.copy')}</button>
      </div>
      <label class="check"><input type="checkbox" bind:checked={sound} />{t('embed.sound')}</label>
      <label for="embed-participant">{t('embed.participantLink')}</label>
      <div class="copyrow">
        <input id="embed-participant" readonly value={link.participant_url} onfocus={(e) => (e.currentTarget as HTMLInputElement).select()} />
        <button class="btn sm" onclick={() => copy(link!.participant_url)}><Icon name="copy" size={16} />{t('common.copy')}</button>
      </div>
      <label for="embed-snippet">{t('embed.snippet')}</label>
      <div class="copyrow">
        <textarea id="embed-snippet" readonly rows="3">{snippet}</textarea>
        <button class="btn sm" onclick={() => copy(snippet)}><Icon name="copy" size={16} />{t('common.copy')}</button>
      </div>
      <p class="muted">{t('embed.validUntil', { time: until })}</p>
      <p class="note" role="note"><Icon name="shield" size={16} />{t('embed.warning')}</p>
      <div class="row">
        <button class="btn sm danger" onclick={revoke}><Icon name="x" size={16} />{t('embed.revoke')}</button>
      </div>
    </div>
  {/if}
</Modal>

<style>
  .embed-box { display: grid; gap: 0.5rem; }
  .embed-box p { margin: 0; }
  .embed-box label { font-weight: 650; margin-top: 0.4rem; }
  .copyrow { display: flex; gap: 0.5rem; align-items: start; }
  .copyrow input, .copyrow textarea { flex: 1; min-width: 0; font-family: var(--font-mono, monospace); font-size: 0.85rem; }
  .note { display: flex; gap: 0.4rem; align-items: center; }
  .row { display: flex; gap: 0.5rem; }
</style>
