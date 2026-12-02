<script lang="ts">
  import { t } from '../../lib/i18n.svelte';
  let { statements, min, max, minLabel = '', maxLabel = '', busy = false, onsubmit }: { statements: { id: string; label: string }[]; min: number; max: number; minLabel?: string; maxLabel?: string; busy?: boolean; onsubmit: (p: any) => void } = $props();
  let ratings: Record<string, number> = $state({});
  const values = $derived(Array.from({ length: max - min + 1 }, (_, i) => min + i));
  const complete = $derived(statements.every((s) => ratings[s.id] !== undefined));
</script>

<div class="scales">
  {#each statements as s, i (s.id)}
    <fieldset>
      <legend>{s.label || t('editor.statement_n', { n: i + 1 })}</legend>
      <div class="vals" style="--n:{values.length}">
        {#each values as v (v)}
          <label class:on={ratings[s.id] === v}>
            <input type="radio" name={'s-' + s.id} value={v} checked={ratings[s.id] === v} onchange={() => (ratings[s.id] = v)} disabled={busy} />
            <span>{v}</span>
          </label>
        {/each}
      </div>
      <div class="ends" aria-hidden="true"><span>{minLabel}</span><span>{maxLabel}</span></div>
    </fieldset>
  {/each}
  <button class="btn primary lg" disabled={busy || !complete} onclick={() => onsubmit({ ratings })}>{busy ? t('aud.sending') : t('aud.submit')}</button>
</div>

<style>
  .scales { display: flex; flex-direction: column; gap: 18px; }
  fieldset { border: 0; padding: 0; margin: 0; }
  legend { font-weight: 700; margin-bottom: 8px; font-size: 17px; }
  .vals { display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); gap: 4px; }
  label {
    position: relative; display: grid; place-items: center; min-height: 48px; border-radius: 12px;
    border: 2px solid var(--p-line); background: var(--p-card); font-weight: 700; cursor: pointer; font-size: 16px;
  }
  label.on { background: var(--t-primary); border-color: var(--t-primary); color: var(--t-on-primary); }
  label:focus-within { outline: 3px solid var(--focus); outline-offset: 2px; }
  input { position: absolute; opacity: 0; inset: 0; cursor: pointer; }
  .ends { display: flex; justify-content: space-between; font-size: 13px; color: var(--p-muted); margin-top: 4px; }
</style>
