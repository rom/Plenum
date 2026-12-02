<script lang="ts">
  import { i18n, setLang, languages, t, type Lang } from '../lib/i18n.svelte';
  import Icon from './Icon.svelte';
  let { compact = false }: { compact?: boolean } = $props();
</script>

<label class="lang" class:compact>
  <Icon name="globe" size={18} />
  <span class="sr-only">{t('common.language')}</span>
  <select value={i18n.lang} onchange={(e) => setLang((e.currentTarget as HTMLSelectElement).value as Lang)}>
    {#each languages as l (l.code)}<option value={l.code}>{l.name}</option>{/each}
  </select>
</label>

<style>
  .lang {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: inherit;
  }
  select {
    width: auto;
    min-height: 40px;
    padding: 6px 30px 6px 10px;
    border-radius: 999px;
    font-size: 14px;
    background-color: transparent;
    color: inherit;
    border-color: color-mix(in srgb, currentColor 30%, transparent);
  }
  select option {
    color: #111;
  }
</style>
