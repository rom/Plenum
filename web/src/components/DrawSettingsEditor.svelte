<script lang="ts">
  // Random questions from the content catalogue: every new session draws
  // its questions from a quiz set or by tags and difficulty. The draw is
  // fixed for the session and recorded with it.
  import { api } from '../lib/api';
  import type { CatalogueDraw, CatalogueList, Settings } from '../lib/types';
  import { maxDifficulty, parseTags } from '../lib/catalogue';
  import { relativeTime } from '../lib/format';
  import { lang, t } from '../state/i18n.svelte';

  let { settings, presentationId, changed }: { settings: Settings; presentationId: string; changed: () => void } = $props();

  let sets = $state<CatalogueList | null>(null);
  let draws = $state<CatalogueDraw[]>([]);
  let tagText = $state('');

  $effect(() => {
    tagText = (settings.draw?.tags ?? []).join(', ');
  });
  $effect(() => {
    if (!settings.draw?.enabled) return;
    api.get<CatalogueList>('/api/v1/catalogue?kind=quiz&usable=1&limit=100&sort=title').then((l) => (sets = l)).catch(() => (sets = null));
    api.get<{ draws: CatalogueDraw[] }>('/api/v1/presentations/' + presentationId + '/draws').then((r) => (draws = r.draws ?? [])).catch(() => (draws = []));
  });

  function set(patch: Partial<NonNullable<Settings['draw']>>) {
    settings.draw = { enabled: false, count: 5, ...settings.draw, ...patch };
    changed();
  }
  const d = $derived(settings.draw);
  const last = $derived(draws.at(-1));
</script>

<fieldset class="group draw">
  <legend>{t('draw.title')}</legend>
  <label class="check"><input type="checkbox" checked={!!d?.enabled} onchange={(e) => set({ enabled: e.currentTarget.checked })} />{t('draw.enable')}</label>
  <p class="hint">{t('draw.hint')}</p>
  {#if d?.enabled}
    <label class="field"><span>{t('draw.source')}</span>
      <select value={d.source ?? ''} onchange={(e) => set({ source: e.currentTarget.value || undefined })}>
        <option value="">{t('draw.byTags')}</option>
        {#each sets?.items ?? [] as it (it.id)}<option value={it.id}>{it.title} ({t('dash.slides', { count: it.slides })})</option>{/each}
      </select>
    </label>
    {#if !d.source}
      <label class="field"><span>{t('catalogue.tags')}</span><input value={tagText} maxlength="200" placeholder={t('catalogue.tagsHint')} onchange={(e) => set({ tags: parseTags(e.currentTarget.value) })} /></label>
      <label class="field"><span>{t('catalogue.difficulty')}</span>
        <select value={d.difficulty ?? 0} onchange={(e) => set({ difficulty: Number(e.currentTarget.value) })}>
          <option value={0}>{t('catalogue.any')}</option>
          {#each Array.from({ length: maxDifficulty }, (_, i) => i + 1) as n (n)}<option value={n}>{n}</option>{/each}
        </select>
      </label>
    {/if}
    <label class="check"><input type="checkbox" checked={!!d.quiz_only} onchange={(e) => set({ quiz_only: e.currentTarget.checked })} />{t('draw.quizOnly')}</label>
    <label class="field"><span>{t('draw.count')}</span><input type="number" min="1" max="50" value={d.count} onchange={(e) => set({ count: Math.max(1, Math.min(50, Math.round(Number(e.currentTarget.value) || 5))) })} /></label>
    {#if last}
      <p class="hint" role="status">{t('draw.last', { count: last.items.length, when: relativeTime(last.created_at, Date.now(), lang()) })}: {last.items.map((x) => x.title).join(' · ')}</p>
    {/if}
  {/if}
</fieldset>

<style>
  .draw { display: grid; gap: 0.2rem; }
  .draw .field { margin: 0.2rem 0; }
</style>
