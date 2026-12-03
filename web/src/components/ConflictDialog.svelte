<script lang="ts">
  // Resolution of a conflicting change: somebody else changed the same
  // slide (or the settings) since this editor's copy. Shows both versions
  // as text and lets the user keep theirs or take the other one, one
  // conflict at a time.
  import Modal from './Modal.svelte';
  import { t } from '../state/i18n.svelte';
  import type { Conflict, Doc } from '../lib/collab';
  import type { Slide } from '../lib/types';

  let {
    open = $bindable(false),
    conflicts,
    local,
    remote,
    onresolve,
  }: { open?: boolean; conflicts: Conflict[]; local: Doc; remote: Doc; onresolve: (c: Conflict, choice: 'mine' | 'theirs') => void } = $props();

  const c = $derived(conflicts[0]);
  const name = $derived(c?.by_name || t('collab.someone'));
  const mine = $derived(c?.kind === 'slide' ? local.slides.find((s) => s.id === c.slide_id) : undefined);
  const theirs = $derived(c?.kind === 'slide' ? remote.slides.find((s) => s.id === c.slide_id) : undefined);
  const number = $derived.by(() => {
    if (!c?.slide_id) return 0;
    const i = local.slides.findIndex((s) => s.id === c.slide_id);
    return i >= 0 ? i + 1 : remote.slides.findIndex((s) => s.id === c.slide_id) + 1;
  });
  const message = $derived.by(() => {
    if (!c) return '';
    if (c.kind === 'settings') return t('collab.conflictSettings', { name });
    if (c.reason === 'deleted') return t('collab.conflictDeleted', { name, n: number });
    if (c.reason === 'edited_deleted') return t('collab.conflictEditedDeleted', { name, title: theirs?.title || t('editor.untitled') });
    return t('collab.conflictSlide', { name, n: number });
  });

  function summary(s: Slide | undefined): string[] {
    if (!s) return [t('collab.theirsDeleted')];
    const out = [`${t('type.' + s.type)}: ${s.title || t('editor.untitled')}`];
    if (s.body) out.push(s.body);
    for (const o of s.options ?? []) if (o.label) out.push('• ' + o.label);
    return out.slice(0, 8);
  }
</script>

<Modal bind:open title={t('collab.conflictTitle')}>
  {#if c}
    {#if conflicts.length > 1}<p class="muted small">{t('collab.conflictCount', { i: 1, count: conflicts.length })}</p>{/if}
    <p role="alert">{message}</p>
    <p class="muted small">{t('collab.conflictHint')}</p>
    {#if c.kind === 'slide'}
      <div class="cmp">
        <section aria-labelledby="cf-mine"><h3 id="cf-mine">{t('collab.mine')}</h3>{#each summary(mine) as line, i (i)}<p>{line}</p>{/each}</section>
        <section aria-labelledby="cf-theirs"><h3 id="cf-theirs">{t('collab.theirs')} ({name})</h3>{#each summary(theirs) as line, i (i)}<p>{line}</p>{/each}</section>
      </div>
    {:else}
      <div class="cmp">
        <section aria-labelledby="cf-mine"><h3 id="cf-mine">{t('collab.mine')}</h3><p>{local.title}</p></section>
        <section aria-labelledby="cf-theirs"><h3 id="cf-theirs">{t('collab.theirs')} ({name})</h3><p>{remote.title}</p></section>
      </div>
    {/if}
  {/if}
  {#snippet footer()}
    <button class="btn" onclick={() => c && onresolve(c, 'theirs')}>{t('collab.takeTheirs')}</button>
    <button class="btn primary" onclick={() => c && onresolve(c, 'mine')}>{t('collab.keepMine')}</button>
  {/snippet}
</Modal>

<style>
  .cmp { display: grid; grid-template-columns: 1fr 1fr; gap: 0.8rem; }
  .cmp section { background: var(--surface-2); border-radius: var(--radius); padding: 0.6rem 0.8rem; overflow-wrap: anywhere; }
  .cmp h3 { font-size: 0.9rem; margin: 0 0 0.3rem; }
  .cmp p { margin: 0.15rem 0; font-size: 0.9rem; }
  .small { font-size: 0.85rem; }
  @media (max-width: 560px) { .cmp { grid-template-columns: 1fr; } }
</style>
