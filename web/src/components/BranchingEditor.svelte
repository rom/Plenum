<script lang="ts">
  import type { BranchRule, Slide } from '../lib/types';
  import { END_SURVEY, MAX_RULES, conditionDefaults, conditionText, isBranchable, newRule, ruleProblem, targetText, targetsFrom } from '../lib/branching';
  import { move, parseNumber } from '../lib/slides';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // Skip logic of one slide as a sentence builder: "If the answer is … go
  // to …", evaluated top to bottom, then "Otherwise go to …". Mutates
  // slides[index].branching and calls changed() so the editor autosaves.
  let { slides, index, pace, changed }: { slides: Slide[]; index: number; pace: string; changed: () => void } = $props();

  const slide = $derived(slides[index]);
  const rules = $derived(slide.branching?.rules ?? []);
  const targets = $derived(targetsFrom(slides, index));
  const branchable = $derived(isBranchable(slide.type));
  const id = $derived(slide.id);

  function set(next: BranchRule[], otherwise = slide.branching?.otherwise ?? '') {
    if (!next.length && !otherwise) delete slide.branching;
    else slide.branching = { rules: next, ...(otherwise ? { otherwise } : {}) };
    changed();
  }
  function update(i: number, patch: Partial<BranchRule>) {
    set(rules.map((r, k) => (k === i ? clean({ ...r, ...patch }) : r)));
  }
  /** Drops undefined keys so the saved JSON stays tidy. */
  function clean(r: BranchRule): BranchRule {
    return Object.fromEntries(Object.entries(r).filter(([, v]) => v !== undefined && v !== '')) as unknown as BranchRule;
  }
  function add() {
    set([...rules, newRule(slides, index)]);
    queueMicrotask(() => document.getElementById(`br-${id}-${rules.length}-goto`)?.focus());
  }
  function setField(i: number, fieldId: string) {
    const f = slide.fields?.find((x) => x.id === fieldId);
    set(rules.map((r, k) => (k === i ? clean({ field: fieldId, ...conditionDefaults(f), goto: r.goto }) : r)));
  }
  const val = (e: Event) => (e.currentTarget as HTMLInputElement | HTMLSelectElement).value;
  const fieldOf = (r: BranchRule) => slide.fields?.find((f) => f.id === r.field);
  const tr = (k: string, v?: Record<string, string | number>) => t(k, v);
</script>

