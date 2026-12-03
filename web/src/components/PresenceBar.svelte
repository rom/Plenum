<script lang="ts">
  // Who else has the presentation open: initials avatars in a stable
  // colour, never colour alone (initials and a text list with the slide
  // each person is on), and polite announcements when people come and go.
  import { joinLeave, others, slideNumber, type Lease, type Member } from '../lib/collab';
  import { t } from '../state/i18n.svelte';

  let { members, me, slides, leases = [] }: { members: Member[]; me: string; slides: { id: string }[]; leases?: Lease[] } = $props();

  const list = $derived(others(members, me));
  const shown = $derived(list.slice(0, 5));
  let announce = $state('');
  let prev: Member[] | null = null;

  $effect(() => {
    const next = members;
    if (!me) return;
    if (prev) {
      const { joined, left } = joinLeave(prev, next, me);
      const msgs = [...joined.map((name) => t('collab.joined', { name })), ...left.map((name) => t('collab.left', { name }))];
      if (msgs.length) {
        announce = '';
        setTimeout(() => (announce = msgs.join('. ')), 30);
      }
    }
    prev = next;
  });

  function label(m: Member): string {
    const n = slideNumber(slides, m.slide);
    let s = n ? t('collab.memberSlide', { name: m.name, n }) : m.name;
    if (leases.some((l) => l.conn_id === m.id)) s += ' – ' + t('collab.editingShort');
    if (m.mode === 'view') s += ' (' + t('collab.viewOnly') + ')';
    return s;
  }
</script>

{#if list.length}
  <details class="presence">
    <summary>
      <span class="sr-only">{t('collab.people')}:</span>
      <span class="avatars" aria-hidden="true">
        {#each shown as m (m.id)}<span class="av c{m.color}" title={label(m)}>{m.initials}</span>{/each}
        {#if list.length > shown.length}<span class="av more">+{list.length - shown.length}</span>{/if}
      </span>
      <span class="count">{t('collab.peopleCount', { count: list.length })}</span>
    </summary>
    <div class="pop card">
      <h2 class="ph">{t('collab.people')}</h2>
      <ul>
        {#each list as m (m.id)}
          <li><span class="av c{m.color}" aria-hidden="true">{m.initials}</span><span>{label(m)}</span></li>
        {/each}
      </ul>
    </div>
  </details>
{/if}
<p class="sr-only" aria-live="polite">{announce}</p>

<style>
  .presence { position: relative; }
  summary { list-style: none; display: flex; align-items: center; gap: 0.4rem; cursor: pointer; border-radius: 999px; padding: 0.15rem 0.5rem 0.15rem 0.2rem; }
  summary::-webkit-details-marker { display: none; }
  summary:hover { background: var(--surface-2); }
  .avatars { display: flex; }
  .avatars .av + .av { margin-inline-start: -0.45rem; }
  .av { display: inline-grid; place-items: center; width: 1.9rem; height: 1.9rem; border-radius: 50%; font-size: 0.75rem; font-weight: 700; color: #fff; border: 2px solid var(--surface); flex: none; }
  .av.more { background: var(--surface-2); color: var(--text); }
  .count { font-size: 0.85rem; color: var(--muted); white-space: nowrap; }
  .pop { position: absolute; inset-inline-end: 0; top: calc(100% + 0.3rem); z-index: 20; min-width: 15rem; padding: 0.7rem 0.9rem; }
  .ph { font-size: 0.9rem; margin: 0 0 0.4rem; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.4rem; }
  li { display: flex; align-items: center; gap: 0.5rem; font-size: 0.9rem; }
  /* Avatar colours: each has at least 4.5:1 contrast with white text. */
  .c0 { background: #1d4ed8; }
  .c1 { background: #b91c1c; }
  .c2 { background: #047857; }
  .c3 { background: #7c3aed; }
  .c4 { background: #a16207; }
  .c5 { background: #0e7490; }
  .c6 { background: #be185d; }
  .c7 { background: #4d7c0f; }
</style>
