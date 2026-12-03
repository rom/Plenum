<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import { t } from '../state/i18n.svelte';

  let { open = $bindable(false), title, wide = false, id = 'dlg-title', children, footer }: { open?: boolean; title: string; wide?: boolean; id?: string; children: Snippet; footer?: Snippet } = $props();
  let dlg: HTMLDialogElement | undefined = $state();

  $effect(() => {
    if (!dlg) return;
    if (open && !dlg.open) dlg.showModal();
    if (!open && dlg.open) dlg.close();
  });
</script>

<dialog bind:this={dlg} class:wide onclose={() => (open = false)} aria-labelledby={id} onclick={(e) => e.target === dlg && (open = false)}>
  {#if open}
    <div class="inner">
      <header>
        <h2 {id}>{title}</h2>
        <button class="btn ghost icon" type="button" aria-label={t('common.close')} onclick={() => (open = false)}><Icon name="x" /></button>
      </header>
      <div class="content">{@render children()}</div>
      {#if footer}<footer>{@render footer()}</footer>{/if}
    </div>
  {/if}
</dialog>

<style>
  dialog { border: 0; padding: 0; border-radius: var(--radius-lg); background: var(--surface); color: var(--text); box-shadow: var(--shadow-lg); width: min(560px, 100vw - 1.5rem); max-height: min(90dvh, 900px); }
  dialog.wide { width: min(960px, 100vw - 1.5rem); }
  dialog::backdrop { background: rgb(10 10 30 / 0.45); backdrop-filter: blur(3px); }
  dialog[open] { animation: rise 0.25s var(--ease); }
  .inner { display: grid; grid-template-rows: auto 1fr auto; max-height: inherit; }
  header { display: flex; align-items: center; justify-content: space-between; padding: 1rem 1rem 0.5rem 1.4rem; }
  header h2 { margin: 0; font-size: 1.25rem; }
  .content { padding: 0.5rem 1.4rem 1.2rem; overflow: auto; }
  footer { display: flex; justify-content: flex-end; gap: 0.6rem; padding: 0.9rem 1.4rem; border-top: 1px solid var(--border); }
</style>
