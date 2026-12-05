import { describe, expect, it, vi } from 'vitest';
import {
  CAMERA_CONSTRAINTS,
  FALLBACK_SIZE,
  MAX_SCAN_TEXT,
  QRScanner,
  SCAN_INTERVAL,
  bestDecoder,
  cameraError,
  canvasDecoder,
  joinTargetOf,
  nativeDecoder,
  ownHosts,
  stopStream,
  type FrameDecoder,
  type ScannerDeps,
} from '../src/lib/qrscan';

const ORIGIN = 'https://plenum.example.com';
const PUBLIC = 'https://join.example.org';
const TOKEN = 'abcdefghjkmnpqrs';
const go = (text: string, origin = ORIGIN, pub: string | undefined = PUBLIC) => joinTargetOf(text, origin, pub);

describe('joinTargetOf: accepted', () => {
  it('bare codes, in any case and grouping', () => {
    expect(go('123456')).toEqual({ ok: true, path: '/j/123456', code: '123456' });
    expect(go(' 123 456 ')).toEqual({ ok: true, path: '/j/123456', code: '123456' });
    expect(go('123-456')).toEqual({ ok: true, path: '/j/123456', code: '123456' });
    expect(go('math101')).toEqual({ ok: true, path: '/j/MATH101', code: 'MATH101' });
    expect(go('MATH101')).toEqual({ ok: true, path: '/j/MATH101', code: 'MATH101' });
    expect(go('123456\n')).toEqual({ ok: true, path: '/j/123456', code: '123456' });
  });
  it('join links on the app origin', () => {
    expect(go('https://plenum.example.com/j/123456')).toMatchObject({ ok: true, path: '/j/123456' });
    expect(go('https://plenum.example.com/j/123456/')).toMatchObject({ ok: true, path: '/j/123456' });
    expect(go('https://plenum.example.com/join/math101')).toMatchObject({ ok: true, path: '/j/MATH101' });
    expect(go('https://plenum.example.com/embed/j/123456')).toMatchObject({ ok: true, path: '/j/123456' });
    expect(go('https://PLENUM.example.COM/j/123456')).toMatchObject({ ok: true, path: '/j/123456' });
    expect(go('https://plenum.example.com:443/j/123456')).toMatchObject({ ok: true, path: '/j/123456' });
  });
  it('join links on the configured public URL, with or without a base path', () => {
    expect(go('https://join.example.org/j/654321')).toMatchObject({ ok: true, path: '/j/654321' });
    expect(go('https://join.example.org/p/j/654321', ORIGIN, 'https://join.example.org/p/')).toMatchObject({ ok: true, path: '/j/654321' });
    expect(go('https://join.example.org/p/q#' + TOKEN, ORIGIN, 'https://join.example.org/p')).toEqual({ ok: true, path: '/q#' + TOKEN });
  });
  it('http links of this host (a printed http QR still opens the app itself)', () => {
    expect(go('http://plenum.example.com/j/123456')).toMatchObject({ ok: true, path: '/j/123456' });
  });
  it('a query string is dropped, never carried over', () => {
    expect(go('https://plenum.example.com/j/123456?next=https://evil.example')).toEqual({ ok: true, path: '/j/123456', code: '123456' });
  });
  it('bare code paths, as the router accepts them', () => {
    expect(go('https://plenum.example.com/123456')).toMatchObject({ ok: true, path: '/j/123456' });
    expect(go('https://plenum.example.com/MATH101')).toMatchObject({ ok: true, path: '/j/MATH101' });
  });
  it('QR join links with a token in the fragment', () => {
    expect(go('https://plenum.example.com/q#' + TOKEN)).toEqual({ ok: true, path: '/q#' + TOKEN });
    expect(go('https://plenum.example.com/q/#' + TOKEN)).toEqual({ ok: true, path: '/q#' + TOKEN });
  });
  it('links without a scheme and paths on their own', () => {
    expect(go('plenum.example.com/j/123456')).toMatchObject({ ok: true, path: '/j/123456' });
    expect(go('join.example.org/q#' + TOKEN)).toEqual({ ok: true, path: '/q#' + TOKEN });
    expect(go('/j/123456')).toMatchObject({ ok: true, path: '/j/123456' });
    expect(go('/q#' + TOKEN)).toEqual({ ok: true, path: '/q#' + TOKEN });
  });
  it('localhost with a port during development', () => {
    expect(go('http://localhost:5173/j/123456', 'http://localhost:5173', '')).toMatchObject({ ok: true, path: '/j/123456' });
    expect(go('http://localhost:8080/j/123456', 'http://localhost:5173', '')).toEqual({ ok: false, text: 'http://localhost:8080/j/123456' });
  });
});

