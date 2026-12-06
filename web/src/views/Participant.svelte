<script lang="ts">
  import { logoStyleOf, plateColor } from '../lib/logo';
  import { art } from '../lib/artimg';
  import FxPicture from '../components/FxPicture.svelte';
  import { onDestroy, untrack } from 'svelte';
  import { fade, fly } from 'svelte/transition';
  import { api, ApiError } from '../lib/api';
  import { backoffDelay } from '../lib/backoff';
  import { normalizeCode, formatCode } from '../lib/code';
  import { isPuzzle } from '../lib/puzzles';
  import { brandingVars, styleString } from '../lib/color';
  import { LiveStream, realtimeOptions, type ConnState } from '../lib/sse';
  import { openQueueStore, Outbox, type QueuedAction } from '../lib/outbox';
  import { isSaved, receiptState, settles } from '../lib/receipt';
  import { pickStorage, store } from '../lib/storage';
  import { loadFrame, saveFrame } from '../lib/framecache';
  import { isInteractive, pinBoard } from '../lib/slides';
  import { phaseOf } from '../lib/exercises';
  import { aheadPath, loadAhead, mergeAhead, nextOnPath, pathTotal, saveAhead, type AheadView } from '../lib/readahead';
  import { teamById } from '../lib/teams';
  import { nextBoundary, qaCanAsk, qaStatus } from '../lib/qa';
  import { signInURL, ssoResult } from '../lib/org';
  import type { ParticipantAccessInfo, Answer, CountdownView, JoinResponse, MyAnswers, ParticipantFrame, QuestionView, Receipt, RehearsalMode, Slide } from '../lib/types';
  import { countdownOver, countdownTimer, localCountdown, received, selfTimed, timerLocks, type PhoneCountdown } from '../lib/timer';
  import RehearsalBanner from '../components/RehearsalBanner.svelte';
  import { overrideLang } from '../state/i18n.svelte';
  import { audienceLang, audienceT, provideAudience } from '../state/audience.svelte';
  import { app, navigate } from '../state/app.svelte';
  import { followAllowed, followPath } from '../lib/links';
  import { download } from '../lib/compliance';
  import { decorationOf, loadThemes } from '../state/themes.svelte';
  import AnswerForm from '../components/AnswerForm.svelte';
  import ResultsView from '../components/ResultsView.svelte';
  import SpecialScreen from '../components/SpecialScreen.svelte';
  import VideoPlayer from '../components/VideoPlayer.svelte';
  import DataChartView from '../components/DataChartView.svelte';
  import QAList from '../components/QAList.svelte';
  import Countdown from '../components/Countdown.svelte';
  import SlideTimer from '../components/SlideTimer.svelte';
  import Icon from '../components/Icon.svelte';
  import ScheduleCountdown from '../components/ScheduleCountdown.svelte';
  import ProgressMeter from '../components/ProgressMeter.svelte';
  import { fromView, hiddenNow, progressSettings, selfPaced } from '../lib/progress';
  import type { ParticipantSchedule } from '../lib/schedule';
  import MoreFormats from '../components/MoreFormats.svelte';
  import { extraFormats } from '../lib/exportformats';
  import { PHONE_STEPS, readPhoneZoom, stepZoom, writePhoneZoom, ZOOM_DEFAULT } from '../lib/zoom';
  import ZoomControls from '../components/ZoomControls.svelte';
  import SoundControls from '../components/SoundControls.svelte';
  import { soundDirector } from '../state/sound.svelte';
  import { hasSound } from '../lib/sound';
  import { reactionChar, reactionName } from '../lib/reactions';
  import { emojiName, ensureEmojiNames } from '../state/emojinames.svelte';
  import AvatarPicker from '../components/AvatarPicker.svelte';
  import AvatarImg from '../components/AvatarImg.svelte';
  import SlideEffects from '../components/SlideEffects.svelte';
  import { effectEmoji, fxState } from '../lib/effects';

  let props: { code: string } = $props();
  // The view is keyed by code in App.svelte, so reading it once is correct.
  const code = untrack(() => normalizeCode(props.code));

  type Phase = 'joining' | 'ready' | 'notfound' | 'invalid' | 'error' | 'signin';
  // Exam mode: the presentation requires participant sign-in.
  let access = $state<ParticipantAccessInfo | null>(null);
  const ssoReturn = typeof location === 'undefined' ? '' : ssoResult(location.search);
  let phase = $state<Phase>(code ? 'joining' : 'invalid');
  let token = '';
  let frame = $state<ParticipantFrame | null>(null);
  // Self-paced: the phone's own window onto the questions (read-ahead, see
  // lib/readahead.ts). Frames carry no questions, only their revision.
  let ahead = $state<AheadView | null>(null);
  // The phone is the audience's: everything on it is in the presentation's
  // language (the whole interface follows it once joined, see join()).
  provideAudience(() => frame?.settings.language);
  const ta = audienceT();
  const alang = audienceLang();
  // The presenter can change the language during the session.
  $effect(() => {
    const l = frame?.settings.language;
    if (l) overrideLang(l);
  });
  // Rehearsal or demo run: the phone says answers are not kept.
  let joinedRehearsal = $state<RehearsalMode | ''>('');
  // A scheduled start of this presentation (countdown on the waiting page).
  let schedule = $state<ParticipantSchedule | null>(null);
  // When a session stops (an occurrence closed), look for the next start.
  const waiting = $derived(phase === 'ready' && !!frame && !frame.active);
  $effect(() => {
    if (!waiting || !token) return;
    api
      .get<{ schedule: ParticipantSchedule | null }>(`/api/v1/live/${encodeURIComponent(code)}/schedule`, headers())
      .then((r) => (schedule = r.schedule), () => {});
  });
  const rehearsal = $derived(frame?.rehearsal ?? joinedRehearsal);
  let mine = $state<MyAnswers>({ nickname: '', answers: {}, entries: {}, votes: [], score: 0 });
  let conn = $state<ConnState>('connecting');
  let tab = $state<'vote' | 'qa'>('vote');
  let retrying = $state(false);
  let message = $state('');
  let confirmed = $state<Record<string, number>>(store.answered(code)); // slideID -> round
  // slideID -> round of the last answer the server confirmed as stored.
  let savedRounds = $state<Record<string, number>>(store.savedAnswers(code));
  let pending = $state<Record<string, boolean>>({});
  let editing = $state<string | null>(null);
  let online = $state(typeof navigator === 'undefined' ? true : navigator.onLine);
  let showNick = $state(false);
  let teamLater = $state(store.get('team-asked:' + code) === '1');
  let teamBusy = $state(false);
  let teamOpen = $state(false);
  let nick = $state('');
  // The avatar picked in the join dialog ("Ask for an avatar").
  let avatar = $state('');
  let audienceIndex = $state(0);
  let qaText = $state('');
  let qaAnon = $state(true);
  let stream: LiveStream<ParticipantFrame> | null = null;
  let joinAttempt = 0;
  // Durable offline queue: every answer, question, upvote and nickname is
  // saved on the phone first and sent in order with an idempotency key.
  let queued = $state<QueuedAction[]>([]);
  let queueDurable = $state(true);
  let queueWaiting = $state(false);
  let outbox: Outbox | null = null;
  let destroyed = false;
  const queueReady = initQueue();

  loadThemes();
  const headers = () => ({ 'X-Participant': token });
  let exportError = $state('');
  async function downloadMine(format = 'json') {
    exportError = '';
    try {
      const q = format === 'json' ? '' : '?format=' + encodeURIComponent(format);
      await download(`/api/v1/live/${code}/export${q}`, 'plenum-my-answers.' + format, headers());
    } catch {
      exportError = ta('common.error');
    }
  }
  // Last frame on the phone: an offline reload shows the question again.
  const frameKV = pickStorage(() => window.localStorage);
  let frameSavedAt = 0;
  function rememberFrame(f: ParticipantFrame) {
    const now = Date.now();
    if (now - frameSavedAt < 1000) return;
    frameSavedAt = now;
    saveFrame(frameKV, code, f, now);
  }
  const myVotes = $derived(new Set(mine.votes));

  async function join() {
    phase = 'joining';
    try {
      const r = await api.post<JoinResponse>('/api/v1/join', { code, token: store.token(code) ?? '' });
      token = r.token;
      store.setToken(code, r.token);
      mine = r.mine;
      joinedRehearsal = r.rehearsal ?? '';
      schedule = r.schedule ?? null;
      await queueReady;
      if (store.get('pid:' + code) !== r.participant) {
        store.set('pid:' + code, r.participant);
        outbox?.rekey(queueKey(r.participant));
      }
      overrideLang(r.settings.language);
      phase = 'ready';
      joinAttempt = 0;
      // Coming from a presentation that handed over: keep the nickname.
      const carried = store.get('carry-nick:' + code);
      if (carried) {
        store.set('carry-nick:' + code, '');
        if (r.settings.nicknames && !hasRealNick(r.mine.nickname)) {
          nick = carried;
          saveNick();
        }
      }
      if (r.settings.nicknames && !store.get('nick-asked:' + code) && !hasRealNick(mine.nickname)) showNick = true;
      if (r.settings.avatars && !store.get('avatar-asked:' + code) && !r.mine.avatar_picked) showNick = true;
      startStream();
      flushQueue();
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) {
        phase = 'notfound';
        return;
      }
      if (e instanceof ApiError && e.status === 403 && (e.code === 'sso_required' || e.code === 'sso_unavailable' || e.code === 'lti_required')) {
        access = await api.get<ParticipantAccessInfo>('/api/v1/access/' + encodeURIComponent(code)).catch(() => null);
        phase = 'signin';
        return;
      }
      if (e instanceof ApiError && e.code === 'full') {
        phase = 'error';
        message = ta('part.full');
        return;
      }
      // Network trouble or rate limiting: keep trying with jittered backoff.
      // Meanwhile show the last known question so answers can be queued.
      if (!frame) frame = loadFrame<ParticipantFrame>(frameKV, code);
      if (!ahead) ahead = loadAhead(frameKV, code);
      phase = 'joining';
      retrying = true;
      setTimeout(join, (e as ApiError & { retryAfter?: number }).retryAfter ?? backoffDelay(joinAttempt++));
    }
  }

  // The session continues in another presentation (the presenter followed
  // a link): move on to its code by itself, so nobody types a new one. The
  // nickname comes along. A QR-only presentation can only be joined by
  // scanning the big screen, so the phone says so instead.
  const followKV = pickStorage(() => window.sessionStorage);
  let followBlocked = $state(false);
  let followTimer: ReturnType<typeof setTimeout> | undefined;
  function moveOn(f: ParticipantFrame) {
    const fw = f.follow;
    if (!fw || f.active || !fw.code || followTimer || followBlocked) return;
    if (!followAllowed(followKV, Date.now())) {
      followBlocked = true;
      return;
    }
    app.announce = ta('links.phoneMoving', { title: fw.title });
    const to = fw.code;
    followTimer = setTimeout(() => goFollow(to), 1200);
  }
  function goFollow(to: string) {
    if (hasRealNick(mine.nickname)) store.set('carry-nick:' + normalizeCode(to), mine.nickname);
    navigate(followPath(to, location.pathname), true);
  }

  function hasRealNick(n: string) {
    return !!n && !/^[A-Z][a-z]+ [A-Z][a-z]+$/.test(n);
  }

  async function rejoin() {
    stream?.stop();
    store.clearToken(code);
    message = ta('part.rejoin');
    await join();
    message = '';
  }

  function startStream() {
    stream?.stop();
    stream = new LiveStream<ParticipantFrame>({
      url: `/api/v1/live/${code}/stream?t=${encodeURIComponent(token)}`,
      ...realtimeOptions(app.info?.realtime, `/api/v1/live/${code}/ws?t=${encodeURIComponent(token)}`, location, typeof WebSocket !== 'undefined'),
      onFrame: (f) => {
        if (f.type !== 'state') return;
        const prevSlide = frame?.slide?.id;
        frame = f;
        rememberFrame(f);
        moveOn(f);
        retrying = false;
        if (f.slide && f.slide.id !== prevSlide) {
          editing = null;
          message = '';
          if (f.slide.type === 'qa') tab = 'qa';
          else if (isInteractive(f.slide.type)) tab = 'vote';
          app.announce = ta('a11y.newSlide', { title: f.slide.title });
        }
        if (f.slide?.type === 'quiz' && f.quiz?.revealed && confirmed[f.slide.id] === f.slide.round) refreshMine(2000);
      },
      onState: (s) => {
        conn = s;
        if (s === 'open') flushQueue();
      },
      poll: async () => {
        try {
          return await api.get<ParticipantFrame>(`/api/v1/live/${code}/state`, headers());
        } catch (e) {
          if (e instanceof ApiError && e.status === 401) rejoin();
          throw e;
        }
      },
    }).start();
  }

  let mineTimer: ReturnType<typeof setTimeout> | undefined;
  function refreshMine(spread = 0) {
    clearTimeout(mineTimer);
    // Spread requests so a reveal does not trigger thousands of simultaneous calls.
    mineTimer = setTimeout(async () => {
      try {
        mine = await api.get<MyAnswers>(`/api/v1/live/${code}/me`, headers());
      } catch {
        /* non-critical */
      }
    }, Math.random() * spread);
  }

  function queueKey(pid: string) {
    return `${code}:${pid}`;
  }

  function safeIndexedDB(): IDBFactory | null {
    try {
      return typeof indexedDB === 'undefined' ? null : indexedDB;
    } catch {
      return null; // some private modes throw on access
    }
  }

  async function initQueue() {
    const qs = await openQueueStore({ indexedDB: safeIndexedDB(), localStorage: () => window.localStorage });
    if (destroyed) return;
    outbox = new Outbox({
      store: qs,
      key: queueKey(store.get('pid:' + code) ?? 'new'),
      send: (a) => {
        if (!token) return Promise.reject(new ApiError(0, 'network', 'not joined yet'));
        return api.request(`/api/v1/live/${code}${a.path}`, { method: 'POST', body: a.body ?? {}, headers: { ...headers(), 'Idempotency-Key': a.id } });
      },
      reauth: async () => {
        await rejoin();
        return phase === 'ready' && !!token;
      },
      onAck: acknowledged,
      // Durable mode: an answer stays queued (as "sent") until the server
      // confirms it is stored in its database.
      settled: (a, r) => settles(a.kind, r),
      onAccept: accepted,
      onDrop: dropped,
      onChange: syncQueue,
    });
    await outbox.load();
  }

  function syncQueue() {
    if (!outbox) return;
    queued = outbox.items.slice();
    queueDurable = outbox.durable;
    queueWaiting = outbox.nextRetryMs !== null;
  }

  function flushQueue() {
    if (token && outbox && !destroyed) void outbox.flush();
  }

  type RespondMeta = { slideId: string; round: number; multi: boolean; max: number };

  /** The server applied an answer but has not confirmed it is stored yet. */
  function accepted(a: QueuedAction, result: unknown) {
    if (a.kind !== 'respond') return;
    applyReceipt(a, result as Receipt);
    app.announce = ta('receipt.sent') + ' ' + ta('receipt.sentPending');
  }

  /** Shows the server's view of an applied answer (accepted or settled). */
  function applyReceipt(a: QueuedAction, rc: Receipt) {
    const m = a.meta as RespondMeta;
    if (m.multi) {
      mine.entries = { ...mine.entries, [m.slideId]: m.max - rc.remaining };
      pending = { ...pending, [m.slideId]: !!rc.pending };
    } else {
      // Puzzles: the server decides (merged clues, solved words, an accepted bingo).
      mine.answers = { ...mine.answers, [m.slideId]: rc?.answer ?? (a.body as { answer: Answer }).answer };
    }
  }

  function acknowledged(a: QueuedAction, result: unknown) {
    if (a.kind === 'respond') {
      const m = a.meta as RespondMeta;
      const rc = result as Receipt;
      confirmed = { ...confirmed, [m.slideId]: rc.round };
      if (isSaved(rc)) {
        savedRounds = { ...savedRounds, [m.slideId]: rc.round };
        store.markSaved(code, m.slideId, rc.round);
      }
      // The server decides the path; if it disagrees with the phone (the deck
      // was edited, or answers changed elsewhere), fetch its view.
      if (rc.next && rc.next !== localNext(m.slideId)) refreshMine();
      store.markAnswered(code, m.slideId, rc.round);
      applyReceipt(a, rc);
      // A quiz answer puts a player without a team into one: show it.
      if (frame?.settings.teams?.enabled && !mine.team) refreshMine(1000);
      app.announce = isSaved(rc) ? ta('receipt.saved') : ta('receipt.sent') + ' ' + ta('receipt.sentFast');
      if (navigator.vibrate) navigator.vibrate(30);
      answeredCount++;
    } else if (a.kind === 'ask') {
      message = (result as QuestionView).status === 'pending' ? ta('part.askPending') : ta('part.askSent');
      app.announce = message;
    } else if (a.kind === 'nickname') {
      mine.nickname = (result as { nickname: string }).nickname;
    } else if (a.kind === 'avatar') {
      mine.avatar = (result as { avatar: string }).avatar;
      mine.avatar_picked = true;
    }
  }

  const dropReasons: Record<string, string> = {
    closed: 'queue.reasonClosed',
    not_current: 'queue.reasonClosed',
    not_found: 'queue.reasonClosed',
    qa_disabled: 'queue.reasonClosed',
    qa_closed: 'queue.reasonQAClosed',
    qa_not_open: 'queue.reasonQANotOpen',
    locked: 'queue.reasonLocked',
    time_up: 'queue.reasonTimeUp',
    limit: 'queue.reasonLimit',
    rejected: 'queue.reasonRejected',
    expired: 'queue.reasonExpired',
    not_on_path: 'queue.reasonPath',
  };

  function dropped(a: QueuedAction, reason: string) {
    const why = ta(dropReasons[reason] ?? 'queue.reasonInvalid');
    if (a.kind === 'respond') {
      const m = a.meta as RespondMeta;
      if (reason === 'already_answered' || reason === 'superseded') {
        // The server has an answer (this one, or a newer one that replaced it).
        confirmed = { ...confirmed, [m.slideId]: m.round };
        if (reason === 'already_answered') refreshMine();
        return;
      }
      message = ta('queue.notSent', { reason: why });
    } else if (a.kind === 'ask') {
      message = ta('queue.questionNotSent', { reason: why });
    } else if (a.kind === 'vote') {
      const { id, on } = a.meta as { id: string; on: boolean };
      mine.votes = on ? mine.votes.filter((v) => v !== id) : mine.votes.includes(id) ? mine.votes : [...mine.votes, id];
      return;
    } else if (a.kind === 'avatar') {
      mine.avatar_picked = false;
      return;
    } else if (a.kind === 'nickname') {
      if (reason === 'rejected') {
        showNick = true;
        message = ta('part.rejected');
      }
      return;
    }
    app.announce = message;
  }

  /** Queues an action; false (and a message) when the queue is full or not ready. */
  function queue(kind: QueuedAction['kind'], path: string, body: unknown, opts: { slot?: string; meta?: Record<string, unknown> } = {}) {
    if (outbox?.enqueue(kind, path, body, opts)) return true;
    message = ta('part.error');
    return false;
  }

  function respond(slide: Slide, answer: Answer) {
    message = '';
    // Word-cloud, open-text, quadrant notes and prediction reflections
    // add up, so each is its own action.
    const multi = slide.type === 'word_cloud' || slide.type === 'open_text' || slide.type === 'quadrant_notes' || (slide.type === 'prediction' && !!answer.text);
    const meta: RespondMeta = { slideId: slide.id, round: slide.round ?? 0, multi, max: slide.max_entries ?? 1 };
    // A changed answer replaces an unsent one; a before/after answer only
    // replaces one of the same phase.
    const ph = phaseOf(slide);
    const slot = multi ? undefined : 'respond:' + slide.id + (slide.type === 'before_after' ? ':' + ph : '');
    if (slide.type === 'before_after') phaseSent = { ...phaseSent, [slide.id + ':' + ph]: slide.round ?? 0 };
    if (!queue('respond', '/respond', { slide_id: slide.id, answer }, { slot, meta })) return;
    editing = null;
    app.announce = sendingNow ? ta('part.sending') : ta('receipt.waiting') + '. ' + ta('receipt.waitingSub');
  }

  function ask(e: SubmitEvent) {
    e.preventDefault();
    if (!qaText.trim()) return;
    if (!queue('ask', '/questions', { text: qaText, anonymous: qaAnon })) return;
    qaText = '';
    message = online && conn === 'open' ? ta('part.sending') : ta('queue.questionSaved');
    app.announce = message;
  }

  function vote(id: string, on: boolean) {
    mine.votes = on ? [...mine.votes, id] : mine.votes.filter((v) => v !== id);
    queue('vote', `/questions/${encodeURIComponent(id)}/vote`, { on }, { slot: 'vote:' + id, meta: { id, on } });
  }

  async function react(kind: string) {
    try {
      await api.post(`/api/v1/live/${code}/react`, { kind }, headers());
    } catch {
      /* reactions are best-effort */
    }
  }

  async function pickTeam(id: string) {
    teamBusy = true;
    try {
      const r = await api.post<{ team: string }>(`/api/v1/live/${code}/team`, { team: id }, headers());
      mine.team = r.team;
      teamLater = true;
      teamOpen = false;
      app.announce = ta('teams.joined', { team: teamById(settings?.teams, r.team)?.name ?? '' });
    } catch (e) {
      message = e instanceof ApiError && e.code === 'teams_locked' ? ta('teams.locked') : ta('part.error');
      app.announce = message;
      teamLater = true;
      teamOpen = false;
      refreshMine();
    } finally {
      teamBusy = false;
    }
  }

  function laterTeam() {
    store.set('team-asked:' + code, '1');
    teamLater = true;
    teamOpen = false;
  }

  function saveNick(e?: SubmitEvent) {
    e?.preventDefault();
    store.set('nick-asked:' + code, '1');
    showNick = false;
    if (settings?.avatars) {
      store.set('avatar-asked:' + code, '1');
      if (avatar && e) {
        mine.avatar = avatar;
        mine.avatar_picked = true;
        queue('avatar', '/avatar', { avatar }, { slot: 'avatar' });
      }
    }
    if (!nick.trim() || !settings?.nicknames) return;
    mine.nickname = nick.trim();
    queue('nickname', '/nickname', { nickname: nick }, { slot: 'nickname' });
  }

  const onOnline = () => {
    online = true;
    flushQueue();
  };
  const onOffline = () => (online = false);
  const onVisible = () => {
    if (document.visibilityState === 'visible') flushQueue();
  };
  window.addEventListener('online', onOnline);
  window.addEventListener('offline', onOffline);
  document.addEventListener('visibilitychange', onVisible);

  if (code) join();

  onDestroy(() => {
    destroyed = true;
    outbox?.stop();
    document.removeEventListener('visibilitychange', onVisible);
    stream?.stop();
    clearTimeout(mineTimer);
    clearTimeout(aheadTimer);
    clearTimeout(followTimer);
    window.removeEventListener('online', onOnline);
    window.removeEventListener('offline', onOffline);
    overrideLang(null);
    phoneSound.stop();
  });

  // Text size of this device (independent of browser zoom): scales the
  // root font size while this view is open; the layout reflows (rem units).
  let textSize = $state(readPhoneZoom(store));
  let textOpen = $state(false);
  function setTextSize(z: number) {
    textSize = z;
    writePhoneZoom(store, z);
  }
  $effect(() => {
    const root = document.documentElement;
    root.classList.add('pview');
    root.style.setProperty('--pz', String(textSize / 100));
    return () => {
      root.classList.remove('pview');
      root.style.removeProperty('--pz');
    };
  });

  const settings = $derived(frame?.settings);
  const slide = $derived(frame?.slide);
  // Q&A opening hours, on the server's clock; re-checked when they begin or end.
  let qaNow = $state(Date.now());
  const skew = $derived(frame ? frame.server_time - Date.now() : 0);
  $effect(() => {
    const wait = nextBoundary(settings, qaNow + untrack(() => skew));
    if (wait === null) return;
    const h = setTimeout(() => (qaNow = Date.now()), Math.min(wait + 500, 2 ** 31 - 1));
    return () => clearTimeout(h);
  });
  const serverNow = $derived(qaNow + skew);
  const qaAsk = $derived(qaCanAsk(settings, serverNow, !!frame?.active));
  const qaLine = $derived(settings?.qa_enabled ? qaStatus(settings, serverNow, alang()) : null);
  /** Q&A is offered outside the live session: within the opening hours or as a published follow-up list. */
  const qaOffline = $derived(!!settings?.qa_enabled && !frame?.active && (qaAsk || !!frame?.questions?.length));
  const followupShown = $derived(!!settings?.qa_publish_followup && !frame?.active);
  const vars = $derived(settings ? styleString(brandingVars(settings.primary_color, settings.accent_color)) : '');
  /** Answers for a slide still in the phone's queue (accepted ones included). */
  const inQueueFor = (s: Slide) => queued.filter((a) => a.kind === 'respond' && (a.meta as RespondMeta | undefined)?.slideId === s.id && (a.meta as RespondMeta).round === (s.round ?? 0));
  /** Answers saved on the phone that the server has not accepted yet, per slide. */
  const queuedFor = (s: Slide) => inQueueFor(s).filter((a) => !a.accepted);
  const isQueued = (s: Slide | undefined) => !!s && inQueueFor(s).length > 0;
  const answeredNow = (s: Slide | undefined) => !!s && (confirmed[s.id] === (s.round ?? 0) || isQueued(s));
  /** waiting (on the phone), sent (accepted) or saved (stored by the server). */
  const stateOf = (s: Slide) =>
    receiptState({
      slideId: s.id,
      round: s.round ?? 0,
      queued: queuedFor(s).length,
      accepted: inQueueFor(s).length - queuedFor(s).length,
      confirmedRound: confirmed[s.id],
      savedRound: savedRounds[s.id],
      mine,
    });
  const fastMode = $derived(mine.durability === 'fast');
  const previousAnswer = (s: Slide): Answer | undefined => {
    const q = inQueueFor(s).at(-1);
    return q && !(q.meta as RespondMeta).multi ? (q.body as { answer: Answer }).answer : mine.answers[s.id];
  };
  const sendingNow = $derived(online && conn === 'open');
  const queuedAnswers = $derived(queued.filter((a) => a.kind === 'respond' && !a.accepted).length);
  const allAudience = $derived(ahead?.slides ?? []);
  /** The participant's way through a self-paced survey (skip logic, their own order), from their own answers, as far as the phone has the questions. */
  const known = $derived(
    aheadPath(ahead, (id) => {
      const s = allAudience.find((x) => x.id === id);
      return s ? previousAnswer(s) : undefined;
    }),
  );
  const audiencePath = $derived(known.path);
  const audienceSlides = $derived(audiencePath.map((id) => allAudience.find((s) => s.id === id)!).filter(Boolean));
  /** Questions on the path in all (estimated with skip logic or before the rest has arrived). */
  const audienceTotal = $derived(pathTotal(known, ahead?.path ?? []));
  /** Past the questions the phone has: the next one arrives from the server. */
  const atEdge = $derived(!!known.stop && audienceIndex >= audienceSlides.length);
  const curAudience = $derived(atEdge ? undefined : audienceSlides[Math.min(audienceIndex, Math.max(0, audienceSlides.length - 1))]);
  function localNext(slideId: string): string {
    return nextOnPath(known, slideId);
  }
  let aheadBusy = false;
  let aheadAgain: string | null = null;
  async function fetchAhead(at: string) {
    if (!token || destroyed || settings?.pace !== 'audience' || !frame?.active) return;
    if (aheadBusy) {
      aheadAgain = at;
      return;
    }
    aheadBusy = true;
    try {
      const v = await api.post<AheadView>(`/api/v1/live/${encodeURIComponent(code)}/ahead`, { at }, headers());
      ahead = mergeAhead(ahead, v);
      saveAhead(frameKV, code, ahead);
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) rejoin();
      // Otherwise (offline, rate limited, the session closed) the phone
      // keeps its window and asks again on the next move or reconnect.
    } finally {
      aheadBusy = false;
    }
    if (aheadAgain !== null) {
      const next = aheadAgain;
      aheadAgain = null;
      void fetchAhead(next);
    }
  }
  // Ask for the window when the questions change (spread over 2 s, so an
  // edit does not make every phone ask at once), on every move and when the
  // connection is back; at the edge, again once more questions arrived.
  // Only primitive values are tracked: frames arrive many times a second.
  const deckNow = $derived(frame?.deck ?? '');
  /** The server can be asked (stream open, or polling while it cannot be). */
  const reachable = $derived(online && (conn === 'open' || conn === 'polling'));
  const selfPacedLive = $derived(phase === 'ready' && settings?.pace === 'audience' && !!frame?.active);
  const curId = $derived(curAudience?.id ?? '');
  const edgeKey = $derived(atEdge ? (audiencePath.at(-1) ?? '') + ':' + allAudience.length : '');
  let aheadTimer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    if (!selfPacedLive || !reachable) return;
    const stale = deckNow !== untrack(() => ahead?.deck);
    const at = edgeKey ? edgeKey.slice(0, edgeKey.lastIndexOf(':')) : curId;
    const first = !untrack(() => ahead);
    clearTimeout(aheadTimer);
    aheadTimer = setTimeout(() => void fetchAhead(at), first ? 0 : stale ? Math.random() * 2000 : 200);
    return () => clearTimeout(aheadTimer);
  });
  const teamSet = $derived(settings?.teams);
  const myTeam = $derived(teamById(teamSet, mine.team));
  const askTeam = $derived(!!teamSet?.enabled && teamSet.assign !== 'auto' && !frame?.teams_locked && (teamOpen || (!mine.team && !teamLater)) && !showNick && phase === 'ready');
  const doneCount = $derived(audienceSlides.filter((s) => answeredNow(s)).length);
  // Progress meter (when the presenter switched it on): the server's
  // position in presenter pace; in a self-paced survey the participant's own
  // path and answers, an estimate when skip logic can still change the path.
  const progSet = $derived(progressSettings(settings?.progress));
  const hasSkipLogic = $derived(!!ahead?.branching);
  const meter = $derived.by(() => {
    if (!progSet || !frame?.active || phase !== 'ready' || tab === 'qa') return null;
    if (settings?.pace === 'audience') {
      if (hiddenNow(progSet, curAudience?.type, null, curTimer)) return null;
      return selfPaced(audienceIndex, audienceTotal, doneCount, hasSkipLogic);
    }
    if (hiddenNow(progSet, slide?.type, frame.quiz, frame.timer)) return null;
    return fromView(frame.progress, progSet.count);
  });
  const meterKey = $derived(settings?.pace === 'audience' ? (curAudience?.id ?? '') : (slide?.id ?? ''));
  // The emoji of the current slide's reaction set (none when reactions
  // are off here), named in the audience's language.
  const reactions = $derived((frame?.reaction_set ?? []).map((k) => [k, reactionChar(k)] as const).filter(([, e]) => e));
  $effect(() => ensureEmojiNames(frame?.reaction_set));
  const remainingFor = (s: Slide) =>
    Math.max(0, (s.max_entries ?? 1) - (mine.entries[s.id] ?? 0) - queuedFor(s).filter((a) => (a.meta as RespondMeta | undefined)?.multi).length);
  /** Before/after phases answered in this round (sent from this phone). */
  let phaseSent = $state<Record<string, number>>({});
  /** Whether the participant is done with the slide in its current phase. */
  function doneNow(s: Slide): boolean {
    if (isPuzzle(s.type)) return false; // the puzzle stays open while it is played
    if (s.type === 'prediction' && s.phase === 'reflect') return remainingFor(s) < (s.max_entries ?? 1);
    if (s.type === 'before_after') {
      const ph = phaseOf(s);
      const a = mine.answers[s.id];
      return phaseSent[s.id + ':' + ph] === (s.round ?? 0) || !!(ph === 'after' ? a?.after : a?.before);
    }
    return answeredNow(s);
  }
  const entryKind = (s: Slide) => s.type === 'word_cloud' || s.type === 'open_text' || s.type === 'quadrant_notes' || (s.type === 'prediction' && s.phase === 'reflect');
  // Sound on the phone: only after the participant opts in ("Turn on
  // sound", a tap that also satisfies the browser's autoplay rules).
  const phoneSound = soundDirector('phone');
  let answeredCount = $state(0);
  // Self-paced countdowns: each participant's own clock per question, from
  // when the server first heard that this phone opened it (the server
  // enforces it; the phone only shows it). Keyed by slide and round.
  let countdowns = $state<Record<string, PhoneCountdown>>({});
  const cdAsking = new Set<string>();
  const cdRefused = new Set<string>();
  let cdNow = $state(Date.now());
  const cdKey = (s: Slide) => s.id + ':' + (s.round ?? 0);
  const selfPacedNow = $derived(settings?.pace === 'audience');
  // A reloaded phone shows the same clock as before.
  $effect(() => {
    const m = mine.countdowns;
    if (!m) return;
    untrack(() => {
      const next = { ...countdowns };
      for (const [id, cd] of Object.entries(m)) {
        const s = allAudience.find((x) => x.id === id);
        if (s) next[cdKey(s)] = received(cd, Date.now());
      }
      countdowns = next;
    });
  });
  async function openCountdown(s: Slide, k: string) {
    if (cdAsking.has(k) || cdRefused.has(k) || !token) return;
    cdAsking.add(k);
    try {
      const r = await api.post<CountdownView>(`/api/v1/live/${encodeURIComponent(code)}/countdown`, { slide_id: s.id }, headers());
      countdowns = { ...countdowns, [k]: received(r, Date.now()) };
    } catch (e) {
      // Refused (no participant clock here): keep the phone's own estimate.
      // Network trouble: ask again when the connection is back.
      if (e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 429 && e.status !== 401) cdRefused.add(k);
    } finally {
      cdAsking.delete(k);
    }
  }
  $effect(() => {
    const s = curAudience;
    if (!s || !selfPacedNow || !frame?.active || phase !== 'ready' || !selfTimed(s)) return;
    const k = cdKey(s);
    void conn; // ask again once the connection is back
    const have = untrack(() => countdowns[k]);
    if (have && !have.local) return;
    if (!have) countdowns = { ...untrack(() => countdowns), [k]: localCountdown(s.id, s.timer ?? 0, timerLocks(s), Date.now()) };
    void openCountdown(s, k);
  });
  const curCountdown = $derived(selfPacedNow && curAudience && selfTimed(curAudience) ? countdowns[cdKey(curAudience)] : undefined);
  $effect(() => {
    if (!curCountdown) return;
    cdNow = Date.now();
    const h = setInterval(() => (cdNow = Date.now()), 500);
    return () => clearInterval(h);
  });
  const curTimer = $derived(curCountdown ? countdownTimer(curCountdown, cdNow) : undefined);
  const cdSkew = (cd: PhoneCountdown) => cd.server_time - cd.client_at;
  /** A self-paced question whose countdown locks has run out on this phone. */
  const selfTimeUp = (s: Slide) => selfPacedNow && selfTimed(s) && timerLocks(s) && countdownOver(countdowns[cdKey(s)], cdNow);
  const soundSlide = $derived(settings?.pace === 'audience' ? curAudience : slide);
  // The slide's visual effect, when the presenter also plays it on phones
  // (presenter pace only: self-paced phones each show their own question).
  const fxSlide = $derived(phase === 'ready' && frame && settings?.pace !== 'audience' && !frame.special?.overlay ? slide : undefined);
  const soundy = $derived(phase === 'ready' && !!frame && hasSound(settings?.sound, [soundSlide], 'phone'));
  $effect(() => {
    if (!frame) return;
    phoneSound.update({
      settings: settings?.sound, slide: soundSlide, active: frame.active, quiz: frame.quiz,
      timer: selfPacedNow ? curTimer : frame.timer, skew: selfPacedNow && curCountdown ? cdSkew(curCountdown) : frame.server_time - Date.now(),
      answered: answeredCount, verdict: quizResult, remoteMuted: !!frame.sound_muted,
      // Self-paced questions start when this phone opens them.
      slideAt: settings?.pace === 'audience' ? undefined : frame.slide_at, revealAt: frame.reveal_at,
    });
  });
  const quizResult = $derived.by(() => {
    if (!slide || slide.type !== 'quiz' || !frame?.quiz?.revealed) return null;
    // The server's verdict covers every quiz kind (and manual grades).
    const o = mine.quiz?.[slide.id];
    if (o) return o.correct ? 'right' : o.partial ? 'partial' : 'wrong';
    if (slide.quiz_kind === 'graded' && mine.answers[slide.id]) return 'grading';
    if (!slide.correct) return null;
    const my = mine.answers[slide.id]?.choices?.[0];
    if (!my) return 'none';
    return slide.correct.includes(my) ? 'right' : 'wrong';
  });
