<script lang="ts">
  import { api, ApiError } from '../lib/api';
  import {
    deepLinkForm,
    LTI_CONTEXT_HEADER,
    ltiErrorKey,
    parseLtiFragment,
    type LtiPresentationRef,
    type LtiSession,
  } from '../lib/lti';
  import { store } from '../lib/storage';
  import { app, errorText, navigate } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from '../components/Icon.svelte';

  // The LMS launch view (/embed/lti), shown inside the course's iframe.
  // The server's launch endpoint redirects here with a one-time ticket in
  // the URL fragment (never sent to servers or logged):
  //   #t=…        a validated launch: learner, instructor or deep linking
  //   #h=…        an instructor hand-off opened in a new window
  //   #relogin=…  the browser blocked the state cookie: retry in a window
  //   #error=…    the launch was refused
  // Learners are passed to the participant view with their LTI participant
  // token (no cookie needed); instructors act with a short-lived context
  // token in a header and open the presenter in a new window.

  const frag = parseLtiFragment(typeof location === 'undefined' ? '' : location.hash);
  if (typeof history !== 'undefined' && location.hash) history.replaceState(null, '', location.pathname);

  type Phase = 'loading' | 'error' | 'relogin' | 'instructor' | 'deeplink' | 'handoff' | 'done';
  let phase = $state<Phase>('loading');
  let errorKey = $state('');
  let errorDetail = $state('');
  let session = $state<LtiSession | null>(null);
  let context = '';
  let list = $state<LtiPresentationRef[] | null>(null);
  let picked = $state('');
  let gradable = $state(true);
  let busy = $state(false);
  let actionError = $state('');
  let opened = $state(false);
  const inFrame = typeof window !== 'undefined' && window.self !== window.top;

  function fail(key: string, detail = '') {
    errorKey = key;
    errorDetail = detail;
    phase = 'error';
  }

  const ctxHeaders = () => ({ [LTI_CONTEXT_HEADER]: context });

  async function loadList() {
    try {
      list = await api.get<LtiPresentationRef[]>('/api/v1/lti/presentations', ctxHeaders());
      if (!picked && list.length) picked = list[0].id;
    } catch (e) {
      list = [];
      actionError = errorText(e, t('common.error'));
    }
  }

  async function start() {
    switch (frag.kind) {
      case 'error':
        fail(ltiErrorKey(frag.code));
        return;
      case 'relogin':
        phase = 'relogin';
        return;
      case 'none':
        fail('lti.error.expired');
        return;
      case 'handoff':
        phase = 'handoff';
        try {
          const r = await api.post<{ redirect: string }>('/api/v1/lti/signin', { ticket: frag.ticket });
          location.assign(r.redirect.startsWith('/') ? r.redirect : '/dashboard');
        } catch (e) {
          fail(e instanceof ApiError && e.code === 'account_disabled' ? 'lti.error.account_disabled' : 'lti.error.expired');
        }
        return;
    }
    let s: LtiSession;
    try {
      s = await api.post<LtiSession>('/api/v1/lti/session', { ticket: frag.ticket });
    } catch (e) {
      fail(e instanceof ApiError && (e.status === 401 || e.status === 404) ? 'lti.error.expired' : 'lti.error.other', errorText(e, ''));
      return;
    }
    session = s;
    if (s.role === 'learner' && s.presentation && s.participant_token) {
      store.setToken(s.presentation.code, s.participant_token);
      phase = 'done';
      navigate('/embed/j/' + encodeURIComponent(s.presentation.code), true);
      return;
    }
    context = s.context ?? '';
    gradable = s.role === 'deeplink' ? !!s.accept_lineitem : true;
    phase = s.role === 'deeplink' ? 'deeplink' : 'instructor';
    if (!s.presentation || s.role === 'deeplink') loadList();
  }
  start();

  async function bind(e: SubmitEvent) {
    e.preventDefault();
    if (!picked || busy) return;
    busy = true;
    actionError = '';
    try {
      const r = await api.post<{ context: string; presentation: LtiPresentationRef }>('/api/v1/lti/bind', { presentation_id: picked, gradable }, ctxHeaders());
      context = r.context;
      if (session) session = { ...session, presentation: r.presentation };
      app.announce = t('lti.bound', { title: r.presentation.title });
    } catch (err) {
      actionError = errorText(err, t('common.error'));
    } finally {
      busy = false;
    }
  }

  async function addToCourse(e: SubmitEvent) {
    e.preventDefault();
    if (!picked || busy) return;
    busy = true;
    actionError = '';
    try {
      const r = await api.post<{ return_url: string; jwt: string }>('/api/v1/lti/deeplink', { presentation_id: picked, gradable }, ctxHeaders());
      phase = 'done';
      deepLinkForm(document, r.return_url, r.jwt).submit();
    } catch (err) {
      actionError = errorText(err, t('common.error'));
      busy = false;
    }
  }

  // Opens the presenter (or the dashboard) signed in, in a new window: the
  // LMS iframe cannot keep a first-party session cookie. The window is
  // opened synchronously in the click so pop-up blockers allow it.
  async function openWindow() {
    actionError = '';
    const w = window.open('', '_blank');
    try {
      const r = await api.post<{ url: string }>('/api/v1/lti/handoff', {}, ctxHeaders());
      if (w) {
        w.opener = null;
        w.location.href = r.url;
        opened = true;
      } else {
        location.assign(r.url);
      }
    } catch (err) {
      w?.close();
      actionError = errorText(err, t('common.error'));
    }
  }

  const reloginURL = frag.kind === 'relogin' ? '/lti/relogin?t=' + encodeURIComponent(frag.ticket) : '';