describe('joinTargetOf: refused', () => {
  const refused = (text: string, origin = ORIGIN, pub: string | undefined = PUBLIC) => {
    const r = go(text, origin, pub);
    expect(r.ok, text).toBe(false);
    return r;
  };
  it('other hosts and look-alikes', () => {
    refused('https://evil.example/j/123456');
    refused('https://plenum.example.com.evil.example/j/123456');
    refused('https://evilplenum.example.com/j/123456');
    refused('https://sub.plenum.example.com/j/123456');
    refused('https://plenum.example.com:8443/j/123456');
    refused('evil.example/j/123456');
  });
  it('user info, backslashes and protocol-relative tricks', () => {
    refused('https://plenum.example.com@evil.example/j/123456');
    refused('https://user:pw@plenum.example.com/j/123456');
    refused('https://evil.example\\@plenum.example.com/j/123456');
    refused('https://evil.example#@plenum.example.com/j/123456');
    refused('//evil.example/j/123456');
    refused('/\\evil.example/j/123456');
    refused('https://evil.example/https://plenum.example.com/j/123456');
  });
  it('other schemes', () => {
    refused('javascript:alert(1)');
    refused('JavaScript:alert(1)//plenum.example.com/j/123456');
    refused('data:text/html,<script>alert(1)</script>');
    refused('vbscript:msgbox(1)');
    refused('file:///etc/passwd');
    refused('ftp://plenum.example.com/j/123456');
    refused('blob:https://plenum.example.com/1234-5678');
    refused('intent://plenum.example.com/j/123456#Intent;end');
    refused('mailto:someone@plenum.example.com');
  });
  it('other paths of this server, trailing paths and wrong codes', () => {
    refused('https://plenum.example.com/');
    refused('https://plenum.example.com/dashboard');
    refused('https://plenum.example.com/login?next=/j/123456');
    refused('https://plenum.example.com/j/123456/extra');
    refused('https://plenum.example.com/j/123456/../../dashboard/x');
    refused('https://plenum.example.com/j/12');
    refused('https://plenum.example.com/j/1234567890123');
    refused('https://plenum.example.com/j/');
    refused('https://plenum.example.com/x/j/123456');
    refused('https://plenum.example.com/dashbord');
    refused('https://join.example.org/other/j/654321', ORIGIN, 'https://join.example.org/p');
  });
  it('encoded characters in the code', () => {
    refused('https://plenum.example.com/j/123%2F456');
    refused('https://plenum.example.com/j/%31%32%33%34%35%36');
    refused('https://plenum.example.com/j/123456%0d%0aLocation:evil');
    refused('https://plenum.example.com/%2F%2Fevil.example');
    refused('https://plenum.example.com/j/１２３４５６');
  });
  it('QR join links with a bad or missing token', () => {
    refused('https://plenum.example.com/q');
    refused('https://plenum.example.com/q#short');
    refused('https://plenum.example.com/q#ABCDEFGHJKMNPQRS');
    refused('https://plenum.example.com/q?t=' + TOKEN);
    refused('https://evil.example/q#' + TOKEN);
  });
  it('text, control characters, empty and huge input', () => {
    refused('');
    refused('   ');
    refused('Hello there, welcome to the lecture');
    refused('12');
    refused('123\u0000456');
    refused('https://plenum.example.com/j/123456\u0007');
    refused('1'.repeat(MAX_SCAN_TEXT + 1));
    refused('WIFI:S:guest;T:WPA;P:secret;;');
    refused('not a url at all://');
    refused('https://[::1');
    refused(null as unknown as string);
  });
  it('shows the decoded text (capped) when refused', () => {
    expect(go('https://evil.example/x')).toEqual({ ok: false, text: 'https://evil.example/x' });
    const long = 'x'.repeat(MAX_SCAN_TEXT + 50);
    const r = go(long);
    expect(r.ok === false && r.text.length).toBe(MAX_SCAN_TEXT);
  });
  it('a malformed public URL adds no host', () => {
    expect(ownHosts(ORIGIN, 'not a url')).toEqual(['plenum.example.com']);
    expect(ownHosts(ORIGIN, 'ftp://plenum.example.com')).toEqual(['plenum.example.com']);
    expect(ownHosts(ORIGIN, ORIGIN + '/')).toEqual(['plenum.example.com']);
    refused('https://plenum.example.org/j/123456', ORIGIN, 'garbage');
    expect(go('https://plenum.example.com/j/123456', ORIGIN, 'garbage')).toMatchObject({ ok: true });
  });
});

