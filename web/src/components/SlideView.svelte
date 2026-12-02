<script lang="ts">
  // Renders one slide on a themed 16:9-ish stage. Used by the big screen,
  // the presenter preview, the editor preview and thumbnails. All sizes use
  // container-query units so the same markup scales from thumbnail to projector.
  import { fade, fly } from 'svelte/transition';
  import { untrack } from 'svelte';
  import { themeVars, type Theme } from '../lib/theme';
  import { t, tn } from '../lib/i18n.svelte';
  import BarChart from './charts/BarChart.svelte';
  import DonutChart from './charts/DonutChart.svelte';
  import DotsChart from './charts/DotsChart.svelte';
  import WordCloud from './charts/WordCloud.svelte';
  import ScaleChart from './charts/ScaleChart.svelte';
  import RankingChart from './charts/RankingChart.svelte';
  import TextWall from './charts/TextWall.svelte';
  import QAList from './charts/QAList.svelte';
  import Leaderboard from './charts/Leaderboard.svelte';
  import FormResults from './charts/FormResults.svelte';
  import Countdown from './Countdown.svelte';
  import QRCode from './QRCode.svelte';
  import Icon from './Icon.svelte';

  interface Props {
    slide: { id: string; type: string; config: any } | null;
    results?: any;
    theme?: Theme | null;
    revealed?: boolean;
    showCorrect?: boolean;
    locked?: boolean;
    questions?: any[];
    leaderboard?: any[];
    deadline?: number;
    offset?: number;
    code?: string;
    host?: string;
    joinURL?: string;
    showJoinBar?: boolean;
    showJoin?: boolean;
    blank?: boolean;
    participants?: number;
    mode?: 'screen' | 'preview' | 'thumb';
    reactions?: Record<string, number> | null;
  }
  let {
    slide, results = null, theme = null, revealed = true, showCorrect = false, locked = false, questions = [], leaderboard = [],
    deadline = 0, offset = 0, code = '', host = '', joinURL = '', showJoinBar = true, showJoin = false, blank = false,
    participants = 0, mode = 'screen', reactions = null,
  }: Props = $props();

  const c = $derived(slide?.config || {});
  const vars = $derived(themeVars(theme));
  const frame = $derived(theme?.frame || 'glass');
  const layout = $derived(c.layout && c.layout !== 'default' ? c.layout : '');
  const align = $derived(c.align || (theme?.layout === 'left' ? 'left' : 'center'));
  const interactive = $derived(slide && !['content', 'leaderboard'].includes(slide.type));
  const respondents = $derived(results?.respondents ?? 0);
  const fmtCode = $derived(code.length > 4 ? code.replace(/(\d{3})(?=\d)/g, '$1 ') : code);

  // Floating reactions
  let floaters: { id: number; e: string; x: number }[] = $state([]);
  let fid = 0;
  $effect(() => {
    const r = reactions;
    if (!r || mode !== 'screen') return;
    untrack(() => {
      for (const [e, n] of Object.entries(r)) {
        for (let i = 0; i < Math.min(n, 6); i++) {
          const id = ++fid;
          floaters = [...floaters, { id, e, x: 8 + ((id * 37) % 84) }];
          setTimeout(() => (floaters = floaters.filter((f) => f.id !== id)), 3200);
        }
      }
    });
  });

  function videoEmbed(u: string): { kind: 'iframe' | 'video'; src: string } | null {
    if (!u) return null;
    let m = u.match(/^https:\/\/(?:www\.)?(?:youtube\.com\/watch\?v=|youtu\.be\/|youtube\.com\/embed\/)([\w-]{6,20})/);
    if (m) return { kind: 'iframe', src: `https://www.youtube-nocookie.com/embed/${m[1]}?rel=0` };
    m = u.match(/^https:\/\/(?:www\.)?vimeo\.com\/(\d{4,12})/);
    if (m) return { kind: 'iframe', src: `https://player.vimeo.com/video/${m[1]}` };
    if (/^https:\/\/.+\.(mp4|webm)(\?.*)?$/i.test(u)) return { kind: 'video', src: u };
    return null;
  }
  const video = $derived(videoEmbed(c.video || ''));
  const showResults = $derived(revealed || mode === 'preview');
  const opts = $derived(results?.options ?? (c.options || []).map((o: any) => ({ ...o, count: 0 })));
