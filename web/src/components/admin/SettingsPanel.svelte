<script lang="ts">
  import { api, ApiError } from '../../lib/api';
  import { ask } from '../../state/ask.svelte';
  import { errorText, toast } from '../../state/app.svelte';
  import { t, lang } from '../../state/i18n.svelte';
  import { formatDateTime } from '../../lib/format';
  import Icon from '../Icon.svelte';
  import SettingField from './SettingField.svelte';
  import {
    bySection, changes, fieldErrors, generalErrors, ifMatch, initial, labelKey, risky, search, sectionKey,
    type SettingField as Field, type SettingsView,
  } from '../../lib/settings';

  // Admin → Settings: every configuration key, grouped in sections, with
  // search. Changes are collected in a draft and saved together; the
  // server validates the whole configuration and answers with errors per
  // field. Saving sends the version the editor was loaded with, so two
  // administrators cannot overwrite each other unnoticed.
  let view = $state<SettingsView | null>(null);
  let loadError = $state('');
  let draft = $state<Record<string, unknown>>({});
  let errors = $state<Record<string, string[]>>({});
  let query = $state('');
  let saving = $state(false);
  let stale = $state(false);

  function reset(v: SettingsView) {
    view = v;
    draft = Object.fromEntries(v.fields.map((f) => [f.key, initial(f)]));
    errors = {};
    stale = false;
  }
  async function load() {
    loadError = '';
    try {
      reset(await api.get<SettingsView>('/api/v1/admin/settings'));
    } catch (e) {
      loadError = errorText(e, t('common.error'));
    }
  }
  load();

  const shown = $derived(view ? search(view.fields, query, t) : []);
  const groups = $derived(view ? bySection(view.sections, shown) : []);
  const pending = $derived(view ? changes(view.fields, draft) : {});
  const count = $derived(Object.keys(pending).length);
  const general = $derived(view ? generalErrors(errors, view.fields) : []);
  const labels = (keys: string[]) => keys.map((k) => t(labelKey(k))).join(', ');

  function failed(e: unknown) {
    if (e instanceof ApiError) {
      if (e.code === 'stale') stale = true;
      const f = fieldErrors(e.data);
      errors = Object.keys(f).length ? f : { '': [errorText(e, t('common.error'))] };
      const first = Object.keys(f)[0];
      if (first) document.querySelector<HTMLElement>(`[data-key="${CSS.escape(first)}"] input, [data-key="${CSS.escape(first)}"] select`)?.focus();
    } else {
      errors = { '': [errorText(e, t('common.error'))] };
    }
  }

  async function save() {
    if (!view || !count) return;
    const r = risky(view.fields, Object.keys(pending));
    if (r.length && !(await ask(t('settings.confirmRisky', { keys: labels(r) }), { title: t('settings.confirmTitle'), confirm: t('settings.save'), danger: true }))) return;
    saving = true;
    try {
      reset(await api.put<SettingsView>('/api/v1/admin/settings', { version: view.version, set: pending }));
      toast(t('settings.saved'));
    } catch (e) {
      failed(e);
    } finally {
      saving = false;
    }
  }

  async function resetField(f: Field) {
    if (!view) return;
    const ok = risky(view.fields, [f.key]).length
      ? await ask(t('settings.confirmRisky', { keys: labels([f.key]) }), { title: t('settings.confirmTitle'), confirm: t('settings.reset'), danger: true })
      : await ask(t('settings.confirmReset', { key: t(labelKey(f.key)) }), { confirm: t('settings.reset') });
    if (!ok) return;
    try {
      const v = await api.request<SettingsView>('/api/v1/admin/settings/' + encodeURIComponent(f.key), { method: 'DELETE', headers: { 'If-Match': ifMatch(view.version) } });
      const keep = { ...draft };
      reset(v);
      for (const k of Object.keys(keep)) if (k !== f.key) draft[k] = keep[k];
      toast(t('settings.saved'));
    } catch (e) {
      failed(e);
    }
  }

  async function clearSecret(f: Field) {
    if (!view || !(await ask(t('settings.confirmClear', { key: t(labelKey(f.key)) }), { confirm: t('settings.secretClear'), danger: true }))) return;
    try {
      reset(await api.put<SettingsView>('/api/v1/admin/settings', { version: view.version, set: { [f.key]: '' } }));
      toast(t('settings.saved'));
    } catch (e) {
      failed(e);
    }
  }

  function discard() {
    if (view) reset(view);
  }
