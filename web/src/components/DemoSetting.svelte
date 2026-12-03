<script lang="ts">
  import { api } from '../lib/api';
  import { errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';

  // Organisation setting: whether presenters may start demo runs (a
  // simulated audience shown as a demo). Rehearsals stay available.
  let enabled = $state<boolean | null>(null);
  api.get<{ demo_enabled: boolean }>('/api/v1/admin/rehearsal/settings').then((r) => (enabled = r.demo_enabled)).catch(() => {});

  async function set(v: boolean) {
    try {
      const r = await api.put<{ demo_enabled: boolean }>('/api/v1/admin/rehearsal/settings', { demo_enabled: v });
      enabled = r.demo_enabled;
      toast(t(v ? 'rehearsal.demoOn' : 'rehearsal.demoOff'));
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }
</script>

{#if enabled !== null}
  <section class="card demo" aria-labelledby="demo-set">
    <h2 id="demo-set">{t('rehearsal.adminTitle')}</h2>
    <label class="check"><input type="checkbox" checked={enabled} onchange={(e) => set(e.currentTarget.checked)} />{t('rehearsal.adminDemo')}</label>
    <p class="muted small">{t('rehearsal.adminHint')}</p>
  </section>
{/if}

<style>
  .demo { margin-bottom: 1rem; }
  .demo h2 { font-size: 1.05rem; margin: 0 0 0.3rem; }
  .demo p { margin: 0; }
</style>
