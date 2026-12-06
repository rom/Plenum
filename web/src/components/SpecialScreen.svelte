<script lang="ts">
  // A start, pause or end screen: on the big screen (inside SlideStage)
  // and, with `phone`, the matching calm screen on participants' phones.
  // Start: welcome, how to join (code and QR, reusing the join widgets), the
  // agenda and the slide's "starting in" countdown. Pause: the break's
  // countdown, the local time it ends ("back at 10:45"), a message and an
  // optional picture. End: thanks, an optional summary, a feedback link and
  // contact details. Empty texts get the defaults of the audience language.
  import { art } from '../lib/artimg';
  import FxPicture from './FxPicture.svelte';
  import AvatarImg from './AvatarImg.svelte';
  import { displayHost, displayURL, formatCode, joinURL } from '../lib/code';
  import { fit } from '../lib/fit';
  import { backAt, clock, defaultTitleKey, secondsUntil } from '../lib/special';
  import type { JoinView, SpecialView, TimerView } from '../lib/types';
  import { audienceLang, audienceT } from '../state/audience.svelte';
  import Icon from './Icon.svelte';
  import JoinQRImage from './JoinQRImage.svelte';
  import SlideTimer from './SlideTimer.svelte';

  let {
    view,
    serverTime = 0,
    code = '',
    publicURL = '',
    join,
    timer,
    phone = false,
    preview = false,
  }: {
    view: SpecialView;
    serverTime?: number;
    code?: string;
    publicURL?: string;
    join?: JoinView;
    timer?: TimerView;
    phone?: boolean;
    preview?: boolean;
  } = $props();

  const ta = audienceT();
  const lang = audienceLang();
  const title = $derived(view.title?.trim() || ta(defaultTitleKey(view.kind)));
  const qrOnly = $derived(!!join?.qr_only && !!join.url);

  // Server clock minus this device's, from the frame that brought the view.
  const skew = $derived.by(() => (serverTime ? serverTime - Date.now() : 0));
  let now = $state(Date.now());
  $effect(() => {
    if (view.kind !== 'pause' || !view.until) return;
    const id = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(id);
  });
  const left = $derived(view.kind === 'pause' ? secondsUntil(view.until, now + skew) : 0);
  const back = $derived(view.until ? backAt(view.until, skew, lang() || 'en') : '');
  // Screen readers hear the break once and then each new minute.
  const minuteLeft = $derived(Math.ceil(left / 60));
</script>

