<script lang="ts">
  import { api } from '../lib/api';
  import { GOOGLE_TARGET_KEY, googleTarget, readGoogleReturn } from '../lib/integrations';
  import type { Presentation } from '../lib/types';
  import { errorText, navigate } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Shell from '../components/Shell.svelte';
  import Icon from '../components/Icon.svelte';

  // /import/google: where Google sends the presenter back after the
  // consent page (code and state), and the "Open with" target of Google
  // Drive (state with the file id). The code is posted to the server with
  // the session's CSRF token; the server checks that this login session
  // started the import.
  const ret = readGoogleReturn(location.search);
  // Keep the code out of the address bar and the history.
  if (location.search) history.replaceState(history.state, '', location.pathname);

  let phase = $state<'working' | 'done' | 'cancelled' | 'open' | 'none' | 'error'>(
    ret.kind === 'callback' || ret.kind === 'denied' ? 'working' : ret.kind === 'open' ? 'open' : 'none',
  );
  let error = $state('');
  let busy = $state(false);

  function target(): 'edit' | 'present' {
    try {
      const v = sessionStorage.getItem(GOOGLE_TARGET_KEY);
      sessionStorage.removeItem(GOOGLE_TARGET_KEY);
      return googleTarget(v);
    } catch {
      return 'edit';
    }
  }

  async function finish() {
    if (ret.kind === 'denied') {
      // Tell the server, so the state is used up and the refusal audited.
      await api.post('/api/v1/integrations/google/finish', { state: ret.state, error: ret.error }).catch(() => {});
      phase = 'cancelled';
      return;
    }
    if (ret.kind !== 'callback') return;
    try {
      const p = await api.post<Presentation>('/api/v1/integrations/google/finish', { state: ret.state, code: ret.code });
      phase = 'done';
      navigate(`/${target()}/${p.id}`, true);
    } catch (e) {
      error = errorText(e, t('common.error'));
      phase = 'error';
    }
  }
  finish();

  async function startOpen() {
    if (ret.kind !== 'open' || busy) return;
    busy = true;
    error = '';
    try {
      const r = await api.post<{ auth_url: string }>('/api/v1/integrations/google/start', { url: ret.fileId, language: lang() });
      location.assign(r.auth_url);
    } catch (e) {
      error = errorText(e, t('common.error'));
      busy = false;
    }
  }
</script>

<Shell>
  <h1>{t('googleImport.title')}</h1>
  <div class="card stack">
    {#if phase === 'working' || phase === 'done'}
      <p role="status" aria-live="polite" class="working"><span class="spinner" aria-hidden="true"></span>{t('googleImport.working')}</p>
    {:else if phase === 'cancelled'}
      <p role="status">{t('googleImport.cancelled')}</p>
      <p><a class="btn" href="/dashboard">{t('common.goHome')}</a></p>
    {:else if phase === 'error'}
      <p class="error" role="alert"><Icon name="x" size={16} />{t('googleImport.failed')} {error}</p>
      <p><a class="btn" href="/dashboard">{t('common.goHome')}</a></p>
    {:else if phase === 'open'}
      <p>{t('googleImport.openWith')}</p>
      <p class="muted">{t('dash.googlePrivacy')}</p>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <div class="row">
        <button class="btn primary" onclick={startOpen} disabled={busy} aria-busy={busy}><Icon name="globe" size={16} />{t('dash.googleSignIn')}</button>
        <a class="btn ghost" href="/dashboard">{t('common.cancel')}</a>
      </div>
    {:else}
      <p role="alert">{t('googleImport.noState')}</p>
      <p><a class="btn" href="/dashboard">{t('common.goHome')}</a></p>
    {/if}
  </div>
</Shell>

<style>
  .card { max-width: 44rem; padding: 1.2rem 1.4rem; }
  .row { display: flex; flex-wrap: wrap; gap: 0.6rem; }
  .working { display: flex; gap: 0.6rem; align-items: center; }
  .error { color: var(--danger); font-weight: 650; display: flex; gap: 0.4rem; align-items: center; flex-wrap: wrap; }
</style>
