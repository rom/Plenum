<script lang="ts">
  // A slide's video. Three modes:
  //  - preview: a placeholder (editor, presenter console); loads nothing.
  //  - phone: the participant's own player, only when the presenter offers
  //    the video on phones; files use preload="none" and embeds load only
  //    after a tap, so nothing is downloaded unasked.
  //  - screen: the big screen, following the presenter's play/pause/seek.
  // Nothing ever autoplays on its own.
  import type { Video, VideoInfo, VideoView } from '../lib/types';
  import { embedCommand, embedOrigin, embedURL, expectedPosition, formatTime, needsSeek, providerName, videoAllowed } from '../lib/media';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  let {
    video,
    mode = 'preview',
    view,
    serverTime = 0,
    info,
  }: { video: Video; mode?: 'preview' | 'phone' | 'screen'; view?: VideoView; serverTime?: number; info?: VideoInfo | null } = $props();

  const allowed = $derived(videoAllowed(video, info ?? undefined));
  const label = $derived(video.title || ta('video.label'));
  let el = $state<HTMLVideoElement>();
  let frame = $state<HTMLIFrameElement>();
  let loaded = $state(false); // phone embeds: after the tap
  let muted = $state(false); // screen: muted after the browser refused sound
  let lastSeq = -1;
  let offset = 0;

  function syncFile(v: VideoView) {
    if (!el) return;
    const seqChanged = v.seq !== lastSeq;
    lastSeq = v.seq;
    const want = expectedPosition(v, serverTime, Date.now(), offset);
    if (needsSeek(el.currentTime, want, seqChanged, el.duration)) {
      try {
        el.currentTime = want;
      } catch {
        /* not seekable yet: metadata still loading */
      }
    }
    if (v.playing && el.paused) play(el);
    else if (!v.playing && !el.paused) el.pause();
  }

  function play(v: HTMLVideoElement) {
    v.play().catch((e: unknown) => {
      // Browsers refuse sound without a user gesture on the screen device:
      // play muted and offer an unmute button.
      if (e instanceof DOMException && e.name === 'NotAllowedError' && !v.muted) {
        v.muted = true;
        muted = true;
        v.play().catch(() => {});
      }
    });
  }

  function post(cmd: 'play' | 'pause' | 'seek', seconds = 0) {
    frame?.contentWindow?.postMessage(embedCommand(video.kind, cmd, seconds), embedOrigin(video));
  }

  function syncEmbed(v: VideoView) {
    const seqChanged = v.seq !== lastSeq;
    lastSeq = v.seq;
    if (seqChanged) post('seek', expectedPosition(v, serverTime, Date.now(), offset));
    post(v.playing ? 'play' : 'pause');
  }

  function embedLoaded() {
    // YouTube only accepts commands from a page that said it is listening.
    if (video.kind === 'youtube') frame?.contentWindow?.postMessage(JSON.stringify({ event: 'listening', id: 1 }), embedOrigin(video));
    lastSeq = -1;
    if (view) syncEmbed(view);
  }

  $effect(() => {
    if (mode !== 'screen' || !view) return;
    offset = serverTime - Date.now();
    if (video.kind === 'file') syncFile(view);
    else if (frame) syncEmbed(view);
  });

  function unmute() {
    if (el) el.muted = false;
    muted = false;
  }
</script>

{#if mode === 'preview'}
  <div class="vp placeholder" role="img" aria-label="{label}{video.kind !== 'file' ? ` (${providerName(video)})` : ''}">
    <Icon name="video" size={40} />
    <span class="ptitle">{label}</span>
    {#if video.kind !== 'file'}<span class="muted">{providerName(video)}{allowed ? '' : ` · ${ta('video.notEnabled')}`}</span>{/if}
    {#if view}<span class="state">{view.playing ? ta('video.playing') : ta('video.paused')} · {formatTime(view.position)}</span>{/if}
  </div>
{:else if video.kind === 'file'}
  <div class="vp">
    <!-- svelte-ignore a11y_media_has_caption -->
    <video
      bind:this={el}
      src={video.src}
      title={label}
      controls={mode === 'phone'}
      preload={mode === 'phone' ? 'none' : 'auto'}
      playsinline
      onloadedmetadata={() => {
        lastSeq = -1;
        if (mode === 'screen' && view) syncFile(view);
      }}
    >
      {#if video.captions}<track kind="captions" src={video.captions} srclang={video.captions_lang || undefined} label={ta('video.captions')} default />{/if}
    </video>
    {#if muted}<button class="btn unmute" type="button" onclick={unmute}><Icon name="volume" size={18} />{ta('video.unmute')}</button>{/if}
  </div>
{:else if !allowed}
  <div class="vp placeholder"><Icon name="video" size={32} /><span>{ta('video.notEnabled')}</span></div>
{:else if mode === 'phone' && !loaded}
  <div class="vp placeholder">
    <Icon name="video" size={32} />
    <span class="ptitle">{label}</span>
    <button class="btn primary" type="button" onclick={() => (loaded = true)}>{ta('video.load', { provider: providerName(video) })}</button>
    <span class="muted small">{ta('video.loadNote', { provider: providerName(video) })}</span>
  </div>
{:else}
  <div class="vp">
    <iframe
      bind:this={frame}
      src={embedURL(video, location.origin, mode === 'screen')}
      title={label}
      allow="encrypted-media; picture-in-picture; fullscreen"
      referrerpolicy="strict-origin-when-cross-origin"
      sandbox="allow-scripts allow-same-origin allow-presentation"
      onload={mode === 'screen' ? embedLoaded : undefined}
    ></iframe>
  </div>
{/if}

<style>
  .vp { position: relative; width: 100%; aspect-ratio: 16 / 9; max-height: 100%; border-radius: var(--radius); overflow: hidden; background: #000; }
  video, iframe { width: 100%; height: 100%; display: block; border: 0; background: #000; }
  .placeholder { display: grid; place-content: center; justify-items: center; gap: 0.5rem; padding: 1rem; text-align: center; background: var(--surface-2); color: var(--text); }
  .ptitle { font-weight: 750; overflow-wrap: anywhere; }
  .state { font-variant-numeric: tabular-nums; font-weight: 650; color: var(--muted); }
  .small { font-size: 0.85rem; }
  .unmute { position: absolute; right: 1rem; bottom: 1rem; }
</style>
