<script lang="ts">
  // Saves the current slide (as a question or slide item), a selection of
  // quiz slides (as a quiz set) or the whole presentation (as a template)
  // to the content catalogue. Personal items are private drafts; unit and
  // organisation scopes are offered only to people who may publish there.
  import Modal from './Modal.svelte';
  import { api } from '../lib/api';
  import type { CatalogueItem, CatalogueList, Presentation } from '../lib/types';
  import { isInteractive } from '../lib/slides';
  import { maxDifficulty, parseTags } from '../lib/catalogue';
  import { languageNames, supported } from '../lib/i18n';
  import { templateCategories } from '../lib/gallery';
  import { errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';

  let { open = $bindable(false), pres, sel, mode = 'slide' }: { open?: boolean; pres: Presentation; sel: number; mode?: 'slide' | 'quiz' | 'template' } = $props();

  let kind = $state('question');
  let title = $state('');
  let description = $state('');
  let scope = $state('personal');
  let unit = $state('');
  let tags = $state('');
  let difficulty = $state(0);
  let topic = $state('');
  let objective = $state('');
  let language = $state('en');
  let category = $state('other');
  let submit = $state(false);
  let quizIds = $state<string[]>([]);
  let can = $state<CatalogueList['can'] | null>(null);
  let busy = $state(false);
  let error = $state('');

  const quizSlides = $derived(pres.slides.filter((s) => s.type === 'quiz'));
  const cur = $derived(pres.slides[Math.min(sel, pres.slides.length - 1)]);

  $effect(() => {
    if (!open) return;
    error = '';
    submit = false;
    description = tags = topic = objective = '';
    difficulty = 0;
    scope = 'personal';
    language = pres.settings.language || 'en';
    if (mode === 'template') {
      kind = 'template';
      title = pres.title;
    } else if (mode === 'quiz') {
      kind = 'quiz';
      title = pres.title;
      quizIds = cur?.type === 'quiz' ? [cur.id] : quizSlides.map((s) => s.id);
    } else {
      kind = cur && isInteractive(cur.type) ? 'question' : 'slide';
      title = cur?.title ?? '';
    }
    api.get<CatalogueList>('/api/v1/catalogue?limit=1').then((l) => (can = l.can)).catch(() => (can = null));
  });

  function toggleQuiz(id: string) {
    quizIds = quizIds.includes(id) ? quizIds.filter((x) => x !== id) : [...quizIds, id];
  }

  async function save() {
    busy = true;
    error = '';
    try {
      const slideIDs = kind === 'quiz' ? pres.slides.filter((s) => quizIds.includes(s.id)).map((s) => s.id) : kind === 'template' ? [] : [cur.id];
      const it = await api.post<CatalogueItem>('/api/v1/presentations/' + pres.id + '/catalogue', {
        kind, title: title.trim(), description, scope, unit_id: scope === 'unit' ? unit : '', tags: parseTags(tags), difficulty, topic, objective, language,
        category: kind === 'template' ? category : '', slide_ids: slideIDs, submit,
      });
      toast(t(it.status === 'review' ? 'catalogue.savedReview' : 'catalogue.saved', { title: it.title }));
      open = false;
    } catch (e) {
      error = errorText(e, t('common.error'));
    } finally {
      busy = false;
    }
  }
</script>

<Modal bind:open title={t(mode === 'template' ? 'catalogue.saveTemplate' : mode === 'quiz' ? 'catalogue.saveQuiz' : 'catalogue.saveSlide')}>
  <form id="cat-save-form" onsubmit={(e) => { e.preventDefault(); save(); }}>
    <p class="muted">{t('catalogue.saveHint')}</p>
    {#if mode === 'slide' && cur && isInteractive(cur.type)}
      <fieldset class="group">
        <legend>{t('catalogue.kind')}</legend>
        <label class="check"><input type="radio" name="cat-kind" value="question" bind:group={kind} />{t('catalogue.kind.question')}</label>
        <label class="check"><input type="radio" name="cat-kind" value="slide" bind:group={kind} />{t('catalogue.kind.slide')}</label>
      </fieldset>
    {/if}
    {#if mode === 'quiz'}
      <fieldset class="group">
        <legend>{t('catalogue.quizSlides')}</legend>
        {#each quizSlides as s (s.id)}
          <label class="check"><input type="checkbox" checked={quizIds.includes(s.id)} onchange={() => toggleQuiz(s.id)} />{s.title || t('editor.untitled')}</label>
        {:else}
          <p class="muted">{t('catalogue.noQuizSlides')}</p>
        {/each}
      </fieldset>
    {/if}
    <label class="field"><span>{t('editor.title')}</span><input bind:value={title} maxlength="200" required /></label>
    <label class="field"><span>{t('gallery.description')} <small class="muted">({t('common.optional')})</small></span><textarea bind:value={description} maxlength="1000" rows="2"></textarea></label>
    <div class="grid">
      <label class="field"><span>{t('catalogue.scope')}</span>
        <select bind:value={scope}>
          <option value="personal">{t('catalogue.scope.personal')}</option>
          {#if can?.units.length}<option value="unit">{t('catalogue.scope.unit')}</option>{/if}
          {#if can?.publish_org}<option value="org">{t('catalogue.scope.org')}</option>{/if}
        </select>
      </label>
      {#if scope === 'unit'}
        <label class="field"><span>{t('catalogue.unit')}</span>
          <select bind:value={unit} required><option value="" disabled>—</option>{#each can?.units ?? [] as u (u.id)}<option value={u.id}>{u.name}</option>{/each}</select>
        </label>
      {/if}
      <label class="field"><span>{t('gallery.language')}</span>
        <select bind:value={language}>{#each supported as l (l)}<option value={l}>{languageNames[l]}</option>{/each}</select>
      </label>
      {#if kind === 'template'}
        <label class="field"><span>{t('gallery.category')}</span>
          <select bind:value={category}>{#each templateCategories as c (c)}<option value={c}>{t('gallery.cat.' + c)}</option>{/each}</select>
        </label>
      {/if}
      <label class="field"><span>{t('catalogue.difficulty')}</span>
        <select bind:value={difficulty}><option value={0}>—</option>{#each Array.from({ length: maxDifficulty }, (_, i) => i + 1) as d (d)}<option value={d}>{d}</option>{/each}</select>
      </label>
      <label class="field"><span>{t('catalogue.topic')}</span><input bind:value={topic} maxlength="64" /></label>
    </div>
    <label class="field"><span>{t('catalogue.objective')}</span><input bind:value={objective} maxlength="200" /></label>
    <label class="field"><span>{t('catalogue.tags')}</span><input bind:value={tags} maxlength="300" placeholder={t('catalogue.tagsHint')} /></label>
    <label class="check"><input type="checkbox" bind:checked={submit} />{t('catalogue.submitNow')}</label>
    {#if error}<p class="error-text" role="alert">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (open = false)}>{t('common.cancel')}</button>
    <button class="btn primary" type="submit" form="cat-save-form" disabled={busy || !title.trim() || (kind === 'quiz' && !quizIds.length) || (scope === 'unit' && !unit)}>{t('catalogue.save')}</button>
  {/snippet}
</Modal>

<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 0 0.8rem; }
  textarea { width: 100%; }
  .group { border: 0; padding: 0; margin: 0 0 0.6rem; display: grid; gap: 0.2rem; }
  .group legend { font-weight: 650; margin-bottom: 0.2rem; }
</style>
