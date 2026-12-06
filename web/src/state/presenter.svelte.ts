import { api, ApiError } from '../lib/api';
import { LiveStream, realtimeOptions, type ConnState } from '../lib/sse';
import type { CohostConsole, PresenterFrame } from '../lib/types';
import { cohostHeaders } from '../lib/cohost';
import { runBase } from '../lib/rehearsal';
import { app, errorText, toast } from './app.svelte';
import { t } from './i18n.svelte';

export interface PresenterLive {
  readonly frame: PresenterFrame | null;
  readonly conn: ConnState;
  readonly error: string;
  control(action: string, extra?: Record<string, unknown>): Promise<void>;
  /** Switches projector mode and/or the big-screen text scale (persisted). */
  projector(change: { enabled?: boolean; scale?: number }): Promise<void>;
  /** Sends a Q&A moderation command; resolves to the id of a created reply or label. */
  qa(action: string, extra?: Record<string, unknown>): Promise<string | undefined>;
  stop(): void;
}

/**
 * Subscribes to a presentation's presenter stream (used by console and screen).
 * With moderator: true it uses the Q&A moderation endpoints, which the
 * moderator role may use (same frames, no session control).
 * With cohost: true it uses the co-host console endpoints: the frames of
 * .../cohost, live controls the co-host's capabilities allow, and Q&A
 * commands marked as the console's (the presenter's activity line).
 * With rehearsal: true, id is a rehearsal run id and every request goes to
 * the run's sandbox endpoints instead of the real session.
 */
export function presenterLive(id: string, opts: { moderator?: boolean; rehearsal?: boolean; cohost?: boolean } = {}): PresenterLive {
  const base = opts.rehearsal ? runBase(id) : `/api/v1/presentations/${id}`;
  const kind = opts.rehearsal ? 'live' : opts.cohost ? 'cohost' : opts.moderator ? 'qa' : 'live';
  const snapURL = `${base}/${kind}`;
  const streamURL = `${base}/${kind}/stream`;
  const wsURL = `${base}/${kind}/ws`;
  const controlURL = `${base}/${opts.cohost && !opts.rehearsal ? 'cohost' : 'live'}`;
  const headers = opts.cohost && !opts.rehearsal ? cohostHeaders : undefined;
  // The co-host snapshot wraps the frame with what the caller may do.
  const snapshot = async () => {
    const r = await api.get<PresenterFrame | CohostConsole>(snapURL);
    return 'live' in r && !('type' in r) ? r.live : (r as PresenterFrame);
  };
  const s = $state({ frame: null as PresenterFrame | null, conn: 'connecting' as ConnState, error: '' });
  const accept = (f: PresenterFrame) => {
    if (f.type !== 'presenter') return;
    // Ignore frames older than what we already applied (control responses race the stream).
    if (s.frame && f.version < s.frame.version && f.server_time <= s.frame.server_time) return;
    s.frame = f;
  };
  const stream = new LiveStream<PresenterFrame>({
    url: streamURL,
    ...realtimeOptions(app.info?.realtime, wsURL, location, typeof WebSocket !== 'undefined'),
    onFrame: accept,
    onState: (c) => (s.conn = c),
    poll: snapshot,
    staleMs: 45000,
  }).start();
  // First paint without waiting for the stream.
  snapshot()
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
        accept(await api.post<PresenterFrame>(controlURL, { action, ...extra }));
      } catch (e) {
        if (e instanceof ApiError && e.code === 'bad_action') return; // e.g. "next" on the last slide
        if (e instanceof ApiError && e.code === 'rate_limited') return toast(t('present.tooFast'), 'error');
        toast(errorText(e, t('common.error')), 'error');
      }
    },
    async projector(change) {
      try {
        accept(await api.post<PresenterFrame>(`${base}/projector`, change));
      } catch (e) {
        toast(errorText(e, t('common.error')), 'error');
      }
    },
    async qa(action, extra = {}) {
      try {
        const r = await api.post<{ id: string; frame: PresenterFrame }>(`${base}/qa`, { action, ...extra }, headers);
        accept(r.frame);
        return r.id || undefined;
      } catch (e) {
        toast(errorText(e, t('common.error')), 'error');
        return undefined;
      }
    },
    stop() {
      stream.stop();
    },
  };
}