{#snippet range(r: BranchRule, i: number, lo?: number, hi?: number, step = 'any')}
  <label class="mini"><span>{t('branch.atLeast')}</span>
    <input type="number" {step} min={lo} max={hi} value={r.min ?? ''} oninput={(e) => update(i, { min: parseNumber(val(e)) })} />
  </label>
  <label class="mini"><span>{t('branch.atMost')}</span>
    <input type="number" {step} min={lo} max={hi} value={r.max ?? ''} oninput={(e) => update(i, { max: parseNumber(val(e)) })} />
  </label>
{/snippet}

{#snippet target(value: string, onchange: (v: string) => void, elId: string, allowNext: boolean)}
  <select id={elId} {value} onchange={(e) => onchange(val(e))}>
    {#if allowNext}<option value="">{t('branch.next')}</option>{/if}
    {#each targets as x (x.id)}<option value={x.id}>{targetText(slides, x.id, tr)}</option>{/each}
    <option value={END_SURVEY}>{t('branch.end')}</option>
  </select>
{/snippet}

<fieldset class="branching">
  <legend><Icon name="list" size={16} />{t('branch.title')}</legend>
  {#if pace !== 'audience'}<p class="hint">{t('branch.paceHint')}</p>{/if}
  {#if branchable}
    <ol class="rules">
      {#each rules as r, i (i)}
        {@const problem = ruleProblem(slide, r)}
        <li class="rule" aria-label={t('branch.ruleN', { n: i + 1 })}>
          <div class="sentence">
            <span class="word">{i === 0 ? t('branch.if') : t('branch.elseIf')}</span>
            {#if slide.type === 'multiple_choice' || slide.type === 'image_choice' || slide.type === 'yes_no'}
              <span class="word">{t('branch.answerIs')}</span>
              <label class="sr-only" for="br-{id}-{i}-opt">{t('editor.option')}</label>
              <select id="br-{id}-{i}-opt" value={r.option ?? ''} onchange={(e) => update(i, { option: val(e) })}>
                {#each slide.options ?? [] as o (o.id)}<option value={o.id}>{o.label || o.alt}</option>{/each}
              </select>
            {:else if slide.type === 'scale'}
              {#if (slide.options?.length ?? 0) > 1}
                <label class="sr-only" for="br-{id}-{i}-opt">{t('editor.statement')}</label>
                <select id="br-{id}-{i}-opt" value={r.option ?? ''} onchange={(e) => update(i, { option: val(e) })}>
                  {#each slide.options ?? [] as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
                </select>
              {/if}
              <span class="word">{t('branch.ratingIs')}</span>
              {@render range(r, i, slide.scale_min ?? 1, slide.scale_max ?? 5, '1')}
            {:else if slide.type === 'number' || slide.type === 'slider'}
              <span class="word">{t('branch.answerIs')}</span>
              {@render range(r, i)}
            {:else if slide.type === 'nps'}
              <span class="word">{t('branch.answerIs')}</span>
              {@render range(r, i, 0, 10, '1')}
            {:else if slide.type === 'form'}
              {@const f = fieldOf(r)}
              <label class="sr-only" for="br-{id}-{i}-field">{t('editor.fieldLabel')}</label>
              <select id="br-{id}-{i}-field" value={r.field ?? ''} onchange={(e) => setField(i, val(e))}>
                {#each slide.fields ?? [] as fd (fd.id)}<option value={fd.id}>{fd.label}</option>{/each}
              </select>
              {#if f?.kind === 'single_choice' || f?.kind === 'multi_choice'}
                <span class="word">{t('branch.is')}</span>
                <label class="sr-only" for="br-{id}-{i}-opt">{t('editor.option')}</label>
                <select id="br-{id}-{i}-opt" value={r.option ?? ''} onchange={(e) => update(i, { option: val(e) })}>
                  {#each f.options ?? [] as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
                </select>
              {:else if f?.kind === 'number' || f?.kind === 'rating'}
                <span class="word">{t('branch.is')}</span>
                {@render range(r, i, f.kind === 'rating' ? 1 : f.min, f.kind === 'rating' ? 5 : f.max, f.kind === 'rating' ? '1' : 'any')}
              {:else if f?.kind === 'checkbox'}
                <label class="sr-only" for="br-{id}-{i}-val">{t('branch.is')}</label>
                <select id="br-{id}-{i}-val" value={r.value ?? 'true'} onchange={(e) => update(i, { value: val(e) })}>
                  <option value="true">{t('branch.checked')}</option>
                  <option value="false">{t('branch.unchecked')}</option>
                </select>
              {:else if f}
                <span class="word">{t('branch.is')}</span>
                <label class="sr-only" for="br-{id}-{i}-val">{t('branch.value')}</label>
                <input id="br-{id}-{i}-val" class="text" value={r.value ?? ''} maxlength="200" oninput={(e) => update(i, { value: val(e) })} />
              {/if}
            {/if}
            <label class="word" for="br-{id}-{i}-goto">{t('branch.goTo')}</label>
            {@render target(r.goto, (v) => update(i, { goto: v }), `br-${id}-${i}-goto`, false)}
          </div>
          <p class="summary muted">{conditionText(slide, r, tr)} → {targetText(slides, r.goto, tr)}</p>
          {#if problem}<p class="problem" role="status">{t(problem)}</p>{/if}
          <div class="tools">
            <button class="btn sm ghost icon" aria-label="{t('editor.moveUp')} – {t('branch.ruleN', { n: i + 1 })}" disabled={i === 0} onclick={() => set(move(rules, i, i - 1))}><Icon name="chevron-up" size={16} /></button>
            <button class="btn sm ghost icon" aria-label="{t('editor.moveDown')} – {t('branch.ruleN', { n: i + 1 })}" disabled={i === rules.length - 1} onclick={() => set(move(rules, i, i + 1))}><Icon name="chevron-down" size={16} /></button>
            <button class="btn sm ghost icon" aria-label="{t('editor.remove')} – {t('branch.ruleN', { n: i + 1 })}" onclick={() => set(rules.filter((_, k) => k !== i))}><Icon name="x" size={16} /></button>
          </div>
        </li>
      {/each}
    </ol>
    <button class="btn sm" disabled={rules.length >= MAX_RULES || (slide.type === 'form' && !slide.fields?.length)} onclick={add}><Icon name="plus" size={16} />{t('branch.addRule')}</button>
  {:else}
    <p class="hint">{t('branch.noConditions')}</p>
  {/if}
  <div class="otherwise">
    <label class="word" for="br-{id}-else">{rules.length ? t('branch.otherwise') : t('branch.afterThis')}</label>
    {@render target(slide.branching?.otherwise ?? '', (v) => set(rules, v), `br-${id}-else`, true)}
  </div>
</fieldset>

<style>
  .branching { border: 1.5px dashed var(--border); border-radius: var(--radius); padding: 0.7rem; margin: 0 0 1rem; display: grid; gap: 0.6rem; }
  legend { display: inline-flex; align-items: center; gap: 0.35rem; font-weight: 650; font-size: 0.92rem; padding: 0 0.3rem; }
  .rules { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.5rem; }
  .rule { border: 1px solid var(--border); border-radius: var(--radius-sm); padding: 0.5rem; display: grid; gap: 0.3rem; background: var(--surface-2); }
  .sentence, .otherwise { display: flex; flex-wrap: wrap; align-items: center; gap: 0.35rem; }
  .word { font-weight: 650; font-size: 0.9rem; }
  select, input { min-height: 44px; max-width: 100%; }
  .text { flex: 1 1 8rem; }
  .mini { display: inline-flex; align-items: center; gap: 0.25rem; font-size: 0.85rem; }
  .mini input { width: 5.5rem; }
  .summary { margin: 0; font-size: 0.82rem; }
  .problem { margin: 0; color: var(--danger); font-weight: 650; font-size: 0.85rem; }
  .tools { display: flex; justify-content: flex-end; gap: 0.2rem; }
  .branching > .btn { justify-self: start; }
  .hint { margin: 0; }
</style>
