<script lang="ts">
  // "Next presentation": the presentation that follows this one when the
  // presenter passes the last slide or ends the session, offered with a
  // button or started after a countdown. A chain that comes back to this
  // presentation is saved only after the user confirms the loop.
  import { api } from '../lib/api';
  import { DEFAULT_DELAY, MAX_AUTO_HOPS, MAX_DELAY, MIN_DELAY, checkChain, clampDelay, isBroken, problemKey, resolveLinks, type LinkInfo, type Picked } from '../lib/links';
  import type { Settings } from '../lib/types';
  import { ask } from '../state/ask.svelte';
  import { errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';
  import LinkPicker from './LinkPicker.svelte';

  let { settings, changed, presId, readonly = false }: { settings: Settings; changed: () => void; presId: string; readonly?: boolean } = $props();

  let picking = $state(false);
  let info = $state<LinkInfo | undefined>();
  const next = $derived(settings.next);
  $effect(() => {
    const id = next?.presentation;
    info = undefined;
    if (!id) return;
    resolveLinks(api, [{ presentation: id }])
      .then((m) => (info = m.get(id + '/')))
      .catch(() => {});
  });
  const broken = $derived(isBroken(info));
  const title = $derived(info?.title || next?.title || t('links.unknown'));

  async function picked(p: Picked) {
    let loop = false;
    try {
      const r = await checkChain(api, presId, p.presentation);
      if (r.loop) {
        if (!(await ask(t('chain.loopConfirm', { path: r.path.join(' › ') }), { confirm: t('chain.loopAllow') }))) return;
        loop = true;
      }
    } catch (e) {
      toast(errorText(e, t('chain.checkFailed')), 'error');
      return;
    }
    settings.next = { presentation: p.presentation, title: p.title, start: next?.start ?? '', delay: next?.delay, allow_loop: loop || undefined };
    changed();
  }
  async function remove() {
    if (!(await ask(t('chain.removeConfirm'), { danger: true, confirm: t('chain.remove') }))) return;
    delete settings.next;
    changed();
  }
  function setStart(auto: boolean) {
    if (!settings.next) return;
    settings.next = { ...settings.next, start: auto ? 'auto' : '', delay: auto ? (settings.next.delay ?? DEFAULT_DELAY) : undefined };
    changed();
  }
  function setDelay(v: string) {
    if (!settings.next) return;
    settings.next = { ...settings.next, delay: clampDelay(parseInt(v, 10)) };
    changed();
  }
</script>

<fieldset class="group chain" disabled={readonly}>
  <legend>{t('chain.title')}</legend>
  <p class="hint">{t('chain.hint')}</p>
  {#if next}
    <div class="tgt" class:broken>
      <p class="name" id="chain-target"><Icon name={broken ? 'unlink' : 'link'} size={16} /><span>{t('chain.target', { title })}</span></p>
      {#if problemKey(info)}<p class="status" role="status"><strong>{t(broken ? 'links.broken' : 'links.note')}</strong> {t(problemKey(info))}</p>{/if}
      {#if next.allow_loop}<p class="hint">{t('chain.loopNote', { count: MAX_AUTO_HOPS })}</p>{/if}
    </div>
    <fieldset class="sub">
      <legend class="sr-only">{t('chain.when')}</legend>
      <label class="check"><input type="radio" name="chain-start" checked={next.start !== 'auto'} onchange={() => setStart(false)} />{t('chain.startButton')}</label>
      <label class="check"><input type="radio" name="chain-start" checked={next.start === 'auto'} onchange={() => setStart(true)} />{t('chain.startAuto')}</label>
      {#if next.start === 'auto'}
        <label class="field small indent"><span>{t('chain.delay')}</span>
          <input type="number" min={MIN_DELAY} max={MAX_DELAY} value={next.delay ?? DEFAULT_DELAY} aria-describedby="chain-delay-hint" onchange={(e) => setDelay((e.currentTarget as HTMLInputElement).value)} />
          <span class="hint" id="chain-delay-hint">{t('chain.delayHint', { min: MIN_DELAY, max: MAX_DELAY })}</span>
        </label>
      {/if}
    </fieldset>
    {#if !readonly}
      <div class="row">
        <button class="btn sm" type="button" aria-describedby="chain-target" onclick={() => (picking = true)}><Icon name="edit" size={16} />{t('chain.change')}</button>
        <button class="btn sm danger" type="button" onclick={remove}><Icon name="trash" size={16} />{t('chain.remove')}</button>
      </div>
    {/if}
  {:else if !readonly}
    <button class="btn sm" type="button" onclick={() => (picking = true)}><Icon name="plus" size={16} />{t('chain.choose')}</button>
  {/if}
</fieldset>

<LinkPicker bind:open={picking} exclude={presId} title={t('chain.title')} slides={false} onpick={picked} />

<style>
  .chain { display: grid; gap: 0.4rem; }
  .tgt { display: grid; gap: 0.2rem; padding: 0.5rem 0.7rem; border: 1px solid var(--border); border-radius: var(--radius-sm); }
  .tgt.broken { border-color: var(--danger); border-style: dashed; }
  .name { display: flex; align-items: flex-start; gap: 0.4rem; margin: 0; font-weight: 650; overflow-wrap: anywhere; }
  .status { margin: 0; font-size: 0.9rem; }
  .sub { border: 0; padding: 0; margin: 0; display: grid; gap: 0.2rem; }
</style>
