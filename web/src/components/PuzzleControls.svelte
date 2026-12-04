<script lang="ts">
  import type { PuzzleResult, Slide } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // Presenter controls of a puzzle slide: reveal the whole crossword, word
  // search, jigsaw picture, sudoku or nonogram (and hide it again), or call bingo terms one
  // at a time, chosen or at random, and take a call back.
  let { slide, result, act }: { slide: Slide; result?: PuzzleResult; act: (action: string, extra?: Record<string, unknown>) => unknown } = $props();

  const called = $derived(result?.called ?? []);
  const left = $derived((slide.options ?? []).filter((o) => !called.includes(o.id)));
  const label = (id: string) => (slide.options ?? []).find((o) => o.id === id)?.label ?? id;
  let pick = $state('');
  function call() {
    act('bingo_call', pick ? { target: pick } : {});
    pick = '';
  }
</script>

{#if slide.type === 'crossword' || slide.type === 'word_search' || slide.type === 'jigsaw' || slide.type === 'sudoku' || slide.type === 'nonogram'}
  <button class="btn" class:on={!!result?.revealed} aria-pressed={!!result?.revealed} onclick={() => act('puzzle_reveal', { status: result?.revealed ? 'off' : 'on' })}>
    <Icon name={result?.revealed ? 'eye-off' : 'sparkles'} />{result?.revealed ? t('puzzle.hideSolution') : t('puzzle.reveal')}
  </button>
{:else if slide.type === 'bingo' && (slide.bingo_mode ?? 'classic') === 'classic'}
  <div class="call" role="group" aria-label={t('bingo.callTerms')}>
    <label class="sr-only" for="bingo-pick">{t('bingo.callWhich')}</label>
    <select id="bingo-pick" bind:value={pick} disabled={left.length === 0}>
      <option value="">{t('bingo.callRandom')}</option>
      {#each left as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
    </select>
    <button class="btn primary" disabled={left.length === 0} onclick={call}><Icon name="send" />{t('bingo.call')}</button>
    {#if called.length}
      <button class="btn" onclick={() => act('bingo_uncall', { target: called[called.length - 1] })} title={t('bingo.uncallLabel', { term: label(called[called.length - 1]) })}>
        <Icon name="undo" />{t('bingo.uncall')}
      </button>
    {/if}
    <span class="muted" aria-live="polite">{t('bingo.calledOf', { count: called.length, total: (slide.options ?? []).length })}</span>
  </div>
{/if}

<style>
  .call { display: flex; flex-wrap: wrap; gap: 0.4rem; align-items: center; }
  .call select { max-width: 14rem; }
  .muted { color: var(--muted); font-size: 0.9rem; }
  .btn.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
</style>
