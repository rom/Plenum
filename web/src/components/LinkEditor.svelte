<script lang="ts">
  // A slide's links to other presentations: buttons in the presenter
  // console that move the live session to another presentation (its start
  // or one of its slides). Targets are checked for the current user: a
  // deleted, unshared or archived target, or a removed slide, is marked as
  // broken and can be chosen again.
  import { api } from '../lib/api';
  import { MAX_LABEL, MAX_LINKS, isBroken, linkRefs, problemKey, refKey, resolveLinks, targetText, type LinkInfo, type Picked, type SlideLink } from '../lib/links';
  import { localID } from '../lib/slides';
  import type { Slide } from '../lib/types';
  import { ask } from '../state/ask.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import LinkPicker from './LinkPicker.svelte';

  let { slide, changed, presId, readonly = false }: { slide: Slide; changed: () => void; presId: string; readonly?: boolean } = $props();

  let infos = $state(new Map<string, LinkInfo>());
  let picking = $state(false);
  // The link whose target is being changed ('' adds a new link).
  let editing = $state('');

  const links = $derived(slide.links ?? []);
  const wanted = $derived(linkRefs([{ links }]).map(refKey).join(' '));
  $effect(() => {
    void wanted;
    const refs = linkRefs([{ links }]);
    if (!refs.length) return;
    resolveLinks(api, refs)
      .then((m) => (infos = m))
      .catch(() => {});
  });
  const infoOf = (l: SlideLink) => infos.get(refKey({ presentation: l.presentation, slide: l.slide || undefined }));

  function add() {
    editing = '';
    picking = true;
  }
  function change(l: SlideLink) {
    editing = l.id;
    picking = true;
  }
  function picked(p: Picked) {
    const target = { presentation: p.presentation, slide: p.slide || undefined, title: p.title, slide_title: p.slide_title || undefined };
    if (editing) {
      slide.links = links.map((l) => (l.id === editing ? { ...l, ...target } : l));
    } else {
      slide.links = [...links, { id: localID(), ...target }];
    }
    changed();
  }
  async function remove(l: SlideLink) {
    if (!(await ask(t('links.removeConfirm'), { danger: true, confirm: t('links.remove') }))) return;
    slide.links = links.filter((x) => x.id !== l.id);
    if (!slide.links.length) delete slide.links;
    changed();
  }
  function setLabel(l: SlideLink, v: string) {
    slide.links = links.map((x) => (x.id === l.id ? { ...x, label: v.slice(0, MAX_LABEL) || undefined } : x));
    changed();
  }
</script>

<fieldset class="group links">
  <legend>{t('links.title')}</legend>
  <p class="hint">{t('links.hint')}</p>
  {#if links.length}
    <ul class="ll">
      {#each links as l, i (l.id)}
        {@const li = infoOf(l)}
        {@const broken = isBroken(li)}
        <li class:broken>
          <p class="tgt" id="lt-{l.id}">
            <Icon name={broken ? 'unlink' : 'link'} size={16} />
            <span>{targetText(l, li, t)}</span>
          </p>
          {#if problemKey(li)}<p class="status" role="status"><strong>{t(broken ? 'links.broken' : 'links.note')}</strong> {t(problemKey(li))}</p>{/if}
          <label class="field"><span>{t('links.label')} <small class="muted">({t('common.optional')})</small></span>
            <input value={l.label ?? ''} maxlength={MAX_LABEL} disabled={readonly} placeholder={li?.title || l.title || ''} aria-describedby="lt-{l.id}" oninput={(e) => setLabel(l, (e.currentTarget as HTMLInputElement).value)} />
          </label>
          {#if !readonly}
            <div class="row">
              <button class="btn sm" type="button" onclick={() => change(l)}><Icon name="edit" size={16} />{t('links.change')}<span class="sr-only"> ({t('links.number', { n: i + 1 })})</span></button>
              <button class="btn sm danger" type="button" onclick={() => remove(l)}><Icon name="trash" size={16} />{t('links.remove')}<span class="sr-only"> ({t('links.number', { n: i + 1 })})</span></button>
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
  {#if !readonly}
    <button class="btn sm" type="button" disabled={links.length >= MAX_LINKS} onclick={add}><Icon name="plus" size={16} />{t('links.add')}</button>
    {#if links.length >= MAX_LINKS}<p class="hint">{t('links.max', { count: MAX_LINKS })}</p>{/if}
  {/if}
</fieldset>

<LinkPicker bind:open={picking} exclude={presId} title={editing ? t('links.change') : t('links.add')} onpick={picked} />

<style>
  .links { display: grid; gap: 0.4rem; }
  .ll { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.6rem; }
  .ll li { display: grid; gap: 0.3rem; padding: 0.6rem 0.7rem; border: 1px solid var(--border); border-radius: var(--radius-sm); }
  .ll li.broken { border-color: var(--danger); border-style: dashed; }
  .tgt { display: flex; align-items: flex-start; gap: 0.4rem; margin: 0; font-weight: 650; overflow-wrap: anywhere; }
  .status { margin: 0; font-size: 0.9rem; }
  .ll .field { margin: 0; }
</style>
