<script lang="ts">
  import type { RehearsalMode } from '../lib/types';
  import { audienceLang, audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();
  const audience = audienceLang();

  // A persistent "Rehearsal" / "Demo" banner. On the phone it also says that
  // answers are not kept; on the big screen it stays visible to the room.
  let { mode, variant = 'console' }: { mode: RehearsalMode; variant?: 'console' | 'screen' | 'phone' } = $props();
  const label = $derived(mode === 'demo' ? ta('rehearsal.badgeDemo') : ta('rehearsal.badge'));
</script>

<div class="rb {variant} {mode}" role="note" lang={audience()}>
  <span class="badge"><Icon name="sparkles" size={variant === 'screen' ? 22 : 16} />{label}</span>
  {#if variant === 'phone'}
    <span class="txt">{mode === 'demo' ? ta('rehearsal.phoneDemo') : ta('rehearsal.phone')}</span>
  {:else if variant === 'screen'}
    <span class="txt">{ta('rehearsal.screen')}</span>
  {/if}
</div>

<style>
  .rb { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; font-weight: 700; }
  .badge { display: inline-flex; align-items: center; gap: 0.35rem; padding: 0.2rem 0.65rem; border-radius: 999px; background: #7a2e00; color: #fff; letter-spacing: 0.06em; text-transform: uppercase; font-size: 0.85rem; }
  .demo .badge { background: #3d2a8c; }
  .phone { padding: 0.55rem 1rem; background: #fff4e5; color: #3b1d00; border-bottom: 2px solid #7a2e00; font-size: 0.95rem; }
  .phone.demo { background: #efeaff; color: #1f1452; border-bottom-color: #3d2a8c; }
  .screen { position: fixed; top: 0.8rem; right: 0.8rem; z-index: 60; padding: 0.4rem 0.6rem 0.4rem 0.4rem; border-radius: 999px; background: rgb(0 0 0 / 0.78); color: #fff; font-size: clamp(0.9rem, 1.4vw, 1.4rem); }
  .screen .badge { font-size: inherit; }
</style>
