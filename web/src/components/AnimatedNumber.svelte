<script lang="ts">
  import { Tween } from 'svelte/motion';
  import { cubicOut } from 'svelte/easing';
  import { formatNumber } from '../lib/format';

  let { value, lang = 'en', suffix = '', digits = 0 }: { value: number; lang?: string; suffix?: string; digits?: number } = $props();
  const reduce = typeof matchMedia !== 'undefined' && matchMedia('(prefers-reduced-motion: reduce)').matches;
  const tw = new Tween(0, { duration: reduce ? 0 : 700, easing: cubicOut });
  $effect(() => {
    tw.target = Number.isFinite(value) ? value : 0;
  });
</script>

<span class="num">{formatNumber(tw.current, lang, digits)}{suffix}</span>

<style>
  .num { font-variant-numeric: tabular-nums; }
</style>
