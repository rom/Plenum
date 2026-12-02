<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n.svelte';
  let { open = $bindable(false), title, wide = false, children, footer }: { open?: boolean; title: string; wide?: boolean; children: Snippet; footer?: Snippet } = $props();
  let dlg: HTMLDialogElement | undefined = $state();
  $effect(() => {
    if (!dlg) return;
    if (open && !dlg.open) dlg.showModal();
    if (!open && dlg.open) dlg.close();
  });
</script>

<dialog bind:this={dlg} class:wide onclose={() => (open = false)} aria-labelledby="dlg-title">
  {#if open}
    <header>
      <h2 id="dlg-title">{title}</h2>
      <button class="btn ghost icon sm" onclick={() => (open = false)} aria-label={t('common.close')}><Icon name="x" /></button>
    </header>
    <div class="content">{@render children()}</div>
    {#if footer}<footer>{@render footer()}</footer>{/if}
  {/if}
</dialog>

<style>
  dialog {
    border: none;
    border-radius: 20px;
    padding: 0;
    width: min(94vw, 520px);
    max-height: 90vh;
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow-lg);
    overflow: hidden;
  }
  dialog.wide {
    width: min(96vw, 860px);
  }
  dialog[open] {
    display: flex;
    flex-direction: column;
    animation: pop 0.25s var(--spring);
  }
  dialog::backdrop {
    background: rgba(15, 12, 40, 0.55);
    backdrop-filter: blur(3px);
  }
  @keyframes pop {
    from {
      transform: scale(0.94);
      opacity: 0;
    }
  }
  header {
    display: flex;
    align-items: center;
    padding: 18px 20px 6px 24px;
  }
  h2 {
    flex: 1;
    margin: 0;
    font-size: 20px;
  }
  .content {
    padding: 12px 24px 20px;
    overflow: auto;
  }
  footer {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    padding: 14px 24px;
    border-top: 1px solid var(--line);
    background: var(--surface-2);
  }
</style>
