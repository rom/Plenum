<script lang="ts">
  import { art } from '../lib/artimg';
  import type { JoinView, QuestionView, QuizView, Results, Settings, Slide, SpecialView, TimerView, VideoView } from '../lib/types';
  import { app } from '../state/app.svelte';
  import VideoPlayer from './VideoPlayer.svelte';
  import { brandingVars, styleString } from '../lib/color';
  import { isInteractive, pinBoard } from '../lib/slides';
  import { audienceLang, audienceT, provideAudience } from '../state/audience.svelte';
  import { decorationOf, loadThemes, themes } from '../state/themes.svelte';
  import ResultsView from './ResultsView.svelte';
  import SpreadView from './SpreadView.svelte';
  import JoinBar from './JoinBar.svelte';
  import JoinQRImage from './JoinQRImage.svelte';
  import { displayHost, displayURL, formatCode, joinURL } from '../lib/code';
  import Countdown from './Countdown.svelte';
  import QAList from './QAList.svelte';
  import Reactions from './Reactions.svelte';
  import Icon from './Icon.svelte';
  import DataChartView from './DataChartView.svelte';
  import SlideTimer from './SlideTimer.svelte';
  import { fit } from '../lib/fit';
  import { viewOfSlide } from '../lib/special';
  import { logoPlace, logoShown, logoStyleOf, plateColor } from '../lib/logo';
  import SpecialScreen from './SpecialScreen.svelte';
  import ReplyZoom from './ReplyZoom.svelte';
  import { clampTop, keyTop, screenReplies, scrollsReplies, wheelSteps, zoomsReplies, type RepliesView } from '../lib/replynav';
  import SlideEffects from './SlideEffects.svelte';
  import { effectEmoji, titleVars, type FxStage, type Motion } from '../lib/effects';
  import { reactionSetFor } from '../lib/reactions';
  import { backgroundURL, effectiveBackground, effectiveBackgroundFx } from '../lib/background';
  import { overlayOf, type PictureStats } from '../lib/imagefx';
  import FxPicture from './FxPicture.svelte';

  let {
    slide,
    settings,
    results,
    resultsVisible = true,
    revealed = false,
    quiz,
    serverTime = 0,
    code = '',
    publicURL = '',
    questions = [],
    reactions,
    active = true,
    respondents = 0,
    preview = false,
    title = '',
    onword,
    timer,
    video,
    join,
    showQR = false,
    special,
    spread = false,
    replies,
    onscroll,
    onpick,
    onunzoom,
    pageKeys = false,
    fx,
  }: {
    slide: Slide | undefined;
    settings: Settings;
    results?: Results;
    resultsVisible?: boolean;
    revealed?: boolean;
    quiz?: QuizView;
    serverTime?: number;
    code?: string;
    publicURL?: string;
    questions?: QuestionView[];
    reactions?: Record<string, number>;
    active?: boolean;
    respondents?: number;
    preview?: boolean;
    title?: string;
    onword?: (w: string) => void;
    timer?: TimerView;
    video?: VideoView;
    join?: JoinView;
    showQR?: boolean;
    /** A start, pause or end screen (the frame's `special`); previews of such slides build their own. */
    special?: SpecialView;
    /** Also show the spread of the answers (the presenter chose "Spread on the big screen"). */
    spread?: boolean;
    /** The presenter's scroll position in the reply list and the zoomed reply (the frame's `replies`). */
    replies?: RepliesView;
    /** Set where the presenter operates the stage: scrolls the reply list for every big screen. */
    onscroll?: (top: number) => void;
    /** Set where the presenter operates the stage: zooms a reply on every big screen. */
    onpick?: (id: string) => void;
    /** Set where the presenter operates the stage: closes the zoomed reply. */
    onunzoom?: () => void;
    /** PageUp and PageDown also scroll the focused reply list (not on the big screen, where clickers send them). */
    pageKeys?: boolean;
    /** The slide's visual effect and the live state it follows (big screens only). */
    fx?: FxStage;
  } = $props();

  loadThemes();
  // Everything on the stage is for the audience: in the presentation's
  // language, also in the presenter's console preview and the editor.
  provideAudience(() => settings.language);
  const ta = audienceT();
  const audience = audienceLang();
  const lang = $derived(audience());
  // The slide's own background or the presentation's (lib/background.ts).
  // It is drawn with its transform (FxPicture) under the theme colour
  // (the overlay): the presenter's, or automatic from the picture's
  // brightness and the theme's text colour (lib/imagefx.ts).
  const bgRef = $derived(effectiveBackground(settings, active ? slide : undefined));
  const bgSrc = $derived(backgroundURL(bgRef));
  const bgFx = $derived(bgSrc ? effectiveBackgroundFx(settings, active ? slide : undefined) : undefined);
  let bgInfo = $state<(PictureStats & { w: number; h: number }) | undefined>();
  $effect(() => {
    const ref = bgRef;
    bgInfo = undefined;
    if (!ref.startsWith('bg:')) return;
    import('../lib/bglib').then((m) => {
      if (ref === bgRef) bgInfo = m.bgInfoOf(ref);
    });
  });
  const theme = $derived(themes.list.find((th) => th.name === settings.theme));
  const veil = $derived(bgSrc ? overlayOf(bgFx, theme ? { bg: theme.bg, text: theme.text } : undefined, bgInfo) : 0);
  const vars = $derived(styleString({ ...brandingVars(settings.primary_color, settings.accent_color), ...(bgSrc ? { '--bg-veil': String(veil) } : {}) }));
  const layout = $derived(settings.layout || 'classic');
  const showResults = $derived(!!slide && (slide.type === 'leaderboard' || (resultsVisible && isInteractive(slide.type))));
  const qrOnly = $derived(!!join?.qr_only && !!join.url);
  const visibleQs = $derived(questions.filter((q) => q.status === 'visible' || q.status === 'answered'));
  // The countdown, unless it is shown on phones only (the console has its
  // own clock for that).
  const showTimer = $derived(!!timer && !!slide && slide.type !== 'quiz' && slide.timer_show !== 'phones');
  // Fit-to-space: the walls drop their last items (oldest answers, least
  // upvoted questions) and say how many are not shown; everything else is
  // scaled down until it fits between the title and the footer.
  let dropped = $state(0);
  const isWall = $derived(slide?.type === 'qa' || (slide?.type === 'open_text' && showResults));
  // The start, pause or end screen to show: the live one (also over the
  // deck and before the session starts), or a preview of such a slide.
  const sp = $derived(special ?? (slide && active ? viewOfSlide(slide, serverTime || Date.now()) : undefined));
  // The logo: its place, size, opacity and plate (lib/logo.ts). The stage
  // keeps a band free for it on its side, so the slide never runs under it.
  const logoStyle = $derived(logoStyleOf(settings.logo_style));
  const logoAt = $derived(logoPlace(logoStyle.position));
  const showLogo = $derived(logoShown(settings, slide, !!sp?.overlay));
  // Reply lists (open text, reflections, Q&A): the presenter scrolls them
  // (the first reply shown) and zooms one reply (lib/replynav.ts).
  const replyItems = $derived(
    slide && zoomsReplies(slide.type)
      ? screenReplies({ type: slide.type, entries: results?.entries, questions, resultsVisible: showResults, revealed: results?.prediction?.phase === 'reflect' })
      : [],
  );
  const scrolls = $derived(!!slide && scrollsReplies(slide.type) && replyItems.length > 0);
  let localTop = $state<number | null>(null);
  $effect(() => {
    void replies?.top;
    void slide?.id;
    localTop = null;
  });
  const top = $derived(scrolls ? clampTop(localTop ?? replies?.top ?? 0, replyItems.length) : 0);
  const zoom = $derived(active && !sp && replies?.zoom && slide && zoomsReplies(slide.type) ? replies.zoom : undefined);
  const zoomArea = $derived(zoom?.area ? (results?.areas ?? []).find((a) => a.id === zoom.area)?.label ?? '' : '');
  let wheelCarry = 0;
  function scrollTo(next: number) {
    if (next === top) return;
    localTop = next;
    onscroll?.(next);
  }
  function onListKey(e: KeyboardEvent) {
    if (!scrolls || !onscroll) return;
    const next = keyTop(e.key, top, replyItems.length, 5, pageKeys);
    if (next === null) return;
    e.preventDefault();
    e.stopPropagation();
    toEnd = e.key === 'End';
    scrollTo(next);
  }
  // End shows the last page: when replies still do not fit there, move on
  // by as many as were left out, until the last one is on screen.
  let toEnd = false;
  function onHidden(n: number) {
    dropped = n;
    if (!toEnd) return;
    const next = clampTop(top + n, replyItems.length);
    if (n <= 0 || next === top) toEnd = false;
    else queueMicrotask(() => scrollTo(next));
  }
  function onListWheel(e: WheelEvent) {
    if (!scrolls || !onscroll) return;
    const w = wheelSteps(wheelCarry, e.deltaMode === 1 ? e.deltaY * 40 : e.deltaY);
    wheelCarry = w.carry;
    toEnd = false;
    if (w.steps) scrollTo(clampTop(top + w.steps, replyItems.length));
  }
  // Focus goes to the zoomed reply's close button when it was opened here,
  // and back to the reply when it closes.
  let opener: HTMLElement | null = null;
  let zoomedHere = $state(false);
  function pick(id: string, el: HTMLElement) {
    if (zoom?.id === id) {
      onunzoom?.();
      return;
    }
    opener = el;
    zoomedHere = true;
    onpick?.(id);
  }
  $effect(() => {
    if (zoom) return;
    zoomedHere = false;
    if (opener?.isConnected) opener.focus();
    opener = null;
  });
  const pickFn = $derived(onpick ? pick : undefined);
  const fitKey = $derived(`${slide?.id ?? ''}:${showResults}:${layout}:${top}`);
  // A shake or zoom of the slide content (an effect), as translate/scale so a frame's own transform stays.
  let motion = $state<Motion | null>(null);
