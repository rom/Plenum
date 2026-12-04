<script lang="ts">
  // The sound library browser of the sound pickers: built-in effects and
  // music loops by category, with search, length, a preview play/stop
  // button per sound (one preview at a time on the page) and "Use"; and
  // the organisation's shared uploads. Everything is reachable with the
  // keyboard: the kind buttons, the filters, then per sound its preview
  // and "Use" buttons in reading order.
  import { onDestroy, onMount } from 'svelte';
  import { DEFAULT_VOLUME, type Sound } from '../lib/sound';
  import { descKey, EFFECT_CATEGORIES, formatSeconds, librarySrc, MUSIC_CATEGORIES, nameKey, searchLibrary, type LibraryItem, type LibraryKind } from '../lib/soundlib/index';
  import { filterOrgSounds, loadOrgSounds, unshareOrgSound, type OrgSound } from '../lib/orgsounds';
  import { previewer } from '../lib/soundpreview';
  import { formatMB } from '../lib/media';
  import { ask } from '../state/ask.svelte';
  import { toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  let {
    kind = 'cue',
    onpick,
    org = true,
  }: {
    /** cue: opens on effects; track: opens on music. */
    kind?: 'cue' | 'track';
    onpick: (s: Sound) => void;
    /** Offer the organisation's shared sounds. */
    org?: boolean;
  } = $props();

  const uid = $props.id();
  type Tab = LibraryKind | 'org';
  // svelte-ignore state_referenced_locally
  let tab = $state<Tab>(kind === 'track' ? 'music' : 'effect');
  let category = $state('');
  let text = $state('');
  let orgKind = $state<LibraryKind | ''>('');
  let orgList = $state<OrgSound[] | null>(null);
  let playing = $state<string | null>(null);

  const categories = $derived<readonly string[]>(tab === 'music' ? MUSIC_CATEGORIES : EFFECT_CATEGORIES);
  const items = $derived(tab === 'org' ? [] : searchLibrary({ kind: tab, category, text }, (k) => t(k)));
  const orgItems = $derived(tab === 'org' && orgList ? filterOrgSounds(orgList, orgKind, text) : []);
  const count = $derived(tab === 'org' ? orgItems.length : items.length);

  onMount(() => previewer.subscribe((src) => (playing = src)));
  onDestroy(() => {
    if (playing) previewer.stop();
  });

  function setTab(next: Tab) {
    tab = next;
    category = '';
    if (next === 'org' && !orgList) void loadOrgSounds().then((l) => (orgList = l.sounds));
  }

  function use(x: LibraryItem) {
    previewer.stop();
    onpick({ src: librarySrc(x.id), target: 'screen', volume: DEFAULT_VOLUME, loop: kind === 'track' ? x.loop : undefined });
  }
  function useOrg(s: OrgSound) {
    previewer.stop();
    onpick({ src: '/media/' + s.id, target: 'screen', volume: DEFAULT_VOLUME, loop: kind === 'track' ? s.kind === 'music' : undefined, title: s.title });
  }
  async function remove(s: OrgSound) {
    if (!(await ask(t('soundlib.org.removeConfirm', { name: s.title }), { title: t('soundlib.org.removeTitle'), confirm: t('soundlib.org.removeButton'), danger: true }))) return;
    try {
      await unshareOrgSound(s.id);
      orgList = (orgList ?? []).filter((x) => x.id !== s.id);
      toast(t('soundlib.org.removed'));
    } catch {
      toast(t('soundlib.org.removeError'), 'error');
    }
  }
</script>

<section class="slib" aria-labelledby="{uid}-h">
  <h3 id="{uid}-h" class="sr-only">{t('soundlib.title')}</h3>
  <div class="kinds" role="group" aria-label={t('soundlib.kinds')}>
    <button type="button" class="btn sm" class:on={tab === 'effect'} aria-pressed={tab === 'effect'} onclick={() => setTab('effect')}>{t('soundlib.tab.effect')}</button>
    <button type="button" class="btn sm" class:on={tab === 'music'} aria-pressed={tab === 'music'} onclick={() => setTab('music')}>{t('soundlib.tab.music')}</button>
    {#if org}<button type="button" class="btn sm" class:on={tab === 'org'} aria-pressed={tab === 'org'} onclick={() => setTab('org')}>{t('soundlib.tab.org')}</button>{/if}
  </div>
  <div class="filters">
    {#if tab === 'org'}
      <label class="field small"><span>{t('soundlib.kind')}</span>
        <select bind:value={orgKind}>
          <option value="">{t('soundlib.all')}</option>
          <option value="effect">{t('soundlib.tab.effect')}</option>
          <option value="music">{t('soundlib.tab.music')}</option>
        </select>
      </label>
    {:else}
      <label class="field small"><span>{t('soundlib.category')}</span>
        <select bind:value={category}>
          <option value="">{t('soundlib.all')}</option>
          {#each categories as c (c)}<option value={c}>{t('soundlib.cat.' + c)}</option>{/each}
        </select>
      </label>
    {/if}
    <label class="field small grow"><span>{t('soundlib.search')}</span><input type="search" bind:value={text} maxlength="100" autocomplete="off" /></label>
  </div>
  <p class="sr-only" role="status">{t('soundlib.count', { count })}</p>

  {#if tab === 'org' && orgList === null}
    <p class="muted">{t('common.loading')}</p>
  {:else if count === 0}
    <p class="muted">{tab === 'org' && !orgList?.length ? t('soundlib.org.empty') : t('soundlib.none')}</p>
  {:else}
    <ul class="items">
      {#if tab === 'org'}
        {#each orgItems as s (s.id)}
          {@const src = '/media/' + s.id}
          <li>
            <div class="info">
              <span class="name" id="{uid}-o-{s.id}">{s.title}</span>
              <span class="meta">{t('soundlib.kind.' + s.kind)} · {formatMB(s.size)}{#if s.added_by_name} · {t('soundlib.org.by', { name: s.added_by_name })}{/if}</span>
            </div>
            <div class="acts">
              <button type="button" class="btn sm ghost icon" aria-pressed={playing === src} aria-label={t(playing === src ? 'soundlib.stop' : 'soundlib.preview', { name: s.title })} title={t(playing === src ? 'soundlib.stop' : 'soundlib.preview', { name: s.title })} onclick={() => previewer.toggle(src)}>
                <Icon name={playing === src ? 'stop' : 'play'} size={16} />
              </button>
              <button type="button" class="btn sm" aria-describedby="{uid}-o-{s.id}" onclick={() => useOrg(s)}>{t('soundlib.use')}</button>
              {#if s.can_remove}
                <button type="button" class="btn sm ghost icon danger" aria-label={t('soundlib.org.remove', { name: s.title })} title={t('soundlib.org.remove', { name: s.title })} onclick={() => remove(s)}><Icon name="trash" size={16} /></button>
              {/if}
            </div>
          </li>
        {/each}
      {:else}
        {#each items as x (x.id)}
          {@const src = librarySrc(x.id)}
          {@const name = t(nameKey(x.id))}
          <li>
            <div class="info">
              <span class="name" id="{uid}-l-{x.id}">{name}</span>
              <span class="meta">{formatSeconds(x.seconds)}{#if x.loop} · {t('soundlib.loops')}{/if}</span>
              <span class="desc">{t(descKey(x.id))}</span>
            </div>
            <div class="acts">
              <button type="button" class="btn sm ghost icon" aria-pressed={playing === src} aria-label={t(playing === src ? 'soundlib.stop' : 'soundlib.preview', { name })} title={t(playing === src ? 'soundlib.stop' : 'soundlib.preview', { name })} onclick={() => previewer.toggle(src)}>
                <Icon name={playing === src ? 'stop' : 'play'} size={16} />
              </button>
              <button type="button" class="btn sm" aria-describedby="{uid}-l-{x.id}" onclick={() => use(x)}>{t('soundlib.use')}</button>
            </div>
          </li>
        {/each}
      {/if}
    </ul>
  {/if}
</section>

<style>
  .slib { display: grid; gap: 0.5rem; border: 1px solid var(--border); border-radius: 0.6rem; padding: 0.6rem; background: var(--surface); }
  .kinds { display: flex; gap: 0.3rem; flex-wrap: wrap; }
  .filters { display: flex; gap: 0.5rem; flex-wrap: wrap; align-items: end; }
  .filters .field { margin-bottom: 0; }
  .grow { flex: 1 1 10rem; }
  .items { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.15rem; max-height: 22rem; overflow: auto; }
  .items li { display: flex; gap: 0.5rem; align-items: center; justify-content: space-between; padding: 0.35rem 0.3rem; border-bottom: 1px solid var(--border); }
  .items li:last-child { border-bottom: 0; }
  .info { display: grid; min-width: 0; }
  .name { font-weight: 650; }
  .meta { font-size: 0.85rem; color: var(--muted); }
  .desc { font-size: 0.9rem; }
  .acts { display: flex; gap: 0.3rem; flex-shrink: 0; align-items: center; }
  @media (max-width: 30rem) {
    .items li { flex-wrap: wrap; }
  }
</style>
