<script lang="ts">
  import { flip } from 'svelte/animate';
  import { scale } from 'svelte/transition';
  import Icon from '../Icon.svelte';
  import { t } from '../../lib/i18n.svelte';
  interface Q { id: string; text: string; status: string; upvotes: number }
  let { questions, limit = 8 }: { questions: Q[]; limit?: number } = $props();
  const shown = $derived(questions.filter((q) => q.status === 'approved' || q.status === 'answered').slice(0, limit));
</script>

{#if shown.length === 0}
  <p class="empty">{t('present.no_questions')}</p>
{:else}
  <ol class="qa" aria-live="polite">
    {#each shown as q (q.id)}
      <li animate:flip={{ duration: 600 }} in:scale={{ start: 0.8, duration: 400 }} class:answered={q.status === 'answered'}>
        <span class="votes"><Icon name="thumbs-up" size={22} /> {q.upvotes}</span>
        <span class="text">{q.text}</span>
        {#if q.status === 'answered'}<span class="done"><Icon name="check" size={22} stroke={3} /></span>{/if}
      </li>
    {/each}
  </ol>
{/if}

<style>
  .qa {
    list-style: none;
    padding: 0;
    margin: 0;
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: clamp(8px, 1.6cqh, 18px);
  }
  li {
    display: flex;
    align-items: center;
    gap: clamp(12px, 1.6cqw, 24px);
    background: var(--t-card, rgba(255, 255, 255, 0.1));
    color: var(--t-text, inherit);
    padding: clamp(12px, 1.8cqh, 22px) clamp(14px, 1.6cqw, 26px);
    border-radius: calc(var(--t-radius, 14px) * 0.7);
    font-size: var(--chart-font, clamp(16px, 2.5cqh, 32px));
    font-weight: 600;
  }
  li.answered {
    opacity: 0.5;
  }
  .votes {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 800;
    color: var(--t-primary, inherit);
    min-width: 3.2em;
  }
  .text {
    flex: 1;
    overflow-wrap: anywhere;
  }
  .empty {
    opacity: 0.7;
    font-size: clamp(16px, 2.5cqh, 30px);
    text-align: center;
  }
</style>
