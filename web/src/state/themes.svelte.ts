import { api } from '../lib/api';
import type { ThemeDef } from '../lib/types';

export const themes = $state({ list: [] as (ThemeDef & { decoration?: string })[], loaded: false });

let pending: Promise<void> | null = null;
export function loadThemes(): Promise<void> {
  if (!pending) {
    pending = api
      .get<(ThemeDef & { decoration?: string })[]>('/api/v1/themes')
      .then((l) => {
        themes.list = l;
        themes.loaded = true;
      })
      .catch(() => {
        pending = null;
      });
  }
  return pending;
}

export function decorationOf(name: string): string {
  return themes.list.find((t) => t.name === name)?.decoration ?? 'none';
}
