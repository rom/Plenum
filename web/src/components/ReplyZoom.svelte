<script lang="ts">
  // One reply enlarged over the slide on the big screen (and in the
  // console's preview of it): the presenter zoomed it. The close button
  // is there only where the presenter can act (the console, a big screen
  // window the presenter operates); Escape and the next slide close it too.
  import type { ZoomedReply } from '../lib/replynav';
  import { fit } from '../lib/fit';
  import ReplyCount from './ReplyCount.svelte';
  import Icon from './Icon.svelte';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let {
    reply,
    areaLabel = '',
    preview = false,
    onclose,
    focusClose = false,
  }: {
    reply: ZoomedReply;
    /** The area of a quadrant note. */
    areaLabel?: string;
    preview?: boolean;
    onclose?: () => void;
    /** Move focus to the close button (the zoom was opened in this window). */
    focusClose?: boolean;
  } = $props();

  const hid = 'zoom-' + Math.random().toString(36).slice(2, 9);
  let closeBtn = $state<HTMLButtonElement | null>(null);
  $effect(() => {
    if (focusClose && closeBtn) closeBtn.focus();
  });
</script>

<section class="zoom" class:preview aria-labelledby={hid}>
  <h2 id={hid} class="sr-only">{ta('replies.zoomed')}</h2>
  <div class="card">
    {#if areaLabel}<p class="area">{areaLabel}</p>{/if}
    <div class="txt" use:fit={{ key: reply.id + ':' + reply.body.length }}>
      <blockquote>{reply.body}</blockquote>
    </div>
    <p class="meta">
      {#if reply.kind === 'entry'}
        <ReplyCount count={reply.count} />
      {:else}
        <span class="votes"><Icon name="thumbs-up" size={22} /><span>{reply.votes ?? 0}</span><span class="sr-only">{ta('a11y.votes')}</span></span>
        {#if reply.answered}<span class="pill ok">{ta('part.answeredQ')}</span>{/if}
      {/if}
    </p>
    {#if onclose}
      <button bind:this={closeBtn} class="btn close" type="button" onclick={onclose}><Icon name="x" size={18} />{ta('replies.unzoom')}</button>
    {/if}
  </div>
</section>

<style>
  .zoom { position: absolute; inset: 0; z-index: 15; display: grid; place-items: center; padding: 4cqh 5cqw; background: color-mix(in srgb, var(--bg) 82%, transparent); animation: zin 0.25s var(--ease, ease-out); }
  .card { position: relative; display: grid; grid-template-rows: auto minmax(0, 1fr) auto auto; gap: 2cqh; width: min(100%, 90cqw); max-height: 88cqh; padding: 4cqh 4cqw; border-radius: var(--radius); background: var(--surface); color: var(--text); box-shadow: var(--shadow-lg); border-top: 8px solid var(--primary); }
  .txt { min-height: 0; overflow: hidden; display: flex; align-items: center; }
  blockquote { margin: 0; font-size: clamp(16px, 5cqw, 120px); font-weight: 750; line-height: 1.2; overflow-wrap: anywhere; white-space: pre-line; }
  .area { margin: 0; color: var(--muted); font-weight: 700; font-size: clamp(12px, 2cqw, 40px); }
  .meta { margin: 0; display: flex; gap: 1cqw; align-items: center; font-size: clamp(12px, 2.4cqw, 48px); }
  .meta :global(.replycount) { margin-inline-start: 0; }
  .votes { display: inline-flex; align-items: center; gap: 0.3em; font-weight: 800; }
  .close { justify-self: end; font-size: 1rem; }
  .preview .close { font-size: 0.8rem; }
  @keyframes zin { from { opacity: 0; transform: scale(0.96); } to { opacity: 1; transform: none; } }
  @media (prefers-reduced-motion: reduce) { .zoom { animation: none; } }
</style>
