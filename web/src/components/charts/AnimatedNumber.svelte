<script lang="ts">
  import { Tween } from 'svelte/motion';
  import { cubicOut } from 'svelte/easing';
  import { fmtNumber } from '../../lib/i18n.svelte';
  let { value = 0, digits = 0, suffix = '' }: { value?: number; digits?: number; suffix?: string } = $props();
  const tw = new Tween(0, { duration: 700, easing: cubicOut });
  $effect(() => {
    tw.target = value;
  });
</script>

<span class="num">{fmtNumber(tw.current, digits)}{suffix}</span>

<style>
  .num {
    font-variant-numeric: tabular-nums;
  }
</style>
