<script lang="ts">
  // The console's remote for the big screen's reply list: the answers (or
  // questions) the audience sees, in the big screen's order. Scrolling the
  // list here — with the mouse, the keyboard or the buttons — moves the big
  // screen, so the first answer at the top here is the first one there.
  // Choosing an answer shows it large on the big screen.
  import { onDestroy, tick } from 'svelte';
  import { keyTop, throttle, topIndex, type ZoomedReply } from '../lib/replynav';
  import { reducedMotion } from '../lib/artimg';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let {
    items,
    top,
    zoomed = '',
    scrolls = true,
    onscroll,
    onzoom,
    onunzoom,
  }: {
    items: ZoomedReply[];
    /** The first reply the big screen shows. */
    top: number;
    /** The id of the reply zoomed now. */
    zoomed?: string;
    /** Whether the big screen's list scrolls (quadrant notes only zoom). */
    scrolls?: boolean;
    onscroll: (top: number) => void;
    onzoom: (id: string) => void;
    onunzoom: () => void;
  } = $props();

  const PAGE = 5;
  let box = $state<HTMLElement | null>(null);
  // A scroll we caused ourselves is not sent back to the server; a scroll by
  // the presenter wins over frames for a moment.
  let programmatic = false;
  let userAt = 0;
  let shown = $state<number | null>(null);
  const cur = $derived(shown ?? top);
  const sync = throttle((n: number) => onscroll(n), 250);
  onDestroy(() => sync.cancel());

  function rows(): { top: number; height: number }[] {
    if (!box) return [];
    const base = box.getBoundingClientRect().top - box.scrollTop;
    return [...box.querySelectorAll<HTMLElement>(':scope > ol > li')].map((li) => {
      const r = li.getBoundingClientRect();
      return { top: r.top - base, height: r.height };
    });
  }

  function scrollToIndex(i: number) {
    const rs = rows();
    if (!box || !rs.length) return;
    const y = rs[Math.min(i, rs.length - 1)].top - rs[0].top;
    if (Math.abs(box.scrollTop - y) < 1) return;
    programmatic = true;
    box.scrollTo({ top: y, behavior: reducedMotion() ? 'auto' : 'smooth' });
  }

  function onScroll() {
    if (!box || !scrolls) return;
    if (programmatic) {
      programmatic = false;
      return;
    }
    userAt = Date.now();
    const rs = rows();
    const first = rs.length ? rs[0].top : 0;
    const i = topIndex(rs.map((r) => ({ top: r.top - first, height: r.height })), box.scrollTop);
    if (i !== cur) {
      shown = i;
      sync.push(i);
    }
  }

  function go(i: number) {
    const n = Math.min(Math.max(0, i), Math.max(items.length - 1, 0));
    userAt = Date.now();
    shown = n;
    sync.push(n);
    scrollToIndex(n);
  }

  function onKey(e: KeyboardEvent) {
    if (!scrolls) return;
    const next = keyTop(e.key, cur, items.length, PAGE, true);
    if (next === null) return;
    // These keys scroll the list here; they are not slide shortcuts.
    e.preventDefault();
    e.stopPropagation();
    go(next);
  }

  // A new position from elsewhere (the big screen window, another console):
  // follow it unless the presenter is scrolling here right now.
  $effect(() => {
    const tp = top;
    if (Date.now() - userAt < 800) return;
    shown = null;
    void tick().then(() => scrollToIndex(tp));
  });

  const own = (e: KeyboardEvent) => (e.key === ' ' || e.key === 'Enter') && e.stopPropagation();
</script>

<section class="replynav" aria-labelledby="rn-h">
  <div class="head">
    <h3 id="rn-h">{t('replies.navTitle')}</h3>
    <span class="spacer"></span>
    {#if scrolls}
      <button class="btn sm" type="button" disabled={cur <= 0} onclick={() => go(cur - PAGE)}><Icon name="chevron-up" size={16} />{t('replies.scrollUp')}</button>
      <button class="btn sm" type="button" disabled={cur >= items.length - 1} onclick={() => go(cur + PAGE)}><Icon name="chevron-down" size={16} />{t('replies.scrollDown')}</button>
      <button class="btn sm ghost" type="button" disabled={cur <= 0} onclick={() => go(0)}>{t('replies.toTop')}</button>
    {/if}
    {#if zoomed}<button class="btn sm primary" type="button" onclick={onunzoom}><Icon name="x" size={16} />{t('replies.unzoom')}</button>{/if}
  </div>
  <p class="hint" id="rn-hint">{scrolls ? t('replies.navHint') : t('replies.navHintZoom')}</p>
  {#if scrolls}<p class="pos">{t('replies.position', { n: Math.min(cur + 1, items.length), total: items.length })}</p>{/if}
  <!-- A scrollable region takes focus so the keyboard can scroll it (and the big screen with it). -->
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div class="box" bind:this={box} tabindex="0" role="region" aria-label={t('replies.navList')} aria-describedby="rn-hint" onscroll={onScroll} onkeydown={onKey}>
    <ol>
      {#each items as it, i (it.id)}
        <li class:first={scrolls && i === cur}>
          <button type="button" class="item" aria-pressed={zoomed === it.id} onkeydown={own} onclick={() => (zoomed === it.id ? onunzoom() : onzoom(it.id))}>
            <span class="body">{it.body}</span>
            {#if it.kind === 'entry' && (it.count ?? 1) > 1}<span class="pill" aria-hidden="true">×{it.count}</span><span class="sr-only">{t('replies.count', { count: it.count ?? 1 })}</span>{/if}
            {#if it.kind === 'question'}<span class="pill"><Icon name="thumbs-up" size={14} />{it.votes ?? 0}<span class="sr-only">{t('a11y.votes')}</span></span>{/if}
            {#if zoomed === it.id}<span class="pill on">{t('replies.zoomedNow')}</span>{/if}
          </button>
          {#if scrolls && i === cur}<span class="mark">{t('replies.startsHere')}</span>{/if}
        </li>
      {/each}
    </ol>
  </div>
</section>

<style>
  .replynav { margin-top: 0.8rem; }
  .head { display: flex; flex-wrap: wrap; gap: 0.4rem; align-items: center; }
  h3 { font-size: 1rem; margin: 0; }
  .spacer { flex: 1; }
  .hint, .pos { margin: 0.3rem 0; }
  .pos { font-weight: 650; font-variant-numeric: tabular-nums; }
  .box { max-height: 18rem; overflow-y: auto; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--surface-2); padding: 0.4rem; }
  .box:focus-visible { outline: 3px solid var(--primary); outline-offset: 2px; }
  ol { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.35rem; }
  li { display: grid; gap: 0.15rem; border-radius: var(--radius-sm); }
  li.first { box-shadow: inset 4px 0 0 var(--primary); }
  .item { display: flex; gap: 0.5rem; align-items: center; width: 100%; min-height: 2.25rem; padding: 0.35rem 0.6rem 0.35rem 0.8rem; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); font: inherit; text-align: start; cursor: zoom-in; }
  .item:focus-visible { outline: 3px solid var(--primary); outline-offset: 2px; }
  .item[aria-pressed='true'] { border-color: var(--primary); border-width: 2px; }
  .body { flex: 1; overflow-wrap: anywhere; white-space: pre-line; }
  .pill.on { background: var(--primary); color: var(--on-primary); }
  .mark { font-size: 0.8rem; font-weight: 700; color: var(--muted); padding-inline-start: 0.8rem; }
</style>