describe('cameraError', () => {
  it('maps getUserMedia failures', () => {
    expect(cameraError({ name: 'NotAllowedError' })).toBe('denied');
    expect(cameraError({ name: 'PermissionDeniedError' })).toBe('denied');
    expect(cameraError({ name: 'SecurityError' })).toBe('denied');
    expect(cameraError({ name: 'NotFoundError' })).toBe('nocamera');
    expect(cameraError({ name: 'DevicesNotFoundError' })).toBe('nocamera');
    expect(cameraError({ name: 'OverconstrainedError' })).toBe('nocamera');
    expect(cameraError({ name: 'NotReadableError' })).toBe('busy');
    expect(cameraError({ name: 'TrackStartError' })).toBe('busy');
    expect(cameraError({ name: 'AbortError' })).toBe('busy');
    expect(cameraError({ name: 'NotSupportedError' })).toBe('unsupported');
    expect(cameraError(new TypeError('x'))).toBe('unsupported');
    expect(cameraError(new Error('x'))).toBe('failed');
    expect(cameraError(null)).toBe('failed');
  });
});

// --- Scanner state machine with fake camera, video and timers.

function fakeTrack(caps: Record<string, unknown> = {}, applyFails = false) {
  return {
    stopped: false,
    stop() {
      this.stopped = true;
    },
    getCapabilities: () => caps,
    applyConstraints: vi.fn(async () => {
      if (applyFails) throw new Error('no');
    }),
  };
}
function fakeStream(track = fakeTrack()) {
  return { track, getTracks: () => [track], getVideoTracks: () => [track] } as unknown as MediaStream & { track: ReturnType<typeof fakeTrack> };
}
function fakeVideo(playFails = false) {
  return { srcObject: null as unknown, play: vi.fn(async () => { if (playFails) throw new Error('autoplay'); }) } as unknown as HTMLVideoElement;
}
function harness(opts: Partial<ScannerDeps> & { texts?: Array<string | null | Error> } = {}) {
  const timers: Array<() => void> = [];
  const texts = opts.texts ?? [];
  const decoder: FrameDecoder = {
    decode: vi.fn(async () => {
      const t = texts.shift();
      if (t instanceof Error) throw t;
      return t ?? null;
    }),
  };
  const stream = fakeStream();
  const deps: ScannerDeps = {
    secure: true,
    getUserMedia: vi.fn(async () => stream),
    decoder: vi.fn(async () => decoder),
    target: (t) => joinTargetOf(t, ORIGIN, PUBLIC),
    later: (fn) => {
      timers.push(fn);
      return fn;
    },
    cancel: vi.fn((id) => {
      const i = timers.indexOf(id as () => void);
      if (i >= 0) timers.splice(i, 1);
    }),
    ...opts,
  };
  const sc = new QRScanner(deps);
  const changes: string[] = [];
  sc.onchange = () => changes.push(sc.state + (sc.error ? ':' + sc.error : ''));
  const flush = async () => {
    const fn = timers.shift();
    fn?.();
    await new Promise((r) => setTimeout(r, 0));
  };
  return { sc, deps, stream, decoder, timers, changes, flush };
}

