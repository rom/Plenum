<script lang="ts">
  import { art } from '../lib/artimg';
  import { untrack } from 'svelte';
  import type { Answer, Slide } from '../lib/types';
  import { charCount } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  import PointsInput from './PointsInput.svelte';
  import NumberInput from './NumberInput.svelte';
  import MatrixInput from './MatrixInput.svelte';
  import PinInput from './PinInput.svelte';
  import FormInput from './FormInput.svelte';
  import ImageChoiceInput from './ImageChoiceInput.svelte';
  import SliderInput from './SliderInput.svelte';
  import NPSInput from './NPSInput.svelte';
  import FillBlanksInput from './FillBlanksInput.svelte';
  import CategorizeInput from './CategorizeInput.svelte';
  import OrderInput from './OrderInput.svelte';
  import QuadrantNotesInput from './QuadrantNotesInput.svelte';
  import PredictionInput from './PredictionInput.svelte';
  import BeforeAfterInput from './BeforeAfterInput.svelte';
  import BestWorstInput from './BestWorstInput.svelte';
  import PairwiseInput from './PairwiseInput.svelte';
  import CrosswordInput from './CrosswordInput.svelte';
  import BingoInput from './BingoInput.svelte';
  import JigsawInput from './JigsawInput.svelte';
  import SudokuInput from './SudokuInput.svelte';
  import NonogramInput from './NonogramInput.svelte';
  import WordSearchInput from './WordSearchInput.svelte';
  import { optionsFor } from '../lib/slides';
  import { CONFIDENCE_LEVELS, confidenceAllowed } from '../lib/exercises';
  const ta = audienceT();

  let {
    slide,
    previous,
    remaining,
    lang = 'en',
    busy = false,
    disabled = false,
    participant = '',
    onsubmit,
  }: {
    slide: Slide;
    previous?: Answer;
    remaining?: number;
    lang?: string;
    busy?: boolean;
    disabled?: boolean;
    /** Seeds per-participant option shuffling. */
    participant?: string;
    onsubmit: (a: Answer) => void;
  } = $props();

  // The optional confidence rating travels with the answer.
  const askConfidence = $derived(!!slide.confidence && confidenceAllowed(slide));
  // svelte-ignore state_referenced_locally
  let confidence = $state(previous?.confidence ?? 0);
  const submit = (a: Answer) => onsubmit(askConfidence && confidence ? { ...a, confidence } : a);

  const kind = $derived(slide.type === 'quiz' ? (slide.quiz_kind ?? '') : '');
  const choiceLike = $derived(slide.type === 'multiple_choice' || slide.type === 'yes_no' || (slide.type === 'quiz' && (kind === '' || kind === 'true_false')));
  const typed = $derived(slide.type === 'quiz' && (kind === 'type_answer' || kind === 'graded'));
  // Canonical positions keep a quiz option's colour and shape when shuffled.
  const canon = $derived(new Map((slide.options ?? []).map((o, i) => [o.id, i])));
  const opts = $derived(optionsFor(slide, slide.options ?? [], participant));
  const multi = $derived(slide.type === 'multiple_choice' && !!slide.multi_select && (slide.max_choices ?? 2) > 1);
  // Local selections start from the previous answer so changing is easy.
  let chosen = $state<string[]>([]);
  let text = $state('');
  let scores = $state<Record<string, number>>({});
  let order = $state<string[]>([]);
  // Keyed on the *value* of the previous answer: new live frames recreate
  // the slide/answer objects and must not wipe what the user is doing.
  const prevKey = $derived(JSON.stringify(previous ?? null));
  $effect.pre(() => {
    void prevKey;
    untrack(() => reset());
  });
  function reset() {
    chosen = previous?.choices ? [...previous.choices] : [];
    scores = previous?.scores ? { ...previous.scores } : {};
    order = previous?.order ? [...previous.order] : [];
    text = '';
  }

  const maxLen = $derived(slide.max_length ?? (slide.type === 'word_cloud' ? 25 : typed ? (kind === 'graded' ? 500 : 100) : 280));
  const left = $derived(maxLen - charCount(text));
  const quizColors = ['#E03131', '#1971C2', '#E8A500', '#2F9E44', '#7048E8', '#0C8599', '#D6336C', '#495057'];
  const shapes = ['▲', '◆', '●', '■', '★', '⬟', '⬢', '✚'];

  function pick(id: string) {
    if (disabled || busy) return;
    if (!multi) {
      submit({ choices: [id] });
      return;
    }
    if (chosen.includes(id)) chosen = chosen.filter((c) => c !== id);
    else if (chosen.length < (slide.max_choices ?? opts.length)) chosen = [...chosen, id];
  }

  function submitText(e: SubmitEvent) {
    e.preventDefault();
    const v = text.trim();
    if (!v || left < 0) return;
    onsubmit(slide.type === 'word_cloud' ? { words: [v] } : { text: v });
  }

  function rankTap(id: string) {
    if (disabled) return;
    order = order.includes(id) ? order.filter((x) => x !== id) : [...order, id];
  }
  function rankMove(i: number, d: number) {
    const j = i + d;
    if (j < 0 || j >= order.length) return;
    const o = [...order];
    [o[i], o[j]] = [o[j], o[i]];
    order = o;
  }
  const label = (id: string) => opts.find((o) => o.id === id)?.label ?? '';
  const range = $derived(Array.from({ length: (slide.scale_max ?? 5) - (slide.scale_min ?? 1) + 1 }, (_, i) => (slide.scale_min ?? 1) + i));
