<script lang="ts">
  import { onDestroy, setContext, untrack } from 'svelte';
  import { shortcutFor } from '../lib/keys';
  import { scaleStyle, screenSettings, SCALE_MAX, SCALE_MIN } from '../lib/projector';
  import { store } from '../lib/storage';
  import { createScreenZoom, ZOOM_CONTEXT, type ZoomSlot } from '../lib/zoom';
  import ZoomControls from '../components/ZoomControls.svelte';
  import { app, navigate } from '../state/app.svelte';
  import { audienceLang, audienceT, provideAudience, tPresenter } from '../state/audience.svelte';
  import { presenterLive } from '../state/presenter.svelte';
  import SlideStage from '../components/SlideStage.svelte';
  import QAList from '../components/QAList.svelte';
  import Icon from '../components/Icon.svelte';
  import BreakdownBoard from '../components/BreakdownBoard.svelte';
  import type { Breakdown } from '../lib/breakdown';
  import RehearsalBanner from '../components/RehearsalBanner.svelte';
  import ProgressMeter from '../components/ProgressMeter.svelte';
  import { fromView, hiddenNow, progressSettings } from '../lib/progress';
  import { brandingVars, styleString } from '../lib/color';
  import { decorationOf } from '../state/themes.svelte';
  import SoundControls from '../components/SoundControls.svelte';
  import { soundDirector } from '../state/sound.svelte';
  import { hasSound } from '../lib/sound';
  import { breakEnded, secondsUntil } from '../lib/special';
  import { fit } from '../lib/fit';
  import { reserveControls, reserveStyle } from '../lib/overlays';
  import { provideQRZoom } from '../state/qrzoom';
  import { throttle } from '../lib/replynav';
  import { fxState } from '../lib/effects';

  // The audience screen: what the projector shows. It follows the presenter
  // stream but only reveals results when the presenter has made them visible.
  // With rid set it shows a rehearsal or demo run, always with its banner.
  let props: { id?: string; rid?: string } = $props();
  // The presenter can click the join QR code to enlarge it in this window;
  // nothing is sent, so the phones and the console do not change.
  provideQRZoom();
  const rid = untrack(() => props.rid ?? '');
  const live = presenterLive(rid || untrack(() => props.id ?? ''), { rehearsal: rid !== '' });
  let qaWall = $state(false);
  let qaDropped = $state(0);
  let idle = $state(false);
  // Height kept free at the bottom of the stage for the overlay controls
  // (lib/overlays.ts).
  let reserve = $state(0);
  let idleTimer: ReturnType<typeof setTimeout> | undefined;
  const f = $derived(live.frame);
  // What the projector shows is in the audience's language; the hover
  // tools (full screen, zoom) are the presenter's and stay in theirs.
  provideAudience(() => f?.settings.language);
  const ta = audienceT();
  const audience = audienceLang();
  // The progress meter, when the presenter also wants it on the big screen
  // (presenter pace; the server sends no position for self-paced surveys).
  const progSet = $derived(progressSettings(f?.settings.progress));
  const meter = $derived.by(() => {
    if (!f || !progSet?.on_screen || !f.state.active || qaWall || f.overlay || f.state.join_qr || f.special) return null;
    if (hiddenNow(progSet, f.slide?.type, f.quiz, f.slide?.timer_show === 'phones' ? null : f.timer)) return null;
    return fromView(f.progress, progSet.count);
  });

  // Zoom: the presenter's (settings.projector_scale, changed from the
  // console or remote) unless this window was zoomed on its own, which is
  // remembered on this device until the presenter zooms again.
  const zslot = $state<ZoomSlot>({ local: null });
  const zc = createScreenZoom(store, zslot);
  const shared = $derived(f?.settings.projector_scale);
  $effect(() => {
    if (!f) return;
    zc.load(f.id);
    zc.follow(shared);
  });
  const zoom = $derived(zc.zoom(shared));
  setContext(ZOOM_CONTEXT, () => zoom / 100);

  // The presenter can scroll the reply list and zoom a reply right here
  // (wheel, arrow keys, a click); every big screen follows. Scrolling is
  // sent at most four times a second.
  const scrollSync = throttle((top: number) => live.control('replies_scroll', { index: top }), 250);

  function wake() {
    idle = false;
    clearTimeout(idleTimer);
    idleTimer = setTimeout(() => (idle = true), 2500);
  }
  wake();
  onDestroy(() => {
    live.stop();
    scrollSync.cancel();
    clearTimeout(idleTimer);
    sound.stop();
  });

  // Sound on the big screen: follows the frames; a click enables it when
  // the browser blocks autoplay.
  const sound = soundDirector('screen');
  const soundy = $derived(!!f && (hasSound(f.settings.sound, [f.slide], 'screen') || !!f.special?.break_sound));
  // The end of a break plays the pause slide's sound once, here only.
  let breakLeft: number | null = null;
  $effect(() => {
    const sp = f?.special;
    if (!sp || sp.kind !== 'pause' || !sp.until || !sp.break_sound) {
      breakLeft = null;
      return;
    }
    const skew = f!.server_time - Date.now();
    const src = sp.break_sound;
    const until = sp.until;
    const check = () => {
      const left = secondsUntil(until, Date.now() + skew);
      if (breakEnded(breakLeft, left)) sound.cue(src);
      breakLeft = left;
    };
    check();
    const id = setInterval(check, 500);
    return () => clearInterval(id);
  });
  let probed = false;
  $effect(() => {
    if (!f) return;
    sound.update({
      settings: f.settings.sound, slide: f.slide, active: f.state.active, revealed: f.state.revealed, quiz: f.quiz, timer: f.slide?.timer_show === 'phones' ? undefined : f.timer,
      skew: f.server_time - Date.now(), reactions: Object.values(f.reactions ?? {}).reduce((a, b) => a + b, 0), remoteMuted: !!f.state.sound_muted,
      slideAt: f.state.slide_at, revealAt: f.state.reveal_at, clock: f.timer,
    });
    if (soundy && !probed) {
      probed = true;
      void sound.probe();
    }
  });

  function fullscreen() {
    if (document.fullscreenElement) document.exitFullscreen();
    else document.documentElement.requestFullscreen?.();
  }

  // Presentation clickers send PageUp/PageDown: the screen window can be
  // driven directly when it is the focused window.
  function onKey(e: KeyboardEvent) {
    // Esc closes an open dialog first, then the answer shown large.
    if (e.key === 'Escape' && f?.replies?.zoom && !e.defaultPrevented && !document.querySelector('dialog[open]')) {
      e.preventDefault();
      live.control('replies_unzoom');
      return;
    }
    const a = shortcutFor(e);
    if (!a || !f) return;
    e.preventDefault();
    const st = f.state;
    if (a === 'next') live.control('next');
    else if (a === 'prev') live.control('prev');
    else if (a === 'toggle_results') live.control(st.results_visible ? 'hide_results' : 'show_results');
    else if (a === 'hide_results') live.control('hide_results');
    else if (a === 'toggle_lock') live.control(st.locked ? 'unlock' : 'lock');
    else if (a === 'fullscreen') fullscreen();
    else if (a === 'toggle_qa') qaWall = !qaWall;
    else if (a === 'start_stop') live.control(st.active ? 'stop' : 'start');
    else if (a === 'toggle_timer' && f.timer) live.control(f.timer.running ? 'timer_pause' : 'timer_start');
    else if (a === 'toggle_join_qr') live.control(st.join_qr ? 'hide_join_qr' : 'show_join_qr');
    else if (a === 'special_start' || a === 'special_pause' || a === 'special_end') {
      // The screen window has no dialog: a break gets its default length.
      const kind = a === 'special_start' ? 'start' : a === 'special_pause' ? 'pause' : 'end';
      if (st.interstitial?.kind === kind) live.control('special_hide');
      else live.control('special_show', { status: kind });
    }
    else if (a === 'toggle_projector') live.projector({ enabled: !f.settings.projector_mode });
    else if (a === 'text_bigger' || a === 'text_smaller') zc.step(shared, a === 'text_bigger' ? 1 : -1);
    else if (a === 'zoom_reset') zc.reset();
    else if (a.startsWith('goto:')) live.control('goto', { index: parseInt(a.slice(5), 10) });
  }

  $effect(() => {
    if (f) document.title = `${f.title} – ${app.info?.product_name ?? 'Plenum'}`;
  });

  // The presenter followed a link (or went on to the next presentation):
  // the big screen follows to the presentation the audience went to.
  $effect(() => {
    const fw = f?.state.forward;
    if (!rid && f && !f.state.active && fw?.id) navigate('/screen/' + encodeURIComponent(fw.id), true);
  });
