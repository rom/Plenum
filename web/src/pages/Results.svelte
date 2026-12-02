<script lang="ts">
  import { onMount } from 'svelte';
  import Icon from '../components/Icon.svelte';
  import SlideView from '../components/SlideView.svelte';
  import { api, ApiError } from '../lib/api';
  import { navigate, link } from '../lib/router.svelte';
  import { t, fmtDate } from '../lib/i18n.svelte';
  import { toast } from '../lib/toast.svelte';

  let { id }: { id: string } = $props();
  let data: any = $state(null);
  let theme: any = $state(null);
  let busy = $state(false);

  onMount(async () => {
    try {
      data = await api.get(`/api/v1/sessions/${id}/results`);
      const p = await api.get('/api/v1/presentations/' + data.session.presentation_id).catch(() => null);
      if (p) {
        const th = await api.get('/api/v1/themes').catch(() => []);
        theme = th.find((x: any) => x.id === p.theme_id)?.config || null;
      }
    } catch (e) {
      toast((e as ApiError).message, 'error');
    }
  });

  async function toSlides() {
    busy = true;
    try {
      const p = await api.post(`/api/v1/sessions/${id}/to-slides`);
      navigate('/app/edit/' + p.id);
    } catch (e) {
      toast((e as ApiError).message, 'error');
    } finally {
      busy = false;
    }
  }
  async function del() {
    if (!confirm(t('common.confirm_delete', { name: data.session.title }))) return;
    await api.del('/api/v1/sessions/' + id).then(() => navigate('/app/sessions')).catch((e: ApiError) => toast(e.message, 'error'));
  }
</script>

<svelte:head><title>{t('results.title')} · Plenum</title></svelte:head>
{#if data}
  <header class="head">
    <div>
      <h1>{data.session.title}</h1>
      <p class="muted">
        {t('results.started')} {fmtDate(data.session.started_at)}
        {#if data.session.ended_at} · {t('results.ended')} {fmtDate(data.session.ended_at)}{:else} · <span class="badge live">{t('results.active')}</span>{/if}
        · {data.participants} {t('results.participants').toLowerCase()} · {t('home.code_label')} {data.session.code}
      </p>
    </div>
    <div class="row wrap">
      {#if data.session.status === 'active'}<a class="btn primary" href="/app/present/{id}" use:link><Icon name="play" size={16} /> {t('dash.present')}</a>{/if}
      <a class="btn" href="/api/v1/sessions/{id}/export?format=xlsx" download><Icon name="download" size={16} /> {t('results.export_xlsx')}</a>
      <a class="btn" href="/api/v1/sessions/{id}/export?format=csv" download><Icon name="download" size={16} /> {t('results.export_csv')}</a>
      <a class="btn" href="/api/v1/sessions/{id}/export?format=csv&kind=summary" download><Icon name="download" size={16} /> {t('results.export_summary')}</a>
      <button class="btn" onclick={toSlides} disabled={busy}><Icon name="sparkles" size={16} /> {t('results.to_slides')}</button>
      <button class="btn ghost danger" onclick={del}><Icon name="trash" size={16} /> {t('results.delete_session')}</button>
    </div>
  </header>
  <ol class="slides">
    {#each data.slides.filter((s: any) => s.slide.type !== 'content') as s, i (s.slide.id)}
      <li class="card">
        <div class="meta">
          <span class="badge">{i + 1} · {t('type.' + s.slide.type)}</span>
          {#if s.results?.respondents !== undefined && s.slide.type !== 'leaderboard'}<span class="muted">{t('results.participants')}: {s.results.respondents}</span>{/if}
          {#if s.slide.type === 'quiz'}<span class="muted">{t('results.correct_n', { n: s.results.correct_n || 0 })}</span>{/if}
        </div>
        <div class="view">
          <SlideView slide={{ id: s.slide.id, type: s.slide.type, config: s.slide.config }} results={s.results} {theme} questions={(s.questions || []).map((q: any) => ({ ...q, status: q.status === 'pending' ? 'approved' : q.status }))} leaderboard={s.results?.leaderboard || []} showCorrect={true} mode="preview" showJoinBar={false} />
        </div>
      </li>
    {/each}
  </ol>
{:else}
  <p class="muted">{t('common.loading')}</p>
{/if}

<style>
  .head { display: flex; justify-content: space-between; align-items: flex-end; gap: 16px; flex-wrap: wrap; margin-bottom: 22px; }
  .head h1 { margin: 0; }
  .head p { margin: 4px 0 0; }
  .slides { list-style: none; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 520px), 1fr)); gap: 18px; }
  .slides li { padding: 12px; }
  .meta { display: flex; gap: 12px; align-items: center; margin-bottom: 10px; font-size: 14px; }
  .view { border-radius: 10px; overflow: hidden; }
</style>
