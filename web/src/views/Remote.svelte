<script lang="ts">
  import { ask } from '../state/ask.svelte';
  import { onDestroy } from 'svelte';
  import { api, ApiError } from '../lib/api';
  import { LiveStream, realtimeOptions, type ConnState } from '../lib/sse';
  import { REMOTE_STORAGE_KEY, remoteControls, remoteQuestions, takeRemoteToken } from '../lib/remote';
  import type { PresenterFrame } from '../lib/types';
  import { app, errorText, toast, uiTheme } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from '../components/Icon.svelte';
  import SlideTimer from '../components/SlideTimer.svelte';
  import FollowUpDialog from '../components/FollowUpDialog.svelte';
  import JoinQRImage from '../components/JoinQRImage.svelte';
  import { formatCode, joinURL } from '../lib/code';
  import { specialKinds } from '../lib/special';
  import { typeIcon } from '../lib/slides';
  import { joinTarget, showsCode } from '../lib/joinqr';
  import { remotePath, resultMessage, sendFollowUp, type FollowUpResult } from '../lib/followup';
  import { clampScale, stepScale, SCALE_DEFAULT, SCALE_MAX, SCALE_MIN } from '../lib/projector';
  import ZoomControls from '../components/ZoomControls.svelte';
  import { provideQRZoom } from '../state/qrzoom';

  // Phone remote for a presenter: opened from the QR code in the presenter
  // console. Authorised only by the signed remote link, never by cookies.

  function storage(): Storage | null {
    try {
      return window.sessionStorage;
    } catch {
      return null;
    }
  }

  const picked = takeRemoteToken(location.hash, storage()?.getItem(REMOTE_STORAGE_KEY) ?? null);
  const token = picked.token;
  if (picked.fromHash && token) {
    try {
      storage()?.setItem(REMOTE_STORAGE_KEY, token);
    } catch {
      /* private mode: the token stays in memory only */
    }
  }
  // Never leave the token in the address bar, history or a shared screenshot.
  if (location.hash) history.replaceState(null, '', location.pathname);

  let frame = $state<PresenterFrame | null>(null);
  // The join QR code on the phone itself, to show people up close.
  let phoneQR = $state(false);
  // Tapping it shows it full screen, as large as the phone allows.
  provideQRZoom();
  let conn = $state<ConnState>('connecting');
  let invalid = $state(!token);
  let busy = $state(false);
  const headers = () => ({ 'X-Remote-Token': token ?? '' });

  const accept = (f: PresenterFrame) => {
    if (f?.type !== 'presenter') return;
    if (frame && f.version < frame.version && f.server_time <= frame.server_time) return;
    const prev = frame?.slide?.id;
    frame = f;
    if (f.slide && f.slide.id !== prev) app.announce = f.slide.title;
  };

  function expired(e: unknown) {
    if (e instanceof ApiError && e.status === 401) {
      invalid = true;
      stream?.stop();
      try {
        storage()?.removeItem(REMOTE_STORAGE_KEY);
      } catch {
        /* ignore */
      }
      return true;
    }
    return false;
  }

  const poll = async () => {
    try {
      return await api.get<PresenterFrame>('/api/v1/remote', headers());
    } catch (e) {
      expired(e);
      throw e;
    }
  };

  let stream: LiveStream<PresenterFrame> | null = null;
  if (token) {
    const q = '?t=' + encodeURIComponent(token);
    stream = new LiveStream<PresenterFrame>({
      url: '/api/v1/remote/stream' + q,
      ...realtimeOptions(app.info?.realtime, '/api/v1/remote/ws' + q, location, typeof WebSocket !== 'undefined'),
      onFrame: accept,
      onState: (c) => (conn = c),
      poll,
    }).start();
    poll().then(accept).catch(() => {});
  }
  onDestroy(() => stream?.stop());

  async function act(action: string, extra: Record<string, unknown> = {}) {
    if (busy) return;
    busy = true;
    try {
      accept(await api.post<PresenterFrame>('/api/v1/remote/control', { action, ...extra }, headers()));
      if (navigator.vibrate) navigator.vibrate(20);
    } catch (e) {
      if (!expired(e) && !(e instanceof ApiError && e.code === 'bad_action')) toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  // Zoom of the big screen, for every open screen (persisted like the console's).
  const zoom = $derived(clampScale(frame?.settings.projector_scale));
  async function setZoom(scale: number) {
    if (busy || scale === zoom) return;
    busy = true;
    try {
      accept(await api.post<PresenterFrame>('/api/v1/remote/projector', { scale }, headers()));
    } catch (e) {
      if (!expired(e)) toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }

  // "Ask follow-up" (without AI suggestions on the phone), offered when the
  // presenter behind the link may edit the presentation too.
  let canFollowUp = $state(false);
  let fuOpen = $state(false);
  if (token) {
    api
      .get<{ allowed: boolean }>(remotePath, headers())
      .then((r) => (canFollowUp = r.allowed === true))
      .catch(() => {});
  }
  function followUpDone(r: FollowUpResult) {
    if (r.live) accept(r.live);
    const m = resultMessage(r);
    toast(t(m.key, m.params), r.anchor === 'missing' || (r.replayed && r.index < 0) ? 'error' : 'ok');
  }

  const st = $derived(frame?.state);
  const slide = $derived(frame?.slide);
  const ctl = $derived(remoteControls(slide, st, frame?.phase));
  const questions = $derived(remoteQuestions(frame?.questions));
  const pendingCount = $derived(questions.filter((q) => q.status === 'pending').length);

  $effect(() => {
    document.title = `${t('remote.title')} – ${frame?.title ?? app.info?.product_name ?? 'Plenum'}`;
  });
</script>

<main id="main" class="remote" data-theme={uiTheme()} tabindex="-1">
  {#if invalid}
    <div class="center-msg">
      <Icon name="lock" size={40} />
      <h1>{t('remote.invalidTitle')}</h1>
      <p>{t('remote.invalid')}</p>
    </div>
  {:else if !frame || !st}
    <div class="center-msg" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
  {:else}
    <header class="rhead">
      <div class="rtitle">
        <span class="muted">{t('remote.title')}</span>
        <strong>{frame.title}</strong>
      </div>
      <div class="conn {conn}" role="status">
        <span class="dot" aria-hidden="true"></span>{conn === 'open' ? t('conn.live') : conn === 'polling' ? t('conn.polling') : t('conn.reconnecting')}
      </div>
    </header>

    <section class="now" aria-labelledby="now-title">
      <p class="muted pos">
        {t('present.slideOf', { n: st.slide_index + 1, total: frame.slide_count })}
        · <Icon name="users" size={16} /> {t('present.online', { count: frame.online })}
        {#if slide && frame.respondents[slide.id]}· {t('present.responses', { count: frame.respondents[slide.id] })}{/if}
      </p>
      <h1 id="now-title" class="stitle">{slide?.title ?? ''}</h1>
      <div class="pills">
        {#if !st.active}<span class="pill">{t('remote.notStarted')}</span>{/if}
        {#if st.locked}<span class="pill"><Icon name="lock" size={14} />{t('present.votingClosed')}</span>{/if}
        {#if ctl.results && !st.results_visible}<span class="pill"><Icon name="eye-off" size={14} />{t('present.resultsHidden')}</span>{/if}
      </div>
    </section>

    <div class="nav" role="group" aria-label={t('remote.navigation')}>
      <button class="btn huge" type="button" disabled={busy || st.slide_index === 0} onclick={() => act('prev')}><Icon name="chevron-left" size={28} />{t('present.prev')}</button>
      <button class="btn huge primary" type="button" disabled={busy || st.slide_index >= frame.slide_count - 1} onclick={() => act('next')}>{t('present.next')}<Icon name="chevron-right" size={28} /></button>
    </div>

    <div class="tools" role="group" aria-label={t('present.title')}>
      {#if st.active}
        <button class="btn" type="button" disabled={busy} onclick={async () => (await ask(t('remote.stopConfirm'), { confirm: t('present.stop') })) && act('stop')}><Icon name="stop" />{t('present.stop')}</button>
      {:else}
        <button class="btn primary" type="button" disabled={busy} onclick={() => act('start')}><Icon name="play" />{t('present.start')}</button>
      {/if}
      {#if ctl.results}
        <button class="btn" type="button" aria-pressed={st.results_visible} disabled={busy} onclick={() => act(st.results_visible ? 'hide_results' : 'show_results')}>
          <Icon name={st.results_visible ? 'eye-off' : 'eye'} />{st.results_visible ? t('present.hideResults') : t('present.showResults')}
        </button>
      {/if}
      {#if ctl.lock}
        <button class="btn" type="button" aria-pressed={st.locked} disabled={busy} onclick={() => act(st.locked ? 'unlock' : 'lock')}>
          <Icon name={st.locked ? 'unlock' : 'lock'} />{st.locked ? t('present.unlock') : t('present.lock')}
        </button>
      {/if}
      {#if ctl.reveal}<button class="btn" type="button" disabled={busy} onclick={() => act('reveal')}><Icon name="sparkles" />{t('present.reveal')}</button>{/if}
      {#if ctl.phase}<button class="btn" type="button" disabled={busy} onclick={() => act('phase', { status: ctl.phase })}><Icon name={ctl.phase === 'after' ? 'shift' : 'undo'} />{t({ after: 'present.startAfter', before: 'present.backToBefore', predict: 'present.backToPredict' }[ctl.phase])}</button>{/if}
      {#if ctl.timer}<button class="btn" type="button" disabled={busy} onclick={() => act('restart_timer')}><Icon name="timer" />{t('present.restartTimer')}</button>{/if}
      {#if canFollowUp}<button class="btn" type="button" disabled={busy} onclick={() => (fuOpen = true)}><Icon name="plus" />{t('followup.ask')}</button>{/if}
      <button class="btn" type="button" aria-pressed={!!st.join_qr} disabled={busy} onclick={() => act(st.join_qr ? 'hide_join_qr' : 'show_join_qr')}><Icon name="qr" />{t('joincode.showQR')}</button>
      <button class="btn" type="button" aria-pressed={phoneQR} onclick={() => (phoneQR = !phoneQR)}><Icon name="phone" />{t('joincode.showOnPhone')}</button>
      {#each specialKinds as k (k)}
        <button class="btn" type="button" aria-pressed={st.interstitial?.kind === k} disabled={busy} onclick={() => act(st.interstitial?.kind === k ? 'special_hide' : 'special_show', { status: k })}><Icon name={typeIcon[k]} />{t('special.show.' + k)}</button>
      {/each}
    </div>

    {#if frame.timer && st.active}
      {@const tm = frame.timer}
      <div class="tools rtimer" role="group" aria-label={t('timer.controls')}>
        <SlideTimer timer={tm} serverTime={frame.server_time} announce={false} />
        {#if tm.running}
          <button class="btn" type="button" disabled={busy} onclick={() => act('timer_pause')}><Icon name="pause" />{t('timer.pause')}</button>
        {:else}
          <button class="btn" type="button" disabled={busy} onclick={() => act('timer_start')}><Icon name="timer" />{tm.expired ? t('timer.restart') : t('timer.start')}</button>
        {/if}
        <button class="btn" type="button" disabled={busy} onclick={() => act('timer_add')} title={t('timer.addLabel')}><Icon name="plus" />{t('timer.add')}</button>
        {#if tm.running || tm.expired || tm.remaining !== tm.duration * 1000}
          <button class="btn" type="button" disabled={busy} onclick={() => act('timer_stop')}><Icon name="stop" />{t('timer.stop')}</button>
        {/if}
      </div>
    {/if}

    {#if phoneQR}
      <section id="phone-qr" class="card phoneqr" aria-labelledby="phoneqr-h">
        <h2 id="phoneqr-h">{frame.join?.qr_only ? t('joincode.scan') : t('joincode.current', { code: formatCode(frame.code) })}</h2>
        <JoinQRImage url={joinTarget(frame.join, joinURL(app.info?.public_url ?? location.origin, frame.code))} code={showsCode(frame.join) ? frame.code : ''} size={280} />
        <button class="btn sm" type="button" onclick={() => (phoneQR = false)}>{t('joincode.hideOnPhone')}</button>
      </section>
    {/if}

    <section class="card" aria-labelledby="zoom-h">
      <h2 id="zoom-h">{t('projector.title')}</h2>
      <ZoomControls
        id="rzoom"
        {zoom}
        min={SCALE_MIN}
        max={SCALE_MAX}
        label={t('projector.textSize')}
        inLabel={t('projector.bigger')}
        outLabel={t('projector.smaller')}
        resetLabel={t('projector.reset')}
        nowLabel={t('projector.zoomNow', { zoom })}
        canReset={zoom !== SCALE_DEFAULT}
        onstep={(d) => setZoom(stepScale(zoom, d))}
        onreset={() => setZoom(SCALE_DEFAULT)}
      />
    </section>

    <section class="card" aria-labelledby="notes-h">
      <h2 id="notes-h">{t('present.notes')}</h2>
      {#if slide?.notes}<p class="notes">{slide.notes}</p>{:else}<p class="muted">{t('present.noNotes')}</p>{/if}
      {#if frame.next}<p class="muted upnext">{t('present.upNext')}: {frame.next.title}</p>{/if}
    </section>

    {#if frame.settings.qa_enabled || questions.length}
      <section class="card" aria-labelledby="qa-h">
        <h2 id="qa-h">{t('present.qaPanel')}{#if pendingCount}<span class="badge">{pendingCount}</span>{/if}</h2>
        {#if questions.length === 0}
          <p class="muted">{t('part.noQuestions')}</p>
        {:else}
          <ul class="qs">
            {#each questions as q (q.id)}
              <li class="q {q.status}">
                <p class="qbody">{q.body}</p>
                <p class="muted qmeta">
                  <Icon name="thumbs-up" size={14} /> {q.votes}
                  {#if q.nickname}· {q.nickname}{/if}
                  {#if q.status === 'pending'}· {t('present.pending')}{:else if q.status === 'hidden'}· {t('remote.hidden')}{:else if q.status === 'answered'}· {t('part.answeredQ')}{/if}
                </p>
                <div class="qact">
                  {#if q.status !== 'visible'}<button class="btn sm" type="button" disabled={busy} onclick={() => act('question_status', { target: q.id, status: 'visible' })}><Icon name="check" size={16} />{q.status === 'pending' ? t('present.approve') : t('present.show')}</button>{/if}
                  {#if q.status !== 'answered' && q.status !== 'pending'}<button class="btn sm" type="button" disabled={busy} onclick={() => act('question_status', { target: q.id, status: 'answered' })}>{t('present.markAnswered')}</button>{/if}
                  {#if q.status !== 'hidden'}<button class="btn sm" type="button" disabled={busy} onclick={() => act('question_status', { target: q.id, status: 'hidden' })}><Icon name="eye-off" size={16} />{t('present.hide')}</button>{/if}
                </div>
              </li>
            {/each}
          </ul>
        {/if}
      </section>
    {/if}
  {/if}
</main>

{#if canFollowUp}
  <FollowUpDialog
    bind:open={fuOpen}
    current={slide && st ? { id: slide.id, index: st.slide_index, title: slide.title } : null}
    send={(body) => sendFollowUp(api, remotePath, body, headers())}
    oninserted={followUpDone}
  />
{/if}

<style>
  .phoneqr { display: grid; justify-items: center; gap: 0.8rem; text-align: center; }
  .phoneqr h2 { margin: 0; font-size: 1.1rem; }
  .phoneqr :global(.joinqr) { width: min(280px, 80vw); }
  .remote { min-height: 100dvh; background: var(--bg); color: var(--text); padding: max(0.8rem, env(safe-area-inset-top)) 1rem max(1.5rem, env(safe-area-inset-bottom)); display: grid; gap: 1rem; align-content: start; max-width: 640px; margin: 0 auto; }
  .center-msg { min-height: 70dvh; display: grid; place-content: center; justify-items: center; text-align: center; gap: 0.6rem; }
  .center-msg h1 { font-size: 1.5rem; margin: 0; }
  .rhead { display: flex; justify-content: space-between; align-items: center; gap: 0.8rem; }
  .rtitle { display: grid; min-width: 0; line-height: 1.25; }
  .rtitle strong { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .rtitle span { font-size: 0.8rem; text-transform: uppercase; letter-spacing: 0.06em; }
  .conn { display: inline-flex; align-items: center; gap: 0.35rem; font-size: 0.85rem; font-weight: 700; color: var(--muted); flex: none; }
  .conn .dot { width: 9px; height: 9px; border-radius: 50%; background: var(--danger); }
  .conn.open .dot { background: var(--success); }
  .now { display: grid; gap: 0.4rem; }
  .pos { margin: 0; display: flex; align-items: center; gap: 0.3rem; flex-wrap: wrap; font-weight: 650; }
  .stitle { margin: 0; font-size: clamp(1.4rem, 6vw, 2rem); overflow-wrap: anywhere; }
  .pills { display: flex; gap: 0.4rem; flex-wrap: wrap; }
  .nav { display: grid; grid-template-columns: 1fr 1.4fr; gap: 0.7rem; }
  .huge { min-height: 88px; font-size: 1.25rem; font-weight: 800; justify-content: center; }
  .tools { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 0.5rem; }
  .tools .btn { min-height: 52px; justify-content: center; }
  .rtimer { align-items: center; }
  .card h2 { font-size: 0.85rem; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); margin: 0 0 0.5rem; display: flex; align-items: center; gap: 0.4rem; }
  .notes { white-space: pre-line; font-size: 1.15rem; margin: 0; }
  .upnext { margin: 0.6rem 0 0; font-weight: 650; }
  .badge { background: var(--danger); color: #fff; border-radius: 999px; padding: 0 0.45rem; font-size: 0.75rem; }
  .qs { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.6rem; }
  .q { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.7rem; display: grid; gap: 0.3rem; }
  .q.pending { border-style: dashed; border-color: var(--primary); }
  .q.hidden .qbody { color: var(--muted); }
  .qbody { margin: 0; font-weight: 650; overflow-wrap: anywhere; }
  .qmeta { margin: 0; font-size: 0.85rem; display: flex; align-items: center; gap: 0.3rem; flex-wrap: wrap; }
  .qact { display: flex; gap: 0.4rem; flex-wrap: wrap; }
  .qact .btn { min-height: 44px; }
</style>