</script>

{#snippet answering(s: Slide)}
  {@const done = doneNow(s)}
  {@const multiEntry = entryKind(s)}
  {#if done && editing !== s.id && !(multiEntry && remainingFor(s) > 0 && editing === s.id)}
    {@const st = stateOf(s) ?? 'sent'}
    {@const waiting = st === 'waiting'}
    <div class="confirm" in:fly={{ y: 20, duration: 350 }} data-receipt={st}>
      {#if waiting}
        <div class="tick waiting" aria-hidden="true"><Icon name="upload" size={40} /></div>
        <h2>{sendingNow ? ta('part.sending') : ta('receipt.waiting')}</h2>
        <p class="muted">{ta('receipt.waitingSub')}</p>
        {#if !queueDurable}<p class="muted">{ta('queue.keepOpen')}</p>{/if}
      {:else if st === 'sent'}
        <div class="tick sent" aria-hidden="true"><Icon name="send" size={40} /></div>
        <h2>{ta('receipt.sent')}</h2>
        <p class="muted">{fastMode ? ta('receipt.sentFast') : ta('receipt.sentPending')}</p>
      {:else}
        <div class="tick" aria-hidden="true"><Icon name="check" size={46} /></div>
        <h2>{ta('receipt.saved')}</h2>
      {/if}
      {#if pending[s.id] && !waiting}<p class="muted">{ta('part.pending')}</p>{/if}
      {#if waiting}
        <!-- the outcome is shown once the server acknowledges -->
      {:else if s.type === 'quiz'}
        {@const grade = mine.answers[s.id]?.grade}
        {#if quizResult === 'right'}<p class="verdict right">{ta('part.correct')} 🎉</p>{:else if quizResult === 'partial'}<p class="verdict partial">{ta('part.partlyCorrect', { score: mine.quiz?.[s.id]?.score ?? 0 })}</p>{:else if quizResult === 'wrong'}<p class="verdict wrong">{ta('part.wrong')}</p>{:else if quizResult === 'grading' && !grade}<p class="muted">{ta('part.awaitingGrade')}</p>{/if}
        {#if grade?.comment}<p class="grade-comment"><strong>{ta('part.gradeComment')}</strong> {grade.comment}</p>{/if}
        {#if quizResult && mine.score}<p class="score">{ta('part.yourScore', { score: mine.score })}</p>{/if}
      {:else if frame?.settings.pace !== 'audience'}
        <p class="muted">{frame?.locked ? ta('part.locked') : multiEntry ? '' : ta('part.registeredSub')}</p>
      {/if}
      <div class="row center-row">
        {#if selfTimeUp(s)}
          <!-- the participant's time for this question is over -->
        {:else if multiEntry && remainingFor(s) > 0 && !frame?.locked}
          <button class="btn big" type="button" onclick={() => (editing = s.id)}><Icon name="plus" />{ta('part.addAnother')}</button>
        {:else if !multiEntry && s.type !== 'quiz' && !frame?.locked}
          <button class="btn" type="button" onclick={() => (editing = s.id)}>{ta('part.change')}</button>
        {/if}
      </div>
      {#if frame?.settings.pace !== 'audience'}
        <p class="waiting"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{ta('part.waitingNext')}</p>
      {/if}
    </div>
  {:else if selfTimeUp(s)}
    <div class="confirm" data-countdown="up"><div class="tick lock" aria-hidden="true"><Icon name="timer" size={40} /></div><h2>{ta('part.timeUp')}</h2><p class="muted">{ta('countdown.continue')}</p></div>
  {:else if frame?.locked && frame.settings.pace !== 'audience'}
    <div class="confirm"><div class="tick lock" aria-hidden="true"><Icon name="lock" size={40} /></div><h2>{ta('part.locked')}</h2><p class="waiting">{ta('part.waitingNext')}</p></div>
  {:else if s.type === 'quiz' && frame?.quiz?.revealed}
    <div class="confirm"><div class="tick lock" aria-hidden="true"><Icon name="timer" size={40} /></div><h2>{ta('part.timeUp')}</h2><p class="waiting">{ta('part.waitingNext')}</p></div>
  {:else}
    {#key s.id + ':' + (s.round ?? 0) + ':' + phaseOf(s)}
      <AnswerForm slide={s} lang={alang()} participant={store.get('pid:' + code) ?? ''} previous={previousAnswer(s)} remaining={multiEntry ? remainingFor(s) : undefined} onsubmit={(a) => respond(s, a)} />
    {/key}
  {/if}
{/snippet}

<div
  class="part stage"
  data-theme={settings?.theme ?? 'light'}
  data-font={settings?.font ?? 'inter'}
  data-decoration={decorationOf(settings?.theme ?? 'light')}
  style={vars}
>
  <header class="phead" inert={showNick}>
    <div class="pinfo">
      {#if settings?.logo}
        {@const ls = logoStyleOf(settings.logo_style)}
        <span class="plate" class:plated={(ls.plate_opacity ?? 0) > 0} style:background={plateColor(ls)}><img class="plogo" use:art={settings.logo} alt="" style:opacity={ls.opacity < 100 ? ls.opacity / 100 : undefined} /></span>
      {:else}<img class="plogo" src="/logo-mark.svg" alt="" />{/if}
      <div class="ptitle">
        <strong>{frame?.title ?? ''}</strong>
        <span class="muted">{formatCode(code)}</span>
        {#if myTeam}
          <button class="teambadge" type="button" onclick={() => (teamOpen = true)} disabled={teamSet?.assign === 'auto' || frame?.teams_locked} aria-label={ta('teams.yourTeam', { team: myTeam.name })}>
            <i style:background={myTeam.color} aria-hidden="true"></i>{myTeam.name}
          </button>
        {/if}
      </div>
    </div>
    <div class="conn {conn}" role="status" aria-label={(conn === 'open' ? ta('conn.live') : conn === 'polling' ? ta('conn.polling') : ta('conn.reconnecting')) + (queued.length ? ' — ' + ta('queue.waiting', { count: queued.length }) : '')}>
      <Icon name={online ? 'wifi' : 'wifi-off'} size={18} />
      <span>{conn === 'open' ? ta('conn.live') : conn === 'polling' ? ta('conn.polling') : conn === 'connecting' ? ta('conn.connecting') : ta('conn.reconnecting')}</span>
      {#if queued.length}<span class="qcount" title={ta('queue.waiting', { count: queued.length })}><Icon name="upload" size={14} />{queued.length}</span>{/if}
    </div>
    <button class="tsize" type="button" aria-expanded={textOpen} aria-controls="tsize-panel" aria-label={ta('part.textSize')} title={ta('part.textSize')} onclick={() => (textOpen = !textOpen)}><Icon name="text" size={20} /></button>
  </header>
  {#if frame && fxSlide?.effect}
    <SlideEffects effect={fxSlide.effect} slide={fxSlide.id} variant="phone" emoji={effectEmoji(frame.reaction_set)} {...fxState({ ...frame, revealed: frame.quiz?.revealed }, frame.timer, frame.quiz, frame.server_time)} />
  {/if}
  <div id="tsize-panel" class="tsize-panel" hidden={!textOpen} inert={showNick} onkeydown={(e) => e.key === 'Escape' && (textOpen = false)} role="presentation">
    <ZoomControls
      id="ptext"
      zoom={textSize}
      min={PHONE_STEPS[0]}
      max={PHONE_STEPS[PHONE_STEPS.length - 1]}
      label={ta('part.textSize')}
      inLabel={ta('part.textLarger')}
      outLabel={ta('part.textSmaller')}
      resetLabel={ta('part.textReset')}
      nowLabel={ta('part.textSizeNow', { zoom: textSize })}
      canReset={textSize !== ZOOM_DEFAULT}
      onstep={(d) => setTextSize(stepZoom(PHONE_STEPS, textSize, d))}
      onreset={() => setTextSize(ZOOM_DEFAULT)}
    />
  </div>

  {#if rehearsal}<RehearsalBanner mode={rehearsal} variant="phone" />{/if}
  {#if soundy}<div class="soundbar" inert={showNick}><SoundControls sound={phoneSound} variant="phone" idPrefix="part-snd" /></div>{/if}
  {#if !online || retrying || (queueWaiting && queued.length)}
    <div class="banner" role="status" transition:fade>
      {!online ? ta('part.offline') : queueWaiting && queued.length ? ta('queue.waiting', { count: queued.length }) : ta('part.retrying')}
    </div>
  {/if}

  {#if meter && progSet?.position !== 'bottom'}
    <div class="pmeter top"><ProgressMeter progress={meter} design={progSet!.design} lang={alang()} announceKey={meterKey} /></div>
  {/if}

  {#if frame && settings?.qa_enabled && phase === 'ready' && (frame.active || qaOffline)}
    <div class="tabs" role="tablist" inert={showNick} aria-label={frame.title}>
      <button role="tab" type="button" aria-selected={tab === 'vote'} onclick={() => (tab = 'vote')}><Icon name="bars" size={18} />{ta('part.vote')}</button>
      <button role="tab" type="button" aria-selected={tab === 'qa'} onclick={() => (tab = 'qa')}>
        <Icon name="question" size={18} />{ta('part.qa')}
        {#if frame.questions?.length}<span class="badge">{frame.questions.length}</span>{/if}
      </button>
    </div>
  {/if}

  <main id="main" tabindex="-1" class="pbody" inert={showNick}>
    {#if phase === 'invalid'}
      <div class="state"><h1>{ta('home.invalid')}</h1><a class="btn primary big" href="/">{ta('common.goHome')}</a></div>
    {:else if phase === 'notfound'}
      <div class="state"><div class="tick lock" aria-hidden="true"><Icon name="search" size={40} /></div><h1>{ta('home.notFound')}</h1><a class="btn primary big" href="/">{ta('common.back')}</a></div>
    {:else if phase === 'signin'}
      <section class="state signin" aria-labelledby="signin-h">
        <div class="tick lock" aria-hidden="true"><Icon name="lock" size={40} /></div>
        <h1 id="signin-h">{access?.participant_access === 'lti' ? ta('part.lti.title') : ta('part.sso.title')}</h1>
        {#if access?.title}<p><strong>{access.title}</strong></p>{/if}
        {#if access?.participant_access === 'lti'}
          <p role="alert">{ta('part.lti.required')}</p>
          <p class="muted">{ta('part.lti.help')}</p>
        {:else}
        {#if ssoReturn === 'denied'}<p class="error-text" role="alert">{ta('part.sso.denied')}</p>
        {:else if ssoReturn === 'failed'}<p class="error-text" role="alert">{ta('part.sso.failed')}</p>{/if}
        {#if access && !access.available}
          <p role="alert">{ta('part.sso.unavailable')}</p>
        {:else}
          <p>{ta('part.sso.intro', { provider: access?.provider || 'SSO' })}</p>
          <div class="shared">
            <h2>{ta('part.sso.sharedTitle')}</h2>
            <ul>
              <li>{ta('part.sso.shared1')}</li>
              {#if access?.domains?.length}<li>{ta('part.sso.sharedDomains', { list: access.domains.join(', ') })}</li>{/if}
              {#if access?.groups_required}<li>{ta('part.sso.sharedGroups')}</li>{/if}
              <li>{ta('part.sso.shared2')}</li>
              <li>{ta('part.sso.shared3')}</li>
            </ul>
            {#if access?.privacy_url}<p><a href={access.privacy_url} target="_blank" rel="noopener noreferrer">{ta('part.sso.privacy')}</a></p>{/if}
          </div>
          <a class="btn primary big" href={signInURL(code)}><Icon name="lock" size={20} />{ta('part.sso.continue', { provider: access?.provider || 'SSO' })}</a>
        {/if}
        {/if}
      </section>
    {:else if phase === 'error'}
      <div class="state"><h1>{message}</h1><button class="btn primary big" onclick={join}>{ta('common.retry')}</button></div>
    {:else if !frame}
      <div class="state" aria-busy="true">
        <span class="spinner big-spin"></span><p>{ta('part.joining')}</p>
        {#if queuedAnswers}<p class="muted" role="status">{ta('queue.savedCount', { count: queuedAnswers })}</p>{/if}
      </div>
    {:else if tab === 'qa' && settings?.qa_enabled}
      <section class="qa-section" aria-labelledby="qa-h">
        <h1 id="qa-h" class="qtitle">{slide?.type === 'qa' && frame.active ? slide.title : followupShown && !qaAsk ? ta('qa.followupTitle') : ta('part.ask')}</h1>
        {#if qaLine}<p class="qaline" role="status"><Icon name="timer" size={16} />{ta(qaLine.key, qaLine.params)}</p>{/if}
        {#if qaAsk}
        <form class="ask" onsubmit={ask}>
          <label class="sr-only" for="qa-text">{ta('part.askPlaceholder')}</label>
          <textarea id="qa-text" bind:value={qaText} rows="3" maxlength="600" placeholder={ta('part.askPlaceholder')}></textarea>
          <div class="row">
            <label class="check"><input type="checkbox" bind:checked={qaAnon} />{ta('part.askAnon')}</label>
            <span class="spacer"></span>
            <button class="btn primary big" type="submit" disabled={!qaText.trim()}><Icon name="send" />{ta('part.submit')}</button>
          </div>
        </form>
        {/if}
        {#if message}<p class="msg" role="status">{message}</p>{/if}
        <QAList questions={frame.questions ?? []} {myVotes} onvote={qaAsk ? vote : undefined} followup={followupShown} />
      </section>
    {:else if frame.special}
      <!-- A start, pause or end screen: calm, nothing to answer. -->
      <div class="slide special-phone"><SpecialScreen view={frame.special} serverTime={frame.server_time} phone /></div>
    {:else if frame.calm === 'start'}
      <!-- The start screen is kept off phones (Settings.hide_start_on_phones): the plain "you are in" screen. -->
      <div class="state" data-calm="start">
        <div class="pulse-ring" aria-hidden="true"></div>
        <h1>{frame.title}</h1>
        <p class="waiting">{ta('special.phoneStart')}</p>
        {#if mine.nickname && (settings?.nicknames || settings?.avatars)}<p class="muted youare">{#if settings?.avatars && mine.avatar}<AvatarImg id={mine.avatar} size="2em" /> {/if}{ta('part.youAre', { name: mine.nickname })}</p>{/if}
      </div>
    {:else if frame.calm === 'end'}
      <!-- The end screen is kept off phones (Settings.hide_end_on_phones): a plain thank-you. -->
      <div class="state" data-calm="end">
        <div class="tick" aria-hidden="true"><Icon name="check" size={46} /></div>
        <h1>{ta('part.thanks')}</h1>
        <p class="waiting">{ta('part.ended')}</p>
      </div>
    {:else if !frame.active && frame.follow}
      <div class="state follow" role="status">
        <h1>{ta('links.phoneContinues', { title: frame.follow.title })}</h1>
        {#if frame.follow.code}
          <p class="waiting">{followBlocked ? ta('links.phoneTap') : ta('links.phoneTaking')}</p>
          <button class="btn primary big" type="button" onclick={() => goFollow(frame!.follow!.code!)}>{ta('links.phoneGo')}<Icon name="chevron-right" /></button>
        {:else}
          <p class="waiting">{ta('links.phoneScan')}</p>
        {/if}
      </div>
    {:else if !frame.active}
      <div class="state">
        <div class="pulse-ring" aria-hidden="true"></div>
        <h1>{frame.title}</h1>
        {#if schedule?.status === 'upcoming'}
          <ScheduleCountdown {code} {headers} initial={schedule} />
        {:else}
          <p class="waiting">{ta('part.waitingStart')}</p>
        {/if}
        {#if mine.nickname && (settings?.nicknames || settings?.avatars)}<p class="muted youare">{#if settings?.avatars && mine.avatar}<AvatarImg id={mine.avatar} size="2em" /> {/if}{ta('part.youAre', { name: mine.nickname })}</p>{/if}
        {#if qaOffline}
          {#if qaLine}<p class="qaline">{ta(qaLine.key, qaLine.params)}</p>{/if}
          <button class="btn primary big" type="button" onclick={() => (tab = 'qa')}><Icon name="question" />{qaAsk ? ta('part.ask') : ta('qa.followupTitle')}</button>
        {/if}
        {#if teamSet?.enabled && teamSet.assign !== 'auto' && !mine.team && !frame.teams_locked}
          <button class="btn primary big" type="button" onclick={() => (teamOpen = true)}>{ta('teams.pick')}</button>
        {/if}
      </div>
    {:else if settings?.pace === 'audience'}
      <section class="audience">
        <p class="muted">{ta('part.audienceIntro')}</p>
        {#if !ahead || (atEdge && audienceSlides.length === 0)}
          <div class="state" role="status" data-ahead="loading"><p class="waiting"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{reachable ? ta('part.loadingNext') : ta('part.nextOffline')}</p></div>
        {:else if !known.stop && (audienceSlides.length === 0 || doneCount === audienceSlides.length && audienceIndex >= audienceSlides.length)}
          <div class="state"><div class="tick" aria-hidden="true"><Icon name="check" size={46} /></div><h1>{ta('part.allDone')}</h1></div>
        {:else if atEdge}
          <div class="state" role="status" data-ahead="edge"><p class="waiting"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{reachable ? ta('part.loadingNext') : ta('part.nextOffline')}</p></div>
          <div class="row nav">
            <button class="btn big" type="button" onclick={() => (audienceIndex = audienceSlides.length - 1)}><Icon name="chevron-left" />{ta('part.previous')}</button>
          </div>
        {:else if curAudience}
          {#if !progSet}
            <div class="progress" aria-hidden="true"><span style:width="{(doneCount / audienceTotal) * 100}%"></span></div>
            <p class="qof">{ta('part.questionOf', { n: audienceIndex + 1, total: audienceTotal })}</p>
          {/if}
          {#key curAudience.id}
            <div class="qhead" in:fly={{ x: 30, duration: 300 }}>
              <h1 class="qtitle">{curAudience.title}</h1>
              {#if curTimer && curCountdown}<SlideTimer timer={curTimer} serverTime={curCountdown.server_time} skew={cdSkew(curCountdown)} />{/if}
            </div>
            {#if curAudience.body}<p class="qbody">{curAudience.body}</p>{/if}
            {#if curAudience.image && !pinBoard(curAudience)}{#if curAudience.image_fx}<FxPicture class="qimg" src={curAudience.image} fx={curAudience.image_fx} alt={curAudience.image_alt ?? ''} />{:else}<img class="qimg" use:art={curAudience.image} alt={curAudience.image_alt ?? ''} />{/if}{/if}
            {@render answering(curAudience)}
          {/key}
          <div class="row nav">
            <button class="btn big" type="button" disabled={audienceIndex === 0} onclick={() => (audienceIndex = Math.max(0, audienceIndex - 1))}><Icon name="chevron-left" />{ta('part.previous')}</button>
            <span class="spacer"></span>
            <button class="btn big primary" type="button" onclick={() => (audienceIndex = audienceIndex + 1)}>{audienceIndex + 1 >= audienceSlides.length && !known.stop ? ta('part.thanks') : ta('part.next')}<Icon name="chevron-right" /></button>
          </div>
        {/if}
        {#if message}<p class="msg" role="alert">{message}</p>{/if}
      </section>
    {:else if slide}
      {#key slide.id}
        <section class="slide" in:fly={{ y: 24, duration: 380 }} aria-labelledby="q-title">
          <div class="qhead">
            <h1 id="q-title" class="qtitle">{slide.title}</h1>
            {#if slide.type === 'quiz' && frame.quiz && !frame.quiz.revealed}
              <Countdown quiz={frame.quiz} serverTime={frame.server_time} limit={slide.time_limit ?? 20} />
            {/if}
            {#if frame.timer && slide.type !== 'quiz'}
              <SlideTimer timer={frame.timer} serverTime={frame.server_time} />
            {/if}
          </div>
          {#if slide.body && slide.type !== 'content'}<p class="qbody">{slide.body}</p>{/if}
          {#if slide.image && !pinBoard(slide)}{#if slide.image_fx}<FxPicture class="qimg" src={slide.image} fx={slide.image_fx} alt={slide.image_alt ?? ''} />{:else}<img class="qimg" use:art={slide.image} alt={slide.image_alt ?? ''} />{/if}{/if}
          {#if slide.video}<div class="qvideo"><VideoPlayer video={slide.video} mode="phone" info={app.info?.video} /></div>{/if}

          {#if isInteractive(slide.type)}
            {@render answering(slide)}
            {#if message}<p class="msg" role="alert">{message}</p>{/if}
            {#if frame.results && frame.results_visible && (answeredNow(slide) || frame.locked)}
              <div class="phone-results" aria-label={ta('part.results')}>
                <h2 class="h-small">{ta('part.results')}</h2>
                <ResultsView {slide} results={frame.results} size="sm" lang={alang()} revealed={!!frame.quiz?.revealed || slide.correct_value !== undefined} />
              </div>
            {/if}
          {:else if slide.type === 'content'}
            {#if slide.body}<p class="qbody pre">{slide.body}</p>{/if}
            {#if slide.data_chart}<div class="phone-chart"><DataChartView chart={slide.data_chart} size="sm" lang={alang()} /></div>{/if}
            <p class="waiting"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{ta('part.waitingNext')}</p>
          {:else if slide.type === 'leaderboard'}
            <ResultsView {slide} results={frame.results} size="sm" lang={alang()} myTeam={mine.team} />
            {#if mine.score}<p class="score center-text">{ta('part.yourScore', { score: mine.score })}</p>{/if}
          {:else if slide.type === 'qa'}
            <button class="btn primary xl" type="button" onclick={() => (tab = 'qa')}>{ta('part.ask')}</button>
          {/if}
        </section>
      {/key}
    {:else}
      <div class="state"><p class="waiting">{ta('part.waitingNext')}</p></div>
    {/if}
  </main>

  {#if meter && progSet?.position === 'bottom'}
    <div class="pmeter bottom"><ProgressMeter progress={meter} design={progSet.design} lang={alang()} announceKey={meterKey} /></div>
  {/if}

  {#if phase === 'ready' && frame && !frame.active}
    <div class="mydata"><button class="linkish" type="button" onclick={() => downloadMine()}><Icon name="download" size={16} />{ta('part.downloadMine')}</button> <MoreFormats small formats={extraFormats} onpick={(f) => downloadMine(f)} /></div>
    {#if exportError}<p class="mydata" role="alert">{exportError}</p>{/if}
  {/if}

  {#if settings?.reactions && frame?.active && phase === 'ready' && reactions.length}
    <footer class="reacts" inert={showNick} aria-label={ta('part.react')}>
      {#each reactions as [k, e] (k)}
        <button type="button" aria-label={reactionName(k, ta, (id) => emojiName(id, alang()))} onclick={(ev) => { react(k); (ev.currentTarget as HTMLElement).animate([{ transform: 'scale(1)' }, { transform: 'scale(1.35)' }, { transform: 'scale(1)' }], { duration: 300 }); }}>{e}</button>
      {/each}
    </footer>
  {/if}

  {#if askTeam && teamSet}
    <div class="nick-overlay" role="dialog" aria-modal="true" aria-labelledby="team-h" transition:fade>
      <div class="card nick">
        <h2 id="team-h">{ta('teams.pick')}</h2>
        <p class="muted">{ta('teams.pickHint')}</p>
        <div class="team-grid">
          {#each teamSet.teams ?? [] as tm (tm.id)}
            <button class="team-btn" type="button" disabled={teamBusy} onclick={() => pickTeam(tm.id)} style:--team={tm.color}>
              <i aria-hidden="true"></i>{tm.name}
            </button>
          {/each}
        </div>
        <div class="row"><span class="spacer"></span><button class="btn" type="button" onclick={laterTeam}>{ta('teams.later')}</button></div>
      </div>
    </div>
  {/if}

  {#if showNick}
    <div class="nick-overlay" role="dialog" aria-modal="true" aria-labelledby="nick-h" tabindex="-1" transition:fade onkeydown={(e) => e.key === 'Escape' && saveNick()}>
      <form class="card nick" onsubmit={saveNick}>
        <h2 id="nick-h">{settings?.nicknames ? ta('part.nickname') : ta('part.avatarTitle')}</h2>
        {#if settings?.nicknames}
        <p class="muted">{ta('part.nicknameHint')}</p>
        <label class="sr-only" for="nick">{ta('part.nickname')}</label>
        <!-- svelte-ignore a11y_autofocus -->
        <input id="nick" bind:value={nick} maxlength="32" autocomplete="nickname" autofocus />
        {/if}
        {#if settings?.avatars}<AvatarPicker bind:value={avatar} label={ta('part.avatarPick')} />{/if}
        <div class="row">
          <button class="btn" type="button" onclick={() => saveNick()}>{ta('common.cancel')}</button>
          <span class="spacer"></span>
          <button class="btn primary big" type="submit">{ta('part.nicknameSave')}</button>
        </div>
      </form>
    </div>
  {/if}
</div>

<style>
  /* Text size and large screens: the root font size carries the device's
     text size (--pz) and grows on wide viewports, so everything in rem
     scales with it; zoomed-in browsers have a narrower CSS viewport and get
     the phone layout back. Content width follows the viewport (clamped). */
  :global(html.pview) { font-size: calc(100% * var(--pz, 1)); }
  @media (min-width: 64em) { :global(html.pview) { font-size: calc(112.5% * var(--pz, 1)); } }
  @media (min-width: 100em) { :global(html.pview) { font-size: calc(125% * var(--pz, 1)); } }
  .part { min-height: 100dvh; display: flex; flex-direction: column; background: var(--bg-gradient, var(--bg)); --tap: 3.25rem; --pw: min(100%, 40rem); }
  @media (min-width: 48em) { .part { --pw: min(100%, max(40rem, 70vw), 90rem); } }
  .phead { flex-wrap: wrap; }
  .phead .pinfo { flex: 1 1 9rem; }
  .phead .conn { margin-inline-start: auto; }
  .tsize { flex: none; display: grid; place-items: center; width: 44px; height: 44px; border-radius: 50%; border: 1px solid var(--border); background: var(--surface); color: var(--text); cursor: pointer; }
  .tsize[aria-expanded='true'] { background: var(--primary-soft); border-color: var(--primary); }
  .tsize-panel { width: var(--pw); margin: 0 auto 0.4rem; padding: 0.4rem 1rem; }
  .tsize-panel[hidden] { display: none; }
  .pbody { flex: 1; }
  .phead { display: flex; align-items: center; justify-content: space-between; gap: 0.8rem; padding: max(0.7rem, env(safe-area-inset-top)) 1rem 0.6rem; }
  .pinfo { display: flex; align-items: center; gap: 0.6rem; min-width: 0; }
  .plogo { width: 32px; height: 32px; object-fit: contain; }
  /* The logo's plate (lib/logo.ts): its colour and opacity from the presentation. */
  .plate { display: inline-grid; place-items: center; flex: none; border-radius: 6px; }
  .plate.plated { padding: 3px; }
  .ptitle { display: grid; line-height: 1.2; min-width: 0; }
  .ptitle strong { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ptitle span { font-size: 0.8rem; letter-spacing: 0.06em; }
  .conn { display: flex; align-items: center; gap: 0.35rem; font-size: 0.8rem; font-weight: 700; padding: 0.3rem 0.6rem; border-radius: 999px; background: var(--surface-2); color: var(--muted); flex: none; }
  .conn.open { color: var(--success); }
  .conn.reconnecting, .conn.polling { color: var(--danger); }
  .soundbar { margin: 0.4rem 1rem 0; display: flex; justify-content: flex-end; }
  .banner { margin: 0 1rem; padding: 0.6rem 0.9rem; border-radius: var(--radius-sm); background: color-mix(in srgb, var(--danger) 14%, var(--surface)); color: var(--text); font-weight: 650; font-size: 0.9rem; }
  .tabs { display: grid; grid-template-columns: 1fr 1fr; gap: 0.3rem; margin: 0.4rem auto 0; width: calc(var(--pw) - 2rem); padding: 0.3rem; background: var(--surface-2); border-radius: 999px; }
  .tabs button { display: flex; align-items: center; justify-content: center; gap: 0.4rem; min-height: 44px; border-radius: 999px; border: 0; background: none; color: var(--muted); font: inherit; font-weight: 700; cursor: pointer; }
  .tabs button[aria-selected='true'] { background: var(--surface); color: var(--text); box-shadow: var(--shadow); }
  .badge { background: var(--primary); color: var(--on-primary); border-radius: 999px; padding: 0 0.45rem; font-size: 0.75rem; }
  .pbody { width: var(--pw); margin: 0 auto; padding: 1rem 1rem 2rem; container: pbody / inline-size; }
  /* Wide: question and results side by side when results are on phones. */
  @container pbody (min-width: 50rem) {
    /* Rows: one per item on the left, the last (flexible) one takes the rest of the results' height. */
    .slide:has(> .phone-results) { grid-template-columns: minmax(0, 1.2fr) minmax(0, 1fr); grid-template-rows: repeat(12, auto) 1fr; align-items: start; gap: 0 2rem; }
    .slide:has(> .phone-results) > :not(.phone-results) { grid-column: 1; margin-block-end: 1rem; }
    .slide > .phone-results { grid-column: 2; grid-row: 1 / -1; position: sticky; top: 1rem; }
    .phone-chart { height: min(62dvh, 36rem); }
  }
  .slide, .audience, .qa-section { display: grid; gap: 1rem; }
  .qaline { display: flex; align-items: center; gap: 0.4rem; margin: 0; font-weight: 650; color: var(--muted); }
  .qhead { display: flex; justify-content: space-between; gap: 0.8rem; align-items: flex-start; }
  .qtitle { font-size: clamp(1.45rem, 6vw, 2rem); margin: 0; overflow-wrap: anywhere; }
  @container pbody (min-width: 50rem) { .qtitle { font-size: clamp(2rem, 3.2cqi, 2.6rem); } .qimg, :global(.fxpic.qimg) { max-height: 46vh; } }
  .qbody { margin: 0; color: var(--muted); font-size: 1.05rem; }
  .phone-chart { height: min(62dvh, 420px); display: flex; margin: 0.4rem 0 0.6rem; }
  .pre { white-space: pre-line; }
  .qimg, :global(.fxpic.qimg) { border-radius: var(--radius); max-height: 34vh; object-fit: cover; width: 100%; }
  .qvideo { margin: 0.2rem 0 0.6rem; }
  .state { min-height: 55dvh; display: grid; place-content: center; justify-items: center; text-align: center; gap: 0.8rem; }
  .state h1 { font-size: clamp(1.4rem, 6vw, 2rem); }
  .big-spin { width: 3rem; height: 3rem; border-width: 4px; }
  .confirm { display: grid; justify-items: center; text-align: center; gap: 0.5rem; padding: 1.6rem 1rem; background: var(--surface); border-radius: var(--radius-lg); box-shadow: var(--shadow); border: 1px solid var(--border); }
  .confirm h2 { margin: 0.3rem 0 0; font-size: 1.5rem; }
  .confirm p { margin: 0; }
  .tick { width: 84px; height: 84px; border-radius: 50%; display: grid; place-items: center; background: var(--success); color: var(--surface); animation: pop 0.55s var(--ease) both; box-shadow: 0 10px 30px color-mix(in srgb, var(--success) 40%, transparent); }
  .tick.waiting,
  .tick.sent { background: var(--surface-3); color: var(--text); box-shadow: none; animation: none; }
  .qcount { display: inline-flex; align-items: center; gap: 0.15rem; margin-inline-start: 0.2rem; padding-inline-start: 0.4rem; border-inline-start: 1px solid currentColor; color: var(--text); }
  .tick.lock { background: var(--surface-3); color: var(--text); box-shadow: none; }
  .verdict { font-size: 1.4rem; font-weight: 800; }
  .verdict.right { color: var(--success); }
  .verdict.wrong { color: var(--danger); }
  .verdict.partial { color: var(--text); }
  .grade-comment { max-width: 32rem; margin: 0.3rem auto; padding: 0.6rem 0.8rem; border-radius: var(--radius); background: var(--surface-2, var(--surface)); border: 1px solid var(--border); text-align: start; overflow-wrap: anywhere; }
  .score { font-weight: 800; font-size: 1.2rem; }
  .center-text { text-align: center; }
  .center-row { justify-content: center; }
  .mydata { text-align: center; margin: 0.5rem 0 1rem; }
  .linkish { display: inline-flex; align-items: center; gap: 0.35rem; min-height: 44px; padding: 0 0.6rem; background: none; border: 0; color: inherit; font: inherit; font-size: 0.9rem; text-decoration: underline; cursor: pointer; }
  .waiting { display: flex; align-items: center; gap: 0.6rem; justify-content: center; color: var(--muted); font-weight: 650; margin-top: 0.6rem; }
  .dots { display: inline-flex; gap: 4px; }
  .dots i { width: 7px; height: 7px; border-radius: 50%; background: currentColor; animation: pulse 1.2s infinite; }
  .dots i:nth-child(2) { animation-delay: 0.2s; }
  .dots i:nth-child(3) { animation-delay: 0.4s; }
  .pulse-ring { width: 64px; height: 64px; border-radius: 50%; background: var(--primary); opacity: 0.85; animation: ring 1.8s var(--ease) infinite; }
  @keyframes ring { 0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--primary) 50%, transparent); } 100% { box-shadow: 0 0 0 28px transparent; } }
  .msg { padding: 0.7rem 0.9rem; border-radius: var(--radius-sm); background: var(--surface-2); font-weight: 650; text-align: center; margin: 0; }
  .phone-results { background: var(--surface); border-radius: var(--radius); padding: 1rem; border: 1px solid var(--border); }
  .h-small { font-size: 0.85rem; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .ask { display: grid; gap: 0.5rem; }
  .pmeter { padding: 0.35rem 1rem 0.5rem; }
  .pmeter.bottom { padding-bottom: max(0.6rem, env(safe-area-inset-bottom)); }
  .progress { height: 6px; border-radius: 999px; background: var(--surface-3); overflow: hidden; }
  .progress span { display: block; height: 100%; background: var(--primary); transition: width 0.5s var(--ease); }
  .qof { margin: 0; font-weight: 700; color: var(--muted); font-size: 0.9rem; }
  .nav { margin-top: 0.5rem; }
  .reacts { position: sticky; bottom: 0; display: flex; flex-wrap: wrap; justify-content: center; gap: 0.4rem; padding: 0.5rem 1rem max(0.6rem, env(safe-area-inset-bottom)); background: color-mix(in srgb, var(--surface) 85%, transparent); backdrop-filter: blur(10px); border-top: 1px solid var(--border); }
  .reacts button { width: 52px; height: 52px; font-size: 1.6rem; border-radius: 50%; border: 0; background: var(--surface-2); cursor: pointer; }
  .reacts button:active { transform: scale(0.9); }
  .nick-overlay { position: fixed; inset: 0; z-index: 60; display: grid; place-items: center; padding: 1rem; background: rgb(10 10 30 / 0.5); backdrop-filter: blur(4px); }
  .nick { width: min(420px, 100%); display: grid; gap: 0.6rem; }
  .nick h2 { margin: 0; }
  .nick input { font-size: 1.2rem; min-height: 56px; }
  .youare { display: flex; align-items: center; justify-content: center; gap: 0.4rem; }
  .team-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr)); gap: 0.5rem; }
  .team-btn { display: flex; align-items: center; gap: 0.5rem; min-height: 56px; padding: 0.5rem 0.8rem; border-radius: var(--radius); border: 2px solid var(--team); background: var(--surface); color: var(--text); font: inherit; font-weight: 750; cursor: pointer; text-align: start; overflow-wrap: anywhere; }
  .team-btn:hover, .team-btn:focus-visible { background: color-mix(in srgb, var(--team) 14%, var(--surface)); }
  .team-btn i { width: 1rem; height: 1rem; border-radius: 50%; background: var(--team); flex: none; }
  .teambadge { display: inline-flex; align-items: center; gap: 0.3rem; font-size: 0.78rem; font-weight: 750; color: var(--text); background: none; border: 0; padding: 0; min-height: 44px; cursor: pointer; justify-self: start; }
  .teambadge:disabled { cursor: default; }
  .teambadge i { width: 0.7rem; height: 0.7rem; border-radius: 50%; flex: none; }
  .signin { max-width: 34rem; margin-inline: auto; text-align: start; }
  .signin .shared { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.4rem 1rem; margin: 0.6rem 0 1rem; }
  .signin h2 { font-size: 1rem; margin: 0.4rem 0; }
</style>
