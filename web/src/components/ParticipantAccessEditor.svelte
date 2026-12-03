<script lang="ts">
  import { untrack } from 'svelte';
  import type { Settings } from '../lib/types';
  import { invalidDomains, splitLines, splitList } from '../lib/org';
  import { app } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';

  // Participant access (exam mode). Open is the default and needs no login;
  // "sso" makes participants sign in with the organisation's identity
  // provider first. Only a pseudonym per presentation is stored.
  let { settings, changed }: { settings: Settings; changed: () => void } = $props();

  const sso = $derived(settings.participant_access === 'sso');
  const provider = $derived(app.info?.oidc ?? '');
  // Editing copies (the textareas keep what the user typed).
  let domainsText = $state(untrack(() => (settings.access_domains ?? []).join(', ')));
  let groupsText = $state(untrack(() => (settings.access_groups ?? []).join('\n')));
  const bad = $derived(invalidDomains(splitList(domainsText, true)));

  function setMode(v: 'open' | 'sso') {
    settings.participant_access = v === 'sso' ? 'sso' : '';
    if (v === 'open') {
      settings.access_domains = [];
      settings.access_groups = [];
    } else {
      settings.access_domains = splitList(domainsText, true);
      settings.access_groups = splitLines(groupsText);
    }
    changed();
  }
  function setDurable(on: boolean) {
    settings.durable_answers = on || undefined;
    changed();
  }
  function setDomains() {
    settings.access_domains = splitList(domainsText, true);
    changed();
  }
  function setGroups() {
    settings.access_groups = splitLines(groupsText);
    changed();
  }
</script>

<fieldset class="group">
  <legend>{t('editor.access')}</legend>
  <label class="check"><input type="radio" name="participant-access" checked={!sso} onchange={() => setMode('open')} />{t('editor.access.open')}</label>
  <label class="check"><input type="radio" name="participant-access" checked={sso} disabled={!provider && !sso} onchange={() => setMode('sso')} />{t('editor.access.sso')}</label>
  {#if !provider}<p class="muted small">{t('editor.access.noProvider')}</p>{/if}
  {#if sso}
    <p class="note small" id="access-note">{t('editor.access.note')}</p>
    <label class="field"><span>{t('editor.access.domains')}</span>
      <input bind:value={domainsText} onchange={setDomains} placeholder="school.example" aria-describedby="access-domains-hint" aria-invalid={bad.length > 0} />
    </label>
    <p class="muted small" id="access-domains-hint">{t('editor.access.domainsHint')}</p>
    {#if bad.length}<p class="error-text small" role="alert">{t('editor.access.badDomains', { list: bad.join(', ') })}</p>{/if}
    <label class="field"><span>{t('editor.access.groups')}</span>
      <textarea rows="3" bind:value={groupsText} onchange={setGroups} aria-describedby="access-groups-hint"></textarea>
    </label>
    <p class="muted small" id="access-groups-hint">{t('editor.access.groupsHint')}</p>
  {/if}
  <!-- Durable answer receipts (binding votes); exam mode always has them. -->
  <label class="check">
    <input type="checkbox" checked={sso || !!settings.durable_answers} disabled={sso} aria-describedby="durable-hint" onchange={(e) => setDurable(e.currentTarget.checked)} />
    {t('editor.durable')}
  </label>
  <p class="muted small" id="durable-hint">{sso ? t('editor.durableExam') : t('editor.durableHint')}</p>
</fieldset>

<style>
  .small { font-size: 0.85rem; margin: 0.2rem 0; }
  .note { border-left: 3px solid var(--primary); padding-left: 0.6rem; }
</style>
