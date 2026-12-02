<script lang="ts">
  // Plenum logotype: a speech bubble whose interior is three rising bars —
  // voices (bubble) becoming results (bars).
  let { size = 32, wordmark = true, color = 'currentColor' }: { size?: number; wordmark?: boolean; color?: string } = $props();
</script>

<span class="logo" style="--s:{size}px">
  <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden="true" focusable="false">
    <defs>
      <linearGradient id="plg" x1="0" y1="0" x2="1" y2="1">
        <stop offset="0" stop-color="#7C5CFF" />
        <stop offset="1" stop-color="#E0336E" />
      </linearGradient>
    </defs>
    <path d="M32 4C16.5 4 4 15.2 4 29c0 7.4 3.6 14 9.3 18.6L10 60l13.7-6.4c2.6.6 5.4 1 8.3 1 15.5 0 28-11.2 28-25S47.5 4 32 4z" fill="url(#plg)" />
    <rect x="18" y="30" width="7" height="12" rx="3.5" fill="#fff" />
    <rect x="28.5" y="21" width="7" height="21" rx="3.5" fill="#fff" />
    <rect x="39" y="15" width="7" height="27" rx="3.5" fill="#fff" opacity=".92" />
  </svg>
  {#if wordmark}<span class="word" style="color:{color}">Plenum</span>{/if}
</span>

<style>
  .logo {
    display: inline-flex;
    align-items: center;
    gap: calc(var(--s) * 0.3);
  }
  .word {
    font-weight: 800;
    font-size: calc(var(--s) * 0.72);
    letter-spacing: -0.03em;
  }
</style>
