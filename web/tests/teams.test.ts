import { describe, expect, it } from 'vitest';
import { MAX_TEAMS, MIN_TEAMS, TEAM_COLORS, enableTeams, resizeTeams, teamBars, teamById, teamProblems } from '../src/lib/teams';
import type { TeamEntry } from '../src/lib/types';

const t = (k: string, v?: Record<string, string | number>) => `${k}:${v?.n}`;

describe('teams', () => {
  it('grows and shrinks within 2–12, keeping existing teams', () => {
    const two = resizeTeams([], 2, t);
    expect(two.map((x) => x.name)).toEqual(['teams.defaultName:1', 'teams.defaultName:2']);
    expect(two.map((x) => x.color)).toEqual(TEAM_COLORS.slice(0, 2));
    expect(two[0].id).toMatch(/^[A-Za-z0-9_-]{1,32}$/);
    const four = resizeTeams(two, 4, t);
    expect(four.slice(0, 2)).toEqual(two);
    expect(resizeTeams(four, 3, t)).toEqual(four.slice(0, 3));
    expect(resizeTeams([], 1, t)).toHaveLength(MIN_TEAMS);
    expect(resizeTeams([], 99, t)).toHaveLength(MAX_TEAMS);
    expect(resizeTeams([], Number.NaN, t)).toHaveLength(MIN_TEAMS);
    // Colours already used are not repeated while unused ones remain.
    const custom = resizeTeams([{ id: 'a', name: 'A', color: TEAM_COLORS[1].toLowerCase() }], 2, t);
    expect(custom[1].color).toBe(TEAM_COLORS[0]);
    // More teams than colours wrap around.
    const all = resizeTeams(TEAM_COLORS.map((c, i) => ({ id: 'x' + i, name: 'N' + i, color: c })).slice(0, 11), 12, t);
    expect(all[11].color).toBe(TEAM_COLORS[11]);
  });
  it('enables team play with defaults', () => {
    const ts = enableTeams(undefined, t);
    expect(ts).toMatchObject({ enabled: true, assign: 'choose', scoring: 'average' });
    expect(ts.teams).toHaveLength(2);
    const kept = enableTeams({ enabled: false, assign: 'auto', scoring: 'sum', teams: resizeTeams([], 3, t) }, t);
    expect(kept).toMatchObject({ enabled: true, assign: 'auto', scoring: 'sum' });
    expect(kept.teams).toHaveLength(3);
  });
  it('finds problems the server would refuse', () => {
    expect(teamProblems(undefined)).toEqual([]);
    expect(teamProblems({ enabled: false, assign: 'choose', scoring: 'sum', teams: [{ id: 'a', name: '', color: '#000000' }] })).toEqual([]);
    const ts = { enabled: true, assign: 'choose' as const, scoring: 'sum' as const, teams: [
      { id: 'a', name: ' ', color: '#000000' }, { id: 'b', name: 'Red', color: '#000000' }, { id: 'c', name: 'red ', color: '#000000' }] };
    expect(teamProblems(ts)).toEqual(['teams.problem.name', 'teams.problem.duplicate']);
    expect(teamProblems({ ...ts, teams: undefined })).toEqual([]);
  });
  it('bar widths: relative to the best, empty and zero safe', () => {
    const e = (score: number): TeamEntry => ({ rank: 1, id: String(score), name: '', color: '', score, total: 0, members: 0 });
    expect(teamBars([e(800), e(400), e(0)])).toEqual([100, 50, 0]);
    expect(teamBars([e(0), e(0)])).toEqual([0, 0]);
    expect(teamBars([])).toEqual([]);
    expect(teamBars([e(3), e(1)])).toEqual([100, 33.3]);
  });
  it('looks teams up by id', () => {
    const ts = enableTeams(undefined, t);
    expect(teamById(ts, ts.teams![1].id)).toBe(ts.teams![1]);
    expect(teamById(ts, 'nope')).toBeUndefined();
    expect(teamById(ts, undefined)).toBeUndefined();
    expect(teamById(undefined, 'x')).toBeUndefined();
  });
});
