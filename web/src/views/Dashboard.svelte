<script lang="ts">
  import { api } from '../lib/api';
  import type { Presentation, PresentationSummary, Template } from '../lib/types';
  import { app, can, errorText, navigate, toast } from '../state/app.svelte';
  import { t, lang } from '../state/i18n.svelte';
  import { relativeTime } from '../lib/format';
  import { formatCode } from '../lib/code';
  import { languageNames, supported } from '../lib/i18n';
  import { decorationOf, loadThemes, themes } from '../state/themes.svelte';
  import { filterTemplates } from '../lib/themestyle';
  import { fontById } from '../lib/fonts';
  import { acceptFor, documentType, importFormats, isTextFile, issueWhere, titleFromFileName, type ImportFormat, type ImportIssue } from '../lib/importfmt';
  import Shell from '../components/Shell.svelte';
  import Modal from '../components/Modal.svelte';
  import Icon from '../components/Icon.svelte';

  let list = $state<PresentationSummary[] | null>(null);
  let query = $state('');
  let scope = $state<'mine' | 'all'>('mine');
  let templates = $state<Template[]>([]);
  let showTemplates = $state(false);
  let tplQuery = $state('');
  let showImport = $state(false);
  let showConvert = $state(false);
  let showTranscript = $state(false);
  let busy = $state(false);
  let error = $state('');
  let importText = $state('');
  let outline = $state('');
  let pptx = $state<File | null>(null);
  let convLang = $state<string>(lang());
  let includeContent = $state(false);
  let addQA = $state(true);
  let addRating = $state(true);
  let draft = $state<Presentation | null>(null);
  let draftThemes = $state<{ term: string; count: number }[]>([]);
  let transcript = $state('');
  let trTitle = $state('');
  let importFormat = $state<ImportFormat>('document');
  let importName = $state('');
  let importFile = $state<File | null>(null);
  let importTitle = $state('');
  let importErrors = $state<ImportIssue[]>([]);
  let importWarnings = $state<ImportIssue[]>([]);
  let importEncoding = $state('');
  let pictures = $state<{ found: number; stored: number; skipped: number } | null>(null);

  const fmtLabel: Record<ImportFormat, string> = { document: 'dash.fmtDocument', csv: 'dash.fmtCsv', kahoot: 'dash.fmtKahoot', mentimeter: 'dash.fmtMentimeter' };
  const fmtHint: Record<ImportFormat, string> = { document: 'dash.fmtDocumentHint', csv: 'dash.fmtCsvHint', kahoot: 'dash.fmtKahootHint', mentimeter: 'dash.fmtMentimeterHint' };

  loadThemes();
  async function load() {
    try {
      list = await api.get<PresentationSummary[]>('/api/v1/presentations' + (scope === 'all' ? '?scope=all' : ''));
    } catch (e) {
      error = errorText(e, t('common.error'));
      list = [];
    }
  }
  $effect(() => {
    scope;
    load();
  });

  const filtered = $derived((list ?? []).filter((p) => p.title.toLowerCase().includes(query.toLowerCase()) || p.code.includes(query.replace(/\s/g, ''))));
  const swatch = (name: string) => themes.list.find((x) => x.name === name);
  const shownTemplates = $derived(filterTemplates(templates, tplQuery, (type) => t('type.' + type)));

  async function create(body: Record<string, unknown>) {
    busy = true;
    try {
      const p = await api.post<Presentation>('/api/v1/presentations', { language: lang(), ...body });
      navigate('/edit/' + p.id);
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  async function openTemplates() {
    showTemplates = true;
    if (!templates.length) templates = await api.get<Template[]>('/api/v1/templates').catch(() => []);
  }

  async function importDoc(raw: string, type = 'application/yaml') {
    busy = true;
    error = '';
    try {
      const p = await api.request<Presentation>('/api/v1/presentations/import', { method: 'POST', raw, contentType: type });
      navigate('/edit/' + p.id);
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }

  const where = (i: ImportIssue) => issueWhere(i, (row) => t('dash.importRow', { row }));

  function resetImport() {
    draft = null;
    error = '';
    importFile = null;
    importName = '';
    importErrors = [];
    importWarnings = [];
    importEncoding = '';
  }

  async function onImportFile(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
    draft = null;
    importErrors = [];
    importWarnings = [];
    error = '';
    importFile = f;
    importName = f?.name ?? '';
    if (!f) return;
    if (importFormat === 'document') importText = await f.text();
    else importTitle = titleFromFileName(f.name);
  }

  async function previewImport() {
    if (!importFile) return;
    busy = true;
    error = '';
    draft = null;
    try {
      const qs = new URLSearchParams({ format: importFormat, language: convLang, title: importTitle });
      const r = await api.request<{ presentation: Presentation; errors: ImportIssue[]; warnings: ImportIssue[]; encoding?: string }>('/api/v1/convert/questions?' + qs, {
        method: 'POST',
        raw: await importFile.arrayBuffer(),
        contentType: importFile.type || 'application/octet-stream',
      });
      draft = r.presentation;
      importErrors = r.errors ?? [];
      importWarnings = r.warnings ?? [];
      importEncoding = r.encoding && r.encoding !== 'UTF-8' ? r.encoding : '';
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }

  async function onConvertFile(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0] ?? null;
    pptx = null;
    if (f && isTextFile(f.name)) outline = await f.text();
    else pptx = f;
  }

  async function onTranscriptFile(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    transcript = await f.text();
    if (!trTitle) trTitle = titleFromFileName(f.name);
  }

  async function convert() {
    busy = true;
    error = '';
    draft = null;
    pictures = null;
    try {
      const qs = new URLSearchParams({ language: convLang, include_content: includeContent ? '1' : '0', qa: addQA ? '1' : '0', rating: addRating ? '1' : '0' });
      const body: BodyInit = pptx ? await pptx.arrayBuffer() : outline;
      const r = await api.request<{ presentation: Presentation; images?: { found: number; stored: number; skipped: number } }>('/api/v1/convert/slides?' + qs, { method: 'POST', raw: body, contentType: pptx ? 'application/vnd.openxmlformats-officedocument.presentationml.presentation' : 'text/plain' });
      draft = r.presentation;
      pictures = r.images && r.images.found > 0 ? r.images : null;
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }

  async function summarize() {
    busy = true;
    error = '';
    draft = null;
    try {
      const r = await api.post<{ presentation: Presentation; themes: { term: string; count: number }[] }>('/api/v1/convert/transcript', { title: trTitle, text: transcript, language: convLang });
      draft = r.presentation;
      draftThemes = r.themes ?? [];
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }

  async function remove(p: PresentationSummary) {
    if (!confirm(t('dash.confirmDelete', { title: p.title }))) return;
    try {
      await api.del('/api/v1/presentations/' + p.id);
      list = (list ?? []).filter((x) => x.id !== p.id);
      toast(t('common.saved'));
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function duplicate(p: PresentationSummary) {
    try {
      await api.post('/api/v1/presentations/' + p.id + '/duplicate');
      load();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  function resetModals() {
    draft = null;
    error = '';
    pictures = null;
    resetImport();
  }
</script>

{#snippet draftPreview()}
  {#if draft}
    <div class="draft">
      {#if draftThemes.length}
        <p class="label">{t('dash.themesFound')}</p>
        <div class="row">{#each draftThemes as th (th.term)}<span class="pill">{th.term} · {th.count}</span>{/each}</div>
      {/if}
      {#if pictures}<p class="small">{t('dash.pictures', { stored: pictures.stored, skipped: pictures.skipped })}</p>{/if}
      <p class="label">{draft.title}</p>
      <ol class="draft-list">
        {#each draft.slides as s (s.id)}
          <li><span class="pill">{t('type.' + s.type)}</span> {s.title}{#if s.options?.length}<small class="muted"> — {s.options.map((o) => o.label).join(' · ')}</small>{/if}</li>
        {/each}
      </ol>
    </div>
  {/if}
{/snippet}

<Shell>
  <div class="head">
    <h1>{t('dash.title')}</h1>
    <div class="spacer"></div>
    {#if can('presentation.read.any')}
      <div class="seg" role="group" aria-label={t('dash.title')}>
        <button class="btn sm" class:on={scope === 'mine'} aria-pressed={scope === 'mine'} onclick={() => (scope = 'mine')}>{t('dash.scopeMine')}</button>
        <button class="btn sm" class:on={scope === 'all'} aria-pressed={scope === 'all'} onclick={() => (scope = 'all')}>{t('dash.scopeAll')}</button>
      </div>
    {/if}
  </div>

  {#if can('presentation.create')}
    <section class="create" aria-label={t('dash.new')}>
      <button class="tile primary-tile" disabled={busy} onclick={() => create({})}>
        <span class="ti"><Icon name="plus" size={28} /></span><strong>{t('dash.blank')}</strong><small>{t('dash.blankHint')}</small>
      </button>
      <button class="tile" onclick={openTemplates}><span class="ti"><Icon name="sparkles" size={24} /></span><strong>{t('dash.fromTemplate')}</strong></button>
      <button class="tile" onclick={() => { resetModals(); showConvert = true; }}><span class="ti"><Icon name="wand" size={24} /></span><strong>{t('dash.convert')}</strong></button>
      <button class="tile" onclick={() => { resetModals(); showTranscript = true; }}><span class="ti"><Icon name="chat" size={24} /></span><strong>{t('dash.transcript')}</strong></button>
      <button class="tile" onclick={() => { resetModals(); showImport = true; }}><span class="ti"><Icon name="upload" size={24} /></span><strong>{t('dash.import')}</strong></button>
    </section>
  {/if}

  <div class="toolbar">
    <label class="search"><Icon name="search" size={18} /><span class="sr-only">{t('dash.search')}</span><input type="search" bind:value={query} placeholder={t('dash.search')} /></label>
  </div>

  {#if list === null}
    <div class="center pad"><span class="spinner"></span></div>
  {:else if filtered.length === 0}
    <div class="empty card">
      <img src="/logo-mark.svg" alt="" width="64" height="64" />
      <h2>{t('dash.empty')}</h2>
      <p class="muted">{t('dash.emptyHint')}</p>
      {#if can('presentation.create')}<button class="btn primary big" onclick={() => create({})}><Icon name="plus" />{t('dash.new')}</button>{/if}
    </div>
  {:else}
    <ul class="grid">
      {#each filtered as p (p.id)}
        {@const sw = swatch(p.theme)}
        <li class="pcard card">
          <a class="thumb" href="/edit/{p.id}" data-theme={p.theme} aria-label="{t('dash.edit')}: {p.title}" style:background={sw ? `linear-gradient(135deg, ${sw.gradient.join(',')})` : undefined}>
            <span class="tt" style:color={sw?.text}>{p.title}</span>
            <span class="bars" aria-hidden="true">{#each (sw?.chart ?? []).slice(0, 4) as c, i (i)}<i style:background={c} style:height="{30 + ((i * 23) % 60)}%"></i>{/each}</span>
            {#if p.live}<span class="pill live live-badge">{t('dash.live')}</span>{/if}
          </a>
          <div class="info">
            <div class="ihead">
              <h2><a href="/edit/{p.id}">{p.title}</a></h2>
              {#if can('presentation.create')}<button class="btn sm ghost icon" aria-label="{t('dash.duplicate')}: {p.title}" title={t('dash.duplicate')} onclick={() => duplicate(p)}><Icon name="copy" size={16} /></button>{/if}
              {#if p.owner_id === app.me?.user.id || can('presentation.write.any')}<button class="btn sm ghost icon" aria-label="{t('dash.delete')}: {p.title}" title={t('dash.delete')} onclick={() => remove(p)}><Icon name="trash" size={16} /></button>{/if}
            </div>
            <p class="muted small">{t('dash.slides', { count: p.slides })} · {t('dash.code', { code: formatCode(p.code) })} · {t('dash.updated', { when: relativeTime(p.updated_at, Date.now(), lang()) })}</p>
            {#if p.live}<p class="small"><strong>{t('dash.online', { count: p.online })}</strong></p>{/if}
          </div>
          <div class="actions">
            <a class="btn sm primary" href="/present/{p.id}"><Icon name="play" size={16} />{t('dash.present')}</a>
            <a class="btn sm" href="/edit/{p.id}"><Icon name="edit" size={16} />{t('dash.edit')}</a>
            <a class="btn sm" href="/results/{p.id}"><Icon name="bars" size={16} />{t('dash.results')}</a>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</Shell>

<Modal bind:open={showTemplates} title={t('dash.fromTemplate')} wide>
  <label class="search tsearch"><Icon name="search" size={18} /><span class="sr-only">{t('dash.searchTemplates')}</span><input type="search" bind:value={tplQuery} placeholder={t('dash.searchTemplates')} /></label>
  <ul class="templates" aria-live="polite">
    {#each shownTemplates as tp (tp.id)}
      {@const st = tp.presentation.settings}
      <li>
        <button class="tpl" onclick={() => create({ template: tp.id })} disabled={busy}>
          <span class="tthumb stage" data-theme={st.theme} data-font={st.font} data-decoration={decorationOf(st.theme)}><span>{tp.presentation.title}</span></span>
          <strong>{tp.presentation.title}</strong>
          <small class="muted">{t('dash.slides', { count: tp.presentation.slides.length })} · {languageNames[st.language as 'en'] ?? ''} · <span class="cap">{st.theme}</span> · {fontById(st.font).name}</small>
          <span class="types">{[...new Set(tp.presentation.slides.map((s) => t('type.' + s.type)))].slice(0, 3).join(' · ')}</span>
        </button>
      </li>
    {:else}
      {#if templates.length}<li class="muted">{t('dash.noTemplates')}</li>{/if}
    {/each}
  </ul>
</Modal>

<Modal bind:open={showImport} title={t('dash.import')} wide>
  <p class="muted">{t('dash.importHint')}</p>
  <div class="two">
    <div>
      <fieldset class="formats">
        <legend>{t('dash.importFormat')}</legend>
        {#each importFormats as f (f)}
          <label class="check"><input type="radio" name="import-format" value={f} bind:group={importFormat} onchange={resetImport} />{t(fmtLabel[f])}</label>
        {/each}
      </fieldset>
      <p class="muted small" id="import-format-hint">{t(fmtHint[importFormat])}</p>
      {#key importFormat}
        <label class="field"><span>{t('dash.file')}</span><input type="file" accept={acceptFor(importFormat)} aria-describedby="import-format-hint" onchange={onImportFile} /></label>
      {/key}
      {#if importFormat === 'document'}
        <label class="field"><span>{t('dash.paste')}</span><textarea bind:value={importText} rows="8" spellcheck="false" class="mono"></textarea></label>
      {:else}
        <label class="field"><span>{t('dash.titleLabel')}</span><input bind:value={importTitle} maxlength="120" /></label>
        <label class="field"><span>{t('dash.language')}</span>
          <select bind:value={convLang}>{#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}</select>
        </label>
        <button class="btn" disabled={!importFile || busy} onclick={previewImport}><Icon name="eye" />{t('dash.preview')}</button>
      {/if}
    </div>
    <div aria-live="polite">
      {#if draft && importFormat !== 'document'}
        <div class="issues">
          <p><strong>{t('dash.importReady', { count: draft.slides.length })}</strong>{#if importEncoding} · <span class="muted">{t('dash.importEncoding', { encoding: importEncoding })}</span>{/if}</p>
          {#if importErrors.length}
            <details open>
              <summary class="error-text">{t('dash.importErrors', { count: importErrors.length })}</summary>
              <ul>{#each importErrors as i, n (n)}<li>{#if where(i)}<strong>{where(i)}:</strong> {/if}{i.message}</li>{/each}</ul>
            </details>
          {/if}
          {#if importWarnings.length}
            <details>
              <summary>{t('dash.importWarnings', { count: importWarnings.length })}</summary>
              <ul>{#each importWarnings as i, n (n)}<li>{#if where(i)}<strong>{where(i)}:</strong> {/if}{i.message}</li>{/each}</ul>
            </details>
          {/if}
        </div>
        {@render draftPreview()}
      {/if}
    </div>
  </div>
  {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  {#snippet footer()}
    <button class="btn" onclick={() => (showImport = false)}>{t('common.cancel')}</button>
    {#if importFormat === 'document'}
      <button class="btn primary" disabled={!importText.trim() || busy} onclick={() => importDoc(importText, documentType(importText, importName))}>{t('dash.create')}</button>
    {:else}
      <button class="btn primary" disabled={!draft || busy} onclick={() => draft && importDoc(JSON.stringify(draft), 'application/json')}>{t('dash.saveDraft')}</button>
    {/if}
  {/snippet}
</Modal>

<Modal bind:open={showConvert} title={t('dash.convert')} wide>
  <p class="muted">{t('dash.convertHint')}</p>
  <div class="two">
    <div>
      <label class="field"><span>{t('dash.outlineFile')}</span><input type="file" accept=".pptx,.md,.markdown,.txt,application/vnd.openxmlformats-officedocument.presentationml.presentation,text/markdown,text/plain" onchange={onConvertFile} /></label>
      <label class="field"><span>{t('dash.paste')}</span><textarea bind:value={outline} rows="8" disabled={!!pptx} placeholder={'# Our goals\n- Growth\n- Quality\n- Wellbeing\n\n# What should we improve?'}></textarea></label>
      <label class="field"><span>{t('dash.language')}</span>
        <select bind:value={convLang}>{#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}</select>
      </label>
      <label class="check"><input type="checkbox" bind:checked={includeContent} />{t('dash.includeContent')}</label>
      <label class="check"><input type="checkbox" bind:checked={addQA} />{t('dash.addQA')}</label>
      <label class="check"><input type="checkbox" bind:checked={addRating} />{t('dash.addRating')}</label>
      <button class="btn primary" disabled={busy || (!pptx && !outline.trim())} onclick={convert}><Icon name="wand" />{t('dash.generate')}</button>
    </div>
    <div>{@render draftPreview()}</div>
  </div>
  {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  {#snippet footer()}
    <button class="btn" onclick={() => (showConvert = false)}>{t('common.cancel')}</button>
    <button class="btn primary" disabled={!draft || busy} onclick={() => draft && importDoc(JSON.stringify(draft), 'application/json')}>{t('dash.saveDraft')}</button>
  {/snippet}
</Modal>

<Modal bind:open={showTranscript} title={t('dash.transcript')} wide>
  <p class="muted">{t('dash.transcriptHint')}</p>
  <div class="two">
    <div>
      <label class="field"><span>{t('dash.titleLabel')}</span><input bind:value={trTitle} /></label>
      <label class="field"><span>{t('dash.transcriptFile')}</span><input type="file" accept=".txt,.md,.markdown,.vtt,.srt,text/plain,text/markdown,text/vtt" onchange={onTranscriptFile} /></label>
      <label class="field"><span>{t('dash.paste')}</span><textarea bind:value={transcript} rows="10" placeholder={'Anna: We need clearer onboarding.\nBo: Onboarding docs are outdated…'}></textarea></label>
      <label class="field"><span>{t('dash.language')}</span>
        <select bind:value={convLang}>{#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}</select>
      </label>
      <button class="btn primary" disabled={busy || !transcript.trim()} onclick={summarize}><Icon name="wand" />{t('dash.generate')}</button>
    </div>
    <div>{@render draftPreview()}</div>
  </div>
  {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  {#snippet footer()}
    <button class="btn" onclick={() => (showTranscript = false)}>{t('common.cancel')}</button>
    <button class="btn primary" disabled={!draft || busy} onclick={() => draft && importDoc(JSON.stringify(draft), 'application/json')}>{t('dash.saveDraft')}</button>
  {/snippet}
</Modal>

<style>
  .head { display: flex; align-items: center; gap: 1rem; margin-bottom: 1rem; }
  .head h1 { margin: 0; }
  .seg { display: flex; gap: 0.3rem; }
  .create { display: grid; grid-template-columns: 1.6fr repeat(4, 1fr); gap: 0.8rem; margin-bottom: 1.6rem; }
  .tile { display: grid; justify-items: start; align-content: start; gap: 0.3rem; text-align: start; padding: 1rem 1.1rem; min-height: 112px; border-radius: var(--radius); border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; cursor: pointer; box-shadow: var(--shadow); transition: transform 0.15s var(--ease), border-color 0.2s; }
  .tile:hover { transform: translateY(-2px); border-color: var(--primary); }
  .tile small { color: var(--muted); }
  .ti { width: 44px; height: 44px; display: grid; place-items: center; border-radius: 12px; background: var(--primary-soft); color: var(--primary); }
  .primary-tile { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .primary-tile .ti { background: color-mix(in srgb, var(--on-primary) 20%, transparent); color: var(--on-primary); }
  .primary-tile small { color: color-mix(in srgb, var(--on-primary) 85%, transparent); }
  .toolbar { display: flex; margin-bottom: 1rem; }
  .search { display: flex; align-items: center; gap: 0.5rem; padding: 0 0.8rem; border: 1.5px solid var(--border); border-radius: 999px; background: var(--surface); width: min(360px, 100%); color: var(--muted); }
  .search:focus-within { border-color: var(--primary); }
  .search input { border: 0; background: none; min-height: 42px; padding: 0; box-shadow: none; }
  .grid { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(290px, 1fr)); gap: 1rem; }
  .pcard { padding: 0; overflow: hidden; display: grid; grid-template-rows: auto 1fr auto; }
  .thumb { position: relative; display: flex; align-items: flex-end; justify-content: space-between; gap: 1rem; aspect-ratio: 16 / 7; padding: 1rem; text-decoration: none; background: var(--bg-gradient); }
  .tt { font-weight: 800; font-size: 1.05rem; max-width: 70%; overflow: hidden; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; }
  .bars { display: flex; align-items: flex-end; gap: 4px; height: 50%; }
  .bars i { width: 12px; border-radius: 3px 3px 0 0; }
  .live-badge { position: absolute; top: 0.7rem; left: 0.7rem; }
  .info { padding: 0.9rem 1rem 0.2rem; }
  .ihead { display: flex; align-items: flex-start; gap: 0.2rem; }
  .info h2 { font-size: 1.05rem; margin: 0 0 0.2rem; flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .info h2 a { color: var(--text); text-decoration: none; }
  .small { font-size: 0.85rem; margin: 0; }
  .actions { display: flex; gap: 0.35rem; padding: 0.7rem 1rem 0.9rem; align-items: center; flex-wrap: wrap; }
  .empty { display: grid; justify-items: center; text-align: center; padding: 3rem 1rem; gap: 0.4rem; }
  .pad { padding: 3rem; }
  .templates { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 0.8rem; }
  .tpl { width: 100%; display: grid; gap: 0.3rem; text-align: start; padding: 0.6rem; border-radius: var(--radius); border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; cursor: pointer; }
  .tpl:hover { border-color: var(--primary); }
  .tthumb { aspect-ratio: 16 / 9; border-radius: var(--radius-sm); display: grid; place-items: center; padding: 0.6rem; text-align: center; font-weight: 800; font-size: 1rem; line-height: 1.2; }
  .tsearch { margin-bottom: 1rem; }
  .cap { text-transform: capitalize; }
  .types { font-size: 0.78rem; color: var(--muted); }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 1.2rem; }
  .draft { background: var(--surface-2); border-radius: var(--radius); padding: 1rem; max-height: 60vh; overflow: auto; }
  .draft-list { padding-left: 1.2rem; display: grid; gap: 0.5rem; }
  .mono { font-family: var(--font-mono); font-size: 0.85rem; }
  .formats { border: 0; padding: 0; margin: 0 0 0.4rem; }
  .formats legend { font-weight: 600; padding: 0; margin-bottom: 0.2rem; }
  .issues { margin-bottom: 0.8rem; }
  .issues ul { margin: 0.4rem 0; padding-left: 1.2rem; display: grid; gap: 0.25rem; font-size: 0.9rem; max-height: 30vh; overflow: auto; }
  .issues summary { cursor: pointer; min-height: 44px; display: flex; align-items: center; }
  @media (max-width: 860px) {
    .create { grid-template-columns: 1fr 1fr; }
    .create .primary-tile { grid-column: 1 / -1; }
    .two { grid-template-columns: 1fr; }
  }
</style>