describe('QRScanner', () => {
  it('asks for the rear camera, scans and finds a join code', async () => {
    const h = harness({ texts: [null, 'https://evil.example/x', 'https://evil.example/x', 'https://plenum.example.com/j/123456'] });
    const video = fakeVideo();
    expect(h.sc.state).toBe('idle');
    await h.sc.start(video);
    expect(h.deps.getUserMedia).toHaveBeenCalledWith(CAMERA_CONSTRAINTS);
    expect((CAMERA_CONSTRAINTS.video as { facingMode: unknown }).facingMode).toEqual({ ideal: 'environment' });
    expect(CAMERA_CONSTRAINTS.audio).toBe(false);
    expect(video.srcObject).toBe(h.stream);
    expect(h.sc.state).toBe('scanning');
    await h.flush(); // nothing
    expect(h.sc.rejected).toBe('');
    await h.flush(); // refused text
    expect(h.sc.rejected).toBe('https://evil.example/x');
    expect(h.sc.state).toBe('scanning');
    const n = h.changes.length;
    await h.flush(); // same refused text: no new change
    expect(h.changes.length).toBe(n);
    await h.flush(); // found
    expect(h.sc.state).toBe('found');
    expect(h.sc.found).toBe('/j/123456');
    expect(h.stream.track.stopped).toBe(true);
    expect(video.srcObject).toBeNull();
    expect(h.changes).toEqual(['starting', 'scanning', 'scanning', 'found']);
    expect(h.timers.length).toBe(0);
  });

  it('keeps scanning when a frame fails to decode', async () => {
    const h = harness({ texts: [new Error('frame'), '654321'] });
    await h.sc.start(fakeVideo());
    await h.flush();
    expect(h.sc.state).toBe('scanning');
    await h.flush();
    expect(h.sc.found).toBe('/j/654321');
  });

  it('explains an insecure context without asking for the camera', async () => {
    const h = harness({ secure: false });
    await h.sc.start(fakeVideo());
    expect(h.sc.state).toBe('error');
    expect(h.sc.error).toBe('insecure');
    expect(h.deps.getUserMedia).not.toHaveBeenCalled();
    const h2 = harness({ secure: false, getUserMedia: undefined });
    await h2.sc.start(null);
    expect(h2.sc.error).toBe('insecure');
  });

  it('reports a browser without a camera API', async () => {
    const h = harness({ getUserMedia: undefined });
    await h.sc.start(fakeVideo());
    expect(h.sc.error).toBe('unsupported');
  });

  it('reports a denied permission and a missing camera', async () => {
    const denied = harness({ getUserMedia: vi.fn(async () => Promise.reject({ name: 'NotAllowedError' })) });
    await denied.sc.start(fakeVideo());
    expect(denied.sc.state).toBe('error');
    expect(denied.sc.error).toBe('denied');
    const none = harness({ getUserMedia: vi.fn(async () => Promise.reject({ name: 'NotFoundError' })) });
    await none.sc.start(fakeVideo());
    expect(none.sc.error).toBe('nocamera');
  });

  it('reports a decoder that cannot load', async () => {
    const h = harness({ decoder: vi.fn(async () => Promise.reject(new Error('chunk'))) });
    await h.sc.start(fakeVideo());
    expect(h.sc.error).toBe('failed');
  });

  it('stops the camera when closed, even while the permission prompt is open', async () => {
    let resolve!: (s: MediaStream) => void;
    const stream = fakeStream();
    const h = harness({ getUserMedia: vi.fn(() => new Promise<MediaStream>((r) => (resolve = r))) });
    const p = h.sc.start(fakeVideo());
    expect(h.sc.state).toBe('starting');
    h.sc.stop();
    expect(h.sc.state).toBe('idle');
    resolve(stream);
    await p;
    expect(stream.track.stopped).toBe(true);
    expect(h.sc.state).toBe('idle');
    expect(h.sc.stream).toBeNull();
  });

  it('a late refusal after closing changes nothing', async () => {
    let reject!: (e: unknown) => void;
    const h = harness({ getUserMedia: vi.fn(() => new Promise<MediaStream>((_, r) => (reject = r))) });
    const p = h.sc.start(fakeVideo());
    h.sc.stop();
    reject({ name: 'NotAllowedError' });
    await p;
    expect(h.sc.state).toBe('idle');
  });

  it('closing while the video starts stops the camera and scans nothing', async () => {
    const h = harness();
    const video = fakeVideo();
    (video.play as ReturnType<typeof vi.fn>).mockImplementation(async () => h.sc.stop());
    await h.sc.start(video);
    expect(h.sc.state).toBe('idle');
    expect(h.stream.track.stopped).toBe(true);
    expect(h.timers.length).toBe(0);
  });

  it('stop() stops tracks and timers; a stale tick does nothing', async () => {
    const h = harness({ texts: ['123456'] });
    await h.sc.start(fakeVideo(true));
    expect(h.sc.state).toBe('scanning');
    h.sc.stop();
    expect(h.stream.track.stopped).toBe(true);
    expect(h.deps.cancel).toHaveBeenCalled();
    await h.flush();
    expect(h.decoder.decode).not.toHaveBeenCalled();
    expect(h.sc.state).toBe('idle');
    h.sc.stop(); // idempotent, no change event
    expect(h.changes.at(-1)).toBe('idle');
  });

  it('a result that arrives after closing is ignored', async () => {
    let resolveFrame!: (s: string) => void;
    const h = harness({
      decoder: vi.fn(async () => ({ decode: () => new Promise<string | null>((r) => (resolveFrame = r)) })),
    });
    await h.sc.start(fakeVideo());
    const tick = h.flush();
    h.sc.stop();
    resolveFrame('123456');
    await tick;
    expect(h.sc.found).toBeNull();
    expect(h.sc.state).toBe('idle');
  });

  it('pauses when the page is hidden and resumes with start()', async () => {
    const h = harness({ texts: ['123456'] });
    h.sc.pause(); // idle: nothing
    expect(h.sc.state).toBe('idle');
    await h.sc.start(fakeVideo());
    h.sc.pause();
    expect(h.sc.state).toBe('paused');
    expect(h.stream.track.stopped).toBe(true);
    await h.sc.start(fakeVideo());
    expect(h.sc.state).toBe('scanning');
    expect(h.deps.decoder).toHaveBeenCalledTimes(1); // decoder reused
    await h.flush();
    expect(h.sc.state).toBe('found');
  });

  it('works without a video element and with a stream without tracks', async () => {
    const empty = { getTracks: () => [], getVideoTracks: () => [] } as unknown as MediaStream;
    const h = harness({ getUserMedia: vi.fn(async () => empty) });
    await h.sc.start(null);
    expect(h.sc.state).toBe('scanning');
    await h.flush();
    expect(h.sc.torchAvailable).toBe(false);
    await h.sc.setTorch(true);
    expect(h.sc.torch).toBe(false);
  });

  it('toggles the torch where the camera has one', async () => {
    const track = fakeTrack({ torch: true });
    const h = harness({ getUserMedia: vi.fn(async () => fakeStream(track)) });
    await h.sc.start(fakeVideo());
    expect(h.sc.torchAvailable).toBe(true);
    await h.sc.setTorch(true);
    expect(h.sc.torch).toBe(true);
    expect(track.applyConstraints).toHaveBeenCalledWith({ advanced: [{ torch: true }] });
    await h.sc.setTorch(false);
    expect(h.sc.torch).toBe(false);
  });

  it('hides the torch when switching it fails', async () => {
    const track = fakeTrack({ torch: true }, true);
    const h = harness({ getUserMedia: vi.fn(async () => fakeStream(track)) });
    await h.sc.start(fakeVideo());
    await h.sc.setTorch(true);
    expect(h.sc.torchAvailable).toBe(false);
    expect(h.sc.torch).toBe(false);
  });

  it('uses real timers by default', async () => {
    vi.useFakeTimers();
    try {
      const decoder: FrameDecoder = { decode: vi.fn(async () => '123456') };
      const sc = new QRScanner({ secure: true, getUserMedia: async () => fakeStream(), decoder: async () => decoder, target: (t) => joinTargetOf(t, ORIGIN) });
      await sc.start(fakeVideo());
      await vi.advanceTimersByTimeAsync(SCAN_INTERVAL + 1);
      expect(sc.state).toBe('found');
      await sc.start(fakeVideo());
      sc.stop();
      await vi.advanceTimersByTimeAsync(SCAN_INTERVAL * 2);
      expect(sc.state).toBe('idle');
    } finally {
      vi.useRealTimers();
    }
  });

  it('stopStream stops every track', () => {
    const s = fakeStream();
    stopStream(s);
    expect(s.track.stopped).toBe(true);
  });
});

