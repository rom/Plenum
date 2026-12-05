<script lang="ts">
  // Edits one sound: a sound from the library (built-in effects and music,
  // or the organisation's shared uploads), an uploaded audio file (MP3,
  // M4A/AAC, Ogg or WAV, from the upload or the user's earlier uploads),
  // or an older built-in effect; where it plays, how loud, looping and
  // fades for tracks, and a title and transcript for uploads. Nothing plays
  // in the editor unless the author presses a preview button.
  import { onDestroy, onMount } from 'svelte';
  import { api, ApiError } from '../lib/api';
  import { formatMB } from '../lib/media';
  import { builtinName, DEFAULT_VOLUME, MAX_FADE_MS, MAX_TRANSCRIPT, type Sound, type SoundTarget } from '../lib/sound';
  import { libraryId, nameKey } from '../lib/soundlib/index';
  import { loadOrgSounds, shareOrgSound } from '../lib/orgsounds';
  import { previewer } from '../lib/soundpreview';
  import type { AudioInfo, Slide } from '../lib/types';
  import { MAX_OFFSET, roundOffset, slideAnchors, startProblems, type SoundStart, type StartAnchor } from '../lib/soundstart';
  import { askText } from '../state/ask.svelte';
  import { toast } from '../state/app.svelte';
  import { lang, t } from '../state/i18n.svelte';
  import { formatDate } from '../lib/format';
  import Icon from './Icon.svelte';
  import SoundLibrary from './SoundLibrary.svelte';

  let {
    value,
    onchange,
    label,
    kind = 'cue',
    info,
    hint = '',
    slide,
  }: {
    value: Sound | undefined;
    onchange: (s: Sound | undefined) => void;
    label: string;
    kind?: 'cue' | 'track';
    info?: AudioInfo | null;
    hint?: string;
    /** A slide's sound: offers a start time relative to the slide's opening, countdown or reveal. */
    slide?: Pick<Slide, 'type' | 'timer' | 'time_limit' | 'correct_value'>;
  } = $props();

  const uid = $props.id();
  let busy = $state(false);
  let library = $state<{ id: string; mime: string; size: number; created_at: number }[] | null>(null);
  let browsing = $state(false);
  let playingSrc = $state<string | null>(null);
  let canShare = $state(false);
  const playing = $derived(!!value && playingSrc === value.src);
  const name = $derived(value ? builtinName(value.src) : null);
  const lib = $derived(value ? libraryId(value.src) : null);
  const isUpload = $derived(!!value && value.src.startsWith('/media/'));

  async function loadLibrary() {
    if (library) return;
    try {
      const all = await api.get<{ id: string; mime: string; size: number; created_at: number }[]>('/api/v1/media');
      library = all.filter((m) => m.mime.startsWith('audio/'));
    } catch {
      library = [];
    }
  }
  $effect(() => {
    if (!value && info?.upload !== false) void loadLibrary();
  });
  $effect(() => {
    if (isUpload) void loadOrgSounds().then((l) => (canShare = l.can_share));
  });
  onMount(() => previewer.subscribe((src) => (playingSrc = src)));

  function set(s: Sound | undefined) {
    stopPreview();
    browsing = false;
    onchange(s);
  }
  function patch(p: Partial<Sound>) {
    if (value) onchange({ ...value, ...p });
  }

  async function upload(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const f = input.files?.[0];
    input.value = '';
    if (!f) return;
    if (info && f.size > info.max_bytes) {
      toast(t('sound.tooLarge', { size: formatMB(info.max_bytes) }), 'error');
      return;
    }
    busy = true;
    try {
      const r = await api.request<{ url: string; duration: number }>('/api/v1/media/audio', { method: 'POST', raw: f, contentType: f.type || 'application/octet-stream' });
      set({ src: r.url, target: 'screen', volume: DEFAULT_VOLUME, loop: kind === 'track', title: f.name.replace(/\.[a-z0-9]+$/i, '').slice(0, 200) });
      library = null;
    } catch (err) {
      const code = err instanceof ApiError ? err.code : '';
      toast(
        code === 'too_long'
          ? t('sound.tooLong', { minutes: Math.round((info?.max_seconds ?? 0) / 60) })
          : err instanceof ApiError && err.status === 413
            ? t('sound.tooLarge', { size: formatMB(info?.max_bytes ?? 0) })
            : err instanceof ApiError && err.status === 415
              ? t('sound.unsupported')
              : t('editor.uploadError'),
        'error',
      );
    } finally {
      busy = false;
    }
  }

  function pickFile(id: string) {
    if (id) set({ src: '/media/' + id, target: 'screen', volume: DEFAULT_VOLUME, loop: kind === 'track' });
  }

  function startPreview() {
    if (value) previewer.play(value.src, value.volume ?? DEFAULT_VOLUME);
  }
  function stopPreview() {
    if (playing) previewer.stop();
  }
  onDestroy(stopPreview);

  async function share() {
    if (!value) return;
    const title = await askText(t('soundlib.org.shareText'), { title: t('soundlib.org.share'), label: t('soundlib.org.shareTitle'), confirm: t('soundlib.org.shareButton') });
    if (!title) return;
    try {
      await shareOrgSound(value.src, title.slice(0, 200), kind === 'track' ? 'music' : 'effect');
      toast(t('soundlib.org.shared'));
    } catch (err) {
      const status = err instanceof ApiError ? err.status : 0;
      toast(t(status === 409 ? (err as ApiError).code === 'limit' ? 'soundlib.org.full' : 'soundlib.org.already' : status === 404 ? 'soundlib.org.notYours' : 'soundlib.org.shareError'), 'error');
    }
  }

  // Start time: "[3] s [before] [the countdown reaches zero]".
  const anchors = $derived(slideAnchors(slide));
  const startAt = $derived<StartAnchor>(value?.start?.at ?? 'slide');
  const startSecs = $derived(Math.abs(value?.start?.offset ?? 0));
  const startBefore = $derived((value?.start?.offset ?? 0) < 0);
  const startErr = $derived(slide && value ? startProblems(value.start, slide) : []);
  function setStart(at: StartAnchor, secs: number, before: boolean) {
    const n = roundOffset(Math.min(MAX_OFFSET, Math.max(0, Number.isFinite(secs) ? secs : 0)));
    // Only the countdown's end is known ahead: other anchors start after.
    const offset = before && at === 'countdown_end' ? -n : n;
    const start: SoundStart | undefined = at === 'slide' && offset === 0 ? undefined : { at, ...(offset ? { offset } : {}) };
    patch({ start });
  }

  const secs = (ms?: number) => (ms ? ms / 1000 : 0);
  const ms = (v: string) => Math.round(Math.min(MAX_FADE_MS / 1000, Math.max(0, Number(v) || 0)) * 1000) || undefined;
