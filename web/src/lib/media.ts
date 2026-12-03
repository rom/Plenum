// Pure helpers for image choice, slider with target and slide videos:
// editor checks, slider maths, video address parsing (mirrors
// internal/model/media.go), embed URLs and big-screen playback sync.
import type { Slide, Video, VideoInfo, VideoView } from './types';

/** Most options on an image choice slide (model.MaxImageOptions). */
export const MAX_IMAGE_OPTIONS = 12;
/** Default slider tolerance: 5 % of the range (model.DefaultToleranceShare). */
export const DEFAULT_TOLERANCE_SHARE = 0.05;

// ---------- editor checks ----------

/** Problems that would make the server reject an image choice, slider or video. */
export function mediaProblems(s: Slide): string[] {
  const p: string[] = [];
  if (s.type === 'image_choice') {
    const opts = s.options ?? [];
    if (opts.length < 2) p.push('editor.problem.options');
    if (opts.length > MAX_IMAGE_OPTIONS) p.push('editor.problem.tooManyImages');
    if (opts.some((o) => !o.image)) p.push('editor.problem.optionImage');
    if (opts.some((o) => !(o.alt ?? '').trim())) p.push('editor.problem.optionAlt');
  }
  if (s.type === 'slider') {
    const lo = s.min_value ?? 0;
    const hi = s.max_value ?? 100;
    const step = s.step ?? 1;
    if (!(hi > lo) || !(step > 0) || step > hi - lo) p.push('editor.problem.range');
    else {
      if (s.correct_value !== undefined && (s.correct_value < lo || s.correct_value > hi)) p.push('editor.problem.correctValue');
      if (s.tolerance !== undefined && (s.tolerance < 0 || s.tolerance > hi - lo)) p.push('editor.problem.tolerance');
    }
  }
  if (s.video && !validVideo(s.video)) p.push('editor.problem.video');
  if (s.video?.captions_lang && !LANG_TAG.test(s.video.captions_lang)) p.push('editor.problem.captionsLang');
  return p;
}

// ---------- slider ----------

/** The distance from the target that counts as close. */
export function sliderTolerance(s: Pick<Slide, 'tolerance' | 'min_value' | 'max_value'>): number {
  if (s.tolerance !== undefined) return s.tolerance;
  const span = (s.max_value ?? 100) - (s.min_value ?? 0);
  return Number((span * DEFAULT_TOLERANCE_SHARE).toPrecision(12));
}

/** Where v sits on [min, max], as a percentage clamped to 0–100. */
export function sliderPercent(v: number, min: number, max: number): number {
  if (!(max > min) || !Number.isFinite(v)) return 0;
  return Math.min(100, Math.max(0, ((v - min) / (max - min)) * 100));
}

/** The middle of the range snapped to the step: where an untouched slider starts. */
export function sliderStart(min: number, max: number, step: number): number {
  const s = step > 0 ? step : 1;
  const k = Math.round((max - min) / 2 / s);
  return Number(Math.min(max, min + k * s).toPrecision(12));
}

// ---------- video addresses ----------

const YT = /^[A-Za-z0-9_-]{11}$/;
const VIMEO = /^[0-9]{1,12}$/;
const PEERTUBE = /^[A-Za-z0-9-]{8,64}$/;
const HOST = /^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/;
const MEDIA = /^\/media\/[A-Za-z0-9_-]{1,32}$/;
const LANG_TAG = /^[a-z]{2,3}(?:-[A-Za-z0-9]{2,8})?$/;

/** Turns a pasted address into a video, or null when it is not one Plenum can show. */
export function parseVideoURL(raw: string): Video | null {
  const s = raw.trim();
  if (MEDIA.test(s)) return { kind: 'file', src: s };
  let u: URL;
  try {
    u = new URL(s);
  } catch {
    return null;
  }
  if ((u.protocol !== 'https:' && u.protocol !== 'http:') || u.username || u.password) return null;
  const host = u.hostname.toLowerCase().replace(/^www\./, '');
  const parts = u.pathname.split('/').filter(Boolean);
  const last = parts[parts.length - 1] ?? '';
  let v: Video | null = null;
  if (host === 'youtube.com' || host === 'm.youtube.com' || host === 'youtube-nocookie.com') {
    const id = u.searchParams.get('v') ?? (parts.length === 2 && ['embed', 'shorts', 'live', 'v'].includes(parts[0]) ? parts[1] : '');
    v = { kind: 'youtube', src: id };
  } else if (host === 'youtu.be') {
    v = { kind: 'youtube', src: last };
  } else if (host === 'vimeo.com' || host === 'player.vimeo.com') {
    v = { kind: 'vimeo', src: parts.find((x) => VIMEO.test(x)) ?? last };
  } else {
    const ok = (parts.length === 2 && parts[0] === 'w') || (parts.length === 3 && parts[0] === 'videos' && (parts[1] === 'watch' || parts[1] === 'embed'));
    if (!ok || u.port) return null;
    v = { kind: 'peertube', host: u.hostname.toLowerCase(), src: last };
  }
  return validVideo(v) ? v : null;
}