</script>

<div
  class="stage mode-{mode} frame-{frame} anim-{theme?.animation || 'smooth'}"
  class:dark={theme?.dark}
  class:has-bar={showJoinBar && code && theme?.join_bar !== 'hidden'}
  class:bar-bottom={theme?.join_bar === 'bottom'}
  style={vars}
  role={mode === 'thumb' ? 'presentation' : 'region'}
  aria-label={mode === 'thumb' ? undefined : c.title || t('type.' + (slide?.type || 'content'))}
>
  {#if showJoinBar && code && theme?.join_bar !== 'hidden' && mode !== 'thumb'}
    <div class="joinbar">
      <span>{t('present.join_at', { host })}</span>
      <span class="muted">{t('present.use_code')}</span>
      <strong class="code">{fmtCode}</strong>
      <span class="spacer"></span>
      {#if participants > 0}<span class="ppl"><Icon name="users" size={18} /> {participants}</span>{/if}
    </div>
  {/if}

  {#if theme?.logo && mode !== 'thumb'}
    <img class="brand-logo {theme.logo_position || 'top-right'}" src={theme.logo} alt="" />
  {/if}

  {#if slide && !blank}
    {#key slide.id}
      <div class="slide layout-{layout || 'none'} align-{align}" in:fly={{ y: mode === 'screen' ? 24 : 0, duration: mode === 'screen' ? 520 : 0, delay: 80 }}>
        {#if c.image && layout}
          <div class="media" class:full={layout === 'image-full'}><img src={c.image} alt="" /></div>
        {/if}
        <div class="main">
          <header class:huge={c.size === 'huge'} class:large={c.size === 'large'}>
            {#if slide.type === 'quiz' && deadline && !showCorrect && mode !== 'thumb'}
              <div class="timer"><Countdown {deadline} {offset} total={c.time_limit} big /></div>
            {/if}
            <h1 class="title">{c.title || (mode === 'preview' ? t(slide.type === 'content' ? 'editor.heading' : 'editor.question_placeholder') : '')}</h1>
            {#if c.description}<p class="desc">{c.description}</p>{/if}
          </header>

          {#if c.image && !layout}
            <img class="inline-img" src={c.image} alt="" />
          {/if}
          {#if video && mode !== 'thumb'}
            <div class="video">
              {#if video.kind === 'iframe'}
                <iframe src={video.src} title={c.title || 'video'} allow="autoplay; encrypted-media; picture-in-picture" allowfullscreen loading="lazy"></iframe>
              {:else}
                <video src={video.src} controls playsinline preload="metadata"><track kind="captions" /></video>
              {/if}
            </div>
          {/if}

          <div class="body">
            {#if slide.type === 'content'}
              {#if c.body}<p class="text">{c.body}</p>{/if}
              {#if c.bullets?.length}
                <ul class="bullets">
                  {#each c.bullets as b, i (i)}<li style="animation-delay:{i * 90}ms">{b}</li>{/each}
                </ul>
              {/if}
              {#if c.words?.length}<div class="cloud-box"><WordCloud words={c.words.map((w: any) => ({ text: w.text, count: w.weight }))} /></div>{/if}
            {:else if !showResults && mode !== 'thumb'}
              <div class="hidden-results" in:fade>
                <div class="big-count">{respondents}</div>
                <div>{tn('present.responses', respondents)}</div>
              </div>
            {:else if slide.type === 'multiple_choice' || slide.type === 'quiz'}
              {#if c.chart === 'donut' || c.chart === 'pie'}
                <DonutChart options={opts} total={respondents} pie={c.chart === 'pie'} />
              {:else if c.chart === 'dots'}
                <DotsChart options={opts} />
              {:else}
                <BarChart options={opts} total={respondents} vertical={c.chart === 'columns'} revealCorrect={slide.type === 'quiz' && showCorrect} />
              {/if}
            {:else if slide.type === 'word_cloud'}
              <div class="cloud-box"><WordCloud words={results?.words || []} display={c.display} /></div>
              {#if !results?.words?.length && mode === 'screen'}<p class="waiting">{t('present.waiting_votes')}</p>{/if}
            {:else if slide.type === 'open_ended'}
              <TextWall texts={results?.texts || []} display={c.display} limit={mode === 'thumb' ? 3 : 24} />
              {#if !results?.texts?.length && mode === 'screen'}<p class="waiting">{t('present.waiting_votes')}</p>{/if}
            {:else if slide.type === 'scales'}
              <ScaleChart scales={results?.scales || (c.statements || []).map((s: any) => ({ ...s, n: 0, avg: 0, dist: [] }))} min={c.min} max={c.max} minLabel={c.min_label} maxLabel={c.max_label} />
            {:else if slide.type === 'ranking'}
              <RankingChart ranking={results?.ranking || (c.items || []).map((x: any) => ({ ...x, score: 0, avg_pos: 0, firsts: 0 }))} itemsCount={(c.items || []).length} />
            {:else if slide.type === 'qa'}
              <QAList {questions} limit={mode === 'thumb' ? 3 : 7} />
            {:else if slide.type === 'leaderboard'}
              <Leaderboard entries={leaderboard?.length ? leaderboard : results?.leaderboard || []} />
            {:else if slide.type === 'form'}
              <FormResults fields={c.fields || []} stats={results?.field_stats || {}} rows={results?.rows || []} responses={results?.responses || 0} compact={mode === 'thumb'} />
            {/if}
          </div>
        </div>
      </div>
    {/key}
    {#if interactive && mode === 'screen'}
      <div class="footer">
        <span><Icon name="users" size={18} /> {tn('present.responses', respondents)}</span>
        {#if locked}<span class="pill"><Icon name="lock" size={16} /> {t('present.voting_closed')}</span>{/if}
      </div>
    {/if}
  {/if}

  {#if (showJoin || (blank && code)) && mode !== 'thumb'}
    <div class="join-overlay" transition:fade={{ duration: 250 }}>
      <div class="join-card">
        <p class="jl">{t('present.join_at', { host })}</p>
        <p class="jcode">{fmtCode}</p>
        {#if joinURL}<div class="qr"><QRCode text={joinURL} size={320} label={joinURL} /></div>{/if}
      </div>
    </div>
  {/if}

  {#each floaters as f (f.id)}
    <span class="float" style="left:{f.x}%" aria-hidden="true">{f.e}</span>
  {/each}
</div>

<style>
  .stage {
    position: relative;
    container-type: size;
    width: 100%;
    height: 100%;
    overflow: hidden;
    background: var(--t-bg);
    color: var(--t-text);
    font-family: var(--t-font-body);
    display: flex;
    flex-direction: column;
    isolation: isolate;
  }
  .mode-preview,
  .mode-thumb {
    aspect-ratio: 16 / 9;
    height: auto;
  }
  .joinbar {
    display: flex;
    align-items: baseline;
    gap: 0.6em;
    padding: 1.6cqh 3cqw;
    font-size: clamp(12px, 3.1cqh, 40px);
    font-weight: 600;
    background: color-mix(in srgb, var(--t-text) 8%, transparent);
    backdrop-filter: blur(6px);
    z-index: 2;
  }
  .bar-bottom .joinbar {
    order: 3;
  }
  .joinbar .muted {
    opacity: 0.9;
    font-weight: 500;
  }
  .joinbar .code {
    font-size: 1.25em;
    font-weight: 900;
    letter-spacing: 0.04em;
    color: var(--t-primary);
    font-variant-numeric: tabular-nums;
  }
  .ppl {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    opacity: 0.85;
  }
  .brand-logo {
    position: absolute;
    max-height: 7cqh;
    max-width: 18cqw;
    z-index: 3;
    object-fit: contain;
  }
  .brand-logo.top-left { top: 2cqh; left: 2cqw; }
  .brand-logo.top-right { top: 2cqh; right: 2cqw; }
  .brand-logo.bottom-left { bottom: 2cqh; left: 2cqw; }
  .brand-logo.bottom-right { bottom: 2cqh; right: 2cqw; }
  .has-bar .brand-logo.top-left,
  .has-bar .brand-logo.top-right {
    top: 10cqh;
  }

  .slide {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: 3cqw;
    padding: 4cqh 5cqw 4cqh;
    position: relative;
  }
  .main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2.5cqh;
  }
  /* Frames give the content a card treatment */
  .frame-card .main,
  .frame-glass .main,
  .frame-outline .main,
  .frame-polaroid .main,
  .frame-neon .main,
  .frame-rounded .main {
    padding: 3.5cqh 3.5cqw;
    border-radius: var(--t-radius);
  }
  .frame-card .main {
    background: var(--t-card);
    box-shadow: 0 1.5cqh 5cqh rgba(0, 0, 0, 0.12);
  }
  .frame-glass .main {
    background: color-mix(in srgb, var(--t-text) 7%, transparent);
    border: 1px solid color-mix(in srgb, var(--t-text) 16%, transparent);
    backdrop-filter: blur(14px);
  }
  .frame-outline .main {
    border: 0.45cqh solid color-mix(in srgb, var(--t-text) 70%, transparent);
  }
  .frame-polaroid .main {
    background: var(--t-card);
    padding-bottom: 7cqh;
    box-shadow: 0 1cqh 4cqh rgba(0, 0, 0, 0.18);
    transform: rotate(-0.4deg);
  }
  .frame-neon .main {
    border: 0.3cqh solid var(--t-primary);
    box-shadow: 0 0 2.5cqh color-mix(in srgb, var(--t-primary) 55%, transparent), inset 0 0 2.5cqh color-mix(in srgb, var(--t-primary) 25%, transparent);
  }
  .frame-rounded .main {
    background: color-mix(in srgb, var(--t-text) 6%, transparent);
    border-radius: calc(var(--t-radius) * 1.8);
  }

  header {
    display: flex;
    flex-direction: column;
    gap: 1cqh;
    position: relative;
  }
  .align-center header,
  .align-center .text,
  .align-center .hidden-results {
    text-align: center;
    align-items: center;
  }
  .title {
    margin: 0;
    font-family: var(--t-font-heading);
    font-size: clamp(16px, 7.2cqh, 92px);
    font-weight: 800;
    line-height: 1.08;
    letter-spacing: -0.025em;
    overflow-wrap: anywhere;
    text-wrap: balance;
  }
  header.large .title {
    font-size: clamp(18px, 10cqh, 128px);
  }
  header.huge .title {
    font-size: clamp(22px, 14cqh, 180px);
  }
  .desc {
    margin: 0;
    font-size: clamp(11px, 3.4cqh, 40px);
    color: var(--t-muted);
    max-width: 70ch;
    text-wrap: pretty;
  }
  .timer {
    position: absolute;
    right: 0;
    top: -1cqh;
  }
  .align-center .timer {
    right: 0;
  }
  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    justify-content: center;
    --chart-font: clamp(10px, 3.4cqh, 40px);
    --tag-base: clamp(10px, 2.8cqh, 32px);
  }
  .text {
    font-size: clamp(11px, 4cqh, 46px);
    line-height: 1.4;
    margin: 0;
    white-space: pre-line;
  }
  .bullets {
    margin: 0;
    padding-left: 1.2em;
    font-size: clamp(11px, 4.2cqh, 50px);
    line-height: 1.35;
    display: flex;
    flex-direction: column;
    gap: 1.6cqh;
  }
  .align-center .bullets {
    align-self: center;
    text-align: left;
  }
  .bullets li {
    animation: rise 0.6s var(--ease, ease) both;
  }
  .bullets li::marker {
    color: var(--t-primary);
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(1.5cqh);
    }
  }
  .cloud-box {
    flex: 1;
    min-height: 0;
    position: relative;
  }
  .inline-img {
    max-height: 30cqh;
    align-self: center;
    border-radius: var(--t-radius);
    object-fit: contain;
  }
  .video {
    align-self: center;
    width: min(100%, 110cqh);
    aspect-ratio: 16 / 9;
    border-radius: var(--t-radius);
    overflow: hidden;
    background: #000;
  }
  .video iframe,
  .video video {
    width: 100%;
    height: 100%;
    border: 0;
  }
  .media {
    flex: 0 0 42%;
    border-radius: var(--t-radius);
    overflow: hidden;
  }
  .media img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .layout-image-right {
    flex-direction: row-reverse;
  }
  .media.full {
    position: absolute;
    inset: 0;
    z-index: -1;
    border-radius: 0;
  }
  .media.full::after {
    content: '';
    position: absolute;
    inset: 0;
    background: color-mix(in srgb, #000 45%, transparent);
  }

  .hidden-results {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 1cqh;
    font-size: clamp(12px, 3.6cqh, 42px);
    opacity: 0.9;
  }
  .big-count {
    font-size: clamp(30px, 18cqh, 220px);
    font-weight: 900;
    line-height: 1;
    color: var(--t-primary);
    font-variant-numeric: tabular-nums;
  }
  .waiting {
    text-align: center;
    opacity: 0.75;
    font-size: clamp(12px, 3.2cqh, 36px);
    animation: breathe 2.4s ease-in-out infinite;
  }
  @keyframes breathe {
    50% {
      opacity: 0.4;
    }
  }
  .footer {
    position: absolute;
    left: 5cqw;
    right: 5cqw;
    bottom: 1.6cqh;
    display: flex;
    align-items: center;
    gap: 2cqw;
    font-size: clamp(11px, 2.6cqh, 28px);
    font-weight: 600;
    opacity: 0.85;
  }
  .footer span {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .pill {
    padding: 0.3em 0.8em;
    border-radius: 999px;
    background: color-mix(in srgb, var(--t-text) 14%, transparent);
  }

  .join-overlay {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    background: color-mix(in srgb, #05040f 72%, transparent);
    backdrop-filter: blur(10px);
    z-index: 10;
  }
  .join-card {
    background: #fff;
    color: #111;
    border-radius: 3cqh;
    padding: 5cqh 6cqw;
    text-align: center;
    box-shadow: 0 3cqh 9cqh rgba(0, 0, 0, 0.4);
  }
  .jl {
    margin: 0;
    font-size: clamp(14px, 4.4cqh, 52px);
    font-weight: 700;
  }
  .jcode {
    margin: 1cqh 0 2cqh;
    font-size: clamp(28px, 14cqh, 170px);
    font-weight: 900;
    letter-spacing: 0.05em;
    line-height: 1;
    color: #4a2fe0;
    font-variant-numeric: tabular-nums;
  }
  .qr :global(svg) {
    width: min(42cqh, 60cqw);
    height: auto;
  }
  .float {
    position: absolute;
    bottom: -8cqh;
    font-size: clamp(24px, 8cqh, 90px);
    animation: floatUp 3.2s cubic-bezier(0.22, 1, 0.36, 1) forwards;
    z-index: 9;
    pointer-events: none;
  }
  @keyframes floatUp {
    to {
      transform: translateY(-85cqh) rotate(12deg);
      opacity: 0;
    }
  }
  .anim-none :global(*) {
    animation: none !important;
    transition: none !important;
  }
  .anim-calm :global(*) {
    animation-duration: 1.2s;
  }
  .mode-thumb {
    pointer-events: none;
  }
</style>
