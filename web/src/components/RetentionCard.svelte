<script lang="ts">
  import { api } from '../lib/api';
  import { retentionChoice, retentionDays, retentionText, validateRetention, type Retention, type RetentionChoice } from '../lib/compliance';
  import { errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let { id }: { id: string } = $props();
  let r = $state<Retention | null>(null);
  let choice = $state<RetentionChoice>('inherit');
  let days = $state(30);
  let error = $state('');

  async function load() {
    try {
      r = await api.get<Retention>(`/api/v1/presentations/${id}/retention`);
      choice = retentionChoice(r.days);
      if (r.days > 0) days = r.days;
    } catch {
      r = null;
    }
  }
  load();

  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!r) return;
    error = validateRetention(choice, days, r) ? t(validateRetention(choice, days, r), { min: r.min_days, max: r.max_days }) : '';
    if (error) return;
    try {
      r = await api.put<Retention>(`/api/v1/presentations/${id}/retention`, { days: retentionDays(choice, days) });
      toast(t('common.saved'));
    } catch (err) {
      error = errorText(err, t('common.error'));
    }
  }
  const summary = $derived(r ? retentionText(r) : null);
</script>

{#if r}
  <section class="card" aria-labelledby="ret-h">
    <h2 id="ret-h"><Icon name="timer" /> {t('retention.title')}</h2>
    {#if summary}<p>{t(summary.key, summary.params)}</p>{/if}
    {#if r.held}<p><span class="pill live">{t('retention.held')}</span></p>{/if}
    {#if r.allow_override}
      <form onsubmit={save}>
        <fieldset>
          <legend>{t('retention.choose')}</legend>
          <label class="check"><input type="radio" name="ret" value="inherit" bind:group={choice} />{t('retention.inherit', { count: r.global_days })}</label>
          <label class="check"><input type="radio" name="ret" value="days" bind:group={choice} />{t('retention.custom')}</label>
          {#if choice === 'days'}
            <label class="field days"><span>{t('retention.days')}</span><input type="number" min={r.min_days || 1} max={r.max_days || 36500} bind:value={days} aria-describedby="ret-hint" /></label>
            {#if r.min_days || r.max_days}<small id="ret-hint" class="hint">{t('retention.range', { min: r.min_days || 1, max: r.max_days || 36500 })}</small>{/if}
          {/if}
          {#if r.allow_forever}<label class="check"><input type="radio" name="ret" value="forever" bind:group={choice} />{t('retention.forever')}</label>{/if}
        </fieldset>
        {#if error}<p class="error-text" role="alert">{error}</p>{/if}
        <button class="btn" type="submit">{t('common.save')}</button>
      </form>
    {/if}
  </section>
{/if}

<style>
  h2 { display: flex; gap: 0.4rem; align-items: center; font-size: 1.1rem; }
  fieldset { border: 0; padding: 0; margin: 0 0 0.75rem; display: grid; gap: 0.3rem; }
  legend { font-weight: 700; margin-bottom: 0.3rem; }
  .days { max-width: 12rem; }
</style>
