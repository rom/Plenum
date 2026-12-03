<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { shortcutFor } from '../lib/keys';
  import { scaleStyle, screenSettings, stepScale } from '../lib/projector';
  import { app } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import { presenterLive } from '../state/presenter.svelte';
  import SlideStage from '../components/SlideStage.svelte';
  import QAList from '../components/QAList.svelte';
  import Icon from '../components/Icon.svelte';
  import BreakdownBoard from '../components/BreakdownBoard.svelte';
  import type { Breakdown } from '../lib/breakdown';
  import RehearsalBanner from '../components/RehearsalBanner.svelte';
  import SoundControls from '../components/SoundControls.svelte';
  import { soundDirector } from '../state/sound.svelte';
  import { hasSound } from '../lib/sound';

  // The audience screen: what the projector shows. It follows the presenter
  // stream but only reveals results when the presenter has made them visible.
  // With rid set it shows a rehearsal or demo run, always with its banner.
  let props: { id?: string; rid?: string } = $props();
  const rid = untrack(() => props.rid ?? '');
  const live = presenterLive(rid || untrack(() => props.id ?? ''), { rehearsal: rid !== '' });
  let qaWall = $state(false);
  let idle = $state(false);
  let idleTimer: ReturnType<typeof setTimeout> | undefined;
  const f = $derived(live.frame);

  function wake() {
    idle = false;
    clearTimeout(idleTimer);
    idleTimer = setTimeout(() => (idle = true), 2500);
  }
  wake();
  onDestroy(() => {
    live.stop();
    clearTimeout(idleTimer);
    sound.stop();
  });

  // Sound on the big screen: follows the frames; a click enables it when
  // the browser blocks autoplay.
  const sound = soundDirector('screen');
  const soundy = $derived(!!f && hasSound(f.settings.sound, [f.slide], 'screen'));
  let probed = false;
  $effect(() => {
    if (!f) return;
    sound.update({
      settings: f.settings.sound, slide: f.slide, active: f.state.active, revealed: f.state.revealed, quiz: f.quiz, timer: f.timer,
      skew: f.server_time - Date.now(), reactions: Object.values(f.reactions ?? {}).reduce((a, b) => a + b, 0), remoteMuted: !!f.state.sound_muted,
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
    else if (a === 'toggle_projector') live.projector({ enabled: !f.settings.projector_mode });
    else if (a === 'text_bigger' || a === 'text_smaller') live.projector({ scale: stepScale(f.settings.projector_scale, a === 'text_bigger' ? 1 : -1) });
    else if (a.startsWith('goto:')) live.control('goto', { index: parseInt(a.slice(5), 10) });
  }

  $effect(() => {
    if (f) document.title = `${f.title} – ${app.info?.product_name ?? 'Plenum'}`;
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
  style={scaleStyle(f?.settings.projector_scale)}
>
  {#if live.error}
    <div class="msg"><p>{rid ? t('rehearsal.gone') : live.error}</p></div>
  {:else if !f}
    <div class="msg"><span class="spinner"></span></div>
  {:else if qaWall}
    <div class="stage qa-wall" data-theme={f.settings.theme} data-font={f.settings.font}>
      <h1>{t('screen.qaTitle')}</h1>
      <QAList questions={f.questions.filter((q) => q.status === 'visible' || q.status === 'answered')} size="lg" max={10} />
    </div>
  {:else if f.overlay?.kind === 'breakdown'}
    <div class="stage overlay" data-theme={f.settings.theme} data-font={f.settings.font}>
      <BreakdownBoard bd={f.overlay.data as Breakdown} lang={f.settings.language || lang()} />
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
    />
  {/if}
  {#if f?.rehearsal}<RehearsalBanner mode={f.rehearsal.mode} variant="screen" />{/if}
  <button class="fs btn icon" onclick={fullscreen} aria-label={t('shortcut.fullscreen')}><Icon name="fullscreen" /></button>
  {#if soundy}<SoundControls {sound} variant="screen" {idle} />{/if}
</div>

<style>
  .screen-root { position: fixed; inset: 0; background: #000; }
  .screen-root.idle { cursor: none; }
  .msg { display: grid; place-items: center; height: 100%; color: #fff; font-size: 1.5rem; }
  .fs { position: fixed; left: 1rem; bottom: 1rem; opacity: 0.0; transition: opacity 0.3s; z-index: 50; }
  .screen-root:not(.idle) .fs, .fs:focus-visible { opacity: 0.85; }
  .qa-wall { height: 100%; padding: 4vh 5vw; display: grid; align-content: start; gap: 3vh; overflow: hidden; background: var(--bg-gradient); }
  .overlay { height: 100%; }
  .qa-wall h1 { font-size: clamp(1.5rem, 4vw, 5rem); margin: 0; }
</style>