</script>

<section class="settings" aria-labelledby="settings-title">
  <h2 id="settings-title" class="sr-only">{t('settings.title')}</h2>
  {#if loadError}
    <div class="card" role="alert"><p class="error-text">{loadError}</p><button class="btn" onclick={load}>{t('settings.retry')}</button></div>
  {:else if !view}
    <div class="center"><span class="spinner" role="status" aria-label={t('settings.loading')}></span></div>
  {:else}
    <p class="muted intro">{t('settings.intro')}</p>
    {#if !view.editable}<p class="note card" role="note"><Icon name="lock" size={18} /> {t('settings.disabled')}</p>{/if}
    {#if view.pending_restart.length}
      <div class="banner card" role="status">
        <Icon name="reset" size={20} />
        <div><strong>{t('settings.restartBanner')}</strong><br /><span class="muted">{labels(view.pending_restart)}</span></div>
      </div>
    {/if}
    <div class="tools row">
      <label class="sr-only" for="settings-q">{t('settings.search')}</label>
      <input id="settings-q" type="search" placeholder={t('settings.search')} bind:value={query} />
      <a class="btn" href="/api/v1/admin/settings/export" download><Icon name="download" size={18} />{t('settings.export')}</a>
    </div>
    {#if view.updated_at}<p class="hint">{t('settings.lastChange', { who: view.updated_by || '—', when: formatDateTime(view.updated_at, lang()) })}</p>{/if}
    {#if groups.length > 1}
      <nav class="toc" aria-label={t('settings.sections')}>
        {#each groups as g (g.section)}<a href="#settings-{g.section}">{t(sectionKey(g.section))}</a>{/each}
      </nav>
    {/if}
    {#if general.length}
      <div class="card" role="alert">
        <ul class="error-text">{#each general as m (m)}<li>{m}</li>{/each}</ul>
        {#if stale}<button class="btn" onclick={load}>{t('settings.reload')}</button>{/if}
      </div>
    {/if}
    {#if !groups.length}<p class="muted" role="status">{t('settings.noMatch')}</p>{/if}
    {#each groups as g (g.section)}
      <section class="card sect" id="settings-{g.section}" aria-labelledby="settings-h-{g.section}">
        <h3 id="settings-h-{g.section}">{t(sectionKey(g.section))}</h3>
        {#each g.fields as f (f.key)}
          <SettingField field={f} bind:value={draft[f.key]} errors={errors[f.key] ?? []} onreset={resetField} onclear={clearSecret} />
        {/each}
      </section>
    {/each}
    {#if view.editable}
      <div class="bar card" role="region" aria-label={t('settings.actions')}>
        <span aria-live="polite">{count ? t('settings.unsavedCount', { count }) : t('settings.noChanges')}</span>
        <span class="spacer"></span>
        <button class="btn" onclick={discard} disabled={!count || saving}>{t('settings.discard')}</button>
        <button class="btn primary" onclick={save} disabled={!count || saving}>{t('settings.save')}</button>
      </div>
    {/if}
  {/if}
</section>

<style>
  .settings { display: grid; gap: 1rem; }
  .intro { margin: 0; }
  .banner { display: flex; gap: 0.8rem; align-items: flex-start; border-color: var(--warning, var(--primary)); }
  .note { display: flex; gap: 0.5rem; align-items: center; margin: 0; }
  .tools input { flex: 1; min-width: 12rem; }
  .toc { display: flex; flex-wrap: wrap; gap: 0.3rem 0.9rem; }
  .toc a { min-height: 24px; display: inline-flex; align-items: center; }
  /* A section link must not leave the heading under the sticky top bar. */
  .sect { scroll-margin-top: 6rem; }
  .sect h3 { margin: 0 0 0.3rem; font-size: 1.1rem; }
  .bar { position: sticky; bottom: 0.5rem; display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; z-index: 2; }
  .spacer { flex: 1; }
  .hint { margin: 0; }
</style>
