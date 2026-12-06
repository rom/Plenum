<script lang="ts">
  // Picks a participant avatar from the picture library's avatars: a grid
  // of radio buttons (one tab stop; arrow keys, Home/End and Page Up/Down
  // move and select), each named in the audience language.
  import { tick } from 'svelte';
  import { art, loadArtLib } from '../lib/artimg';
  import { gridColumns, gridMove } from '../lib/gridnav';
  import type { ArtItem } from '../lib/artlib';
  import { audienceLang, audienceT } from '../state/audience.svelte';

  let { value = $bindable(''), label }: { value?: string; label: string } = $props();
  const ta = audienceT();
  const alang = audienceLang();
  const uid = 'av' + Math.random().toString(36).slice(2, 8);

  let items = $state<ArtItem[]>([]);
  let nameOf = $state<(it: ArtItem, lang: string) => string>((it) => it.id);
  let failed = $state(false);
  let gridEl: HTMLDivElement | undefined = $state();
  loadArtLib().then(
    (lib) => {
      items = lib.AVATARS;
      nameOf = lib.artName;
    },
    () => (failed = true),
  );

  const active = $derived(Math.max(0, items.findIndex((it) => it.id === value)));
  const chosen = $derived(items.find((it) => it.id === value));

  function onKey(e: KeyboardEvent) {
    if (e.key === ' ' || e.key === 'Enter') {
      if ((e.target as HTMLElement).dataset.id) {
        e.preventDefault();
        value = (e.target as HTMLElement).dataset.id!;
      }
      return;
    }
    const cols = gridEl ? gridColumns(getComputedStyle(gridEl).gridTemplateColumns) : 1;
    const n = gridMove(active, e.key, cols, items.length);
    if (n === null) return;
    e.preventDefault();
    value = items[n].id;
    tick().then(() => document.getElementById(`${uid}-${items[n].id}`)?.focus());
  }
</script>

<div class="avpick">
  <p class="lbl" id="{uid}-l">{label}</p>
  {#if failed}
    <p class="muted" role="alert">{ta('common.error')}</p>
  {:else if !items.length}
    <p class="muted" role="status">{ta('part.avatarLoading')}</p>
  {:else}
    <div class="grid" role="radiogroup" aria-labelledby="{uid}-l" tabindex="-1" bind:this={gridEl} onkeydown={onKey}>
      {#each items as it, i (it.id)}
        <div role="radio" id="{uid}-{it.id}" data-id={it.id} class="opt" aria-checked={it.id === value} aria-label={nameOf(it, alang())} tabindex={i === active ? 0 : -1} onclick={() => (value = it.id)} onkeydown={() => {}}>
          <img use:art={'avatar:' + it.id} alt="" width="56" height="56" />
        </div>
      {/each}
    </div>
    <p class="chosen" aria-live="polite">{chosen ? ta('part.avatarChosen', { name: nameOf(chosen, alang()) }) : ta('part.avatarNone')}</p>
  {/if}
</div>

<style>
  .avpick { display: grid; gap: 0.4rem; }
  .lbl { margin: 0; font-weight: 700; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(64px, 1fr)); gap: 0.35rem; max-height: min(40dvh, 18rem); overflow: auto; padding: 0.3rem; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--bg); }
  .opt { display: grid; place-items: center; padding: 0.2rem; border-radius: var(--radius-sm); border: 3px solid transparent; background: var(--surface); cursor: pointer; min-height: 64px; }
  .opt[aria-checked='true'] { border-color: var(--primary); background: var(--primary-soft); }
  .opt img { width: 56px; height: 56px; }
  .chosen { margin: 0; font-size: 0.9rem; color: var(--muted); }
</style>
