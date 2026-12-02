<script lang="ts">
  import Icon from '../Icon.svelte';
  import { t } from '../../lib/i18n.svelte';
  let { options, multiple = false, max = 1, busy = false, onsubmit }: { options: { id: string; label: string; image?: string }[]; multiple?: boolean; max?: number; busy?: boolean; onsubmit: (p: any) => void } = $props();
  let picked: string[] = $state([]);
  function toggle(id: string) {
    if (!multiple) {
      // One tap = vote: the fastest possible path (DP-1).
      onsubmit({ choices: [id] });
      picked = [id];
      return;
    }
    picked = picked.includes(id) ? picked.filter((x) => x !== id) : picked.length < max ? [...picked, id] : picked;
  }
</script>

<p class="hint">{multiple ? t('aud.choose_up_to', { n: max }) : t('aud.choose_one')}</p>
<div class="opts" role={multiple ? 'group' : 'radiogroup'}>
  {#each options as o, i (o.id)}
    <button
      class="opt"
      class:on={picked.includes(o.id)}
      role={multiple ? 'checkbox' : 'radio'}
      aria-checked={picked.includes(o.id)}
      disabled={busy}
      onclick={() => toggle(o.id)}
      style="--c: var(--c{i % 8})"
    >
      <span class="mark">{#if picked.includes(o.id)}<Icon name="check" size={18} stroke={3} />{:else}{String.fromCharCode(65 + i)}{/if}</span>
      {#if o.image}<img src={o.image} alt="" />{/if}
      <span class="lab">{o.label || t('editor.option_n', { n: i + 1 })}</span>
    </button>
  {/each}
</div>
{#if multiple}
  <button class="btn primary lg submit" disabled={busy || picked.length === 0} onclick={() => onsubmit({ choices: picked })}>{busy ? t('aud.sending') : t('aud.submit')}</button>
{/if}

<style>
  .hint { margin: 0 0 10px; color: var(--p-muted); font-size: 14px; }
  .opts { display: flex; flex-direction: column; gap: 10px; }
  .opt {
    display: flex; align-items: center; gap: 14px; width: 100%; min-height: 60px; padding: 12px 16px;
    border-radius: 16px; border: 2px solid var(--p-line); background: var(--p-card); color: var(--p-text);
    font: 600 17px/1.3 var(--font); text-align: left; cursor: pointer;
    transition: transform 0.12s var(--ease), border-color 0.15s, background 0.15s;
  }
  .opt:active { transform: scale(0.98); }
  .opt.on { border-color: var(--c); background: color-mix(in srgb, var(--c) 14%, var(--p-card)); }
  .mark {
    flex: none; width: 34px; height: 34px; border-radius: 50%; display: grid; place-items: center;
    background: var(--c); color: #fff; font-weight: 800; font-size: 15px; text-shadow: 0 1px 2px rgba(0,0,0,.35);
  }
  img { width: 48px; height: 48px; border-radius: 10px; object-fit: cover; }
  .lab { flex: 1; overflow-wrap: anywhere; }
  .submit { width: 100%; margin-top: 16px; }
</style>
