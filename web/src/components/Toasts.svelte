<script lang="ts">
  import { fly } from 'svelte/transition';
  import { toasts } from '../lib/toast.svelte';
  import Icon from './Icon.svelte';
</script>

<div class="toasts" role="status" aria-live="polite">
  {#each toasts as tt (tt.id)}
    <div class="toast {tt.kind}" in:fly={{ y: 20, duration: 250 }} out:fly={{ y: 10, duration: 200 }}>
      <Icon name={tt.kind === 'error' ? 'alert' : tt.kind === 'ok' ? 'check' : 'info'} size={18} />
      {tt.text}
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    bottom: max(16px, env(safe-area-inset-bottom));
    left: 50%;
    transform: translateX(-50%);
    display: flex;
    flex-direction: column;
    gap: 8px;
    z-index: 2000;
    width: min(92vw, 460px);
    pointer-events: none;
  }
  .toast {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 12px 16px;
    border-radius: 12px;
    background: #16133a;
    color: #fff;
    font-weight: 550;
    font-size: 15px;
    box-shadow: 0 10px 30px rgba(0, 0, 0, 0.25);
  }
  .toast.ok {
    background: #0b6b4a;
  }
  .toast.error {
    background: #a3122e;
  }
</style>