</script>

{#snippet picture(s: Slide, cls: string)}
  {#if s.image_fx}<FxPicture src={s.image!} fx={s.image_fx} alt={s.image_alt ?? ''} class="img {cls}" />
  {:else}<img use:art={s.image} alt={s.image_alt ?? ''} class="img {cls}" />{/if}
{/snippet}

{#snippet player(s: Slide)}
  {#if s.video}<VideoPlayer video={s.video} mode={preview ? 'preview' : 'screen'} view={video} {serverTime} info={app.info?.video} />{/if}
{/snippet}

<div
  class="stage screen layout-{layout} logo-{logoStyle.size}"
  class:has-bg={!!bgSrc}
  class:logo-top={showLogo && logoAt.v === 'top'}
  class:logo-bottom={showLogo && logoAt.v === 'bottom'}
  class:logo-left={showLogo && logoAt.v === 'middle' && logoAt.h === 'left'}
  class:logo-right={showLogo && logoAt.v === 'middle' && logoAt.h === 'right'}
  class:logo-plated={(logoStyle.plate_opacity ?? 0) > 0}
  class:preview
  data-theme={settings.theme}
  data-font={settings.font}
  data-decoration={decorationOf(settings.theme)}
  style={vars}
  lang={lang}
>
  {#if bgSrc}<div class="bg-layer" data-bg-layer><FxPicture src={bgRef} fx={bgFx} mode="cover" size={bgInfo ? { w: bgInfo.w, h: bgInfo.h } : undefined} /></div>{/if}
  {#if settings.show_join_bar !== false && code && layout !== 'minimal' && sp?.kind !== 'start'}
    <JoinBar {code} {publicURL} qr={!preview} compact={preview} {join} />
  {/if}
  {#if showLogo}
    <div class="logo-layer"><span class="logo v-{logoAt.v} h-{logoAt.h}" style:background={plateColor(logoStyle)}><img use:art={settings.logo!} alt="" style:opacity={logoStyle.opacity < 100 ? logoStyle.opacity / 100 : undefined} /></span></div>
  {/if}
  {#if fx && slide}<SlideEffects {...fx} play={sp?.overlay ? undefined : fx.play} effect={sp?.overlay ? undefined : slide.effect} slide={slide.id} emoji={effectEmoji(reactionSetFor(settings, slide))} onmotion={(m) => (motion = m)} />{/if}

  <div
    class="frame body"
    class:fx-title={!!motion?.title}
    data-frame={settings.frame}
    style={styleString(titleVars(motion) ?? {})}
    style:translate={motion ? `${motion.x.toFixed(2)}px ${motion.y.toFixed(2)}px` : undefined}
    style:scale={motion ? motion.scale.toFixed(4) : undefined}
    style:opacity={motion?.opacity !== undefined ? motion.opacity.toFixed(3) : undefined}
  >
    {#if active && showTimer && slide?.type === 'content' && !sp}
      <div class="cclock"><SlideTimer timer={timer!} {serverTime} big={!preview} announce={!preview} /></div>
    {/if}
    {#if sp}
      <SpecialScreen view={sp} {serverTime} {code} {publicURL} {join} timer={!sp.overlay && showTimer ? timer : undefined} {preview} />
    {:else if !active}
      <div class="hero">
        <h1 class="title">{title}</h1>
        <p class="sub">{ta('screen.startingSoon')}</p>
        {#if qrOnly && !preview && !showQR}
          <div class="hero-qr"><JoinQRImage url={join!.url!} size={320} /></div>
        {/if}
      </div>
    {:else if !slide}
      <div class="hero"><h1 class="title">{ta('screen.ended')}</h1></div>
    {:else if slide.type === 'content' && slide.data_chart}
      <div class="content-chart" class:with-image={!!slide.image}>
        <header class="cc-head">
          {#if slide.title}<h1 class="title">{slide.title}</h1>{/if}
          {#if slide.body}<p class="text small">{slide.body}</p>{/if}
        </header>
        <div class="cc-main">
          <div class="cc-chart"><DataChartView chart={slide.data_chart} size="lg" {lang} /></div>
          {#if slide.image}{@render picture(slide, 'cc-img')}{/if}
        </div>
      </div>
    {:else if slide.type === 'content' && slide.video}
      <div class="content with-video">
        <div>
          <h1 class="title">{slide.title}</h1>
          {#if slide.body}<p class="text small">{slide.body}</p>{/if}
        </div>
        <div class="vid">{@render player(slide)}</div>
      </div>
    {:else if slide.type === 'content'}
      <div class="content" class:with-image={!!slide.image} use:fit={{ key: fitKey }}>
        <div>
          <h1 class="title">{slide.title}</h1>
          {#if slide.body}<p class="text">{slide.body}</p>{/if}
        </div>
        {#if slide.image}{@render picture(slide, '')}{/if}
      </div>
    {:else}
      <header class="head">
        <div class="htext">
          <h1 class="title">{slide.title}</h1>
          {#if slide.body && layout !== 'focus'}<p class="text small">{slide.body}</p>{/if}
          {#if slide.type === 'fill_blanks' && slide.cloze}<p class="text small">{slide.cloze}</p>{/if}
        </div>
        {#if slide.type === 'quiz' && quiz && !quiz.revealed}
          <Countdown {quiz} {serverTime} limit={slide.time_limit ?? 20} big={!preview} />
        {/if}
        {#if showTimer}
          <SlideTimer timer={timer!} {serverTime} big={!preview} announce={!preview} />
        {/if}
      </header>
      <div class="main">
        {#if slide.video}<div class="vid side">{@render player(slide)}</div>
        {:else if slide.image && layout === 'split' && !pinBoard(slide)}{@render picture(slide, 'side')}{/if}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
        <div
          class="res"
          class:scrolls={scrolls && !!onscroll}
          tabindex={scrolls && onscroll ? 0 : undefined}
          role={scrolls && onscroll ? 'region' : undefined}
          aria-label={scrolls && onscroll ? ta('replies.listLabel') : undefined}
          onkeydown={onListKey}
          onwheel={onListWheel}
          use:fit={{ key: fitKey, items: isWall ? ':is(.wall, .qa) > li' : undefined, onhidden: onHidden }}
        >
          {#if scrolls && top > 0}<p class="more above">{ta('replies.above', { count: top })}</p>{/if}
          {#if slide.type === 'qa'}
            <QAList questions={visibleQs} size="lg" max={preview ? 3 : 8} offset={top} onpick={pickFn} picked={zoom?.id ?? ''} />
          {:else if showResults}
            <ResultsView {slide} {results} size="lg" {lang} {revealed} {onword} controls={preview} offset={top} onpick={pickFn} picked={zoom?.id ?? ''} />
            {#if spread && results?.spread && results.spread.n > 0}
              <SpreadView spread={results.spread} {slide} {lang} size={preview ? 'sm' : 'lg'} table={false} />
            {/if}
            {#if isInteractive(slide.type) && (results?.respondents ?? respondents) === 0 && !(slide.type === 'word_cloud' && (results?.words?.length ?? 0) > 0)}
              <p class="waiting">{ta('screen.waiting')}</p>
            {/if}
          {:else if isInteractive(slide.type)}
            <div class="hidden-res">
              <div class="bubble"><Icon name="users" size={40} /><span class="count">{respondents}</span></div>
              <p>{slide.type === 'quiz' && !revealed ? ta('screen.votes', { count: respondents }) : ta('screen.resultsSoon')}</p>
            </div>
          {/if}
          {#if isWall && dropped > 0}
            <p class="more">{ta('screen.more', { count: dropped })}</p>
          {/if}
        </div>
        {#if slide.image && !slide.video && layout !== 'split' && !pinBoard(slide)}{@render picture(slide, 'corner')}{/if}
      </div>
      {#if isInteractive(slide.type) && showResults}
        <div class="foot"><Icon name="users" size={18} /> {ta('screen.votes', { count: results?.respondents ?? respondents })}</div>
      {/if}
    {/if}
  </div>
  {#if zoom}<ReplyZoom reply={zoom} areaLabel={zoomArea} {preview} onclose={onunzoom} focusClose={zoomedHere} />{/if}
  {#if !preview}<Reactions counts={reactions} />{/if}
  {#if showQR && (qrOnly || code)}
    <section class="qr-overlay" aria-labelledby="qr-overlay-title">
      <div class="qr-card">
        <h2 id="qr-overlay-title" class="qr-title">{qrOnly ? ta('joincode.scan') : ta('screen.joinAt') + ' ' + displayHost(publicURL)}</h2>
        {#if qrOnly}
          <JoinQRImage url={join!.url!} size={640} cls="qr-big" />
          <p class="qr-link"><span>{ta('joincode.orOpen')}</span> <strong>{displayURL(join!.url!)}</strong></p>
        {:else}
          <JoinQRImage url={joinURL(publicURL, code)} src="/api/v1/qr/{code}" {code} size={640} cls="qr-big" />
          <p class="qr-link"><span>{ta('screen.useCode')}</span> <strong class="qr-code">{formatCode(code)}</strong></p>
        {/if}
      </div>
    </section>
  {/if}
</div>

<style>
  .screen {
    container-type: size;
    width: 100%; height: 100%;
    display: grid; grid-template-rows: auto minmax(0, 1fr);
    --stage-fs: clamp(10px, 2.15cqw, 44px);
  }
  .screen.preview { border-radius: var(--radius-sm); }
  /* The logo (lib/logo.ts) in the stage's slide row, so top places sit below the join bar and bottom places above the overlay controls. */
  /* Sizes (medium is the logo's old size); --logo-k is the big screen's chrome zoom (projector.css). */
  .screen { --logo-h: calc(7cqh * var(--logo-k, 1)); --logo-w: calc(16cqw * var(--logo-k, 1)); --logo-mw: calc(10cqw * var(--logo-k, 1)); --logo-pv: 0px; --logo-ph: 0px; }
  .logo-small { --logo-h: calc(4.5cqh * var(--logo-k, 1)); --logo-w: calc(11cqw * var(--logo-k, 1)); --logo-mw: calc(7cqw * var(--logo-k, 1)); }
  .logo-large { --logo-h: calc(11cqh * var(--logo-k, 1)); --logo-w: calc(24cqw * var(--logo-k, 1)); --logo-mw: calc(14cqw * var(--logo-k, 1)); }
  .logo-plated { --logo-pv: 1cqh; --logo-ph: 1cqw; }
  .logo-layer { grid-row: 2; grid-column: 1; position: relative; min-height: 0; pointer-events: none; z-index: 3; }
  .logo { position: absolute; display: block; padding: var(--logo-pv) var(--logo-ph); border-radius: var(--radius-sm, 8px); }
  .logo img { display: block; height: var(--logo-h); width: auto; max-width: var(--logo-w); object-fit: contain; }
  .logo.v-top { top: 2cqh; }
  .logo.v-bottom { bottom: max(2cqh, var(--ctl-reserve, 0px)); }
  .logo.v-middle { top: 50%; translate: 0 -50%; }
  .logo.v-middle img { height: auto; width: var(--logo-mw); max-height: calc(var(--logo-h) * 2.5); }
  .logo.h-left { left: 2cqw; }
  .logo.h-right { right: 2cqw; }
  .logo.h-center { left: 50%; translate: -50% 0; }
  /* The slide moves aside by the logo's band (its largest size, its plate and a gap). */
  .screen.logo-top .body { margin-top: calc(2cqh + var(--logo-h) + 2 * var(--logo-pv) + 1.2cqh); }
  .screen.logo-bottom .body { margin-bottom: calc(max(2cqh, var(--ctl-reserve, 0px)) + var(--logo-h) + 2 * var(--logo-pv) + 1.2cqh); }
  .screen.logo-left .body { margin-left: calc(2cqw + var(--logo-mw) + 2 * var(--logo-ph) + 1.5cqw); }
  .screen.logo-right .body { margin-right: calc(2cqw + var(--logo-mw) + 2 * var(--logo-ph) + 1.5cqw); }
  /* The bottom margin leaves room for the big screen's overlay controls (--ctl-reserve, lib/overlays.ts). */
  /* Always the stage's 1fr row, also when there is no join bar above it. */
  .body { grid-row: 2; grid-column: 1; margin: 2.2cqh 3cqw max(3cqh, var(--ctl-reserve, 0px)); padding: 2.4cqh 3cqw; display: grid; grid-template-rows: auto minmax(0, 1fr) auto; min-height: 0; gap: 2cqh; }
  .frame[data-frame='none'] { padding: 1cqh 1cqw; }
  /* Titles never take more than their share of the height, at any zoom. */
  /* A title effect (typewriter, heartbeat): the text stays in the page for screen readers, only its picture changes. */
  .fx-title :global(.title) { clip-path: inset(0 var(--fx-title-clip, 0%) 0 0); scale: var(--fx-title-scale, 1); }
  .title { font-size: min(clamp(14px, 4.4cqw, 96px), 12cqh); font-weight: 820; letter-spacing: -0.025em; line-height: 1.08; margin: 0; overflow-wrap: anywhere; }
  .text { font-size: clamp(11px, 2.5cqw, 48px); color: var(--muted); white-space: pre-line; margin: 1.5cqh 0 0; }
  .text.small { font-size: min(clamp(10px, 1.8cqw, 34px), 6cqh); }
  .head { display: flex; align-items: flex-start; justify-content: space-between; gap: 2cqw; }
  .main { display: flex; gap: 3cqw; min-height: 0; align-items: stretch; }
  /* The content area: what does not fit is dropped or scaled down (lib/fit.ts), and clipped, never drawn over the title or footer. */
  .res { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; justify-content: safe center; position: relative; overflow: hidden; }
  .img { border-radius: var(--radius); object-fit: cover; box-shadow: var(--shadow); }
  /* A transformed picture is contained in its box, which can be larger than it: no frame around the box. */
  .stage :global(.fxpic.img) { border-radius: var(--radius); }
  .img.side, .stage :global(.fxpic.img.side) { width: 34%; max-height: 100%; }
  .img.corner, .stage :global(.fxpic.img.corner) { width: 22%; max-height: 40cqh; align-self: flex-start; }
  /* The background picture with its transform, under the overlay (::before) and the decoration. */
  .bg-layer { position: absolute; inset: 0; z-index: -3; pointer-events: none; }
  .foot { display: flex; align-items: center; gap: 0.5em; justify-content: flex-end; font-size: min(clamp(10px, 1.6cqw, 30px), 5cqh); font-weight: 700; color: var(--muted); }
  .hero { display: grid; place-content: center; text-align: center; height: 100%; gap: 2cqh; grid-row: 1 / -1; }
  .hero .title { font-size: min(clamp(16px, 6cqw, 130px), 16cqh); }
  .sub { font-size: clamp(12px, 2.6cqw, 52px); color: var(--muted); margin: 0; }
  .cclock { position: absolute; top: 2.4cqh; right: 3cqw; z-index: 2; }
  .content { display: grid; align-content: safe center; gap: 3cqw; height: 100%; min-height: 0; overflow: hidden; grid-row: 1 / -1; }
  .content.with-image { grid-template-columns: 1fr 1fr; align-items: center; }
  .content .img, .content :global(.fxpic.img) { width: 100%; max-height: 70cqh; }
  .content.with-video { grid-template-rows: auto minmax(0, 1fr); align-content: stretch; gap: 2cqh; }
  .content.with-video .title { font-size: min(clamp(14px, 4cqw, 88px), 12cqh); }
  .vid { display: flex; align-items: center; justify-content: center; min-height: 0; min-width: 0; }
  .vid :global(.vp) { max-height: 100%; width: auto; height: 100%; max-width: 100%; }
  .vid.side { width: 48%; flex: none; }
  .vid.side :global(.vp) { width: 100%; height: auto; }
  .content .title { font-size: min(clamp(16px, 5.4cqw, 116px), 14cqh); }
  .content-chart { display: grid; grid-template-rows: auto minmax(0, 1fr); gap: 2cqh; height: 100%; min-height: 0; grid-row: 1 / -1; }
  .content-chart .title { font-size: min(clamp(14px, 4cqw, 88px), 12cqh); }
  .cc-head .text { margin-top: 0.8cqh; }
  .cc-main { display: flex; gap: 3cqw; min-height: 0; }
  .cc-chart { flex: 1; min-width: 0; min-height: 0; display: flex; }
  /* The chart takes the height it gets: its own minimum (8em, for small previews) grows with the zoom and would push the axis labels out of the content row, under the footer and the overlay controls. */
  .cc-chart :global(.plot) { min-height: 0; }
  .cc-img, .stage :global(.fxpic.cc-img) { width: 26%; max-height: 100%; align-self: center; }
  .waiting { flex: none; text-align: center; color: var(--muted); font-size: clamp(11px, 2cqw, 40px); animation: pulse 2s infinite; margin: 0.6em 0 0; }
  .more { flex: none; text-align: center; color: var(--muted); font-size: calc(var(--stage-fs) * 0.8); font-weight: 700; margin: 0.6em 0 0; }
  .more.above { margin: 0 0 0.6em; }
  .res.scrolls:focus-visible { outline: 3px solid var(--primary); outline-offset: 4px; border-radius: var(--radius-sm); }
  .hidden-res { display: grid; place-items: center; gap: 2cqh; text-align: center; }
  .hidden-res p { font-size: clamp(11px, 2.2cqw, 44px); color: var(--muted); margin: 0; font-weight: 650; }
  .bubble { display: flex; align-items: center; gap: 1cqw; padding: 2cqh 3cqw; border-radius: 999px; background: var(--primary); color: var(--on-primary); box-shadow: var(--shadow-lg); animation: pop 0.5s var(--ease); }
  .count { font-size: clamp(16px, 6cqw, 120px); font-weight: 900; font-variant-numeric: tabular-nums; }
  .hero-qr { display: flex; justify-content: center; }
  .hero-qr :global(.joinqr) { width: min(40cqh, 30cqw); }
  .qr-overlay { position: absolute; inset: 0; z-index: 20; display: grid; place-items: center; background: rgb(0 0 0 / 0.72); }
  .qr-card { background: #fff; color: #111; border-radius: var(--radius); padding: 3cqh 3cqw; display: grid; justify-items: center; gap: 2cqh; max-height: 96cqh; box-shadow: var(--shadow-lg); }
  .qr-title { margin: 0; font-size: clamp(14px, 3.4cqw, 72px); font-weight: 820; text-align: center; color: #111; }
  .qr-card :global(.qr-big) { width: min(66cqh, 60cqw); height: auto; aspect-ratio: 1; padding: 0; }
  .qr-link { margin: 0; font-size: clamp(12px, 2.4cqw, 52px); text-align: center; overflow-wrap: anywhere; color: #111; }
  .qr-link strong { font-family: var(--font-mono); }
  .qr-code { letter-spacing: 0.06em; }
  .layout-focus .head { justify-content: center; text-align: center; }
  .layout-focus .title { font-size: min(clamp(16px, 5.6cqw, 120px), 12cqh); }
  .layout-minimal .body { margin: 4cqh 5cqw max(4cqh, var(--ctl-reserve, 0px)); }
  .layout-split .main { align-items: center; }
</style>
