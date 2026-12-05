<script lang="ts">
  import { tick } from 'svelte';
  import Modal from './Modal.svelte';
  import { asks, cancelAsk } from '../state/ask.svelte';
  import { t } from '../state/i18n.svelte';

  let open = $state(false);
  let value = $state('');
  let cancelBtn: HTMLButtonElement | undefined = $state();
  let okBtn: HTMLButtonElement | undefined = $state();
  let input: HTMLInputElement | undefined = $state();

  const cur = $derived(asks.current);

  $effect(() => {
    const c = asks.current;
    if (!c) {
      open = false;
      return;
    }
    value = c.text?.value ?? '';
    open = true;
    tick().then(() => {
      (c.text ? input : c.opts.danger ? cancelBtn : okBtn)?.focus();
      if (c.text && value) input?.select();
    });
  });

  // Closing by Escape, the backdrop or the close button cancels.
  $effect(() => {
    if (!open) cancelAsk();
  });

  function confirm(e?: Event) {
    e?.preventDefault();
    const c = asks.current;
    if (!c) return;
    if (c.text && !value.trim()) {
      input?.focus();
      return;
    }
    c.resolve(c.text ? value : true);
  }
</script>

<Modal bind:open title={cur?.opts.title ?? t('common.confirm')} id="ask-title">
  {#if cur}
    <form id="ask-form" class="stack" onsubmit={confirm}>
      <p class="msg" id="ask-msg">{cur.message}</p>
      {#if cur.text}
        <label class="field">
          <span>{cur.text.label}</span>
          <input bind:this={input} bind:value required aria-describedby="ask-msg" autocomplete="off" />
        </label>
      {/if}
    </form>
  {/if}
  {#snippet footer()}
    <button bind:this={cancelBtn} class="btn" type="button" onclick={cancelAsk}>{t('common.cancel')}</button>
    <button bind:this={okBtn} class="btn {cur?.opts.danger ? 'danger' : 'primary'}" type="submit" form="ask-form">
      {cur?.opts.confirm ?? (cur?.opts.danger ? t('common.delete') : t('common.continue'))}
    </button>
  {/snippet}
</Modal>

<style>
  .msg { margin: 0; white-space: pre-line; overflow-wrap: anywhere; }
</style>
