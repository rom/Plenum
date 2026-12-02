<script lang="ts">
  import { onMount, onDestroy, tick } from 'svelte';
  import { flip } from 'svelte/animate';
  import Icon from '../components/Icon.svelte';
  import Logo from '../components/Logo.svelte';
  import Modal from '../components/Modal.svelte';
  import SlideView from '../components/SlideView.svelte';
  import SlideEditor from '../components/SlideEditor.svelte';
  import { api, ApiError } from '../lib/api';
  import { navigate, link } from '../lib/router.svelte';
  import { t, languages } from '../lib/i18n.svelte';
  import { toast } from '../lib/toast.svelte';
  import { sampleResults, sampleQuestions } from '../lib/sample';
  import { session } from '../lib/session.svelte';

  let { id }: { id: string } = $props();

  let pres: any = $state(null);
  let slides: any[] = $state([]);
  let themes: any[] = $state([]);
  let types: any[] = $state([]);
  let sel = $state(0);
  let status: 'idle' | 'saving' | 'saved' | 'error' = $state('idle');
  let typeOpen = $state(false);
  let settingsOpen = $state(false);
  let showSample = $state(true);
  let changeType = $state(false);

  const current = $derived(slides[sel]);
  const theme = $derived(themes.find((x) => x.id === pres?.theme_id)?.config || null);
  const icons: Record<string, string> = {
    multiple_choice: 'poll', word_cloud: 'cloud', open_ended: 'text', scales: 'scale', ranking: 'ranking',
    qa: 'qa', quiz: 'quiz', leaderboard: 'trophy', content: 'content', form: 'form',
  };

  onMount(async () => {
    try {
      const [p, th, ty] = await Promise.all([api.get('/api/v1/presentations/' + id), api.get('/api/v1/themes'), api.get('/api/v1/slide-types')]);
      pres = p;
      slides = p.slides || [];
      themes = th;
      types = ty;
      await tick();
      (document.querySelector('[data-autofocus]') as HTMLElement | null)?.focus();
    } catch (e) {
      toast((e as ApiError).status === 404 ? t('err.not_found') : (e as ApiError).message, 'error');
      navigate('/app', true);
    }
  });

  // --- autosave (debounced per slide) ---
  const timers = new Map<string, number>();
  function scheduleSave(slide: any) {
    status = 'saving';
    window.clearTimeout(timers.get(slide.id));
    timers.set(slide.id, window.setTimeout(() => saveSlide(slide), 500));
  }
  async function saveSlide(slide: any, attempt = 0) {
    timers.delete(slide.id);
    try {
      const res = await api.put(`/api/v1/presentations/${id}/slides/${slide.id}`, { type: slide.type, config: $state.snapshot(slide.config) });
      // Keep server-assigned option IDs etc. without clobbering focus.
      if (JSON.stringify(res.config) !== JSON.stringify($state.snapshot(slide.config))) {
        const fresh = res.config;
        for (const k of ['options', 'statements', 'items', 'fields'] as const) {
          if (Array.isArray(fresh[k]) && Array.isArray(slide.config[k])) fresh[k].forEach((x: any, i: number) => slide.config[k][i] && (slide.config[k][i].id = x.id));
        }
      }
      status = timers.size ? 'saving' : 'saved';
    } catch (e) {
      const err = e as ApiError;
      status = 'error';
      if (err.status === 0 && attempt < 5) setTimeout(() => saveSlide(slide, attempt + 1), 1500 * (attempt + 1));
      else if (err.status !== 0) toast(err.message, 'error');
    }
  }
  async function flushSaves() {
    for (const [sid, tm] of timers) {
      window.clearTimeout(tm);
      const s = slides.find((x) => x.id === sid);
      if (s) await saveSlide(s);
    }
  }
  onDestroy(() => {
    for (const [sid] of timers) {
      const s = slides.find((x) => x.id === sid);
      if (s) saveSlide(s);
    }
  });

  let titleTimer: number | undefined;
  function saveTitle() {
    status = 'saving';
    window.clearTimeout(titleTimer);
    titleTimer = window.setTimeout(async () => {
      await api.put('/api/v1/presentations/' + id, { title: pres.title }).catch((e: ApiError) => toast(e.message, 'error'));
      status = 'saved';
    }, 500);
  }
  async function saveSettings(patch: any) {
    const settings = { ...(pres.settings || {}), ...patch };
    Object.keys(settings).forEach((k) => (settings[k] === '' || settings[k] === false) && delete settings[k]);
    try {
      pres = { ...(await api.put('/api/v1/presentations/' + id, { settings })), slides: undefined };
    } catch (e) {
      toast((e as ApiError).message, 'error');
    }
  }
  async function setTheme(themeId: string) {
    pres.theme_id = themeId;
    await api.put('/api/v1/presentations/' + id, { theme_id: themeId }).catch((e: ApiError) => toast(e.message, 'error'));
  }

  function defaults(type: string): any {
    const o = (n: number) => Array.from({ length: n }, () => ({ label: '' }));
    switch (type) {
      case 'multiple_choice': return { title: '', options: o(3) };
      case 'quiz': return { title: '', options: [{ label: '', correct: true }, { label: '' }, { label: '' }, { label: '' }], speed_bonus: true };
      case 'scales': return { title: '', statements: o(2), min: 1, max: 5 };
      case 'ranking': return { title: '', items: o(3) };
      case 'form': return { title: '', fields: [{ label: '', kind: 'text', required: true }] };
      case 'qa': return { title: '', allow_upvotes: true };
      case 'leaderboard': return { title: 'Leaderboard' };
      default: return { title: '' };
    }
  }

  async function addSlide(type: string) {
    typeOpen = false;
    try {
      if (changeType && current) {
        const cfg = { ...defaults(type), title: current.config.title, description: current.config.description, notes: current.config.notes };
        const res = await api.put(`/api/v1/presentations/${id}/slides/${current.id}`, { type, config: cfg });
        slides[sel] = res;
      } else {
        const res = await api.post(`/api/v1/presentations/${id}/slides`, { type, config: defaults(type), position: slides.length ? sel + 1 : 0 });
        slides.splice(slides.length ? sel + 1 : 0, 0, res);
        sel = slides.length === 1 ? 0 : sel + 1;
      }
      await tick();
      (document.querySelector('[data-autofocus]') as HTMLElement | null)?.focus();
    } catch (e) {
      toast((e as ApiError).message, 'error');
    } finally {
      changeType = false;
    }
  }
  async function deleteSlide(i: number) {
    const s = slides[i];
    if (!confirm(t('common.confirm_delete', { name: s.config.title || t('type.' + s.type) }))) return;
    await api.del(`/api/v1/presentations/${id}/slides/${s.id}`).catch((e: ApiError) => toast(e.message, 'error'));
    slides.splice(i, 1);
    sel = Math.max(0, Math.min(sel, slides.length - 1));
  }
  async function duplicateSlide(i: number) {
    await flushSaves();
    const res = await api.post(`/api/v1/presentations/${id}/slides/${slides[i].id}/duplicate`).catch((e: ApiError) => toast(e.message, 'error'));
    if (res) {
      slides.splice(i + 1, 0, res);
      sel = i + 1;
    }
  }
  async function moveSlide(i: number, d: number) {
    const j = i + d;
    if (j < 0 || j >= slides.length) return;
    [slides[i], slides[j]] = [slides[j], slides[i]];
    if (sel === i) sel = j;
    await api.put(`/api/v1/presentations/${id}/order`, { ids: slides.map((s) => s.id) }).catch((e: ApiError) => toast(e.message, 'error'));
  }
  let dragFrom: number | null = null;
  async function dropOn(i: number) {
    if (dragFrom === null || dragFrom === i) return;
    const [s] = slides.splice(dragFrom, 1);
    slides.splice(i, 0, s);
    sel = i;
    dragFrom = null;
    await api.put(`/api/v1/presentations/${id}/order`, { ids: slides.map((x) => x.id) }).catch((e: ApiError) => toast(e.message, 'error'));
  }

  async function present() {
    await flushSaves();
    try {
      const s = await api.post(`/api/v1/presentations/${id}/sessions`);
      navigate('/app/present/' + s.id);
    } catch (e) {
      toast((e as ApiError).message, 'error');
    }
  }

  function onKey(e: KeyboardEvent) {
    const tag = (e.target as HTMLElement).tagName;
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
    if (e.key === 'ArrowDown' || e.key === 'j') sel = Math.min(slides.length - 1, sel + 1);
    if (e.key === 'ArrowUp' || e.key === 'k') sel = Math.max(0, sel - 1);
  }
