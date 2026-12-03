// Join QR codes for the big screen, the presenter console and the phone
// remote. The server renders them (POST /api/v1/qr, the link travels in the
// body so it never lands in a log); images are cached per link, so a frame
// that repeats the same link does not fetch again.

import type { JoinView } from './types';

export interface QRPoster {
  post<T>(path: string, body?: unknown, headers?: Record<string, string>): Promise<T>;
}

const cache = new Map<string, Promise<string>>();
const MAX = 16;

/** Returns a data: URI of the QR code for a join link of this server. */
export function qrImage(api: QRPoster, url: string): Promise<string> {
  let p = cache.get(url);
  if (!p) {
    if (cache.size >= MAX) cache.clear();
    p = api.post<{ qr: string }>('/api/v1/qr', { url }).then((r) => r.qr);
    // A failed request is not remembered: the next frame tries again.
    p.catch(() => cache.delete(url));
    cache.set(url, p);
  }
  return p;
}

/** Forgets cached images (tests). */
export function resetQRCache(): void {
  cache.clear();
}

/** What the QR code should encode: the frame's join link, else the code URL. */
export function joinTarget(join: JoinView | undefined, codeURL: string): string {
  return join?.url || codeURL;
}

/** Whether people may type the code (QR-only presentations hide it). */
export function showsCode(join: JoinView | undefined): boolean {
  return !join?.qr_only;
}
