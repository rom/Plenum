// Team play helpers (internal/model/teams.go, internal/live/teams.go).
import { localID } from './slides';
import type { Team, TeamEntry, TeamSettings } from './types';

export const MIN_TEAMS = 2;
export const MAX_TEAMS = 12;
export const MAX_TEAM_NAME = 40;

/** Default palette, identical to model.TeamColors (each ≥ 3:1 against white). */
export const TEAM_COLORS = ['#2563EB', '#DC2626', '#059669', '#D97706', '#7C3AED', '#DB2777', '#0891B2', '#65A30D', '#EA580C', '#4F46E5', '#0D9488', '#9333EA'];

type T = (k: string, v?: Record<string, string | number>) => string;

function clampCount(n: number): number {
  return Math.min(MAX_TEAMS, Math.max(MIN_TEAMS, Math.round(Number.isFinite(n) ? n : MIN_TEAMS)));
}

/** Grows or shrinks the team list to n teams, keeping existing teams. */
export function resizeTeams(teams: Team[], n: number, t: T): Team[] {
  const want = clampCount(n);
  const out = teams.slice(0, want);
  const used = new Set(out.map((x) => x.color.toUpperCase()));
  while (out.length < want) {
    const color = TEAM_COLORS.find((c) => !used.has(c)) ?? TEAM_COLORS[out.length % TEAM_COLORS.length];
    used.add(color);
    out.push({ id: localID('t'), name: t('teams.defaultName', { n: out.length + 1 }), color });
  }
  return out;
}

/** Team settings for a presentation that turns team play on. */
export function enableTeams(current: TeamSettings | undefined, t: T): TeamSettings {
  return { assign: current?.assign ?? 'choose', scoring: current?.scoring ?? 'average', enabled: true, teams: resizeTeams(current?.teams ?? [], Math.max(MIN_TEAMS, current?.teams?.length ?? 0), t) };
}

/** Problems that would make the server refuse the settings, as i18n keys. */
export function teamProblems(ts: TeamSettings | undefined): string[] {
  if (!ts?.enabled) return [];
  const out: string[] = [];
  const names = new Set<string>();
  for (const tm of ts.teams ?? []) {
    const n = tm.name.trim().toLowerCase();
    if (!n) out.push('teams.problem.name');
    else if (names.has(n)) out.push('teams.problem.duplicate');
    names.add(n);
  }
  return [...new Set(out)];
}

/** Bar widths in percent of the best team score (0 when nobody scored). */
export function teamBars(entries: TeamEntry[]): number[] {
  const top = Math.max(0, ...entries.map((e) => e.score));
  return entries.map((e) => (top > 0 ? Math.round((Math.max(0, e.score) / top) * 1000) / 10 : 0));
}

/** The team with id, or undefined. */
export function teamById(ts: TeamSettings | undefined, id: string | undefined): Team | undefined {
  return id ? ts?.teams?.find((x) => x.id === id) : undefined;
}
