<script lang="ts">
  // The running totals of the current slide's reactions in the presenter
  // console: every emoji sent on the slide stays with its count (not only
  // the latest burst). Counts are text with the emoji's name for screen
  // readers; a polite status says how many reactions arrived, at most
  // every 30 seconds, so a flood of reactions never floods a screen reader.
  import { onDestroy } from 'svelte';
  import { reactionChar, reactionName, shouldAnnounce, totalOf, totalsList } from '../lib/reactions';
  import { emojiName, ensureEmojiNames } from '../state/emojinames.svelte';
  import { lang, t } from '../state/i18n.svelte';

  let { slide, set, totals }: { slide: string; set?: string[]; totals?: Record<string, number> } = $props();

  const list = $derived(totalsList(set, totals));
  const total = $derived(totalOf(list));
  const name = (k: string) => reactionName(k, t, (id) => emojiName(id, lang()));
  $effect(() => ensureEmojiNames([...(set ?? []), ...list.map(([k]) => k)]));

  // Announcements: the baseline moves with the slide (no announcement for
  // the totals of a slide just opened).
  let announced = $state('');
  let base = { slide: '', total: 0, at: 0 };
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    const s = slide;
    const n = total;
    if (s !== base.slide) {
      base = { slide: s, total: n, at: 0 };
      announced = '';
      return;
    }
    const now = Date.now();
    if (!shouldAnnounce(base.total, n, base.at, now)) return;
    const added = n - base.total;
    base = { slide: s, total: n, at: now };
    announced = '';
    clearTimeout(timer);
    // Set after a tick so a repeated text is announced again.
    timer = setTimeout(() => (announced = t('present.reactionsNew', { count: added, total: n })), 50);
  });
  onDestroy(() => clearTimeout(timer));
</script>

<section class="totals" aria-labelledby="react-totals-h">
  <h3 id="react-totals-h">{t('present.reactionsSlide')}</h3>
  {#if list.length}
    <ul>
      {#each list as [k, n] (k)}
        <li><span class="emo" aria-hidden="true">{reactionChar(k)}</span><span class="sr-only">{name(k)}:</span> <b>{n}</b></li>
      {/each}
    </ul>
  {:else}
    <p class="hint">{t('present.reactionsNone')}</p>
  {/if}
  <p class="sr-only" role="status">{announced}</p>
</section>

<style>
  .totals { display: grid; gap: 0.35rem; }
  h3 { margin: 0; font-size: 0.85rem; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 0.4rem; }
  li { display: inline-flex; align-items: center; gap: 0.3rem; min-height: 32px; padding: 0.15rem 0.7rem; border-radius: 999px; background: var(--surface-2); color: var(--text); border: 1px solid var(--border); }
  .emo { font-size: 1.25rem; line-height: 1; font-family: 'Apple Color Emoji', 'Segoe UI Emoji', 'Noto Color Emoji', 'Twemoji Mozilla', sans-serif; }
  b { font-variant-numeric: tabular-nums; font-weight: 800; }
  .hint { margin: 0; color: var(--muted); font-size: 0.85rem; }
</style>
