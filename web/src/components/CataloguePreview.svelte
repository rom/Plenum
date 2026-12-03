<script lang="ts">
  // A text preview of catalogue content: every slide with its type, title,
  // options (correct ones marked) and the quiz explanation. Plain text so
  // screen readers get everything a sighted reviewer sees.
  import type { Slide } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let { slides, headingLevel = 3 }: { slides: Slide[]; headingLevel?: number } = $props();

  const correct = (s: Slide, id: string) => (s.correct ?? []).includes(id);
</script>

<ol class="preview">
  {#each slides as s, i (s.id + ':' + i)}
    <li>
      <svelte:element this={'h' + headingLevel} class="st"><span class="muted">{t('type.' + s.type)}</span> {s.title || t('editor.untitled')}</svelte:element>
      {#if s.body}<p class="body">{s.body}</p>{/if}
      {#if s.options?.length}
        <ul class="opts">
          {#each s.options as o (o.id)}
            <li class:ok={correct(s, o.id)}>
              {#if correct(s, o.id)}<Icon name="check" size={14} /><span class="sr-only">{t('catalogue.correct')}:</span>{/if}
              {o.label}{#if o.match} → {o.match}{/if}
            </li>
          {/each}
        </ul>
      {/if}
      {#if s.accepted?.length}<p class="small">{t('catalogue.accepted')}: {s.accepted.join(', ')}</p>{/if}
      {#if s.explanation}<p class="small"><strong>{t('catalogue.explanation')}:</strong> {s.explanation}</p>{/if}
    </li>
  {/each}
</ol>

<style>
  .preview { margin: 0; padding-inline-start: 1.3rem; display: grid; gap: 0.7rem; }
  .st { font-size: 1rem; margin: 0 0 0.2rem; overflow-wrap: anywhere; }
  .st .muted { font-weight: 600; font-size: 0.8rem; display: block; }
  .body { margin: 0.2rem 0; white-space: pre-wrap; }
  .opts { margin: 0.2rem 0; padding-inline-start: 1.1rem; }
  .opts li.ok { font-weight: 700; color: color-mix(in srgb, var(--success) 75%, var(--text)); }
  .small { font-size: 0.88rem; margin: 0.2rem 0; }
</style>
