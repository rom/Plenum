<script lang="ts">
  import { ask } from '../state/ask.svelte';
  // The content catalogue: reusable questions, slides, quiz sets and
  // templates. Search and filter, preview, review (draft → review →
  // approved → retired), per-question statistics, import and export.
  import { api } from '../lib/api';
  import type { CatalogueDetail, CatalogueItem, CatalogueList, CatalogueStats, Presentation } from '../lib/types';
  import { maxDifficulty, parseTags, pct, seconds, statusLine } from '../lib/catalogue';
  import { relativeTime } from '../lib/format';
  import { languageNames, supported } from '../lib/i18n';
  import { errorText, navigate, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Shell from '../components/Shell.svelte';
  import Modal from '../components/Modal.svelte';
  import Icon from '../components/Icon.svelte';
  import MoreFormats from '../components/MoreFormats.svelte';
  import { extraFormats } from '../lib/exportformats';
  import CatalogueBrowser from '../components/CatalogueBrowser.svelte';
  import CataloguePreview from '../components/CataloguePreview.svelte';

  let list = $state<CatalogueList | null>(null);
  let selected = $state<string[]>([]);
  let reload = $state(0);
  let detail = $state<CatalogueDetail | null>(null);
  let detailError = $state('');
  let stats = $state<CatalogueStats | null>(null);
  let statsIndex = $state(0);
  let statsBusy = $state(false);
  let note = $state('');
  let busy = $state(false);
  let seq = 0;

  let editOpen = $state(false);
  let edit = $state({ title: '', description: '', tags: '', difficulty: 0, topic: '', objective: '', language: 'en', scope: 'personal', unit_id: '' });

  let importOpen = $state(false);
  let importCSV = $state(false);
  let importFile = $state<File | null>(null);
  let importScope = $state('personal');
  let importUnit = $state('');
  let importResult = $state<{ created: CatalogueItem[]; errors: { row: number; message: string }[]; warnings: { row: number; message: string }[] } | null>(null);
  let importError = $state('');

  let approvedOnly = $state<boolean | null>(null);
  $effect(() => {
    if (list?.can.settings && approvedOnly === null) approvedOnly = list.approved_only;
  });

  async function addStarter() {
    busy = true;
    try {
      const r = await api.post<{ added: number }>('/api/v1/catalogue/starter', {});
      toast(t('catalogue.starterAdded', { n: r.added }));
      reload++;
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  async function removeStarter() {
    if (!(await ask(t('catalogue.removeStarterConfirm'), { danger: true, confirm: t('catalogue.removeStarter') }))) return;
    busy = true;
    try {
      const r = await api.del<{ removed: number }>('/api/v1/catalogue/starter');
      toast(t('catalogue.starterRemoved', { n: r.removed }));
      if (detail?.item.tags.includes('starter')) detail = null;
      reload++;
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  async function open(it: CatalogueItem | string) {
    const id = typeof it === 'string' ? it : it.id;
    const n = ++seq;
    stats = null;
    statsIndex = 0;
    note = '';
    try {
      const d = await api.get<CatalogueDetail>('/api/v1/catalogue/' + id);
      if (n !== seq) return;
      detail = d;
      detailError = '';
      queueMicrotask(() => document.getElementById('cat-detail-title')?.focus());
    } catch (e) {
      if (n === seq) detailError = errorText(e, t('common.error'));
    }
  }

  async function act(action: string) {
    if (!detail) return;
    if (action === 'reject' && !note.trim()) {
      toast(t('catalogue.noteRequired'), 'error');
      document.getElementById('cat-note')?.focus();
      return;
    }
    if (action === 'retire' && !(await ask(t('catalogue.retireConfirm', { title: detail.item.title }), { danger: true, confirm: t('catalogue.action.retire') }))) return;
    busy = true;
    try {
      await api.post('/api/v1/catalogue/' + detail.item.id + '/status', { action, version: detail.item.version, note });
      toast(t('catalogue.done.' + action));
      reload++;
      await open(detail.item.id);
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  async function remove() {
    if (!detail || !(await ask(t('catalogue.deleteConfirm', { title: detail.item.title }), { danger: true }))) return;
    try {
      await api.del('/api/v1/catalogue/' + detail.item.id);
      toast(t('catalogue.deleted'));
      detail = null;
      reload++;
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function useTemplate() {
    if (!detail) return;
    try {
      const p = await api.post<Presentation>('/api/v1/catalogue/' + detail.item.id + '/use', {});
      navigate('/edit/' + p.id);
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function loadStats() {
    if (!detail) return;
    statsBusy = true;
    try {
      const r = await api.get<{ stats: CatalogueStats }>('/api/v1/catalogue/' + detail.item.id + '/stats?index=' + statsIndex);
      stats = r.stats;
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      statsBusy = false;
    }
  }

  function startEdit() {
    if (!detail) return;
    const it = detail.item;
    edit = { title: it.title, description: it.description, tags: it.tags.join(', '), difficulty: it.difficulty, topic: it.topic, objective: it.objective, language: it.language || 'en', scope: it.scope, unit_id: it.unit_id };
    editOpen = true;
  }

  async function saveEdit() {
    if (!detail) return;
    busy = true;
    try {
      const it = detail.item;
      await api.put('/api/v1/catalogue/' + it.id, { ...edit, kind: it.kind, category: it.category, tags: parseTags(edit.tags), unit_id: edit.scope === 'unit' ? edit.unit_id : '' });
      editOpen = false;
      toast(t('catalogue.updated'));
      reload++;
      await open(it.id);
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  async function runImport() {
    if (!importFile) return;
    busy = true;
    importError = '';
    importResult = null;
    try {
      const raw = await importFile.text();
      const p = new URLSearchParams({ scope: importScope, language: lang() });
      if (importScope === 'unit') p.set('unit', importUnit);
      if (importCSV) p.set('format', 'csv');
      importResult = await api.request('/api/v1/catalogue/import?' + p.toString(), { method: 'POST', raw, contentType: importCSV ? 'text/csv' : 'application/yaml' });
      reload++;
    } catch (e) {
      importError = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }

  async function setApprovedOnly(v: boolean) {
    try {
      await api.put('/api/v1/admin/catalogue/settings', { approved_only: v });
      approvedOnly = v;
      toast(t(v ? 'catalogue.approvedOnlyOn' : 'catalogue.approvedOnlyOff'));
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  const exportHref = (ids: string[], fmt: string) => '/api/v1/catalogue/export?ids=' + encodeURIComponent(ids.join(',')) + (fmt === 'yaml' ? '' : '&format=' + encodeURIComponent(fmt));
  const item = $derived(detail?.item);
  const statable = $derived(!!item && (item.kind === 'question' || item.kind === 'quiz' || item.kind === 'slide'));
  const flagged = $derived((stats?.flags ?? []).filter((f) => f !== 'small_sample'));
</script>

<Shell>
  <div class="head">
    <div>
      <h1>{t('catalogue.title')}</h1>
      <p class="muted">{t('catalogue.intro')}</p>
    </div>
    <div class="actions">
      <button class="btn" type="button" onclick={() => { importOpen = true; importResult = null; importError = ''; importFile = null; }}><Icon name="upload" size={16} />{t('catalogue.import')}</button>
      {#if selected.length}
        <a class="btn" href={exportHref(selected, 'yaml')} download><Icon name="download" size={16} />{t('catalogue.exportN', { count: selected.length })}</a>
        <a class="btn ghost" href={exportHref(selected, 'json')} download>JSON</a>
        <MoreFormats formats={extraFormats} href={(f) => exportHref(selected, f)} />
      {/if}
    </div>
  </div>

  {#if list?.can.settings && approvedOnly !== null}
    <section class="card settings" aria-labelledby="cat-settings">
      <h2 id="cat-settings">{t('catalogue.settings')}</h2>
      <label class="check"><input type="checkbox" checked={approvedOnly} onchange={(e) => setApprovedOnly(e.currentTarget.checked)} />{t('catalogue.approvedOnly')}</label>
      <p class="muted small">{t('catalogue.approvedOnlyHint')}</p>
    </section>
  {/if}

  {#if list?.can.starter}
    <section class="card settings" aria-labelledby="cat-starter">
      <h2 id="cat-starter">{t('catalogue.starter')}</h2>
      <p class="muted small">{t('catalogue.starterHint')}</p>
      <div class="row wrap">
        <button class="btn sm" type="button" disabled={busy} onclick={addStarter}><Icon name="plus" size={16} />{t('catalogue.addStarter')}</button>
        <button class="btn sm danger" type="button" disabled={busy} onclick={removeStarter}><Icon name="trash" size={16} />{t('catalogue.removeStarter')}</button>
      </div>
    </section>
  {/if}

  <div class="split">
    <section aria-labelledby="cat-results">
      <h2 id="cat-results" class="sr-only">{t('catalogue.results')}</h2>
      <CatalogueBrowser selectable bind:selected bind:list {reload} current={item?.id ?? ''} onopen={open} onstarter={addStarter} />
    </section>

    <section class="detail card" aria-labelledby="cat-detail-title" aria-live="polite">
      {#if detailError}<p class="error-text" role="alert">{detailError}</p>{/if}
      {#if item && detail}
        <h2 id="cat-detail-title" tabindex="-1">{item.title}</h2>
        <dl class="meta">
          <dt>{t('catalogue.kind')}</dt><dd>{t('catalogue.kind.' + item.kind)}{#if item.slide_type && item.kind === 'question'} · {t('type.' + item.slide_type)}{/if}</dd>
          <dt>{t('catalogue.status')}</dt><dd>{statusLine(item, t)}</dd>
          <dt>{t('catalogue.scope')}</dt><dd>{t('catalogue.scope.' + item.scope)}{#if detail.unit_name}: {detail.unit_name}{/if}</dd>
          <dt>{t('catalogue.owner')}</dt><dd>{item.owner_name || t('collab.someone')}</dd>
          {#if item.difficulty}<dt>{t('catalogue.difficulty')}</dt><dd>{item.difficulty} / {maxDifficulty}</dd>{/if}
          {#if item.topic}<dt>{t('catalogue.topic')}</dt><dd>{item.topic}</dd>{/if}
          {#if item.objective}<dt>{t('catalogue.objective')}</dt><dd>{item.objective}</dd>{/if}
          {#if item.tags.length}<dt>{t('catalogue.tags')}</dt><dd>{item.tags.map((x) => '#' + x).join(' ')}</dd>{/if}
          {#if item.language}<dt>{t('gallery.language')}</dt><dd>{languageNames[item.language as 'en'] ?? item.language}</dd>{/if}
          {#if item.translations?.length}
            <dt>{t('catalogue.otherLanguages')}</dt>
            <dd class="langs">{#each item.translations as tr (tr.id)}<button class="btn sm ghost" type="button" onclick={() => open(tr.id)}>{languageNames[tr.language as 'en'] ?? tr.language}</button>{/each}</dd>
          {/if}
          <dt>{t('catalogue.uses')}</dt><dd>{item.uses}</dd>
          <dt>{t('catalogue.updatedAt')}</dt><dd>{relativeTime(item.updated_at, Date.now(), lang())}</dd>
        </dl>
        {#if item.description}<p class="desc">{item.description}</p>{/if}

        <div class="row wrap">
          {#if item.kind === 'template' && item.can_use}<button class="btn primary sm" type="button" onclick={useTemplate}><Icon name="plus" size={16} />{t('catalogue.useTemplate')}</button>{/if}
          {#if item.can_manage && item.status === 'draft'}<button class="btn sm" type="button" disabled={busy} onclick={() => act('submit')}>{t('catalogue.action.submit')}</button>{/if}
          {#if item.can_manage && item.status === 'review'}<button class="btn sm" type="button" disabled={busy} onclick={() => act('withdraw')}>{t('catalogue.action.withdraw')}</button>{/if}
          {#if item.can_manage}<button class="btn sm" type="button" onclick={startEdit}><Icon name="edit" size={16} />{t('catalogue.editDetails')}</button>{/if}
          <a class="btn sm ghost" href={exportHref([item.id], 'yaml')} download><Icon name="download" size={16} />YAML</a>
          <MoreFormats small formats={extraFormats} href={(f) => exportHref([item.id], f)} context={item.title} />
          {#if item.can_manage && item.status !== 'retired'}<button class="btn sm ghost" type="button" disabled={busy} onclick={() => act('retire')}>{t('catalogue.action.retire')}</button>{/if}
          {#if item.can_manage}<button class="btn sm danger" type="button" onclick={remove}><Icon name="trash" size={16} />{t('catalogue.delete')}</button>{/if}
        </div>

        {#if item.can_review}
          <section class="review" aria-labelledby="cat-review">
            <h3 id="cat-review">{t('catalogue.review')}</h3>
            <p class="muted small">{t('catalogue.reviewHint')}</p>
            <label class="field"><span>{t('catalogue.note')}</span><textarea id="cat-note" bind:value={note} maxlength="500" rows="2"></textarea></label>
            <div class="row">
              <button class="btn primary sm" type="button" disabled={busy} onclick={() => act('approve')}><Icon name="check" size={16} />{t('catalogue.action.approve')}</button>
              <button class="btn sm" type="button" disabled={busy} onclick={() => act('reject')}>{t('catalogue.action.reject')}</button>
            </div>
          </section>
        {/if}

        {#if detail.doc}
          <section aria-labelledby="cat-content">
            <h3 id="cat-content">{t('catalogue.contentV', { n: item.visible_version })}</h3>
            <CataloguePreview slides={detail.doc.slides} headingLevel={4} />
          </section>
        {/if}

        {#if statable}
          <section class="stats" aria-labelledby="cat-stats">
            <h3 id="cat-stats">{t('catalogue.stats')}</h3>
            <div class="row">
              {#if (detail.doc?.slides.length ?? 0) > 1}
                <label class="field inline"><span>{t('catalogue.statsSlide')}</span>
                  <select bind:value={statsIndex} onchange={() => (stats = null)}>{#each detail.doc?.slides ?? [] as s, i (i)}<option value={i}>{i + 1}. {s.title}</option>{/each}</select>
                </label>
              {/if}
              <button class="btn sm" type="button" disabled={statsBusy} onclick={loadStats}><Icon name="bars" size={16} />{t('catalogue.showStats')}</button>
            </div>
            {#if stats}
              {#if stats.flags.includes('small_sample')}<p class="note" role="note">{t('catalogue.smallSample', { n: stats.min_responses })}</p>{/if}
              {#if stats.suppressed}<p class="note" role="note">{t('catalogue.suppressed')}</p>{/if}
              <dl class="meta">
                <dt>{t('catalogue.uses')}</dt><dd>{stats.uses}</dd>
                <dt>{t('catalogue.responses')}</dt><dd>{stats.responses}</dd>
                {#if stats.correct_share !== undefined}<dt>{t('catalogue.correctShare')}</dt><dd>{pct(stats.correct_share)}</dd>{/if}
                {#if stats.avg_time_ms !== undefined}<dt>{t('catalogue.avgTime')}</dt><dd>{t('catalogue.secondsN', { n: seconds(stats.avg_time_ms) })}</dd>{/if}
                {#if stats.discrimination !== undefined}<dt>{t('catalogue.discrimination')}</dt><dd>{stats.discrimination.toFixed(2)} ({t('catalogue.upperLower', { upper: pct(stats.upper_share), lower: pct(stats.lower_share) })})</dd>{/if}
              </dl>
              {#if flagged.length}
                <ul class="flags">{#each flagged as f (f)}<li><Icon name="activity" size={14} />{t('catalogue.flag.' + f)}</li>{/each}</ul>
              {/if}
              {#if stats.options.length}
                <table class="opts">
                  <caption class="sr-only">{t('catalogue.distribution')}</caption>
                  <thead><tr><th scope="col">{t('a11y.option')}</th><th scope="col">{t('a11y.count')}</th><th scope="col">{t('a11y.percent')}</th></tr></thead>
                  <tbody>
                    {#each stats.options as o (o.id)}
                      <tr class:ok={o.correct}><th scope="row">{o.label}{#if o.correct} <span class="pill ok">{t('catalogue.correct')}</span>{/if}</th><td>{o.count}</td><td><span class="bar" style:--w="{o.share}%" aria-hidden="true"></span>{pct(o.share)}</td></tr>
                    {/each}
                  </tbody>
                </table>
              {/if}
            {/if}
          </section>
        {/if}

        {#if detail.versions.length}
          <section aria-labelledby="cat-versions">
            <h3 id="cat-versions">{t('catalogue.versions')}</h3>
            <table class="versions">
              <thead><tr><th scope="col">{t('catalogue.version')}</th><th scope="col">{t('catalogue.status')}</th><th scope="col">{t('catalogue.author')}</th><th scope="col">{t('catalogue.reviewer')}</th></tr></thead>
              <tbody>
                {#each [...detail.versions].reverse() as v (v.version)}
                  <tr>
                    <th scope="row">v{v.version}</th>
                    <td>{t('catalogue.status.' + v.status)}{#if v.note}<br /><small class="muted">{v.note}</small>{/if}</td>
                    <td>{v.created_by_name || '–'}<br /><small class="muted">{relativeTime(v.created_at, Date.now(), lang())}</small></td>
                    <td>{v.reviewed_by_name || '–'}{#if v.reviewed_at}<br /><small class="muted">{relativeTime(v.reviewed_at, Date.now(), lang())}</small>{/if}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </section>
        {/if}
      {:else}
        <h2 id="cat-detail-title" tabindex="-1" class="sr-only">{t('catalogue.details')}</h2>
        <p class="muted">{t('catalogue.detailHint')}</p>
      {/if}
    </section>
  </div>

  <Modal bind:open={editOpen} title={t('catalogue.editDetails')}>
    <form id="cat-edit-form" onsubmit={(e) => { e.preventDefault(); saveEdit(); }}>
      <label class="field"><span>{t('editor.title')}</span><input bind:value={edit.title} maxlength="200" required /></label>
      <label class="field"><span>{t('gallery.description')}</span><textarea bind:value={edit.description} maxlength="1000" rows="2"></textarea></label>
      <div class="grid">
        <label class="field"><span>{t('catalogue.scope')}</span>
          <select bind:value={edit.scope}>
            <option value="personal">{t('catalogue.scope.personal')}</option>
            {#if list?.can.units.length || edit.scope === 'unit'}<option value="unit">{t('catalogue.scope.unit')}</option>{/if}
            {#if list?.can.publish_org || edit.scope === 'org'}<option value="org">{t('catalogue.scope.org')}</option>{/if}
          </select>
        </label>
        {#if edit.scope === 'unit'}
          <label class="field"><span>{t('catalogue.unit')}</span>
            <select bind:value={edit.unit_id}>{#each list?.can.units ?? [] as u (u.id)}<option value={u.id}>{u.name}</option>{/each}{#if detail?.unit_name && !list?.can.units.some((u) => u.id === edit.unit_id)}<option value={edit.unit_id}>{detail.unit_name}</option>{/if}</select>
          </label>
        {/if}
        <label class="field"><span>{t('gallery.language')}</span><select bind:value={edit.language}>{#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}</select></label>
        <label class="field"><span>{t('catalogue.difficulty')}</span>
          <select bind:value={edit.difficulty}><option value={0}>—</option>{#each Array.from({ length: maxDifficulty }, (_, i) => i + 1) as d (d)}<option value={d}>{d}</option>{/each}</select>
        </label>
        <label class="field"><span>{t('catalogue.topic')}</span><input bind:value={edit.topic} maxlength="64" /></label>
      </div>
      <label class="field"><span>{t('catalogue.objective')}</span><input bind:value={edit.objective} maxlength="200" /></label>
      <label class="field"><span>{t('catalogue.tags')}</span><input bind:value={edit.tags} maxlength="300" placeholder={t('catalogue.tagsHint')} /></label>
    </form>
    {#snippet footer()}
      <button class="btn" type="button" onclick={() => (editOpen = false)}>{t('common.cancel')}</button>
      <button class="btn primary" type="submit" form="cat-edit-form" disabled={busy || !edit.title.trim()}>{t('catalogue.save')}</button>
    {/snippet}
  </Modal>

  <Modal bind:open={importOpen} title={t('catalogue.import')}>
    <form id="cat-import-form" onsubmit={(e) => { e.preventDefault(); runImport(); }}>
      <fieldset class="group">
        <legend>{t('catalogue.importFormat')}</legend>
        <label class="check"><input type="radio" name="cat-imp" checked={!importCSV} onchange={() => (importCSV = false)} />{t('catalogue.importFile')}</label>
        <label class="check"><input type="radio" name="cat-imp" checked={importCSV} onchange={() => (importCSV = true)} />{t('catalogue.importCsv')}</label>
      </fieldset>
      <p class="muted small">{t(importCSV ? 'catalogue.importCsvHint' : 'catalogue.importFileHint')}</p>
      <label class="field"><span>{t('catalogue.file')}</span><input type="file" accept={importCSV ? '.csv,text/csv' : '.yaml,.yml,.json'} onchange={(e) => (importFile = e.currentTarget.files?.[0] ?? null)} required /></label>
      <div class="grid">
        <label class="field"><span>{t('catalogue.scope')}</span>
          <select bind:value={importScope}>
            <option value="personal">{t('catalogue.scope.personal')}</option>
            {#if list?.can.units.length}<option value="unit">{t('catalogue.scope.unit')}</option>{/if}
            {#if list?.can.publish_org}<option value="org">{t('catalogue.scope.org')}</option>{/if}
          </select>
        </label>
        {#if importScope === 'unit'}
          <label class="field"><span>{t('catalogue.unit')}</span><select bind:value={importUnit}>{#each list?.can.units ?? [] as u (u.id)}<option value={u.id}>{u.name}</option>{/each}</select></label>
        {/if}
      </div>
      {#if importError}<p class="error-text" role="alert">{importError}</p>{/if}
      {#if importResult}
        <div role="status">
          <p>{t('catalogue.imported', { count: importResult.created.length })}</p>
          {#if importResult.errors.length}
            <ul class="issues">{#each importResult.errors as e, i (i)}<li>{t('catalogue.row', { n: e.row })}: {e.message}</li>{/each}</ul>
          {/if}
          {#if importResult.warnings.length}
            <ul class="issues muted">{#each importResult.warnings as e, i (i)}<li>{t('catalogue.row', { n: e.row })}: {e.message}</li>{/each}</ul>
          {/if}
        </div>
      {/if}
    </form>
    {#snippet footer()}
      <button class="btn" type="button" onclick={() => (importOpen = false)}>{t('common.close')}</button>
      <button class="btn primary" type="submit" form="cat-import-form" disabled={busy || !importFile || (importScope === 'unit' && !importUnit)}>{t('catalogue.import')}</button>
    {/snippet}
  </Modal>
</Shell>

<style>
  .head { display: flex; justify-content: space-between; align-items: flex-start; gap: 1rem; flex-wrap: wrap; margin-bottom: 1rem; }
  .head h1 { margin: 0 0 0.2rem; }
  .head p { margin: 0; }
  .actions { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .settings { margin-bottom: 1rem; padding: 0.8rem 1rem; }
  .settings h2 { font-size: 1rem; margin: 0 0 0.4rem; }
  .split { display: grid; grid-template-columns: minmax(0, 3fr) minmax(0, 2fr); gap: 1.2rem; align-items: start; }
  .detail { padding: 1rem; display: grid; gap: 0.8rem; position: sticky; top: 1rem; max-height: calc(100dvh - 2rem); overflow: auto; }
  .detail h2 { margin: 0; font-size: 1.25rem; overflow-wrap: anywhere; }
  .detail h3 { margin: 0.4rem 0; font-size: 1rem; }
  .meta { display: grid; grid-template-columns: max-content 1fr; gap: 0.2rem 0.8rem; margin: 0; font-size: 0.9rem; }
  .meta dt { font-weight: 650; color: var(--muted); }
  .meta dd { margin: 0; overflow-wrap: anywhere; }
  .meta dd.langs { display: flex; flex-wrap: wrap; gap: 0.3rem; }
  .desc { margin: 0; white-space: pre-wrap; }
  .row { display: flex; gap: 0.5rem; align-items: end; }
  .row.wrap { flex-wrap: wrap; }
  .field.inline { margin: 0; }
  .review { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.6rem 0.8rem; }
  .review textarea, form textarea { width: 100%; }
  .note { font-size: 0.88rem; padding: 0.4rem 0.6rem; border-radius: var(--radius-sm); background: var(--surface-2); margin: 0.4rem 0; }
  .flags { list-style: none; padding: 0; margin: 0.4rem 0; display: grid; gap: 0.2rem; font-weight: 650; }
  .flags li { display: flex; gap: 0.4rem; align-items: center; }
  table { width: 100%; border-collapse: collapse; font-size: 0.88rem; }
  th, td { text-align: start; padding: 0.3rem 0.4rem; border-bottom: 1px solid var(--border); vertical-align: top; }
  .opts td { white-space: nowrap; }
  .bar { display: inline-block; width: calc(var(--w) * 0.6); max-width: 60px; height: 0.6rem; background: var(--primary); border-radius: 3px; margin-inline-end: 0.4rem; }
  .small { font-size: 0.85rem; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 0 0.8rem; }
  .group { border: 0; padding: 0; margin: 0 0 0.4rem; display: grid; gap: 0.2rem; }
  .group legend { font-weight: 650; }
  .issues { font-size: 0.85rem; max-height: 10rem; overflow: auto; }
  @media (max-width: 900px) { .split { grid-template-columns: 1fr; } .detail { position: static; max-height: none; } }
</style>