<!-- On the big screen the whole screen is scaled down until it fits (a long agenda next to the join code and the countdown). -->
<section class="special {view.kind}" class:phone class:preview aria-labelledby="special-title-{view.kind}" use:fit={{ key: view.kind + ':' + (view.slide_id ?? ''), disabled: phone }}>
  {#if view.kind === 'pause'}
    <div class="pausebox">
      {#if view.image}
        {#if view.image_fx}<FxPicture src={view.image} fx={view.image_fx} alt={view.image_alt ?? ''} class="pic" />{:else}<img use:art={view.image} alt={view.image_alt ?? ''} class="pic" />{/if}
      {:else}
        <span class="badge" aria-hidden="true"><Icon name="coffee" size={phone ? 44 : 72} /></span>
      {/if}
      <h1 id="special-title-{view.kind}" class="title">{title}</h1>
      {#if view.until}
        {#if left > 0}
          <p class="big" role="timer" aria-label={ta('special.leftLabel', { time: clock(left) })}><span aria-hidden="true">{clock(left)}</span></p>
          <p class="back">{ta('special.backAt', { time: back })}</p>
          <span class="sr-only" aria-live="polite">{ta('special.minutesLeft', { count: minuteLeft })}</span>
        {:else}
          <p class="big over" aria-live="polite">{ta('special.breakOver')}</p>
        {/if}
      {/if}
      {#if view.body}<p class="text">{view.body}</p>{/if}
    </div>
  {:else if view.kind === 'start'}
    <div class="startbox" class:has-agenda={!!view.agenda?.length && !phone}>
      <div class="intro">
        {#if view.image && !phone}{#if view.image_fx}<FxPicture src={view.image} fx={view.image_fx} alt={view.image_alt ?? ''} class="pic small" />{:else}<img use:art={view.image} alt={view.image_alt ?? ''} class="pic small" />{/if}{/if}
        <h1 id="special-title-{view.kind}" class="title">{title}</h1>
        {#if view.body}<p class="text">{view.body}</p>{/if}
        {#if timer && !phone}
          <div class="starting"><span>{ta('special.startingIn')}</span><SlideTimer {timer} {serverTime} big={!preview} announce={!preview} /></div>
        {/if}
        {#if !phone && (code || qrOnly)}
          <div class="join">
            {#if qrOnly}
              <JoinQRImage url={join!.url!} size={preview ? 80 : 320} cls="sqr" />
              <p class="jtxt"><strong>{ta('joincode.scan')}</strong> <span>{ta('joincode.orOpen')}</span> <strong class="mono">{displayURL(join!.url!)}</strong></p>
            {:else}
              <JoinQRImage url={joinURL(publicURL, code)} src="/api/v1/qr/{code}" {code} size={preview ? 80 : 320} cls="sqr" />
              <p class="jtxt"><span>{ta('screen.joinAt')}</span> <strong>{displayHost(publicURL)}</strong> <span>{ta('screen.useCode')}</span> <strong class="code">{formatCode(code)}</strong></p>
            {/if}
          </div>
        {/if}
        {#if phone}<p class="calm">{ta('special.phoneStart')}</p>{/if}
      </div>
      {#if view.agenda?.length}
        <div class="agenda">
          <h2>{ta('special.agenda')}</h2>
          <ol>{#each view.agenda as a, i (i)}<li>{a}</li>{/each}</ol>
        </div>
      {/if}
    </div>
  {:else}
    <div class="endbox">
      {#if view.image && !phone}{#if view.image_fx}<FxPicture src={view.image} fx={view.image_fx} alt={view.image_alt ?? ''} class="pic small" />{:else}<img use:art={view.image} alt={view.image_alt ?? ''} class="pic small" />{/if}{/if}
      <h1 id="special-title-{view.kind}" class="title">{title}</h1>
      {#if view.body}<p class="text">{view.body}</p>{/if}
      {#if view.summary}
        <div class="summary">
          <p class="count"><Icon name="users" size={phone ? 18 : 28} />{ta('special.participants', { count: view.summary.participants })}</p>
          {#if view.summary.top?.length}
            <ol class="top" aria-label={ta('special.top')}>
              {#each view.summary.top as e (e.rank + e.nickname)}<li><span class="rank">{e.rank}</span> {#if e.avatar}<AvatarImg id={e.avatar} size="1.3em" /> {/if}<strong>{e.nickname}</strong> <span class="pts">{ta('special.points', { count: e.score })}</span></li>{/each}
            </ol>
          {/if}
        </div>
      {/if}
      {#if view.feedback_url}
        <p class="feedback">
          {#if phone}
            <a class="btn primary" href={view.feedback_url} target="_blank" rel="noopener noreferrer"><Icon name="chat" size={18} />{ta('special.giveFeedback')}</a>
          {:else}
            <span>{ta('special.feedbackAt')}</span> <strong class="mono">{displayURL(view.feedback_url)}</strong>
          {/if}
        </p>
      {/if}
      {#if view.contact}<p class="contact"><span class="sr-only">{ta('special.contact')}: </span>{view.contact}</p>{/if}
    </div>
  {/if}
</section>

<style>
  .special { height: 100%; min-height: 0; display: grid; place-items: center; text-align: center; grid-row: 1 / -1; overflow: hidden; }
  .title { font-size: min(clamp(18px, 6cqw, 130px), 15cqh); font-weight: 820; letter-spacing: -0.025em; line-height: 1.08; margin: 0; overflow-wrap: anywhere; }
  .text { font-size: min(clamp(11px, 2.4cqw, 46px), 7cqh); color: var(--muted); white-space: pre-line; margin: 0; overflow-wrap: anywhere; }
  .pausebox, .endbox { display: grid; justify-items: center; gap: 2cqh; max-width: 80cqw; }
  .badge { display: grid; place-items: center; width: min(16cqh, 14cqw); aspect-ratio: 1; border-radius: 50%; background: var(--primary); color: var(--on-primary); }
  .badge :global(svg) { width: 55%; height: 55%; }
  .pic, :global(.fxpic.pic) { max-height: 30cqh; max-width: 40cqw; border-radius: var(--radius); object-fit: contain; }
  /* A transformed picture takes its shape from its width. */
  :global(.fxpic.pic) { width: 40cqw; }
  .pic.small, :global(.fxpic.pic.small) { max-height: 18cqh; }
  .big { font-size: min(clamp(28px, 13cqw, 280px), 26cqh); font-weight: 900; font-variant-numeric: tabular-nums; line-height: 1; margin: 0; }
  .big.over { font-size: min(clamp(18px, 6cqw, 120px), 14cqh); }
  .back { font-size: min(clamp(12px, 3cqw, 60px), 8cqh); font-weight: 750; margin: 0; }
  .startbox { display: grid; gap: 4cqw; align-items: center; width: 100%; }
  .startbox.has-agenda { grid-template-columns: 3fr 2fr; text-align: start; }
  .intro { display: grid; gap: 2.2cqh; justify-items: center; }
  .has-agenda .intro { justify-items: start; }
  .starting { display: flex; align-items: center; gap: 1.5cqw; font-size: min(clamp(11px, 2.4cqw, 46px), 7cqh); font-weight: 750; }
  .join { display: flex; align-items: center; gap: 2cqw; background: var(--surface); color: var(--text); padding: 1.6cqh 2cqw; border-radius: var(--radius); box-shadow: var(--shadow); }
  .join :global(.sqr) { width: min(26cqh, 18cqw); height: auto; aspect-ratio: 1; background: #fff; padding: 4px; border-radius: 8px; }
  .jtxt { margin: 0; font-size: min(clamp(11px, 2.2cqw, 44px), 6cqh); display: flex; flex-wrap: wrap; gap: 0.35em; align-items: baseline; max-width: 36cqw; }
  .code { font-weight: 900; letter-spacing: 0.06em; font-size: 1.4em; background: var(--primary); color: var(--on-primary); padding: 0.05em 0.45em; border-radius: 0.3em; font-variant-numeric: tabular-nums; }
  .mono { font-family: var(--font-mono); overflow-wrap: anywhere; }
  .agenda { background: var(--surface); color: var(--text); border-radius: var(--radius); padding: 2.4cqh 2.4cqw; box-shadow: var(--shadow); text-align: start; }
  .agenda h2 { margin: 0 0 1cqh; font-size: min(clamp(12px, 2.6cqw, 52px), 7cqh); }
  .agenda ol { margin: 0; padding-inline-start: 1.3em; display: grid; gap: 0.7cqh; font-size: min(clamp(11px, 2.1cqw, 42px), 5.5cqh); }
  .summary { display: grid; gap: 1.2cqh; justify-items: center; }
  .count { display: inline-flex; align-items: center; gap: 0.5em; margin: 0; font-size: min(clamp(12px, 2.6cqw, 52px), 7cqh); font-weight: 750; }
  .top { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; justify-content: center; gap: 1cqh 2cqw; font-size: min(clamp(11px, 2.2cqw, 44px), 6cqh); }
  .top li { background: var(--surface); color: var(--text); padding: 0.3em 0.9em; border-radius: 999px; box-shadow: var(--shadow); }
  .rank { font-weight: 900; }
  .pts { color: var(--muted); }
  .feedback, .contact { margin: 0; font-size: min(clamp(11px, 2.2cqw, 44px), 6cqh); white-space: pre-line; overflow-wrap: anywhere; }
  /* Phones: a calm card in the participant view (no container units). */
  .phone { display: block; padding: 1.5rem 0.5rem; }
  .phone .title { font-size: 1.8rem; }
  .phone .text, .phone .feedback, .phone .contact, .phone .agenda ol, .phone .count, .phone .top { font-size: 1rem; }
  .phone .big { font-size: 3.4rem; }
  .phone .big.over { font-size: 1.6rem; }
  .phone .back { font-size: 1.25rem; }
  .phone .pausebox, .phone .endbox { gap: 0.9rem; max-width: none; }
  .phone .badge { width: 5rem; }
  .phone .pic, .phone :global(.fxpic.pic) { max-height: 30vh; max-width: 100%; }
  .phone .intro { gap: 0.8rem; }
  .phone .startbox { gap: 1rem; }
  .phone .agenda { padding: 1rem; }
  .phone .agenda h2 { font-size: 1.1rem; }
  .phone .summary { gap: 0.6rem; }
  .phone .feedback .btn { min-height: 44px; }
  .calm { color: var(--muted); margin: 0; }
</style>
