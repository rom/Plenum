// "Join with QR code" on the join page: the phone's camera reads the QR
// code on the big screen and the app opens that session.
//
// Two parts, both free of Svelte so they can be tested:
//  * joinTargetOf() decides whether a decoded text is a join link of THIS
//    server (or a bare code) and returns the in-app path to open. It never
//    returns the scanned text itself: the path is rebuilt from the code or
//    token alone, so a QR code cannot send anyone elsewhere (no open
//    redirect, no javascript:/data: URLs, no extra path or query).
//  * QRScanner is the camera state machine: it asks for the camera only in
//    start(), prefers the rear camera, stops every track in stop(), and
//    decodes frames with the browser's BarcodeDetector where there is one,
//    else with a small decoder that is loaded only when the scanner opens.

import { isBareCode } from './router';
import { isQRToken, normalizeCode } from './code';

/** What a decoded QR text leads to. */
export type ScanTarget =
  | { ok: true; path: string; code?: string }
  | { ok: false; text: string };

/** Longest text considered at all (QR codes hold at most ~4 kB). */
export const MAX_SCAN_TEXT = 2048;

const CODE_TEXT = /^[0-9A-Za-z][0-9A-Za-z \-]{2,18}[0-9A-Za-z]$/;
const JOIN_PATH = /^\/(?:embed\/)?(?:j|join)\/([0-9A-Za-z]{4,12})\/?$/;
// A host name without scheme, as join bars show it ("plenum.example.com/j/…").
const SCHEMELESS = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*(:\d{1,5})?\//i;

/** Hosts (host[:port], lower case) that count as this server. */
export function ownHosts(origin: string, publicURL?: string): string[] {
  const hosts: string[] = [];
  for (const u of [origin, publicURL]) {
    if (!u) continue;
    try {
      const p = new URL(u);
      if ((p.protocol === 'http:' || p.protocol === 'https:') && !hosts.includes(p.host)) hosts.push(p.host);
    } catch {
      // A malformed public_url adds nothing.
    }
  }
  return hosts;
}

/** The base path of the public URL ("/plenum" for https://x/plenum/), or "". */
function basePath(publicURL?: string): string {
  if (!publicURL) return '';
  try {
    return new URL(publicURL).pathname.replace(/\/+$/, '');
  } catch {
    return '';
  }
}

const refuse = (text: string): ScanTarget => ({ ok: false, text });

/**
 * Turns a decoded QR text into the page to open, or refuses it.
 * Accepted: a bare join code ("123 456", "math101"), or an http(s) link
 * whose host is this app's origin or the configured public URL and whose
 * path is a join route (/j/CODE, /join/CODE, /embed/j/CODE, /CODE) or the
 * QR join link /q#TOKEN. Anything else, including other hosts, user info
 * in the URL, other schemes, extra path segments and encoded characters in
 * the code, is refused.
 */
