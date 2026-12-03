import { api, ApiError } from '../lib/api';
import { LiveStream, realtimeOptions, type ConnState } from '../lib/sse';
import type { PresenterFrame } from '../lib/types';
import { app, errorText, toast } from './app.svelte';
import { t } from './i18n.svelte';

export interface PresenterLive {
  readonly frame: PresenterFrame | null;
  readonly conn: ConnState;
  readonly error: string;
  control(action: string, extra?: Record<string, unknown>): Promise<void>;
  /** Switches projector mode and/or the big-screen text scale (persisted). */
  projector(change: { enabled?: boolean; scale?: number }): Promise<void>;
  stop(): void;
}

/** Subscribes to a presentation's presenter stream (used by console and screen). */
export function presenterLive(id: string): PresenterLive {
  const s = $state({ frame: null as PresenterFrame | null, conn: 'connecting' as ConnState, error: '' });
  const accept = (f: PresenterFrame) => {
    if (f.type !== 'presenter') return;
    // Ignore frames older than what we already applied (control responses race the stream).
    if (s.frame && f.version < s.frame.version && f.server_time <= s.frame.server_time) return;
    s.frame = f;
  };
  const stream = new LiveStream<PresenterFrame>({
    url: `/api/v1/presentations/${id}/live/stream`,
    ...realtimeOptions(app.info?.realtime, `/api/v1/presentations/${id}/live/ws`, location, typeof WebSocket !== 'undefined'),
    onFrame: accept,
    onState: (c) => (s.conn = c),
    poll: () => api.get<PresenterFrame>(`/api/v1/presentations/${id}/live`),
    staleMs: 45000,
  }).start();
  // First paint without waiting for the stream.
  api
    .get<PresenterFrame>(`/api/v1/presentations/${id}/live`)
    .then(accept)
    .catch((e) => (s.error = e instanceof ApiError && e.status === 404 ? t('common.forbidden') : errorText(e, t('common.error'))));

  return {
    get frame() {
      return s.frame;
    },
    get conn() {
      return s.conn;
    },
    get error() {
      return s.error;
    },
    async control(action, extra = {}) {
      try {
        accept(await api.post<PresenterFrame>(`/api/v1/presentations/${id}/live`, { action, ...extra }));
      } catch (e) {
        if (e instanceof ApiError && e.code === 'bad_action') return; // e.g. "next" on the last slide
        toast(errorText(e, t('common.error')), 'error');
      }
    },
    async projector(change) {
      try {
        accept(await api.post<PresenterFrame>(`/api/v1/presentations/${id}/projector`, change));
      } catch (e) {
        toast(errorText(e, t('common.error')), 'error');
      }
    },
    stop() {
      stream.stop();
    },
  };
}
