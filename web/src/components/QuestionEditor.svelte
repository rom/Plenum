<script lang="ts">
  import type { CloudLayout, Option, QuizKind, Slide } from '../lib/types';
  import { canShuffle, countBlanks, localID, move, parseNumber, quizKinds, quizOfKind, yesNoOptions } from '../lib/slides';
  import { t, tIn } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import ImageField from './ImageField.svelte';
  import PinAreasEditor from './PinAreasEditor.svelte';

  // Settings of the new question types (yes/no, NPS, fill in the blanks,
  // categorise), the quiz variant and its answer key, the explanation shown
  // after a quiz reveal, option shuffling and the word cloud orientation.
  let { slide, changed, lang = '' }: { slide: Slide; changed: () => void; lang?: string } = $props();
  // Default texts the editor fills in reach the audience, so they are in
  // the presentation's language (lang), not the interface language.
  const content = (k: string) => tIn(lang, k);

  const kind = $derived((slide.quiz_kind ?? '') as QuizKind);
  const num = (e: Event) => parseNumber((e.currentTarget as HTMLInputElement).value);
  const checked = (e: Event) => (e.currentTarget as HTMLInputElement).checked;

  function setKind(k: QuizKind) {
    const next = quizOfKind($state.snapshot(slide) as Slide, k, content) as unknown as Record<string, unknown>;
    const s = slide as unknown as Record<string, unknown>;
    for (const key of Object.keys(s)) if (!(key in next)) delete s[key];
    Object.assign(s, next);
    changed();
  }

  function setOptions(list: Option[]) {
    slide.options = list;
    changed();
  }
  function patchOption(i: number, patch: Partial<Option>) {
    setOptions((slide.options ?? []).map((o, k) => (k === i ? { ...o, ...patch } : o)));
  }
  function setCategories(list: Option[]) {
    slide.categories = list;
    // Items of a categorisation quiz must point at an existing category.
    if (kind === 'categorize' && list.length) slide.options = (slide.options ?? []).map((o) => (list.some((c) => c.id === o.match) ? o : { ...o, match: list[0].id }));
    changed();
  }
  function setAccepted(list: string[]) {
    slide.accepted = list;
    changed();
  }

  const isCategorize = $derived(slide.type === 'categorize' || kind === 'categorize');
  const blanks = $derived(countBlanks(slide.cloze));
  const layouts: CloudLayout[] = ['horizontal', '', 'vertical'];
</script>

