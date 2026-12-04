<script lang="ts">
  import { api } from '../lib/api';
  import { displayURL } from '../lib/code';
  import { qrImage } from '../lib/joinqr';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  // A join QR code. Always dark on white with a quiet zone, whatever the
  // theme (dark and projector themes included), so every phone can scan it.
  let { url, size = 240, cls = '' }: { url: string; size?: number; cls?: string } = $props();

  let src = $state('');
  $effect(() => {
    const u = url;
    src = '';
    if (!u) return;
    let gone = false;
    qrImage(api, u)
      .then((s) => {
        if (!gone) src = s;
      })
      .catch(() => {});
    return () => {
      gone = true;
    };
  });
</script>

{#if src}
  <img class="joinqr {cls}" {src} alt={ta('joincode.qrAlt', { url: displayURL(url) })} width={size} height={size} />
{:else}
  <span class="joinqr ph {cls}" style:width="{size}px" style:height="{size}px" role="img" aria-label={ta('joincode.qrAlt', { url: displayURL(url) })}></span>
{/if}

<style>
  .joinqr { display: block; background: #fff; padding: 4%; border-radius: 8px; box-sizing: border-box; aspect-ratio: 1; height: auto; max-width: 100%; }
  .ph { background: #fff; }
</style>
