<script lang="ts">
  import Icon from '../Icon.svelte';
  import { t, tn } from '../../lib/i18n.svelte';
  let { left, busy = false, onsubmit }: { left: number; busy?: boolean; onsubmit: (p: any) => void } = $props();
  let word = $state('');
  function send(e: SubmitEvent) {
    e.preventDefault();
    const w = word.trim();
    if (!w) return;
    onsubmit({ words: [w] });
    word = '';
  }
</script>

<form onsubmit={send} class="words">
  <label for="w" class="sr-only">{t('aud.word_placeholder')}</label>
  <input id="w" bind:value={word} maxlength="40" placeholder={t('aud.word_placeholder')} autocomplete="off" enterkeyhint="send" disabled={busy} />
  <button class="btn primary lg" type="submit" disabled={busy || !word.trim()}><Icon name="send" /> {t('aud.send')}</button>
  <p class="left" aria-live="polite">{tn('aud.words_left', left)}</p>
</form>

<style>
  .words { display: flex; flex-direction: column; gap: 12px; }
  input { min-height: 60px; font-size: 20px; border-radius: 16px; text-align: center; font-weight: 600; }
  .left { margin: 0; text-align: center; color: var(--p-muted); font-size: 14px; }
</style>
