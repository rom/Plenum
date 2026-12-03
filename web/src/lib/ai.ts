// Client side of the optional AI assistant. The server decides everything
// (whether AI is enabled, the per-presentation opt-out, limits, fallbacks);
// this module fetches its status, calls the endpoints and defensively
// normalises the answers. Everything here is rendered as plain text: model
// output is untrusted, even after the server sanitised it.

import type { Api } from './api';
import type { Presentation, Slide } from './types';

export interface AIProviderInfo {
  name: string;
  kind: string;
  residency: string;
}

export interface AIStatus {
  enabled: boolean;
  providers: AIProviderInfo[];
  residency: string[];
}

/** Provenance of an AI answer: "ai", or "fallback" with a reason. */
export interface AIMeta {
  source: 'ai' | 'fallback';
  reason?: string;
  provider?: string;
  residency?: string;
}

export interface AITheme {
  title: string;
  summary: string;
  quotes: string[];
  count: number;
}

export interface AISummary {
  ai: AIMeta;
  overview: string;
  themes: AITheme[];
  items: number;
}

export interface AIFollowUp {
  slide: Slide;
  rationale: string;
}

export interface AIFollowUps {
  ai: AIMeta;
  suggestions: AIFollowUp[];
}

export interface AIQuestions {
  ai: AIMeta;
  presentation: Presentation;
  images?: { found: number; stored: number; skipped: number };
}

export const disabledStatus: AIStatus = { enabled: false, providers: [], residency: [] };

/** Reasons the server reports for a fallback; anything else is "unavailable". */
export const fallbackReasons = ['disabled', 'opted_out', 'rate_limited', 'busy', 'timeout', 'input_too_large', 'output_too_large', 'invalid_output', 'auth', 'empty', 'unavailable'] as const;

const str = (v: unknown, max: number): string => (typeof v === 'string' ? v.slice(0, max) : '');
const arr = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? Math.floor(v) : 0);

export function normalizeStatus(raw: unknown): AIStatus {
  const r = (raw ?? {}) as Record<string, unknown>;
  if (r.enabled !== true) return { ...disabledStatus };
  const providers = arr(r.providers)
    .map((p) => p as Record<string, unknown>)
    .map((p) => ({ name: str(p?.name, 64), kind: str(p?.kind, 32), residency: str(p?.residency, 32) }))
    .filter((p) => p.name);
  const residency = arr(r.residency).map((x) => str(x, 32)).filter(Boolean);
  return { enabled: true, providers, residency };
}

export function normalizeMeta(raw: unknown): AIMeta {
  const r = (raw ?? {}) as Record<string, unknown>;
  if (r.source === 'ai') return { source: 'ai', provider: str(r.provider, 64), residency: str(r.residency, 32) };
  const reason = str(r.reason, 32);
  return { source: 'fallback', reason: (fallbackReasons as readonly string[]).includes(reason) ? reason : 'unavailable' };
}

export function normalizeSummary(raw: unknown): AISummary {
  const r = (raw ?? {}) as Record<string, unknown>;
  const themes = arr(r.themes)
    .slice(0, 8)
    .map((x) => x as Record<string, unknown>)
    .map((x) => ({
      title: str(x?.title, 120),
      summary: str(x?.summary, 600),
      quotes: arr(x?.quotes).map((q) => str(q, 300)).filter(Boolean).slice(0, 3),
      count: num(x?.count),
    }))
    .filter((x) => x.title);
  return { ai: normalizeMeta(r.ai), overview: str(r.overview, 600), themes, items: num(r.items) };
}

export function normalizeFollowUps(raw: unknown): AIFollowUps {
  const r = (raw ?? {}) as Record<string, unknown>;
  const suggestions = arr(r.suggestions)
    .slice(0, 5)
    .map((x) => x as Record<string, unknown>)
    .filter((x) => x && typeof x.slide === 'object' && x.slide !== null && typeof (x.slide as Slide).title === 'string')
    .map((x) => ({ slide: x.slide as Slide, rationale: str(x.rationale, 400) }));
  return { ai: normalizeMeta(r.ai), suggestions };
}

/** The i18n key that explains where a result came from. */
export function metaKey(m: AIMeta): string {
  return m.source === 'ai' ? 'ai.generated' : 'ai.fallback.' + (m.reason || 'unavailable');
}

/** Option labels of a suggested slide, for a compact preview. */
export function optionLabels(s: Slide): string[] {
  return (s.options ?? []).map((o) => o.label).filter(Boolean);
}

let statusCache: Promise<AIStatus> | null = null;

/** Fetches (once) whether AI features are available to this user. */
export function aiStatus(api: Api, refresh = false): Promise<AIStatus> {
  if (!statusCache || refresh) {
    statusCache = api.get<unknown>('/api/v1/ai').then(normalizeStatus, () => ({ ...disabledStatus }));
  }
  return statusCache;
}

export async function aiSummary(api: Api, id: string, slide?: string): Promise<AISummary> {
  const q = slide ? '?slide=' + encodeURIComponent(slide) : '';
  return normalizeSummary(await api.post<unknown>(`/api/v1/presentations/${encodeURIComponent(id)}/ai/summary${q}`));
}

/**
 * Suggests follow-up questions. With a slide, suggestions follow up on that
 * question only (open text and multiple choice), optionally also using the
 * visible Q&A questions.
 */
export async function aiFollowUps(api: Api, id: string, focus?: { slide: string; qa?: boolean }): Promise<AIFollowUps> {
  const q = focus ? '?slide=' + encodeURIComponent(focus.slide) + (focus.qa ? '&qa=1' : '') : '';
  return normalizeFollowUps(await api.post<unknown>(`/api/v1/presentations/${encodeURIComponent(id)}/ai/followups${q}`));
}

/** Drafts questions from a PowerPoint file or outline text with AI. */
export async function aiQuestions(api: Api, params: URLSearchParams, body: BodyInit, contentType: string): Promise<AIQuestions> {
  const r = await api.request<Record<string, unknown>>('/api/v1/ai/questions?' + params, { method: 'POST', raw: body, contentType });
  return { ai: normalizeMeta(r?.ai), presentation: r?.presentation as Presentation, images: r?.images as AIQuestions['images'] };
}
