<script lang="ts">
  // The presenter console's co-host line: who has the co-host console open
  // now and what co-hosts did recently ("Anna approved 3 replies"). New
  // activity is announced politely to screen readers.
  import { untrack } from 'svelte';
  import { activityKey, activityMessage, presentNames, recentActivity } from '../lib/cohost';
  import { formatTime } from '../lib/format';
  import type { CohostActivity, CohostPresence } from '../lib/types';
  import { t, lang } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let { cohosts, activity }: { cohosts?: CohostPresence[]; activity?: CohostActivity[] } = $props();

  const names = $derived(presentNames(cohosts));
  const recent = $derived(recentActivity(activity));
  const text = (a: CohostActivity) => {
    const m = activityMessage(a);
    return t(m.key, m.params);
  };

  // Announce changes after the first frame (not what happened before).
  let announced = $state('');
  let seen = untrack(() => activityKey(activity));
  $effect(() => {
    const k = activityKey(activity);
    if (k && k !== seen) {
      seen = k;
      untrack(() => (announced = recent[0] ? text(recent[0]) : ''));
    }
  });
</script>

{#if names.length || recent.length}
  <div class="cohostbar" role="region" aria-label={t('cohost.barLabel')}>
    {#if names.length}
      <span class="who"><Icon name="users" size={16} /><strong>{t('cohost.present', { count: names.length })}</strong> {names.join(', ')}</span>
    {/if}
    {#if recent.length}
      <span class="latest">{text(recent[0])} <span class="muted">· {formatTime(recent[0].at, lang())}</span></span>
      {#if recent.length > 1}
        <details>
          <summary>{t('cohost.recent')}</summary>
          <ul>
            {#each recent.slice(1) as a (a.user_id + a.kind + a.at)}<li>{text(a)} <span class="muted">· {formatTime(a.at, lang())}</span></li>{/each}
          </ul>
        </details>
      {/if}
    {/if}
  </div>
{/if}
<div class="sr-only" aria-live="polite" aria-atomic="true">{announced}</div>

<style>
  .cohostbar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem 1rem; padding: 0.4rem 1rem; border-bottom: 1px solid var(--border); background: var(--surface); font-size: 0.9rem; }
  .who { display: inline-flex; align-items: center; gap: 0.35rem; }
  details { position: relative; }
  summary { cursor: pointer; min-height: 24px; display: inline-flex; align-items: center; color: var(--primary); font-weight: 650; }
  details ul { position: absolute; z-index: 20; margin: 0.3rem 0 0; padding: 0.5rem 0.8rem 0.5rem 1.6rem; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius-sm); box-shadow: var(--shadow-lg); min-width: 16rem; }
</style>
