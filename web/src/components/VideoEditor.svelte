<script lang="ts">
  import type { Slide, VideoInfo } from '../lib/types';
  import { api, ApiError } from '../lib/api';
  import { acceptableVideo, formatMB, parseVideoURL, providerName, videoAllowed } from '../lib/media';
  import { toast } from '../state/app.svelte';
  import { t } from '../state/i18n.svelte';
  import Icon from './Icon.svelte';

  // A slide's video: an uploaded MP4/WebM file (with optional WebVTT
  // captions) or an embed from a provider the server enables.
  let { slide, changed, info }: { slide: Slide; changed: () => void; info?: VideoInfo | null } = $props();

  let url = $state('');
  let urlError = $state('');
  let busy = $state('');
  const v = $derived(slide.video);
  const anyEmbed = $derived(!!info && (info.embeds.youtube || info.embeds.vimeo || info.embeds.peertube.length > 0));

  async function send(file: File, path: string, kind: string): Promise<string | undefined> {
    busy = kind;
    try {
      const r = await api.request<{ url: string }>(path, { method: 'POST', raw: file, contentType: file.type || 'application/octet-stream' });
      return r.url;
    } catch (e) {
      toast(e instanceof ApiError && e.status === 413 ? t('video.tooLarge', { size: formatMB(info?.max_bytes ?? 0) }) : e instanceof ApiError && e.status === 415 ? t('video.unsupported') : t('editor.uploadError'), 'error');
      return undefined;
    } finally {
      busy = '';
    }
  }

  async function uploadVideo(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const f = input.files?.[0];
    input.value = '';
    if (!f) return;
    if (!acceptableVideo(f)) {
      toast(t('video.unsupported'), 'error');
      return;
    }
    if (info && f.size > info.max_bytes) {
      toast(t('video.tooLarge', { size: formatMB(info.max_bytes) }), 'error');
      return;
    }
    const src = await send(f, '/api/v1/media/video', 'video');
    if (src) {
      slide.video = { kind: 'file', src, title: slide.video?.title };
      changed();
    }
  }

  async function uploadCaptions(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const f = input.files?.[0];
    input.value = '';
    if (!f || !slide.video) return;
    const src = await send(f, '/api/v1/media/captions', 'captions');
    if (src && slide.video) {
      slide.video = { ...slide.video, captions: src };
      changed();
    }
  }

  function addURL(e: SubmitEvent) {
    e.preventDefault();
    const parsed = parseVideoURL(url);
    if (!parsed) {
      urlError = t('video.badURL');
      return;
    }
    if (!videoAllowed(parsed, info ?? undefined)) {
      urlError = t('video.providerOff', { provider: providerName(parsed) });
      return;
    }
    urlError = '';
    url = '';
    slide.video = { ...parsed, title: slide.video?.title };
    changed();
  }

  function patch(p: Partial<NonNullable<Slide['video']>>) {
    if (!slide.video) return;
    slide.video = { ...slide.video, ...p };
    changed();
  }
  function remove() {
    slide.video = undefined;
    changed();
  }
</script>

<fieldset class="vid-ed">
  <legend>{t('video.label')} <small class="muted">({t('common.optional')})</small></legend>
  {#if v}
    <p class="current"><Icon name="video" size={18} />{v.kind === 'file' ? t('video.uploaded') : providerName(v)}
      {#if v.kind !== 'file' && !videoAllowed(v, info ?? undefined)}<span class="warn">{t('video.notEnabled')}</span>{/if}
    </p>
    <label class="field"><span>{t('video.title')}</span><input value={v.title ?? ''} maxlength="200" oninput={(e) => patch({ title: (e.currentTarget as HTMLInputElement).value })} /><small class="hint">{t('video.titleHint')}</small></label>
    {#if v.kind === 'file'}
      <div class="row">
        {#if v.captions}
          <span class="pill"><Icon name="check" size={14} />{t('video.captions')}</span>
          <button class="btn sm ghost" type="button" onclick={() => patch({ captions: undefined, captions_lang: undefined })}>{t('video.removeCaptions')}</button>
        {:else}
          <label class="btn sm upload"><Icon name="upload" size={16} />{busy === 'captions' ? t('editor.uploading') : t('video.addCaptions')}<input type="file" accept=".vtt,text/vtt" class="sr-only" onchange={uploadCaptions} /></label>
        {/if}
      </div>
      {#if v.captions}
        <label class="field small"><span>{t('video.captionsLang')}</span><input value={v.captions_lang ?? ''} maxlength="35" placeholder="en" oninput={(e) => patch({ captions_lang: (e.currentTarget as HTMLInputElement).value.trim() || undefined })} /></label>
      {:else}
        <p class="hint">{t('video.captionsHint')}</p>
      {/if}
    {/if}
    <label class="check"><input type="checkbox" checked={!!v.on_phones} onchange={(e) => patch({ on_phones: (e.currentTarget as HTMLInputElement).checked })} />{t('video.onPhones')}</label>
    <p class="hint">{t('video.onPhonesHint')}</p>
    <button class="btn sm danger" type="button" onclick={remove}><Icon name="trash" size={16} />{t('video.remove')}</button>
  {:else}
    {#if info?.upload !== false}
      <label class="btn sm upload"><Icon name="upload" size={16} />{busy === 'video' ? t('editor.uploading') : t('video.upload')}<input type="file" accept="video/mp4,video/webm,.mp4,.m4v,.webm" class="sr-only" onchange={uploadVideo} /></label>
      <p class="hint">{t('video.uploadHint', { size: formatMB(info?.max_bytes ?? 0) })}</p>
    {/if}
    {#if anyEmbed}
      <form class="url" onsubmit={addURL}>
        <label class="field"><span>{t('video.url')}</span>
          <input type="url" bind:value={url} placeholder="https://…" aria-invalid={!!urlError} aria-describedby="video-url-err" />
        </label>
        <button class="btn sm" type="submit" disabled={!url.trim()}><Icon name="link" size={16} />{t('video.addURL')}</button>
      </form>
      <p id="video-url-err" class="hint" class:error-text={!!urlError} role={urlError ? 'alert' : undefined}>{urlError || t('video.urlHint')}</p>
    {:else if info?.upload === false}
      <p class="hint">{t('video.off')}</p>
    {/if}
  {/if}
</fieldset>

<style>
  .vid-ed { border: 0; padding: 0; margin: 0 0 1rem; display: grid; gap: 0.4rem; justify-items: start; }
  .vid-ed > * { justify-self: stretch; }
  .vid-ed > .btn, .vid-ed > label.btn { justify-self: start; }
  legend { font-weight: 650; padding: 0; margin-bottom: 0.3rem; }
  .current { display: flex; align-items: center; gap: 0.4rem; margin: 0; font-weight: 650; flex-wrap: wrap; }
  .warn { color: var(--danger); font-weight: 600; font-size: 0.85rem; }
  .row { display: flex; gap: 0.4rem; align-items: center; flex-wrap: wrap; }
  .upload { cursor: pointer; position: relative; }
  .upload:focus-within { box-shadow: var(--focus); }
  .url { display: flex; gap: 0.4rem; align-items: end; }
  .url .field { flex: 1; margin-bottom: 0; }
  .hint { margin: 0; }
</style>
