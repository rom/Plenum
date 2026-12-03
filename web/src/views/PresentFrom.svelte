<script lang="ts">
  import { api } from '../lib/api';
  import { linkHost, presentFromLink } from '../lib/embed';
  import type { Presentation } from '../lib/types';
  import { errorText, navigate } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Shell from '../components/Shell.svelte';
  import Icon from '../components/Icon.svelte';

  // "Present in Plenum": /present-from?url=<Google Slides or PPTX link>.
  // Nothing is downloaded until the signed-in presenter confirms, so a link
  // on another site cannot make Plenum fetch or create anything.
  const link = presentFromLink(location.search);
  const host = link ? linkHost(link) : '';
  let busy = $state(false);
  let error = $state('');

  async function start(target: 'present' | 'edit') {
    if (!link || busy) return;
    busy = true;
    error = '';
    try {
      const p = await api.post<Presentation>('/api/v1/present-from', { url: link, language: lang() });
      navigate(`/${target}/${p.id}`, true);
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }
</script>

<Shell>
  <h1>{t('presentFrom.title')}</h1>
  <div class="card stack">
    {#if !link}
      <p role="alert">{t('presentFrom.noLink')}</p>
      <p><a class="btn" href="/dashboard">{t('common.goHome')}</a></p>
    {:else}
      <p>{t('presentFrom.intro', { host })}</p>
      <p class="muted link">{link}</p>
      <p class="muted">{t('presentFrom.note')}</p>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <div class="row">
        <button class="btn primary" onclick={() => start('present')} disabled={busy} aria-busy={busy}><Icon name="play" size={16} />{t('presentFrom.present')}</button>
        <button class="btn" onclick={() => start('edit')} disabled={busy}><Icon name="edit" size={16} />{t('presentFrom.edit')}</button>
        <a class="btn ghost" href="/dashboard">{t('common.cancel')}</a>
      </div>
    {/if}
  </div>
</Shell>

<style>
  .card { max-width: 44rem; padding: 1.2rem 1.4rem; }
  .link { word-break: break-all; }
  .row { display: flex; flex-wrap: wrap; gap: 0.6rem; }
  .error { color: var(--danger); font-weight: 650; }
</style>
