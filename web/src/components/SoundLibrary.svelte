<script lang="ts">
  // The sound library browser of the sound pickers, with tabs like the
  // picture library: built-in sound effects and music loops by category,
  // with search, length, a preview play/stop button per sound (one preview
  // at a time on the page, nothing plays by itself) and "Use"; and the
  // organisation's shared uploads. Everything is reachable with the
  // keyboard: the tabs (arrow keys, Home, End), the filters, then per
  // sound its preview and "Use" buttons in reading order.
  import { onDestroy, onMount } from 'svelte';
  import { DEFAULT_VOLUME, type Sound } from '../lib/sound';
  import { descKey, EFFECT_CATEGORIES, formatSeconds, librarySrc, MUSIC_CATEGORIES, nameKey, searchLibrary, type LibraryItem, type LibraryKind } from '../lib/soundlib/index';
  import { filterOrgSounds, loadOrgSounds, unshareOrgSound, type OrgSound } from '../lib/orgsounds';
  import { previewer } from '../lib/soundpreview';
  import { formatMB } from '../lib/media';
  import { ask } from '../state/ask.svelte';
  import { toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import { nextTab } from '../lib/integrations';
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

  const tabs = $derived<Tab[]>(org ? ['effect', 'music', 'org'] : ['effect', 'music']);
  const TAB_LABEL: Record<Tab, string> = { effect: 'soundlib.tab.effect', music: 'soundlib.tab.music', org: 'soundlib.tab.org' };
  function onTabKey(e: KeyboardEvent) {
    const n = nextTab(tabs, tab, e.key);
    if (!n) return;
    e.preventDefault();
    setTab(n);
    document.getElementById(`${uid}-tab-${n}`)?.focus();
  }

  const categories = $derived<readonly string[]>(tab === 'music' ? MUSIC_CATEGORIES : EFFECT_CATEGORIES);
  const items = $derived(tab === 'org' ? [] : searchLibrary({ kind: tab, category, text }, (k) => t(k)));
  const orgItems = $derived(tab === 'org' && orgList ? filterOrgSounds(orgList, orgKind, text) : []);
  const count = $derived(tab === 'org' ? orgItems.length : items.length);

  onMount(() => previewer.subscribe((src) => (playing = src)));
  onDestroy(() => {
    if (playing) previewer.stop();
  });

  function setTab(next: Tab) {
    if (next === tab) return;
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
  <div class="kinds" role="tablist" aria-label={t('soundlib.kinds')}>
    {#each tabs as k (k)}
      <button type="button" role="tab" id="{uid}-tab-{k}" aria-controls="{uid}-panel" aria-selected={tab === k} tabindex={tab === k ? 0 : -1} onkeydown={onTabKey} onclick={() => setTab(k)}>{t(TAB_LABEL[k])}</button>
    {/each}
  </div>
  <div class="panel" id="{uid}-panel" role="tabpanel" aria-labelledby="{uid}-tab-{tab}">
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
  </div>
</section>

<style>
  .slib { display: grid; gap: 0.5rem; border: 1px solid var(--border); border-radius: 0.6rem; padding: 0.6rem; background: var(--surface); }
  .kinds { display: flex; gap: 0.25rem; flex-wrap: wrap; border-bottom: 1px solid var(--border); }
  .kinds button { border: 0; background: none; color: var(--text); font: inherit; font-weight: 650; padding: 0.4rem 0.7rem; min-height: 44px; border-bottom: 3px solid transparent; cursor: pointer; }
  .kinds button[aria-selected='true'] { border-bottom-color: var(--primary); }
  .panel { display: grid; gap: 0.5rem; }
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
