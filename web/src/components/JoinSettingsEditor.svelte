<script lang="ts">
  import { formatCode } from '../lib/code';
  import type { Settings } from '../lib/types';
  import { t } from '../state/i18n.svelte';
  import JoinCodeDialog from './JoinCodeDialog.svelte';

  // How people join: the session code (which presenters may change) and the
  // QR-only mode, where the screen shows a QR code instead of the code.
  let {
    settings,
    changed,
    code,
    presId,
    canPresent = false,
    oncode,
  }: { settings: Settings; changed: () => void; code: string; presId: string; canPresent?: boolean; oncode?: (code: string) => void } = $props();

  let open = $state(false);

  function setQROnly(on: boolean) {
    settings.join_qr_only = on || undefined;
    if (!on) settings.join_qr_rotate = undefined;
    changed();
  }
  function setRotate(on: boolean) {
    settings.join_qr_rotate = on || undefined;
    changed();
  }
</script>

<fieldset class="group join">
  <legend>{t('joincode.section')}</legend>
  <p class="cur">{t('joincode.current', { code: formatCode(code) })}</p>
  {#if canPresent}
    <button class="btn sm" type="button" onclick={() => (open = true)}>{t('joincode.change')}</button>
  {/if}
  <label class="check"><input type="checkbox" checked={!!settings.join_qr_only} aria-describedby="jq-hint" onchange={(e) => setQROnly((e.currentTarget as HTMLInputElement).checked)} />{t('joincode.qrOnly')}</label>
  <p class="hint" id="jq-hint">{t('joincode.qrOnlyHint')}</p>
  {#if settings.join_qr_only}
    <label class="check indent"><input type="checkbox" checked={!!settings.join_qr_rotate} onchange={(e) => setRotate((e.currentTarget as HTMLInputElement).checked)} />{t('joincode.qrRotate')}</label>
  {/if}
</fieldset>

{#if canPresent}
  <JoinCodeDialog bind:open {presId} onchange={(i) => oncode?.(i.code)} />
{/if}

<style>
  .join { display: grid; gap: 0.4rem; justify-items: start; border: 0; padding: 0; margin: 0 0 0.6rem; }
  .join legend { font-weight: 650; padding: 0; }
  .join .hint { margin: 0; }
  .indent { padding-left: 1.8rem; }
  .cur { margin: 0; font-weight: 650; }
</style>
