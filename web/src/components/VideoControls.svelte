<script lang="ts">
  // The presenter's play/pause/restart buttons for the big screen video.
  import type { VideoView } from '../lib/types';
  import { expectedPosition, formatTime } from '../lib/media';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let { view, serverTime = 0, act }: { view: VideoView; serverTime?: number; act: (action: string) => void } = $props();

  // Re-render the elapsed time once a second while playing.
  let now = $state(Date.now());
  let offset = 0;
  $effect(() => {
    offset = serverTime - Date.now();
    if (!view.playing) return;
    const id = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(id);
  });
  const pos = $derived(expectedPosition(view, serverTime, now, offset));
</script>

<div class="video-ctl" role="group" aria-label={t('video.controls')}>
  {#if view.playing}
    <button class="btn" type="button" onclick={() => act('video_pause')}><Icon name="pause" />{t('video.pause')}</button>
  {:else}
    <button class="btn" type="button" onclick={() => act('video_play')}><Icon name="play" />{t('video.play')}</button>
  {/if}
  <button class="btn" type="button" onclick={() => act('video_restart')} aria-label={t('video.restartLabel')}><Icon name="reset" />{t('video.restart')}</button>
  <span class="time" aria-hidden="true">{formatTime(pos)}</span>
</div>

<style>
  .video-ctl { display: inline-flex; align-items: center; gap: 0.4rem; flex-wrap: wrap; }
  .time { font-variant-numeric: tabular-nums; font-weight: 700; color: var(--muted); min-width: 3.5em; }
</style>
