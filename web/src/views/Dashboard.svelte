<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import type { Folder, Presentation, PresentationSummary, Template } from '../lib/types';
  import { app, can, errorText, navigate, toast } from '../state/app.svelte';
  import { t, lang } from '../state/i18n.svelte';
  import { formatDateTime, relativeTime } from '../lib/format';
  import { upcoming } from '../lib/schedule';
  import { formatCode } from '../lib/code';
  import { languageNames, supported } from '../lib/i18n';
  import { loadThemes, themes } from '../state/themes.svelte';
  import { cleanFolderName, filterPresentations, folderColorVar, folderColors, organizeLimits, parseTags, runsLabel, sharedLabel, sharedWith, tagCounts } from '../lib/organize';
  import { acceptFor, documentType, importFormats, isTextFile, issueWhere, titleFromFileName, type ImportFormat, type ImportIssue } from '../lib/importfmt';
  import { GOOGLE_TARGET_KEY, isGoogleSlidesLink } from '../lib/integrations';
  import Shell from '../components/Shell.svelte';
  import Modal from '../components/Modal.svelte';
  import Icon from '../components/Icon.svelte';
  import ShareDialog from '../components/ShareDialog.svelte';
  import RehearseDialog from '../components/RehearseDialog.svelte';
  import ScheduleDialog from '../components/ScheduleDialog.svelte';
  import TemplatePicker from '../components/TemplatePicker.svelte';
  import QuizGenerator from '../components/QuizGenerator.svelte';
  import { personLabel, shareAllows } from '../lib/sharing';
  import { aiQuestions, aiStatus, metaKey, type AIMeta } from '../lib/ai';
  import Tour from '../components/Tour.svelte';
  import { tourDue, tourSession, TOUR_LATER_KEY } from '../lib/tour';

  let list = $state<PresentationSummary[] | null>(null);
  // The welcome tour starts once the list is there (its steps point at
  // the presentations' buttons), for people who have not finished it.
  let touring = $state(false);
  let tourChecked = false;
  $effect(() => {
    if (tourChecked || list === null) return;
    tourChecked = true;
    touring = tourDue({ signedIn: !!app.me, mfaPending: !!app.me?.mfa_pending, tourDone: app.me?.user.tour_done ?? 0, later: tourSession.get(TOUR_LATER_KEY) === '1' });
  });
  let query = $state('');
  let scope = $state<'mine' | 'all' | 'shared'>('mine');
  let shareTarget = $state<PresentationSummary | null>(null);
  let shareOpen = $state(false);
  let templates = $state<Template[]>([]);
  let showTemplates = $state(false);
  let showImport = $state(false);
  let showConvert = $state(false);
  let showTranscript = $state(false);
  let showQuizgen = $state(false);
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
  let importFormat = $state<ImportFormat | 'google'>('document');
  // Google Slides: signed in with Google when the server is set up for it
  // (integrations.google), otherwise "Present in Plenum" from a public link.
  let googleLink = $state('');
  const googleSignIn = $derived(!!app.info?.integrations?.google_import);
  const googleOK = $derived(isGoogleSlidesLink(googleLink));

  async function importFromGoogle() {
    if (!googleOK || busy) return;
    if (!googleSignIn) {
      navigate('/present-from?url=' + encodeURIComponent(googleLink.trim()));
      return;
    }
    busy = true;
    error = '';
    try {
      const r = await api.post<{ auth_url: string }>('/api/v1/integrations/google/start', { url: googleLink.trim(), language: convLang });
      try {
        sessionStorage.setItem(GOOGLE_TARGET_KEY, 'edit');
      } catch {
        /* private mode: the import opens the editor anyway */
      }
      location.assign(r.auth_url);
    } catch (e) {
      error = errorText(e, t('common.error'));
      busy = false;
    }
  }
  let importName = $state('');
  let importFile = $state<File | null>(null);
  let importTitle = $state('');
  let importErrors = $state<ImportIssue[]>([]);
  let importWarnings = $state<ImportIssue[]>([]);
  let importEncoding = $state('');
  let pictures = $state<{ found: number; stored: number; skipped: number } | null>(null);
  let aiEnabled = $state(false);
  let aiMeta = $state<AIMeta | null>(null);
  aiStatus(api).then((s) => (aiEnabled = s.enabled));

  const fmtLabel: Record<ImportFormat, string> = { document: 'dash.fmtDocument', csv: 'dash.fmtCsv', kahoot: 'dash.fmtKahoot', mentimeter: 'dash.fmtMentimeter' };
  const fmtHint: Record<ImportFormat, string> = { document: 'dash.fmtDocumentHint', csv: 'dash.fmtCsvHint', kahoot: 'dash.fmtKahootHint', mentimeter: 'dash.fmtMentimeterHint' };

  // Folders (personal, flat) and tags.
  let folders = $state<Folder[]>([]);
  let folderFilter = $state('');
  let tagFilter = $state('');
  let showFolder = $state(false);
  let folderEdit = $state<Folder | null>(null);
  let folderName = $state('');
  let folderColor = $state('');
  let folderError = $state('');
  let organizing = $state<PresentationSummary | null>(null);
  let showOrganize = $state(false);
  let orgFolder = $state('');
  let orgTags = $state('');
  let orgError = $state('');

  loadThemes();
  async function load() {
    try {
      list = await api.get<PresentationSummary[]>('/api/v1/presentations' + (scope === 'mine' ? '' : '?scope=' + scope));
    } catch (e) {
      error = errorText(e, t('common.error'));
      list = [];
    }
  }
  async function loadFolders() {
    folders = await api.get<Folder[]>('/api/v1/folders').catch(() => []);
    if (folderFilter && folderFilter !== 'none' && !folders.some((f) => f.id === folderFilter)) folderFilter = '';
  }
  $effect(() => {
    scope;
    load();
  });
  loadFolders();

  const filtered = $derived(filterPresentations(list ?? [], { folder: folderFilter, tag: tagFilter, query }));
  const tagList = $derived(tagCounts(list ?? []));
  const unfiled = $derived((list ?? []).filter((p) => !p.folder_id).length);
  const folderName_ = (id?: string) => folders.find((f) => f.id === id)?.name ?? '';
  const folderColor_ = (id?: string) => folderColorVar(folders.find((f) => f.id === id)?.color);

  function openFolderDialog(f: Folder | null) {
    folderEdit = f;
    folderName = f?.name ?? '';
    folderColor = f?.color ?? '';
    folderError = '';
    showFolder = true;
  }
  async function saveFolder() {
    const name = cleanFolderName(folderName);
    if (!name) {
      folderError = t('folders.nameInvalid', { max: organizeLimits.folderName });
      return;
    }
    try {
      if (folderEdit) await api.put('/api/v1/folders/' + folderEdit.id, { name, color: folderColor });
      else {
        const f = await api.post<Folder>('/api/v1/folders', { name, color: folderColor });
        folderFilter = f.id;
      }
      showFolder = false;
      toast(t('common.saved'));
      loadFolders();
    } catch (e) {
      folderError = errorText(e, t('common.error'));
    }
  }
  async function deleteFolder(f: Folder) {
    if (!(await ask(t('folders.confirmDelete', { name: f.name }), { danger: true }))) return;
    try {
      await api.del('/api/v1/folders/' + f.id);
      if (folderFilter === f.id) folderFilter = '';
      for (const p of list ?? []) if (p.folder_id === f.id) p.folder_id = undefined;
      toast(t('common.saved'));
      loadFolders();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }
  function openOrganize(p: PresentationSummary) {
    organizing = p;
    orgFolder = p.folder_id ?? '';
    orgTags = (p.tags ?? []).join(', ');
    orgError = '';
    showOrganize = true;
  }
  async function saveOrganize() {
    const p = organizing;
    if (!p) return;
    const parsed = parseTags(orgTags);
    if ('error' in parsed) {
      orgError = t('tags.error.' + parsed.error, { tag: parsed.tag ?? '', max: parsed.error === 'count' ? organizeLimits.tags : organizeLimits.tagLength });
      return;
    }
    try {
      if (orgFolder !== (p.folder_id ?? '')) {
        await api.put('/api/v1/presentations/' + p.id + '/folder', { folder_id: orgFolder });
        p.folder_id = orgFolder || undefined;
      }
      if (canTag(p) && parsed.tags.join(',') !== (p.tags ?? []).join(',')) {
        const r = await api.put<{ tags: string[] }>('/api/v1/presentations/' + p.id + '/tags', { tags: parsed.tags });
        p.tags = r.tags;
      }
      showOrganize = false;
      toast(t('common.saved'));
      loadFolders();
    } catch (e) {
      orgError = errorText(e, t('common.error'));
    }
  }
  const canTag = (p: PresentationSummary) => p.owner_id === app.me?.user.id || can('presentation.write.any');
  const swatch = (name: string) => themes.list.find((x) => x.name === name);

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
      const p = await api.request<Presentation & { warnings?: unknown[] }>('/api/v1/presentations/import', { method: 'POST', raw, contentType: type });
      // Links to presentations that are not here are kept, marked as broken.
      if (p.warnings?.length) toast(t('links.importWarning', { count: p.warnings.length }), 'error');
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

  async function convert(withAI = false) {
    busy = true;
    error = '';
    draft = null;
    pictures = null;
    aiMeta = null;
    try {
      const qs = new URLSearchParams({ language: convLang, include_content: includeContent ? '1' : '0', qa: addQA ? '1' : '0', rating: addRating ? '1' : '0' });
      const body: BodyInit = pptx ? await pptx.arrayBuffer() : outline;
      const ct = pptx ? 'application/vnd.openxmlformats-officedocument.presentationml.presentation' : 'text/plain';
      const r: { presentation: Presentation; images?: { found: number; stored: number; skipped: number }; ai?: AIMeta } = withAI
        ? await aiQuestions(api, qs, body, ct)
        : await api.request('/api/v1/convert/slides?' + qs, { method: 'POST', raw: body, contentType: ct });
      aiMeta = r.ai ?? null;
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

  // "New session": present the deck again from empty results; earlier
  // sessions keep theirs (Sessions, Results).
  async function rerun(p: PresentationSummary) {
    if (!(await ask(t('runs.rerunConfirm', { title: p.title }), { confirm: t('runs.rerun') }))) return;
    try {
      await api.post('/api/v1/presentations/' + p.id + '/sessions', {});
      toast(t('runs.rerunDone'));
      navigate('/present/' + p.id);
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function remove(p: PresentationSummary) {
    if (!(await ask(t('dash.confirmDelete', { title: p.title }), { danger: true }))) return;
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

  // What the caller may do with a list item (the server decides for real).
  const mayDo = (p: PresentationSummary, action: 'write' | 'present' | 'delete' | 'share' | 'moderate' | 'cohost') =>
    p.access ? shareAllows(p.access, action) : p.owner_id === app.me?.user.id || can(action === 'present' ? 'presentation.present.any' : 'presentation.write.any');

  function openShare(p: PresentationSummary) {
    shareTarget = p;
    shareOpen = true;
  }

  async function leave(p: PresentationSummary) {
    if (!(await ask(t('dash.confirmLeave', { title: p.title }), { danger: true, confirm: t('dash.leave') }))) return;
    try {
      await api.del('/api/v1/presentations/' + p.id + '/access/' + app.me?.user.id);
      list = (list ?? []).filter((x) => x.id !== p.id);
      toast(t('common.saved'));
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  function resetModals() {
    draft = null;
    error = '';
    pictures = null;
    aiMeta = null;
    resetImport();
  }

  // "Rehearse with simulated audience" (a private, unsaved run).
  let rehearseOpen = $state(false);
  let rehearseId = $state('');
  // Timed and recurring starts: the dialog and the "Upcoming" list.
  let scheduleOpen = $state(false);
  let scheduleFor = $state<PresentationSummary | null>(null);
  const soon = $derived(upcoming(list ?? []));
  $effect(() => {
    // Refresh the next starts after the dialog closes.
    if (!scheduleOpen && scheduleFor) untrack(load);
  });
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
    <div class="seg" role="group" aria-label={t('dash.title')} data-tour="scope">
      <button class="btn sm" class:on={scope === 'mine'} aria-pressed={scope === 'mine'} onclick={() => (scope = 'mine')}>{t('dash.scopeMine')}</button>
      <button class="btn sm" class:on={scope === 'shared'} aria-pressed={scope === 'shared'} onclick={() => (scope = 'shared')}>{t('dash.scopeShared')}</button>
      {#if can('presentation.read.any')}
        <button class="btn sm" class:on={scope === 'all'} aria-pressed={scope === 'all'} onclick={() => (scope = 'all')}>{t('dash.scopeAll')}</button>
      {/if}
    </div>
  </div>

  {#if can('presentation.create')}
    <section class="create" aria-label={t('dash.new')}>
      <button class="tile primary-tile" disabled={busy} onclick={() => create({})} data-tour="new">
        <span class="ti"><Icon name="plus" size={28} /></span><strong>{t('dash.blank')}</strong><small>{t('dash.blankHint')}</small>
      </button>
      <button class="tile" onclick={openTemplates} data-tour="templates"><span class="ti"><Icon name="sparkles" size={24} /></span><strong>{t('dash.fromTemplate')}</strong></button>
      <button class="tile" onclick={() => { resetModals(); showConvert = true; }}><span class="ti"><Icon name="wand" size={24} /></span><strong>{t('dash.convert')}</strong></button>
      <button class="tile" onclick={() => { resetModals(); showTranscript = true; }}><span class="ti"><Icon name="chat" size={24} /></span><strong>{t('dash.transcript')}</strong></button>
      <button class="tile" onclick={() => { resetModals(); showImport = true; }}><span class="ti"><Icon name="upload" size={24} /></span><strong>{t('dash.import')}</strong></button>
      <a class="tile" href="/catalogue"><span class="ti"><Icon name="folder" size={24} /></span><strong>{t('catalogue.title')}</strong><small>{t('catalogue.tileHint')}</small></a>
      <!-- Last, so the earlier tiles keep their places (the a11y and screenshot runs pick them by position). -->
      <button class="tile" onclick={() => { resetModals(); showQuizgen = true; }} data-quizgen-open><span class="ti"><Icon name="trophy" size={24} /></span><strong>{t('quizgen.tile')}</strong><small>{t('quizgen.tileHint')}</small></button>
    </section>
  {/if}

  {#if soon.length}
    <section class="upcoming card" aria-labelledby="up-h">
      <h2 id="up-h"><Icon name="timer" size={18} /> {t('schedule.upcoming')}</h2>
      <ul>
        {#each soon as p (p.id)}
          <li>
            <span class="when">{p.next?.status === 'open' ? t('schedule.openNow') : relativeTime(p.next?.starts_at ?? 0, Date.now(), lang())}</span>
            <a href="/edit/{p.id}">{p.title}</a>
            <span class="muted small">{formatDateTime(p.next?.starts_at ?? 0, lang())}</span>
            {#if mayDo(p, 'present')}<button class="btn sm ghost" onclick={() => { scheduleFor = p; scheduleOpen = true; }}>{t('schedule.manage')}<span class="sr-only">: {p.title}</span></button>{/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <div class="toolbar">
    <label class="search"><Icon name="search" size={18} /><span class="sr-only">{t('dash.search')}</span><input type="search" bind:value={query} placeholder={t('dash.search')} /></label>
  </div>

  <nav class="folders" aria-label={t('folders.title')} data-tour="folders">
    <ul class="frow">
      <li><button class="btn sm" class:on={folderFilter === ''} aria-pressed={folderFilter === ''} onclick={() => (folderFilter = '')}><Icon name="grid" size={16} />{t('folders.all')} <span class="cnt">{list?.length ?? 0}</span></button></li>
      <li><button class="btn sm" class:on={folderFilter === 'none'} aria-pressed={folderFilter === 'none'} onclick={() => (folderFilter = 'none')}>{t('folders.unfiled')} <span class="cnt">{unfiled}</span></button></li>
      {#each folders as f (f.id)}
        <li class="fitem">
          <button class="btn sm" class:on={folderFilter === f.id} aria-pressed={folderFilter === f.id} onclick={() => (folderFilter = f.id)}><span class="fico" style:color={folderColorVar(f.color)}><Icon name="folder" size={16} /></span>{f.name} <span class="cnt">{f.count}</span></button>
          {#if folderFilter === f.id}
            <button class="btn sm ghost icon" aria-label={t('folders.edit', { name: f.name })} title={t('folders.editShort')} onclick={() => openFolderDialog(f)}><Icon name="edit" size={16} /></button>
            <button class="btn sm ghost icon" aria-label={t('folders.delete', { name: f.name })} title={t('folders.deleteShort')} onclick={() => deleteFolder(f)}><Icon name="trash" size={16} /></button>
          {/if}
        </li>
      {/each}
      {#if folders.length < organizeLimits.folders}
        <li><button class="btn sm ghost" onclick={() => openFolderDialog(null)}><Icon name="plus" size={16} />{t('folders.new')}</button></li>
      {/if}
    </ul>
    {#if tagList.length}
      <ul class="frow tags" aria-label={t('tags.filter')}>
        {#each tagList as tg (tg.tag)}
          <li><button class="btn sm tagbtn" class:on={tagFilter === tg.tag} aria-pressed={tagFilter === tg.tag} onclick={() => (tagFilter = tagFilter === tg.tag ? '' : tg.tag)}><Icon name="tag" size={14} />{tg.tag} <span class="cnt">{tg.count}</span></button></li>
        {/each}
      </ul>
    {/if}
  </nav>
  <p class="sr-only" aria-live="polite">{list ? t('folders.showing', { count: filtered.length }) : ''}</p>

  {#if list === null}
    <div class="center pad"><span class="spinner"></span></div>
  {:else if filtered.length === 0}
    <div class="empty card">
      <img src="/logo-mark.svg" alt="" width="64" height="64" />
      <h2>{scope === 'shared' ? t('dash.emptyShared') : t('dash.empty')}</h2>
      <p class="muted">{scope === 'shared' ? t('dash.emptySharedHint') : t('dash.emptyHint')}</p>
      {#if can('presentation.create') && scope !== 'shared'}<button class="btn primary big" onclick={() => create({})}><Icon name="plus" />{t('dash.new')}</button>{/if}
    </div>
  {:else}
    <ul class="grid">
      {#each filtered as p (p.id)}
        {@const sw = swatch(p.theme)}
        {@const shared = sharedWith(p)}
        <li class="pcard card">
          <a class="thumb" href="/edit/{p.id}" data-theme={p.theme} aria-label="{t('dash.edit')}: {p.title}{p.live ? ' ' + t('dash.live') : ''}" style:background={sw ? `linear-gradient(135deg, ${sw.gradient.join(',')})` : undefined}>
            <span class="tt" style:color={sw?.text}>{p.title}</span>
            <span class="bars" aria-hidden="true">{#each (sw?.chart ?? []).slice(0, 4) as c, i (i)}<i style:background={c} style:height="{30 + ((i * 23) % 60)}%"></i>{/each}</span>
            {#if p.live}<span class="pill live live-badge">{t('dash.live')}</span>{/if}
          </a>
          <div class="info">
            <div class="ihead">
              <h2><a href="/edit/{p.id}">{p.title}</a></h2>
              <button class="btn sm ghost icon" aria-label="{t('folders.organize')}: {p.title}" title={t('folders.organize')} onclick={() => openOrganize(p)}><Icon name="folder" size={16} /></button>
              {#if can('presentation.create')}<button class="btn sm ghost icon" aria-label="{t('dash.duplicate')}: {p.title}" title={t('dash.duplicate')} onclick={() => duplicate(p)}><Icon name="copy" size={16} /></button>{/if}
              {#if mayDo(p, 'share')}<button class="btn sm ghost icon" aria-label="{t('share.button')}: {p.title}" title={t('share.button')} onclick={() => openShare(p)}><Icon name="share" size={16} /></button>{/if}
              {#if mayDo(p, 'delete')}<button class="btn sm ghost icon" aria-label="{t('dash.delete')}: {p.title}" title={t('dash.delete')} onclick={() => remove(p)}><Icon name="trash" size={16} /></button>{/if}
              {#if p.access}<button class="btn sm ghost icon" aria-label="{t('dash.leave')}: {p.title}" title={t('dash.leave')} onclick={() => leave(p)}><Icon name="logout" size={16} /></button>{/if}
            </div>
            {#if p.access}<p class="muted small sharedline"><Icon name="share" size={14} />{t('dash.sharedBy', { name: personLabel({ name: p.owner_name, email: p.owner_email }) || '—' })} · <span class="pill">{t('share.badge.' + p.access)}</span></p>{/if}
            {#if shared}<p class="small sharedline"><span class="pill sharedpill"><Icon name="share" size={14} />{sharedLabel(shared, t)}</span></p>{/if}
            <p class="muted small">{t('dash.slides', { count: p.slides })} · {t('dash.code', { code: formatCode(p.code) })} · {t('dash.updated', { when: relativeTime(p.updated_at, Date.now(), lang()) })}</p>
            <p class="muted small runsline" title={t('dash.runsTitle')}><Icon name="play" size={14} />{runsLabel(p.runs, t)}</p>
            {#if p.folder_id || p.tags?.length}
              <p class="small orgline">
                {#if p.folder_id}<span class="pill"><span class="fico" style:color={folderColor_(p.folder_id)}><Icon name="folder" size={14} /></span><span class="sr-only">{t('folders.folder')}:</span> {folderName_(p.folder_id)}</span>{/if}
                {#each p.tags ?? [] as tg (tg)}<span class="pill tagpill"><span class="sr-only">{t('tags.tag')}:</span>#{tg}</span>{/each}
              </p>
            {/if}
            {#if p.live}<p class="small"><strong>{t('dash.online', { count: p.online })}</strong></p>{/if}
            {#if p.next}<p class="small nextline"><Icon name="timer" size={14} />{p.next.status === 'open' ? t('schedule.openNow') : t('schedule.nextStart', { when: formatDateTime(p.next.starts_at, lang()) })}</p>{/if}
          </div>
          <div class="actions">
            {#if mayDo(p, 'present')}<a class="btn sm primary" href="/present/{p.id}" data-tour="present"><Icon name="play" size={16} />{t('dash.present')}</a>{/if}
            {#if mayDo(p, 'present') && (p.runs ?? 0) > 0}<button class="btn sm" onclick={() => rerun(p)}><Icon name="reset" size={16} />{t('runs.rerun')}<span class="sr-only">: {p.title}</span></button>{/if}
            {#if mayDo(p, 'present')}<button class="btn sm" onclick={() => { rehearseId = p.id; rehearseOpen = true; }}><Icon name="users" size={16} />{t('rehearsal.short')}<span class="sr-only">: {p.title}</span></button>{/if}
            {#if mayDo(p, 'present')}<button class="btn sm" onclick={() => { scheduleFor = p; scheduleOpen = true; }}><Icon name="timer" size={16} />{t('schedule.button')}<span class="sr-only">: {p.title}</span></button>{/if}
            {#if p.access && mayDo(p, 'moderate') && !mayDo(p, 'present')}<a class="btn sm primary" href="/moderate/{p.id}"><Icon name="question" size={16} />{t('dash.moderate')}</a>{/if}
            {#if p.access && mayDo(p, 'cohost') && !mayDo(p, 'present')}<a class="btn sm {mayDo(p, 'moderate') ? '' : 'primary'}" href="/cohost/{p.id}"><Icon name="users" size={16} />{t('dash.cohost')}<span class="sr-only">: {p.title}</span></a>{/if}
            {#if mayDo(p, 'write')}<a class="btn sm" href="/edit/{p.id}" data-tour="edit"><Icon name="edit" size={16} />{t('dash.edit')}</a>{/if}
            <a class="btn sm" href="/results/{p.id}" data-tour="results"><Icon name="bars" size={16} />{t('dash.results')}</a>
          </div>
        </li>
      {/each}
    </ul>
  {/if}
</Shell>

{#if touring}<Tour onclose={() => (touring = false)} />{/if}
{#if rehearseId}<RehearseDialog bind:open={rehearseOpen} id={rehearseId} />{/if}
{#if scheduleFor}<ScheduleDialog bind:open={scheduleOpen} id={scheduleFor.id} title={scheduleFor.title} />{/if}

<Modal bind:open={showFolder} title={folderEdit ? t('folders.editShort') : t('folders.new')}>
  <form onsubmit={(e) => { e.preventDefault(); saveFolder(); }}>
    <label class="field"><span>{t('folders.name')}</span>
      <input bind:value={folderName} maxlength={organizeLimits.folderName} required aria-invalid={folderError ? 'true' : undefined} aria-describedby={folderError ? 'folder-err' : undefined} />
    </label>
    <fieldset class="colors" aria-describedby="folder-color-hint">
      <legend>{t('folders.color')}</legend>
      <p id="folder-color-hint" class="hint">{t('folders.colorHint')}</p>
      <div class="swatches">
        <label class="swatch"><input type="radio" name="folder-color" value="" bind:group={folderColor} /><span class="fico"><Icon name="folder" size={18} /></span>{t('folders.colorNone')}</label>
        {#each folderColors as c (c)}
          <label class="swatch"><input type="radio" name="folder-color" value={c} bind:group={folderColor} /><span class="fico" style:color={folderColorVar(c)}><Icon name="folder" size={18} /></span>{t('folders.colors.' + c)}</label>
        {/each}
      </div>
    </fieldset>
    {#if folderError}<p id="folder-err" class="error-text" role="alert">{folderError}</p>{/if}
  </form>
  {#snippet footer()}
    <button class="btn" onclick={() => (showFolder = false)}>{t('common.cancel')}</button>
    <button class="btn primary" disabled={!folderName.trim()} onclick={saveFolder}>{t('common.save')}</button>
  {/snippet}
</Modal>

<Modal bind:open={showOrganize} title={t('folders.organizeTitle', { title: organizing?.title ?? '' })}>
  {#if organizing}
    {@const op = organizing}
    <label class="field"><span>{t('folders.folder')}</span>
      <select bind:value={orgFolder}>
        <option value="">{t('folders.unfiled')}</option>
        {#each folders as f (f.id)}<option value={f.id}>{f.name}</option>{/each}
      </select>
    </label>
    {#if canTag(op)}
      <label class="field"><span>{t('tags.label')}</span>
        <input bind:value={orgTags} aria-describedby="tags-hint" aria-invalid={orgError ? 'true' : undefined} />
        <small id="tags-hint" class="hint">{t('tags.hint', { max: organizeLimits.tags })}</small>
      </label>
    {/if}
    {#if orgError}<p class="error-text" role="alert">{orgError}</p>{/if}
  {/if}
  {#snippet footer()}
    <button class="btn" onclick={() => (showOrganize = false)}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={saveOrganize}>{t('common.save')}</button>
  {/snippet}
</Modal>
{#if shareTarget}<ShareDialog bind:open={shareOpen} presentationId={shareTarget.id} title={shareTarget.title} />{/if}

{#if showQuizgen}<QuizGenerator bind:open={showQuizgen} oncreated={(p) => navigate('/edit/' + p.id)} />{/if}

<Modal bind:open={showTemplates} title={t('dash.fromTemplate')} wide>
  <TemplatePicker builtins={templates} {busy} oncreate={(id) => create({ template: id })} />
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
        {#if app.info?.integrations?.google_import || app.info?.integrations?.present_from !== false}
          <label class="check"><input type="radio" name="import-format" value="google" bind:group={importFormat} onchange={resetImport} />{t('dash.fmtGoogle')}</label>
        {/if}
      </fieldset>
      <p class="muted small" id="import-format-hint">{importFormat === 'google' ? t(googleSignIn ? 'dash.fmtGoogleHint' : 'dash.fmtGooglePublicHint') : t(fmtHint[importFormat])}</p>
      {#if importFormat !== 'google'}
        {#key importFormat}
          <label class="field"><span>{t('dash.file')}</span><input type="file" accept={acceptFor(importFormat)} aria-describedby="import-format-hint" onchange={onImportFile} /></label>
        {/key}
      {/if}
      {#if importFormat === 'google'}
        <label class="field"><span>{t('dash.googleLink')}</span>
          <input type="url" id="google-link" bind:value={googleLink} autocomplete="off" spellcheck="false" placeholder="https://docs.google.com/presentation/d/…" aria-describedby="import-format-hint google-note" aria-invalid={googleLink.trim() !== '' && !googleOK} />
        </label>
        <p class="muted small" id="google-note">{t(googleSignIn ? 'dash.googlePrivacy' : 'presentFrom.note')}</p>
        {#if googleSignIn}
          <label class="field"><span>{t('dash.language')}</span>
            <select bind:value={convLang}>{#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}</select>
          </label>
        {/if}
      {:else if importFormat === 'document'}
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
    {#if importFormat === 'google'}
      <button class="btn primary" disabled={!googleOK || busy} onclick={importFromGoogle}><Icon name="globe" />{t(googleSignIn ? 'dash.googleSignIn' : 'dash.googlePublic')}</button>
    {:else if importFormat === 'document'}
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
      <div class="gen-row">
        <button class="btn primary" disabled={busy || (!pptx && !outline.trim())} onclick={() => convert()}><Icon name="wand" />{t('dash.generate')}</button>
        {#if aiEnabled}<button class="btn" disabled={busy || (!pptx && !outline.trim())} onclick={() => convert(true)}><Icon name="sparkles" />{t('ai.suggest')}</button>{/if}
      </div>
      <p class="ai-live" role="status" aria-live="polite">{#if busy && showConvert}<span class="spinner" aria-hidden="true"></span> {t('ai.working')}{:else if aiMeta && draft}{t(metaKey(aiMeta), { residency: aiMeta.residency ?? '' })}{/if}</p>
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
  .gen-row { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .ai-live { min-height: 1.5em; display: flex; gap: 0.4rem; align-items: center; font-size: 0.9rem; }
  .head h1 { margin: 0; }
  .seg { display: flex; gap: 0.3rem; }
  .create { display: grid; grid-template-columns: 1.6fr repeat(6, 1fr); gap: 0.8rem; margin-bottom: 1.6rem; }
  a.tile { text-decoration: none; }
  .tile { display: grid; justify-items: start; align-content: start; gap: 0.3rem; text-align: start; padding: 1rem 1.1rem; min-height: 112px; border-radius: var(--radius); border: 1px solid var(--border); background: var(--surface); color: var(--text); font: inherit; cursor: pointer; box-shadow: var(--shadow); transition: transform 0.15s var(--ease), border-color 0.2s; }
  .tile:hover { transform: translateY(-2px); border-color: var(--primary); }
  .tile small { color: var(--muted); }
  .ti { width: 44px; height: 44px; display: grid; place-items: center; border-radius: 12px; background: var(--primary-soft); color: var(--primary); }
  .primary-tile { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .primary-tile .ti { background: color-mix(in srgb, var(--on-primary) 20%, transparent); color: var(--on-primary); }
  .primary-tile small { color: color-mix(in srgb, var(--on-primary) 85%, transparent); }
  .toolbar { display: flex; margin-bottom: 0.8rem; }
  .folders { margin-bottom: 1rem; display: grid; gap: 0.5rem; }
  .frow { list-style: none; padding: 0; margin: 0; display: flex; flex-wrap: wrap; gap: 0.35rem; align-items: center; }
  .frow .btn.sm { min-height: 44px; }
  .frow .btn.sm.icon { width: 44px; min-width: 44px; }
  .fitem { display: flex; gap: 0.1rem; align-items: center; }
  .cnt { color: var(--muted); font-weight: 600; font-variant-numeric: tabular-nums; }
  .orgline { display: flex; flex-wrap: wrap; gap: 0.3rem; margin-top: 0.35rem; }
  .orgline .pill { display: inline-flex; align-items: center; gap: 0.25rem; }
  .fico { display: inline-flex; }
  .fico :global(svg path) { fill: currentColor; fill-opacity: 0.22; }
  .sharedline, .runsline { display: flex; align-items: center; gap: 0.3rem; flex-wrap: wrap; }
  .sharedline { margin-bottom: 0.2rem; }
  .sharedpill { display: inline-flex; align-items: center; gap: 0.3rem; }
  .colors { border: 0; padding: 0; margin: 0 0 0.6rem; }
  .colors legend { font-weight: 650; font-size: 0.92rem; padding: 0; }
  .colors .hint { margin: 0.1rem 0 0.4rem; }
  .swatches { display: grid; grid-template-columns: repeat(auto-fill, minmax(9.5rem, 1fr)); gap: 0.3rem; }
  .swatch { display: flex; align-items: center; gap: 0.45rem; min-height: 44px; padding: 0.3rem 0.6rem; border: 1.5px solid var(--border); border-radius: var(--radius-sm); cursor: pointer; }
  .swatch:has(input:checked) { border-color: var(--primary); background: var(--primary-soft); }
  .swatch:has(input:focus-visible) { box-shadow: var(--focus); }
  .swatch input { width: 1.1rem; height: 1.1rem; margin: 0; accent-color: var(--primary); }
  .search { display: flex; align-items: center; gap: 0.5rem; padding: 0 0.8rem; border: 1.5px solid var(--border); border-radius: 999px; background: var(--surface); width: min(360px, 100%); color: var(--muted); }
  .search:focus-within { border-color: var(--primary); }
  .search input { border: 0; background: none; min-height: 42px; padding: 0; box-shadow: none; }
  .upcoming { padding: 0.8rem 1rem; margin-bottom: 1rem; }
  .upcoming h2 { font-size: 1.05rem; margin: 0 0 0.4rem; display: flex; align-items: center; gap: 0.4rem; }
  .upcoming ul { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.3rem; }
  .upcoming li { display: flex; flex-wrap: wrap; align-items: center; gap: 0.3rem 0.8rem; }
  .upcoming .when { font-weight: 650; min-width: 8rem; }
  .nextline { display: flex; align-items: center; gap: 0.3rem; font-weight: 600; }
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
