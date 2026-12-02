<script lang="ts">
  // Settings panel for one slide. Mutates `config` in place; the parent autosaves.
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n.svelte';
  import { request, ApiError } from '../lib/api';
  import { toast } from '../lib/toast.svelte';

  let { type, config = $bindable(), onchange }: { type: string; config: any; onchange: () => void } = $props();

  const ch = () => onchange();
  function list(key: string) {
    if (!Array.isArray(config[key])) config[key] = [];
    return config[key];
  }
  function add(key: string, item: any) {
    list(key).push(item);
    ch();
  }
  function removeAt(key: string, i: number) {
    config[key].splice(i, 1);
    ch();
  }
  function move(key: string, i: number, d: number) {
    const a = config[key];
    const j = i + d;
    if (j < 0 || j >= a.length) return;
    [a[i], a[j]] = [a[j], a[i]];
    ch();
  }
  async function upload(e: Event, set: (url: string) => void) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    const fd = new FormData();
    fd.append('file', f);
    try {
      const a = await request('POST', '/api/v1/assets', { raw: fd });
      set(a.url);
      ch();
    } catch (err) {
      toast((err as ApiError).message, 'error');
    }
  }
  const optKey = $derived(type === 'scales' ? 'statements' : type === 'ranking' ? 'items' : 'options');
  const hasOptions = $derived(['multiple_choice', 'quiz', 'scales', 'ranking'].includes(type));
  const labelKey = $derived(type === 'scales' ? 'editor.statement_n' : type === 'ranking' ? 'editor.item_n' : 'editor.option_n');
  const addKey = $derived(type === 'scales' ? 'editor.add_statement' : type === 'ranking' ? 'editor.add_item' : 'editor.add_option');
  const listTitle = $derived(type === 'scales' ? 'editor.statements' : type === 'ranking' ? 'editor.items' : 'editor.options');
  const interactive = $derived(!['content', 'leaderboard'].includes(type));

  let wordsText = $state('');
  $effect(() => {
    if (type === 'content') wordsText = (config.words || []).map((w: any) => `${w.text}:${w.weight}`).join('\n');
  });
  function setWords(v: string) {
    config.words = v
      .split('\n')
      .map((l) => l.trim())
      .filter(Boolean)
      .slice(0, 200)
      .map((l) => {
        const i = l.lastIndexOf(':');
        const w = i > 0 ? parseInt(l.slice(i + 1), 10) : NaN;
        return isNaN(w) ? { text: l.slice(0, 60), weight: 1 } : { text: l.slice(0, i).trim().slice(0, 60), weight: Math.max(0, w) };
      });
    ch();
  }
</script>

