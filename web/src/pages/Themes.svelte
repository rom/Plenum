<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import SlideView from '../components/SlideView.svelte';
  import Thumb from '../components/Thumb.svelte';
  import { api, request, ApiError } from '../lib/api';
  import { contrast } from '../lib/theme';
  import { t } from '../lib/i18n.svelte';
  import { toast } from '../lib/toast.svelte';
  import { can, session } from '../lib/session.svelte';
  import { sampleResults } from '../lib/sample';

  let themes: any[] = $state([]);
  let editing: any = $state(null);
  let busy = $state(false);

  const sample = {
    id: 'sample',
    type: 'multiple_choice',
    config: { title: '', options: [{ id: 'a', label: 'Option A' }, { id: 'b', label: 'Option B' }, { id: 'c', label: 'Option C' }, { id: 'd', label: 'Option D' }], chart: 'bars' },
  };
  const sampleSlide = $derived({ ...sample, config: { ...sample.config, title: t('themes.sample_title') } });

  async function load() {
    themes = await api.get('/api/v1/themes').catch((e: ApiError) => (toast(e.message, 'error'), []));
  }
  onMount(load);

  function startFrom(th: any) {
    editing = { id: th.builtin ? '' : th.id, name: th.builtin ? th.name + ' (copy)' : th.name, config: structuredClone($state.snapshot(th.config)), shared: false };
  }
  async function save() {
    busy = true;
    try {
      const body = { name: editing.name, config: $state.snapshot(editing.config), shared: editing.shared };
      if (editing.id) await api.put('/api/v1/themes/' + editing.id, body);
      else editing.id = (await api.post('/api/v1/themes', body)).id;
      toast(t('common.saved'), 'ok');
      await load();
    } catch (e) {
      toast((e as ApiError).message, 'error');
    } finally {
      busy = false;
    }
  }
  async function remove(th: any) {
    if (!confirm(t('common.confirm_delete', { name: th.name }))) return;
    await api.del('/api/v1/themes/' + th.id).catch((e: ApiError) => toast(e.message, 'error'));
    if (editing?.id === th.id) editing = null;
    load();
  }
  async function upload(e: Event, set: (u: string) => void) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    const fd = new FormData();
    fd.append('file', f);
    try {
      set((await request('POST', '/api/v1/assets', { raw: fd })).url);
    } catch (err) {
      toast((err as ApiError).message, 'error');
    }
  }
  const bgStops = $derived(editing ? (editing.config.background.type === 'solid' ? [editing.config.background.color] : editing.config.background.gradient || []) : []);
  const worst = $derived(editing && bgStops.length ? Math.min(...bgStops.filter(Boolean).map((c: string) => contrast(editing.config.text_color, c))) : 21);
  const fonts = ['Inter', 'Atkinson Hyperlegible', 'Georgia', 'Comic Neue', 'Courier New', 'Arial', 'Verdana', 'Trebuchet MS', 'Times New Roman'];
  const builtins = $derived(themes.filter((x) => x.builtin));
  const custom = $derived(themes.filter((x) => !x.builtin));
</script>

<svelte:head><title>{t('themes.title')} · Plenum</title></svelte:head>
<h1>{t('themes.title')}</h1>

