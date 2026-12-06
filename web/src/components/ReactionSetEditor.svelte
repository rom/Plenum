<script lang="ts">
  // Chooses a set of reactions: 1–8 emoji of the picture library, in the
  // order phones show them. Each emoji can be moved or removed with
  // buttons (no drag); "Add emoji" opens the library's emoji tab.
  import { parseArtRef } from '../lib/artref';
  import { addReaction, MAX_REACTIONS, moveReaction, reactionChar, reactionName } from '../lib/reactions';
  import { emojiName, ensureEmojiNames } from '../state/emojinames.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import ArtPicker from './ArtPicker.svelte';
  import Icon from './Icon.svelte';

  let {
    set,
    onchange,
    legend,
    reset,
    disabled = false,
  }: {
    set: string[];
    onchange: (set: string[]) => void;
    legend: string;
    /** Offers "Use the standard set" (presentation settings). */
    reset?: () => void;
    disabled?: boolean;
  } = $props();

  const uid = 'rs' + Math.random().toString(36).slice(2, 8);
  let picking = $state(false);
  const name = (k: string) => reactionName(k, t, (id) => emojiName(id, lang()));
  $effect(() => ensureEmojiNames(set));
  const full = $derived(set.length >= MAX_REACTIONS);

  function pick(ref: string) {
    const r = parseArtRef(ref);
    if (r?.kind === 'emoji') onchange(addReaction(set, r.id));
  }
</script>

<fieldset class="rset" {disabled}>
  <legend>{legend}</legend>
  <ol class="chips" aria-describedby="{uid}-hint">
    {#each set as k, i (k)}
      <li>
        <span class="emo" aria-hidden="true">{reactionChar(k)}</span><span class="nm">{name(k)}</span>
        <button class="btn sm icon" type="button" disabled={i === 0} aria-label={t('reactions.earlier', { name: name(k) })} onclick={() => onchange(moveReaction(set, i, -1))}><Icon name="chevron-left" size={16} /></button>
        <button class="btn sm icon" type="button" disabled={i === set.length - 1} aria-label={t('reactions.later', { name: name(k) })} onclick={() => onchange(moveReaction(set, i, 1))}><Icon name="chevron-right" size={16} /></button>
        <button class="btn sm icon" type="button" disabled={set.length <= 1} aria-label={t('reactions.remove', { name: name(k) })} onclick={() => onchange(set.filter((x) => x !== k))}><Icon name="x" size={16} /></button>
      </li>
    {/each}
  </ol>
  <p class="hint" id="{uid}-hint">{t('reactions.count', { count: set.length, max: MAX_REACTIONS })}</p>
  <div class="row">
    <button class="btn sm" type="button" disabled={full} onclick={() => (picking = true)}><Icon name="plus" size={16} />{t('reactions.add')}</button>
    {#if reset}<button class="btn sm" type="button" onclick={reset}><Icon name="reset" size={16} />{t('reactions.standard')}</button>{/if}
  </div>
  {#if picking}<ArtPicker bind:open={picking} place="reaction" withAlt={false} onpick={pick} />{/if}
</fieldset>

<style>
  .rset { border: 0; padding: 0; margin: 0; display: grid; gap: 0.4rem; }
  legend { font-weight: 650; padding: 0; margin-bottom: 0.3rem; }
  .chips { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 0.4rem; }
  .chips li { display: inline-flex; align-items: center; gap: 0.25rem; padding: 0.2rem 0.3rem 0.2rem 0.6rem; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--surface); color: var(--text); }
  .emo { font-size: 1.4rem; line-height: 1; font-family: 'Apple Color Emoji', 'Segoe UI Emoji', 'Noto Color Emoji', 'Twemoji Mozilla', sans-serif; }
  .nm { font-size: 0.85rem; margin-inline-end: 0.2rem; }
  .row { display: flex; flex-wrap: wrap; gap: 0.4rem; }
  .hint { margin: 0; color: var(--muted); font-size: 0.85rem; }
</style>
