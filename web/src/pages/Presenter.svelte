<script lang="ts">
  // Presenter cockpit: what the audience sees now, controls, notes, Q&A
  // moderation and the slide strip. The big screen is a separate window.
  import { onMount, onDestroy } from 'svelte';
  import SlideView from '../components/SlideView.svelte';
  import Icon from '../components/Icon.svelte';
  import Modal from '../components/Modal.svelte';
  import QRCode from '../components/QRCode.svelte';
  import { openStream, type ConnState } from '../lib/stream';
  import { controlForKey, sendControl, shortcuts } from '../lib/presenter';
  import { session, joinURL } from '../lib/session.svelte';
  import { navigate, link } from '../lib/router.svelte';
  import { t, tn } from '../lib/i18n.svelte';
  import { toast } from '../lib/toast.svelte';
  import { api, ApiError } from '../lib/api';

  let { id }: { id: string } = $props();
  let snap: any = $state(null);
  let conn: ConnState = $state('connecting');
  let offset = $state(0);
  let helpOpen = $state(false);
  let close: () => void;

  onMount(() => {
    close = openStream({
      url: `/api/v1/sessions/${id}/stream`,
      onSnapshot: (s: any) => {
        snap = s;
        if (s.server_time) offset = s.server_time - Date.now();
      },
      onState: (s) => (conn = s),
    });
  });
  onDestroy(() => close?.());

  const slide = $derived(snap?.slide);
  const st = $derived(snap?.state || {});
  const isInteractive = $derived(slide && !['content', 'leaderboard'].includes(slide.type));
  const pending = $derived((snap?.all_questions || []).filter((q: any) => q.status === 'pending' && q.slide_id === slide?.id));
  const visibleQs = $derived((snap?.all_questions || []).filter((q: any) => q.status !== 'pending' && q.slide_id === slide?.id));
  const url = $derived(snap ? joinURL(snap.code) : '');

  async function ctl(c: any) {
    try {
      snap = await sendControl(id, c);
    } catch (e) {
      toast((e as ApiError).message, 'error');
    }
  }
  function key(e: KeyboardEvent) {
    if (e.key === '?') {
      helpOpen = !helpOpen;
      return;
    }
    if (helpOpen) return;
    const c = controlForKey(e, snap);
    if (c) {
      e.preventDefault();
      ctl(c);
    }
  }
  function openScreen() {
    window.open(`/app/screen/${id}`, 'plenum-screen-' + id, 'popup,width=1280,height=720');
  }
  async function reset() {
    if (confirm(t('present.reset_confirm'))) ctl({ action: 'reset' });
  }
  async function end() {
    if (!confirm(t('present.end_confirm'))) return;
    await api.post(`/api/v1/sessions/${id}/end`).catch((e: ApiError) => toast(e.message, 'error'));
    navigate('/app/results/' + id);
  }
  async function copyLink() {
    await navigator.clipboard?.writeText(url);
    toast(t('common.copied'), 'ok');
  }
  const fmtCode = (c: string) => c?.replace(/(\d{3})(?=\d)/g, '$1 ');
</script>

<svelte:window onkeydown={key} />
<svelte:head><title>{snap?.title || 'Plenum'} — {t('editor.present')}</title></svelte:head>

