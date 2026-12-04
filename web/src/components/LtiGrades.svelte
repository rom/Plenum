<script lang="ts">
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api';
  import { formatDateTime } from '../lib/format';
  import { canSendGrades, gradeReasonKey, gradeRetrying, gradeStatusKey, percent, type LtiLinkView, type LtiRosterEntry, type LtiStatus } from '../lib/lti';
  import { app, errorText, toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // Results, "Grades in the LMS": the course links of this presentation,
  // the grade of every learner who launched it from the LMS and whether it
  // reached the gradebook. Grades are sent automatically when the session
  // ends (for gradable links) and on "Send grades to LMS"; failed sends
  // are retried with backoff by the server (also after a restart), and
  // grades that failed for good can be queued again with "Retry failed".
  let { id }: { id: string } = $props();
  let st = $state<LtiStatus | null>(null);
  let busy = $state(false);
  let error = $state('');
  let roster = $state<{ link: LtiLinkView; entries: LtiRosterEntry[] } | null>(null);
  let rosterError = $state('');
  let timer: ReturnType<typeof setTimeout> | null = null;

  async function load() {
    try {
      st = await api.get<LtiStatus>(`/api/v1/presentations/${id}/lti`);
      error = '';
    } catch (e) {
      error = errorText(e, t('common.error'));
    }
    schedule();
  }
  function schedule() {
    if (timer) clearTimeout(timer);
    timer = (st?.counts?.pending ?? 0) > 0 ? setTimeout(load, 5000) : null;
  }
  if (app.info?.lti) load();
  onDestroy(() => timer && clearTimeout(timer));

  async function send(link?: LtiLinkView) {
    busy = true;
    try {
      st = await api.post<LtiStatus>(`/api/v1/presentations/${id}/lti/grades`, link ? { link_id: link.id, gradable: true } : {});
      app.announce = t('lti.grades.queued');
      toast(t('lti.grades.queued'));
      schedule();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }
  async function retryFailed() {
    busy = true;
    try {
      st = await api.post<LtiStatus>(`/api/v1/presentations/${id}/lti/grades/retry`, {});
      app.announce = t('lti.grades.retried');
      toast(t('lti.grades.retried'));
      schedule();
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }
  async function showRoster(link: LtiLinkView) {
    rosterError = '';
    try {
      const entries = await api.get<LtiRosterEntry[]>(`/api/v1/presentations/${id}/lti/roster?link=${encodeURIComponent(link.id)}`);
      roster = { link, entries: entries ?? [] };
    } catch (e) {
      rosterError = errorText(e, t('common.error'));
    }
  }
  const links = $derived(st?.links ?? []);
  const learners = $derived(st?.learners ?? []);
  const linkTitle = (lid: string) => {
    const l = links.find((x) => x.id === lid);
    return l ? l.context_title || l.title || l.platform : '';
  };
</script>

{#if st && links.length}
  <section class="card lti" aria-labelledby="lti-grades-h">
    <div class="head">
      <h2 id="lti-grades-h"><Icon name="send" /> {t('lti.grades.title')}</h2>
      <span class="spacer"></span>
      {#if (st.counts?.failed ?? 0) > 0}
        <button class="btn" type="button" disabled={busy} onclick={retryFailed}><Icon name="reset" size={18} />{t('lti.grades.retry')}</button>
      {/if}
      <button class="btn primary" type="button" disabled={busy || !canSendGrades(st)} onclick={() => send()}><Icon name="send" size={18} />{t('lti.grades.send')}</button>
    </div>
    <p class="muted">{t('lti.grades.intro', { max: st.max, count: st.questions })}</p>
    {#if error}<p class="error-text" role="alert">{error}</p>{/if}
    <ul class="links">
      {#each links as l (l.id)}
        <li>
          <strong>{l.context_title || l.title || l.platform}</strong>
          <small class="muted">{l.platform}{l.title && l.context_title ? ' · ' + l.title : ''}</small>
          {#if l.can_grade}
            {#if l.gradable}<span class="pill ok">{t('lti.grades.gradable')}</span>
            {:else}<button class="btn sm" type="button" disabled={busy} onclick={() => send(l)}>{t('lti.grades.makeGradable')}</button>{/if}
          {:else}
            <span class="pill">{t('lti.grades.noGradebook')}</span>
          {/if}
          {#if l.roster}<button class="btn sm" type="button" onclick={() => showRoster(l)}><Icon name="users" size={16} />{t('lti.grades.roster')}</button>{/if}
        </li>
      {/each}
    </ul>
    {#if st.counts && Object.keys(st.counts).length}
      <p role="status" class="counts">
        {#each Object.entries(st.counts) as [k, n] (k)}<span class="pill">{t('lti.grades.status.' + k)}: {n}</span> {/each}
      </p>
    {/if}
    {#if learners.length}
      <div class="table-wrap">
        <table class="data">
          <caption class="sr-only">{t('lti.grades.tableCaption')}</caption>
          <thead>
            <tr>
              <th scope="col">{t('lti.grades.learner')}</th>
              {#if links.length > 1}<th scope="col">{t('lti.grades.course')}</th>{/if}
              <th scope="col" class="num">{t('lti.grades.score')}</th>
              <th scope="col" class="num">{t('lti.grades.answered')}</th>
              <th scope="col">{t('admin.status')}</th>
            </tr>
          </thead>
          <tbody>
            {#each learners as l (l.link_id + l.participant)}
              <tr>
                <td>{l.name || l.nickname}{#if l.name && l.nickname}<br /><small class="muted">{l.nickname}</small>{/if}</td>
                {#if links.length > 1}<td>{linkTitle(l.link_id)}</td>{/if}
                <td class="num">{l.score} / {st.max} <small class="muted">({percent(l.score, st.max)} %)</small></td>
                <td class="num">{l.answered}/{st.questions}</td>
                <td>
                  <span class="pill" class:ok={l.status === 'sent'} class:live={l.status === 'failed'}>{t(gradeStatusKey(l))}</span>
                  {#if l.pending_manual}<br /><small>{t('lti.grades.pendingManual', { count: l.pending_manual })}</small>{/if}
                  {#if l.grade.sent_at}<br /><small class="muted">{formatDateTime(l.grade.sent_at, lang())}</small>{/if}
                  {#if gradeReasonKey(l)}<br /><small class:error-text={l.status === 'failed'}>{t(gradeReasonKey(l))}</small>{/if}
                  {#if gradeRetrying(l)}<br /><small class="muted">{t('lti.grades.retrying', { n: l.grade.attempts ?? 0, max: st.max_attempts ?? 0, time: formatDateTime(l.next_at ?? 0, lang()) })}</small>{/if}
                  {#if l.grade.last_error && l.status !== 'sent'}<br /><small class="muted detail">{l.grade.last_error}</small>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <p class="muted">{t('lti.grades.none')}</p>
    {/if}
    {#if rosterError}<p class="error-text" role="alert">{rosterError}</p>{/if}
    {#if roster}
      <div class="table-wrap">
        <table class="data">
          <caption>{t('lti.grades.rosterOf', { course: roster.link.context_title || roster.link.title || roster.link.platform })}</caption>
          <thead><tr><th scope="col">{t('lti.grades.learner')}</th><th scope="col">{t('lti.grades.role')}</th><th scope="col">{t('lti.grades.participated')}</th></tr></thead>
          <tbody>
            {#each roster.entries as m, i (i)}
              <tr>
                <td>{m.name || m.email || t('lti.grades.anonymous')}</td>
                <td>{m.learner ? t('lti.grades.roleLearner') : t('lti.grades.roleStaff')}</td>
                <td>{m.participated ? t('lti.grades.yes') : t('lti.grades.no')}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>
{/if}

<style>
  .lti { margin-bottom: 1rem; }
  .head { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
  h2 { display: flex; gap: 0.4rem; align-items: center; font-size: 1.15rem; margin: 0; }
  .links { list-style: none; padding: 0; margin: 0.6rem 0; display: grid; gap: 0.4rem; }
  .links li { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
  .counts { display: flex; flex-wrap: wrap; gap: 0.3rem; }
  .table-wrap { overflow: auto; margin-top: 0.6rem; }
  .num { text-align: right; white-space: nowrap; }
  .detail { overflow-wrap: anywhere; }
  caption { text-align: left; font-weight: 650; padding: 0.4rem 0; }
</style>