</script>

<main id="main" class="lti" tabindex="-1" aria-busy={phase === 'loading' || phase === 'handoff'}>
  {#if phase === 'loading' || phase === 'handoff' || phase === 'done'}
    <div class="center"><span class="spinner"></span><p role="status">{phase === 'handoff' ? t('lti.signingIn') : t('common.loading')}</p></div>
  {:else if phase === 'error'}
    <section class="card msg" aria-labelledby="lti-h">
      <div class="icon" aria-hidden="true"><Icon name="shield" size={32} /></div>
      <h1 id="lti-h">{t('lti.error.title')}</h1>
      <p role="alert">{t(errorKey)}</p>
      {#if errorDetail}<p class="muted small">{errorDetail}</p>{/if}
      <p class="muted small">{t('lti.error.help')}</p>
    </section>
  {:else if phase === 'relogin'}
    <section class="card msg" aria-labelledby="lti-h">
      <div class="icon" aria-hidden="true"><Icon name="lock" size={32} /></div>
      <h1 id="lti-h">{t('lti.relogin.title')}</h1>
      <p>{t('lti.relogin.text')}</p>
      <a class="btn primary big" href={reloginURL} target="_blank" rel="noopener">{t('lti.relogin.button')}<span class="sr-only"> {t('common.newWindow')}</span></a>
    </section>
  {:else if session}
    <section class="card" aria-labelledby="lti-h">
      <p class="muted small">{t('lti.from', { platform: session.platform })}</p>
      {#if phase === 'deeplink'}
        <h1 id="lti-h">{t('lti.deeplink.title')}</h1>
        <p>{t('lti.deeplink.intro')}</p>
      {:else if session.presentation}
        <h1 id="lti-h">{session.presentation.title}</h1>
        <p>{t('lti.instructor.bound')}</p>
        <p class="muted small">
          {t('lti.quizInfo', { count: session.presentation.quiz, points: session.presentation.max_points })}
          · {t('lti.code')} <strong>{session.presentation.code}</strong>
        </p>
        <div class="row">
          <button class="btn primary big" type="button" onclick={openWindow}><Icon name="play" size={20} />{t('lti.instructor.open')}<span class="sr-only"> {t('common.newWindow')}</span></button>
        </div>
        {#if opened}<p class="muted small" role="status">{t('lti.instructor.opened')}</p>{/if}
      {:else}
        <h1 id="lti-h">{t('lti.instructor.setupTitle')}</h1>
        <p>{t('lti.instructor.setup')}</p>
      {/if}

      {#if phase === 'deeplink' || !session.presentation}
        {#if list === null}
          <div class="center"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
        {:else if list.length === 0}
          <p>{t('lti.picker.empty')}</p>
          <button class="btn" type="button" onclick={openWindow}><Icon name="plus" size={18} />{t('lti.picker.create')}<span class="sr-only"> {t('common.newWindow')}</span></button>
        {:else}
          <form onsubmit={phase === 'deeplink' ? addToCourse : bind}>
            <fieldset class="picker">
              <legend>{t('lti.picker.legend')}</legend>
              <ul>
                {#each list as p (p.id)}
                  <li>
                    <label class="check">
                      <input type="radio" name="lti-pres" value={p.id} bind:group={picked} />
                      <span><strong>{p.title}</strong><br /><small class="muted">{t('lti.quizInfo', { count: p.quiz, points: p.max_points })}</small></span>
                    </label>
                  </li>
                {/each}
              </ul>
            </fieldset>
            {#if phase !== 'deeplink' || session.accept_lineitem}
              <label class="check">
                <input type="checkbox" bind:checked={gradable} aria-describedby="lti-gradable-hint" />
                {t('lti.picker.gradable')}
              </label>
              <p class="muted small" id="lti-gradable-hint">{t('lti.picker.gradableHint')}</p>
            {/if}
            {#if actionError}<p class="error-text" role="alert">{actionError}</p>{/if}
            <div class="row">
              <button class="btn primary" type="submit" disabled={!picked || busy}>
                {phase === 'deeplink' ? t('lti.deeplink.add') : t('lti.picker.use')}
              </button>
              <button class="btn" type="button" onclick={openWindow}><Icon name="plus" size={18} />{t('lti.picker.create')}<span class="sr-only"> {t('common.newWindow')}</span></button>
            </div>
          </form>
        {/if}
      {/if}
      {#if actionError && (list === null || list.length === 0 || session.presentation)}<p class="error-text" role="alert">{actionError}</p>{/if}
      {#if inFrame}<p class="muted small">{t('lti.windowNote')}</p>{/if}
    </section>
  {/if}
</main>

<style>
  .lti { min-height: 100dvh; padding: 1rem; display: grid; align-content: start; justify-items: center; }
  .card { width: min(100%, 44rem); padding: 1.25rem; }
  .msg { text-align: center; display: grid; gap: 0.4rem; justify-items: center; }
  .icon { color: var(--primary); }
  h1 { font-size: 1.4rem; margin: 0.2rem 0 0.6rem; }
  .small { font-size: 0.875rem; margin: 0.25rem 0; }
  .row { display: flex; flex-wrap: wrap; gap: 0.6rem; margin-top: 0.8rem; }
  .picker { border: 0; padding: 0; margin: 0.8rem 0; }
  .picker legend { font-weight: 650; margin-bottom: 0.4rem; }
  .picker ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.4rem; max-height: 50vh; overflow: auto; }
  .picker li { border: 1px solid var(--border); border-radius: var(--radius, 8px); padding: 0.5rem 0.7rem; }
  .center { display: grid; justify-items: center; gap: 0.6rem; padding: 2rem; }
</style>