</script>

{#if askConfidence}
  <fieldset class="conf">
    <legend>{ta('confidence.question')} <small class="muted">({ta('common.optional')})</small></legend>
    <div class="levels">
      {#each CONFIDENCE_LEVELS as c (c)}
        <label class="lvl" class:sel={confidence === c}>
          <input type="radio" name="conf-{slide.id}" value={c} checked={confidence === c} onchange={() => (confidence = c)} {disabled} />
          <span>{ta('confidence.level.' + c)}</span>
        </label>
      {/each}
    </div>
    <small class="muted">{ta('confidence.before')}</small>
  </fieldset>
{/if}

{#if choiceLike}
  <div class="choices" class:quiz={slide.type === 'quiz'} class:yesno={slide.type === 'yes_no'} role="group" aria-label={slide.title}>
    {#if multi}<p class="hint">{ta('part.chooseUpTo', { count: slide.max_choices ?? opts.length })}</p>{/if}
    {#each opts as o (o.id)}
      {@const i = canon.get(o.id) ?? 0}
      <button
        type="button"
        class="choice"
        class:sel={chosen.includes(o.id) || (!multi && previous?.choices?.includes(o.id))}
        style:--qc={slide.type === 'quiz' ? quizColors[i % 8] : undefined}
        aria-pressed={multi ? chosen.includes(o.id) : undefined}
        disabled={disabled || busy}
        onclick={() => pick(o.id)}
      >
        {#if slide.type === 'quiz'}<span class="shape" aria-hidden="true">{shapes[i % 8]}</span>{/if}
        {#if o.image}<img use:art={o.image} alt="" />{/if}
        <span class="lbl">{o.label}</span>
        {#if multi}<span class="box" aria-hidden="true">{#if chosen.includes(o.id)}<Icon name="check" size={18} />{/if}</span>{/if}
      </button>
    {/each}
    {#if multi}
      <button class="btn primary xl" type="button" disabled={chosen.length === 0 || busy || disabled} onclick={() => submit({ choices: chosen })}>
        {busy ? ta('part.sending') : ta('part.submit')}
      </button>
    {/if}
  </div>
{:else if typed}
  <form class="textform" onsubmit={submitText}>
    <label class="hint" for="ans">{ta(kind === 'graded' ? 'part.gradedHint' : 'part.typeAnswerHint')}</label>
    {#if kind === 'graded'}
      <textarea id="ans" class="big-input" bind:value={text} rows="4" disabled={disabled}></textarea>
    {:else}
      <input id="ans" class="big-input" bind:value={text} maxlength={maxLen + 5} autocomplete="off" autocapitalize="off" spellcheck="false" enterkeyhint="send" disabled={disabled} />
    {/if}
    <div class="meta">
      <span class:over={left < 0} aria-live="polite">{ta('part.charsLeft', { count: left })}</span>
      {#if previous?.text}<span>{ta('part.yourAnswer', { answer: previous.text })}</span>{/if}
    </div>
    <button class="btn primary xl" type="submit" disabled={!text.trim() || left < 0 || busy || disabled}><Icon name="send" />{busy ? ta('part.sending') : ta('part.submit')}</button>
  </form>
{:else if slide.type === 'quiz' && kind === 'pin'}
  <PinInput {slide} {previous} {busy} {disabled} {onsubmit} quiz />
{:else if slide.type === 'quiz' && kind === 'number'}
  <NumberInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'quiz' && kind === 'order'}
  <OrderInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'quiz' && kind === 'match'}
  <CategorizeInput {slide} {previous} {busy} {disabled} {onsubmit} targets={slide.right ?? (slide.options ?? []).map((o) => ({ id: o.id, label: o.match ?? '', image: o.match_image, alt: o.match_alt }))} matching />
{:else if slide.type === 'categorize' || (slide.type === 'quiz' && kind === 'categorize')}
  <CategorizeInput {slide} {previous} {busy} {disabled} {onsubmit} targets={slide.categories ?? []} />
{:else if slide.type === 'nps'}
  <NPSInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'fill_blanks'}
  <FillBlanksInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'word_cloud' || slide.type === 'open_text'}
  <form class="textform" onsubmit={submitText}>
    {#if slide.type === 'word_cloud'}
      <label class="sr-only" for="ans">{ta('part.addWord')}</label>
      <input id="ans" class="big-input" bind:value={text} maxlength={maxLen + 5} autocomplete="off" enterkeyhint="send" placeholder={ta('part.wordPlaceholder')} disabled={disabled} />
    {:else}
      <label class="sr-only" for="ans">{ta('part.typeAnswer')}</label>
      <textarea id="ans" class="big-input" bind:value={text} rows="4" placeholder={ta('part.typeAnswer')} disabled={disabled}></textarea>
    {/if}
    <div class="meta">
      <span class:over={left < 0} aria-live="polite">{ta('part.charsLeft', { count: left })}</span>
      {#if remaining !== undefined}<span>{ta(slide.type === 'word_cloud' ? 'part.wordsLeft' : 'part.answersLeft', { count: remaining })}</span>{/if}
    </div>
    <button class="btn primary xl" type="submit" disabled={!text.trim() || left < 0 || busy || disabled}><Icon name="send" />{busy ? ta('part.sending') : ta('part.submit')}</button>
  </form>
{:else if slide.type === 'scale'}
  <div class="scale">
    <p class="hint">{ta('part.scaleHint')}</p>
    {#each opts as st (st.id)}
      <fieldset>
        <legend>{st.label}</legend>
        <div class="vals" style:--n={range.length}>
          {#each range as v (v)}
            <label class="val" class:sel={scores[st.id] === v}>
              <input type="radio" name="sc-{st.id}" value={v} checked={scores[st.id] === v} onchange={() => (scores = { ...scores, [st.id]: v })} {disabled} />
              <span>{v}</span>
            </label>
          {/each}
        </div>
        <div class="ends" aria-hidden="true"><span>{slide.min_label}</span><span>{slide.max_label}</span></div>
      </fieldset>
    {/each}
    <button class="btn primary xl" type="button" disabled={Object.keys(scores).length === 0 || busy || disabled} onclick={() => onsubmit({ scores })}>{busy ? ta('part.sending') : ta('part.submit')}</button>
  </div>
{:else if slide.type === 'ranking'}
  <div class="ranking">
    <p class="hint">{ta('part.rankHint')}</p>
    {#if order.length}
      <ol class="ranked">
        {#each order as id, i (id)}
          <li>
            <span class="n">{i + 1}</span><span class="lbl">{label(id)}</span>
            <button class="btn sm icon ghost" type="button" aria-label={ta('part.rankMoveUp', { item: label(id) })} disabled={i === 0} onclick={() => rankMove(i, -1)}><Icon name="chevron-up" size={18} /></button>
            <button class="btn sm icon ghost" type="button" aria-label={ta('part.rankMoveDown', { item: label(id) })} disabled={i === order.length - 1} onclick={() => rankMove(i, 1)}><Icon name="chevron-down" size={18} /></button>
            <button class="btn sm icon ghost" type="button" aria-label="{ta('editor.remove')} {label(id)}" onclick={() => rankTap(id)}><Icon name="x" size={18} /></button>
          </li>
        {/each}
      </ol>
    {/if}
    <div class="pool">
      {#each opts.filter((o) => !order.includes(o.id)) as o (o.id)}
        <button type="button" class="choice" onclick={() => rankTap(o.id)} {disabled}><Icon name="plus" size={18} /><span class="lbl">{o.label}</span></button>
      {/each}
    </div>
    <div class="row">
      {#if order.length}<button class="btn" type="button" onclick={() => (order = [])}>{ta('part.rankReset')}</button>{/if}
      <button class="btn primary big spacer" type="button" disabled={order.length === 0 || busy || disabled} onclick={() => onsubmit({ order })}>{busy ? ta('part.sending') : ta('part.submit')}</button>
    </div>
  </div>
{:else if slide.type === 'points'}
  <PointsInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'number'}
  <NumberInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'image_choice'}
  <ImageChoiceInput {slide} {previous} {busy} {disabled} {participant} onsubmit={submit} />
{:else if slide.type === 'slider'}
  <SliderInput {slide} {previous} {busy} {disabled} {lang} {onsubmit} />
{:else if slide.type === 'matrix'}
  <MatrixInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'pin'}
  <PinInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'form'}
  <FormInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'quadrant_notes'}
  <QuadrantNotesInput {slide} {remaining} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'prediction'}
  <PredictionInput {slide} {previous} {remaining} {lang} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'before_after'}
  <BeforeAfterInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'best_worst'}
  <BestWorstInput {slide} {previous} {participant} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'pairwise'}
  <PairwiseInput {slide} {previous} {participant} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'crossword'}
  <CrosswordInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'bingo'}
  <BingoInput {slide} {previous} {participant} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'word_search'}
  <WordSearchInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'jigsaw'}
  <JigsawInput {slide} {previous} {participant} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'sudoku'}
  <SudokuInput {slide} {previous} {busy} {disabled} {onsubmit} />
{:else if slide.type === 'nonogram'}
  <NonogramInput {slide} {previous} {busy} {disabled} {onsubmit} />
{/if}

<style>
  .choices, .textform, .scale, .ranking { display: grid; gap: 0.75rem; }
  .hint { color: var(--muted); margin: 0; font-size: 0.95rem; }
  .choice {
    display: flex; align-items: center; gap: 0.8rem; width: 100%; min-height: 64px; padding: 0.9rem 1.1rem;
    font: inherit; font-size: 1.12rem; font-weight: 650; text-align: start; color: var(--text);
    background: var(--surface); border: 2px solid var(--border); border-radius: var(--radius); cursor: pointer;
    box-shadow: 0 2px 0 var(--border); transition: transform 0.12s var(--ease), border-color 0.15s, background 0.15s;
    -webkit-tap-highlight-color: transparent;
  }
  .choice:hover:not(:disabled) { border-color: var(--primary); }
  .choice:active:not(:disabled) { transform: scale(0.98); }
  .choice.sel { border-color: var(--primary); background: var(--primary-soft); }
  .choice:disabled { opacity: 0.6; cursor: default; }
  .choice img { width: 56px; height: 56px; object-fit: cover; border-radius: var(--radius-sm); }
  .lbl { flex: 1; overflow-wrap: anywhere; }
  .box { width: 1.6rem; height: 1.6rem; border-radius: 6px; border: 2px solid var(--border); display: grid; place-items: center; background: var(--surface); color: var(--primary); }
  .choice.sel .box { border-color: var(--primary); background: var(--primary); color: var(--on-primary); }
  .quiz { grid-template-columns: repeat(auto-fit, minmax(min(100%, 9rem), 1fr)); }
  /* Wide participant screens (the participant view's container): options in columns. */
  @container pbody (min-width: 44rem) {
    .choices:not(.quiz) { grid-template-columns: repeat(auto-fit, minmax(min(100%, 18rem), 1fr)); }
    .quiz { grid-template-columns: repeat(auto-fit, minmax(min(100%, 13rem), 1fr)); }
    .quiz .choice { min-height: 7.5rem; }
  }
  .yesno .choice { min-height: 80px; justify-content: center; text-align: center; font-size: 1.3rem; }
  .quiz .choice { background: var(--qc); color: #fff; border-color: transparent; box-shadow: 0 4px 0 color-mix(in srgb, var(--qc) 70%, #000); min-height: 96px; flex-direction: column; justify-content: center; text-align: center; gap: 0.3rem; }
  .quiz .choice.sel { outline: 4px solid var(--text); outline-offset: 2px; }
  .shape { font-size: 1.6rem; line-height: 1; }
  .big-input { font-size: 1.25rem; min-height: 64px; border-radius: var(--radius); border-width: 2px; }
  textarea.big-input { min-height: 140px; }
  .meta { display: flex; justify-content: space-between; color: var(--muted); font-size: 0.9rem; }
  .over { color: var(--danger); font-weight: 700; }
  fieldset { border: 0; padding: 0.8rem 0; margin: 0; border-bottom: 1px solid var(--border); }
  legend { font-weight: 700; font-size: 1.05rem; margin-bottom: 0.5rem; padding: 0; }
  .vals { display: grid; grid-template-columns: repeat(var(--n), minmax(0, 1fr)); gap: 0.35rem; }
  .val { position: relative; display: grid; place-items: center; min-height: 52px; border-radius: var(--radius-sm); border: 2px solid var(--border); background: var(--surface); font-weight: 800; font-size: 1.1rem; cursor: pointer; }
  .val input { position: absolute; opacity: 0; inset: 0; cursor: pointer; margin: 0; }
  .val:focus-within { box-shadow: var(--focus); }
  .val.sel { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
  .ends { display: flex; justify-content: space-between; font-size: 0.8rem; color: var(--muted); margin-top: 0.3rem; gap: 1rem; }
  .ranked { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.4rem; }
  .ranked li { display: flex; align-items: center; gap: 0.4rem; padding: 0.4rem 0.5rem 0.4rem 0.6rem; border-radius: var(--radius); background: var(--primary-soft); border: 2px solid var(--primary); font-weight: 650; animation: pop 0.3s var(--ease); }
  .ranked .n { width: 2rem; height: 2rem; border-radius: 50%; display: grid; place-items: center; background: var(--primary); color: var(--on-primary); font-weight: 800; flex: none; }
  .pool { display: grid; gap: 0.5rem; }
  .spacer { flex: 1; }
  .conf { border: 0; padding: 0; margin: 0 0 0.75rem; display: grid; gap: 0.35rem; }
  .conf legend { font-weight: 700; padding: 0; margin-bottom: 0.35rem; }
  .levels { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 0.35rem; }
  .lvl { position: relative; display: grid; place-items: center; min-height: 48px; padding: 0.3rem; text-align: center; font-size: 0.85rem; font-weight: 650;
    border-radius: var(--radius-sm); border: 2px solid var(--border); background: var(--surface); cursor: pointer; }
  .lvl input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: pointer; }
  .lvl:focus-within { box-shadow: var(--focus); }
  .lvl.sel { background: var(--primary); border-color: var(--primary); color: var(--on-primary); }
</style>