<div class="pv">
  <header class="bar">
    <a class="btn ghost icon" href="/app" use:link aria-label={t('common.back')}><Icon name="chevron-left" /></a>
    <strong class="ttl">{snap?.title || ''}</strong>
    {#if snap}<span class="badge live">{t('dash.live_now')}</span>{/if}
    {#if conn !== 'live' && conn !== 'connecting'}<span class="badge warn"><Icon name="wifi-off" size={14} /> {t('present.connection_lost')}</span>{/if}
    <span class="spacer"></span>
    {#if snap}
      <button class="codebtn" onclick={copyLink} title={t('present.copy_link')}>
        <span class="muted">{session.info?.join_host || location.host}</span> <strong>{fmtCode(snap.code)}</strong> <Icon name="copy" size={16} />
      </button>
      <span class="stat"><Icon name="users" size={18} /> {snap.participants} <span class="muted">· {t('present.online', { n: snap.online })}</span></span>
    {/if}
    <button class="btn ghost icon" onclick={() => (helpOpen = true)} aria-label={t('present.shortcuts')} title={t('present.shortcuts')}><Icon name="keyboard" /></button>
    <button class="btn" onclick={openScreen}><Icon name="monitor" size={18} /> {t('present.open_screen')}</button>
    <button class="btn danger" onclick={end}>{t('present.end')}</button>
  </header>

  {#if snap?.status === 'ended'}
    <div class="ended card"><p>{t('present.ended')}</p><a class="btn primary" href="/app/results/{id}" use:link>{t('results.title')}</a></div>
  {:else if snap}
    <div class="main">
      <section class="now">
        <div class="label-row">
          <span class="field-label">{t('present.audience_sees')}</span>
          <span class="muted small">{t('present.slide_of', { n: (snap.slide?.index ?? 0) + 1, total: snap.slide_count })}</span>
          {#if !snap.revealed && isInteractive}<span class="badge warn"><Icon name="eye-off" size={14} /> {t('present.results_hidden')}</span>{/if}
          {#if snap.locked}<span class="badge"><Icon name="lock" size={14} /> {t('present.voting_closed')}</span>{/if}
          {#if st.blank}<span class="badge warn">{t('present.blank')}</span>{/if}
        </div>
        <div class="stage">
          <SlideView
            slide={slide}
            results={snap.results_all}
            theme={snap.theme}
            revealed={true}
            showCorrect={st.show_correct?.[slide?.id]}
            locked={snap.locked}
            questions={snap.questions || []}
            leaderboard={snap.leaderboard || []}
            deadline={snap.deadline}
            {offset}
            code={snap.code}
            host={session.info?.join_host || location.host}
            joinURL={url}
            participants={snap.participants}
            showJoin={st.show_join}
            blank={st.blank}
            mode="preview"
          />
        </div>
        <div class="controls" role="toolbar" aria-label={t('present.shortcuts')}>
          <button class="btn lg" onclick={() => ctl({ action: 'prev' })} disabled={(slide?.index ?? 0) === 0} aria-label={t('kbd.prev')}><Icon name="chevron-left" /></button>
          <button class="btn primary lg grow" onclick={() => ctl({ action: 'next' })} disabled={(slide?.index ?? 0) >= snap.slide_count - 1}>{t('common.next')} <Icon name="chevron-right" /></button>
          {#if isInteractive}
            <button class="btn" class:on={snap.revealed} onclick={() => ctl({ action: snap.revealed ? 'hide' : 'reveal' })} aria-pressed={snap.revealed}>
              <Icon name={snap.revealed ? 'eye-off' : 'eye'} size={18} /> {snap.revealed ? t('present.hide') : t('present.reveal')} <kbd>R</kbd>
            </button>
            <button class="btn" onclick={() => ctl({ action: snap.locked ? 'unlock' : 'lock' })} aria-pressed={snap.locked}>
              <Icon name={snap.locked ? 'unlock' : 'lock'} size={18} /> {snap.locked ? t('present.unlock') : t('present.lock')} <kbd>L</kbd>
            </button>
            {#if slide?.type === 'quiz'}
              <button class="btn" onclick={() => ctl({ action: 'show_correct' })} disabled={st.show_correct?.[slide.id]}><Icon name="check" size={18} /> {t('present.show_correct')} <kbd>C</kbd></button>
            {/if}
            <button class="btn danger" onclick={reset}><Icon name="reset" size={18} /> {t('present.reset')}</button>
          {/if}
          <button class="btn" onclick={() => ctl({ action: 'blank' })} aria-pressed={st.blank}>{st.blank ? t('present.unblank') : t('present.blank')} <kbd>B</kbd></button>
          <button class="btn" onclick={() => ctl({ action: 'join' })} aria-pressed={st.show_join}><Icon name="qr" size={18} /> {t('present.join_overlay')} <kbd>J</kbd></button>
        </div>
      </section>

      <aside class="side">
        <div class="card box">
          <h2><Icon name="text" size={18} /> {t('present.notes')}</h2>
          <p class="notes">{snap.notes || t('present.no_notes')}</p>
        </div>
        {#if slide?.type === 'qa'}
          <div class="card box">
            <h2><Icon name="qa" size={18} /> {t('type.qa')}</h2>
            {#if pending.length}
              <h3 class="sub">{t('present.qa_pending')} ({pending.length})</h3>
              <ul class="qs">
                {#each pending as q (q.id)}
                  <li>
                    <span>{q.text}</span>
                    <div class="row">
                      <button class="btn sm primary" onclick={() => ctl({ action: 'qa', question_id: q.id, status: 'approved' })}>{t('present.approve')}</button>
                      <button class="btn sm ghost" onclick={() => ctl({ action: 'qa', question_id: q.id, status: 'hidden' })}>{t('present.hide_question')}</button>
                    </div>
                  </li>
                {/each}
              </ul>
            {/if}
            <ul class="qs">
              {#each visibleQs as q (q.id)}
                <li class:dim={q.status !== 'approved'}>
                  <span><b>👍 {q.upvotes}</b> {q.text}</span>
                  <div class="row">
                    {#if q.status === 'approved'}
                      <button class="btn sm" onclick={() => ctl({ action: 'qa', question_id: q.id, status: 'answered' })}><Icon name="check" size={14} /> {t('present.mark_answered')}</button>
                      <button class="btn sm ghost" onclick={() => ctl({ action: 'qa', question_id: q.id, status: 'hidden' })}>{t('present.hide_question')}</button>
                    {:else}
                      <button class="btn sm ghost" onclick={() => ctl({ action: 'qa', question_id: q.id, status: 'approved' })}>{t('present.restore')}</button>
                    {/if}
                  </div>
                </li>
              {:else}
                {#if !pending.length}<li class="muted">{t('present.no_questions')}</li>{/if}
              {/each}
            </ul>
          </div>
        {/if}
        <div class="card box qrbox">
          <QRCode text={url} size={150} label={url} />
          <div>
            <p class="muted small">{t('present.join_at', { host: session.info?.join_host || location.host })}</p>
            <p class="bigcode">{fmtCode(snap.code)}</p>
          </div>
        </div>
      </aside>
    </div>

    <nav class="strip" aria-label="Slides">
      {#each snap.slides as s, i (s.id)}
        <button class="thumb" class:cur={i === slide?.index} onclick={() => ctl({ action: 'goto', index: i })} aria-current={i === slide?.index ? 'true' : undefined}>
          <span class="n">{i + 1}</span>
          <span class="tt">{s.title || t('type.' + s.type)}</span>
          {#if s.responses}<span class="rc">{s.responses}</span>{/if}
        </button>
      {/each}
    </nav>
  {:else}
    <div class="ended"><span class="muted">{t('common.loading')}</span></div>
  {/if}
</div>

<Modal bind:open={helpOpen} title={t('present.shortcuts')}>
  <table class="data">
    <tbody>{#each shortcuts as [k, label] (k)}<tr><td><kbd>{k}</kbd></td><td>{t(label)}</td></tr>{/each}</tbody>
  </table>
</Modal>

<style>
  .pv {
    min-height: 100vh;
    display: flex;
    flex-direction: column;
    background: #0f0e1d;
    color: #eeeefe;
    --surface: #17162b;
    --surface-2: #221f3d;
    --line: #2c2a4a;
    --line-2: #3a3860;
    --ink: #eeeefe;
    --ink-2: #c4c2e0;
    --ink-3: #a19ec4;
    --brand-50: #261f55;
    color-scheme: dark;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 16px;
    border-bottom: 1px solid var(--line);
    flex-wrap: wrap;
  }
  .ttl {
    font-size: 16px;
    max-width: 30vw;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .codebtn {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    background: var(--surface-2);
    color: inherit;
    border: 1px solid var(--line-2);
    border-radius: 999px;
    padding: 8px 14px;
    cursor: pointer;
    font: 600 14px var(--font);
  }
  .codebtn strong {
    font-size: 18px;
    letter-spacing: 0.04em;
    color: #b7a8ff;
  }
  .stat {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 700;
  }
  .main {
    flex: 1;
    display: grid;
    grid-template-columns: minmax(0, 1fr) 360px;
    gap: 18px;
    padding: 16px;
  }
  .label-row {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;
    flex-wrap: wrap;
  }
  .label-row .field-label {
    margin: 0;
  }
  .stage {
    border-radius: 14px;
    overflow: hidden;
    box-shadow: 0 20px 60px rgba(0, 0, 0, 0.5);
  }
  .controls {
    display: flex;
    gap: 8px;
    margin-top: 14px;
    flex-wrap: wrap;
  }
  .controls .grow {
    flex: 1;
    min-width: 160px;
  }
  .controls .on {
    --b-bg: var(--brand-50);
    --b-line: #7c5cff;
  }
  .side {
    display: flex;
    flex-direction: column;
    gap: 14px;
    min-width: 0;
  }
  .box {
    padding: 14px 16px;
  }
  .box h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 15px;
    margin: 0 0 8px;
  }
  .sub {
    font-size: 13px;
    color: var(--warn);
    margin: 4px 0 6px;
  }
  .notes {
    white-space: pre-wrap;
    margin: 0;
    font-size: 16px;
    color: var(--ink-2);
    max-height: 30vh;
    overflow: auto;
  }
  .qs {
    list-style: none;
    padding: 0;
    margin: 0 0 8px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-height: 40vh;
    overflow: auto;
  }
  .qs li {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 10px;
    border-radius: 10px;
    background: var(--surface-2);
  }
  .qs li.dim {
    opacity: 0.55;
  }
  .qrbox {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .bigcode {
    font-size: 30px;
    font-weight: 900;
    margin: 0;
    letter-spacing: 0.04em;
  }
  .small {
    font-size: 13px;
    margin: 0;
  }
  .strip {
    display: flex;
    gap: 8px;
    overflow-x: auto;
    padding: 12px 16px 16px;
    border-top: 1px solid var(--line);
  }
  .thumb {
    flex: none;
    width: 170px;
    min-height: 64px;
    display: flex;
    align-items: flex-start;
    gap: 8px;
    text-align: left;
    padding: 10px;
    border-radius: 12px;
    border: 2px solid var(--line-2);
    background: var(--surface);
    color: inherit;
    cursor: pointer;
    font: 600 13px var(--font);
    position: relative;
  }
  .thumb.cur {
    border-color: #8f7bff;
    background: var(--brand-50);
  }
  .n {
    color: var(--ink-3);
  }
  .tt {
    flex: 1;
    overflow: hidden;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
  }
  .rc {
    position: absolute;
    right: 8px;
    bottom: 6px;
    font-size: 11px;
    background: #7c5cff;
    color: #fff;
    border-radius: 999px;
    padding: 1px 7px;
  }
  .ended {
    flex: 1;
    display: grid;
    place-items: center;
    gap: 10px;
    margin: 40px auto;
    padding: 30px;
  }
  @media (max-width: 1000px) {
    .main {
      grid-template-columns: 1fr;
    }
  }
</style>
