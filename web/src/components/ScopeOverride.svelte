<script lang="ts">
  // A slide setting that can follow the presentation setting or override it
  // on this slide: "Uses the presentation setting: …" with "Override for
  // this slide", or the slide's own value with "Use presentation setting".
  import type { Snippet } from 'svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let { label, overridden, inherited, override, reset, count = 0, disabled = false, children }: {
    label: string;
    /** The slide has its own value. */
    overridden: boolean;
    /** What the presentation setting is, in words or emoji. */
    inherited: string;
    override: () => void;
    reset: () => void;
    /** Slides that override the setting (all of the presentation's slides). */
    count?: number;
    disabled?: boolean;
    children: Snippet;
  } = $props();

  const uid = 'ov' + Math.random().toString(36).slice(2, 8);
</script>

<div class="ovr" class:own={overridden} role="group" aria-labelledby="{uid}-l">
  <h3 class="olbl" id="{uid}-l">{label}</h3>
  {#if overridden}
    <p class="state own"><Icon name="unlink" size={16} />{t('scope.overridden')}</p>
    {@render children()}
    <button class="btn sm" type="button" {disabled} onclick={reset}><Icon name="undo" size={16} />{t('scope.useDeck')}<span class="sr-only">: {label}</span></button>
  {:else}
    <p class="state"><Icon name="link" size={16} /><span>{t('scope.inherits', { value: inherited })}</span></p>
    <button class="btn sm" type="button" {disabled} onclick={override}><Icon name="edit" size={16} />{t('scope.override')}<span class="sr-only">: {label}</span></button>
  {/if}
  {#if count}<p class="count">{t('scope.overriddenOn', { count })}</p>{/if}
</div>

<style>
  .ovr { display: grid; gap: 0.45rem; justify-items: start; padding: 0 0 0.9rem; margin: 0 0 0.9rem; border-bottom: 1px solid var(--border); min-width: 0; }
  .ovr > :global(*) { max-width: 100%; }
  .ovr > :global(fieldset), .ovr > :global(div) { justify-self: stretch; }
  .olbl { font-size: 0.95rem; margin: 0; }
  .state { display: flex; gap: 0.4rem; align-items: flex-start; margin: 0; font-size: 0.88rem; }
  .state :global(svg) { flex: none; margin-top: 0.15em; }
  .state.own { font-weight: 650; }
  .count { margin: 0; font-size: 0.78rem; color: var(--muted); }
</style>
