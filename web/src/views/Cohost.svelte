<script lang="ts">
  // Co-host console (/cohost/:id): helps the presenter during a live
  // session with what the co-host's capabilities allow (moderate replies,
  // manage the Q&A, ask follow-up questions, move between slides), beside
  // a preview of the current slide. The server checks every request.
  import { onDestroy, untrack } from 'svelte';
  import { api, ApiError } from '../lib/api';
  import { formatCode } from '../lib/code';
  import { typeIcon } from '../lib/slides';
  import { aiStatus } from '../lib/ai';
  import { COHOST_BEAT_MS, cohostBase, cohostHeaders, cohostPanels, presentNames } from '../lib/cohost';
  import { consolePath, resultMessage, sendFollowUp, type FollowUpResult } from '../lib/followup';
  import type { Person } from '../lib/qa';
  import type { CohostConsole } from '../lib/types';
  import { app, errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import { presenterLive } from '../state/presenter.svelte';
  import Shell from '../components/Shell.svelte';
  import SlideStage from '../components/SlideStage.svelte';
  import QAModerator from '../components/QAModerator.svelte';
  import OpenTextWall from '../components/OpenTextWall.svelte';
  import FollowUpDialog from '../components/FollowUpDialog.svelte';
  import Icon from '../components/Icon.svelte';

  let props: { id: string } = $props();
  const id = untrack(() => props.id);
  const base = cohostBase(id);

  let info = $state<CohostConsole | null>(null);
  let infoError = $state('');
  async function loadInfo() {
    try {
      info = await api.get<CohostConsole>(base);
      infoError = '';
    } catch (e) {
      infoError = e instanceof ApiError && e.status === 404 ? t('common.forbidden') : errorText(e, t('common.error'));
    }
  }
  loadInfo();

  const live = presenterLive(id, { cohost: true });
  onDestroy(() => live.stop());

  // Presence: the presenter sees who has the console open.
  const beat = (leave = false) => api.post(base + '/presence', leave ? { leave: true } : {}).catch(() => {});
  beat();
  const beats = setInterval(() => beat(), COHOST_BEAT_MS);
  const leave = () => beat(true);
  window.addEventListener('pagehide', leave);
  onDestroy(() => {
    clearInterval(beats);
    window.removeEventListener('pagehide', leave);
    leave();
  });

  const f = $derived(live.frame);
  const st = $derived(f?.state);
  const slide = $derived(f?.slide);
  const can = $derived(info?.can);
  const panels = $derived(cohostPanels(can, slide?.type));
  const me = $derived(app.me?.user.id ?? '');
  const others = $derived(presentNames(f?.cohosts, me));
  const pendingQs = $derived((f?.questions ?? []).filter((q) => q.status === 'pending').length);
  const pendingReplies = $derived((f?.results?.entries ?? []).filter((e) => e.status === 'pending').length);
  const hidden = $derived(new Set(f?.hidden_slides ?? []));
  const publicURL = $derived(app.info?.public_url ?? location.origin);
  const capList = $derived(can ? (['replies', 'qa', 'followup', 'slides'] as const).filter((c) => can[c]) : []);

  // The outline follows slides added or removed elsewhere (a follow-up, an editor).
  $effect(() => {
    const n = f?.slide_count;
    if (n !== undefined && info && n !== info.slides.length) untrack(loadInfo);
  });

  let people = $state<Person[]>([]);
  $effect(() => {
    if (can?.qa) untrack(() => api.get<Person[]>(`/api/v1/presentations/${id}/qa/assignees`).then((p) => (people = p)).catch(() => {}));
  });

  // A refused control most likely means a capability was just taken away.
  async function act(action: string, extra: Record<string, unknown> = {}) {
    await live.control(action, extra);
    loadInfo();
  }

  let aiOn = $state(false);
  aiStatus(api).then((s) => (aiOn = s.enabled));
  let fuOpen = $state(false);
  const fuCurrent = $derived(slide && st ? { id: slide.id, index: st.slide_index, title: slide.title } : null);
  function followUpDone(r: FollowUpResult) {
    const m = resultMessage(r);
    toast(t(m.key, m.params), r.anchor === 'missing' || (r.replayed && r.index < 0) ? 'error' : 'ok');
  }
</script>

<Shell wide>
  {#if infoError || live.error}
    <p class="error-text" role="alert">{infoError || live.error}</p>
  {:else if !f || !info || !st}
    <div class="center pad" aria-busy="true"><span class="spinner"></span><span class="sr-only">{t('common.loading')}</span></div>
  {:else}
    <div class="head">
      <div>
        <h1>{t('cohost.title')}</h1>
        <p class="muted">
          {f.title} · {t('dash.code', { code: formatCode(f.code) })}
          · {#if st.active}<span class="pill live">{t('dash.live')}</span>{:else}<span class="pill">{t('qa.notLive')}</span>{/if}
          {#if live.conn !== 'open'} · <span class="conn" role="status"><span class="dot" aria-hidden="true"></span>{t('conn.reconnecting')}</span>{/if}
        </p>
        <p class="small caps">
          <span class="muted">{t('cohost.youMay')}</span>
          {#each capList as c (c)}<span class="pill">{t('share.cap.' + c)}</span>{/each}
        </p>
        {#if others.length}<p class="small muted"><Icon name="users" size={14} /> {t('cohost.alsoHere', { names: others.join(', ') })}</p>{/if}
      </div>
      <span class="spacer"></span>
      {#if can?.followup}
        <button class="btn sm primary" aria-haspopup="dialog" disabled={!fuCurrent} onclick={() => (fuOpen = true)}><Icon name="plus" size={16} />{t('followup.ask')}</button>
      {/if}
      {#if info.can_present}<a class="btn sm" href="/present/{id}"><Icon name="play" size={16} />{t('cohost.openPresenter')}</a>{/if}
    </div>

    <div class="grid">
      <section class="card preview" aria-labelledby="co-slide-h">
        <div class="bar">
          <h2 id="co-slide-h">{t('cohost.current')}</h2>
          <span class="muted">{t('present.slideOf', { n: st.slide_index + 1, total: f.slide_count })}</span>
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
            respondents={slide ? (f.respondents[slide.id] ?? 0) : 0}
            title={f.title}
            join={f.join}
            special={f.special}
            replies={f.replies}
            preview
          />
        </div>
        {#if can?.slides}
          <div class="controls" role="toolbar" aria-label={t('cohost.slideControls')}>
            <button class="btn" disabled={st.slide_index <= 0} onclick={() => act('prev')}><Icon name="chevron-left" />{t('present.prev')}</button>
            <button class="btn" disabled={st.slide_index >= f.slide_count - 1} onclick={() => act('next')}>{t('present.next')}<Icon name="chevron-right" /></button>
          </div>
        {/if}
      </section>

      <div class="panels">
        {#if panels.length === 0}
          <p class="muted card pane">{t('cohost.nothingHere')}</p>
        {/if}
        {#each panels as p (p)}
          {#if p === 'replies'}
            <section class="card pane" aria-labelledby="co-rep-h">
              <h2 id="co-rep-h"><Icon name={slide?.type === 'word_cloud' ? 'cloud' : 'chat'} size={18} />{slide?.type === 'word_cloud' ? t('type.word_cloud') : t('cohost.replies')}{#if pendingReplies}<span class="badge" aria-label={t('cohost.pendingReplies', { count: pendingReplies })}>{pendingReplies}</span>{/if}</h2>
              {#if slide?.type === 'word_cloud'}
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
              {:else}
                {#if (f.results?.entries ?? []).length === 0}<p class="muted">{t('present.noEntries')}</p>{/if}
                <OpenTextWall entries={f.results?.entries ?? []} layout="list" moderate={(eid, status) => act('entry_status', { target: eid, status })} />
              {/if}
            </section>
          {:else if p === 'qa'}
            <section class="card pane" aria-labelledby="co-qa-h">
              <h2 id="co-qa-h"><Icon name="question" size={18} />{t('present.qaPanel')}{#if pendingQs}<span class="badge" aria-label={t('qa.pendingCount', { count: pendingQs })}>{pendingQs}</span>{/if}</h2>
              {#if !f.settings.qa_enabled}<p class="muted">{t('qa.disabled')}</p>{/if}
              <QAModerator compact questions={f.questions} labels={f.labels ?? []} {people} {me} send={live.qa} />
            </section>
          {:else if p === 'slides'}
            <nav class="card pane" aria-labelledby="co-sl-h">
              <h2 id="co-sl-h"><Icon name="list" size={18} />{t('cohost.slides')}</h2>
              <ol class="slides">
                {#each info.slides as s, i (s.id)}
                  <li>
                    <button class:cur={i === st.slide_index} aria-current={i === st.slide_index ? 'step' : undefined} onclick={() => act('goto', { index: i })}>
                      <span class="n">{i + 1}</span><Icon name={typeIcon[s.type]} size={16} /><span class="st">{s.title}</span>
                      {#if hidden.has(i)}<Icon name="eye-off" size={14} /><span class="sr-only">{t('editor.hiddenSlide')}</span>{/if}
                    </button>
                  </li>
                {/each}
              </ol>
            </nav>
          {/if}
        {/each}
      </div>
    </div>
  {/if}
</Shell>

{#if can?.followup}
  <FollowUpDialog
    bind:open={fuOpen}
    current={fuCurrent}
    ai={aiOn ? { presId: id, optOut: !!f?.settings.ai_opt_out } : null}
    send={(body) => sendFollowUp(api, consolePath(id), body, cohostHeaders)}
    oninserted={followUpDone}
  />
{/if}

<style>
  .pad { padding: 3rem; }
  .head { display: flex; align-items: flex-end; gap: 0.6rem; flex-wrap: wrap; margin-bottom: 1rem; }
  .head h1 { margin: 0 0 0.2rem; }
  .head p { margin: 0 0 0.2rem; }
  .caps { display: flex; gap: 0.35rem; flex-wrap: wrap; align-items: center; }
  .conn { display: inline-flex; align-items: center; gap: 0.35rem; font-weight: 700; }
  .conn .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--danger); }
  .grid { display: grid; grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr); gap: 1rem; align-items: start; }
  @media (max-width: 900px) { .grid { grid-template-columns: minmax(0, 1fr); } }
  .preview { padding: 0.8rem; position: sticky; top: 0.5rem; }
  @media (max-width: 900px) { .preview { position: static; } }
  .bar { display: flex; align-items: baseline; gap: 0.6rem; justify-content: space-between; margin-bottom: 0.5rem; }
  .bar h2, .pane h2 { margin: 0; font-size: 1.05rem; display: flex; align-items: center; gap: 0.4rem; }
  .stage-box { aspect-ratio: 16 / 9; border-radius: var(--radius-sm); overflow: hidden; border: 1px solid var(--border); }
  .controls { display: flex; gap: 0.5rem; justify-content: center; margin-top: 0.6rem; }
  .controls .btn { min-height: 44px; }
  .panels { display: grid; gap: 1rem; }
  .pane { padding: 1rem; display: grid; gap: 0.6rem; }
  .badge { background: var(--danger); color: #fff; border-radius: 999px; padding: 0 0.45em; font-size: 0.8em; }
  .words { display: flex; flex-wrap: wrap; gap: 0.4rem; }
  .hint { margin: 0; }
  .slides { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.2rem; max-height: 50vh; overflow: auto; }
  .slides button { width: 100%; display: flex; align-items: center; gap: 0.5rem; min-height: 40px; padding: 0.35rem 0.6rem; border: 1px solid transparent; border-radius: var(--radius-sm); background: none; color: var(--text); font: inherit; text-align: left; cursor: pointer; }
  .slides button:hover { background: var(--surface-2, var(--bg)); }
  .slides button.cur { border-color: var(--primary); font-weight: 700; }
  .slides .n { min-width: 1.6em; color: var(--muted); }
  .slides .st { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
