<script lang="ts">
  import { ask, askText } from '../state/ask.svelte';
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../lib/api';
  import { formatCode, joinURL } from '../lib/code';
  import { codeCopyText, copyText } from '../lib/clipboard';
  import { shortcutFor } from '../lib/keys';
  import { help, openHelp, toggleHelp } from '../state/help.svelte';
  import { clampScale, stepScale, SCALE_DEFAULT, SCALE_MAX, SCALE_MIN } from '../lib/projector';
  import { isInteractive, typeIcon } from '../lib/slides';
  import { BREAK_STEP, DEFAULT_BREAK_MINUTES, deckSlide, parseMinutes, specialKinds } from '../lib/special';
  import type { SpecialKind } from '../lib/types';
  import { visibleStep } from '../lib/timer';
  import type { PresPermissions, Presentation, Slide } from '../lib/types';
  import { aiStatus } from '../lib/ai';
  import { consolePath, resultMessage, sendFollowUp, type FollowUpResult } from '../lib/followup';
  import FollowUpDialog from '../components/FollowUpDialog.svelte';
  import { app, errorText, navigate, toast, uiTheme } from '../state/app.svelte';
  import { MAX_AUTO_HOPS, autoAllowed, canFollow, followLink, goBack, linkLabel, linkRefs, problemKey, refKey, resolveLinks, targetText, type LinkInfo, type SlideLink } from '../lib/links';
  import { t, lang } from '../state/i18n.svelte';
  import { formatDateTime } from '../lib/format';
  import { presenterLive } from '../state/presenter.svelte';
  import { EFFECT_GROUPS, type EffectKind } from '../lib/effects';
  import SlideStage from '../components/SlideStage.svelte';
  import SlideTimer from '../components/SlideTimer.svelte';
  import QAModerator from '../components/QAModerator.svelte';
  import type { Person } from '../lib/qa';
  import OpenTextWall from '../components/OpenTextWall.svelte';
  import ReplyNavigator from '../components/ReplyNavigator.svelte';
  import { clampTop, screenReplies, scrollsReplies, throttle, zoomsReplies } from '../lib/replynav';
  import TextThemes from '../components/TextThemes.svelte';
  import MergedWords from '../components/MergedWords.svelte';
  import AIInsights from '../components/AIInsights.svelte';
  import Breakdown from '../components/Breakdown.svelte';
  import Modal from '../components/Modal.svelte';
  import EmbedDialog from '../components/EmbedDialog.svelte';
  import UseInDialog from '../components/UseInDialog.svelte';
  import { isPuzzle } from '../lib/puzzles';
  import PuzzleControls from '../components/PuzzleControls.svelte';
  import Icon from '../components/Icon.svelte';
  import VideoControls from '../components/VideoControls.svelte';
  import GradingQueue from '../components/GradingQueue.svelte';
  import RehearsalBar from '../components/RehearsalBar.svelte';
  import { screenURL, type RehearsalSummary } from '../lib/rehearsal';
  import JoinCodeDialog from '../components/JoinCodeDialog.svelte';
  import ZoomControls from '../components/ZoomControls.svelte';
  import SoundControls from '../components/SoundControls.svelte';
  import { soundDirector } from '../state/sound.svelte';
  import { eventOn, hasSound, trackFor } from '../lib/sound';
  import { provideQRZoom } from '../state/qrzoom';
  import SpreadView from '../components/SpreadView.svelte';
  import ReactionTotals from '../components/ReactionTotals.svelte';
  import CohostBar from '../components/CohostBar.svelte';
  import { consoleSpread, setConsoleSpread } from '../lib/spread';

  // With rid set this is the console of a rehearsal or demo run: the same
  // controls drive a private, unsaved copy with a simulated audience.
  let props: { id?: string; rid?: string } = $props();
  // Join QR codes in the console can be enlarged here, for this window only.
  provideQRZoom();
  const rid = untrack(() => props.rid ?? '');
  const rehearsing = rid !== '';
  const live = presenterLive(rehearsing ? rid : untrack(() => props.id ?? ''), { rehearsal: rehearsing });
  onDestroy(() => {
    live.stop();
    consoleSound.stop();
  });
  // The console plays only the Q&A sound (when set to "presenter console").
  const consoleSound = soundDirector('console');
  let summary = $state<RehearsalSummary | null>(null);
  $effect(() => {
    if (summary) live.stop();
  });

  let pres = $state<Presentation | null>(null);
  // The real presentation (slide list): known from the frame in a rehearsal.
  const realId = untrack(() => props.id ?? '');
  const id = $derived(rehearsing ? (live.frame?.rehearsal?.presentation_id ?? '') : realId);
  $effect(() => {
    if (id && !untrack(() => pres)) api.get<Presentation>('/api/v1/presentations/' + id).then((p) => (pres = p)).catch(() => {});
  });

  // "Show spread": the presenter's own view (remembered in this browser);
  // the big screen shows it only on the separate "on the big screen" toggle.
  let showSpread = $state(consoleSpread());
  function toggleSpread() {
    showSpread = !showSpread;
    setConsoleSpread(showSpread);
  }
  let tab = $state<'qa' | 'entries' | 'words' | 'grading'>('qa');
  let showQA = $state(true);
  let copied = $state(false);

  const f = $derived(live.frame);
  const st = $derived(f?.state);
  const slide = $derived(f?.slide);
  const navItems = $derived(
    f && slide && zoomsReplies(slide.type)
      ? screenReplies({ type: slide.type, entries: f.results?.entries, questions: f.questions, resultsVisible: !!st?.results_visible, revealed: f.results?.prediction?.phase === 'reflect' })
      : [],
  );
  const publicURL = $derived(app.info?.public_url ?? location.origin);
  const pendingQs = $derived((f?.questions ?? []).filter((q) => q.status === 'pending').length);
  const isQuiz = $derived(slide?.type === 'quiz');
  const respondents = $derived(slide && f ? (f.respondents[slide.id] ?? 0) : 0);
  const hiddenSet = $derived(new Set(f?.hidden_slides ?? []));
  const canPrev = $derived(!!f && !!st && visibleStep(st.slide_index, -1, f.slide_count, f.hidden_slides) >= 0);
  const canNext = $derived(!!f && !!st && visibleStep(st.slide_index, 1, f.slide_count, f.hidden_slides) >= 0);
  const tm = $derived(f?.timer);
  const sndSet = $derived(f?.settings.sound);
  const allSlides = $derived<({ sound?: import('../lib/sound').SlideSound } | undefined)[]>([...(pres?.slides ?? []), f?.slide]);
  const screenSound = $derived(hasSound(sndSet, allSlides, 'screen'));
  const phoneSound = $derived(hasSound(sndSet, allSlides, 'phone'));
  const qaSound = $derived(eventOn(sndSet, 'qa_question', 'console'));
  const screenTrack = $derived(trackFor(slide, sndSet, 'screen'));
  // Visual effects: the switch shows when a slide of the deck has one.
  const hasEffects = $derived(!!f?.slide?.effect || !!pres?.slides.some((x) => !!x.effect));
  // "Play effect now": the slide's own effect ('') or a chosen kind, once on
  // every big screen (phones only where the slide's effect plays on phones).
  let playKind = $state<EffectKind | ''>('');
  const playChoice = $derived<EffectKind | ''>(playKind === '' && !f?.slide?.effect ? 'confetti' : playKind);
  let playMsg = $state('');
  let playBusy = $state(false);
  async function playNow() {
    if (playBusy || !f) return;
    const kind = playChoice || f.slide?.effect?.kind;
    const before = f.state.effect_play?.seq ?? 0;
    playBusy = true;
    playMsg = '';
    try {
      await act('effect_play', playChoice ? { target: playChoice } : {});
      if ((live.frame?.state.effect_play?.seq ?? 0) !== before && kind) playMsg = t('effects.playNowDone', { name: t('effects.kind.' + kind) });
    } finally {
      playBusy = false;
    }
  }
  $effect(() => {
    if (!f || !qaSound) return;
    consoleSound.update({ settings: sndSet, active: f.state.active, questions: f.questions.length, slide: undefined });
  });

  /** Slides whose text entries the presenter moderates. */
  const moderatesEntries = (s: Slide | undefined) => s?.type === 'open_text' || s?.type === 'quadrant_notes' || s?.type === 'prediction';
  $effect(() => {
    if (moderatesEntries(slide)) tab = 'entries';
    else if (slide?.type === 'word_cloud') tab = 'words';
    else if (slide?.type === 'qa') tab = 'qa';
    else if (isGraded) tab = 'grading';
  });
  const isGraded = $derived(slide?.type === 'quiz' && slide.quiz_kind === 'graded');

  function act(action: string, extra: Record<string, unknown> = {}) {
    return live.control(action, extra);
  }

  // "New session": the same deck again from empty results; earlier
  // sessions keep theirs (Sessions, Results).
  async function newRun() {
    if (!(await ask(t('runs.rerunConfirmLive'), { confirm: t('runs.rerun') }))) return;
    try {
      await api.post('/api/v1/presentations/' + id + '/sessions', {});
      toast(t('runs.rerunDone'));
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  // The big screen's reply list: scrolled and zoomed from the console's
  // preview and its reply navigator (lib/replynav.ts).
  const previewScroll = throttle((top: number) => act('replies_scroll', { index: top }), 250);
  onDestroy(() => previewScroll.cancel());

  function openScreen() {
    if (rehearsing) window.open(screenURL(rid), 'plenum-rehearsal-screen', 'popup,width=1280,height=720');
    else window.open('/screen/' + id, 'plenum-screen-' + id, 'popup,width=1280,height=720');
  }

  // The code pill in the header: clicking the code shows (or hides) the
  // join code and QR on the big screen; the link button copies the code,
  // the copy button the join link. When the browser refuses the clipboard
  // the text is shown selected in a read-only field instead.
  const joinLink = $derived(f ? (f.join?.qr_only && f.join.url ? f.join.url : joinURL(publicURL, f.code)) : '');
  let manualCopy = $state('');
  async function copy(text: string, done: string) {
    if (!text) return;
    if (await copyText(text)) {
      manualCopy = '';
      copied = true;
      setTimeout(() => (copied = false), 1800);
      toast(done);
    } else {
      manualCopy = text;
      toast(t('present.copyManual'), 'error');
    }
  }
  function copyCode() {
    if (f) copy(codeCopyText(f.code, qrOnly, joinLink), qrOnly ? t('present.linkCopied') : t('present.codeCopied'));
  }
  function copyJoinLink() {
    copy(joinLink, t('present.linkCopied'));
  }
  function toggleCodeOnScreen() {
    if (st) act(st.join_qr ? 'hide_join_qr' : 'show_join_qr');
  }
  function selectAll(node: HTMLInputElement) {
    node.focus();
    node.select();
  }

  function onKey(e: KeyboardEvent) {
    // While the help is open its own keys apply; "?" closes it again.
    if (help.open && e.key !== '?') return;
    // Esc closes an open dialog first, then the answer shown large.
    if (e.key === 'Escape' && f?.replies?.zoom && !e.defaultPrevented && !document.querySelector('dialog[open]')) {
      e.preventDefault();
      act('replies_unzoom');
      return;
    }
    const a = shortcutFor(e);
    if (!a || !st) return;
    e.preventDefault();
    switch (a) {
      case 'next':
        nextOrChain();
        break;
      case 'prev':
        act('prev');
        break;
      case 'toggle_results':
        act(st.results_visible ? 'hide_results' : 'show_results');
        break;
      case 'hide_results':
        act('hide_results');
        break;
      case 'toggle_lock':
        act(st.locked ? 'unlock' : 'lock');
        break;
      case 'start_stop':
        act(st.active ? 'stop' : 'start');
        break;
      case 'toggle_timer':
        if (tm) act(tm.running ? 'timer_pause' : 'timer_start');
        break;
      case 'fullscreen':
        if (document.fullscreenElement) document.exitFullscreen();
        else document.documentElement.requestFullscreen?.();
        break;
      case 'toggle_qa':
        showQA = !showQA;
        break;
      case 'toggle_join_qr':
        act(st.join_qr ? 'hide_join_qr' : 'show_join_qr');
        break;
      case 'special_start':
        toggleSpecial('start');
        break;
      case 'special_pause':
        toggleSpecial('pause');
        break;
      case 'special_end':
        toggleSpecial('end');
        break;
      case 'toggle_projector':
        live.projector({ enabled: !f?.settings.projector_mode });
        break;
      case 'text_bigger':
        bump(1);
        break;
      case 'text_smaller':
        bump(-1);
        break;
      case 'zoom_reset':
        if (f && scale !== SCALE_DEFAULT) live.projector({ scale: SCALE_DEFAULT });
        break;
      case 'help':
        toggleHelp('console');
        break;
      case 'close':
        break;
      default:
        if (a.startsWith('goto:')) act('goto', { index: parseInt(a.slice(5), 10) });
    }
  }

  // Start, pause and end screens at any time (W, B, E): shown over the
  // deck on the big screen and phones until hidden again; a break asks
  // for its length first (the deck's pause slide gives the default).
  const specialKey: Record<SpecialKind, string> = { start: 'W', pause: 'B', end: 'E' };
  const inter = $derived(st?.interstitial);
  const breakOn = $derived(inter?.kind === 'pause' || (!inter && slide?.type === 'pause' && !!st?.break_until));
  async function toggleSpecial(kind: SpecialKind) {
    if (!st) return;
    if (inter?.kind === kind) {
      act('special_hide');
      return;
    }
    if (kind !== 'pause') {
      act('special_show', { status: kind });
      return;
    }
    const def = deckSlide(pres?.slides, 'pause')?.break_minutes || DEFAULT_BREAK_MINUTES;
    const raw = await askText(t('special.askMinutes'), { title: t('special.show.pause'), label: t('special.minutesLabel'), value: String(def), confirm: t('special.startBreak') });
    if (raw === null) return;
    const mins = parseMinutes(raw);
    if (mins === null) {
      toast(t('special.badMinutes'), 'error');
      return;
    }
    act('special_show', { status: 'pause', index: mins });
  }

  // Big screen: projector mode and zoom, switched live (persisted).
  const scale = $derived(clampScale(f?.settings.projector_scale));
  function bump(dir: 1 | -1) {
    if (f) live.projector({ scale: stepScale(f.settings.projector_scale, dir) });
  }

  // Session code and QR join link.
  let codeOpen = $state(false);
  const qrOnly = $derived(!!f?.join?.qr_only);

  // Embed link: the big screen for PowerPoint, Teams, Zoom and iframes.
  let embedOpen = $state(false);
  // "Use in…": steps, links and packages for PowerPoint, Google Slides,
  // Teams and Zoom.
  let useInOpen = $state(false);

  // Phone remote: a signed, expiring link shown as a QR code.
  let remoteOpen = $state(false);
  let remote = $state<{ url: string; qr: string; expires_at: number } | null>(null);
  let remoteBusy = $state(false);
  async function openRemote() {
    remoteOpen = true;
    if (remote && remote.expires_at > Date.now() + 60_000) return;
    remoteBusy = true;
    try {
      remote = await api.post('/api/v1/presentations/' + id + '/remote', {});
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
      remoteOpen = false;
    } finally {
      remoteBusy = false;
    }
  }
  async function revokeRemote() {
    if (!(await ask(t('remote.revokeConfirm'), { danger: true, confirm: t('remote.revoke') }))) return;
    try {
      await api.del('/api/v1/presentations/' + id + '/remote');
      remote = null;
      remoteOpen = false;
      toast(t('remote.revoked'));
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }
  const expiresText = $derived(remote ? formatDateTime(remote.expires_at, lang()) : '');

  // "Ask follow-up": insert a question after the current slide without the
  // editor. Offered to people who may edit the presentation and present it.
  // Not offered in a rehearsal: the run is a throwaway copy.
  let perms = $state<PresPermissions | null>(null);
  let aiOn = $state(false);
  if (!rehearsing) {
    api.get<PresPermissions>(`/api/v1/presentations/${realId}/permissions`).then((p) => (perms = p)).catch(() => {});
    aiStatus(api).then((s) => (aiOn = s.enabled));
  }
  const canFollowUp = $derived(!!perms?.actions.write && !!perms?.actions.present);
  let fuOpen = $state(false);
  const fuCurrent = $derived(slide && st ? { id: slide.id, index: st.slide_index, title: slide.title } : null);
  function followUpDone(r: FollowUpResult) {
    if (r.presentation) pres = r.presentation;
    const m = resultMessage(r);
    // toast() also announces it (aria-live).
    toast(t(m.key, m.params), r.anchor === 'missing' || (r.replayed && r.index < 0) ? 'error' : 'ok');
  }
  // The slide list follows structural changes made elsewhere (an editor, or
  // a follow-up inserted from the phone remote).
  $effect(() => {
    const n = f?.slide_count;
    if (n !== undefined && pres && id && n !== pres.slides.length) {
      api.get<Presentation>('/api/v1/presentations/' + id).then((p) => (pres = p)).catch(() => {});
    }
  });

  // Links to other presentations on the current slide (presenter only):
  // following one moves the live session there, phones and big screen
  // follow; the way back is kept as a breadcrumb.
  let linkInfo = $state(new Map<string, LinkInfo>());
  let linkBusy = $state(false);
  $effect(() => {
    const refs = linkRefs(slide ? [slide] : []).filter((r) => !untrack(() => linkInfo).has(refKey(r)));
    if (!refs.length || rehearsing) return;
    resolveLinks(api, refs)
      .then((m) => (linkInfo = new Map([...untrack(() => linkInfo), ...m])))
      .catch(() => {});
  });
  const infoOf = (l: SlideLink) => linkInfo.get(refKey({ presentation: l.presentation, slide: l.slide || undefined }));
  async function follow(l: SlideLink) {
    if (!f || !st || !slide || linkBusy) return;
    linkBusy = true;
    try {
      const r = await followLink(api, { from: { id, slide: slide.id, title: f.title }, stack: st.link_stack, to: l.presentation, slide: l.slide, via: 'link' });
      if (!r.slideFound) toast(t('links.slideGone'), 'error');
      navigate('/present/' + encodeURIComponent(l.presentation));
    } catch (e) {
      toast(errorText(e, t('links.followFailed')), 'error');
      linkInfo = new Map();
    } finally {
      linkBusy = false;
    }
  }
  async function back() {
    if (!st?.link_stack?.length || linkBusy) return;
    linkBusy = true;
    try {
      const to = await goBack(api, id, st.link_stack);
      if (to) navigate('/present/' + encodeURIComponent(to.id));
    } catch (e) {
      toast(errorText(e, t('links.backFailed')), 'error');
    } finally {
      linkBusy = false;
    }
  }
  async function clearTrail() {
    if (await ask(t('links.clearConfirm'), { confirm: t('links.clearTrail') })) act('link_clear');
  }
  const trail = $derived(st?.link_stack ?? []);
  const lastStep = $derived(trail.at(-1));

  // The next presentation (settings.next): offered when the presenter
  // passes the last slide or ends the session; in automatic mode it starts
  // after a countdown the presenter can cancel. After MAX_AUTO_HOPS
  // automatic starts in a row the presenter starts it by hand.
  const next = $derived(rehearsing ? undefined : f?.settings.next);
  let chainInfo = $state<LinkInfo | undefined>();
  $effect(() => {
    const n = next?.presentation;
    chainInfo = undefined;
    if (!n) return;
    resolveLinks(api, [{ presentation: n }])
      .then((m) => (chainInfo = m.get(n + '/')))
      .catch(() => {});
  });
  const chainReady = $derived(!!next && canFollow(chainInfo));
  const chainTitle = $derived(chainInfo?.title || next?.title || t('links.unknown'));
  const autoOk = $derived(autoAllowed(next, st?.link_stack));
  // Whether the presenter ended the session in this console (not: opened
  // the console of a presentation that is not running).
  let ended = $state(false);
  let wasActive = false;
  let countdown = $state<number | null>(null);
  let countTimer: ReturnType<typeof setInterval> | undefined;
  $effect(() => {
    const a = !!st?.active;
    if (wasActive && !a && !st?.forward) {
      ended = true;
      if (untrack(() => chainReady && autoOk)) startCountdown();
    }
    if (a) ended = false;
    wasActive = a;
  });
  // Going back from the last slide cancels a countdown.
  $effect(() => {
    if (st?.active && canNext && untrack(() => countdown) !== null) stopCountdown();
  });
  const showChain = $derived(!!next && !!st && !(st.forward && !st.active) && ((st.active && !canNext) || ended));
  function startCountdown() {
    stopCountdown();
    countdown = next?.delay ?? 10;
    countTimer = setInterval(() => {
      if (countdown === null) return;
      countdown -= 1;
      if (countdown <= 0) followChain('auto');
    }, 1000);
  }
  function stopCountdown() {
    clearInterval(countTimer);
    countTimer = undefined;
    countdown = null;
  }
  onDestroy(stopCountdown);
  function nextOrChain() {
    if (canNext) act('next');
    else if (chainReady && countdown === null) {
      if (autoOk) startCountdown();
      else followChain('chain');
    }
  }
  async function followChain(via: 'chain' | 'auto') {
    stopCountdown();
    if (!f || !st || !next || linkBusy) return;
    linkBusy = true;
    try {
      await followLink(api, { from: { id, slide: slide?.id, title: f.title }, stack: st.link_stack, to: next.presentation, via });
      navigate('/present/' + encodeURIComponent(next.presentation));
    } catch (e) {
      toast(errorText(e, t('links.followFailed')), 'error');
    } finally {
      linkBusy = false;
    }
  }

  // People questions can be assigned to (names for the Q&A panel).
  let people = $state<Person[]>([]);
  if (!rehearsing) api.get<Person[]>(`/api/v1/presentations/${realId}/qa/assignees`).then((p) => (people = p)).catch(() => {});
</script>

<svelte:window onkeydown={onKey} />

<div class="present" data-theme={uiTheme()}>
  <header class="bar">
    {#if !rehearsing}<a class="btn ghost icon" href="/dashboard" aria-label={t('common.back')}><Icon name="chevron-left" /></a>{/if}
    <div class="ttl">
      <h1>{f?.title ?? pres?.title ?? ''}</h1>
      {#if f && (!f.rehearsal || f.rehearsal.allow_join)}
        <span class="codew" role="group" aria-label={t('present.codeTools')}>
          {#if rehearsing || !st}
            <span class="code">{qrOnly ? t('joincode.qrPill') : formatCode(f.code)}</span>
          {:else}
            <button class="code" class:shown={!!st.join_qr} aria-pressed={!!st.join_qr} onclick={toggleCodeOnScreen}>{qrOnly ? t('joincode.qrPill') : formatCode(f.code)} <Icon name="qr" size={16} /><span class="sr-only">– {t('present.codeShowHint')}</span></button>
          {/if}
          <button class="code-btn" aria-label={qrOnly ? t('joincode.copyLink') : t('present.copyCode')} title={qrOnly ? t('joincode.copyLink') : t('present.copyCode')} onclick={copyCode}><Icon name={copied ? 'check' : 'link'} size={16} /></button>
          {#if !qrOnly}<button class="code-btn" aria-label={t('present.copyLink')} title={t('present.copyLink')} onclick={copyJoinLink}><Icon name="copy" size={16} /></button>{/if}
        </span>
        {#if st?.join_qr && !rehearsing}<span class="onscreen">{t('present.codeOnScreen')}</span>{/if}
        {#if perms?.actions.present && !rehearsing}
          <button class="btn sm ghost" onclick={() => (codeOpen = true)}>{t('joincode.change')}</button>
        {/if}
      {/if}
    </div>
    <span class="spacer"></span>
    {#if f}
      <span class="stat"><Icon name="users" size={18} />{t('present.online', { count: f.online })}</span>
      <span class="stat muted">{t('present.joined', { count: f.participants })}</span>
      {#if f.team_sizes && f.settings.teams?.enabled}
        <span class="stat muted teamsizes" title={t('teams.title')}>
          {#each f.settings.teams.teams ?? [] as tm (tm.id)}<span class="tsz"><i style:background={tm.color} aria-hidden="true"></i><span class="sr-only">{tm.name}:</span>{f.team_sizes[tm.id] ?? 0}</span>{/each}
        </span>
      {/if}
      <span class="conn {live.conn}" title={live.conn}><span class="dot"></span>{live.conn === 'open' ? t('conn.live') : t('conn.reconnecting')}</span>
    {/if}
    {#if !rehearsing}<a class="btn sm ghost" href="/edit/{id}"><Icon name="edit" size={16} />{t('present.edit')}</a>{/if}
    {#if st && !rehearsing}
      <button class="btn sm ghost" class:on={!!st.join_qr} aria-pressed={!!st.join_qr} aria-keyshortcuts="J" onclick={() => act(st.join_qr ? 'hide_join_qr' : 'show_join_qr')}><Icon name="qr" size={16} />{t('joincode.showQR')}</button>
    {/if}
    <button class="btn sm" onclick={openScreen}><Icon name="screen" size={16} />{t('present.openScreen')}</button>
    {#if !rehearsing}
      <button class="btn sm ghost" onclick={openRemote}><Icon name="phone" size={16} />{t('remote.open')}</button>
      {#if app.info?.embed !== false}<button class="btn sm ghost" onclick={() => (embedOpen = true)}><Icon name="link" size={16} />{t('embed.open')}</button>{/if}
      <button class="btn sm ghost" aria-haspopup="dialog" onclick={() => (useInOpen = true)}><Icon name="share" size={16} />{t('usein.open')}</button>
    {/if}
    <button class="btn sm ghost icon" aria-label={t('present.shortcuts')} title={t('present.shortcuts')} onclick={() => openHelp({ tab: 'shortcuts', context: 'console' })}><Icon name="keyboard" size={18} /></button>
    <button class="btn sm ghost icon" data-help-open aria-label={t('help.openWithKey')} title={t('help.openWithKey')} aria-haspopup="dialog" aria-keyshortcuts="?" onclick={() => openHelp({ context: 'console' })}><Icon name="question" size={18} /></button>
    {#if st && !rehearsing}<button class="btn sm ghost" onclick={newRun}><Icon name="reset" size={16} />{t('runs.rerun')}</button>{/if}
    {#if st}
      {#if st.active}
        <button class="btn sm danger" onclick={() => act('stop')}><Icon name="stop" size={16} />{t('present.stop')}</button>
      {:else}
        <button class="btn primary" onclick={() => act('start')}><Icon name="play" size={16} />{t('present.start')}</button>
      {/if}
    {/if}
  </header>
  {#if f && !rehearsing}<CohostBar cohosts={f.cohosts} activity={f.cohost_activity} />{/if}
  {#if manualCopy}
    <div class="manualcopy">
      <label for="manual-copy">{t('present.copyManualLabel')}</label>
      <input id="manual-copy" readonly value={manualCopy} use:selectAll onfocus={(e) => e.currentTarget.select()} aria-describedby="manual-copy-hint" />
      <span id="manual-copy-hint" class="muted">{t('present.copyManual')}</span>
      <button class="btn sm ghost" onclick={() => (manualCopy = '')}>{t('common.close')}</button>
    </div>
  {/if}
  {#if f?.rehearsal}
    <RehearsalBar view={f.rehearsal} participants={f.participants} slides={pres?.slides ?? []} bind:summary />
  {/if}
  {#if f && st && !rehearsing && (trail.length || (st.forward && !st.active))}
    <div class="linkbar">
      {#if trail.length}
        <nav class="crumbs" aria-label={t('links.breadcrumb')}>
          <ol>
            {#each trail as step, i (i)}<li>{step.title}</li>{/each}
            <li aria-current="page">{f.title}</li>
          </ol>
        </nav>
        {#if lastStep}
          <button class="btn sm" disabled={linkBusy} onclick={back}><Icon name="undo" size={16} />{t('links.back', { title: lastStep.title })}</button>
        {/if}
        <button class="btn sm ghost" disabled={linkBusy} onclick={clearTrail}>{t('links.clearTrail')}</button>
      {/if}
      {#if st.forward && !st.active}
        <p class="forwarded" role="status"><Icon name="link" size={16} />{t('links.audienceMoved', { title: st.forward.title })} <a href="/present/{st.forward.id}">{t('links.openConsole')}</a></p>
      {/if}
    </div>
  {/if}

  <main id="main" tabindex="-1" class="pmain">
  {#if summary}
    <div class="center pad"><p>{t('rehearsal.ended')}</p><a class="btn" href="/dashboard">{t('common.back')}</a></div>
  {:else if live.error}
    <div class="center pad"><p class="error-text">{rehearsing ? t('rehearsal.gone') : live.error}</p><a class="btn" href="/dashboard">{t('common.back')}</a></div>
  {:else if !f || !st}
    <div class="center pad"><span class="spinner"></span></div>
  {:else}
    <div class="layout" class:noqa={!showQA}>
      <section class="now" aria-labelledby="now-h">
        <div class="sec-head">
          <h2 id="now-h">{t('present.nowShowing')}</h2>
          <span class="muted">{t('present.slideOf', { n: st.slide_index + 1, total: f.slide_count })}</span>
          <span class="spacer"></span>
          {#if !st.active}<span class="pill">{t('present.notStarted')}</span>{/if}
          {#if st.active && !st.results_visible && slide && isInteractive(slide.type)}<span class="pill"><Icon name="eye-off" size={14} />{t('present.resultsHidden')}</span>{/if}
          {#if st.locked}<span class="pill"><Icon name="lock" size={14} />{t('present.votingClosed')}</span>{/if}
          {#if st.active}<span class="pill live">{t('present.live')}</span>{/if}
        </div>
        <div class="stage-box">
          <SlideStage
            {slide}
            settings={f.settings}
            results={f.results}
            resultsVisible={st.results_visible}
            revealed={st.revealed}
            quiz={f.quiz}
            timer={f.timer}
            video={f.video}
            serverTime={f.server_time}
            code={f.code}
            {publicURL}
            questions={f.questions}
            active={st.active}
            {respondents}
            title={f.title}
            join={f.join}
            showQR={!!st.join_qr}
            special={f.special}
            spread={!!st.spread_screen}
            replies={f.replies}
            onscroll={(top) => previewScroll.push(top)}
            onpick={(rid) => act('replies_zoom', { target: rid })}
            onunzoom={() => act('replies_unzoom')}
            pageKeys
            preview
            onword={slide?.type === 'word_cloud' ? (w) => act('hide_word', { word: w }) : undefined}
          />
        </div>
        <div class="controls" role="toolbar" aria-label={t('present.title')}>
          <button class="btn big" disabled={!canPrev} onclick={() => act('prev')}><Icon name="chevron-left" />{t('present.prev')}</button>
          {#if slide && isInteractive(slide.type)}
            <button class="btn" class:on={st.results_visible} aria-pressed={st.results_visible} onclick={() => act(st.results_visible ? 'hide_results' : 'show_results')}>
              <Icon name={st.results_visible ? 'eye' : 'eye-off'} />{st.results_visible ? t('present.hideResults') : t('present.showResults')}
            </button>
            {#if !isQuiz}
              <button class="btn" class:on={st.locked} aria-pressed={st.locked} onclick={() => act(st.locked ? 'unlock' : 'lock')}>
                <Icon name={st.locked ? 'lock' : 'unlock'} />{st.locked ? t('present.unlock') : t('present.lock')}
              </button>
            {/if}
            {#if isQuiz}
              {#if !st.revealed}<button class="btn" onclick={() => act('reveal')}><Icon name="sparkles" />{t('present.reveal')}</button>{/if}
              <button class="btn" onclick={() => act('restart_timer')}><Icon name="timer" />{t('present.restartTimer')}</button>
            {/if}
            {#if (slide.type === 'number' || slide.type === 'slider') && slide.correct_value !== undefined && !st.revealed}
              <button class="btn" onclick={() => act('reveal')}><Icon name="sparkles" />{t('present.reveal')}</button>
            {/if}
            {#if slide.type === 'prediction'}
              {#if f.phase === 'reflect'}
                <button class="btn" onclick={() => act('phase', { status: 'predict' })}><Icon name="undo" />{t('present.backToPredict')}</button>
              {:else}
                <button class="btn primary" onclick={() => act('reveal')}><Icon name="sparkles" />{t('present.revealAnswer')}</button>
              {/if}
            {/if}
            {#if isPuzzle(slide.type)}
              <PuzzleControls {slide} result={f.results?.puzzle} {act} />
            {/if}
            {#if slide.type === 'before_after'}
              {#if f.phase === 'after'}
                <button class="btn" onclick={() => act('phase', { status: 'before' })}><Icon name="undo" />{t('present.backToBefore')}</button>
              {:else}
                <button class="btn primary" onclick={() => act('phase', { status: 'after' })}><Icon name="shift" />{t('present.startAfter')}</button>
              {/if}
            {/if}
            <button class="btn danger" onclick={async () => (await ask(t('present.resetConfirm'), { danger: true, confirm: t('present.reset') })) && act('reset')}><Icon name="reset" />{t('present.reset')}</button>
          {/if}
          {#if f.video && st.active}
            <VideoControls view={f.video} serverTime={f.server_time} {act} />
          {/if}
          {#if tm && st.active}
            <div class="timer-ctl" role="group" aria-label={t('timer.controls')}>
              {#if tm.show === 'phones'}
                <!-- not on the big screen (or its preview): the console's own clock -->
                <SlideTimer timer={tm} serverTime={f.server_time} announce={false} />
                <small class="muted">{t('timer.phonesOnly')}</small>
              {/if}
              {#if tm.running}
                <button class="btn" onclick={() => act('timer_pause')}><Icon name="pause" />{t('timer.pause')}</button>
              {:else}
                <button class="btn" onclick={() => act('timer_start')}><Icon name="timer" />{tm.expired ? t('timer.restart') : t('timer.start')}</button>
              {/if}
              <button class="btn" onclick={() => act('timer_add')} title={t('timer.addLabel')}><Icon name="plus" />{t('timer.add')}</button>
              {#if tm.running || tm.expired || tm.remaining !== tm.duration * 1000}
                <button class="btn" onclick={() => act('timer_stop')}><Icon name="stop" />{t('timer.stop')}</button>
              {/if}
            </div>
          {/if}
          {#if canFollowUp}
            <button class="btn" onclick={() => (fuOpen = true)}><Icon name="plus" />{t('followup.ask')}</button>
          {/if}
          <span class="spacer"></span>
          <span class="resp">{t('present.responses', { count: respondents })}</span>
          <button class="btn big primary" disabled={!canNext && (!chainReady || countdown !== null || linkBusy)} onclick={nextOrChain}>{canNext || !chainReady ? t('present.next') : t('chain.next')}<Icon name="chevron-right" /></button>
        </div>
        <div class="screens" role="group" aria-labelledby="special-ctl">
          <span id="special-ctl" class="slabel">{t('special.controls')}</span>
          {#each specialKinds as k (k)}
            <button class="btn sm" class:on={inter?.kind === k} aria-pressed={inter?.kind === k} aria-keyshortcuts={specialKey[k]} onclick={() => toggleSpecial(k)}>
              <Icon name={typeIcon[k]} size={16} />{t('special.show.' + k)}
            </button>
          {/each}
          {#if breakOn}
            <button class="btn sm ghost" onclick={() => act('break_add', { index: -BREAK_STEP })}><Icon name="minus" size={16} />{t('special.less', { count: BREAK_STEP })}</button>
            <button class="btn sm ghost" onclick={() => act('break_add', { index: BREAK_STEP })}><Icon name="plus" size={16} />{t('special.more', { count: BREAK_STEP })}</button>
          {/if}
          {#if inter}<span class="pill" role="status">{t('special.showing.' + inter.kind)}</span>{/if}
        </div>
        {#if slide && zoomsReplies(slide.type) && navItems.length > 0 && st.active}
          <ReplyNavigator
            items={navItems}
            top={clampTop(f.replies?.top ?? 0, navItems.length)}
            zoomed={f.replies?.zoom?.id ?? ''}
            scrolls={scrollsReplies(slide.type)}
            onscroll={(top) => act('replies_scroll', { index: top })}
            onzoom={(rid) => act('replies_zoom', { target: rid })}
            onunzoom={() => act('replies_unzoom')}
          />
        {/if}
        {#if f.results?.spread}
          <section class="spreadbox" aria-labelledby="spread-h">
            <div class="sec-head">
              <h3 id="spread-h">{t('spread.title')}</h3>
              <span class="spacer"></span>
              <button class="btn sm toggle" class:on={showSpread} aria-pressed={showSpread} aria-describedby="spread-hint" onclick={toggleSpread}><Icon name="bars" size={16} />{t('spread.show')}</button>
              <button class="btn sm toggle" class:on={!!st.spread_screen} aria-pressed={!!st.spread_screen} aria-describedby="spread-screen-hint" onclick={() => act(st.spread_screen ? 'hide_spread' : 'show_spread')}><Icon name="screen" size={16} />{t('spread.onScreen')}</button>
            </div>
            <p class="hint" id="spread-hint">{t('spread.showHint')}</p>
            <p class="hint" id="spread-screen-hint">{t('spread.onScreenHint')}</p>
            {#if showSpread}
              <SpreadView spread={f.results.spread} {slide} lang={lang()} />
            {/if}
          </section>
        {/if}
        {#if slide?.links?.length}
          <div class="links" role="group" aria-labelledby="links-h">
            <h3 id="links-h">{t('links.consoleTitle')}</h3>
            {#each slide.links as l (l.id)}
              {@const li = infoOf(l)}
              {@const why = rehearsing ? 'links.rehearsalHint' : problemKey(li)}
              <div class="lnk">
                <button class="btn" disabled={rehearsing || linkBusy || !canFollow(li)} aria-describedby="lnk-{l.id}" onclick={() => follow(l)}>
                  <Icon name="link" size={16} />{linkLabel(l, li) || t('links.unknown')}<Icon name="chevron-right" size={16} />
                </button>
                <small class="muted" id="lnk-{l.id}">{targetText(l, li, t)}{#if why}. <span class="lnk-why">{t(why)}</span>{/if}</small>
              </div>
            {/each}
          </div>
        {/if}
        {#if showChain && next}
          <section class="chainbox" aria-labelledby="chain-h">
            <h3 id="chain-h">{t('chain.consoleTitle', { title: chainTitle })}</h3>
            {#if ended}<p>{t('chain.ended')}</p>{/if}
            {#if chainInfo && !chainReady}
              <p><strong>{t('links.broken')}</strong> {t(problemKey(chainInfo))}</p>
            {:else if chainReady}
              {#if countdown !== null}
                <p class="count" aria-hidden="true">{t('chain.startsIn', { count: countdown })}</p>
              {/if}
              <p class="sr-only" role="status">{countdown !== null ? t('chain.announce', { title: chainTitle, count: next.delay ?? 10 }) : ''}</p>
              {#if next.start === 'auto' && !autoOk}<p class="hint">{t('chain.capped', { count: MAX_AUTO_HOPS })}</p>{/if}
              <div class="row">
                <button class="btn primary" disabled={linkBusy} onclick={() => followChain('chain')}><Icon name="play" size={16} />{t('chain.startNow', { title: chainTitle })}</button>
                {#if countdown !== null}<button class="btn" onclick={stopCountdown}>{t('chain.stay')}</button>{/if}
              </div>
            {/if}
          </section>
        {/if}
        {#if f.slide && (f.reaction_set?.length || f.reaction_totals)}
          <ReactionTotals slide={f.slide.id} set={f.reaction_set} totals={f.reaction_totals} />
        {/if}
      </section>

      <aside class="side">
        <section class="card bigscreen" aria-labelledby="big-h">
          <h2 id="big-h">{t('projector.title')}</h2>
          <button class="btn sm toggle" class:on={f.settings.projector_mode} aria-pressed={!!f.settings.projector_mode} onclick={() => live.projector({ enabled: !f.settings.projector_mode })}>
            <Icon name="sun" size={16} />{t('projector.mode')}
          </button>
          <p class="hint">{t('projector.hint')}</p>
          {#if hasEffects}
            <button class="btn sm toggle" class:on={!!st.effects_off} aria-pressed={!!st.effects_off} aria-describedby="fx-off-hint" onclick={() => act(st.effects_off ? 'effects_on' : 'effects_off')}>
              <Icon name="sparkles" size={16} />{t('effects.liveOff')}
            </button>
            <p class="hint" id="fx-off-hint">{t('effects.liveOffHint')}</p>
          {/if}
          <div class="playfx">
            <label class="field"><span>{t('effects.playNowKind')}</span>
              <select value={playChoice} onchange={(e) => (playKind = (e.currentTarget as HTMLSelectElement).value as EffectKind | '')}>
                {#if f.slide?.effect}<option value="">{t('effects.playNowSlide', { name: t('effects.kind.' + f.slide.effect.kind) })}</option>{/if}
                {#each EFFECT_GROUPS as g (g.id)}
                  <optgroup label={t('effects.group.' + g.id)}>
                    {#each g.kinds as k (k)}<option value={k}>{t('effects.kind.' + k)}</option>{/each}
                  </optgroup>
                {/each}
              </select>
            </label>
            <button class="btn sm" type="button" disabled={!st.active || !!st.effects_off || playBusy} aria-describedby="fx-play-hint" onclick={playNow}>
              <Icon name="play" size={16} />{t('effects.playNow')}
            </button>
            <p class="hint" id="fx-play-hint">{st.effects_off ? t('effects.playNowOff') : !st.active ? t('effects.playNowInactive') : t('effects.playNowHint')}</p>
            <p class="sr-only" role="status">{playMsg}</p>
          </div>
          <ZoomControls
            id="scale"
            zoom={scale}
            min={SCALE_MIN}
            max={SCALE_MAX}
            label={t('projector.textSize')}
            inLabel={t('projector.bigger')}
            outLabel={t('projector.smaller')}
            resetLabel={t('projector.reset')}
            nowLabel={t('projector.zoomNow', { zoom: scale })}
            canReset={scale !== SCALE_DEFAULT}
            onstep={bump}
            onreset={() => live.projector({ scale: SCALE_DEFAULT })}
          />
        </section>
        {#if screenSound || phoneSound || qaSound}
          <section class="card sound" aria-labelledby="snd-h">
            <h2 id="snd-h"><Icon name="volume" size={18} />{t('sound.title')}</h2>
            {#if screenSound}
              <button class="btn sm toggle" class:on={!!st.sound_muted} aria-pressed={!!st.sound_muted} onclick={() => act(st.sound_muted ? 'sound_unmute' : 'sound_mute')}>
                <Icon name="volume-off" size={16} />{t('sound.muteScreen')}
              </button>
            {/if}
            {#if phoneSound}
              <button class="btn sm toggle" class:on={!!st.phones_muted} aria-pressed={!!st.phones_muted} onclick={() => act(st.phones_muted ? 'phones_unmute' : 'phones_mute')}>
                <Icon name="phone" size={16} />{t('sound.mutePhones')}
              </button>
              <p class="hint">{t('sound.phonesHint')}</p>
            {/if}
            {#if screenTrack && (screenTrack.title || screenTrack.transcript)}
              <details class="snd-track">
                <summary><Icon name="music" size={16} />{screenTrack.title || t('sound.track')}</summary>
                {#if screenTrack.transcript}<p class="transcript">{screenTrack.transcript}</p>{:else}<p class="muted">{t('sound.noTranscript')}</p>{/if}
              </details>
            {/if}
            {#if qaSound}
              <p class="hint">{t('sound.consoleHint')}</p>
              <SoundControls sound={consoleSound} variant="console" idPrefix="console-snd" />
            {/if}
          </section>
        {/if}
        <section class="card next">
          <h2>{t('present.upNext')}</h2>
          {#if f.next}
            <div class="next-box"><!-- As the big screen will show it on arrival: results visible unless the presentation hides them (quizzes start hidden). -->
            <SlideStage slide={f.next} settings={f.settings} preview active={true} title={f.title} resultsVisible={!f.settings.hide_results && f.next.type !== 'quiz'} respondents={f.respondents?.[f.next.id] ?? 0} /></div>
            <p class="next-title"><Icon name={typeIcon[f.next.type]} size={16} /> {f.next.title}</p>
          {:else}
            <p class="muted">{t('present.end')}</p>
          {/if}
        </section>
        <section class="card notes">
          <h2>{t('present.notes')}</h2>
          {#if slide?.notes}<p class="notes-text">{slide.notes}</p>{:else}<p class="muted">{t('present.noNotes')}</p>{/if}
        </section>
        {#if !rehearsing}
          <AIInsights {id} optOut={!!pres?.settings.ai_opt_out} />
          <Breakdown {id} compact onScreen={f.overlay?.kind === 'breakdown'} />
        {/if}
        <nav class="card strip" aria-label={t('a11y.slideList')}>
          <h2>{t('editor.slides')}</h2>
          <ol>
            {#each pres?.slides ?? [] as s, i (s.id)}
              <li>
                <button class:cur={i === st.slide_index} class:hid={hiddenSet.has(i)} aria-current={i === st.slide_index ? 'step' : undefined} onclick={() => act('goto', { index: i })}>
                  <span class="n">{i + 1}</span><Icon name={typeIcon[s.type]} size={16} /><span class="st">{s.title}</span>
                  {#if hiddenSet.has(i)}<span class="hid-icon" title={t('editor.hiddenSlide')}><Icon name="eye-off" size={14} /><span class="sr-only">{t('editor.hiddenSlide')}</span></span>{/if}
                  {#if f.respondents[s.id]}<span class="pill">{f.respondents[s.id]}</span>{/if}
                </button>
              </li>
            {/each}
          </ol>
        </nav>
      </aside>

      {#if showQA}
        <section class="mod card" aria-labelledby="mod-h">
          <h2 id="mod-h" class="sr-only">{t('present.moderation')}</h2>
          <div class="mtabs" role="tablist">
            <button role="tab" aria-selected={tab === 'qa'} onclick={() => (tab = 'qa')}><Icon name="question" size={16} />{t('present.qaPanel')}{#if pendingQs}<span class="badge">{pendingQs}</span>{/if}</button>
            {#if moderatesEntries(slide)}<button role="tab" aria-selected={tab === 'entries'} onclick={() => (tab = 'entries')}><Icon name="chat" size={16} />{t(slide?.type === 'open_text' ? 'type.open_text' : slide?.type === 'prediction' ? 'present.reflections' : 'present.notesTab')}</button>{/if}
            {#if isGraded}<button role="tab" aria-selected={tab === 'grading'} onclick={() => (tab = 'grading')}><Icon name="check" size={16} />{t('grading.title')}{#if f.results?.quiz?.pending}<span class="badge">{f.results.quiz.pending}</span>{/if}</button>{/if}
            {#if slide?.type === 'word_cloud'}<button role="tab" aria-selected={tab === 'words'} onclick={() => (tab = 'words')}><Icon name="cloud" size={16} />{t('type.word_cloud')}</button>{/if}
          </div>
          <div class="mbody" role="tabpanel">
            {#if tab === 'qa'}
              {#if !f.settings.qa_enabled}<p class="muted">{t('editor.qaEnabled')}: {t('account.mfaOff')}</p>{/if}
              {#if !rehearsing}<p class="small"><a href="/moderate/{id}" target="_blank" rel="noopener"><Icon name="users" size={14} /> {t('qa.openModeratorView')}</a></p>{/if}
              <QAModerator compact questions={f.questions} labels={f.labels ?? []} {people} me={app.me?.user.id ?? ''} send={live.qa} />
            {:else if tab === 'entries' && moderatesEntries(slide)}
              {#if (f.results?.entries ?? []).length === 0}<p class="muted">{t('present.noEntries')}</p>{/if}
              <TextThemes themes={f.results?.themes} entries={f.results?.entries} samples={1} />
              <OpenTextWall entries={f.results?.entries ?? []} layout="list" moderate={(eid, status) => act('entry_status', { target: eid, status })} />
            {:else if tab === 'grading' && isGraded && slide}
              <GradingQueue slideId={slide.id} items={f.results?.quiz?.grading ?? []} points={slide.points ?? 1000} {act} />
            {:else if tab === 'words' && slide?.type === 'word_cloud'}
              <p class="hint">{t('present.clickWordToHide')}</p>
              <div class="words">
                {#each f.results?.words ?? [] as w (w.text)}
                  <button class="btn sm" onclick={() => act('hide_word', { word: w.text })}>{w.text} <span class="muted">{w.count}</span> <Icon name="eye-off" size={14} /></button>
                {/each}
              </div>
              {#if f.hidden_words?.length}
                <h3>{t('present.hiddenWords')}</h3>
                <div class="words">
                  {#each f.hidden_words as w (w)}<button class="btn sm on" onclick={() => act('show_word', { word: w })}><s>{w}</s> <Icon name="eye" size={14} /></button>{/each}
                </div>
              {/if}
              <MergedWords words={f.results?.words} enabled={!!f.merge_words} unmerged={f.unmerged_words ?? []} {act} />
            {/if}
          </div>
        </section>
      {/if}
    </div>
  {/if}
  </main>
</div>

<Modal bind:open={remoteOpen} title={t('remote.open')}>
  {#if remoteBusy || !remote}
    <div class="center"><span class="spinner"></span></div>
  {:else}
    <div class="remote-box">
      <img class="qr" src={remote.qr} alt={t('remote.qrAlt')} width="240" height="240" />
      <p>{t('remote.scan')}</p>
      <p class="muted">{t('remote.validUntil', { time: expiresText })}</p>
      <p class="warn" role="note"><Icon name="shield" size={16} />{t('remote.warning')}</p>
      <div class="row">
        <button class="btn sm" onclick={() => navigator.clipboard?.writeText(remote!.url).then(() => toast(t('present.copied')), () => {})}><Icon name="copy" size={16} />{t('remote.copy')}</button>
        <button class="btn sm danger" onclick={revokeRemote}><Icon name="x" size={16} />{t('remote.revoke')}</button>
      </div>
    </div>
  {/if}
</Modal>

{#if canFollowUp}
  <FollowUpDialog
    bind:open={fuOpen}
    current={fuCurrent}
    ai={aiOn ? { presId: id, optOut: !!pres?.settings.ai_opt_out } : null}
    send={(body) => sendFollowUp(api, consolePath(id), body)}
    oninserted={followUpDone}
  />
{/if}

{#if !rehearsing}<JoinCodeDialog bind:open={codeOpen} presId={id} />{/if}
{#if !rehearsing}<EmbedDialog bind:open={embedOpen} {id} title={f?.title ?? pres?.title ?? ''} />{/if}
{#if !rehearsing && useInOpen}<UseInDialog bind:open={useInOpen} {id} code={f?.code ?? pres?.code ?? ''} />{/if}

{#if help.loaded}
  {#await import('../components/HelpDialog.svelte') then m}<m.default />{/await}
{/if}

<style>
  .pmain { display: contents; }
  .present { min-height: 100dvh; background: var(--bg); color: var(--text); }
  .bar { position: sticky; top: 0; z-index: 20; display: flex; align-items: center; gap: 0.6rem; padding: 0.6rem 1rem; background: var(--surface); border-bottom: 1px solid var(--border); flex-wrap: wrap; }
  .ttl { display: flex; align-items: center; gap: 0.7rem; min-width: 0; }
  .ttl h1 { font-size: 1.15rem; margin: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 40vw; }
  .code { display: inline-flex; align-items: center; gap: 0.3rem; border: 0; border-radius: 999px; padding: 0.3rem 0.7rem; background: var(--primary); color: var(--on-primary); font: inherit; font-weight: 800; letter-spacing: 0.06em; cursor: pointer; }
  .codew { display: inline-flex; align-items: center; gap: 0.2rem; }
  span.code { cursor: default; }
  .code.shown { outline: 3px solid var(--text); outline-offset: 2px; }
  .code-btn { display: inline-flex; align-items: center; justify-content: center; min-width: 32px; min-height: 32px; border: 1px solid var(--border); border-radius: 999px; background: var(--surface); color: var(--text); cursor: pointer; }
  .code-btn:hover { background: var(--surface-2, var(--bg)); }
  .onscreen { display: inline-flex; align-items: center; padding: 0.15rem 0.55rem; border-radius: 999px; border: 2px solid var(--success); color: var(--text); font-size: 0.8rem; font-weight: 800; }
  .manualcopy { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; padding: 0.5rem 1rem; background: var(--surface); border-bottom: 1px solid var(--border); }
  .manualcopy label { font-weight: 700; }
  .manualcopy input { min-width: 16rem; font: inherit; padding: 0.3rem 0.5rem; border: 1px solid var(--border); border-radius: 6px; background: var(--bg); color: var(--text); }
  .stat { display: inline-flex; align-items: center; gap: 0.3rem; font-weight: 700; font-size: 0.9rem; }
  .teamsizes { gap: 0.5rem; }
  .tsz { display: inline-flex; align-items: center; gap: 0.2rem; }
  .tsz i { width: 0.7rem; height: 0.7rem; border-radius: 50%; }
  .conn { display: inline-flex; align-items: center; gap: 0.35rem; font-size: 0.8rem; font-weight: 700; color: var(--muted); }
  .conn .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--danger); }
  .conn.open .dot { background: var(--success); animation: pulse 2s infinite; }
  .pad { padding: 4rem; }
  .layout { display: grid; grid-template-columns: minmax(0, 1fr) 320px; grid-template-areas: 'now side' 'mod side'; gap: 1rem; padding: 1rem; max-width: 1800px; margin: 0 auto; }
  .now { grid-area: now; display: grid; gap: 0.7rem; min-width: 0; }
  .side { grid-area: side; display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; align-content: start; min-width: 0; }
  .side > * { min-width: 0; }
  .mod { grid-area: mod; padding: 0; min-width: 0; }
  .sec-head { display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap; }
  .sec-head h2, .side h2 { font-size: 0.85rem; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); margin: 0; }
  .stage-box { aspect-ratio: 16 / 9; border-radius: var(--radius); overflow: hidden; box-shadow: var(--shadow-lg); border: 1px solid var(--border); }
  .controls { display: flex; gap: 0.5rem; align-items: center; flex-wrap: wrap; }
  .screens { display: flex; gap: 0.4rem; align-items: center; flex-wrap: wrap; margin-top: 0.5rem; }
  .slabel { font-weight: 650; font-size: 0.9rem; margin-inline-end: 0.2rem; }
  .resp { font-weight: 800; font-variant-numeric: tabular-nums; padding: 0 0.5rem; }
  .links { display: flex; flex-wrap: wrap; gap: 0.5rem 1rem; align-items: flex-start; padding: 0.6rem 0.8rem; border: 1px dashed var(--border); border-radius: var(--radius-sm); }
  .links h3 { flex-basis: 100%; margin: 0; font-size: 0.85rem; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .lnk { display: grid; gap: 0.2rem; max-width: 22rem; }
  .lnk-why { font-weight: 650; color: var(--text); }
  .chainbox { display: grid; gap: 0.4rem; padding: 0.7rem 0.9rem; border: 2px solid var(--primary); border-radius: var(--radius-sm); }
  .chainbox h3 { margin: 0; font-size: 1rem; }
  .chainbox p { margin: 0; }
  .chainbox .count { font-size: 1.3rem; font-weight: 800; font-variant-numeric: tabular-nums; }
  .chainbox .row { display: flex; flex-wrap: wrap; gap: 0.5rem; }
  .linkbar { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 0.8rem; padding: 0.5rem 1rem; background: var(--surface-2); border-bottom: 1px solid var(--border); }
  .crumbs ol { list-style: none; display: flex; flex-wrap: wrap; gap: 0.3rem; margin: 0; padding: 0; font-size: 0.9rem; }
  .crumbs li { display: inline-flex; align-items: center; gap: 0.3rem; }
  .crumbs li + li::before { content: '›' / ''; color: var(--muted); }
  .crumbs li[aria-current='page'] { font-weight: 800; }
  .forwarded { display: inline-flex; align-items: center; gap: 0.4rem; margin: 0; font-weight: 650; }
  .next-box { aspect-ratio: 16 / 9; border-radius: var(--radius-sm); overflow: hidden; border: 1px solid var(--border); margin-top: 0.5rem; }
  .next-title { display: flex; gap: 0.4rem; align-items: center; font-weight: 650; margin: 0.5rem 0 0; font-size: 0.9rem; }
  .notes-text { white-space: pre-line; font-size: 1.05rem; margin: 0.5rem 0 0; max-height: 30vh; overflow: auto; }
  .strip ol { list-style: none; padding: 0; margin: 0.5rem 0 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0.25rem; max-height: 40vh; overflow: auto; }
  .strip button { width: 100%; min-width: 0; display: flex; gap: 0.5rem; align-items: center; padding: 0.45rem 0.55rem; border-radius: var(--radius-sm); border: 1px solid transparent; background: none; color: var(--text); font: inherit; font-size: 0.88rem; cursor: pointer; text-align: start; }
  .strip button:hover { background: var(--surface-2); }
  .strip button.cur { border-color: var(--primary); background: var(--primary-soft); font-weight: 700; }
  .strip button.hid { color: var(--muted); border-style: dashed; border-color: var(--border); }
  .strip button.hid .st { font-style: italic; }
  .hid-icon { display: inline-flex; color: var(--muted); }
  .timer-ctl { display: flex; gap: 0.35rem; flex-wrap: wrap; align-items: center; }
  .strip .n { width: 1.4rem; color: var(--muted); font-weight: 800; text-align: center; }
  .strip .st { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mtabs { display: flex; gap: 0.2rem; border-bottom: 1px solid var(--border); padding: 0 0.6rem; }
  .mtabs button { display: flex; gap: 0.35rem; align-items: center; min-height: 46px; padding: 0 0.8rem; border: 0; background: none; font: inherit; font-weight: 650; color: var(--muted); cursor: pointer; border-bottom: 3px solid transparent; }
  .mtabs button[aria-selected='true'] { color: var(--text); border-bottom-color: var(--primary); }
  .badge { background: var(--danger); color: #fff; border-radius: 999px; padding: 0 0.45rem; font-size: 0.75rem; }
  .mbody { padding: 1rem; max-height: 50vh; overflow: auto; }
  .words { display: flex; flex-wrap: wrap; gap: 0.35rem; margin-bottom: 1rem; }
  .hint { color: var(--muted); font-size: 0.9rem; }
  .bigscreen { display: grid; gap: 0.5rem; }
  .bigscreen .toggle { justify-self: start; }
  .playfx { display: grid; gap: 0.35rem; justify-items: start; border-top: 1px solid var(--border); padding-top: 0.5rem; }
  .playfx .field { width: 100%; }
  .playfx select { width: 100%; }
  .sound { display: grid; gap: 0.5rem; }
  .sound h2 { display: flex; align-items: center; gap: 0.4rem; }
  .sound .toggle { justify-self: start; }
  .sound .hint { margin: 0; }
  .snd-track summary { cursor: pointer; display: inline-flex; gap: 0.3rem; align-items: center; font-weight: 600; }
  .snd-track .transcript { white-space: pre-line; margin: 0.4rem 0 0; max-height: 10rem; overflow: auto; }
  .scale { display: flex; align-items: center; gap: 0.4rem; font-weight: 650; font-size: 0.9rem; }
  .scale span { flex: 1; }
  .remote-box { display: grid; justify-items: center; gap: 0.6rem; text-align: center; }
  .remote-box p { margin: 0; }
  .qr { background: #fff; padding: 10px; border-radius: var(--radius-sm); width: min(240px, 70vw); height: auto; }
  .warn { display: flex; gap: 0.4rem; align-items: center; font-size: 0.9rem; font-weight: 650; }
  @media (max-width: 1100px) {
    .layout { grid-template-columns: 1fr; grid-template-areas: 'now' 'mod' 'side'; }
  }
  .spreadbox { margin-top: 0.8rem; padding: 0.8rem 1rem; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); }
  .spreadbox h3 { margin: 0; font-size: 1rem; }
  .spreadbox .hint { margin: 0.3rem 0 0; }
</style>
