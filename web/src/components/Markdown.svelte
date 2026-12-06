<script lang="ts">
  // Renders a parsed Markdown tree (lib/markdown) with plain elements: no
  // HTML string is injected, Svelte escapes every text.
  import type { Block, DocId, Inline } from '../lib/markdown';
  import { t } from '../state/i18n.svelte';

  let {
    blocks,
    prefix,
    shift = 2,
    ondoc,
  }: {
    blocks: Block[];
    /** Prefix of the heading ids, so they never clash with the page's. */
    prefix: string;
    /** Added to heading levels (the dialog's own title is a level 2 heading). */
    shift?: number;
    /** Follows a link to a heading of this or another help document. */
    ondoc: (doc: DocId | null, anchor: string) => void;
  } = $props();

  const tag = (level: number) => 'h' + Math.min(6, level + shift);
  function follow(e: MouseEvent, doc: DocId | null, anchor: string) {
    e.preventDefault();
    ondoc(doc, anchor);
  }
</script>

{#snippet inline(nodes: Inline[])}
  {#each nodes as n, i (i)}
    {#if n.t === 'text'}{n.v}{:else if n.t === 'code'}<code>{n.v}</code>{:else if n.t === 'em'}<em>{@render inline(n.c)}</em>{:else if n.t === 'strong'}<strong>{@render inline(n.c)}</strong>{:else if n.t === 'link'}<a href={n.href} target="_blank" rel="noopener noreferrer">{@render inline(n.c)}</a>{:else}<a href={'#' + prefix + (n.anchor || 'top')} onclick={(e) => follow(e, n.doc, n.anchor)}>{@render inline(n.c)}</a>{/if}
  {/each}
{/snippet}

{#snippet block(list: Block[])}
  {#each list as b, i (i)}
    {#if b.t === 'h'}
      <svelte:element this={tag(b.level)} id={prefix + b.id} tabindex="-1">{@render inline(b.c)}</svelte:element>
    {:else if b.t === 'p'}
      <p>{@render inline(b.c)}</p>
    {:else if b.t === 'list'}
      {#if b.ordered}
        <ol start={b.start}>{#each b.items as it, k (k)}<li>{@render items(it)}</li>{/each}</ol>
      {:else}
        <ul>{#each b.items as it, k (k)}<li>{@render items(it)}</li>{/each}</ul>
      {/if}
    {:else if b.t === 'code'}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable code block must be reachable by keyboard) -->
      <pre tabindex="0"><code>{b.v}</code></pre>
    {:else if b.t === 'quote'}
      <blockquote>{@render block(b.c)}</blockquote>
    {:else if b.t === 'table'}
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable table must be reachable by keyboard) -->
      <div class="scroll" tabindex="0" role="region" aria-label={t('common.scrollTable')}>
        <table>
          <thead><tr>{#each b.head as c, k (k)}<th scope="col" style:text-align={b.align[k]}>{@render inline(c)}</th>{/each}</tr></thead>
          <tbody>
            {#each b.rows as r, k (k)}<tr>{#each r as c, j (j)}<td style:text-align={b.align[j]}>{@render inline(c)}</td>{/each}</tr>{/each}
          </tbody>
        </table>
      </div>
    {:else}
      <hr />
    {/if}
  {/each}
{/snippet}

{#snippet items(it: Block[])}
  {#if it.length === 1 && it[0].t === 'p'}{@render inline(it[0].c)}{:else}{@render block(it)}{/if}
{/snippet}

<div class="md">{@render block(blocks)}</div>

<style>
  .md { line-height: 1.55; overflow-wrap: anywhere; }
  .md :global(:is(h3, h4, h5, h6)) { margin: 1.4em 0 0.5em; line-height: 1.25; scroll-margin-top: 0.5rem; }
  .md :global(h3) { font-size: 1.35rem; }
  .md :global(h4) { font-size: 1.15rem; }
  .md :global(h5), .md :global(h6) { font-size: 1rem; }
  .md :global(p), .md :global(ul), .md :global(ol), .md :global(blockquote) { margin: 0.6em 0; }
  .md :global(ul), .md :global(ol) { padding-inline-start: 1.5em; }
  .md :global(li) { margin: 0.25em 0; }
  .md :global(li > p) { margin: 0.3em 0; }
  .md :global(code) { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 0.9em; background: var(--surface-2); border-radius: 4px; padding: 0.05em 0.3em; }
  .md :global(pre) { background: var(--surface-2); border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.7rem 0.9rem; overflow: auto; }
  .md :global(pre code) { background: none; padding: 0; }
  .md :global(blockquote) { border-inline-start: 4px solid var(--border); padding-inline-start: 0.9rem; color: var(--text); }
  .md :global(a) { text-decoration: underline; }
  .md :global(.scroll) { overflow-x: auto; margin: 0.8em 0; }
  .md :global(table) { border-collapse: collapse; min-width: 60%; }
  .md :global(th), .md :global(td) { border: 1px solid var(--border); padding: 0.35rem 0.55rem; vertical-align: top; text-align: start; }
  .md :global(th) { background: var(--surface-2); }
  .md :global(hr) { border: 0; border-top: 1px solid var(--border); margin: 1.5em 0; }
</style>
