<script lang="ts">
  // "More formats": a disclosure listing the document (PDF, Word, RTF) and
  // picture (SVG, JPG) versions of an export next to its main buttons.
  // Either href gives a link per format (plain downloads) or onpick is
  // called (downloads that need request headers).
  import { formatLabel, isImageFormat } from '../lib/exportformats';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  let {
    formats,
    href,
    onpick,
    small = false,
    context = '',
  }: {
    formats: readonly string[];
    href?: (format: string) => string;
    onpick?: (format: string) => void;
    small?: boolean;
    /** Names what is exported, for screen readers (e.g. an item title). */
    context?: string;
  } = $props();

  const pictures = $derived(formats.some(isImageFormat));
  let box: HTMLDetailsElement | undefined = $state();

  function close(focus: boolean) {
    if (!box?.open) return;
    box.open = false;
    if (focus) box.querySelector('summary')?.focus();
  }
  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && box?.open) {
      e.preventDefault();
      close(true);
    }
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<details class="more-formats" bind:this={box} {onkeydown}>
  <summary class="btn" class:sm={small}><Icon name="download" size={small ? 16 : 18} />{ta('export.more')}{#if context}<span class="sr-only"> {context}</span>{/if}</summary>
  <div class="menu">
    <ul>
      {#each formats as f (f)}
        <li>
          {#if href}
            <a class="btn sm ghost" href={href(f)} download onclick={() => close(false)}>{ta(formatLabel(f))}{#if context}<span class="sr-only"> {context}</span>{/if}</a>
          {:else}
            <button type="button" class="btn sm ghost" onclick={() => { close(true); onpick?.(f); }}>{ta(formatLabel(f))}{#if context}<span class="sr-only"> {context}</span>{/if}</button>
          {/if}
        </li>
      {/each}
    </ul>
    {#if pictures}<p class="muted hint">{ta('export.imagesHint')}</p>{/if}
  </div>
</details>

<style>
  .more-formats { position: relative; display: inline-block; }
  .more-formats > summary { list-style: none; cursor: pointer; }
  .more-formats > summary::-webkit-details-marker { display: none; }
  .menu {
    position: absolute; z-index: 20; inset-inline-end: 0; margin-top: 0.25rem; min-width: 14rem; max-width: 20rem;
    background: var(--surface); color: var(--text); border: 1px solid var(--border); border-radius: var(--radius, 0.5rem);
    box-shadow: 0 6px 24px rgb(0 0 0 / 0.18); padding: 0.4rem;
  }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.2rem; }
  li > :global(.btn) { width: 100%; justify-content: flex-start; }
  .hint { font-size: 0.85rem; margin: 0.4rem 0.3rem 0.1rem; }
</style>
