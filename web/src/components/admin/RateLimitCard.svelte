<script lang="ts">
  import { t, lang } from '../../state/i18n.svelte';
  import { formatDateTime, formatNumber } from '../../lib/format';
  import { lastErrorTime, rateLimitDetailKey, rateLimitLabelKey, rateLimitState, rateLimitWarns, type RateLimitStatus } from '../../lib/ratelimit';

  let { status }: { status: RateLimitStatus | null | undefined } = $props();
  const state = $derived(rateLimitState(status));
  const errorAt = $derived(lastErrorTime(status));
</script>

<div class="tile card" data-testid="ratelimit" data-state={state}>
  <span>{t('admin.rateLimits')}</span>
  <strong><span class="pill" class:ok={state === 'shared'} class:warn={rateLimitWarns(state)}>{#if rateLimitWarns(state)}<span aria-hidden="true">⚠</span>{:else if state === 'shared'}<span aria-hidden="true">✓</span>{/if}{t(rateLimitLabelKey(state))}</span></strong>
  <small>{t(rateLimitDetailKey(state))}</small>
  {#if status?.mode === 'shared'}
    <small>{t('admin.rateLimits.counts', { requests: formatNumber(status.requests ?? 0, lang()), errors: formatNumber(status.errors ?? 0, lang()), fallbacks: formatNumber(status.fallbacks ?? 0, lang()) })}</small>
    {#if status.last_error}
      <small class="err">{t('admin.rateLimits.lastError', { time: errorAt ? formatDateTime(errorAt, lang()) : '–' })} <code>{status.last_error}</code></small>
    {/if}
  {/if}
</div>

<style>
  .tile { display: grid; gap: 0.2rem; align-content: start; }
  .tile > span { color: var(--muted); font-size: 0.8rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.05em; }
  .tile strong { font-size: 1rem; }
  .pill.warn { background: color-mix(in srgb, var(--danger) 10%, var(--surface)); color: color-mix(in srgb, var(--danger) 85%, var(--text)); }
  .err code { font-family: var(--font-mono); word-break: break-all; }
</style>
