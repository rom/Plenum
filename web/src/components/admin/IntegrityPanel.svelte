<script lang="ts">
  import { api } from '../../lib/api';
  import { download, shortHash, type AuditVerify } from '../../lib/compliance';
  import { errorText, toast } from '../../state/app.svelte';
  import { t } from '../../state/i18n.svelte';
  import Icon from '../Icon.svelte';

  let status = $state<AuditVerify | null>(null);
  let busy = $state(false);

  async function verify() {
    busy = true;
    try {
      status = await api.get<AuditVerify>('/api/v1/admin/audit/verify');
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    } finally {
      busy = false;
    }
  }
  verify();

  async function exportLog() {
    try {
      await download('/api/v1/admin/audit/export', 'plenum-audit.zip');
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
  async function exportKey() {
    try {
      await download('/api/v1/admin/audit/pubkey', 'plenum-audit.pub');
    } catch (err) {
      toast(errorText(err, t('common.error')), 'error');
    }
  }
</script>

<div class="grid2">
  <section class="card" aria-labelledby="chain-h">
    <h2 id="chain-h"><Icon name="shield" /> {t('integrity.chain')}</h2>
    {#if status}
      {@const c = status.chain}
      <p role="status">
        {#if c.ok}<span class="pill ok">{t('integrity.ok')}</span>{:else}<span class="pill live">{t('integrity.broken')}</span>{/if}
      </p>
      <dl class="kv">
        <dt>{t('integrity.entries')}</dt><dd>{c.entries}</dd>
        <dt>{t('integrity.head')}</dt><dd><code title={c.head_hash}>#{c.head_seq} {shortHash(c.head_hash)}</code></dd>
        {#if c.purged}<dt>{t('integrity.startsAt')}</dt><dd>#{c.first_seq}</dd>{/if}
        {#if c.break}<dt>{t('integrity.firstBreak')}</dt><dd>#{c.break.seq}: {c.break.reason}</dd>{/if}
      </dl>
    {:else}
      <p class="muted">{busy ? t('common.loading') : '—'}</p>
    {/if}
    <button class="btn" onclick={verify} disabled={busy}><Icon name="reset" size={18} />{t('integrity.verifyNow')}</button>
  </section>
  <section class="card" aria-labelledby="sign-h">
    <h2 id="sign-h"><Icon name="lock" /> {t('integrity.signing')}</h2>
    {#if status?.signing.configured}
      <p><span class="pill ok">{t('integrity.signed')}</span> <code>{status.signing.key_id}</code></p>
      <button class="btn" onclick={exportKey}><Icon name="download" size={18} />{t('integrity.publicKey')}</button>
    {:else if status}
      <p><span class="pill">{t('integrity.unsigned')}</span></p>
      <p class="muted">{t('integrity.unsignedHint')}</p>
    {/if}
    <p class="muted">{t('integrity.exportHint')}</p>
    <p><code>plenum audit verify plenum-audit.zip -pubkey plenum-audit.pub</code></p>
    <button class="btn primary" onclick={exportLog}><Icon name="download" size={18} />{t('integrity.export')}</button>
  </section>
</div>

<style>
  .grid2 { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 1rem; }
  h2 { display: flex; align-items: center; gap: 0.5rem; font-size: 1.1rem; }
  .kv { display: grid; grid-template-columns: auto 1fr; gap: 0.35rem 1rem; margin: 0 0 1rem; }
  .kv dt { color: var(--muted); }
  .kv dd { margin: 0; font-weight: 650; word-break: break-all; }
</style>
