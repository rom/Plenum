<script lang="ts">
  // Publishes a snapshot of a presentation to the organisation's template
  // gallery (needs the template.publish permission and share rights).
  import Modal from './Modal.svelte';
  import { api } from '../lib/api';
  import { languageNames, supported } from '../lib/i18n';
  import { errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import { templateCategories as categories } from '../lib/gallery';

  let { open = $bindable(false), presentationId, title, language }: { open?: boolean; presentationId: string; title: string; language: string } = $props();

  let name = $state('');
  let description = $state('');
  let category = $state('');
  let lang = $state('en');
  let busy = $state(false);
  let error = $state('');

  $effect(() => {
    if (open) {
      name = title;
      description = '';
      category = '';
      lang = language || 'en';
      error = '';
    }
  });

  async function publish() {
    if (!category) {
      error = t('gallery.category');
      return;
    }
    busy = true;
    error = '';
    try {
      await api.post('/api/v1/presentations/' + presentationId + '/publish', { title: name, description, category, language: lang });
      toast(t('gallery.published'));
      open = false;
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }
</script>

<Modal bind:open title={t('gallery.publish')}>
  <form id="publish-form" onsubmit={(e) => { e.preventDefault(); publish(); }}>
    <p class="muted">{t('gallery.publishHint')}</p>
    <label class="field"><span>{t('editor.title')}</span><input bind:value={name} maxlength="200" required /></label>
    <label class="field"><span>{t('gallery.description')} <small class="muted">({t('common.optional')})</small></span><textarea bind:value={description} maxlength="1000" rows="3"></textarea></label>
    <div class="row">
      <label class="field"><span>{t('gallery.category')}</span>
        <select bind:value={category} required aria-invalid={error && !category ? 'true' : undefined}>
          <option value="" disabled>—</option>
          {#each categories as c (c)}<option value={c}>{t('gallery.cat.' + c)}</option>{/each}
        </select>
      </label>
      <label class="field"><span>{t('gallery.language')}</span>
        <select bind:value={lang}>{#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}</select>
      </label>
    </div>
    {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
    <button class="btn primary" type="submit" form="publish-form" disabled={busy || !name.trim()}>{t('gallery.publish')}</button>
  {/snippet}
</Modal>

<style>
  .row { display: grid; grid-template-columns: 1fr 1fr; gap: 0.8rem; }
  textarea { width: 100%; }
</style>
