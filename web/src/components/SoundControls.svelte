<script lang="ts">
  // Sound controls of a page that plays sound (WCAG 1.4.2 Audio Control):
  // "Play sounds" opt-in on phones, an "enable sound" button when the
  // browser blocked autoplay, mute (stops tracks), a volume slider that
  // is independent of the system volume, and the transcript of the track
  // that is playing. variant "screen" also shows the big screen's
  // click-to-enable overlay.
  import type { SoundDirector } from '../state/sound.svelte';
  import { audienceT } from '../state/audience.svelte';
  import { libraryId } from '../lib/soundlib/index';
  import Icon from './Icon.svelte';

  let {
    sound,
    variant = 'phone',
    idPrefix = 'snd',
    idle = false,
  }: { sound: SoundDirector; variant?: 'phone' | 'screen' | 'console'; idPrefix?: string; idle?: boolean } = $props();

  // In audience views this is the presentation's language (the room sees
  // the big screen); in the presenter console, the interface language.
  const ta = audienceT();
  let dismissed = $state(false);
  let enableBtn = $state<HTMLButtonElement | null>(null);
  const gated = $derived(variant === 'screen' && sound.on && sound.blocked && !dismissed && !sound.remoteMuted);
  // Keys pressed on these controls (Space, arrows on the volume slider)
  // must not also reach the page's presenter shortcuts (next slide).
  const keep = (e: KeyboardEvent) => e.stopPropagation();
  let box = $state<HTMLDivElement | null>(null);
  $effect(() => {
    const el = box;
    el?.addEventListener('keydown', keep);
    return () => el?.removeEventListener('keydown', keep);
  });
  // The overlay takes the keyboard focus, so Enter or Space enables sound.
  $effect(() => {
    if (gated) enableBtn?.focus();
  });
  // A library track is named in the audience's language.
  const libTrack = $derived(sound.track ? libraryId(sound.track.src) : null);
  const status = $derived(
    !sound.on ? ta('sound.statusOff') : sound.remoteMuted ? ta('sound.remoteMuted') : sound.blocked ? ta('sound.statusBlocked') : sound.muted ? ta('sound.statusMuted') : ta('sound.statusOn'),
  );
</script>

{#if gated}
  <div class="gate" role="dialog" aria-modal="false" aria-labelledby="{idPrefix}-gate-h" tabindex="-1" onkeydown={keep}>
    <h2 id="{idPrefix}-gate-h"><Icon name="volume" size={28} />{ta('sound.gateTitle')}</h2>
    <p>{ta('sound.gateText')}</p>
    <div class="row">
      <button class="btn primary" type="button" bind:this={enableBtn} onclick={() => sound.unlock()}>{ta('sound.enable')}</button>
      <button class="btn" type="button" onclick={() => (dismissed = true)}>{ta('sound.withoutSound')}</button>
    </div>
  </div>
{/if}

<div class="snd {variant}" class:idle role="group" aria-label={ta('sound.controls')} bind:this={box}>
  {#if !sound.on}
    <button class="btn sm" type="button" onclick={() => sound.setOn(true)}><Icon name="volume" size={16} />{ta('sound.turnOn')}</button>
  {:else if sound.blocked && !sound.remoteMuted}
    <button class="btn sm primary" type="button" onclick={() => sound.unlock()}><Icon name="volume" size={16} />{ta('sound.enable')}</button>
  {:else}
    <button class="btn sm icon" type="button" aria-pressed={sound.muted} aria-label={ta('sound.mute')} title={ta('sound.mute')} onclick={() => sound.setMuted(!sound.muted)}>
      <Icon name={sound.muted || sound.remoteMuted ? 'volume-off' : 'volume'} size={18} />
    </button>
    <label class="vol">
      <span class="sr-only">{ta('sound.volume')}</span>
      <input type="range" min="0" max="100" step="5" value={sound.volume} aria-valuetext="{sound.volume} %" oninput={(e) => sound.setVolume(Number((e.currentTarget as HTMLInputElement).value))} />
    </label>
    {#if variant === 'phone'}
      <button class="btn sm ghost" type="button" onclick={() => sound.setOn(false)}>{ta('sound.turnOff')}</button>
    {/if}
  {/if}
  <span class="sr-only" role="status">{status}</span>
  {#if sound.remoteMuted && sound.on}<span class="note">{ta('sound.remoteMuted')}</span>{/if}
  {#if sound.track && (sound.track.title || sound.track.transcript || libTrack)}
    <details class="tr">
      <summary><Icon name="music" size={16} />{sound.track.title || (libTrack ? ta('soundlib.name.' + libTrack) : ta('sound.track'))}</summary>
      {#if sound.track.transcript}<p class="transcript">{sound.track.transcript}</p>{:else if libTrack}<p class="muted">{ta('soundlib.desc.' + libTrack)}</p>{:else}<p class="muted">{ta('sound.noTranscript')}</p>{/if}
    </details>
  {/if}
</div>

<style>
  .snd { display: flex; align-items: center; gap: 0.4rem; flex-wrap: wrap; }
  .vol input { width: 7rem; accent-color: var(--primary, #2563eb); }
  .note { font-size: 0.85rem; color: var(--muted); }
  .tr { flex-basis: 100%; }
  .tr summary { cursor: pointer; display: inline-flex; gap: 0.3rem; align-items: center; font-weight: 600; }
  .transcript { white-space: pre-line; margin: 0.4rem 0 0; max-height: 12rem; overflow: auto; }
  .screen {
    /* Bottom right: the zoom tools are bottom left, the progress meter bottom centre. */
    position: fixed; right: 1rem; bottom: 1rem; z-index: 50; max-width: min(36rem, 26vw, calc(100vw - 2rem));
    background: rgba(0, 0, 0, 0.78); color: #fff; padding: 0.3rem 0.5rem; border-radius: 0.6rem; transition: opacity 0.3s;
  }
  .screen.idle:not(:focus-within) { opacity: 0; }
  .screen .note { color: #e5e7eb; }
  /* On the big screen the track title stays on the controls' row (unless it is long): the controls are kept clear of the slide, so every row costs the slide height. */
  .screen .tr { flex-basis: auto; min-width: 0; }
  .gate {
    position: fixed; inset: 0; z-index: 60; display: grid; place-content: center; justify-items: center; gap: 0.8rem;
    background: rgba(0, 0, 0, 0.82); color: #fff; text-align: center; padding: 2rem;
  }
  .gate h2 { display: flex; gap: 0.5rem; align-items: center; margin: 0; font-size: clamp(1.4rem, 3vw, 2.4rem); }
  .gate p { margin: 0; max-width: 40ch; font-size: 1.15rem; }
  .gate .row { display: flex; gap: 0.6rem; flex-wrap: wrap; justify-content: center; }
</style>