{#if editing}
  {@const c = editing.config}
  <section class="designer card">
    <div class="form">
      <label class="field"><span>{t('themes.name')}</span><input bind:value={editing.name} maxlength="80" /></label>
      <fieldset>
        <legend class="field-label">{t('themes.background')}</legend>
        <select bind:value={c.background.type} aria-label={t('themes.background')} onchange={() => { if (c.background.type !== 'solid' && !c.background.gradient?.length) c.background.gradient = [c.background.color || '#1B1446', c.primary]; if (c.background.type === 'solid' && !c.background.color) c.background.color = c.background.gradient?.[0] || '#ffffff'; }}>
          {#each ['solid', 'gradient', 'mesh', 'image'] as b (b)}<option value={b}>{t('themes.bg_' + b)}</option>{/each}
        </select>
        {#if c.background.type === 'solid' || c.background.type === 'image'}
          <label class="color"><input type="color" bind:value={c.background.color} /> {t('themes.color')}</label>
        {/if}
        {#if c.background.type === 'gradient' || c.background.type === 'mesh'}
          <div class="row wrap">
            {#each c.background.gradient as _, i (i)}
              <input type="color" bind:value={c.background.gradient[i]} aria-label="{t('themes.gradient')} {i + 1}" />
            {/each}
            {#if c.background.gradient.length < 4}<button class="btn sm icon" onclick={() => c.background.gradient.push('#7C5CFF')} aria-label={t('common.create')}><Icon name="plus" size={16} /></button>{/if}
            {#if c.background.gradient.length > 1}<button class="btn sm icon" onclick={() => c.background.gradient.pop()} aria-label={t('editor.remove')}><Icon name="minus" size={16} /></button>{/if}
          </div>
          <label class="field"><span>{t('themes.angle')} ({c.background.angle || 0}°)</span><input type="range" min="0" max="360" bind:value={c.background.angle} /></label>
        {/if}
        {#if c.background.type === 'image'}
          <label class="btn sm"><Icon name="upload" size={16} /> {t('common.upload')}<input class="sr-only" type="file" accept="image/*" onchange={(e) => upload(e, (u) => (c.background.image = u))} /></label>
          <label class="field"><span>{t('themes.overlay')} ({Math.round((c.background.overlay || 0) * 100)}%)</span><input type="range" min="0" max="0.9" step="0.05" bind:value={c.background.overlay} /></label>
        {/if}
        <label class="field"><span>{t('themes.pattern')}</span>
          <select bind:value={c.background.pattern}>{#each ['none', 'dots', 'grid', 'waves', 'confetti', 'noise'] as p (p)}<option value={p}>{p}</option>{/each}</select>
        </label>
      </fieldset>
      <div class="colors">
        {#each [['text_color', 'themes.text'], ['muted_color', 'themes.muted'], ['primary', 'themes.primary'], ['accent', 'themes.accent']] as [k, l] (k)}
          <label class="color"><input type="color" bind:value={c[k]} /> {t(l)}</label>
        {/each}
      </div>
      <p class="contrast" class:bad={worst < 4.5} role="status">
        <Icon name={worst < 4.5 ? 'alert' : 'check'} size={16} />
        {worst < 4.5 ? t('themes.contrast_warning', { ratio: worst.toFixed(1) }) : t('themes.contrast_ok', { ratio: worst.toFixed(1) })}
      </p>
      <fieldset>
        <legend class="field-label">{t('themes.palette')}</legend>
        <div class="row wrap">{#each c.palette as _, i (i)}<input type="color" bind:value={c.palette[i]} aria-label="{t('themes.palette')} {i + 1}" />{/each}</div>
      </fieldset>
      <div class="two">
        <label class="field"><span>{t('themes.font_heading')}</span><select bind:value={c.font_heading}>{#each fonts as f (f)}<option>{f}</option>{/each}</select></label>
        <label class="field"><span>{t('themes.font_body')}</span><select bind:value={c.font_body}>{#each fonts as f (f)}<option>{f}</option>{/each}</select></label>
      </div>
      <label class="field"><span>{t('themes.font_upload')}</span>
        <div class="row"><input type="file" accept=".woff2,.woff,.ttf,.otf" onchange={(e) => upload(e, (u) => (c.font_url = u))} />{#if c.font_url}<button class="btn sm ghost" onclick={() => (c.font_url = '')}>{t('editor.remove')}</button>{/if}</div>
      </label>
      <div class="two">
        <label class="field"><span>{t('themes.frame')}</span><select bind:value={c.frame}>{#each ['none', 'card', 'glass', 'outline', 'polaroid', 'neon', 'rounded'] as f (f)}<option>{f}</option>{/each}</select></label>
        <label class="field"><span>{t('themes.layout')}</span><select bind:value={c.layout}>{#each ['center', 'left', 'split'] as f (f)}<option>{f}</option>{/each}</select></label>
        <label class="field"><span>{t('themes.animation')}</span><select bind:value={c.animation}>{#each ['smooth', 'lively', 'calm', 'none'] as f (f)}<option>{f}</option>{/each}</select></label>
        <label class="field"><span>{t('themes.join_bar')}</span><select bind:value={c.join_bar}>{#each ['top', 'bottom', 'hidden'] as f (f)}<option>{f}</option>{/each}</select></label>
      </div>
      <label class="field"><span>{t('themes.radius')} ({c.radius}px)</span><input type="range" min="0" max="48" bind:value={c.radius} /></label>
      <label class="field"><span>{t('themes.logo')}</span>
        <div class="row"><input type="file" accept="image/*" onchange={(e) => upload(e, (u) => (c.logo = u))} />
          <select bind:value={c.logo_position} aria-label={t('themes.logo_position')}>{#each ['top-right', 'top-left', 'bottom-right', 'bottom-left'] as p (p)}<option>{p}</option>{/each}</select>
        </div>
      </label>
      <label class="switch"><input type="checkbox" bind:checked={c.dark} /> {t('themes.dark')}</label>
      {#if can('theme:shared') && !editing.id}<label class="switch"><input type="checkbox" bind:checked={editing.shared} /> {t('themes.shared')}</label>{/if}
      <div class="row">
        <button class="btn" onclick={() => (editing = null)}>{t('common.cancel')}</button>
        <button class="btn primary" onclick={save} disabled={busy}>{t('common.save')}</button>
      </div>
    </div>
    <div class="pv">
      <SlideView slide={sampleSlide} theme={c} results={sampleResults('multiple_choice', sample.config)} mode="preview" code="482913" host={session.info?.join_host || location.host} participants={36} />
    </div>
  </section>
{/if}

{#if custom.length}
  <h2>{t('themes.custom')}</h2>
  <ul class="grid">
    {#each custom as th (th.id)}
      <li class="card tcard">
        <Thumb slide={sampleSlide} theme={th.config} results={sampleResults('multiple_choice', sample.config)}  showJoinBar={false} />
        <div class="row tb"><strong>{th.name}</strong><span class="spacer"></span>
          <button class="btn sm" onclick={() => startFrom(th)}><Icon name="edit" size={14} /> {t('common.edit')}</button>
          <button class="btn sm ghost icon" onclick={() => remove(th)} aria-label="{t('common.delete')}: {th.name}"><Icon name="trash" size={14} /></button>
        </div>
      </li>
    {/each}
  </ul>
{/if}

<h2>{t('themes.builtin')} ({builtins.length})</h2>
<ul class="grid">
  {#each builtins as th (th.id)}
    <li class="card tcard">
      <Thumb slide={sampleSlide} theme={th.config} results={sampleResults('multiple_choice', sample.config)}  showJoinBar={false} />
      <div class="row tb"><strong>{th.name}</strong><span class="spacer"></span>
        <button class="btn sm" onclick={() => startFrom(th)}><Icon name="copy" size={14} /> {t('themes.use')}</button>
      </div>
    </li>
  {/each}
</ul>

<style>
  h2 { margin: 28px 0 12px; font-size: 19px; }
  .grid { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 14px; }
  .tcard { overflow: hidden; }
  .tb { padding: 10px 12px; }
  .designer { display: grid; grid-template-columns: 380px 1fr; gap: 20px; padding: 18px; margin-bottom: 20px; }
  .form { display: flex; flex-direction: column; gap: 6px; max-height: 75vh; overflow: auto; padding-right: 6px; }
  .pv { position: sticky; top: 80px; align-self: start; border-radius: 12px; overflow: hidden; box-shadow: var(--shadow); }
  fieldset { border: 0; padding: 0; margin: 0 0 10px; display: flex; flex-direction: column; gap: 8px; }
  .colors { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
  .color { display: flex; align-items: center; gap: 8px; font-size: 14px; }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
  .contrast { display: flex; align-items: center; gap: 6px; font-size: 13px; color: var(--ok); margin: 4px 0 10px; }
  .contrast.bad { color: var(--danger); font-weight: 600; }
  input[type='range'] { width: 100%; }
  @media (max-width: 900px) { .designer { grid-template-columns: 1fr; } .pv { position: static; } }
</style>