describe('decoders', () => {
  const ready = (w = 1280, h = 720, rs = 4) => ({ readyState: rs, videoWidth: w, videoHeight: h }) as unknown as HTMLVideoElement;

  it('native BarcodeDetector with QR support', async () => {
    const detect = vi.fn(async () => [{ rawValue: '123456' }]);
    class BD {
      constructor(public o: unknown) {}
      static getSupportedFormats = async () => ['qr_code', 'ean_13'];
      detect = detect;
    }
    const d = await nativeDecoder({ BarcodeDetector: BD });
    expect(d).not.toBeNull();
    expect(await d!.decode(ready())).toBe('123456');
    expect(await d!.decode(ready(0, 0, 1))).toBeNull();
    detect.mockResolvedValueOnce([]);
    expect(await d!.decode(ready())).toBeNull();
  });

  it('no native detector, one without QR, or one that throws', async () => {
    expect(await nativeDecoder({})).toBeNull();
    expect(await nativeDecoder()).toBeNull(); // node has none
    class NoQR {
      static getSupportedFormats = async () => ['ean_13'];
      detect = async () => [];
    }
    expect(await nativeDecoder({ BarcodeDetector: NoQR })).toBeNull();
    class Throws {
      constructor() {
        throw new Error('unsupported');
      }
    }
    expect(await nativeDecoder({ BarcodeDetector: Throws })).toBeNull();
    class NoList {
      detect = async () => [{ rawValue: 'x' }];
    }
    const d = await nativeDecoder({ BarcodeDetector: NoList });
    expect(await d!.decode(ready())).toBe('x');
  });

  function fakeCanvas(ctxOK = true) {
    const ctx = {
      drawImage: vi.fn(),
      getImageData: vi.fn((_x: number, _y: number, w: number, h: number) => ({ data: new Uint8ClampedArray(w * h * 4) })),
    };
    const canvas = { width: 0, height: 0, getContext: vi.fn(() => (ctxOK ? ctx : null)) } as unknown as HTMLCanvasElement;
    return { canvas, ctx };
  }

  it('canvas fallback scales the frame down and reads it with jsQR', async () => {
    const { canvas, ctx } = fakeCanvas();
    const jsqr = vi.fn(() => ({ data: 'https://plenum.example.com/j/123456' }));
    const d = canvasDecoder(jsqr, canvas);
    expect(await d.decode(ready(1920, 1080))).toBe('https://plenum.example.com/j/123456');
    expect(canvas.width).toBe(FALLBACK_SIZE);
    expect(canvas.height).toBe(360);
    expect(ctx.drawImage).toHaveBeenCalled();
    expect(jsqr).toHaveBeenCalledWith(expect.any(Uint8ClampedArray), 640, 360, { inversionAttempts: 'attemptBoth' });
    jsqr.mockReturnValueOnce(null as never);
    expect(await d.decode(ready(320, 240))).toBeNull();
    expect(canvas.width).toBe(320);
    expect(await d.decode(ready(0, 0))).toBeNull();
    expect(await d.decode(ready(640, 480, 1))).toBeNull();
    const none = canvasDecoder(jsqr, fakeCanvas(false).canvas);
    expect(await none.decode(ready())).toBeNull();
  });

  it('bestDecoder prefers native and loads jsQR only without it', async () => {
    const load = vi.fn(async () => vi.fn(() => null));
    class BD {
      detect = async () => [{ rawValue: '1' }];
    }
    await bestDecoder(load, () => fakeCanvas().canvas, { BarcodeDetector: BD });
    expect(load).not.toHaveBeenCalled();
    const d = await bestDecoder(load, () => fakeCanvas().canvas, {});
    expect(load).toHaveBeenCalledTimes(1);
    expect(await d.decode(ready())).toBeNull();
  });

  it('the real jsQR module loads lazily', async () => {
    const d = await bestDecoder(undefined, () => fakeCanvas().canvas, {});
    expect(await d.decode(ready(64, 64))).toBeNull();
  });
});
