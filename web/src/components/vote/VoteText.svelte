<script lang="ts">
  import { t } from '../../lib/i18n.svelte';
  let { max = 280, busy = false, placeholder = '', onsubmit }: { max?: number; busy?: boolean; placeholder?: string; onsubmit: (text: string) => void } = $props();
  let text = $state('');
  function send(e: SubmitEvent) {
    e.preventDefault();
    if (!text.trim()) return;
    onsubmit(text.trim());
    text = '';
  }
</script>

<form onsubmit={send} class="txt">
  <label for="tx" class="sr-only">{placeholder || t('aud.text_placeholder')}</label>
  <textarea id="tx" bind:value={text} maxlength={max} rows="4" placeholder={placeholder || t('aud.text_placeholder')} disabled={busy} aria-describedby="tx-left"></textarea>
  <p id="tx-left" class="left">{t('aud.chars_left', { n: max - text.length })}</p>
  <button class="btn primary lg" type="submit" disabled={busy || !text.trim()}>{busy ? t('aud.sending') : t('aud.submit')}</button>
</form>

<style>
  .txt { display: flex; flex-direction: column; gap: 10px; }
  textarea { font-size: 18px; border-radius: 16px; }
  .left { margin: 0; text-align: right; color: var(--p-muted); font-size: 13px; }
</style>
