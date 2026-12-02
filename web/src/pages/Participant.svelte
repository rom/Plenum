<script lang="ts">
  // The audience view on a phone. Principles: one thing per screen, large
  // tap targets, explicit confirmation ("Your vote is registered"), never a
  // blank screen, automatic reconnect, answers survive flaky networks.
  import { onMount, onDestroy } from 'svelte';
  import { fade, fly, scale } from 'svelte/transition';
  import { api, withRetry, ApiError } from '../lib/api';
  import { openStream, type ConnState } from '../lib/stream';
  import { themeVars, type Theme } from '../lib/theme';
  import { t, tn, setLang, i18n, type Lang } from '../lib/i18n.svelte';
  import Logo from '../components/Logo.svelte';
  import Icon from '../components/Icon.svelte';
  import LangPicker from '../components/LangPicker.svelte';
  import Countdown from '../components/Countdown.svelte';
  import BarChart from '../components/charts/BarChart.svelte';
  import VoteChoice from '../components/vote/VoteChoice.svelte';
  import VoteWords from '../components/vote/VoteWords.svelte';
  import VoteText from '../components/vote/VoteText.svelte';
  import VoteScales from '../components/vote/VoteScales.svelte';
  import VoteRanking from '../components/vote/VoteRanking.svelte';
  import VoteForm from '../components/vote/VoteForm.svelte';
  import VoteQA from '../components/vote/VoteQA.svelte';

  let { code }: { code: string } = $props();
  const base = $derived('/api/v1/join/' + code);
  const tokenKey = $derived('plenum.p.' + code);
  const queueKey = $derived('plenum.q.' + code);

  let token = $state('');
  let snap: any = $state(null);
  let answers: Record<string, any[]> = $state({});
  let upvoted: Record<string, boolean> = $state({});
  let conn: ConnState = $state('connecting');
  let phase: 'joining' | 'nickname' | 'ready' | 'notfound' | 'error' = $state('joining');
  let busy = $state(false);
  let flash = $state('');
  let flashKind = $state<'ok' | 'warn'>('ok');
  let queued = $state(0);
  let nickname = $state('');
  let offset = $state(0); // server clock − local clock
  let close: (() => void) | null = null;

  // Self-paced mode
  let deck: any[] = $state([]);
  let deckQuestions: Record<string, any[]> = $state({});
  let idx = $state(0);

  const theme: Theme | null = $derived(snap?.theme || null);
  const selfPaced = $derived(!!snap?.settings?.self_paced);
  const slide = $derived(selfPaced ? deck[idx] : snap?.slide);
  const cfg = $derived(slide?.config || {});
  const mine = $derived(slide ? answers[slide.id] || [] : []);
  const used = $derived(mine.reduce((a: number, p: any) => a + Math.max(1, p.words?.length || 0), 0));
  const answeredDone = $derived.by(() => {
    if (!slide) return false;
    if (slide.type === 'word_cloud' || slide.type === 'open_ended') return used >= (cfg.max_entries || 1);
    if (slide.type === 'qa' || slide.type === 'content' || slide.type === 'leaderboard') return false;
    return mine.length > 0;
  });
  const quizResult = $derived.by(() => {
    if (slide?.type !== 'quiz' || !mine.length || !snap?.results?.options?.some((o: any) => o.correct)) return null;
    const correct = new Set(snap.results.options.filter((o: any) => o.correct).map((o: any) => o.id));
    const ch: string[] = mine[0].choices || [];
    return { ok: ch.length === correct.size && ch.every((c) => correct.has(c)), points: mine[0].points || 0 };
  });
  const timeUp = $derived(slide?.type === 'quiz' && snap?.deadline && Date.now() + offset > snap.deadline + 1500);

  function say(text: string, kind: 'ok' | 'warn' = 'ok') {
    flash = text;
    flashKind = kind;
    setTimeout(() => flash === text && (flash = ''), 3500);
  }

  async function join(nick = '') {
    try {
      const res = await withRetry(() => api.post(base, { nickname: nick }, { token }));
      token = res.token;
      localStorage.setItem(tokenKey, token);
      nickname = res.nickname || '';
      await refreshMe();
      return true;
    } catch (e) {
      const err = e as ApiError;
      phase = err.status === 404 || err.status === 410 ? 'notfound' : 'error';
      return false;
    }
  }

  async function refreshMe() {
    const me = await api.get(base + '/me', { token }).catch(() => null);
    if (me) {
      answers = me.answers || {};
      upvoted = me.upvoted || {};
    }
  }

  async function loadDeck() {
    const d = await api.get(base + '/deck', { token }).catch(() => null);
    if (d) {
      deck = d.slides.filter((s: any) => s.type !== 'leaderboard');
      deckQuestions = d.questions || {};
    }
  }

  function onSnapshot(s: any) {
    if (s.server_time) offset = s.server_time - Date.now();
    const prevSlide = snap?.slide?.id;
    snap = s;
    if (s.status === 'ended') {
      close?.();
      return;
    }
    if (s.settings?.language && !localStorage.getItem('plenum.lang')) setLang(s.settings.language as Lang, false);
    if (s.settings?.self_paced && !deck.length) loadDeck();
    if (s.slide?.id !== prevSlide) flash = '';
  }

  onMount(async () => {
    token = localStorage.getItem(tokenKey) || '';
    const info = await api.get(base).catch((e: ApiError) => {
      phase = e.status === 404 ? 'notfound' : 'error';
      return null;
    });
    if (!info) return;
    snap = info;
    const ok = await join();
    if (!ok) return;
    phase = info.settings?.collect_nicknames && !nickname ? 'nickname' : 'ready';
    close = openStream({
      url: base + '/stream',
      pollUrl: base + '/state',
      onSnapshot,
      onState: (st) => {
        const wasDown = conn !== 'live' && conn !== 'connecting';
        conn = st;
        if (st === 'live' && wasDown) {
          refreshMe();
          flushQueue();
        }
      },
      onGone: () => (snap = { ...(snap || {}), status: 'ended' }),
    });
    flushQueue();
    window.addEventListener('online', flushQueue);
  });
  onDestroy(() => {
    close?.();
    window.removeEventListener('online', flushQueue);
  });

  // ---- submissions with offline queue ----
  type Pending = { path: string; body: any; slide: string };
  function loadQueue(): Pending[] {
    try {
      return JSON.parse(localStorage.getItem(queueKey) || '[]');
    } catch {
      return [];
    }
  }
  function saveQueue(q: Pending[]) {
    localStorage.setItem(queueKey, JSON.stringify(q));
    queued = q.length;
  }
  let flushing = false;
  async function flushQueue() {
    if (flushing || !token) return;
    flushing = true;
    let q = loadQueue();
    queued = q.length;
    while (q.length) {
      try {
        await api.post(q[0].path, q[0].body, { token });
      } catch (e) {
        if ((e as ApiError).status === 0) break; // still offline
      }
      q = q.slice(1);
      saveQueue(q);
    }
    if (!q.length) await refreshMe();
    flushing = false;
  }

  async function post(path: string, body: any, slideId: string, okMsg: string) {
    busy = true;
    try {
      const res = await withRetry(() => api.post(base + path, body, { token }), undefined, 3);
      if (res?.answers) answers[slideId] = res.answers;
      if (path !== '/answer') say(okMsg); // answers get the on-card confirmation instead
      if (navigator.vibrate) navigator.vibrate(30);
      return res;
    } catch (e) {
      const err = e as ApiError;
      if (err.status === 0) {
        saveQueue([...loadQueue(), { path: base + path, body, slide: slideId }]);
        say(t('aud.offline_queue'), 'warn');
        // Optimistic local state so the participant sees confirmation.
        if (path === '/answer') answers[slideId] = [...(answers[slideId] || []), body.payload];
      } else if (err.status === 429) say(t('aud.too_fast'), 'warn');
      else if (err.code === 'already_answered') {
        await refreshMe();
        say(t('aud.already'), 'warn');
      } else if (err.code === 'too_late') say(t('aud.time_up'), 'warn');
      else if (err.code === 'locked') say(t('aud.locked'), 'warn');
      else say(err.message || t('common.error'), 'warn');
    } finally {
      busy = false;
    }
  }

  function answer(payload: any) {
    if (!slide) return;
    const msg = slide.type === 'multiple_choice' || slide.type === 'quiz' ? t('aud.registered_vote') : t('aud.registered');
    post('/answer', { slide_id: slide.id, payload }, slide.id, msg);
  }
  function ask(text: string) {
    if (!slide) return;
    post('/questions', { slide_id: slide.id, text }, slide.id, cfg.moderation ? t('aud.question_pending') : t('aud.question_sent')).then(() => { if (selfPaced) loadDeck(); });
  }
  async function upvote(id: string) {
    upvoted[id] = true;
    await post(`/questions/${id}/upvote`, {}, slide?.id || '', t('aud.upvoted'));
  }
  async function react(e: string) {
    await api.post(base + '/react', { emoji: e }, { token }).catch(() => {});
  }
  async function saveNick(e: SubmitEvent) {
    e.preventDefault();
    if (!nickname.trim()) return;
    await api.post(base + '/nickname', { nickname: nickname.trim() }, { token }).catch(() => {});
    phase = 'ready';
  }
  function changeAnswer() {
    if (slide) answers[slide.id] = [];
  }
  const questions = $derived(selfPaced ? deckQuestions[slide?.id] || [] : snap?.questions || []);
