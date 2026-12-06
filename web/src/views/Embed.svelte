<script lang="ts">
  import { onDestroy, setContext } from 'svelte';
  import { api, ApiError } from '../lib/api';
  import { EMBED_STORAGE_KEY, takeEmbedToken } from '../lib/embed';
  import { shortcutFor } from '../lib/keys';
  import { scaleStyle, screenSettings, SCALE_MAX, SCALE_MIN } from '../lib/projector';
  import { reserveControls, reserveStyle } from '../lib/overlays';
  import { store } from '../lib/storage';
  import { createScreenZoom, ZOOM_CONTEXT, type ZoomSlot } from '../lib/zoom';
  import { LiveStream, realtimeOptions } from '../lib/sse';
  import type { PresenterFrame } from '../lib/types';
  import { app } from '../state/app.svelte';
  import { audienceLang, audienceT, provideAudience } from '../state/audience.svelte';
  import SlideStage from '../components/SlideStage.svelte';
  import ZoomControls from '../components/ZoomControls.svelte';
  import SoundControls from '../components/SoundControls.svelte';
  import { soundDirector } from '../state/sound.svelte';
  import { embedSound, hasSound } from '../lib/sound';

  // The embeddable big screen: what the projector shows, without app chrome
  // and without controls, for iframes in PowerPoint, Teams, Zoom or an
  // intranet page. Authorised only by the signed embed link (no cookie);
  // the server sends a redacted frame (no notes, no unrevealed answers).

  function storage(): Storage | null {
    try {
      return window.sessionStorage;
    } catch {
      return null;
    }
  }

  // Embeds are silent unless the embedding page asks for ?sound=1.
  const withSound = embedSound(location.search);
  const sound = soundDirector('screen', { persist: false, off: !withSound });
  const picked = takeEmbedToken(location.hash, storage()?.getItem(EMBED_STORAGE_KEY) ?? null);
  const token = picked.token;
  if (picked.fromHash && token) {
    try {
      storage()?.setItem(EMBED_STORAGE_KEY, token);
    } catch {
      /* storage blocked in third-party frames: keep it in memory */
    }
  }
  if (location.hash) history.replaceState(null, '', location.pathname + location.search);

  let frame = $state<PresenterFrame | null>(null);
  // An embed is seen by the audience: all of it, zoom buttons included, is
  // in the presentation's language.
  provideAudience(() => frame?.settings.language);
  const ta = audienceT();
  const audience = audienceLang();
  let invalid = $state(!token);
  // Height kept free at the bottom of the stage for the zoom and sound
  // controls (lib/overlays.ts).
  let reserve = $state(0);
  const headers = () => ({ 'X-Embed-Token': token ?? '' });

  const accept = (f: PresenterFrame) => {
    if (f?.type !== 'presenter') return;
    if (frame && f.version < frame.version && f.server_time <= frame.server_time) return;
    const prev = frame?.slide?.id;
    frame = f;
    if (f.slide && f.slide.id !== prev) app.announce = f.slide.title;
  };

  let stream: LiveStream<PresenterFrame> | null = null;
  const poll = async () => {
    try {
      return await api.get<PresenterFrame>('/api/v1/embed', headers());
    } catch (e) {
      if (e instanceof ApiError && (e.status === 401 || e.status === 404)) {
        invalid = true;
        stream?.stop();
      }
      throw e;
    }
  };
  if (token) {
    const q = '?t=' + encodeURIComponent(token);
    stream = new LiveStream<PresenterFrame>({
      url: '/api/v1/embed/stream' + q,
      ...realtimeOptions(app.info?.realtime, '/api/v1/embed/ws' + q, location, typeof WebSocket !== 'undefined'),
      onFrame: accept,
      poll,
      staleMs: 45000,
    }).start();
    poll().then(accept).catch(() => {});
  }
  onDestroy(() => {
    stream?.stop();
    sound.stop();
  });
  const soundy = $derived(withSound && !!frame && hasSound(frame.settings.sound, [frame.slide], 'screen'));
  let probed = false;
  $effect(() => {
    const f = frame;
    if (!f || !withSound) return;
    sound.update({
      settings: f.settings.sound, slide: f.slide, active: f.state.active, revealed: f.state.revealed, quiz: f.quiz, timer: f.timer,
      skew: f.server_time - Date.now(), reactions: Object.values(f.reactions ?? {}).reduce((a, b) => a + b, 0), remoteMuted: !!f.state.sound_muted,
      slideAt: f.state.slide_at, revealAt: f.state.reveal_at,
    });
    if (soundy && !probed) {
      probed = true;
      void sound.probe();
    }
  });

  $effect(() => {
    if (frame) document.title = `${frame.title} – ${app.info?.product_name ?? 'Plenum'}`;
  });

  // Zoom: the presenter's unless this embed was zoomed on its own (+ / − / 0
  // or the controls shown on hover and focus), remembered on this device.
  const zslot = $state<ZoomSlot>({ local: null });
  const zc = createScreenZoom(store, zslot);
  const shared = $derived(frame?.settings.projector_scale);
  $effect(() => {
    if (!frame) return;
    zc.load(frame.id);
    zc.follow(shared);
  });
  const zoom = $derived(zc.zoom(shared));
  setContext(ZOOM_CONTEXT, () => zoom / 100);
  function onKey(e: KeyboardEvent) {
    const a = frame ? shortcutFor(e) : null;
    if (a === 'text_bigger' || a === 'text_smaller') zc.step(shared, a === 'text_bigger' ? 1 : -1);
    else if (a === 'zoom_reset') zc.reset();
    else return;
    e.preventDefault();
  }

  function fullscreen() {
    if (document.fullscreenElement) document.exitFullscreen();
    else document.documentElement.requestFullscreen?.();
  }
