<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { api } from '../lib/api';
  import { formatDateTime } from '../lib/format';
  import {
    applyPreset,
    emptyPlatformForm,
    PLATFORM_PRESETS,
    platformBody,
    platformToForm,
    presetNeedsBase,
    type LtiPlatform,
    type LtiPlatformForm,
    type LtiToolInfo,
  } from '../lib/lti';
  import { unitOptions } from '../lib/org';
  import type { UnitsView } from '../lib/types';
  import { errorText, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import Modal from './Modal.svelte';

  // Admin, LMS (LTI 1.3): the values to paste into the learning platform,
  // the tool's signing keys, dynamic registration links and the registered
  // platforms (docs/INTEGRATIONS.md, "LMS (LTI 1.3)").
  let info = $state<LtiToolInfo | null>(null);
  let platforms = $state<LtiPlatform[]>([]);
  let units = $state<UnitsView | null>(null);
  const unitOpts = $derived(unitOptions(units?.units ?? []));
  let error = $state('');
  let editing = $state<LtiPlatform | null>(null);
  let open = $state(false);
  let form = $state<LtiPlatformForm>(emptyPlatformForm());
  let formError = $state('');
  let saving = $state(false);
  let preset = $state('');
  let presetBase = $state('');
  let regUnit = $state('');
  let regLink = $state<{ url: string; expires_at: number } | null>(null);

  async function load() {
    try {
      info = await api.get<LtiToolInfo>('/api/v1/admin/lti');
      if (info.enabled) platforms = (await api.get<LtiPlatform[]>('/api/v1/admin/lti/platforms')) ?? [];
      units = await api.get<UnitsView>('/api/v1/admin/units').catch(() => null);
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
  }
  load();

  function copy(text: string) {
    navigator.clipboard?.writeText(text).then(() => toast(t('present.copied')), () => {});
  }

  function add() {
    editing = null;
    form = emptyPlatformForm();
    preset = '';
    presetBase = '';
    formError = '';
    open = true;
  }
  function edit(p: LtiPlatform) {
    editing = p;
    form = platformToForm(p);
    preset = '';
    formError = '';
    open = true;
  }
  const selectedPreset = $derived(PLATFORM_PRESETS.find((p) => p.id === preset));
  function usePreset() {
    if (!selectedPreset) return;
    if (presetNeedsBase(selectedPreset) && !/^https:\/\/\S+$/.test(presetBase.trim())) {
      formError = t('lti.admin.presetBaseNeeded');
      return;
    }
    formError = '';
    form = applyPreset(form, selectedPreset, presetBase);
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    saving = true;
    formError = '';
    try {
      if (editing) await api.put('/api/v1/admin/lti/platforms/' + editing.id, platformBody(form));
      else await api.post('/api/v1/admin/lti/platforms', platformBody(form));
      open = false;
      toast(t('common.saved'));
      await load();
    } catch (err) {
      formError = errorText(err, t('common.error'));
    } finally {
      saving = false;
    }
  }
  async function remove(p: LtiPlatform) {
    if (!(await ask(t('lti.admin.confirmDelete', { name: p.name }), { danger: true }))) return;
    try {
      await api.del('/api/v1/admin/lti/platforms/' + p.id);
      await load();
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
  async function rotate() {
    if (!(await ask(t('lti.admin.confirmRotate'), { confirm: t('lti.admin.rotate') }))) return;
    try {
      info = await api.post<LtiToolInfo>('/api/v1/admin/lti/keys/rotate');
      toast(t('lti.admin.rotated'));
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
  async function registrationLink() {
    try {
      regLink = await api.post<{ url: string; expires_at: number }>('/api/v1/admin/lti/registrations', { unit_id: regUnit });
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
  const unitName = (id?: string) => unitOpts.find((u) => u.id === id)?.label.trim() ?? '';
</script>

{#if error}
  <p class="error-text" role="alert">{error}</p>
{:else if !info}
  <div class="center" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
{:else if !info.enabled}
  <section class="card">
    <h2><Icon name="link" /> {t('lti.admin.title')}</h2>
    <p>{t('lti.admin.disabled')}</p>
  </section>
{:else}
  {@const d = info}
  <section class="card" aria-labelledby="lti-tool-h">
    <h2 id="lti-tool-h"><Icon name="link" /> {t('lti.admin.tool')}</h2>
    <p class="muted">{t('lti.admin.toolHelp')}</p>
    {#if !d.https}<p class="warn" role="note"><Icon name="shield" size={16} /> {t('lti.admin.needsHttps')}</p>{/if}
    <dl class="kv">
      {#each [['lti.admin.loginURL', d.login_url], ['lti.admin.launchURL', d.launch_url], ['lti.admin.deepLinkURL', d.deep_link_url], ['lti.admin.jwksURL', d.jwks_url], ['lti.admin.domain', d.domain]] as [label, value] (label)}
        <dt>{t(label)}</dt>
        <dd><code>{value}</code> <button class="btn sm ghost" type="button" onclick={() => copy(value)} aria-label={t('lti.admin.copyLabel', { what: t(label) })}><Icon name="copy" size={16} /></button></dd>
      {/each}
    </dl>
    <details>
      <summary>{t('lti.admin.jsonConfig')}</summary>
      <p class="muted small">{t('lti.admin.jsonConfigHelp')}</p>
      <textarea class="json" readonly rows="12" spellcheck="false" aria-label={t('lti.admin.jsonConfig')} value={JSON.stringify(d.tool_configuration, null, 2)}></textarea>
      <button class="btn sm" type="button" onclick={() => copy(JSON.stringify(d.tool_configuration, null, 2))}><Icon name="copy" size={16} />{t('common.copy')}</button>
    </details>
    <details>
      <summary>{t('lti.admin.canvasConfig')}</summary>
      <p class="muted small">{t('lti.admin.canvasConfigHelp')}</p>
      <textarea class="json" readonly rows="12" spellcheck="false" aria-label={t('lti.admin.canvasConfig')} value={JSON.stringify(d.canvas_configuration, null, 2)}></textarea>
      <button class="btn sm" type="button" onclick={() => copy(JSON.stringify(d.canvas_configuration, null, 2))}><Icon name="copy" size={16} />{t('common.copy')}</button>
    </details>
  </section>

  <section class="card" aria-labelledby="lti-reg-h">
    <h2 id="lti-reg-h">{t('lti.admin.dynamic')}</h2>
    <p class="muted">{t('lti.admin.dynamicHelp')}</p>
    <div class="row">
      {#if unitOpts.length}
        <label class="field inline"><span>{t('lti.admin.unit')}</span>
          <select bind:value={regUnit}>
            <option value="">{t('lti.admin.noUnit')}</option>
            {#each unitOpts as u (u.id)}<option value={u.id}>{u.label}</option>{/each}
          </select>
        </label>
      {/if}
      <button class="btn" type="button" onclick={registrationLink}><Icon name="link" size={18} />{t('lti.admin.createLink')}</button>
    </div>
    {#if regLink}
      <p role="status">{t('lti.admin.linkReady', { time: formatDateTime(regLink.expires_at, lang()) })}</p>
      <p><code class="wrap">{regLink.url}</code> <button class="btn sm" type="button" onclick={() => copy(regLink!.url)}><Icon name="copy" size={16} />{t('common.copy')}</button></p>
    {/if}
  </section>

  <section class="card" aria-labelledby="lti-keys-h">
    <h2 id="lti-keys-h">{t('lti.admin.keys')}</h2>
    <p class="muted">{t('lti.admin.keysHelp')}</p>
    <div class="table-wrap">
      <table class="data">
        <caption class="sr-only">{t('lti.admin.keys')}</caption>
        <thead><tr><th scope="col">{t('lti.admin.kid')}</th><th scope="col">{t('admin.status')}</th><th scope="col">{t('lti.admin.created')}</th></tr></thead>
        <tbody>
          {#each d.keys ?? [] as k (k.kid)}
            <tr>
              <td><code>{k.kid}</code></td>
              <td>{#if k.status === 'active'}<span class="pill ok">{t('lti.admin.keyActive')}</span>{:else}<span class="pill">{t('lti.admin.keyRetiring')}</span>{/if}</td>
              <td>{formatDateTime(k.created_at, lang())}</td>
            </tr>
          {:else}
            <tr><td colspan="3" class="muted">{t('lti.admin.noKeys')}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
    <button class="btn" type="button" onclick={rotate}><Icon name="shield" size={18} />{t('lti.admin.rotate')}</button>
  </section>

  <section class="card" aria-labelledby="lti-plat-h">
    <div class="head">
      <h2 id="lti-plat-h">{t('lti.admin.platforms')}</h2>
      <button class="btn primary" type="button" onclick={add}><Icon name="plus" size={18} />{t('lti.admin.add')}</button>
    </div>
    <div class="table-wrap">
      <table class="data">
        <caption class="sr-only">{t('lti.admin.platforms')}</caption>
        <thead><tr><th scope="col">{t('lti.admin.name')}</th><th scope="col">{t('lti.admin.issuer')}</th><th scope="col">{t('lti.admin.clientID')}</th><th scope="col">{t('admin.status')}</th><th scope="col"><span class="sr-only">{t('lti.admin.actions')}</span></th></tr></thead>
        <tbody>
          {#each platforms as p (p.id)}
            <tr>
              <td><strong>{p.name}</strong>{#if p.unit_id}<br /><small class="muted">{unitName(p.unit_id)}</small>{/if}</td>
              <td><code>{p.issuer}</code></td>
              <td><code>{p.client_id}</code></td>
              <td>
                {#if p.enabled}<span class="pill ok">{t('integrations.enabled')}</span>{:else}<span class="pill">{t('integrations.disabled')}</span>{/if}
                {#if p.store_pii}<br /><small>{t('lti.admin.piiOn')}</small>{/if}
              </td>
              <td class="actions">
                <button class="btn sm" type="button" onclick={() => edit(p)} aria-label={t('lti.admin.editNamed', { name: p.name })}><Icon name="edit" size={16} /></button>
                <button class="btn sm danger" type="button" onclick={() => remove(p)} aria-label={t('lti.admin.deleteNamed', { name: p.name })}><Icon name="trash" size={16} /></button>
              </td>
            </tr>
          {:else}
            <tr><td colspan="5" class="muted">{t('lti.admin.none')}</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
  <p class="muted">{t('lti.admin.guide')}</p>
{/if}

<Modal bind:open title={editing ? t('lti.admin.edit') : t('lti.admin.add')} wide>
  <form id="lti-platform" onsubmit={save}>
    {#if !editing}
      <fieldset class="group">
        <legend>{t('lti.admin.preset')}</legend>
        <div class="row">
          <label class="field inline"><span>{t('lti.admin.presetLMS')}</span>
            <select bind:value={preset}>
              <option value="">{t('lti.admin.presetNone')}</option>
              {#each PLATFORM_PRESETS as p (p.id)}<option value={p.id}>{p.name}</option>{/each}
            </select>
          </label>
          {#if selectedPreset && presetNeedsBase(selectedPreset)}
            <label class="field inline"><span>{t('lti.admin.presetBase')}</span><input type="url" bind:value={presetBase} placeholder="https://moodle.school.example" /></label>
          {/if}
          <button class="btn" type="button" disabled={!preset} onclick={usePreset}>{t('lti.admin.presetApply')}</button>
        </div>
      </fieldset>
    {/if}
    <div class="grid">
      <label class="field"><span>{t('lti.admin.name')}</span><input bind:value={form.name} required maxlength="120" /></label>
      <label class="field"><span>{t('lti.admin.issuer')}</span><input type="url" bind:value={form.issuer} required placeholder="https://lms.example" /></label>
      <label class="field"><span>{t('lti.admin.clientID')}</span><input bind:value={form.client_id} required maxlength="255" /></label>
      <label class="field"><span>{t('lti.admin.deployments')}</span><textarea rows="2" bind:value={form.deployments} required aria-describedby="lti-dep-hint"></textarea></label>
      <p class="muted small span" id="lti-dep-hint">{t('lti.admin.deploymentsHint')}</p>
      <label class="field"><span>{t('lti.admin.authURL')}</span><input type="url" bind:value={form.auth_url} required /></label>
      <label class="field"><span>{t('lti.admin.platformJWKS')}</span><input type="url" bind:value={form.jwks_url} required /></label>
      <label class="field"><span>{t('lti.admin.tokenURL')}</span><input type="url" bind:value={form.token_url} aria-describedby="lti-token-hint" /></label>
      <label class="field"><span>{t('lti.admin.tokenAudience')} ({t('common.optional')})</span><input bind:value={form.token_audience} /></label>
      <p class="muted small span" id="lti-token-hint">{t('lti.admin.tokenHint')}</p>
      <label class="field"><span>{t('lti.admin.unit')}</span>
        <select bind:value={form.unit_id} aria-describedby="lti-unit-hint">
          <option value="">{t('lti.admin.noUnit')}</option>
          {#each unitOpts as u (u.id)}<option value={u.id}>{u.label}</option>{/each}
        </select>
      </label>
      <label class="field"><span>{t('lti.admin.instructorAccess')}</span>
        <select bind:value={form.instructor_access}>
          <option value="editor">{t('lti.admin.access.editor')}</option>
          <option value="viewer">{t('lti.admin.access.viewer')}</option>
          <option value="none">{t('lti.admin.access.none')}</option>
        </select>
      </label>
      <p class="muted small span" id="lti-unit-hint">{t('lti.admin.unitHint')}</p>
      <label class="field span"><span>{t('lti.admin.frameOrigins')} ({t('common.optional')})</span><textarea rows="2" bind:value={form.frame_origins} aria-describedby="lti-frame-hint" placeholder="https://lms.example"></textarea></label>
      <p class="muted small span" id="lti-frame-hint">{t('lti.admin.frameOriginsHint')}</p>
    </div>
    <fieldset class="group">
      <legend>{t('lti.admin.privacy')}</legend>
      <label class="check"><input type="checkbox" bind:checked={form.store_pii} aria-describedby="lti-pii-hint" />{t('lti.admin.storePII')}</label>
      <p class="muted small" id="lti-pii-hint">{t('lti.admin.storePIIHint')}</p>
      <label class="check"><input type="checkbox" bind:checked={form.link_by_email} aria-describedby="lti-link-hint" />{t('lti.admin.linkByEmail')}</label>
      <p class="muted small" id="lti-link-hint">{t('lti.admin.linkByEmailHint')}</p>
      <label class="check"><input type="checkbox" bind:checked={form.nrps} aria-describedby="lti-nrps-hint" />{t('lti.admin.nrps')}</label>
      <p class="muted small" id="lti-nrps-hint">{t('lti.admin.nrpsHint')}</p>
      <label class="check"><input type="checkbox" bind:checked={form.enabled} />{t('lti.admin.enabled')}</label>
    </fieldset>
    {#if editing?.effective_origins?.length}
      <p class="muted small">{t('lti.admin.effectiveOrigins')} <code>{editing.effective_origins.join(' ')}</code></p>
    {/if}
    {#if formError}<p class="error-text" role="alert">{formError}</p>{/if}
  </form>
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
    <button class="btn primary" type="submit" form="lti-platform" disabled={saving}>{t('common.save')}</button>
  {/snippet}
</Modal>

<style>
  h2 { display: flex; align-items: center; gap: 0.5rem; font-size: 1.1rem; }
  .card { margin-bottom: 1rem; }
  .kv { display: grid; grid-template-columns: auto 1fr; gap: 0.35rem 1rem; margin: 0 0 0.6rem; align-items: center; }
  .kv dt { color: var(--muted); }
  .kv dd { margin: 0; font-weight: 650; word-break: break-all; }
  .json { width: 100%; font-family: ui-monospace, monospace; font-size: 0.8rem; margin: 0.4rem 0; }
  .row { display: flex; flex-wrap: wrap; gap: 0.6rem; align-items: end; }
  .head { display: flex; justify-content: space-between; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  .table-wrap { overflow: auto; margin-bottom: 0.6rem; }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr)); gap: 0 1rem; }
  .span { grid-column: 1 / -1; }
  .small { font-size: 0.85rem; margin: 0 0 0.6rem; }
  .warn { color: var(--danger); display: flex; align-items: center; gap: 0.4rem; }
  .wrap { word-break: break-all; }
  .actions { white-space: nowrap; }
  .inline { margin: 0; }
</style>
