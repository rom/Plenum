<script lang="ts">
  // The recipients' page of a result sharing link (/s/<token>): approved
  // aggregate results, read-only, printable, themed like the presentation,
  // with a PDF download. No account, no cookie: the token in the path is
  // sent in the X-Share-Token header. Expired, revoked and erased links
  // show a friendly message instead of data.
  import { onDestroy, untrack } from 'svelte';
  import { api, ApiError, parseResponse } from '../lib/api';
  import { dispositionName } from '../lib/breakdown';
  import { brandingVars, styleString } from '../lib/color';
  import { formatDateTime } from '../lib/format';
  import { inFrame, isShareToken, shareProblem, type ShareProblem, type SharedResults } from '../lib/resultshare';
  import { app } from '../state/app.svelte';
  import { overrideLang } from '../state/i18n.svelte';
  import { audienceLang, audienceT, provideAudience } from '../state/audience.svelte';
  import { decorationOf, loadThemes } from '../state/themes.svelte';
  import ShareBlocks from '../components/ShareBlocks.svelte';
  import Icon from '../components/Icon.svelte';

  let props: { token: string } = $props();
  const token = untrack(() => props.token);
  const headers = { 'X-Share-Token': token };

  let data = $state<SharedResults | null>(null);
  let problem = $state<ShareProblem | null>(isShareToken(token) ? null : 'invalid');
  let busy = $state(false);
  let dlError = $state('');
  // The recipients are the audience: the page is in the presentation's language.
  provideAudience(() => data?.doc.lang);
  const ta = audienceT();
  const alang = audienceLang();

  // Never indexed (the server also sends X-Robots-Tag and no-referrer).
  const meta = document.createElement('meta');
  meta.name = 'robots';
  meta.content = 'noindex, nofollow';
  document.head.appendChild(meta);
  const ref = document.createElement('meta');
  ref.name = 'referrer';
  ref.content = 'no-referrer';
  document.head.appendChild(ref);
  onDestroy(() => {
    meta.remove();
    ref.remove();
    overrideLang(null);
  });

  loadThemes();

  async function load() {
    try {
      const d = await api.get<SharedResults>('/api/v1/shared/results', headers);
      if (inFrame() && !d.embed) {
        problem = 'framed';
        return;
      }
      if (d.doc.lang) overrideLang(d.doc.lang);
      data = d;
    } catch (e) {
      problem = e instanceof ApiError ? shareProblem(e.status, e.code) : 'error';
    }
  }
  if (isShareToken(token)) load();
  // Re-run when the audience language's texts arrive (they load on demand).
  $effect(() => {
    if (data) document.title = `${data.doc.title} – ${ta('rshare.pageTitle')}`;
  });

  async function pdf() {
    busy = true;
    dlError = '';
    try {
      const res = await fetch('/api/v1/shared/results/pdf', { headers, credentials: 'omit', referrerPolicy: 'no-referrer' });
      if (!res.ok) await parseResponse(res);
      const blob = await res.blob();
      const a = document.createElement('a');
      a.href = URL.createObjectURL(blob);
      a.download = dispositionName(res.headers.get('Content-Disposition'), 'results.pdf');
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
    } catch (e) {
      if (e instanceof ApiError && (e.status === 404 || e.status === 410)) {
        data = null;
        problem = shareProblem(e.status, e.code);
      } else dlError = ta('common.error');
    } finally {
      busy = false;
    }
  }

  const theme = $derived(data?.theme || 'light');
  const vars = $derived(data ? styleString(brandingVars(data.primary_color, data.accent_color)) : '');
  const problemTitle: Record<ShareProblem, string> = {
    invalid: 'rshare.p.invalidTitle',
    revoked: 'rshare.p.revokedTitle',
    expired: 'rshare.p.expiredTitle',
    erased: 'rshare.p.erasedTitle',
    unavailable: 'rshare.p.unavailableTitle',
    framed: 'rshare.p.framedTitle',
    busy: 'rshare.p.busyTitle',
    error: 'rshare.p.errorTitle',
  };
</script>