<div class="ed">
  <label class="field">
    <span>{type === 'content' ? t('editor.heading') : t('editor.question')}</span>
    <textarea class="title" rows="2" bind:value={config.title} oninput={ch} maxlength="300" placeholder={t('editor.question_placeholder')} data-autofocus></textarea>
  </label>
  <label class="field">
    <span>{t('editor.description')} <em>({t('common.optional')})</em></span>
    <input bind:value={config.description} oninput={ch} maxlength="2000" />
  </label>

  {#if hasOptions}
    <fieldset>
      <legend class="field-label">{t(listTitle)}</legend>
      <ol class="opts">
        {#each list(optKey) as o, i (i)}
          <li>
            {#if type === 'quiz'}
              <label class="correct" title={t('editor.correct')}>
                <input type="checkbox" bind:checked={o.correct} onchange={ch} />
                <span class="sr-only">{t('editor.correct')}: {o.label}</span>
                <Icon name="check" size={16} stroke={3} />
              </label>
            {:else}
              <span class="dot" style="background: var(--c{i % 8}, #888)"></span>
            {/if}
            <input bind:value={o.label} oninput={ch} maxlength="200" placeholder={t(labelKey, { n: i + 1 })} aria-label={t(labelKey, { n: i + 1 })} />
            <button class="btn ghost icon sm" onclick={() => move(optKey, i, -1)} disabled={i === 0} aria-label={t('editor.move_up')}><Icon name="chevron-up" size={16} /></button>
            <button class="btn ghost icon sm" onclick={() => move(optKey, i, 1)} disabled={i === config[optKey].length - 1} aria-label={t('editor.move_down')}><Icon name="chevron-down" size={16} /></button>
            <button class="btn ghost icon sm" onclick={() => removeAt(optKey, i)} disabled={config[optKey].length <= (type === 'quiz' || type === 'ranking' ? 2 : 1)} aria-label={t('editor.remove')}><Icon name="x" size={16} /></button>
          </li>
        {/each}
      </ol>
      <button class="btn sm" onclick={() => add(optKey, { label: '' })} disabled={config[optKey]?.length >= (type === 'quiz' ? 10 : type === 'scales' || type === 'ranking' ? 20 : 30)}>
        <Icon name="plus" size={16} /> {t(addKey)}
      </button>
    </fieldset>
  {/if}

  {#if type === 'multiple_choice' || type === 'quiz'}
    <div class="field">
      <span class="field-label">{t('editor.chart')}</span>
      <div class="seg" role="radiogroup" aria-label={t('editor.chart')}>
        {#each ['bars', 'columns', 'donut', 'pie', 'dots'] as c (c)}
          <button role="radio" aria-checked={(config.chart || 'bars') === c} class:on={(config.chart || 'bars') === c} onclick={() => { config.chart = c; ch(); }}>{t('editor.chart_' + c)}</button>
        {/each}
      </div>
    </div>
  {/if}
  {#if type === 'multiple_choice'}
    <label class="switch"><input type="checkbox" bind:checked={config.multiple} onchange={() => { config.max_choices = config.multiple ? config.options.length : 0; ch(); }} /> {t('editor.multiple')}</label>
  {/if}
  {#if type === 'quiz'}
    <div class="two">
      <label class="field"><span>{t('editor.time_limit')}</span><input type="number" min="5" max="3600" bind:value={config.time_limit} oninput={ch} /></label>
      <label class="field"><span>{t('editor.points')}</span><input type="number" min="0" max="100000" step="100" bind:value={config.points} oninput={ch} /></label>
    </div>
    <label class="switch"><input type="checkbox" bind:checked={config.speed_bonus} onchange={ch} /> {t('editor.speed_bonus')}</label>
  {/if}
  {#if type === 'word_cloud' || type === 'open_ended'}
    <div class="field">
      <span class="field-label">{t('editor.display')}</span>
      <div class="seg" role="radiogroup" aria-label={t('editor.display')}>
        {#each type === 'word_cloud' ? ['cloud', 'tags', 'bubbles'] : ['wall', 'list', 'ticker'] as d (d)}
          <button role="radio" aria-checked={config.display === d} class:on={config.display === d} onclick={() => { config.display = d; ch(); }}>{t('editor.display_' + d)}</button>
        {/each}
      </div>
    </div>
    <div class="two">
      <label class="field"><span>{t('editor.max_entries')}</span><input type="number" min="1" max="10" bind:value={config.max_entries} oninput={ch} /></label>
      {#if type === 'word_cloud'}<label class="field"><span>{t('editor.max_words')}</span><input type="number" min="1" max="10" bind:value={config.max_words} oninput={ch} /></label>{/if}
    </div>
  {/if}
  {#if type === 'scales'}
    <div class="two">
      <label class="field"><span>{t('editor.min')}</span><input type="number" min="-10" max="99" bind:value={config.min} oninput={ch} /></label>
      <label class="field"><span>{t('editor.max')}</span><input type="number" min="-9" max="100" bind:value={config.max} oninput={ch} /></label>
    </div>
    <div class="two">
      <label class="field"><span>{t('editor.min_label')}</span><input bind:value={config.min_label} oninput={ch} maxlength="60" /></label>
      <label class="field"><span>{t('editor.max_label')}</span><input bind:value={config.max_label} oninput={ch} maxlength="60" /></label>
    </div>
  {/if}
  {#if type === 'qa'}
    <label class="switch"><input type="checkbox" bind:checked={config.moderation} onchange={ch} /> {t('editor.moderation')}</label>
    <label class="switch"><input type="checkbox" bind:checked={config.allow_upvotes} onchange={ch} /> {t('editor.allow_upvotes')}</label>
  {/if}
  {#if type === 'form'}
    <fieldset>
      <legend class="field-label">{t('editor.fields')}</legend>
      {#each list('fields') as f, i (i)}
        <div class="fieldbox">
          <div class="row">
            <input bind:value={f.label} oninput={ch} placeholder={t('editor.field_n', { n: i + 1 })} aria-label={t('editor.field_n', { n: i + 1 })} maxlength="200" />
            <button class="btn ghost icon sm" onclick={() => removeAt('fields', i)} disabled={config.fields.length <= 1} aria-label={t('editor.remove')}><Icon name="x" size={16} /></button>
          </div>
          <div class="row">
            <select bind:value={f.kind} onchange={ch} aria-label={t('editor.field_kind')}>
              {#each ['text', 'textarea', 'number', 'email', 'select', 'radio', 'checkbox'] as k (k)}<option value={k}>{t('field.' + k)}</option>{/each}
            </select>
            <label class="switch"><input type="checkbox" bind:checked={f.required} onchange={ch} /> {t('common.required')}</label>
          </div>
          {#if ['select', 'radio', 'checkbox'].includes(f.kind)}
            <textarea rows="3" aria-label={t('editor.field_options')} placeholder={t('editor.field_options')} value={(f.options || []).join('\n')} oninput={(e) => { f.options = (e.currentTarget as HTMLTextAreaElement).value.split('\n').map((s) => s.trim()).filter(Boolean).slice(0, 50); ch(); }}></textarea>
          {/if}
        </div>
      {/each}
      <button class="btn sm" onclick={() => add('fields', { label: '', kind: 'text' })} disabled={config.fields?.length >= 30}><Icon name="plus" size={16} /> {t('editor.add_field')}</button>
    </fieldset>
  {/if}
  {#if type === 'content'}
    <label class="field"><span>{t('editor.body')}</span><textarea rows="3" bind:value={config.body} oninput={ch} maxlength="10000"></textarea></label>
    <label class="field"><span>{t('editor.bullets')}</span>
      <textarea rows="4" value={(config.bullets || []).join('\n')} oninput={(e) => { config.bullets = (e.currentTarget as HTMLTextAreaElement).value.split('\n').filter((s) => s.trim()).slice(0, 20); ch(); }}></textarea>
    </label>
    <label class="field"><span>{t('editor.content_words')}</span><textarea rows="3" value={wordsText} onchange={(e) => setWords((e.currentTarget as HTMLTextAreaElement).value)}></textarea></label>
    <div class="two">
      <label class="field"><span>{t('editor.align')}</span>
        <select bind:value={config.align} onchange={ch}><option value="">—</option><option value="left">←</option><option value="center">↔</option></select>
      </label>
      <label class="field"><span>{t('editor.size')}</span>
        <select bind:value={config.size} onchange={ch}>{#each ['normal', 'large', 'huge'] as s (s)}<option value={s}>{t('editor.size_' + s)}</option>{/each}</select>
      </label>
    </div>
  {/if}

  <details>
    <summary>{t('editor.image')} & {t('editor.video').split(' ')[0]}</summary>
    <label class="field"><span>{t('editor.image_url')}</span>
      <div class="row"><input bind:value={config.image} oninput={ch} placeholder="https://…" /><label class="btn sm"><Icon name="upload" size={16} /><span class="sr-only">{t('common.upload')}</span><input type="file" accept="image/*" class="sr-only" onchange={(e) => upload(e, (u) => (config.image = u))} /></label></div>
    </label>
    {#if config.image}
      <label class="field"><span>{t('editor.layout')}</span>
        <select bind:value={config.layout} onchange={ch}>{#each ['default', 'image-left', 'image-right', 'image-full'] as l (l)}<option value={l}>{t('editor.layout_' + l)}</option>{/each}</select>
      </label>
    {/if}
    <label class="field"><span>{t('editor.video')}</span><input bind:value={config.video} oninput={ch} placeholder="https://youtu.be/…" /></label>
  </details>

  {#if interactive}
    <details open>
      <summary>{t('common.settings')}</summary>
      <label class="switch"><input type="checkbox" bind:checked={config.hide_results_until_reveal} onchange={ch} /> {t('editor.hide_until_reveal')}</label>
      <label class="switch"><input type="checkbox" bind:checked={config.show_results_to_audience} onchange={ch} /> {t('editor.show_results_audience')}</label>
      {#if !['quiz', 'word_cloud', 'open_ended', 'qa'].includes(type)}
        <label class="switch"><input type="checkbox" bind:checked={config.allow_change} onchange={ch} /> {t('editor.allow_change')}</label>
      {/if}
    </details>
  {/if}
  <label class="field"><span>{t('editor.notes')}</span><textarea rows="3" bind:value={config.notes} oninput={ch} maxlength="10000"></textarea></label>
</div>

<style>
  .ed { display: flex; flex-direction: column; gap: 4px; }
  .title { font-size: 18px; font-weight: 650; min-height: 60px; }
  em { font-weight: 400; color: var(--ink-3); font-style: normal; }
  fieldset { border: 0; padding: 0; margin: 0 0 14px; }
  .opts { list-style: none; padding: 0; margin: 0 0 8px; display: flex; flex-direction: column; gap: 6px; }
  .opts li { display: flex; align-items: center; gap: 4px; }
  .opts input { flex: 1; min-height: 40px; }
  .dot { width: 12px; height: 12px; border-radius: 50%; flex: none; margin-right: 6px; }
  .correct { position: relative; width: 32px; height: 32px; border-radius: 50%; border: 2px solid var(--line-2); display: grid; place-items: center; color: transparent; cursor: pointer; flex: none; margin-right: 4px; }
  .correct:has(input:checked) { background: var(--ok); border-color: var(--ok); color: #fff; }
  .correct:focus-within { outline: 3px solid var(--focus); outline-offset: 2px; }
  .correct input { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .seg { display: flex; flex-wrap: wrap; gap: 4px; background: var(--surface-2); padding: 4px; border-radius: 12px; }
  .seg button { flex: 1; min-height: 36px; border: 0; border-radius: 9px; background: transparent; font: 600 13px var(--font); color: var(--ink-2); cursor: pointer; padding: 0 8px; }
  .seg button.on { background: var(--surface); color: var(--brand); box-shadow: var(--shadow-sm); }
  details { border-top: 1px solid var(--line); padding: 10px 0; }
  summary { cursor: pointer; font-weight: 650; font-size: 14px; color: var(--ink-2); min-height: 32px; display: flex; align-items: center; }
  .fieldbox { border: 1px solid var(--line); border-radius: 12px; padding: 10px; margin-bottom: 8px; display: flex; flex-direction: column; gap: 6px; }
  .fieldbox select { width: auto; }
</style>