</script>

<div class="p" class:dark={theme?.dark} style={themeVars(theme)}>
  <header class="bar">
    <Logo size={26} wordmark={false} />
    <span class="title">{snap?.title || 'Plenum'}</span>
    {#if conn === 'reconnecting' || conn === 'offline'}
      <span class="conn" role="status"><Icon name="wifi-off" size={16} /> {t('aud.reconnecting')}</span>
    {/if}
    <LangPicker compact />
  </header>

  <main id="main" class="body" aria-live="polite">
    {#if phase === 'joining'}
      <div class="center" in:fade><span class="spinner" aria-hidden="true"></span><p>{t('aud.joining')}</p></div>
    {:else if phase === 'notfound'}
      <div class="center card" in:scale>
        <Icon name="alert" size={40} />
        <p class="big">{t('aud.not_found')}</p>
        <a class="btn primary" href="/">{t('home.title')}</a>
      </div>
    {:else if phase === 'error'}
      <div class="center card">
        <p class="big">{t('err.network')}</p>
        <button class="btn primary" onclick={() => location.reload()}>{t('common.retry')}</button>
      </div>
    {:else if snap?.status === 'ended'}
      <div class="center card" in:scale>
        <div class="emoji" aria-hidden="true">🎉</div>
        <h1>{t('aud.ended_title')}</h1>
        <p>{t('aud.ended')}</p>
      </div>
    {:else if phase === 'nickname'}
      <form class="card pad" onsubmit={saveNick} in:fly={{ y: 20 }}>
        <h1>{t('aud.nickname_title')}</h1>
        <p class="muted">{t('aud.nickname_lead')}</p>
        <label class="sr-only" for="nick">{t('aud.nickname')}</label>
        <input id="nick" bind:value={nickname} maxlength="24" autocomplete="nickname" placeholder={t('aud.nickname')} />
        <button class="btn primary lg full" type="submit" disabled={!nickname.trim()}>{t('aud.go')}</button>
      </form>
    {:else if !slide}
      <div class="center" in:fade>
        <div class="pulse-ring" aria-hidden="true"></div>
        <h1>{t('aud.waiting_title')}</h1>
        <p class="muted">{t('aud.waiting')}</p>
      </div>
    {:else}
      {#key slide.id}
        <section class="card pad q" in:fly={{ x: 40, duration: 350 }}>
          {#if selfPaced}<p class="step">{t('aud.slide_n', { n: idx + 1, total: deck.length })}</p>{/if}
          <div class="qhead">
            <h1>{cfg.title || t('type.' + slide.type)}</h1>
            {#if slide.type === 'quiz' && snap?.deadline && !answeredDone && !selfPaced}<Countdown deadline={snap.deadline} {offset} total={cfg.time_limit} />{/if}
          </div>
          {#if cfg.description}<p class="desc">{cfg.description}</p>{/if}
          {#if cfg.image}<img class="qimg" src={cfg.image} alt="" />{/if}

          {#if snap?.locked && !selfPaced && slide.type !== 'content'}
            <div class="state warn"><Icon name="lock" /> {t('aud.locked')}</div>
          {:else if slide.type === 'content' || slide.type === 'leaderboard'}
            {#if slide.type === 'leaderboard' && snap?.results?.leaderboard?.length}
              <ol class="lb">
                {#each snap.results.leaderboard.slice(0, 5) as e (e.nickname)}<li><b>{e.rank}.</b> {e.nickname} <span>{e.points}</span></li>{/each}
              </ol>
            {:else if cfg.bullets?.length}
              <ul class="bullets">{#each cfg.bullets as b, i (i)}<li>{b}</li>{/each}</ul>
            {:else}
              <p class="muted look"><Icon name="monitor" /> {t('aud.see_screen')}</p>
            {/if}
          {:else if quizResult}
            <div class="state" class:ok={quizResult.ok} class:warn={!quizResult.ok} in:scale={{ start: 0.7 }}>
              <span class="emoji" aria-hidden="true">{quizResult.ok ? '🎉' : '😅'}</span>
              <strong>{quizResult.ok ? t('aud.correct') : t('aud.wrong')}</strong>
              {#if quizResult.ok}<span>{t('aud.points', { n: quizResult.points })}</span>{/if}
            </div>
          {:else if answeredDone}
            <div class="state ok" in:scale={{ start: 0.6, duration: 400 }}>
              <span class="check" aria-hidden="true"><Icon name="check" size={40} stroke={3} /></span>
              <strong>{slide.type === 'multiple_choice' || slide.type === 'quiz' ? t('aud.registered_vote') : t('aud.registered')}</strong>
              {#if !selfPaced}<span class="muted">{t('aud.waiting')}</span>{/if}
              {#if cfg.allow_change && slide.type !== 'quiz' && slide.type !== 'word_cloud' && slide.type !== 'open_ended'}
                <button class="btn sm" onclick={changeAnswer}>{t('aud.change')}</button>
              {/if}
            </div>
            {#if snap?.results?.options && (slide.type === 'multiple_choice')}
              <div class="mini"><BarChart options={snap.results.options} total={snap.results.respondents} /></div>
            {/if}
          {:else if timeUp}
            <div class="state warn"><Icon name="clock" /> {t('aud.time_up')}</div>
          {:else if slide.type === 'multiple_choice' || slide.type === 'quiz'}
            <VoteChoice options={cfg.options || []} multiple={slide.type === 'multiple_choice' && cfg.multiple} max={cfg.max_choices || 1} {busy} onsubmit={answer} />
          {:else if slide.type === 'word_cloud'}
            <VoteWords left={(cfg.max_entries || 1) - used} {busy} onsubmit={answer} />
          {:else if slide.type === 'open_ended'}
            <VoteText max={snap?.max_text || 280} {busy} onsubmit={(text) => answer({ text })} />
            {#if used > 0}<p class="muted small">{tn('aud.words_left', (cfg.max_entries || 1) - used)}</p>{/if}
          {:else if slide.type === 'scales'}
            <VoteScales statements={cfg.statements || []} min={cfg.min} max={cfg.max} minLabel={cfg.min_label} maxLabel={cfg.max_label} {busy} onsubmit={answer} />
          {:else if slide.type === 'ranking'}
            <VoteRanking items={cfg.items || []} {busy} onsubmit={answer} />
          {:else if slide.type === 'form'}
            <VoteForm fields={cfg.fields || []} {busy} onsubmit={answer} />
          {:else if slide.type === 'qa'}
            <VoteQA {questions} {upvoted} allowUpvotes={cfg.allow_upvotes} {busy} onask={ask} onupvote={upvote} />
          {/if}
        </section>
      {/key}
      {#if selfPaced}
        <nav class="pager" aria-label="Questions">
          <button class="btn" disabled={idx === 0} onclick={() => (idx = Math.max(0, idx - 1))}><Icon name="chevron-left" /> {t('common.previous')}</button>
          {#if idx < deck.length - 1}
            <button class="btn primary" onclick={() => (idx = idx + 1)}>{t('common.next')} <Icon name="chevron-right" /></button>
          {:else}
            <span class="done">{t('aud.done_all')}</span>
          {/if}
        </nav>
      {/if}
    {/if}

    {#if flash}
      <div class="flash {flashKind}" role="status" transition:fly={{ y: 20, duration: 200 }}>{flash}</div>
    {/if}
    {#if queued > 0}<p class="queued" role="status"><Icon name="wifi-off" size={14} /> {t('aud.offline_queue')}</p>{/if}
  </main>

  {#if snap?.settings?.reactions_enabled && phase === 'ready' && snap?.status !== 'ended'}
    <div class="reactions" role="group" aria-label={t('aud.react')}>
      {#each ['👍', '❤️', '😂', '😮', '👏', '🎉'] as e (e)}
        <button onclick={() => react(e)} aria-label="{t('aud.react')} {e}">{e}</button>
      {/each}
    </div>
  {/if}
  <footer class="foot"><Icon name="shield" size={14} /> {t('aud.anonymous')}</footer>
</div>

<style>
  .p {
    --p-text: #16133a;
    --p-muted: #55527a;
    --p-card: #ffffff;
    --p-line: #dcdaea;
    min-height: 100vh;
    min-height: 100dvh;
    display: flex;
    flex-direction: column;
    background: var(--t-bg);
    color: var(--p-text);
  }
  .p.dark {
    --p-text: #f3f2ff;
    --p-muted: #b9b6d9;
    --p-card: #1c1a33;
    --p-line: #3a3760;
  }
  .p :global(input), .p :global(textarea), .p :global(select) {
    background: var(--p-card);
    color: var(--p-text);
    border-color: var(--p-line);
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 14px;
    padding-top: max(10px, env(safe-area-inset-top));
    color: var(--t-text);
  }
  .title {
    flex: 1;
    font-weight: 700;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .conn {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: 12px;
    font-weight: 700;
    padding: 4px 10px;
    border-radius: 999px;
    background: #fff1d6;
    color: #7a4700;
  }
  .body {
    flex: 1;
    width: 100%;
    max-width: 560px;
    margin: 0 auto;
    padding: 8px 14px 24px;
    position: relative;
  }
  .card {
    background: var(--p-card);
    color: var(--p-text);
    border-radius: 24px;
    box-shadow: 0 16px 48px rgba(10, 6, 40, 0.18);
  }
  .pad {
    padding: 22px 18px;
  }
  .center {
    min-height: 60vh;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    text-align: center;
    color: var(--t-text);
    padding: 24px;
  }
  .center.card {
    color: var(--p-text);
    min-height: 0;
    margin-top: 10vh;
  }
  .big {
    font-size: 19px;
    font-weight: 600;
  }
  .emoji {
    font-size: 54px;
  }
  h1 {
    font-size: clamp(22px, 6vw, 28px);
    margin: 0;
    overflow-wrap: anywhere;
  }
  .qhead {
    display: flex;
    gap: 12px;
    align-items: flex-start;
    margin-bottom: 8px;
  }
  .qhead h1 {
    flex: 1;
  }
  .desc {
    margin: 0 0 12px;
    color: var(--p-muted);
  }
  .qimg {
    width: 100%;
    max-height: 220px;
    object-fit: cover;
    border-radius: 14px;
    margin-bottom: 14px;
  }
  .q :global(.btn.primary) {
    --b-bg: var(--t-primary);
    --b-line: var(--t-primary);
    --b-fg: var(--t-on-primary);
    width: 100%;
  }
  .step {
    margin: 0 0 6px;
    font-size: 13px;
    font-weight: 700;
    color: var(--p-muted);
  }
  .state {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
    gap: 8px;
    padding: 26px 10px 14px;
    font-size: 18px;
  }
  .state strong {
    font-size: 22px;
  }
  .state.warn {
    flex-direction: row;
    justify-content: center;
    color: var(--warn);
    font-weight: 600;
  }
  .check {
    width: 84px;
    height: 84px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: #12a172;
    color: #fff;
    animation: pop 0.5s var(--spring);
    box-shadow: 0 10px 30px rgba(18, 161, 114, 0.4);
  }
  @keyframes pop {
    from {
      transform: scale(0);
    }
  }
  .mini {
    margin-top: 12px;
    --t-text: var(--p-text);
    --chart-font: 15px;
  }
  .flash {
    position: fixed;
    left: 50%;
    bottom: max(70px, calc(env(safe-area-inset-bottom) + 60px));
    transform: translateX(-50%);
    width: min(92vw, 480px);
    padding: 14px 18px;
    border-radius: 14px;
    font-weight: 650;
    text-align: center;
    background: #0b6b4a;
    color: #fff;
    box-shadow: 0 10px 30px rgba(0, 0, 0, 0.25);
    z-index: 20;
  }
  .flash.warn {
    background: #7a4700;
  }
  .queued {
    display: flex;
    align-items: center;
    gap: 6px;
    justify-content: center;
    color: var(--t-text);
    font-size: 13px;
  }
  .pager {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 10px;
    margin-top: 14px;
  }
  .done {
    color: var(--t-text);
    font-weight: 700;
  }
  .pulse-ring {
    width: 70px;
    height: 70px;
    border-radius: 50%;
    border: 4px solid var(--t-primary);
    animation: ring 1.8s ease-out infinite;
    margin-bottom: 10px;
  }
  @keyframes ring {
    0% {
      transform: scale(0.6);
      opacity: 1;
    }
    100% {
      transform: scale(1.4);
      opacity: 0;
    }
  }
  .spinner {
    width: 40px;
    height: 40px;
    border-radius: 50%;
    border: 4px solid color-mix(in srgb, var(--t-text) 25%, transparent);
    border-top-color: var(--t-text);
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .muted {
    color: var(--p-muted);
  }
  .center .muted {
    color: var(--t-text);
    opacity: 0.85;
  }
  .small {
    font-size: 13px;
  }
  .look {
    display: flex;
    align-items: center;
    gap: 8px;
    justify-content: center;
    padding: 20px 0;
  }
  .bullets {
    padding-left: 1.2em;
    font-size: 17px;
  }
  .lb {
    padding-left: 0;
    list-style: none;
  }
  .lb li {
    display: flex;
    gap: 8px;
    padding: 8px 0;
    border-bottom: 1px solid var(--p-line);
  }
  .lb span {
    margin-left: auto;
    font-weight: 800;
  }
  .full {
    width: 100%;
    margin-top: 12px;
  }
  .reactions {
    position: sticky;
    bottom: 0;
    display: flex;
    justify-content: center;
    gap: 6px;
    padding: 8px;
  }
  .reactions button {
    width: 48px;
    height: 48px;
    border-radius: 50%;
    border: 0;
    font-size: 24px;
    background: color-mix(in srgb, var(--p-card) 85%, transparent);
    cursor: pointer;
    transition: transform 0.15s var(--spring);
  }
  .reactions button:active {
    transform: scale(1.3);
  }
  .foot {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    padding: 10px 10px max(10px, env(safe-area-inset-bottom));
    font-size: 12px;
    color: var(--t-text);
    opacity: 0.8;
  }
</style>