{#if slide.type === 'yes_no'}
  <label class="check"><input type="checkbox" checked={!!slide.dont_know} onchange={(e) => { slide.dont_know = checked(e); slide.options = yesNoOptions(content, !!slide.dont_know, slide.options); changed(); }} />{t('editor.dontKnow')}</label>
  <fieldset class="group">
    <legend>{t('editor.answerLabels')}</legend>
    <div class="grid2">
      {#each slide.options ?? [] as o, i (o.id)}
        <label class="field"><span>{t('yesno.' + o.id)}</span><input value={o.label} maxlength="200" oninput={(e) => patchOption(i, { label: (e.currentTarget as HTMLInputElement).value })} /></label>
      {/each}
    </div>
  </fieldset>
{/if}

{#if slide.type === 'nps'}
  <p class="hint">{t('editor.npsHint')}</p>
  <div class="grid2">
    <label class="field"><span>{t('editor.minLabel')}</span><input bind:value={slide.min_label} oninput={changed} maxlength="200" /></label>
    <label class="field"><span>{t('editor.maxLabel')}</span><input bind:value={slide.max_label} oninput={changed} maxlength="200" /></label>
  </div>
{/if}

{#if slide.type === 'fill_blanks'}
  <label class="field"><span>{t('editor.cloze')}</span>
    <textarea rows="4" bind:value={slide.cloze} oninput={changed} maxlength="4000" aria-describedby="cloze-hint"></textarea>
    <small class="hint" id="cloze-hint">{t('editor.clozeHint')} · {t('editor.blankCount', { count: blanks })}</small>
  </label>
  <label class="field small"><span>{t('editor.maxLength')}</span><input type="number" min="1" max="100" value={slide.max_length ?? 40} oninput={(e) => { slide.max_length = num(e); changed(); }} /></label>
{/if}

{#if slide.type === 'word_cloud' || slide.type === 'fill_blanks'}
  <div class="field"><span class="label" id="cloud-layout-{slide.id}">{t('editor.cloudLayout')}</span>
    <div class="seg-wrap" role="group" aria-labelledby="cloud-layout-{slide.id}">
      {#each layouts as l (l)}
        <button class="btn sm" class:on={(slide.cloud_layout === 'mixed' ? '' : (slide.cloud_layout ?? '')) === l} aria-pressed={(slide.cloud_layout ?? '') === l} onclick={() => { slide.cloud_layout = l || undefined; changed(); }}>{t('editor.cloud.' + (l || 'mixed'))}</button>
      {/each}
    </div>
    <small class="hint">{t('editor.cloudLayoutHint')}</small>
  </div>
{/if}

{#if slide.type === 'quiz'}
  <label class="field"><span>{t('editor.quizKind')}</span>
    <select value={kind} onchange={(e) => setKind((e.currentTarget as HTMLSelectElement).value as QuizKind)}>
      {#each quizKinds as k (k)}<option value={k}>{t('quizKind.' + (k || 'choice'))}</option>{/each}
    </select>
    <small class="hint">{t('quizKind.' + (kind || 'choice') + '.hint')}</small>
  </label>

  {#if kind === 'true_false'}
    <fieldset class="group">
      <legend>{t('editor.statementIs')}</legend>
      <div class="seg-wrap">
        {#each slide.options ?? [] as o (o.id)}
          <button class="btn sm" class:on={slide.correct?.[0] === o.id} aria-pressed={slide.correct?.[0] === o.id} onclick={() => { slide.correct = [o.id]; changed(); }}>{o.label}</button>
        {/each}
      </div>
    </fieldset>
  {/if}

  {#if kind === 'type_answer' || kind === 'graded'}
    <fieldset class="group">
      <legend>{t('editor.accepted')}{#if kind === 'graded'} <small class="muted">({t('common.optional')})</small>{/if}</legend>
      <p class="hint">{t(kind === 'graded' ? 'editor.acceptedGradedHint' : 'editor.acceptedHint')}</p>
      {#each slide.accepted ?? [] as a, i (i)}
        <div class="row">
          <label class="sr-only" for="acc-{slide.id}-{i}">{t('editor.acceptedN', { n: i + 1 })}</label>
          <input id="acc-{slide.id}-{i}" value={a} maxlength="200" oninput={(e) => setAccepted((slide.accepted ?? []).map((x, k) => (k === i ? (e.currentTarget as HTMLInputElement).value : x)))} />
          <button class="btn sm ghost icon" aria-label="{t('editor.remove')} {a || t('editor.acceptedN', { n: i + 1 })}" onclick={() => setAccepted((slide.accepted ?? []).filter((_, k) => k !== i))}><Icon name="x" size={16} /></button>
        </div>
      {/each}
      <button class="btn sm" disabled={(slide.accepted?.length ?? 0) >= 20} onclick={() => setAccepted([...(slide.accepted ?? []), ''])}><Icon name="plus" size={16} />{t('editor.addAccepted')}</button>
      <label class="check"><input type="checkbox" checked={!!slide.fuzzy} onchange={(e) => { slide.fuzzy = checked(e); changed(); }} />{t('editor.fuzzy')}</label>
    </fieldset>
  {/if}

  {#if kind === 'order'}
    <p class="hint">{t('editor.orderHint')}</p>
  {/if}

  {#if kind === 'number'}
    <div class="grid2">
      <label class="field"><span>{t('editor.minValue')}</span><input type="number" step="any" value={slide.min_value ?? 0} oninput={(e) => { slide.min_value = num(e) ?? 0; changed(); }} /></label>
      <label class="field"><span>{t('editor.maxValue')}</span><input type="number" step="any" value={slide.max_value ?? 100} oninput={(e) => { slide.max_value = num(e) ?? 0; changed(); }} /></label>
      <label class="field"><span>{t('editor.step')}</span><input type="number" step="any" min="0" value={slide.step ?? 1} oninput={(e) => { slide.step = num(e); changed(); }} /></label>
      <label class="field"><span>{t('editor.unit')}</span><input bind:value={slide.unit} oninput={changed} maxlength="32" /></label>
      <label class="field"><span>{t('editor.correctValue')}</span><input type="number" step="any" value={slide.correct_value ?? ''} oninput={(e) => { slide.correct_value = num(e); changed(); }} /></label>
      <label class="field"><span>{t('editor.tolerance')} <small class="muted">({t('common.optional')})</small></span><input type="number" step="any" min="0" value={slide.tolerance ?? ''} oninput={(e) => { slide.tolerance = num(e); changed(); }} /></label>
    </div>
    <small class="hint">{t('editor.closestHint')}</small>
  {/if}

  {#if kind === 'match'}
    <fieldset class="group">
      <legend>{t('editor.pairs')}</legend>
      {#each slide.options ?? [] as o, i (o.id)}
        <div class="pair">
          <label class="sr-only" for="pl-{o.id}">{t('editor.pairLeft')} {i + 1}</label>
          <input id="pl-{o.id}" value={o.label} maxlength="200" oninput={(e) => patchOption(i, { label: (e.currentTarget as HTMLInputElement).value })} />
          <span aria-hidden="true">↔</span>
          <label class="sr-only" for="pr-{o.id}">{t('editor.pairRight')} {i + 1}</label>
          <input id="pr-{o.id}" value={o.match ?? ''} maxlength="200" oninput={(e) => patchOption(i, { match: (e.currentTarget as HTMLInputElement).value })} />
          <button class="btn sm ghost icon" aria-label="{t('editor.remove')} {o.label}" disabled={(slide.options?.length ?? 0) <= 2} onclick={() => setOptions((slide.options ?? []).filter((_, k) => k !== i))}><Icon name="x" size={16} /></button>
        </div>
        <div class="pairimgs">
          <ImageField id="pli-{o.id}" name="{t('editor.pairLeft')} {i + 1}" image={o.image} alt={o.alt} onchange={(image, alt) => patchOption(i, { image, alt })} />
          <ImageField id="pri-{o.id}" name="{t('editor.pairRight')} {i + 1}" image={o.match_image} alt={o.match_alt} onchange={(image, alt) => patchOption(i, { match_image: image, match_alt: alt })} />
        </div>
      {/each}
      <p class="hint">{t('editor.pairImagesHint')}</p>
      <button class="btn sm" disabled={(slide.options?.length ?? 0) >= 8} onclick={() => setOptions([...(slide.options ?? []), { id: localID('o'), label: '', match: '' }])}><Icon name="plus" size={16} />{t('editor.addPair')}</button>
    </fieldset>
  {/if}

  {#if kind === 'pin'}
    <PinAreasEditor {slide} {changed} />
  {/if}

  {#if kind === 'order' || kind === 'match' || kind === 'pin'}
    <label class="check"><input type="checkbox" checked={!!slide.partial_credit} onchange={(e) => { slide.partial_credit = checked(e); changed(); }} />{t('editor.partialCredit')}</label>
    {#if kind === 'pin'}<small class="hint">{t('editor.pinPartialHint')}</small>{/if}
  {/if}
  {#if kind === 'graded'}
    <p class="hint">{t('editor.gradedHint')}</p>
  {/if}
{/if}

{#if isCategorize}
  <fieldset class="group">
    <legend>{t('editor.categories')}</legend>
    {#each slide.categories ?? [] as c, i (c.id)}
      <div class="row">
        <label class="sr-only" for="cat-{c.id}">{t('editor.category')} {i + 1}</label>
        <input id="cat-{c.id}" value={c.label} maxlength="200" oninput={(e) => setCategories((slide.categories ?? []).map((x, k) => (k === i ? { ...x, label: (e.currentTarget as HTMLInputElement).value } : x)))} />
        <button class="btn sm ghost icon" aria-label="{t('editor.remove')} {c.label}" disabled={(slide.categories?.length ?? 0) <= 2} onclick={() => setCategories((slide.categories ?? []).filter((_, k) => k !== i))}><Icon name="x" size={16} /></button>
      </div>
    {/each}
    <button class="btn sm" disabled={(slide.categories?.length ?? 0) >= 6} onclick={() => setCategories([...(slide.categories ?? []), { id: localID('c'), label: `${t('editor.category')} ${(slide.categories?.length ?? 0) + 1}` }])}><Icon name="plus" size={16} />{t('editor.addCategory')}</button>
  </fieldset>
  <fieldset class="group">
    <legend>{t('editor.items')}</legend>
    {#each slide.options ?? [] as o, i (o.id)}
      <div class="row">
        <label class="sr-only" for="it-{o.id}">{t('editor.item')} {i + 1}</label>
        <input id="it-{o.id}" value={o.label} maxlength="200" oninput={(e) => patchOption(i, { label: (e.currentTarget as HTMLInputElement).value })} />
        {#if kind === 'categorize'}
          <label class="sr-only" for="itc-{o.id}">{t('editor.correctCategory', { item: o.label })}</label>
          <select id="itc-{o.id}" value={o.match ?? ''} onchange={(e) => patchOption(i, { match: (e.currentTarget as HTMLSelectElement).value })}>
            {#each slide.categories ?? [] as c (c.id)}<option value={c.id}>{c.label}</option>{/each}
          </select>
        {/if}
        <button class="btn sm ghost icon" aria-label={t('editor.moveUp')} disabled={i === 0} onclick={() => setOptions(move(slide.options ?? [], i, i - 1))}><Icon name="chevron-up" size={16} /></button>
        <button class="btn sm ghost icon" aria-label="{t('editor.remove')} {o.label}" disabled={(slide.options?.length ?? 0) <= 2} onclick={() => setOptions((slide.options ?? []).filter((_, k) => k !== i))}><Icon name="x" size={16} /></button>
      </div>
    {/each}
    <button class="btn sm" disabled={(slide.options?.length ?? 0) >= 20} onclick={() => setOptions([...(slide.options ?? []), { id: localID('o'), label: `${t('editor.item')} ${(slide.options?.length ?? 0) + 1}`, match: kind === 'categorize' ? slide.categories?.[0]?.id : undefined }])}><Icon name="plus" size={16} />{t('editor.addItem')}</button>
  </fieldset>
{/if}

{#if canShuffle(slide)}
  <label class="check"><input type="checkbox" checked={!!slide.shuffle} onchange={(e) => { slide.shuffle = checked(e); changed(); }} />{t('editor.shuffle')}</label>
{/if}

{#if slide.type === 'quiz'}
  <label class="field"><span>{t('editor.explanation')} <small class="muted">({t('common.optional')})</small></span>
    <textarea rows="3" value={slide.explanation ?? ''} maxlength="1000" aria-describedby="expl-hint-{slide.id}" oninput={(e) => { slide.explanation = (e.currentTarget as HTMLTextAreaElement).value; changed(); }}></textarea>
    <small class="hint" id="expl-hint-{slide.id}">{t('editor.explanationHint')}</small>
  </label>
{/if}

<style>
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0 0.7rem; align-items: end; }
  .group { border: 0; padding: 0; margin: 0 0 0.8rem; display: grid; gap: 0.4rem; }
  .group legend { font-weight: 650; padding: 0; margin-bottom: 0.35rem; }
  .row, .pair { display: flex; gap: 0.35rem; align-items: center; }
  .row input, .pair input { flex: 1; min-width: 0; }
  .row select { max-width: 40%; }
  .pairimgs { display: grid; grid-template-columns: 1fr 1fr; gap: 0.35rem; margin-bottom: 0.4rem; }
  .hint { display: block; margin: 0 0 0.5rem; color: var(--muted); }
  .seg-wrap { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .btn.on { background: var(--primary); color: var(--on-primary); border-color: var(--primary); }
</style>
