<script lang="ts">
  // AI summaries of open answers and Q&A, and follow-up suggestions. Only
  // rendered when the server reports AI enabled. Every result is labelled
  // as AI-generated (or as the built-in fallback) and rendered as text.
  import { api } from '../lib/api';
  import { aiFollowUps, aiStatus, aiSummary, metaKey, optionLabels, type AIFollowUps, type AIStatus, type AISummary } from '../lib/ai';
  import { typeIcon } from '../lib/slides';
  import { errorText } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let { id, optOut = false }: { id: string; optOut?: boolean } = $props();

  let status = $state<AIStatus | null>(null);
  aiStatus(api).then((s) => (status = s));

  let summary = $state<AISummary | null>(null);
  let follow = $state<AIFollowUps | null>(null);
  let busy = $state<'' | 'summary' | 'followups'>('');
  let error = $state('');
  const uid = 'ai-' + Math.random().toString(36).slice(2, 9);

  async function run(kind: 'summary' | 'followups') {
    busy = kind;
    error = '';
    try {
      if (kind === 'summary') summary = await aiSummary(api, id);
      else follow = await aiFollowUps(api, id);
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = '';
    }
  }
</script>

{#if status?.enabled}
  <section class="ai card" aria-labelledby={uid} aria-busy={busy !== ''}>
    <h2 id={uid}><Icon name="sparkles" size={18} /> {t('ai.title')}</h2>
    <p class="muted small">{t('ai.residency', { residency: status.residency.join(', ') })}</p>
    {#if optOut}
      <p class="muted">{t('ai.optedOut')}</p>
    {:else}
      <div class="row">
        <button class="btn sm" disabled={busy !== ''} onclick={() => run('summary')}><Icon name="list" size={16} />{t('ai.summarize')}</button>
        <button class="btn sm" disabled={busy !== ''} onclick={() => run('followups')}><Icon name="question" size={16} />{t('ai.followUps')}</button>
      </div>
    {/if}
    <p class="live" role="status" aria-live="polite">{#if busy}<span class="spinner" aria-hidden="true"></span> {t('ai.working')}{/if}</p>
    {#if error}<p class="error-text" role="alert">{error}</p>{/if}

    {#if summary}
      <div class="result">
        <h3>{t('ai.summaryTitle')}</h3>
        <p class="note" class:gen={summary.ai.source === 'ai'}><Icon name={summary.ai.source === 'ai' ? 'sparkles' : 'shield'} size={14} />{t(metaKey(summary.ai), { residency: summary.ai.residency ?? '' })}</p>
        {#if summary.overview}<p><strong>{t('ai.overview')}:</strong> {summary.overview}</p>{/if}
        {#if summary.themes.length}
          <ul class="themes">
            {#each summary.themes as th, i (i)}
              <li>
                <div class="head"><strong>{th.title}</strong>{#if th.count}<span class="pill">{t('results.themeCount', { count: th.count })}</span>{/if}</div>
                {#if th.summary}<p>{th.summary}</p>{/if}
                {#each th.quotes as q, j (j)}<blockquote>“{q}”</blockquote>{/each}
              </li>
            {/each}
          </ul>
        {:else}
          <p class="muted">{t('ai.none')}</p>
        {/if}
      </div>
    {/if}

    {#if follow}
      <div class="result">
        <h3>{t('ai.followUpsTitle')}</h3>
        <p class="note" class:gen={follow.ai.source === 'ai'}><Icon name={follow.ai.source === 'ai' ? 'sparkles' : 'shield'} size={14} />{t(metaKey(follow.ai), { residency: follow.ai.residency ?? '' })}</p>
        {#if follow.suggestions.length}
          <ol class="follow">
            {#each follow.suggestions as s, i (i)}
              <li>
                <div class="head"><Icon name={typeIcon[s.slide.type] ?? 'question'} size={16} /><strong>{s.slide.title}</strong><span class="pill">{t('type.' + s.slide.type)}</span></div>
                {#if optionLabels(s.slide).length}<p class="opts">{optionLabels(s.slide).join(' · ')}</p>{/if}
                {#if s.rationale}<p class="muted small">{s.rationale}</p>{/if}
              </li>
            {/each}
          </ol>
        {:else}
          <p class="muted">{t('ai.none')}</p>
        {/if}
      </div>
    {/if}
  </section>
{/if}

<style>
  .ai { margin-bottom: 1rem; }
  h2 { font-size: 1.1rem; display: flex; gap: 0.4rem; align-items: center; margin: 0 0 0.2rem; }
  h3 { font-size: 1rem; margin: 0.75rem 0 0.25rem; }
  .small { font-size: 0.88rem; }
  .row { display: flex; gap: 0.5rem; flex-wrap: wrap; margin-top: 0.5rem; }
  .row .btn { min-height: 44px; }
  .live { min-height: 1.5em; margin: 0.4rem 0 0; display: flex; gap: 0.4rem; align-items: center; }
  .note { display: flex; gap: 0.35rem; align-items: center; font-size: 0.88rem; font-weight: 700; margin: 0 0 0.5rem; color: var(--muted); }
  .note.gen { color: var(--text); }
  ul, ol { margin: 0; padding: 0; display: grid; gap: 0.5rem; }
  ul { list-style: none; }
  ol { padding-left: 1.4rem; }
  .themes > li { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.5rem 0.75rem; }
  .head { display: flex; gap: 0.5rem; align-items: center; flex-wrap: wrap; }
  .themes p, .follow p { margin: 0.25rem 0 0; overflow-wrap: anywhere; }
  blockquote { margin: 0.3rem 0 0; padding-left: 0.6rem; border-left: 3px solid var(--border); font-style: italic; overflow-wrap: anywhere; }
  .opts { font-size: 0.92rem; }
</style>
