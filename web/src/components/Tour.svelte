<script lang="ts">
  // The welcome tour (lib/tour.ts): a modal dialog that walks through the
  // dashboard, outlining the part each step is about. Finishing or
  // skipping it is stored on the server (all the user's devices); closing
  // it puts it off until the next visit, or for good with "Don't show again".
  import { onMount, tick } from 'svelte';
  import { api } from '../lib/api';
  import { app, errorText, toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import { DOCK_HEIGHT, DOCK_WIDTH, placeCard, ring, tourKey, tourSession, tourSteps, visibleRect, TOUR_LATER_KEY, type Placement, type Rect } from '../lib/tour';
  import Icon from './Icon.svelte';

  let { onclose }: { onclose: () => void } = $props();

  const steps = $derived(tourSteps(app.me?.permissions ?? [], app.me?.user.role ?? ''));
  let i = $state(0);
  let dontShow = $state(false);
  let rect = $state<Rect | null>(null);
  let place = $state<Placement>({ mode: 'center', top: 0, left: 0 });
  let live = $state('');
  let dlg: HTMLDialogElement | undefined = $state();
  let card: HTMLElement | undefined = $state();
  let nextBtn: HTMLButtonElement | undefined = $state();
  let closing = false;

  const step = $derived(steps[Math.min(i, steps.length - 1)]);
  const last = $derived(i >= steps.length - 1);
  const product = $derived(app.info?.product_name || 'Plenum');
  const text = (k: string) => t(k, { product });

  function target(): HTMLElement | null {
    return step.target ? document.querySelector<HTMLElement>(`[data-tour="${step.target}"]`) : null;
  }

  function measure() {
    if (!card) return;
    const r = target()?.getBoundingClientRect();
    rect = visibleRect(r) ? ring(r) : null;
    place = placeCard(rect, { width: card.offsetWidth, height: card.offsetHeight }, { width: window.innerWidth, height: window.innerHeight });
  }

  // Scrolls the element into view when it is not: to the middle, or to
  // the top when the card is docked at the bottom (phones, high zoom).
  function reveal() {
    const el = target();
    const r = el?.getBoundingClientRect();
    if (!el || !visibleRect(r)) return;
    const docked = place.mode === 'dock' || window.innerWidth < DOCK_WIDTH || window.innerHeight < DOCK_HEIGHT;
    const bottom = docked ? window.innerHeight * 0.4 : window.innerHeight;
    if (r.top >= 0 && r.left >= 0 && r.bottom <= bottom && r.right <= window.innerWidth) return;
    el.scrollIntoView({ block: docked ? 'start' : 'center', inline: 'nearest', behavior: 'auto' });
  }

  let frame = 0;
  function remeasure() {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(measure);
  }

  async function show(n: number, announce = true) {
    i = Math.max(0, Math.min(steps.length - 1, n));
    await tick();
    reveal();
    measure();
    if (announce) live = `${t('tour.progress', { n: i + 1, total: steps.length })}. ${text(step.title)}. ${text(step.body)}`;
    // Back disappears on the first step: keep the focus in the dialog.
    if (!dlg?.contains(document.activeElement) || document.activeElement === document.body) nextBtn?.focus();
  }

  async function markDone() {
    try {
      const r = await api.put<{ tour_done: number }>('/api/v1/auth/tour', { done: true });
      if (app.me) app.me.user.tour_done = r.tour_done;
    } catch (e) {
      toast(errorText(e, t('common.error')), 'error');
    }
  }

  async function finish(how: 'done' | 'skip' | 'later') {
    if (closing) return;
    closing = true;
    tourSession.set(TOUR_LATER_KEY, '1');
    if (how !== 'later' || dontShow) await markDone();
    dlg?.close();
    onclose();
    if (window.scrollX) window.scrollTo({ left: 0, top: window.scrollY, behavior: 'auto' });
    document.getElementById('main')?.focus();
    if (how === 'done') toast(t('tour.finished'));
    else if (how === 'skip' || dontShow) toast(t('tour.skipped'));
  }

  function keydown(e: KeyboardEvent) {
    const el = e.target as HTMLElement;
    const inField = el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT';
    const a = tourKey(e.key, inField);
    if (!a) return;
    e.preventDefault();
    if (a === 'next' && !last) show(i + 1);
    if (a === 'back' && i > 0) show(i - 1);
  }

  onMount(() => {
    dlg?.showModal();
    show(0, false).then(() => nextBtn?.focus());
    const ro = new ResizeObserver(remeasure);
    if (card) ro.observe(card);
    window.addEventListener('resize', remeasure);
    window.addEventListener('scroll', remeasure, true);
    return () => {
      ro.disconnect();
      cancelAnimationFrame(frame);
      window.removeEventListener('resize', remeasure);
      window.removeEventListener('scroll', remeasure, true);
    };
  });
</script>

<dialog
  bind:this={dlg}
  class="tour"
  class:spot={!!rect}
  aria-labelledby="tour-title"
  aria-describedby="tour-progress tour-body"
  data-step={step.id}
  oncancel={(e) => { e.preventDefault(); finish('later'); }}
  onkeydown={keydown}
>
  {#if rect}
    <div class="ring" aria-hidden="true" style:top="{rect.top}px" style:left="{rect.left}px" style:width="{rect.width}px" style:height="{rect.height}px"></div>
  {/if}
  <div
    bind:this={card}
    class="card tcard at-{place.mode}"
    style:top={place.mode === 'float' ? `${place.top}px` : undefined}
    style:left={place.mode === 'float' ? `${place.left}px` : undefined}
  >
    <header>
      <p id="tour-progress" class="progress">{t('tour.progress', { n: i + 1, total: steps.length })}</p>
      <button class="btn ghost icon" type="button" aria-label={t('tour.close')} title={t('tour.close')} onclick={() => finish('later')}><Icon name="x" /></button>
    </header>
    <h2 id="tour-title">{text(step.title)}</h2>
    <p id="tour-body" class="body">{text(step.body)}</p>
    {#if rect}<p class="where"><Icon name="arrow" size={16} />{t('tour.outlined')}</p>{/if}
    <label class="check"><input type="checkbox" bind:checked={dontShow} />{t('tour.dontShow')}</label>
    <footer>
      <button class="btn ghost" type="button" onclick={() => finish('skip')}>{t('tour.skip')}</button>
      <span class="spacer"></span>
      {#if i > 0}<button class="btn" type="button" onclick={() => show(i - 1)}>{t('tour.back')}</button>{/if}
      <button bind:this={nextBtn} class="btn primary" type="button" onclick={() => (last ? finish('done') : show(i + 1))}>{last ? t('tour.finish') : t('tour.next')}</button>
    </footer>
    <div class="sr-only" aria-live="polite" aria-atomic="true">{live}</div>
  </div>
</dialog>

<style>
  dialog.tour {
    position: fixed; inset: 0; width: 100vw; height: 100dvh; max-width: none; max-height: none;
    margin: 0; padding: 0; border: 0; background: transparent; color: var(--text); overflow: hidden;
  }
  dialog.tour::backdrop { background: rgb(10 10 30 / 0.5); }
  dialog.tour.spot::backdrop { background: transparent; }
  /* The outlined element: a thick ring in the theme's primary colour on a
     ring of the surface colour, with the rest of the page dimmed. The
     shape marks it, not the colour alone. */
  .ring {
    position: fixed; pointer-events: none; border-radius: var(--radius-sm);
    outline: 4px solid var(--primary); outline-offset: 0;
    box-shadow: 0 0 0 7px var(--surface), 0 0 0 9999px rgb(10 10 30 / 0.5);
    transition: top 0.2s var(--ease), left 0.2s var(--ease), width 0.2s var(--ease), height 0.2s var(--ease);
  }
  .tcard {
    position: fixed; width: min(26rem, 100vw - 1.5rem); max-height: calc(100dvh - 1.5rem); overflow: auto;
    padding: 1rem 1.2rem 1.1rem; background: var(--surface); color: var(--text); box-shadow: var(--shadow-lg);
    border: 2px solid var(--border); animation: rise 0.25s var(--ease);
  }
  .tcard.at-center { inset: 0; margin: auto; height: fit-content; }
  .tcard.at-dock {
    left: 0; right: 0; bottom: 0; width: auto; max-height: 60dvh; border-radius: var(--radius-lg) var(--radius-lg) 0 0;
    padding-bottom: max(1.1rem, env(safe-area-inset-bottom));
  }
  header { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; }
  .progress { margin: 0; color: var(--muted); font-weight: 650; font-size: 0.9rem; }
  h2 { margin: 0.2rem 0 0.4rem; font-size: 1.25rem; }
  .body { margin: 0 0 0.5rem; overflow-wrap: anywhere; }
  .where { display: flex; align-items: center; gap: 0.4rem; margin: 0 0 0.3rem; color: var(--muted); font-size: 0.9rem; }
  footer { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; margin-top: 0.4rem; }
  .spacer { flex: 1; }
  /* Room for the sticky header when an element is scrolled to the top. */
  :global([data-tour]) { scroll-margin-top: 5rem; }
  @media (forced-colors: active) {
    .ring { outline-color: Highlight; }
    .tcard { border-color: CanvasText; }
  }
</style>
