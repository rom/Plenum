<script lang="ts">
  import { onMount } from 'svelte';
  import { fly } from 'svelte/transition';
  import Icon from '../components/Icon.svelte';
  import Modal from '../components/Modal.svelte';
  import SlideView from '../components/SlideView.svelte';
  import Thumb from '../components/Thumb.svelte';
  import { api, ApiError, request } from '../lib/api';
  import { navigate, link } from '../lib/router.svelte';
  import { t, tn, fmtDate } from '../lib/i18n.svelte';
  import { toast } from '../lib/toast.svelte';

  let list: any[] = $state([]);
  let themes: Record<string, any> = $state({});
  let templates: any[] = $state([]);
  let live: any[] = $state([]);
  let loading = $state(true);
  let firstSlides: Record<string, any> = $state({});

  let genOpen = $state(false);
  let convOpen = $state(false);
  let importOpen = $state(false);
  let genText = $state('');
  let genTitle = $state('');
  let genMode = $state('mixed');
  let genFile: FileList | null = $state(null);
  let convText = $state('');
  let convTitle = $state('');
  let importText = $state('');
  let busy = $state(false);

  async function load() {
    try {
      const [p, th, tp, ls] = await Promise.all([
        api.get('/api/v1/presentations'),
        api.get('/api/v1/themes'),
        api.get('/api/v1/templates'),
        api.get('/api/v1/sessions?status=active'),
      ]);
      list = p;
      themes = Object.fromEntries(th.map((x: any) => [x.id, x.config]));
      templates = tp;
      live = ls;
      // Thumbnails: first slide of the most recent presentations.
      for (const pr of p.slice(0, 12)) {
        api.get('/api/v1/presentations/' + pr.id).then((full) => (firstSlides[pr.id] = full.slides?.[0] || null)).catch(() => {});
      }
    } catch (e) {
      toast((e as ApiError).message, 'error');
    } finally {
      loading = false;
    }
  }
  onMount(load);

  async function create() {
    busy = true;
    try {
      const p = await api.post('/api/v1/presentations', { title: '' });
      navigate('/app/edit/' + p.id);
    } catch (e) {
      toast((e as ApiError).message, 'error');
    } finally {
      busy = false;
    }
  }
  async function useTemplate(key: string) {
    const p = await api.post(`/api/v1/templates/${key}/use`).catch((e: ApiError) => toast(e.message, 'error'));
    if (p) navigate('/app/edit/' + p.id);
  }
  async function generate() {
    busy = true;
    try {
      let p;
      if (genFile?.length) {
        const fd = new FormData();
        fd.append('file', genFile[0]);
        fd.append('mode', genMode);
        fd.append('title', genTitle);
        p = await request('POST', '/api/v1/generate/pptx', { raw: fd });
      } else {
        p = await api.post('/api/v1/generate/outline', { title: genTitle, text: genText, mode: genMode });
      }
      genOpen = false;
      navigate('/app/edit/' + p.id);
    } catch (e) {
      toast((e as ApiError).message, 'error');
    } finally {
      busy = false;
    }
  }
  async function fromConversation() {
    busy = true;
    try {
      const p = await api.post('/api/v1/generate/conversation', { title: convTitle, text: convText });
      convOpen = false;
      navigate('/app/edit/' + p.id);
    } catch (e) {
      toast((e as ApiError).message, 'error');
    } finally {
      busy = false;
    }
  }
  async function doImport() {
    busy = true;
    try {
      const p = await request('POST', '/api/v1/presentations/import', { raw: importText, contentType: 'application/yaml' });
      importOpen = false;
      navigate('/app/edit/' + p.id);
    } catch (e) {
      toast((e as ApiError).message, 'error');
    } finally {
      busy = false;
    }
  }
  async function readFileInto(e: Event, set: (s: string) => void) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (f && f.size < 2_000_000) set(await f.text());
  }
  async function present(p: any) {
    try {
      const s = await api.post(`/api/v1/presentations/${p.id}/sessions`);
      navigate('/app/present/' + s.id);
    } catch (e) {
      toast((e as ApiError).message, 'error');
    }
  }
  async function duplicate(p: any) {
    await api.post(`/api/v1/presentations/${p.id}/duplicate`).then(load).catch((e: ApiError) => toast(e.message, 'error'));
  }
  async function remove(p: any) {
    if (!confirm(t('common.confirm_delete', { name: p.title }))) return;
    await api.del('/api/v1/presentations/' + p.id).then(load).catch((e: ApiError) => toast(e.message, 'error'));
  }
  const liveBy = $derived(Object.fromEntries(live.map((s) => [s.presentation_id, s])));
  const tplIcon: Record<string, string> = { Workshop: 'sparkles', Team: 'users', Company: 'monitor', Education: 'quiz' };
