<script lang="ts">
  import type { FieldResult, OptionResult } from '../lib/types';
  import { formatNumber } from '../lib/format';
  import { audienceT } from '../state/audience.svelte';
  import ChoiceChart from './ChoiceChart.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // One card per field: bars for choices, yes/no and ratings, min/avg/max
  // for numbers, a scrollable list for text. Free text is withheld from
  // public views while text moderation is on; e-mail addresses always are.
  let {
    fields,
    respondents = 0,
    moderated = false,
    audience = true,
    lang = 'en',
    size = 'md',
  }: { fields: FieldResult[]; respondents?: number; moderated?: boolean; audience?: boolean; lang?: string; size?: 'sm' | 'md' | 'lg' } = $props();

  const opts = (f: FieldResult): OptionResult[] =>
    (f.options ?? []).map((o) => (f.kind === 'checkbox' ? { ...o, label: o.id === 'true' ? ta('results.yes') : ta('results.no') } : o));
  const textHidden = (f: FieldResult) => f.hidden || (audience && moderated && (f.kind === 'short_text' || f.kind === 'long_text'));
</script>

<div class="fr {size}">
  <p class="total"><Icon name="clipboard" size={18} />{ta('results.formResponses', { count: respondents })}</p>
  <div class="grid">
    {#each fields as f (f.id)}
      <section class="card fcard" aria-label={f.label}>
        <header><h3>{f.label}</h3><span class="pill">{f.count}</span></header>
        {#if f.options?.length}
          <ChoiceChart options={opts(f)} chart="bars" size="sm" {lang} />
          {#if f.stats}<p class="avg">{ta('screen.average')}: <strong>{formatNumber(f.stats.average, lang, 1)}</strong></p>{/if}
        {:else if f.stats}
          <dl class="stats">
            <div><dt>{ta('results.min')}</dt><dd>{formatNumber(f.stats.min, lang, 2)}</dd></div>
            <div><dt>{ta('screen.average')}</dt><dd>{formatNumber(f.stats.average, lang, 1)}</dd></div>
            <div><dt>{ta('results.max')}</dt><dd>{formatNumber(f.stats.max, lang, 2)}</dd></div>
          </dl>
        {:else if textHidden(f)}
          <p class="muted hidden"><Icon name="eye-off" size={16} />{f.kind === 'email' ? ta('results.emailHidden') : ta('results.textModerated')}</p>
        {:else if f.texts?.length}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex (a scrollable list must be reachable by keyboard) -->
          <ul class="texts" tabindex="0" aria-label={ta('results.answersTo', { field: f.label })}>
            {#each f.texts as tx, i (i)}<li>{tx}</li>{/each}
          </ul>
        {:else}
          <p class="muted">{ta('results.none')}</p>
        {/if}
      </section>
    {/each}
  </div>
</div>

<style>
  .fr { --fs: 1rem; font-size: var(--fs); width: 100%; max-height: 100%; overflow: auto; display: grid; gap: 0.6em; align-content: start; }
  .fr.lg { --fs: var(--stage-fs, clamp(0.8rem, 1.3vw, 1.4rem)); }
  .fr.sm { --fs: 0.85rem; }
  .total { margin: 0; display: flex; gap: 0.4em; align-items: center; font-weight: 700; color: var(--muted); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 17em), 1fr)); gap: 0.8em; }
  .fcard { padding: 0.8em 0.9em; display: grid; gap: 0.5em; align-content: start; animation: rise 0.45s var(--ease) both; }
  header { display: flex; justify-content: space-between; align-items: flex-start; gap: 0.6em; }
  h3 { margin: 0; font-size: 1em; overflow-wrap: anywhere; }
  .avg { margin: 0; font-size: 0.85em; color: var(--muted); }
  .stats { display: grid; grid-template-columns: repeat(3, 1fr); gap: 0.4em; margin: 0; }
  .stats div { background: var(--surface-2); border-radius: var(--radius-sm); padding: 0.35em 0.5em; }
  dt { font-size: 0.7em; color: var(--muted); font-weight: 700; text-transform: uppercase; }
  dd { margin: 0; font-weight: 820; font-size: 1.1em; font-variant-numeric: tabular-nums; }
  .texts { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.35em; max-height: 12em; overflow: auto; }
  .texts li { background: var(--surface-2); border-radius: var(--radius-sm); padding: 0.35em 0.6em; font-size: 0.9em; overflow-wrap: anywhere; white-space: pre-line; animation: rise 0.35s var(--ease) both; }
  .hidden { display: flex; gap: 0.4em; align-items: center; margin: 0; font-size: 0.9em; }
  .muted { color: var(--muted); margin: 0; }
</style>
