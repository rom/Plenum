<script lang="ts">
  import type { FieldKind, FormField, Slide } from '../lib/types';
  import { fieldKinds, localID, move, newField, parseNumber } from '../lib/slides';
  import { t, tIn } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // Editor for the fields of a form slide. Mutates slide.fields and calls
  // changed() so the editor autosaves.
  let { slide, changed, lang = '' }: { slide: Slide; changed: () => void; lang?: string } = $props();

  let addKind = $state<FieldKind>('short_text');
  const fields = $derived(slide.fields ?? []);
  // New fields' default texts reach the audience: in the presentation's language.
  const tr = (k: string) => tIn(lang, k);

  function update(i: number, patch: Partial<FormField>) {
    const next = [...fields];
    next[i] = { ...next[i], ...patch };
    slide.fields = next;
    changed();
  }
  function setKind(i: number, kind: FieldKind) {
    const f = fields[i];
    const fresh = newField(kind, tr);
    update(i, { kind, options: fresh.options && f.options?.length ? f.options : fresh.options, max_length: undefined, min: undefined, max: undefined });
  }
  function add() {
    slide.fields = [...fields, newField(addKind, tr)];
    changed();
    queueMicrotask(() => document.querySelectorAll<HTMLInputElement>('.ff-label')[fields.length]?.select());
  }
  function remove(i: number) {
    slide.fields = fields.filter((_, k) => k !== i);
    changed();
  }
  function reorder(i: number, d: number) {
    slide.fields = move(fields, i, i + d);
    changed();
  }
  function setOption(i: number, j: number, label: string) {
    update(i, { options: (fields[i].options ?? []).map((o, k) => (k === j ? { ...o, label } : o)) });
  }
  function addOption(i: number) {
    const o = fields[i].options ?? [];
    update(i, { options: [...o, { id: localID('o'), label: `${tr('editor.option')} ${o.length + 1}` }] });
  }
  function removeOption(i: number, j: number) {
    update(i, { options: (fields[i].options ?? []).filter((_, k) => k !== j) });
  }
  const val = (e: Event) => (e.currentTarget as HTMLInputElement).value;
</script>

<fieldset class="ffe">
  <legend>{t('editor.fields')}</legend>
  {#each fields as f, i (f.id)}
    <div class="fcard">
      <div class="top">
        <span class="num">{i + 1}</span>
        <label class="sr-only" for="ffl-{f.id}">{t('editor.fieldLabel')} {i + 1}</label>
        <input id="ffl-{f.id}" class="ff-label" value={f.label} maxlength="200" oninput={(e) => update(i, { label: val(e) })} />
        <button class="btn sm ghost icon" aria-label={t('editor.moveUp')} disabled={i === 0} onclick={() => reorder(i, -1)}><Icon name="chevron-up" size={16} /></button>
        <button class="btn sm ghost icon" aria-label={t('editor.moveDown')} disabled={i === fields.length - 1} onclick={() => reorder(i, 1)}><Icon name="chevron-down" size={16} /></button>
        <button class="btn sm ghost icon" aria-label="{t('editor.remove')} {f.label}" onclick={() => remove(i)}><Icon name="x" size={16} /></button>
      </div>
      <div class="grid2">
        <label class="field"><span>{t('editor.fieldKind')}</span>
          <select value={f.kind} onchange={(e) => setKind(i, (e.currentTarget as HTMLSelectElement).value as FieldKind)}>
            {#each fieldKinds as k (k)}<option value={k}>{t('fieldKind.' + k)}</option>{/each}
          </select>
        </label>
        <label class="check req"><input type="checkbox" checked={!!f.required} onchange={(e) => update(i, { required: (e.currentTarget as HTMLInputElement).checked })} />{t('editor.fieldRequired')}</label>
      </div>
      <label class="field"><span>{t('editor.fieldHelp')} <small class="muted">({t('common.optional')})</small></span><input value={f.help ?? ''} maxlength="300" oninput={(e) => update(i, { help: val(e) })} /></label>
      {#if f.kind === 'single_choice' || f.kind === 'multi_choice'}
        <div class="opts">
          {#each f.options ?? [] as o, j (o.id)}
            <div class="opt">
              <label class="sr-only" for="ffo-{o.id}">{t('editor.option')} {j + 1}</label>
              <input id="ffo-{o.id}" value={o.label} maxlength="200" oninput={(e) => setOption(i, j, val(e))} />
              <button class="btn sm ghost icon" aria-label="{t('editor.remove')} {o.label}" disabled={(f.options?.length ?? 0) <= 2} onclick={() => removeOption(i, j)}><Icon name="x" size={16} /></button>
            </div>
          {/each}
          <button class="btn sm" disabled={(f.options?.length ?? 0) >= 20} onclick={() => addOption(i)}><Icon name="plus" size={16} />{t('editor.addOption')}</button>
        </div>
      {:else if f.kind === 'short_text' || f.kind === 'long_text'}
        <label class="field small"><span>{t('editor.maxLength')}</span>
          <input type="number" min="1" max={f.kind === 'short_text' ? 500 : 2000} value={f.max_length ?? (f.kind === 'short_text' ? 200 : 1000)} oninput={(e) => update(i, { max_length: parseNumber(val(e)) })} />
        </label>
      {:else if f.kind === 'number'}
        <div class="grid2">
          <label class="field"><span>{t('editor.minValue')}</span><input type="number" step="any" value={f.min ?? ''} oninput={(e) => update(i, { min: parseNumber(val(e)) })} /></label>
          <label class="field"><span>{t('editor.maxValue')}</span><input type="number" step="any" value={f.max ?? ''} oninput={(e) => update(i, { max: parseNumber(val(e)) })} /></label>
        </div>
      {/if}
    </div>
  {/each}
  <div class="addrow">
    <label class="sr-only" for="ff-add-kind">{t('editor.fieldKind')}</label>
    <select id="ff-add-kind" bind:value={addKind}>
      {#each fieldKinds as k (k)}<option value={k}>{t('fieldKind.' + k)}</option>{/each}
    </select>
    <button class="btn sm" disabled={fields.length >= 30} onclick={add}><Icon name="plus" size={16} />{t('editor.addField')}</button>
  </div>
</fieldset>

<style>
  .ffe { border: 0; padding: 0; margin: 0 0 1rem; display: grid; gap: 0.6rem; }
  legend { font-weight: 650; font-size: 0.92rem; margin-bottom: 0.4rem; padding: 0; }
  .fcard { border: 1.5px solid var(--border); border-radius: var(--radius); padding: 0.6rem; display: grid; gap: 0.2rem; }
  .top { display: flex; align-items: center; gap: 0.25rem; margin-bottom: 0.4rem; }
  .top input { flex: 1; min-width: 0; font-weight: 650; min-height: 40px; }
  .num { font-weight: 800; color: var(--muted); width: 1.3rem; text-align: center; font-size: 0.85rem; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 0.7rem; align-items: end; }
  .req { margin-bottom: 1rem; }
  .small input { max-width: 120px; }
  .opts { display: grid; gap: 0.3rem; margin-bottom: 0.6rem; }
  .opt { display: flex; gap: 0.25rem; align-items: center; }
  .opt input { flex: 1; min-height: 38px; }
  .opts > .btn { justify-self: start; }
  .addrow { display: flex; gap: 0.4rem; align-items: center; }
  .addrow select { flex: 1; }
</style>