export function joinTargetOf(raw: string, origin: string, publicURL?: string): ScanTarget {
  const text = String(raw ?? '');
  const clean = text.trim();
  if (!clean || clean.length > MAX_SCAN_TEXT || /[\u0000-\u001f\u007f]/.test(clean)) return refuse(text.slice(0, MAX_SCAN_TEXT));
  if (CODE_TEXT.test(clean)) {
    const code = normalizeCode(clean);
    return code ? { ok: true, path: '/j/' + code, code } : refuse(text);
  }
  let href = clean;
  if (!/^[a-z][a-z0-9+.-]*:/i.test(href)) {
    if (href.startsWith('/')) {
      // A path on its own: only a single leading slash, never //host or /\host.
      if (/^\/[/\\]/.test(href)) return refuse(text);
      href = origin.replace(/\/+$/, '') + href;
    } else if (SCHEMELESS.test(href)) {
      href = 'https://' + href;
    } else {
      return refuse(text);
    }
  }
  let u: URL;
  try {
    u = new URL(href);
  } catch {
    return refuse(text);
  }
  if (u.protocol !== 'https:' && u.protocol !== 'http:') return refuse(text);
  if (u.username || u.password) return refuse(text);
  if (!ownHosts(origin, publicURL).includes(u.host)) return refuse(text);
  let path = u.pathname;
  const base = basePath(publicURL);
  if (base && (path === base || path.startsWith(base + '/'))) path = path.slice(base.length) || '/';
  if (path === '/q' || path === '/q/') {
    const tok = u.hash.replace(/^#/, '');
    return isQRToken(tok) ? { ok: true, path: '/q#' + tok } : refuse(text);
  }
  const m = path.match(JOIN_PATH);
  let code = '';
  if (m) code = m[1];
  else {
    const seg = path.replace(/^\/|\/$/g, '');
    if (seg && !seg.includes('/') && isBareCode(seg)) code = seg;
  }
  code = normalizeCode(code);
  return code ? { ok: true, path: '/j/' + code, code } : refuse(text);
}

// ---------------------------------------------------------------------------
// Camera and decoding.

/** Reads a QR code from the current video frame; null when none is seen. */
export interface FrameDecoder {
  decode(video: HTMLVideoElement): Promise<string | null>;
}

export type ScanState = 'idle' | 'starting' | 'scanning' | 'paused' | 'found' | 'error';
export type ScanError = 'insecure' | 'unsupported' | 'denied' | 'nocamera' | 'busy' | 'failed';

export interface ScannerDeps {
  /** window.isSecureContext: browsers offer the camera only over HTTPS or on localhost. */
  secure: boolean;
  /** navigator.mediaDevices?.getUserMedia, bound; absent without a camera API. */
  getUserMedia?: (c: MediaStreamConstraints) => Promise<MediaStream>;
  /** Builds the frame decoder (BarcodeDetector or the lazily loaded fallback). */
  decoder: () => Promise<FrameDecoder>;
  /** Decides what a decoded text opens (joinTargetOf bound to this server). */
  target: (text: string) => ScanTarget;
  /** Timer for the next frame. */
  later?: (fn: () => void, ms: number) => unknown;
  cancel?: (id: unknown) => void;
}

/** How often a frame is decoded while scanning (ms). */
export const SCAN_INTERVAL = 250;

/** Maps a getUserMedia failure to what the person is told. */
export function cameraError(e: unknown): ScanError {
  const name = (e as { name?: string } | null)?.name ?? '';
  if (name === 'NotAllowedError' || name === 'PermissionDeniedError' || name === 'SecurityError') return 'denied';
  if (name === 'NotFoundError' || name === 'DevicesNotFoundError' || name === 'OverconstrainedError') return 'nocamera';
  if (name === 'NotReadableError' || name === 'TrackStartError' || name === 'AbortError') return 'busy';
  if (name === 'NotSupportedError' || name === 'TypeError') return 'unsupported';
  return 'failed';
}

/** The camera request: video only, the rear camera when there is one. */
export const CAMERA_CONSTRAINTS: MediaStreamConstraints = {
  audio: false,
  video: { facingMode: { ideal: 'environment' }, width: { ideal: 1280 }, height: { ideal: 720 } },
};

export class QRScanner {
  state: ScanState = 'idle';
  error: ScanError | null = null;
  /** The last decoded text that is not a join link of this server. */
  rejected = '';
  /** Where to go once a join QR code was read. */
  found: string | null = null;
  stream: MediaStream | null = null;
  torch = false;
  torchAvailable = false;
  /** Called after every change of the fields above. */
  onchange: () => void = () => {};

  private video: HTMLVideoElement | null = null;
  private dec: FrameDecoder | null = null;
  private timer: unknown = null;
  private run = 0;
  private later: (fn: () => void, ms: number) => unknown;
  private cancel: (id: unknown) => void;

  constructor(private deps: ScannerDeps) {
    this.later = deps.later ?? ((fn, ms) => setTimeout(fn, ms));
    this.cancel = deps.cancel ?? ((id) => clearTimeout(id as ReturnType<typeof setTimeout>));
  }

  private set(state: ScanState, error: ScanError | null = null) {
    this.state = state;
    this.error = error;
    this.onchange();
  }

  /** Asks for the camera and starts decoding frames from `video`. Only
   *  ever call this from a button press. */
  async start(video: HTMLVideoElement | null): Promise<void> {
    this.stop();
    const run = ++this.run;
    this.video = video;
    this.rejected = '';
    this.found = null;
    if (!this.deps.getUserMedia) {
      this.set('error', this.deps.secure ? 'unsupported' : 'insecure');
      return;
    }
    if (!this.deps.secure) {
      this.set('error', 'insecure');
      return;
    }
    this.set('starting');
    let stream: MediaStream;
    try {
      [stream, this.dec] = await Promise.all([this.deps.getUserMedia(CAMERA_CONSTRAINTS), this.dec ? Promise.resolve(this.dec) : this.deps.decoder()]);
    } catch (e) {
      if (run !== this.run) return;
      this.set('error', cameraError(e));
      return;
    }
    if (run !== this.run) {
      // Closed while the permission prompt was open.
      stopStream(stream);
      return;
    }
    this.stream = stream;
    const track = stream.getVideoTracks()[0];
    const caps = (track?.getCapabilities?.() ?? {}) as { torch?: boolean };
    this.torchAvailable = !!caps.torch;
    this.torch = false;
    if (video) {
      video.srcObject = stream;
      try {
        await video.play();
      } catch {
        // Autoplay of a muted inline video is allowed; ignore odd refusals.
      }
    }
    if (run !== this.run) return;
    this.set('scanning');
    this.schedule(run);
  }

  private schedule(run: number) {
    this.timer = this.later(() => void this.tick(run), SCAN_INTERVAL);
  }

  /** Decodes one frame; exported for tests through start(). */
  private async tick(run: number): Promise<void> {
    if (run !== this.run || this.state !== 'scanning' || !this.dec || !this.video) return;
    let text: string | null = null;
    try {
      text = await this.dec.decode(this.video);
    } catch {
      text = null;
    }
    if (run !== this.run || this.state !== 'scanning') return;
    if (text) {
      const t = this.deps.target(text);
      if (t.ok) {
        this.found = t.path;
        this.release();
        this.set('found');
        return;
      }
      if (t.text !== this.rejected) {
        this.rejected = t.text;
        this.onchange();
      }
    }
    this.schedule(run);
  }

  /** Turns the torch on or off where the camera has one. */
  async setTorch(on: boolean): Promise<void> {
    const track = this.stream?.getVideoTracks()[0];
    if (!track || !this.torchAvailable) return;
    try {
      await track.applyConstraints({ advanced: [{ torch: on } as MediaTrackConstraintSet] });
      this.torch = on;
    } catch {
      this.torchAvailable = false;
      this.torch = false;
    }
    this.onchange();
  }

  private release() {
    this.run++;
    if (this.timer !== null) this.cancel(this.timer);
    this.timer = null;
    if (this.stream) stopStream(this.stream);
    this.stream = null;
    if (this.video) this.video.srcObject = null;
    this.torch = false;
    this.torchAvailable = false;
  }

  /** Stops the camera (dialog closed, page left). */
  stop(): void {
    const had = this.state !== 'idle';
    this.release();
    if (had) this.set('idle');
  }

  /** Stops the camera while the page is hidden; start() resumes. */
  pause(): void {
    if (this.state !== 'scanning' && this.state !== 'starting') return;
    this.release();
    this.set('paused');
  }
}

/** Stops every track of a stream. */
export function stopStream(stream: MediaStream): void {
  for (const t of stream.getTracks()) t.stop();
}

// ---------------------------------------------------------------------------
// Decoders.

interface DetectorLike {
  detect(source: unknown): Promise<Array<{ rawValue: string }>>;
}
interface DetectorCtor {
  new (opts: { formats: string[] }): DetectorLike;
  getSupportedFormats?: () => Promise<string[]>;
}

/** The native BarcodeDetector when it reads QR codes, else null. */
export async function nativeDecoder(g: { BarcodeDetector?: unknown } = globalThis as never): Promise<FrameDecoder | null> {
  const Ctor = g.BarcodeDetector as DetectorCtor | undefined;
  if (typeof Ctor !== 'function') return null;
  try {
    const formats = (await Ctor.getSupportedFormats?.()) ?? ['qr_code'];
    if (!formats.includes('qr_code')) return null;
    const det = new Ctor({ formats: ['qr_code'] });
    return {
      async decode(video) {
        if (video.readyState < 2) return null;
        const codes = await det.detect(video);
        return codes[0]?.rawValue ?? null;
      },
    };
  } catch {
    return null;
  }
}

type JsQR = (data: Uint8ClampedArray, width: number, height: number, opts?: { inversionAttempts?: 'dontInvert' | 'onlyInvert' | 'attemptBoth' | 'invertFirst' }) => { data: string } | null;

/** Longest side of the frame handed to the fallback decoder (px). */
export const FALLBACK_SIZE = 640;

/** A decoder that draws frames on a canvas and reads them with jsQR. */
export function canvasDecoder(jsqr: JsQR, canvas: HTMLCanvasElement): FrameDecoder {
  const ctx = canvas.getContext('2d', { willReadFrequently: true }) as CanvasRenderingContext2D | null;
  return {
    async decode(video) {
      const vw = video.videoWidth;
      const vh = video.videoHeight;
      if (!ctx || video.readyState < 2 || !vw || !vh) return null;
      const scale = Math.min(1, FALLBACK_SIZE / Math.max(vw, vh));
      const w = Math.round(vw * scale);
      const h = Math.round(vh * scale);
      canvas.width = w;
      canvas.height = h;
      ctx.drawImage(video, 0, 0, w, h);
      const img = ctx.getImageData(0, 0, w, h);
      return jsqr(img.data, w, h, { inversionAttempts: 'attemptBoth' })?.data ?? null;
    },
  };
}

/** The best decoder this browser has: native, else jsQR (loaded now). */
export async function bestDecoder(
  load: () => Promise<JsQR> = async () => (await import('jsqr')).default as unknown as JsQR,
  makeCanvas: () => HTMLCanvasElement = () => document.createElement('canvas'),
  g?: { BarcodeDetector?: unknown },
): Promise<FrameDecoder> {
  return (await nativeDecoder(g)) ?? canvasDecoder(await load(), makeCanvas());
}
