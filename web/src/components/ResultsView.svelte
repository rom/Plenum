<script lang="ts">
  import type { Results, Slide } from '../lib/types';
  import ChoiceChart from './ChoiceChart.svelte';
  import WordCloud from './WordCloud.svelte';
  import ScaleResults from './ScaleResults.svelte';
  import RankingResults from './RankingResults.svelte';
  import OpenTextWall from './OpenTextWall.svelte';
  import Leaderboard from './Leaderboard.svelte';

  let {
    slide,
    results,
    size = 'md',
    lang = 'en',
    revealed = false,
    onword,
    moderate,
    audience = true,
  }: {
    slide: Slide;
    results: Results | undefined;
    size?: 'sm' | 'md' | 'lg';
    lang?: string;
    revealed?: boolean;
    onword?: (w: string) => void;
    moderate?: (id: string, status: string) => void;
    audience?: boolean;
  } = $props();

  const entries = $derived((results?.entries ?? []).filter((e) => !audience || !e.status || e.status === 'visible'));
</script>

{#if results}
  {#if (slide.type === 'multiple_choice' || slide.type === 'quiz') && results.options}
    <ChoiceChart options={results.options} chart={slide.type === 'quiz' ? 'bars' : slide.chart || 'bars'} {size} {lang} showCorrect={slide.type === 'quiz' && revealed} />
  {:else if slide.type === 'word_cloud'}
    <WordCloud words={results.words ?? []} {onword} maxFont={size === 'sm' ? 40 : undefined} />
  {:else if slide.type === 'scale' && results.statements}
    <ScaleResults statements={results.statements} min={slide.scale_min} max={slide.scale_max} minLabel={slide.min_label} maxLabel={slide.max_label} {lang} {size} />
  {:else if slide.type === 'ranking' && results.ranking}
    <RankingResults ranking={results.ranking} {lang} {size} />
  {:else if slide.type === 'open_text'}
    <OpenTextWall {entries} layout={slide.layout || 'cards'} {size} {moderate} max={size === 'sm' ? 6 : 60} />
  {:else if slide.type === 'leaderboard'}
    <Leaderboard entries={results.leaderboard ?? []} {lang} {size} celebrate={size === 'lg'} />
  {/if}
{/if}
