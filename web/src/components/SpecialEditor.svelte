<script lang="ts">
  // Settings of start, pause and end slides: the start slide's agenda (the
  // join code and QR code are always shown; the countdown and the music
  // are the slide's timer and sound), the length of a break and the sound
  // when it is over, and the end slide's summary, feedback link and
  // contact details. Heading, text and picture are the usual fields.
  import type { Slide } from '../lib/types';
  import { move, parseNumber } from '../lib/slides';
  import { agendaOf, sameAgenda, breakSounds, DEFAULT_BREAK_MINUTES, feedbackLinkOK, MAX_AGENDA_ITEM, MAX_AGENDA_ITEMS, MAX_BREAK_MINUTES, MAX_CONTACT, MAX_FEEDBACK_URL } from '../lib/special';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let { slide, changed }: { slide: Slide; changed: () => void } = $props();
  const val = (e: Event) => (e.currentTarget as HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement).value;

  // The rows being edited, a new empty one and spaces being typed
  // included; the slide gets them cleaned the way the server stores them
  // (agendaOf), so the saved copy that comes back is the same and does not
  // rebuild the rows while they are typed in. (The editor is rebuilt from
  // the slide when it changes from outside: an undo step or another
  // editor's save.)
  // svelte-ignore state_referenced_locally
  let rows = $state<string[]>([...(slide.agenda ?? [])]);
  function setAgenda(list: string[], focus = -1) {
    rows = list;
    const clean = agendaOf(list);
    if (!sameAgenda(clean, slide.agenda)) {
      slide.agenda = clean.length ? clean : undefined;
      changed();
    }
    if (focus >= 0) queueMicrotask(() => document.getElementById('agenda-' + focus)?.focus());
  }
  const soundName = (src: string) => (src ? t('soundlib.name.' + src.replace('library:', '')) : t('special.noSound'));
  const linkBad = $derived(!feedbackLinkOK(slide.feedback_url));
  const minutesBad = $derived(slide.break_minutes !== undefined && (!Number.isInteger(slide.break_minutes) || slide.break_minutes < 1 || slide.break_minutes > MAX_BREAK_MINUTES));
</script>

{#if slide.type === 'start'}
  <fieldset class="group">
    <legend>{t('special.agenda')} <small class="muted">({t('common.optional')})</small></legend>
    {#each rows as a, i (i)}
      <div class="row item">
        <label class="sr-only" for="agenda-{i}">{t('special.agendaItem', { n: i + 1 })}</label>
        <input id="agenda-{i}" value={a} maxlength={MAX_AGENDA_ITEM} oninput={(e) => setAgenda(rows.map((x, k) => (k === i ? val(e) : x)))} />
        <button class="btn sm ghost icon" type="button" aria-label={t('editor.moveUp')} disabled={i === 0} onclick={() => setAgenda(move(rows, i, i - 1))}><Icon name="chevron-up" size={16} /></button>
        <button class="btn sm ghost icon" type="button" aria-label={t('editor.moveDown')} disabled={i === rows.length - 1} onclick={() => setAgenda(move(rows, i, i + 1))}><Icon name="chevron-down" size={16} /></button>
        <button class="btn sm ghost icon" type="button" aria-label="{t('editor.remove')} {a || t('special.agendaItem', { n: i + 1 })}" onclick={() => setAgenda(rows.filter((_, k) => k !== i))}><Icon name="x" size={16} /></button>
      </div>
    {/each}
    <button class="btn sm" type="button" disabled={rows.length >= MAX_AGENDA_ITEMS} onclick={() => setAgenda([...rows, ''], rows.length)}><Icon name="plus" size={16} />{t('special.addAgenda')}</button>
    <p class="hint">{t('special.startHint')}</p>
  </fieldset>
{:else if slide.type === 'pause'}
  <div class="grid2">
    <label class="field"><span>{t('special.breakMinutes')}</span>
      <input type="number" min="1" max={MAX_BREAK_MINUTES} step="1" inputmode="numeric" value={slide.break_minutes ?? DEFAULT_BREAK_MINUTES} aria-invalid={minutesBad ? 'true' : undefined} aria-describedby="break-hint"
        oninput={(e) => { slide.break_minutes = parseNumber(val(e)); changed(); }} />
    </label>
    <label class="field"><span>{t('special.breakSound')}</span>
      <select value={slide.break_sound ?? ''} onchange={(e) => { slide.break_sound = val(e) || undefined; changed(); }}>
        {#each breakSounds as s (s)}<option value={s}>{soundName(s)}</option>{/each}
        {#if slide.break_sound && !breakSounds.includes(slide.break_sound)}<option value={slide.break_sound}>{t('special.ownSound')}</option>{/if}
      </select>
    </label>
  </div>
  <p class="hint" id="break-hint">{t('special.pauseHint', { max: MAX_BREAK_MINUTES })}</p>
{:else if slide.type === 'end'}
  <label class="check"><input type="checkbox" checked={!!slide.show_summary} onchange={(e) => { slide.show_summary = (e.currentTarget as HTMLInputElement).checked || undefined; changed(); }} />{t('special.showSummary')}</label>
  <p class="hint">{t('special.summaryHint')}</p>
  <label class="field"><span>{t('special.feedbackLink')} <small class="muted">({t('common.optional')})</small></span>
    <input type="url" inputmode="url" placeholder="https://" value={slide.feedback_url ?? ''} maxlength={MAX_FEEDBACK_URL} aria-invalid={linkBad ? 'true' : undefined} aria-describedby="fb-hint"
      oninput={(e) => { slide.feedback_url = val(e).trim() || undefined; changed(); }} />
    <small class="hint" id="fb-hint" class:error-text={linkBad}>{linkBad ? t('special.problem.link') : t('special.feedbackHint')}</small>
  </label>
  <label class="field"><span>{t('special.contact')} <small class="muted">({t('common.optional')})</small></span>
    <textarea rows="2" maxlength={MAX_CONTACT} value={slide.contact ?? ''} oninput={(e) => { slide.contact = val(e) || undefined; changed(); }}></textarea>
  </label>
{/if}

<style>
  .item { display: flex; gap: 0.3rem; align-items: center; margin-bottom: 0.3rem; }
  .item input { flex: 1; min-width: 0; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 0.6rem; }
  @media (max-width: 520px) { .grid2 { grid-template-columns: 1fr; } }
</style>