</script>

<svelte:window onkeydown={onKey} onmousemove={wake} />

<div
  class="screen-root"
  class:idle
  ondblclick={fullscreen}
  role="presentation"
  data-ps=""
  data-projector={f?.settings.projector_mode ? '' : undefined}
  style="{scaleStyle(zoom)}; {reserveStyle(reserve)}"
  use:reserveControls={(px) => (reserve = px)}
>
  {#if live.error}
    <div class="msg"><p>{rid ? ta('rehearsal.gone') : live.error}</p></div>
  {:else if !f}
    <div class="msg"><span class="spinner"></span></div>
  {:else if qaWall}
    <div class="stage qa-wall" lang={audience()} data-theme={f.settings.theme} data-font={f.settings.font}>
      <h1>{ta('screen.qaTitle')}</h1>
      <div class="qa-fit" use:fit={{ items: '.qa > li', onhidden: (n) => (qaDropped = n) }}>
        <QAList questions={f.questions.filter((q) => q.status === 'visible' || q.status === 'answered')} size="lg" max={10} />
        {#if qaDropped > 0}<p class="more">{ta('screen.more', { count: qaDropped })}</p>{/if}
      </div>
    </div>
  {:else if f.overlay?.kind === 'breakdown'}
    <div class="stage overlay" lang={audience()} data-theme={f.settings.theme} data-font={f.settings.font}>
      <BreakdownBoard bd={f.overlay.data as Breakdown} lang={audience()} />
    </div>
  {:else}
    <SlideStage
      slide={f.slide}
      settings={screenSettings(f.settings)}
      results={f.results}
      resultsVisible={f.state.results_visible}
      revealed={f.state.revealed}
      quiz={f.quiz}
      timer={f.timer}
      video={f.video}
      serverTime={f.server_time}
      code={f.rehearsal && !f.rehearsal.allow_join ? '' : f.code}
      publicURL={app.info?.public_url ?? location.origin}
      questions={f.questions}
      reactions={f.reactions}
      active={f.state.active}
      respondents={f.slide ? (f.respondents[f.slide.id] ?? 0) : 0}
      title={f.title}
      join={f.join}
      showQR={!!f.state.join_qr}
      special={f.special}
      spread={!!f.state.spread_screen}
      replies={f.replies}
      onscroll={(top) => scrollSync.push(top)}
      onpick={(id) => live.control('replies_zoom', { target: id })}
      onunzoom={() => live.control('replies_unzoom')}
      fx={fxState(f.state, f.timer, f.quiz, f.server_time)}
    />
  {/if}
  {#if f && meter && progSet}
    {@const ss = screenSettings(f.settings)}
    <div class="smeter" lang={audience()} data-theme={ss.theme} data-font={ss.font} data-decoration={decorationOf(ss.theme)} style={styleString(brandingVars(ss.primary_color, ss.accent_color))}>
      <ProgressMeter progress={meter} design={progSet.design} lang={audience()} size="screen" />
    </div>
  {/if}
  {#if f?.rehearsal}<RehearsalBanner mode={f.rehearsal.mode} variant="screen" />{/if}
  <div class="tools">
    <button class="btn icon" onclick={fullscreen} aria-label={tPresenter('shortcut.fullscreen')}><Icon name="fullscreen" /></button>
    {#if f}
      <ZoomControls
        zoom={zoom}
        min={SCALE_MIN}
        max={SCALE_MAX}
        label={tPresenter('projector.zoomControls')}
        inLabel={tPresenter('projector.bigger')}
        outLabel={tPresenter('projector.smaller')}
        resetLabel={tPresenter('projector.resetHere')}
        nowLabel={tPresenter('projector.zoomNow', { zoom })}
        canReset={zc.isLocal(shared)}
        onstep={(d) => zc.step(shared, d)}
        onreset={() => zc.reset()}
      />
    {/if}
  </div>
  {#if soundy}<SoundControls {sound} variant="screen" {idle} />{/if}
</div>

<style>
  .screen-root { position: fixed; inset: 0; background: #000; }
  .screen-root.idle { cursor: none; }
  .msg { display: grid; place-items: center; height: 100%; color: #fff; font-size: 1.5rem; }
  /* Full screen and zoom: shown while the mouse moves or a control has focus. */
  .tools { position: fixed; left: 1rem; bottom: 1rem; z-index: 50; display: flex; align-items: center; gap: 0.5rem; padding: 0.3rem 0.5rem; border-radius: var(--radius); background: var(--surface); color: var(--text); box-shadow: var(--shadow); opacity: 0; transition: opacity 0.3s; }
  .screen-root:not(.idle) .tools, .tools:focus-within { opacity: 0.92; }
  .tools:hover, .tools:focus-within { opacity: 1; }
  @media (prefers-reduced-motion: reduce) { .tools { transition: none; } }
  .qa-wall { height: 100%; padding: 4vh 5vw max(4vh, var(--ctl-reserve, 0px)); display: grid; grid-template-rows: auto minmax(0, 1fr); gap: 3vh; overflow: hidden; background: var(--bg-gradient); }
  /* Only the questions that fit, the most upvoted first; the rest are counted. */
  .qa-fit { min-height: 0; overflow: hidden; }
  .qa-fit .more { margin: 0.6em 0 0; text-align: center; color: var(--muted); font-weight: 700; font-size: clamp(1rem, 1.6vw, 2rem); }
  .overlay { height: 100%; }
  /* Always at the bottom centre, away from the join bar at the top (the position setting is for phones). */
  .smeter { position: fixed; left: 50%; bottom: 0.8rem; translate: -50% 0; z-index: 40; width: min(44vw, 760px); padding: 0.5em 1.1em; border-radius: 999px; background: var(--surface); color: var(--text); box-shadow: var(--shadow); font-size: calc(1rem * var(--ps, 1)); }
  .qa-wall h1 { font-size: clamp(1.5rem, 4vw, 5rem); margin: 0; }
</style>
