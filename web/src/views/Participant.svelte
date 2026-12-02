<script lang="ts">
  import { onDestroy, untrack } from 'svelte';
  import { fade, fly } from 'svelte/transition';
  import { api, ApiError, withRetry } from '../lib/api';
  import { backoffDelay } from '../lib/backoff';
  import { normalizeCode, formatCode } from '../lib/code';
  import { brandingVars, styleString } from '../lib/color';
  import { LiveStream, type ConnState } from '../lib/sse';
  import { store } from '../lib/storage';
  import { isInteractive } from '../lib/slides';
  import type { Answer, JoinResponse, MyAnswers, ParticipantFrame, QuestionView, Receipt, Slide } from '../lib/types';
  import { overrideLang, t, lang } from '../state/i18n.svelte';
  import { app } from '../state/app.svelte';
  import { decorationOf, loadThemes } from '../state/themes.svelte';
  import AnswerForm from '../components/AnswerForm.svelte';
  import ResultsView from '../components/ResultsView.svelte';
  import DataChartView from '../components/DataChartView.svelte';
  import QAList from '../components/QAList.svelte';
  import Countdown from '../components/Countdown.svelte';
  import Icon from '../components/Icon.svelte';

  let props: { code: string } = $props();
  // The view is keyed by code in App.svelte, so reading it once is correct.
  const code = untrack(() => normalizeCode(props.code));

  type Phase = 'joining' | 'ready' | 'notfound' | 'invalid' | 'error';
  let phase = $state<Phase>(code ? 'joining' : 'invalid');
  let token = '';
  let frame = $state<ParticipantFrame | null>(null);
  let mine = $state<MyAnswers>({ nickname: '', answers: {}, entries: {}, votes: [], score: 0 });
  let conn = $state<ConnState>('connecting');
  let tab = $state<'vote' | 'qa'>('vote');
  let busy = $state(false);
  let retrying = $state(false);
  let message = $state('');
  let confirmed = $state<Record<string, number>>(store.answered(code)); // slideID -> round
  let pending = $state<Record<string, boolean>>({});
  let editing = $state<string | null>(null);
  let online = $state(typeof navigator === 'undefined' ? true : navigator.onLine);
  let showNick = $state(false);
  let nick = $state('');
  let audienceIndex = $state(0);
  let qaText = $state('');
  let qaAnon = $state(true);
  let qaBusy = $state(false);
  let stream: LiveStream<ParticipantFrame> | null = null;
  let joinAttempt = 0;

  loadThemes();
  const headers = () => ({ 'X-Participant': token });
  const myVotes = $derived(new Set(mine.votes));

  async function join() {
    phase = 'joining';
    try {
      const r = await api.post<JoinResponse>('/api/v1/join', { code, token: store.token(code) ?? '' });
      token = r.token;
      store.setToken(code, r.token);
      mine = r.mine;
      overrideLang(r.settings.language);
      phase = 'ready';
      joinAttempt = 0;
      if (r.settings.nicknames && !store.get('nick-asked:' + code) && !hasRealNick(r.mine.nickname)) showNick = true;
      startStream();
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) {
        phase = 'notfound';
        return;
      }
      if (e instanceof ApiError && e.code === 'full') {
        phase = 'error';
        message = t('part.full');
        return;
      }
      // Network trouble or rate limiting: keep trying with jittered backoff.
      phase = 'joining';
      retrying = true;
      setTimeout(join, (e as ApiError & { retryAfter?: number }).retryAfter ?? backoffDelay(joinAttempt++));
    }
  }

  function hasRealNick(n: string) {
    return !!n && !/^[A-Z][a-z]+ [A-Z][a-z]+$/.test(n);
  }

  async function rejoin() {
    stream?.stop();
    store.clearToken(code);
    message = t('part.rejoin');
    await join();
    message = '';
  }

  function startStream() {
    stream?.stop();
    stream = new LiveStream<ParticipantFrame>({
      url: `/api/v1/live/${code}/stream?t=${encodeURIComponent(token)}`,
      onFrame: (f) => {
        if (f.type !== 'state') return;
        const prevSlide = frame?.slide?.id;
        frame = f;
        retrying = false;
        if (f.slide && f.slide.id !== prevSlide) {
          editing = null;
          message = '';
          if (f.slide.type === 'qa') tab = 'qa';
          else if (isInteractive(f.slide.type)) tab = 'vote';
          app.announce = t('a11y.newSlide', { title: f.slide.title });
        }
        if (f.slide?.type === 'quiz' && f.quiz?.revealed && confirmed[f.slide.id] === f.slide.round) refreshMine(2000);
      },
      onState: (s) => (conn = s),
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

  const errorMessages: Record<string, string> = {
    locked: 'part.locked',
    closed: 'part.waitingStart',
    time_up: 'part.timeUp',
    already_answered: 'part.alreadyAnswered',
    limit: 'part.limit',
    rejected: 'part.rejected',
    rate_limited: 'part.slow',
    not_current: 'part.waitingNext',
  };

  async function respond(slide: Slide, answer: Answer) {
    busy = true;
    message = '';
    try {
      const rc = await withRetry(
        () => api.post<Receipt>(`/api/v1/live/${code}/respond`, { slide_id: slide.id, answer }, headers()),
        { attempts: 6, onRetry: () => (retrying = true) },
      );
      retrying = false;
      confirmed = { ...confirmed, [slide.id]: rc.round };
      store.markAnswered(code, slide.id, rc.round);
      if (slide.type === 'word_cloud' || slide.type === 'open_text') {
        mine.entries = { ...mine.entries, [slide.id]: (slide.max_entries ?? 1) - rc.remaining };
        pending = { ...pending, [slide.id]: !!rc.pending };
      } else {
        mine.answers = { ...mine.answers, [slide.id]: answer };
      }
      editing = null;
      app.announce = t('part.registered');
      if (navigator.vibrate) navigator.vibrate(30);
    } catch (e) {
      retrying = false;
      if (e instanceof ApiError && e.status === 401) {
        await rejoin();
        return;
      }
      const key = e instanceof ApiError ? errorMessages[e.code] : undefined;
      message = key ? t(key) : t('part.error');
      if (e instanceof ApiError && e.code === 'already_answered') confirmed = { ...confirmed, [slide.id]: slide.round ?? 0 };
    } finally {
      busy = false;
    }
  }

  async function ask(e: SubmitEvent) {
    e.preventDefault();
    if (!qaText.trim()) return;
    qaBusy = true;
    try {
      const q = await withRetry(() => api.post<QuestionView>(`/api/v1/live/${code}/questions`, { text: qaText, anonymous: qaAnon }, headers()), { attempts: 4 });
      qaText = '';
      message = q.status === 'pending' ? t('part.askPending') : t('part.askSent');
      app.announce = message;
    } catch (err) {
      const key = err instanceof ApiError ? errorMessages[err.code] : undefined;
      message = key ? t(key) : t('part.error');
    } finally {
      qaBusy = false;
    }
  }

  async function vote(id: string, on: boolean) {
    const before = mine.votes;
    mine.votes = on ? [...before, id] : before.filter((v) => v !== id);
    try {
      await withRetry(() => api.post(`/api/v1/live/${code}/questions/${id}/vote`, { on }, headers()), { attempts: 4 });
    } catch {
      mine.votes = before;
    }
  }

  async function react(kind: string) {
    try {
      await api.post(`/api/v1/live/${code}/react`, { kind }, headers());
    } catch {
      /* reactions are best-effort */
    }
  }

  async function saveNick(e?: SubmitEvent) {
    e?.preventDefault();
    store.set('nick-asked:' + code, '1');
    showNick = false;
    if (!nick.trim()) return;
    try {
      const r = await api.post<{ nickname: string }>(`/api/v1/live/${code}/nickname`, { nickname: nick }, headers());
      mine.nickname = r.nickname;
    } catch (err) {
      if (err instanceof ApiError && err.code === 'rejected') {
        showNick = true;
        message = t('part.rejected');
      }
    }
  }

  const onOnline = () => (online = true);
  const onOffline = () => (online = false);
  window.addEventListener('online', onOnline);
  window.addEventListener('offline', onOffline);

  if (code) join();

  onDestroy(() => {
    stream?.stop();
    clearTimeout(mineTimer);
    window.removeEventListener('online', onOnline);
    window.removeEventListener('offline', onOffline);
    overrideLang(null);
  });

  const settings = $derived(frame?.settings);
  const slide = $derived(frame?.slide);
  const vars = $derived(settings ? styleString(brandingVars(settings.primary_color, settings.accent_color)) : '');
  const answeredNow = (s: Slide | undefined) => !!s && confirmed[s.id] === (s.round ?? 0);
  const audienceSlides = $derived(frame?.slides ?? []);
  const curAudience = $derived(audienceSlides[Math.min(audienceIndex, Math.max(0, audienceSlides.length - 1))]);
  const doneCount = $derived(audienceSlides.filter((s) => answeredNow(s)).length);
  const reactions = [
    ['like', '👍'],
    ['love', '❤️'],
    ['laugh', '😂'],
    ['wow', '😮'],
    ['clap', '👏'],
  ];
  const remainingFor = (s: Slide) => Math.max(0, (s.max_entries ?? 1) - (mine.entries[s.id] ?? 0));
  const quizResult = $derived.by(() => {
    if (!slide || slide.type !== 'quiz' || !frame?.quiz?.revealed || !slide.correct) return null;
    const my = mine.answers[slide.id]?.choices?.[0];
    if (!my) return 'none';
    return slide.correct.includes(my) ? 'right' : 'wrong';
  });
</script>

{#snippet answering(s: Slide)}
  {@const done = answeredNow(s)}
  {@const multiEntry = s.type === 'word_cloud' || s.type === 'open_text'}
  {#if done && editing !== s.id && !(multiEntry && remainingFor(s) > 0 && editing === s.id)}
    <div class="confirm" in:fly={{ y: 20, duration: 350 }}>
      <div class="tick" aria-hidden="true"><Icon name="check" size={46} /></div>
      <h2>{t('part.registered')}</h2>
      {#if pending[s.id]}<p class="muted">{t('part.pending')}</p>{/if}
      {#if s.type === 'quiz'}
        {#if quizResult === 'right'}<p class="verdict right">{t('part.correct')} 🎉</p>{:else if quizResult === 'wrong'}<p class="verdict wrong">{t('part.wrong')}</p>{/if}
        {#if quizResult && mine.score}<p class="score">{t('part.yourScore', { score: mine.score })}</p>{/if}
      {:else if frame?.settings.pace !== 'audience'}
        <p class="muted">{frame?.locked ? t('part.locked') : multiEntry ? '' : t('part.registeredSub')}</p>
      {/if}
      <div class="row center-row">
        {#if multiEntry && remainingFor(s) > 0 && !frame?.locked}
          <button class="btn big" type="button" onclick={() => (editing = s.id)}><Icon name="plus" />{t('part.addAnother')}</button>
        {:else if !multiEntry && s.type !== 'quiz' && !frame?.locked}
          <button class="btn" type="button" onclick={() => (editing = s.id)}>{t('part.change')}</button>
        {/if}
      </div>
      {#if frame?.settings.pace !== 'audience'}
        <p class="waiting"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{t('part.waitingNext')}</p>
      {/if}
    </div>
  {:else if frame?.locked && frame.settings.pace !== 'audience'}
    <div class="confirm"><div class="tick lock" aria-hidden="true"><Icon name="lock" size={40} /></div><h2>{t('part.locked')}</h2><p class="waiting">{t('part.waitingNext')}</p></div>
  {:else if s.type === 'quiz' && frame?.quiz?.revealed}
    <div class="confirm"><div class="tick lock" aria-hidden="true"><Icon name="timer" size={40} /></div><h2>{t('part.timeUp')}</h2><p class="waiting">{t('part.waitingNext')}</p></div>
  {:else}
    {#key s.id + ':' + (s.round ?? 0)}
      <AnswerForm slide={s} previous={mine.answers[s.id]} remaining={multiEntry ? remainingFor(s) : undefined} {busy} onsubmit={(a) => respond(s, a)} />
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
  <header class="phead">
    <div class="pinfo">
      {#if settings?.logo}<img class="plogo" src={settings.logo} alt="" />{:else}<img class="plogo" src="/logo-mark.svg" alt="" />{/if}
      <div class="ptitle">
        <strong>{frame?.title ?? ''}</strong>
        <span class="muted">{formatCode(code)}</span>
      </div>
    </div>
    <div class="conn {conn}" role="status" aria-label={conn === 'open' ? t('conn.live') : conn === 'polling' ? t('conn.polling') : t('conn.reconnecting')}>
      <Icon name={online ? 'wifi' : 'wifi-off'} size={18} />
      <span>{conn === 'open' ? t('conn.live') : conn === 'polling' ? t('conn.polling') : conn === 'connecting' ? t('conn.connecting') : t('conn.reconnecting')}</span>
    </div>
  </header>

  {#if !online || retrying}
    <div class="banner" role="status" transition:fade>{online ? t('part.retrying') : t('part.offline')}</div>
  {/if}

  {#if settings?.qa_enabled && phase === 'ready' && frame?.active}
    <div class="tabs" role="tablist" aria-label={frame.title}>
      <button role="tab" type="button" aria-selected={tab === 'vote'} onclick={() => (tab = 'vote')}><Icon name="bars" size={18} />{t('part.vote')}</button>
      <button role="tab" type="button" aria-selected={tab === 'qa'} onclick={() => (tab = 'qa')}>
        <Icon name="question" size={18} />{t('part.qa')}
        {#if frame.questions?.length}<span class="badge">{frame.questions.length}</span>{/if}
      </button>
    </div>
  {/if}

  <main id="main" tabindex="-1" class="pbody">
    {#if phase === 'invalid'}
      <div class="state"><h1>{t('home.invalid')}</h1><a class="btn primary big" href="/">{t('common.goHome')}</a></div>
    {:else if phase === 'notfound'}
      <div class="state"><div class="tick lock" aria-hidden="true"><Icon name="search" size={40} /></div><h1>{t('home.notFound')}</h1><a class="btn primary big" href="/">{t('common.back')}</a></div>
    {:else if phase === 'error'}
      <div class="state"><h1>{message}</h1><button class="btn primary big" onclick={join}>{t('common.retry')}</button></div>
    {:else if phase === 'joining' || !frame}
      <div class="state" aria-busy="true"><span class="spinner big-spin"></span><p>{t('part.joining')}</p></div>
    {:else if tab === 'qa' && settings?.qa_enabled}
      <section class="qa-section" aria-labelledby="qa-h">
        <h1 id="qa-h" class="qtitle">{slide?.type === 'qa' ? slide.title : t('part.ask')}</h1>
        <form class="ask" onsubmit={ask}>
          <label class="sr-only" for="qa-text">{t('part.askPlaceholder')}</label>
          <textarea id="qa-text" bind:value={qaText} rows="3" maxlength="600" placeholder={t('part.askPlaceholder')}></textarea>
          <div class="row">
            <label class="check"><input type="checkbox" bind:checked={qaAnon} />{t('part.askAnon')}</label>
            <span class="spacer"></span>
            <button class="btn primary big" type="submit" disabled={!qaText.trim() || qaBusy}><Icon name="send" />{t('part.submit')}</button>
          </div>
        </form>
        {#if message}<p class="msg" role="status">{message}</p>{/if}
        <QAList questions={frame.questions ?? []} {myVotes} onvote={vote} />
      </section>
    {:else if !frame.active}
      <div class="state">
        <div class="pulse-ring" aria-hidden="true"></div>
        <h1>{frame.title}</h1>
        <p class="waiting">{t('part.waitingStart')}</p>
        {#if mine.nickname && settings?.nicknames}<p class="muted">{t('part.youAre', { name: mine.nickname })}</p>{/if}
      </div>
    {:else if settings?.pace === 'audience'}
      <section class="audience">
        <p class="muted">{t('part.audienceIntro')}</p>
        {#if audienceSlides.length === 0 || doneCount === audienceSlides.length && audienceIndex >= audienceSlides.length}
          <div class="state"><div class="tick" aria-hidden="true"><Icon name="check" size={46} /></div><h1>{t('part.allDone')}</h1></div>
        {:else if curAudience}
          <div class="progress" aria-hidden="true"><span style:width="{(doneCount / audienceSlides.length) * 100}%"></span></div>
          <p class="qof">{t('part.questionOf', { n: audienceIndex + 1, total: audienceSlides.length })}</p>
          {#key curAudience.id}
            <h1 class="qtitle" in:fly={{ x: 30, duration: 300 }}>{curAudience.title}</h1>
            {#if curAudience.body}<p class="qbody">{curAudience.body}</p>{/if}
            {#if curAudience.image}<img class="qimg" src={curAudience.image} alt="" />{/if}
            {@render answering(curAudience)}
          {/key}
          <div class="row nav">
            <button class="btn big" type="button" disabled={audienceIndex === 0} onclick={() => (audienceIndex = Math.max(0, audienceIndex - 1))}><Icon name="chevron-left" />{t('part.previous')}</button>
            <span class="spacer"></span>
            <button class="btn big primary" type="button" onclick={() => (audienceIndex = audienceIndex + 1)}>{audienceIndex + 1 >= audienceSlides.length ? t('part.thanks') : t('part.next')}<Icon name="chevron-right" /></button>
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
          </div>
          {#if slide.body && slide.type !== 'content'}<p class="qbody">{slide.body}</p>{/if}
          {#if slide.image}<img class="qimg" src={slide.image} alt="" />{/if}

          {#if isInteractive(slide.type)}
            {@render answering(slide)}
            {#if message}<p class="msg" role="alert">{message}</p>{/if}
            {#if frame.results && frame.results_visible && (answeredNow(slide) || frame.locked)}
              <div class="phone-results" aria-label={t('part.results')}>
                <h2 class="h-small">{t('part.results')}</h2>
                <ResultsView {slide} results={frame.results} size="sm" lang={lang()} revealed={!!frame.quiz?.revealed} />
              </div>
            {/if}
          {:else if slide.type === 'content'}
            {#if slide.body}<p class="qbody pre">{slide.body}</p>{/if}
            {#if slide.data_chart}<div class="phone-chart"><DataChartView chart={slide.data_chart} size="sm" lang={lang()} /></div>{/if}
            <p class="waiting"><span class="dots" aria-hidden="true"><i></i><i></i><i></i></span>{t('part.waitingNext')}</p>
          {:else if slide.type === 'leaderboard'}
            <ResultsView {slide} results={frame.results} size="sm" lang={lang()} />
            {#if mine.score}<p class="score center-text">{t('part.yourScore', { score: mine.score })}</p>{/if}
          {:else if slide.type === 'qa'}
            <button class="btn primary xl" type="button" onclick={() => (tab = 'qa')}>{t('part.ask')}</button>
          {/if}
        </section>
      {/key}
    {:else}
      <div class="state"><p class="waiting">{t('part.waitingNext')}</p></div>
    {/if}
  </main>

  {#if settings?.reactions && frame?.active && phase === 'ready'}
    <footer class="reacts" aria-label={t('part.react')}>
      {#each reactions as [k, e] (k)}
        <button type="button" aria-label={t('reaction.' + k)} onclick={(ev) => { react(k); (ev.currentTarget as HTMLElement).animate([{ transform: 'scale(1)' }, { transform: 'scale(1.35)' }, { transform: 'scale(1)' }], { duration: 300 }); }}>{e}</button>
      {/each}
    </footer>
  {/if}

  {#if showNick}
    <div class="nick-overlay" role="dialog" aria-modal="true" aria-labelledby="nick-h" transition:fade>
      <form class="card nick" onsubmit={saveNick}>
        <h2 id="nick-h">{t('part.nickname')}</h2>
        <p class="muted">{t('part.nicknameHint')}</p>
        <label class="sr-only" for="nick">{t('part.nickname')}</label>
        <!-- svelte-ignore a11y_autofocus -->
        <input id="nick" bind:value={nick} maxlength="32" autocomplete="nickname" autofocus />
        <div class="row">
          <button class="btn" type="button" onclick={() => saveNick()}>{t('common.cancel')}</button>
          <span class="spacer"></span>
          <button class="btn primary big" type="submit">{t('part.nicknameSave')}</button>
        </div>
      </form>
    </div>
  {/if}
</div>

<style>
  .part { min-height: 100dvh; display: flex; flex-direction: column; background: var(--bg-gradient, var(--bg)); }
  .pbody { flex: 1; }
  .phead { display: flex; align-items: center; justify-content: space-between; gap: 0.8rem; padding: max(0.7rem, env(safe-area-inset-top)) 1rem 0.6rem; }
  .pinfo { display: flex; align-items: center; gap: 0.6rem; min-width: 0; }
  .plogo { width: 32px; height: 32px; object-fit: contain; }
  .ptitle { display: grid; line-height: 1.2; min-width: 0; }
  .ptitle strong { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ptitle span { font-size: 0.8rem; letter-spacing: 0.06em; }
  .conn { display: flex; align-items: center; gap: 0.35rem; font-size: 0.8rem; font-weight: 700; padding: 0.3rem 0.6rem; border-radius: 999px; background: var(--surface-2); color: var(--muted); flex: none; }
  .conn.open { color: var(--success); }
  .conn.reconnecting, .conn.polling { color: var(--danger); }
  .banner { margin: 0 1rem; padding: 0.6rem 0.9rem; border-radius: var(--radius-sm); background: color-mix(in srgb, var(--danger) 14%, var(--surface)); color: var(--text); font-weight: 650; font-size: 0.9rem; }
  .tabs { display: grid; grid-template-columns: 1fr 1fr; gap: 0.3rem; margin: 0.4rem 1rem 0; padding: 0.3rem; background: var(--surface-2); border-radius: 999px; }
  .tabs button { display: flex; align-items: center; justify-content: center; gap: 0.4rem; min-height: 44px; border-radius: 999px; border: 0; background: none; color: var(--muted); font: inherit; font-weight: 700; cursor: pointer; }
  .tabs button[aria-selected='true'] { background: var(--surface); color: var(--text); box-shadow: var(--shadow); }
  .badge { background: var(--primary); color: var(--on-primary); border-radius: 999px; padding: 0 0.45rem; font-size: 0.75rem; }
  .pbody { width: min(620px, 100%); margin: 0 auto; padding: 1rem 1rem 2rem; }
  .slide, .audience, .qa-section { display: grid; gap: 1rem; }
  .qhead { display: flex; justify-content: space-between; gap: 0.8rem; align-items: flex-start; }
  .qtitle { font-size: clamp(1.45rem, 6vw, 2rem); margin: 0; overflow-wrap: anywhere; }
  .qbody { margin: 0; color: var(--muted); font-size: 1.05rem; }
  .phone-chart { height: min(62dvh, 420px); display: flex; margin: 0.4rem 0 0.6rem; }
  .pre { white-space: pre-line; }
  .qimg { border-radius: var(--radius); max-height: 34vh; object-fit: cover; width: 100%; }
  .state { min-height: 55dvh; display: grid; place-content: center; justify-items: center; text-align: center; gap: 0.8rem; }
  .state h1 { font-size: clamp(1.4rem, 6vw, 2rem); }
  .big-spin { width: 3rem; height: 3rem; border-width: 4px; }
  .confirm { display: grid; justify-items: center; text-align: center; gap: 0.5rem; padding: 1.6rem 1rem; background: var(--surface); border-radius: var(--radius-lg); box-shadow: var(--shadow); border: 1px solid var(--border); }
  .confirm h2 { margin: 0.3rem 0 0; font-size: 1.5rem; }
  .confirm p { margin: 0; }
  .tick { width: 84px; height: 84px; border-radius: 50%; display: grid; place-items: center; background: var(--success); color: var(--surface); animation: pop 0.55s var(--ease) both; box-shadow: 0 10px 30px color-mix(in srgb, var(--success) 40%, transparent); }
  .tick.lock { background: var(--surface-3); color: var(--text); box-shadow: none; }
  .verdict { font-size: 1.4rem; font-weight: 800; }
  .verdict.right { color: var(--success); }
  .verdict.wrong { color: var(--danger); }
  .score { font-weight: 800; font-size: 1.2rem; }
  .center-text { text-align: center; }
  .center-row { justify-content: center; }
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
  .progress { height: 6px; border-radius: 999px; background: var(--surface-3); overflow: hidden; }
  .progress span { display: block; height: 100%; background: var(--primary); transition: width 0.5s var(--ease); }
  .qof { margin: 0; font-weight: 700; color: var(--muted); font-size: 0.9rem; }
  .nav { margin-top: 0.5rem; }
  .reacts { position: sticky; bottom: 0; display: flex; justify-content: center; gap: 0.4rem; padding: 0.5rem 1rem max(0.6rem, env(safe-area-inset-bottom)); background: color-mix(in srgb, var(--surface) 85%, transparent); backdrop-filter: blur(10px); border-top: 1px solid var(--border); }
  .reacts button { width: 52px; height: 52px; font-size: 1.6rem; border-radius: 50%; border: 0; background: var(--surface-2); cursor: pointer; }
  .reacts button:active { transform: scale(0.9); }
  .nick-overlay { position: fixed; inset: 0; z-index: 60; display: grid; place-items: center; padding: 1rem; background: rgb(10 10 30 / 0.5); backdrop-filter: blur(4px); }
  .nick { width: min(420px, 100%); display: grid; gap: 0.6rem; }
  .nick h2 { margin: 0; }
  .nick input { font-size: 1.2rem; min-height: 56px; }
</style>
