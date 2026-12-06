<script lang="ts">
  // The count of a grouped reply: "×3" on screen, "3 people gave this
  // answer" for screen readers. Nothing for a reply given once.
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let { count }: { count: number | undefined } = $props();
</script>

{#if (count ?? 1) > 1}
  <span class="replycount"><span aria-hidden="true">×{count}</span><span class="sr-only">{ta('replies.count', { count: count ?? 1 })}</span></span>
{/if}

<style>
  .replycount {
    display: inline-block;
    margin-inline-start: 0.5em;
    padding: 0.05em 0.5em;
    border-radius: 999px;
    background: var(--primary);
    color: var(--on-primary);
    font-weight: 800;
    font-size: 0.85em;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    vertical-align: 0.1em;
  }
</style>
