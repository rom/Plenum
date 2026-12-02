<script lang="ts">
  import { flip } from 'svelte/animate';
  import Icon from '../Icon.svelte';
  import VoteText from './VoteText.svelte';
  import { t } from '../../lib/i18n.svelte';
  let { questions, upvoted, allowUpvotes = true, max = 280, busy = false, onask, onupvote }: {
    questions: { id: string; text: string; upvotes: number; status: string }[]; upvoted: Record<string, boolean>; allowUpvotes?: boolean; max?: number; busy?: boolean;
    onask: (text: string) => void; onupvote: (id: string) => void;
  } = $props();
</script>

<VoteText {max} {busy} placeholder={t('aud.ask_placeholder')} onsubmit={onask} />
<p class="anon"><Icon name="shield" size={14} /> {t('aud.anonymous')}</p>
<ul class="qs">
  {#each questions as q (q.id)}
    <li animate:flip={{ duration: 300 }} class:answered={q.status === 'answered'}>
      <span class="txt">{q.text}</span>
      {#if allowUpvotes}
        <button class="up" class:on={upvoted[q.id]} aria-pressed={!!upvoted[q.id]} disabled={upvoted[q.id] || q.status === 'answered'} onclick={() => onupvote(q.id)} aria-label="{upvoted[q.id] ? t('aud.upvoted') : t('aud.upvote')}: {q.text}">
          <Icon name="thumbs-up" size={18} /> {q.upvotes}
        </button>
      {/if}
    </li>
  {/each}
</ul>

<style>
  .anon { display: flex; align-items: center; gap: 6px; font-size: 13px; color: var(--p-muted); margin: 8px 0 16px; }
  .qs { list-style: none; padding: 0; margin: 0; display: flex; flex-direction: column; gap: 8px; }
  li { display: flex; align-items: center; gap: 10px; padding: 12px 14px; border-radius: 14px; background: var(--p-card); border: 1px solid var(--p-line); }
  li.answered { opacity: 0.55; }
  .txt { flex: 1; overflow-wrap: anywhere; }
  .up {
    display: inline-flex; align-items: center; gap: 6px; min-height: 44px; min-width: 64px; justify-content: center; padding: 0 12px;
    border-radius: 999px; border: 2px solid var(--p-line); background: transparent; color: var(--p-text); font: 700 15px var(--font); cursor: pointer;
  }
  .up.on { background: var(--t-primary); border-color: var(--t-primary); color: var(--t-on-primary); }
</style>