<div class="shared stage" data-theme={theme} data-font={data?.font || 'inter'} data-decoration={decorationOf(theme)} style={vars}>
  <main id="main" tabindex="-1">
    {#if problem}
      <div class="msg card" data-problem={problem}>
        <Icon name="lock" size={40} />
        <h1>{ta(problemTitle[problem])}</h1>
        <p>{ta(problemTitle[problem].replace('Title', 'Text'))}</p>
      </div>
    {:else if !data}
      <div class="msg" aria-busy="true"><span class="spinner"></span><span class="sr-only">{ta('common.loading')}</span></div>
    {:else}
      {@const d = data.doc}
      <header class="top">
        <div>
          <p class="kicker">{ta('rshare.kicker')}</p>
          <h1>{d.title}</h1>
          <p class="muted">
            {data.mode === 'frozen' ? ta('rshare.asOf', { time: formatDateTime(d.generated_at, alang()) }) : ta('rshare.liveAsOf', { time: formatDateTime(d.generated_at, alang()) })}
            {#if data.expires_at}· {ta('rshare.validUntil', { time: formatDateTime(data.expires_at, alang()) })}{/if}
          </p>
          {#if data.code}
            <p class="join">{ta('rshare.joinWith')} <strong>{data.code}</strong>{#if data.join_url}{' · '}<span class="url">{data.join_url}</span>{/if}</p>
          {/if}
        </div>
        <div class="actions">
          <button class="btn primary" type="button" onclick={pdf} disabled={busy}><Icon name="download" size={18} />{ta('rshare.downloadPdf')}</button>
          <button class="btn" type="button" onclick={() => window.print()}><Icon name="file" size={18} />{ta('rshare.print')}</button>
        </div>
      </header>
      {#if dlError}<p class="error-text" role="alert">{dlError}</p>{/if}
      <p class="sr-only" role="status" aria-live="polite">{busy ? ta('common.loading') : ''}</p>
      {#if !d.sections.length}
        <p class="muted card">{ta('rshare.empty')}</p>
      {/if}
      {#each d.sections as sec, si (si)}
        <section class="sec" aria-labelledby="sec-{si}">
          <h2 id="sec-{si}">{sec.session ? ta('rshare.session', { name: sec.session }) : ta('rshare.results')}</h2>
          <p class="muted">{ta('results.participants', { count: sec.participants })}</p>
          {#if !sec.slides.length && !sec.qa?.length}<p class="muted">{ta('rshare.empty')}</p>{/if}
          {#each sec.slides as sl, k (k)}
            <article class="card slide">
              <h3>{#if sl.number}<span class="n">{sl.number}</span>{/if}{sl.title}</h3>
              {#if sl.show_count}<p class="muted count">{ta('screen.votes', { count: sl.respondents ?? 0 })}</p>{/if}
              {#if sl.suppressed}
                <p class="note"><Icon name="shield" size={16} />{ta('rshare.suppressed', { n: d.min_group })}</p>
              {:else if !sl.blocks.length}
                <p class="muted">{ta('results.none')}</p>
              {:else}
                <ShareBlocks blocks={sl.blocks} />
              {/if}
            </article>
          {/each}
          {#if sec.qa?.length}
            <article class="card slide">
              <h3>{ta('type.qa')}</h3>
              <ol class="qa">
                {#each sec.qa as q, k (k)}
                  <li>
                    <p class="q">{q.body} <span class="muted">· {ta('rshare.votes', { count: q.votes })}{#if q.answered} · {ta('rshare.answered')}{/if}</span></p>
                    {#each q.replies ?? [] as a, j (j)}<p class="a"><span class="sr-only">{ta('rshare.reply')}: </span>{a}</p>{/each}
                  </li>
                {/each}
              </ol>
            </article>
          {/if}
        </section>
      {/each}
      <footer class="muted foot">{ta('rshare.footer')}</footer>
    {/if}
  </main>
</div>

<style>
  .shared { min-height: 100dvh; background: var(--bg); color: var(--text); font-family: var(--font); }
  main { max-width: 960px; margin: 0 auto; padding: 1.5rem 1rem 3rem; }
  main:focus { outline: none; }
  .msg { display: grid; justify-items: center; gap: 0.5rem; text-align: center; margin: 15vh auto 0; max-width: 34rem; padding: 2rem; }
  .msg h1 { font-size: 1.5rem; margin: 0; }
  .msg p { margin: 0; }
  .top { display: flex; gap: 1rem; justify-content: space-between; align-items: flex-end; flex-wrap: wrap; margin-bottom: 1.25rem; }
  .top h1 { margin: 0 0 0.25rem; }
  .top p { margin: 0; }
  .kicker { text-transform: uppercase; letter-spacing: 0.06em; font-size: 0.8rem; font-weight: 700; color: var(--muted); }
  .join { margin-top: 0.4rem !important; }
  .url { overflow-wrap: anywhere; }
  .actions { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .sec { margin-bottom: 2rem; }
  .sec > h2 { font-size: 1.3rem; margin: 0 0 0.2rem; }
  .sec > p { margin: 0 0 0.75rem; }
  .slide { margin-bottom: 1rem; break-inside: avoid; }
  .slide h3 { display: flex; align-items: center; gap: 0.5rem; margin: 0 0 0.3rem; font-size: 1.1rem; }
  .n { width: 1.8rem; height: 1.8rem; border-radius: 50%; display: inline-grid; place-items: center; background: var(--surface-3); font-weight: 800; font-size: 0.85rem; flex: none; }
  .count { margin: 0 0 0.75rem; }
  .note { display: flex; gap: 0.4rem; align-items: center; }
  .qa { margin: 0; padding-left: 1.4rem; display: grid; gap: 0.6rem; }
  .qa p { margin: 0; }
  .qa .q { font-weight: 600; }
  .qa .a { padding-left: 0.75rem; border-left: 3px solid var(--primary); margin-top: 0.25rem; }
  .foot { font-size: 0.85rem; margin-top: 2rem; }
  @media print {
    .actions, .error-text { display: none; }
    .shared { background: #fff; color: #000; }
    main { max-width: none; padding: 0; }
    .card { box-shadow: none; border: 1px solid #999; }
  }
</style>
