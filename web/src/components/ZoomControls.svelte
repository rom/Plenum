<script lang="ts">
  import Icon from './Icon.svelte';

  // − / current % / + / reset, used for the big screen zoom (console,
  // phone remote, the screen itself) and the participant's text size. The
  // value is a live region, so screen readers hear the new zoom.
  let {
    zoom,
    min,
    max,
    label,
    inLabel,
    outLabel,
    resetLabel,
    nowLabel,
    canReset = true,
    disabled = false,
    id = '',
    onstep,
    onreset,
  }: {
    zoom: number;
    min: number;
    max: number;
    /** Name of the group (visible when id is set, else aria-label). */
    label: string;
    inLabel: string;
    outLabel: string;
    resetLabel: string;
    /** Spoken text of the value, e.g. "Text size 125 %". */
    nowLabel: string;
    canReset?: boolean;
    disabled?: boolean;
    /** With an id, the label is shown as text before the buttons. */
    id?: string;
    onstep: (dir: 1 | -1) => void;
    onreset: () => void;
  } = $props();
</script>

<div class="zoomctl" role="group" aria-label={id ? undefined : label} aria-labelledby={id ? id + '-l' : undefined}>
  {#if id}<span class="zl" id="{id}-l">{label}</span>{/if}
  <span class="zb">
    <button type="button" class="btn sm icon" aria-label={outLabel} disabled={disabled || zoom <= min} onclick={() => onstep(-1)}><Icon name="minus" size={16} /></button>
    <output aria-live="polite" aria-atomic="true"><span aria-hidden="true">{zoom} %</span><span class="sr-only">{nowLabel}</span></output>
    <button type="button" class="btn sm icon" aria-label={inLabel} disabled={disabled || zoom >= max} onclick={() => onstep(1)}><Icon name="plus" size={16} /></button>
    <button type="button" class="btn sm icon" aria-label={resetLabel} title={resetLabel} disabled={disabled || !canReset} onclick={onreset}><Icon name="reset" size={16} /></button>
  </span>
</div>

<style>
  .zoomctl { display: flex; align-items: center; gap: 0.4rem; font-weight: 650; font-size: 0.9rem; flex-wrap: wrap; }
  .zl { flex: 1 1 auto; }
  .zb { display: flex; align-items: center; gap: 0.4rem; }
  output { min-width: 3.6em; text-align: center; font-variant-numeric: tabular-nums; font-weight: 800; }
  .btn { min-width: 44px; min-height: 44px; justify-content: center; }
</style>
