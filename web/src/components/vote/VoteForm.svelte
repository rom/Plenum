<script lang="ts">
  import { t } from '../../lib/i18n.svelte';
  interface F { id: string; label: string; kind: string; required?: boolean; options?: string[]; help?: string }
  let { fields, busy = false, onsubmit }: { fields: F[]; busy?: boolean; onsubmit: (p: any) => void } = $props();
  let values: Record<string, string> = $state({});
  let multi: Record<string, string[]> = $state({});
  let error = $state('');
  function submit(e: SubmitEvent) {
    e.preventDefault();
    const out: Record<string, string> = {};
    for (const f of fields) {
      let v = values[f.id] ?? '';
      if (f.kind === 'checkbox') v = f.options?.length ? (multi[f.id] || []).join('|') : values[f.id] === 'true' ? 'true' : 'false';
      if (f.required && (!v || v === 'false')) {
        error = t('aud.required_missing');
        document.getElementById('f-' + f.id)?.focus();
        return;
      }
      if (v) out[f.id] = v;
    }
    error = '';
    onsubmit({ fields: out });
  }
</script>

<form class="form" onsubmit={submit} novalidate>
  {#each fields as f (f.id)}
    <div class="fld">
      {#if f.kind === 'checkbox' && !f.options?.length}
        <label class="switch"><input id={'f-' + f.id} type="checkbox" checked={values[f.id] === 'true'} onchange={(e) => (values[f.id] = (e.currentTarget as HTMLInputElement).checked ? 'true' : 'false')} /> {f.label}{f.required ? ' *' : ''}</label>
      {:else if f.kind === 'checkbox' || f.kind === 'radio'}
        <fieldset id={'f-' + f.id} tabindex="-1">
          <legend>{f.label}{f.required ? ' *' : ''}</legend>
          {#each f.options || [] as o (o)}
            <label class="choice">
              {#if f.kind === 'radio'}
                <input type="radio" name={'r-' + f.id} value={o} checked={values[f.id] === o} onchange={() => (values[f.id] = o)} />
              {:else}
                <input type="checkbox" checked={(multi[f.id] || []).includes(o)} onchange={(e) => { const s = new Set(multi[f.id] || []); (e.currentTarget as HTMLInputElement).checked ? s.add(o) : s.delete(o); multi[f.id] = [...s]; }} />
              {/if}
              {o}
            </label>
          {/each}
        </fieldset>
      {:else}
        <label class="field" for={'f-' + f.id}><span>{f.label}{f.required ? ' *' : ''}</span></label>
        {#if f.kind === 'textarea'}
          <textarea id={'f-' + f.id} bind:value={values[f.id]} required={f.required} maxlength="1000"></textarea>
        {:else if f.kind === 'select'}
          <select id={'f-' + f.id} bind:value={values[f.id]} required={f.required}>
            <option value="">—</option>
            {#each f.options || [] as o (o)}<option value={o}>{o}</option>{/each}
          </select>
        {:else}
          <input id={'f-' + f.id} type={f.kind === 'number' ? 'number' : f.kind === 'email' ? 'email' : 'text'} bind:value={values[f.id]} required={f.required} maxlength="500" inputmode={f.kind === 'number' ? 'decimal' : undefined} autocomplete={f.kind === 'email' ? 'email' : 'off'} />
        {/if}
      {/if}
      {#if f.help}<p class="help">{f.help}</p>{/if}
    </div>
  {/each}
  {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  <button class="btn primary lg" type="submit" disabled={busy}>{busy ? t('aud.sending') : t('aud.submit')}</button>
</form>

<style>
  .form { display: flex; flex-direction: column; gap: 14px; }
  .fld :global(label.field) { margin: 0; }
  fieldset { border: 0; padding: 0; margin: 0; }
  legend { font-weight: 700; margin-bottom: 6px; }
  .choice { display: flex; align-items: center; gap: 10px; min-height: 44px; font-size: 16px; }
  .choice input { width: 22px; height: 22px; }
  .help { margin: 4px 0 0; font-size: 13px; color: var(--p-muted); }
</style>