/** Whether a video has a well-formed source for its kind. */
export function validVideo(v: Video): boolean {
  switch (v.kind) {
    case 'file':
      return MEDIA.test(v.src);
    case 'youtube':
      return YT.test(v.src);
    case 'vimeo':
      return VIMEO.test(v.src);
    case 'peertube':
      return !!v.host && HOST.test(v.host) && PEERTUBE.test(v.src);
  }
  return false;
}

/** Whether the server allows showing the video (embeds are opt-in per provider). */
export function videoAllowed(v: Video, info: VideoInfo | undefined): boolean {
  if (v.kind === 'file') return true;
  const e = info?.embeds;
  if (!e) return false;
  if (v.kind === 'youtube') return e.youtube;
  if (v.kind === 'vimeo') return e.vimeo;
  return e.peertube.includes(v.host ?? '');
}

/** The provider's display name. */
export function providerName(v: Video): string {
  return { file: '', youtube: 'YouTube', vimeo: 'Vimeo', peertube: 'PeerTube' }[v.kind] + (v.kind === 'peertube' && v.host ? ` (${v.host})` : '');
}

/**
 * The iframe address of an embed: the privacy-friendly player of each
 * provider, never autoplaying. api enables the postMessage control used by
 * the big screen.
 */
export function embedURL(v: Video, origin: string, api = false): string {
  const id = encodeURIComponent(v.src);
  switch (v.kind) {
    case 'youtube': {
      const q = new URLSearchParams({ rel: '0', playsinline: '1', modestbranding: '1' });
      if (api) {
        q.set('enablejsapi', '1');
        q.set('origin', origin);
      }
      return `https://www.youtube-nocookie.com/embed/${id}?${q}`;
    }
    case 'vimeo':
      return `https://player.vimeo.com/video/${id}?dnt=1&playsinline=1`;
    case 'peertube':
      return `https://${v.host}/videos/embed/${id}?${api ? 'api=1&' : ''}p2p=0&warningTitle=0&peertubeLink=0`;
  }
  return '';
}

/** The origin messages to an embed are sent to. */
export function embedOrigin(v: Video): string {
  if (v.kind === 'youtube') return 'https://www.youtube-nocookie.com';
  if (v.kind === 'vimeo') return 'https://player.vimeo.com';
  if (v.kind === 'peertube') return `https://${v.host}`;
  return '';
}

export type PlayerCommand = 'play' | 'pause' | 'seek';

/** The postMessage payload that asks an embedded player to play, pause or seek. */
export function embedCommand(kind: Video['kind'], cmd: PlayerCommand, seconds = 0, id = 1): string {
  switch (kind) {
    case 'youtube': {
      const func = { play: 'playVideo', pause: 'pauseVideo', seek: 'seekTo' }[cmd];
      return JSON.stringify({ event: 'command', func, args: cmd === 'seek' ? [seconds, true] : [] });
    }
    case 'vimeo':
      return JSON.stringify(cmd === 'seek' ? { method: 'setCurrentTime', value: seconds } : { method: cmd });
    case 'peertube':
      // PeerTube's embed API speaks JSChannel with the "peertube" scope.
      return JSON.stringify({ id, method: `peertube::${cmd}`, params: cmd === 'seek' ? seconds : undefined });
  }
  return '';
}

// ---------- big screen playback ----------

/**
 * The position (seconds) the screen should be at now, from a presenter
 * frame's video view: the frame's position plus the time that has passed
 * since the frame was made, while playing. offset is serverTime − local
 * clock at reception.
 */
export function expectedPosition(view: VideoView, serverTime: number, nowLocal: number, offset: number): number {
  if (!view.playing) return Math.max(0, view.position);
  return Math.max(0, view.position + (nowLocal + offset - serverTime) / 1000);
}

/** Seek only when the screen has drifted more than this (seconds), or on a jump. */
export const DRIFT_LIMIT = 2;

/** Whether the local player must seek to follow the presenter. */
export function needsSeek(current: number, expected: number, seqChanged: boolean, duration = Infinity): boolean {
  if (seqChanged) return true;
  const target = Math.min(expected, Number.isFinite(duration) ? duration : expected);
  return Math.abs(current - target) > DRIFT_LIMIT;
}

/** Formats seconds as m:ss or h:mm:ss. */
export function formatTime(seconds: number): string {
  const s = Math.max(0, Math.floor(Number.isFinite(seconds) ? seconds : 0));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, '0');
  return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

/** Formats a byte count as MB for upload limits. */
export function formatMB(bytes: number): string {
  return `${Math.round((bytes / (1 << 20)) * 10) / 10} MB`;
}

/** Whether a picked file looks like an accepted video (the server sniffs again). */
export function acceptableVideo(file: { type: string; name: string }): boolean {
  return /^video\/(mp4|webm)$/.test(file.type) || /\.(mp4|m4v|webm)$/i.test(file.name);
}
