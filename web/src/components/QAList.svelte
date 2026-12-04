<script lang="ts">
  import { flip } from 'svelte/animate';
  import type { QuestionView } from '../lib/types';
  import Icon from './Icon.svelte';
  import { audienceT, tPresenter } from '../state/audience.svelte';
  import { publicReplies } from '../lib/qa';
  const ta = audienceT();

  let {
    questions,
    myVotes,
    onvote,
    moderate,
    size = 'md',
    max = 100,
    followup = false,
  }: {
    questions: QuestionView[];
    myVotes?: Set<string>;
    onvote?: (id: string, on: boolean) => void;
    moderate?: (id: string, action: string) => void;
    size?: string;
    max?: number;
    /** Show the follow-up status (participants, once the list is published). */
    followup?: boolean;
  } = $props();
</script>

{#if questions.length === 0}
  <p class="empty muted">{ta('part.noQuestions')}</p>
{:else}
  <ul class="qa {size}">
    {#each questions.slice(0, max) as q (q.id)}
      <li animate:flip={{ duration: 500 }} class:answered={q.status === 'answered'} class:pending={q.status === 'pending'} class:hidden={q.status === 'hidden'}>
        {#if onvote}
          {@const on = myVotes?.has(q.id) ?? false}
          <!-- The visible count is part of the accessible name (WCAG 2.5.3). -->
          <button class="vote" class:on type="button" aria-pressed={on} onclick={() => onvote?.(q.id, !on)}>
            <Icon name="thumbs-up" size={20} /><span>{q.votes}</span><span class="sr-only">{on ? ta('part.removeUpvote') : ta('part.upvote')}</span>
          </button>
        {:else}
          <div class="vote static" aria-label="{q.votes} {ta('a11y.votes')}"><Icon name="thumbs-up" size={18} /><span>{q.votes}</span></div>
        {/if}
        <div class="body">
          <p>{q.body}</p>
          <div class="meta">
            {#if q.nickname}<span>{q.nickname}</span>{/if}
            {#if q.status === 'answered'}<span class="pill ok">{ta('part.answeredQ')}</span>{/if}
            {#if q.status === 'pending'}<span class="pill">{ta('present.pending')}</span>{/if}
            {#if followup && q.followup && q.followup !== 'answered'}<span class="pill">{ta('qa.follow.' + q.followup)}</span>{/if}
          </div>
          {#each publicReplies(q.replies) as r (r.id)}
            <!-- Only public answers are shown here, even when the frame holds private notes. -->
            <p class="answer"><span class="sr-only">{ta('qa.publicAnswer')}: </span>{r.body}</p>
          {/each}
          {#if moderate}
            <div class="row mod">
              {#if q.status !== 'visible'}<button class="btn sm" type="button" onclick={() => moderate?.(q.id, 'visible')}>{q.status === 'pending' ? tPresenter('present.approve') : tPresenter('present.show')}</button>{/if}
              {#if q.status !== 'answered'}<button class="btn sm" type="button" onclick={() => moderate?.(q.id, 'answered')}><Icon name="check" size={16} />{tPresenter('present.markAnswered')}</button>{/if}
              {#if q.status !== 'hidden'}<button class="btn sm" type="button" onclick={() => moderate?.(q.id, 'hidden')}><Icon name="eye-off" size={16} />{tPresenter('present.hide')}</button>{/if}
              <button class="btn sm danger icon" type="button" aria-label={tPresenter('present.deleteQuestion')} onclick={() => moderate?.(q.id, 'delete')}><Icon name="trash" size={16} /></button>
            </div>
          {/if}
        </div>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .qa { --fs: 1rem; list-style: none; margin: 0; padding: 0; display: grid; gap: 0.7em; font-size: var(--fs); }
  .qa.lg { --fs: var(--stage-fs, clamp(1rem, 1.8vw, 2rem)); }
  li { display: grid; grid-template-columns: auto 1fr; gap: 0.9em; align-items: start; background: var(--surface); border: 1px solid var(--border); border-radius: var(--radius); padding: 0.8em 1em; box-shadow: var(--shadow); }
  /* Answered questions recede without fading below the contrast minimum. */
  li.answered { box-shadow: none; background: var(--surface-2); }
  li.answered .body > p { color: var(--muted); font-weight: 500; }
  li.pending { border-style: dashed; }
  li.hidden { opacity: 0.45; }
  .vote { display: grid; justify-items: center; gap: 0.1em; min-width: 3.2em; min-height: 3.2em; padding: 0.35em; border-radius: var(--radius-sm); border: 1.5px solid var(--border); background: var(--surface-2); color: var(--text); font: inherit; font-weight: 800; cursor: pointer; }
  .vote.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .vote:not(.static):active { transform: scale(0.94); }
  .vote.static { cursor: default; }
  .body p { margin: 0; font-weight: 600; overflow-wrap: anywhere; white-space: pre-line; }
  .meta { display: flex; gap: 0.6em; color: var(--muted); font-size: 0.85em; margin-top: 0.25em; }
  .mod { margin-top: 0.5em; }
  .answer { margin: 0.45em 0 0; padding: 0.35em 0.7em; border-left: 3px solid var(--primary); background: var(--surface-2); border-radius: var(--radius-sm); font-weight: 500; white-space: pre-line; overflow-wrap: anywhere; }
  .empty { text-align: center; padding: 2em 1em; }
</style>