</script>

<svelte:window onkeydown={onKey} />
<svelte:head><title>{pres?.title || t('editor.untitled')} · Plenum</title></svelte:head>

<div class="editor">
  <header class="bar">
    <a href="/app" use:link class="btn ghost icon" aria-label={t('common.back')}><Icon name="chevron-left" /></a>
    <a href="/app" use:link class="logo" aria-hidden="true" tabindex="-1"><Logo size={26} wordmark={false} /></a>
    {#if pres}
      <label class="sr-only" for="ptitle">{t('themes.name')}</label>
      <input id="ptitle" class="ptitle" bind:value={pres.title} oninput={saveTitle} maxlength="200" placeholder={t('editor.untitled')} />
    {/if}
    <span class="status" aria-live="polite">
      {#if status === 'saving'}<Icon name="clock" size={16} /> {t('common.saving')}{:else if status === 'saved'}<Icon name="check" size={16} /> {t('editor.saved_at')}{:else if status === 'error'}<Icon name="alert" size={16} /> {t('editor.save_failed')}{/if}
    </span>
    <span class="spacer"></span>
    {#if pres}
      <label class="theme-pick"><Icon name="palette" size={18} /><span class="sr-only">{t('editor.theme')}</span>
        <select value={pres.theme_id} onchange={(e) => setTheme((e.currentTarget as HTMLSelectElement).value)}>
          {#each themes as th (th.id)}<option value={th.id}>{th.name}</option>{/each}
        </select>
      </label>
    {/if}
    <button class="btn ghost icon" onclick={() => (settingsOpen = true)} aria-label={t('editor.settings')} title={t('editor.settings')}><Icon name="settings" /></button>
    <button class="btn primary" onclick={present} disabled={!slides.length}><Icon name="play" size={18} /> {t('editor.present')}</button>
  </header>

  <div class="cols">
    <aside class="strip" aria-label={t('nav.presentations')}>
      <button class="btn primary add" onclick={() => { changeType = false; typeOpen = true; }}><Icon name="plus" /> {t('editor.add_slide')}</button>
      <ol>
        {#each slides as s, i (s.id)}
          <li animate:flip={{ duration: 200 }} draggable="true" ondragstart={() => (dragFrom = i)} ondragover={(e) => e.preventDefault()} ondrop={() => dropOn(i)}>
            <button class="item" class:sel={i === sel} onclick={() => (sel = i)} aria-current={i === sel ? 'true' : undefined}>
              <span class="n">{i + 1}</span>
              <span class="ic"><Icon name={icons[s.type]} size={18} /></span>
              <span class="lab">{s.config.title || t('type.' + s.type)}</span>
            </button>
            {#if i === sel}
              <div class="tools">
                <button class="btn ghost icon sm" onclick={() => moveSlide(i, -1)} disabled={i === 0} aria-label={t('editor.move_up')}><Icon name="arrow-up" size={16} /></button>
                <button class="btn ghost icon sm" onclick={() => moveSlide(i, 1)} disabled={i === slides.length - 1} aria-label={t('editor.move_down')}><Icon name="arrow-down" size={16} /></button>
                <button class="btn ghost icon sm" onclick={() => duplicateSlide(i)} aria-label={t('editor.duplicate_slide')}><Icon name="copy" size={16} /></button>
                <button class="btn ghost icon sm" onclick={() => deleteSlide(i)} aria-label={t('editor.delete_slide')}><Icon name="trash" size={16} /></button>
              </div>
            {/if}
          </li>
        {/each}
      </ol>
      {#if !slides.length && pres}<p class="muted pad">{t('editor.no_slides')}</p>{/if}
    </aside>

    <section class="preview" aria-label={t('common.preview')}>
      {#if current}
        <div class="stage-wrap">
          <SlideView
            slide={current}
            {theme}
            mode="preview"
            results={showSample ? sampleResults(current.type, current.config) : null}
            questions={showSample ? sampleQuestions : []}
            showCorrect={showSample}
            code="123456"
            host={session.info?.join_host || location.host}
            participants={showSample ? 42 : 0}
          />
        </div>
        <label class="switch sample"><input type="checkbox" bind:checked={showSample} /> {t('editor.sample_results')}</label>
      {/if}
    </section>

    <aside class="panel">
      {#if current}
        <div class="ptype">
          <span class="ic big"><Icon name={icons[current.type]} /></span>
          <div>
            <div class="field-label">{t('editor.slide_type')}</div>
            <strong>{t('type.' + current.type)}</strong>
          </div>
          <span class="spacer"></span>
          <button class="btn sm" onclick={() => { changeType = true; typeOpen = true; }}>{t('common.edit')}</button>
        </div>
        {#key current.id}
          <SlideEditor type={current.type} bind:config={current.config} onchange={() => scheduleSave(current)} />
        {/key}
      {/if}
    </aside>
  </div>
</div>

<Modal bind:open={typeOpen} title={t('editor.choose_type')} wide>
  <ul class="types" role="list">
    {#each types as ty (ty.type)}
      <li>
        <button class="type" onclick={() => addSlide(ty.type)}>
          <span class="ic big"><Icon name={icons[ty.type]} size={24} /></span>
          <strong>{t('type.' + ty.type)}</strong>
          <span class="muted">{t('type.' + ty.type + '.desc')}</span>
        </button>
      </li>
    {/each}
  </ul>
</Modal>

<Modal bind:open={settingsOpen} title={t('editor.settings')}>
  {#if pres}
    <label class="switch"><input type="checkbox" checked={!!pres.settings?.self_paced} onchange={(e) => saveSettings({ self_paced: (e.currentTarget as HTMLInputElement).checked })} /> {t('editor.self_paced')}</label>
    <label class="switch"><input type="checkbox" checked={!!pres.settings?.collect_nicknames} onchange={(e) => saveSettings({ collect_nicknames: (e.currentTarget as HTMLInputElement).checked })} /> {t('editor.collect_nicknames')}</label>
    <label class="switch"><input type="checkbox" checked={!!pres.settings?.reactions_enabled} onchange={(e) => saveSettings({ reactions_enabled: (e.currentTarget as HTMLInputElement).checked })} /> {t('editor.reactions')}</label>
    <label class="switch"><input type="checkbox" checked={pres.settings?.profanity_filter !== false} onchange={(e) => saveSettings({ profanity_filter: (e.currentTarget as HTMLInputElement).checked ? '' : false })} /> {t('editor.profanity')}</label>
    <label class="field"><span>{t('editor.audience_language')}</span>
      <select value={pres.settings?.language || ''} onchange={(e) => saveSettings({ language: (e.currentTarget as HTMLSelectElement).value })}>
        <option value="">{t('editor.audience_language_auto')}</option>
        {#each languages as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
      </select>
    </label>
  {/if}
</Modal>

<style>
  .editor {
    height: 100vh;
    height: 100dvh;
    display: flex;
    flex-direction: column;
    background: var(--bg);
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 14px;
    background: var(--surface);
    border-bottom: 1px solid var(--line);
  }
  .logo {
    display: inline-flex;
  }
  .ptitle {
    max-width: 380px;
    border-color: transparent;
    font-weight: 700;
    font-size: 17px;
  }
  .ptitle:hover {
    border-color: var(--line-2);
  }
  .status {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    color: var(--ink-3);
    white-space: nowrap;
  }
  .theme-pick {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .theme-pick select {
    width: auto;
    min-height: 40px;
    border-radius: 999px;
  }
  .cols {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 250px 1fr 380px;
  }
  .strip {
    border-right: 1px solid var(--line);
    background: var(--surface);
    overflow: auto;
    padding: 12px;
  }
  .add {
    width: 100%;
    margin-bottom: 12px;
  }
  .strip ol {
    list-style: none;
    padding: 0;
    margin: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .item {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 10px;
    border-radius: 10px;
    border: 1.5px solid transparent;
    background: transparent;
    font: 600 14px var(--font);
    color: var(--ink);
    cursor: pointer;
    text-align: left;
    min-height: 44px;
  }
  .item:hover {
    background: var(--surface-2);
  }
  .item.sel {
    border-color: var(--brand);
    background: var(--brand-50);
  }
  .n {
    width: 18px;
    color: var(--ink-3);
    font-size: 12px;
  }
  .ic {
    width: 30px;
    height: 30px;
    border-radius: 8px;
    display: grid;
    place-items: center;
    background: var(--brand-50);
    color: var(--brand);
    flex: none;
  }
  .ic.big {
    width: 44px;
    height: 44px;
    border-radius: 12px;
  }
  .lab {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .tools {
    display: flex;
    justify-content: flex-end;
    gap: 2px;
    padding: 2px 4px 6px;
  }
  .preview {
    overflow: auto;
    padding: clamp(14px, 3vw, 40px);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 12px;
  }
  .stage-wrap {
    width: 100%;
    max-width: 1100px;
    border-radius: 14px;
    overflow: hidden;
    box-shadow: var(--shadow);
  }
  .sample {
    align-self: center;
  }
  .panel {
    border-left: 1px solid var(--line);
    background: var(--surface);
    overflow: auto;
    padding: 16px 18px 40px;
  }
  .ptype {
    display: flex;
    align-items: center;
    gap: 12px;
    padding-bottom: 14px;
    margin-bottom: 14px;
    border-bottom: 1px solid var(--line);
  }
  .ptype .field-label {
    margin: 0;
  }
  .types {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: 10px;
  }
  .type {
    width: 100%;
    height: 100%;
    text-align: left;
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 14px;
    border: 1.5px solid var(--line);
    border-radius: 14px;
    background: var(--surface);
    font: inherit;
    color: inherit;
    cursor: pointer;
    transition: border-color 0.15s, transform 0.15s var(--ease);
  }
  .type:hover {
    border-color: var(--brand);
    transform: translateY(-2px);
  }
  .type .muted {
    font-size: 13px;
  }
  .pad {
    padding: 8px;
  }
  @media (max-width: 1100px) {
    .cols {
      grid-template-columns: 210px 1fr 320px;
    }
  }
  @media (max-width: 860px) {
    .editor {
      height: auto;
      min-height: 100vh;
    }
    .cols {
      grid-template-columns: 1fr;
    }
    .strip {
      border-right: 0;
      border-bottom: 1px solid var(--line);
      max-height: 40vh;
    }
    .panel {
      border-left: 0;
      border-top: 1px solid var(--line);
    }
    .status,
    .logo {
      display: none;
    }
  }
</style>