</script>

<svelte:window onkeydown={onKey} />

<main
  id="main"
  class="embed-root"
  lang={audience()}
  ondblclick={fullscreen}
  data-ps=""
  data-projector={frame?.settings.projector_mode ? '' : undefined}
  style="{scaleStyle(zoom)}; {reserveStyle(reserve)}"
  use:reserveControls={(px) => (reserve = px)}
  aria-label={frame?.title ?? ta('embed.title')}
>
  {#if invalid}
    <div class="msg">
      <h1>{ta('embed.invalidTitle')}</h1>
      <p>{ta('embed.invalid')}</p>
    </div>
  {:else if !frame}
    <div class="msg" aria-busy="true"><span class="spinner"></span><span class="sr-only">{ta('common.loading')}</span></div>
  {:else}
    <SlideStage
      slide={frame.slide}
      settings={screenSettings(frame.settings)}
      results={frame.results}
      resultsVisible={frame.state.results_visible}
      revealed={frame.state.revealed}
      quiz={frame.quiz}
      timer={frame.timer}
      serverTime={frame.server_time}
      code={frame.code}
      publicURL={app.info?.public_url ?? location.origin}
      questions={frame.questions}
      reactions={frame.reactions}
      active={frame.state.active}
      respondents={frame.slide ? (frame.respondents[frame.slide.id] ?? 0) : 0}
      title={frame.title}
      join={frame.join}
      showQR={!!frame.state.join_qr}
      special={frame.special}
      replies={frame.replies}
    />
    <div class="tools">
      <ZoomControls
        {zoom}
        min={SCALE_MIN}
        max={SCALE_MAX}
        label={ta('projector.zoomControls')}
        inLabel={ta('projector.bigger')}
        outLabel={ta('projector.smaller')}
        resetLabel={ta('projector.resetHere')}
        nowLabel={ta('projector.zoomNow', { zoom })}
        canReset={zc.isLocal(shared)}
        onstep={(d) => zc.step(shared, d)}
        onreset={() => zc.reset()}
      />
    </div>
    {#if soundy}<SoundControls {sound} variant="screen" idPrefix="embed-snd" />{/if}
  {/if}
</main>

<style>
  .embed-root { position: fixed; inset: 0; background: #000; }
  .msg { display: grid; place-items: center; align-content: center; gap: 0.5rem; height: 100%; padding: 1rem; color: #fff; text-align: center; }
  .msg h1 { font-size: 1.5rem; margin: 0; }
  .msg p { margin: 0; max-width: 40ch; }
  /* Zoom controls: shown while the pointer is over the embed or a control has focus. */
  .tools { position: absolute; left: 0.6rem; bottom: 0.6rem; z-index: 50; padding: 0.2rem 0.4rem; border-radius: var(--radius); background: var(--surface); color: var(--text); box-shadow: var(--shadow); opacity: 0; transition: opacity 0.3s; }
  .embed-root:hover .tools, .tools:focus-within { opacity: 1; }
  @media (prefers-reduced-motion: reduce) { .tools { transition: none; } }
</style>
