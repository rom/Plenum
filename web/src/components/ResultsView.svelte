<script lang="ts">
  import type { Results, Slide } from '../lib/types';
  import ChoiceChart from './ChoiceChart.svelte';
  import WordCloud from './WordCloud.svelte';
  import ScaleResults from './ScaleResults.svelte';
  import RankingResults from './RankingResults.svelte';
  import OpenTextWall from './OpenTextWall.svelte';
  import Leaderboard from './Leaderboard.svelte';
  import PointsResults from './PointsResults.svelte';
  import NumberResults from './NumberResults.svelte';
  import MatrixResults from './MatrixResults.svelte';
  import PinResults from './PinResults.svelte';
  import FormResults from './FormResults.svelte';
  import ImageChoiceResults from './ImageChoiceResults.svelte';
  import SliderResults from './SliderResults.svelte';
  import QuestionResults from './QuestionResults.svelte';
  import ExerciseResults from './ExerciseResults.svelte';
  import ConfidenceResults from './ConfidenceResults.svelte';
  import PuzzleResults from './PuzzleResults.svelte';
  import { isPuzzle } from '../lib/puzzles';
  import { audienceT } from '../state/audience.svelte';
  const ta = audienceT();

  let {
    slide,
    results,
    size = 'md',
    lang = 'en',
    revealed = false,
    onword,
    moderate,
    audience = true,
    myTeam = '',
    controls = true,
    offset = 0,
    onpick,
    picked = '',
  }: {
    slide: Slide;
    results: Results | undefined;
    size?: 'sm' | 'md' | 'lg';
    lang?: string;
    revealed?: boolean;
    onword?: (w: string) => void;
    moderate?: (id: string, status: string) => void;
    audience?: boolean;
    myTeam?: string;
    /** Viewing options (e.g. "Show as a table"); off on the audience's big screen. */
    controls?: boolean;
    /** Reply lists: the first reply shown and zooming (big screen, see lib/replynav.ts). */
    offset?: number;
    onpick?: (id: string, el: HTMLElement) => void;
    picked?: string;
  } = $props();

  const entries = $derived((results?.entries ?? []).filter((e) => !audience || !e.status || e.status === 'visible'));
</script>

{#if results}
  {#if (slide.type === 'multiple_choice' || slide.type === 'quiz' || slide.type === 'yes_no') && results.options}
    <ChoiceChart options={results.options} chart={slide.type === 'quiz' ? 'bars' : slide.chart || (slide.type === 'yes_no' ? 'columns' : 'bars')} {size} {lang} showCorrect={slide.type === 'quiz' && revealed} />
  {:else if slide.type === 'nps' || slide.type === 'fill_blanks' || slide.type === 'categorize' || slide.type === 'quiz'}
    <QuestionResults {slide} {results} {size} {lang} {revealed} />
  {:else if slide.type === 'image_choice' && results.options}
    <ImageChoiceResults options={results.options} chart={slide.chart === 'columns' ? 'columns' : 'bars'} {size} {lang} />
  {:else if slide.type === 'slider' && results.number}
    <SliderResults result={results.number} min={slide.min_value} max={slide.max_value} unit={slide.unit} step={slide.step} minLabel={slide.min_label} maxLabel={slide.max_label} {lang} {size} showCorrect={revealed} />
  {:else if slide.type === 'word_cloud'}
    <WordCloud words={results.words ?? []} {onword} maxFont={size === 'sm' ? 40 : undefined} layout={slide.cloud_layout ?? ''} seed={slide.id} />
  {:else if slide.type === 'scale' && results.statements}
    <ScaleResults statements={results.statements} min={slide.scale_min} max={slide.scale_max} minLabel={slide.min_label} maxLabel={slide.max_label} {lang} {size} />
  {:else if slide.type === 'ranking' && results.ranking}
    <RankingResults ranking={results.ranking} {lang} {size} />
  {:else if slide.type === 'open_text'}
    <OpenTextWall {entries} layout={slide.layout || 'cards'} {size} {moderate} max={size === 'sm' ? 6 : 60} {offset} {onpick} {picked} />
  {:else if slide.type === 'leaderboard'}
    <Leaderboard entries={results.leaderboard ?? []} teams={results.teams} {myTeam} {lang} {size} celebrate={size === 'lg'} />
  {:else if slide.type === 'points' && results.points}
    <PointsResults points={results.points} budget={slide.budget} {lang} {size} />
  {:else if slide.type === 'number' && results.number}
    <NumberResults result={results.number} unit={slide.unit} step={slide.step} {lang} {size} showCorrect={revealed} />
  {:else if slide.type === 'matrix' && results.matrix}
    <MatrixResults items={results.matrix} plane={results.plane} {slide} {lang} {size} {controls} />
  {:else if slide.type === 'quadrant_notes' || slide.type === 'prediction' || slide.type === 'before_after' || slide.type === 'best_worst' || slide.type === 'pairwise'}
    <ExerciseResults {slide} {results} {entries} {size} {lang} {moderate} {offset} {onpick} {picked} />
  {:else if slide.type === 'pin'}
    <PinResults pins={results.pins} heat={results.heat} image={slide.image} alt={slide.title} {size} />
  {:else if slide.type === 'form' && results.fields}
    <FormResults fields={results.fields} respondents={results.respondents} moderated={results.moderated} {audience} {lang} {size} />
  {:else if isPuzzle(slide.type) && results.puzzle}
    <PuzzleResults {slide} result={results.puzzle} {size} {lang} />
  {/if}
  {#if results.confidence && results.confidence.rated > 0 && size !== 'sm'}
    <ConfidenceResults result={results.confidence} options={results.options} {size} {lang} />
  {/if}
  {#if slide.type === 'quiz' && revealed && slide.explanation}
    <aside class="explanation" class:lg={size === 'lg'}><strong>{ta('quiz.explanation')}</strong> {slide.explanation}</aside>
  {/if}
{/if}

<style>
  .explanation { margin-top: 0.8em; padding: 0.6em 0.9em; border-inline-start: 4px solid var(--primary); background: var(--primary-soft); border-radius: var(--radius-sm); white-space: pre-wrap; overflow-wrap: anywhere; }
  .explanation.lg { font-size: var(--stage-fs, clamp(1rem, 1.6vw, 1.6rem)); }
</style>