</script>

<fieldset class="sfield">
  <legend>{label} <small class="muted">({t('common.optional')})</small></legend>
  {#if hint}<p class="hint">{hint}</p>{/if}
  {#if value}
    <p class="current"><Icon name="music" size={18} />{name ? t('sound.builtin.' + name) : lib ? t(nameKey(lib)) : value.title || t('sound.uploaded')}</p>
    <div class="row">
      {#if playing}
        <button class="btn sm" type="button" onclick={stopPreview}><Icon name="stop" size={16} />{t('sound.stopPreview')}</button>
      {:else}
        <button class="btn sm" type="button" onclick={startPreview}><Icon name="play" size={16} />{t('sound.preview')}</button>
      {/if}
      <button class="btn sm danger" type="button" onclick={() => set(undefined)}><Icon name="trash" size={16} />{t('sound.remove')}</button>
      {#if isUpload && canShare}
        <button class="btn sm ghost" type="button" onclick={share}><Icon name="share" size={16} />{t('soundlib.org.share')}</button>
      {/if}
    </div>
    <label class="field small"><span>{t('sound.target')}</span>
      <select value={value.target ?? 'screen'} onchange={(e) => patch({ target: (e.currentTarget as HTMLSelectElement).value as SoundTarget })}>
        {#each ['screen', 'phones', 'both'] as tg (tg)}<option value={tg}>{t('sound.target.' + tg)}</option>{/each}
      </select>
    </label>
    <label class="field small"><span>{t('sound.volume')} ({value.volume ?? DEFAULT_VOLUME} %)</span>
      <input type="range" min="1" max="100" step="1" value={value.volume ?? DEFAULT_VOLUME} oninput={(e) => patch({ volume: Number((e.currentTarget as HTMLInputElement).value) })} />
    </label>
    {#if kind === 'track' && !name}
      <label class="check"><input type="checkbox" checked={value.loop ?? false} onchange={(e) => patch({ loop: (e.currentTarget as HTMLInputElement).checked || undefined })} />{t('sound.loop')}</label>
      <div class="row">
        <label class="field small"><span>{t('sound.fadeIn')}</span><input type="number" min="0" max={MAX_FADE_MS / 1000} step="0.5" value={secs(value.fade_in)} onchange={(e) => patch({ fade_in: ms((e.currentTarget as HTMLInputElement).value) })} /></label>
        <label class="field small"><span>{t('sound.fadeOut')}</span><input type="number" min="0" max={MAX_FADE_MS / 1000} step="0.5" value={secs(value.fade_out)} onchange={(e) => patch({ fade_out: ms((e.currentTarget as HTMLInputElement).value) })} /></label>
      </div>
    {/if}
    {#if slide}
      <fieldset class="start" aria-describedby="{uid}-st-hint{startErr.length ? ` ${uid}-st-err` : ''}">
        <legend>{t('sound.start')}</legend>
        <div class="row">
          <label class="field small"><span>{t('sound.startSeconds')}</span>
            <span class="unit"><input type="number" min="0" max={MAX_OFFSET} step="0.1" inputmode="decimal" value={startSecs} onchange={(e) => setStart(startAt, Number((e.currentTarget as HTMLInputElement).value), startBefore)} /><span aria-hidden="true">{t('sound.unitSeconds')}</span></span>
          </label>
          <label class="field small"><span>{t('sound.startDir')}</span>
            <select value={startBefore ? 'before' : 'after'} onchange={(e) => setStart(startAt, startSecs, (e.currentTarget as HTMLSelectElement).value === 'before')}>
              <option value="after">{t('sound.startAfter')}</option>
              {#if startAt === 'countdown_end'}<option value="before">{t('sound.startBefore')}</option>{/if}
            </select>
          </label>
          <label class="field small"><span>{t('sound.startAnchor')}</span>
            <select value={startAt} onchange={(e) => setStart((e.currentTarget as HTMLSelectElement).value as StartAnchor, startSecs, startBefore)}>
              {#each anchors as a (a)}<option value={a}>{t('sound.anchor.' + a)}</option>{/each}
              {#if !anchors.includes(startAt)}<option value={startAt}>{t('sound.anchor.' + startAt)}</option>{/if}
            </select>
          </label>
        </div>
        <small class="hint" id="{uid}-st-hint">{kind === 'track' ? t('sound.startHintTrack') : t('sound.startHint')}</small>
        {#if startErr.length}<small class="error-text" id="{uid}-st-err">{startErr.map((k) => t(k)).join(' ')}</small>{/if}
      </fieldset>
    {/if}
    {#if isUpload}
      <label class="field"><span>{t('sound.titleLabel')}</span><input value={value.title ?? ''} maxlength="200" oninput={(e) => patch({ title: (e.currentTarget as HTMLInputElement).value || undefined })} /></label>
      <label class="field"><span>{t('sound.transcript')}</span>
        <textarea rows="3" maxlength={MAX_TRANSCRIPT} value={value.transcript ?? ''} aria-describedby="{uid}-tr" oninput={(e) => patch({ transcript: (e.currentTarget as HTMLTextAreaElement).value || undefined })}></textarea>
        <small class="hint" id="{uid}-tr">{t('sound.transcriptHint')}</small>
      </label>
    {/if}
  {:else}
    <button class="btn sm browse" type="button" aria-expanded={browsing} aria-controls="{uid}-lib" onclick={() => (browsing = !browsing)}>
      <Icon name={browsing ? 'chevron-up' : 'search'} size={16} />{browsing ? t('soundlib.close') : t('soundlib.browse')}
    </button>
    <div id="{uid}-lib" hidden={!browsing}>
      {#if browsing}<SoundLibrary {kind} onpick={(s) => set(s)} org={info?.upload !== false} />{/if}
    </div>
    <div class="row">
      {#if library?.length}
        <label class="field small"><span>{t('sound.library')}</span>
          <select value="" onchange={(e) => pickFile((e.currentTarget as HTMLSelectElement).value)}>
            <option value="">{t('sound.choose')}</option>
            {#each library as m, i (m.id)}<option value={m.id}>{t('sound.libraryItem', { n: library.length - i, size: formatMB(m.size), date: formatDate(m.created_at, lang()) })}</option>{/each}
          </select>
        </label>
      {/if}
    </div>
    {#if info?.upload !== false}
      <label class="btn sm upload"><Icon name="upload" size={16} />{busy ? t('editor.uploading') : t('sound.upload')}<input type="file" accept="audio/mpeg,audio/mp4,audio/aac,audio/ogg,audio/wav,audio/x-wav,.mp3,.m4a,.aac,.ogg,.oga,.opus,.wav" class="sr-only" onchange={upload} /></label>
      <p class="hint">{t('sound.uploadHint', { size: formatMB(info?.max_bytes ?? 0) })}</p>
    {/if}
  {/if}
</fieldset>

<style>
  .sfield { border: 0; padding: 0; margin: 0 0 1rem; display: grid; gap: 0.4rem; }
  legend { font-weight: 650; padding: 0; margin-bottom: 0.3rem; }
  .current { display: flex; align-items: center; gap: 0.4rem; margin: 0; font-weight: 650; }
  .row { display: flex; gap: 0.4rem; align-items: end; flex-wrap: wrap; }
  .row .field { margin-bottom: 0; }
  .upload, .browse { cursor: pointer; position: relative; justify-self: start; }
  .upload:focus-within { box-shadow: var(--focus); }
  .hint { margin: 0; }
  input[type='range'] { accent-color: var(--primary); }
  .start { border: 1px solid var(--border); border-radius: 8px; padding: 0.4rem 0.6rem 0.5rem; margin: 0; display: grid; gap: 0.3rem; }
  .start legend { font-weight: 650; font-size: 0.95rem; padding: 0 0.2rem; margin: 0; }
  .unit { display: inline-flex; align-items: center; gap: 0.3rem; }
  .unit input { width: 6rem; }
</style>