</script>

<svelte:head><title>{t('dash.title')} · Plenum</title></svelte:head>

<section class="hero">
  <div>
    <h1>{t('dash.title')}</h1>
    <p class="muted">{t('app.tagline')}</p>
  </div>
  <div class="row wrap actions">
    <button class="btn" onclick={() => (genOpen = true)}><Icon name="sparkles" /> {t('dash.generate')}</button>
    <button class="btn" onclick={() => (convOpen = true)}><Icon name="chat" /> {t('dash.conversation')}</button>
    <button class="btn ghost" onclick={() => (importOpen = true)}><Icon name="upload" /> {t('dash.import')}</button>
    <button class="btn primary lg" onclick={create} disabled={busy}><Icon name="plus" /> {t('dash.new')}</button>
  </div>
</section>

{#if loading}
  <div class="grid">{#each Array(4) as _, i (i)}<div class="card skel"></div>{/each}</div>
{:else if list.length === 0}
  <div class="card empty" in:fly={{ y: 10 }}>
    <h2>{t('dash.empty_title')}</h2>
    <p class="muted">{t('dash.empty_lead')}</p>
    <button class="btn primary lg" onclick={create}><Icon name="plus" /> {t('dash.new')}</button>
  </div>
{:else}
  <ul class="grid" role="list">
    {#each list as p, i (p.id)}
      <li class="card pcard" in:fly={{ y: 12, delay: i * 30 }}>
        <a href="/app/edit/{p.id}" use:link class="thumb" aria-label="{t('common.edit')}: {p.title}">
          <Thumb slide={firstSlides[p.id] || null} theme={themes[p.theme_id]}  showJoinBar={false} />
          {#if liveBy[p.id]}<span class="badge live floating">{t('dash.live_now')}</span>{/if}
        </a>
        <div class="pbody">
          <a href="/app/edit/{p.id}" use:link class="ptitle">{p.title}</a>
          <p class="meta">{tn('dash.slides', p.slide_count)} · {t('dash.updated', { date: fmtDate(p.updated_at) })}</p>
          <div class="row">
            <button class="btn primary sm" onclick={() => present(p)}><Icon name="play" size={16} /> {t('dash.present')}</button>
            <span class="spacer"></span>
            <a class="btn ghost icon sm" href="/api/v1/presentations/{p.id}/export" download aria-label="{t('dash.export')}: {p.title}" title={t('dash.export')}><Icon name="download" size={18} /></a>
            <button class="btn ghost icon sm" onclick={() => duplicate(p)} aria-label="{t('common.duplicate')}: {p.title}" title={t('common.duplicate')}><Icon name="copy" size={18} /></button>
            <button class="btn ghost icon sm danger" onclick={() => remove(p)} aria-label="{t('common.delete')}: {p.title}" title={t('common.delete')}><Icon name="trash" size={18} /></button>
          </div>
        </div>
      </li>
    {/each}
  </ul>
{/if}

<h2 class="sec">{t('dash.templates')}</h2>
<ul class="tpls" role="list">
  {#each templates as tp (tp.key)}
    <li>
      <button class="card tpl" onclick={() => useTemplate(tp.key)}>
        <span class="ticon"><Icon name={tplIcon[tp.category] || 'sparkles'} /></span>
        <strong>{tp.title}</strong>
        <span class="muted small">{tp.description}</span>
        <span class="badge">{tn('dash.slides', tp.slides)}</span>
      </button>
    </li>
  {/each}
</ul>

<Modal bind:open={genOpen} title={t('gen.title')} wide>
  <p class="muted">{t('gen.lead')}</p>
  <label class="field"><span>{t('themes.name')} ({t('common.optional')})</span><input bind:value={genTitle} maxlength="200" /></label>
  <label class="field"><span>{t('gen.text')}</span><textarea bind:value={genText} rows="9" placeholder={t('gen.placeholder')} disabled={!!genFile?.length}></textarea></label>
  <label class="field"><span>{t('gen.pptx')}</span><input type="file" accept=".pptx,application/vnd.openxmlformats-officedocument.presentationml.presentation" bind:files={genFile} /></label>
  <fieldset class="modes">
    <legend class="field-label">{t('gen.mode')}</legend>
    {#each ['mixed', 'poll', 'quiz'] as m (m)}
      <label class="radio"><input type="radio" bind:group={genMode} value={m} /> {t('gen.mode_' + m)}</label>
    {/each}
  </fieldset>
  {#snippet footer()}
    <button class="btn" onclick={() => (genOpen = false)}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={generate} disabled={busy || (!genText.trim() && !genFile?.length)}><Icon name="sparkles" /> {t('gen.create')}</button>
  {/snippet}
</Modal>

<Modal bind:open={convOpen} title={t('conv.title')} wide>
  <p class="muted">{t('conv.lead')}</p>
  <label class="field"><span>{t('themes.name')} ({t('common.optional')})</span><input bind:value={convTitle} maxlength="200" /></label>
  <label class="field"><span>{t('conv.text')}</span><textarea bind:value={convText} rows="10" placeholder={t('conv.placeholder')}></textarea></label>
  <input type="file" accept=".txt,.vtt,.srt,.md" aria-label={t('common.upload')} onchange={(e) => readFileInto(e, (s) => (convText = s))} />
  {#snippet footer()}
    <button class="btn" onclick={() => (convOpen = false)}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={fromConversation} disabled={busy || !convText.trim()}><Icon name="sparkles" /> {t('gen.create')}</button>
  {/snippet}
</Modal>

<Modal bind:open={importOpen} title={t('import.title')} wide>
  <p class="muted">{t('import.lead')}</p>
  <textarea bind:value={importText} rows="12" spellcheck="false" class="mono" aria-label="YAML"></textarea>
  <input type="file" accept=".yaml,.yml,.json" aria-label={t('common.upload')} onchange={(e) => readFileInto(e, (s) => (importText = s))} />
  {#snippet footer()}
    <button class="btn" onclick={() => (importOpen = false)}>{t('common.cancel')}</button>
    <button class="btn primary" onclick={doImport} disabled={busy || !importText.trim()}>{t('dash.import')}</button>
  {/snippet}
</Modal>

<style>
  .hero {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 16px;
    flex-wrap: wrap;
    margin-bottom: 24px;
  }
  .hero h1 {
    font-size: clamp(26px, 4vw, 36px);
    margin: 0;
  }
  .hero p {
    margin: 4px 0 0;
  }
  .actions {
    justify-content: flex-end;
  }
  .grid {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(270px, 1fr));
    gap: 18px;
  }
  .skel {
    height: 250px;
    background: linear-gradient(90deg, var(--surface) 0%, var(--surface-2) 50%, var(--surface) 100%) 0 0 / 200% 100%;
    animation: shimmer 1.2s infinite;
  }
  @keyframes shimmer {
    to {
      background-position: -200% 0;
    }
  }
  .pcard {
    overflow: hidden;
    display: flex;
    flex-direction: column;
    transition: transform 0.2s var(--ease), box-shadow 0.2s;
  }
  .pcard:hover {
    transform: translateY(-3px);
    box-shadow: var(--shadow);
  }
  .thumb {
    display: block;
    position: relative;
    border-bottom: 1px solid var(--line);
  }
  .floating {
    position: absolute;
    top: 10px;
    left: 10px;
  }
  .pbody {
    padding: 12px 14px 14px;
  }
  .ptitle {
    display: block;
    font-weight: 700;
    font-size: 17px;
    color: var(--ink);
    text-decoration: none;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .meta {
    margin: 2px 0 10px;
    font-size: 13px;
    color: var(--ink-3);
  }
  .empty {
    padding: 48px 24px;
    text-align: center;
  }
  .sec {
    margin: 40px 0 14px;
    font-size: 20px;
  }
  .tpls {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
    gap: 14px;
  }
  .tpl {
    width: 100%;
    height: 100%;
    text-align: left;
    padding: 16px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    cursor: pointer;
    font: inherit;
    color: inherit;
    transition: transform 0.2s var(--ease), border-color 0.2s;
  }
  .tpl:hover {
    transform: translateY(-2px);
    border-color: var(--brand);
  }
  .tpl .badge {
    align-self: flex-start;
    margin-top: auto;
  }
  .ticon {
    width: 40px;
    height: 40px;
    border-radius: 12px;
    display: grid;
    place-items: center;
    background: var(--brand-50);
    color: var(--brand);
  }
  .small {
    font-size: 13px;
  }
  .modes {
    border: 0;
    padding: 0;
    margin: 0;
  }
  .radio {
    display: flex;
    gap: 8px;
    align-items: center;
    min-height: 36px;
  }
  .mono {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 14px;
  }
</style>
