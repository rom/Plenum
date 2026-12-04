// The organisation's sound library (GET/POST /api/v1/sounds/org, DELETE
// /api/v1/sounds/org/{id}): uploads people shared with everybody. The
// list is loaded once per page and refreshed after changes.

import { api } from './api';
import type { LibraryKind } from './soundlib/index';
import { fold } from './soundlib/index';

export interface OrgSound {
  /** The uploaded media's id (its source is "/media/<id>"). */
  id: string;
  title: string;
  kind: LibraryKind;
  added_by: string;
  added_by_name: string;
  created_at: number;
  mime: string;
  size: number;
  mine: boolean;
  can_remove: boolean;
}

export interface OrgSoundList {
  sounds: OrgSound[];
  can_share: boolean;
}

const EMPTY: OrgSoundList = { sounds: [], can_share: false };
let pending: Promise<OrgSoundList> | null = null;

/** The organisation's sounds (an empty list when the server refuses, e.g. without the media permission). */
export function loadOrgSounds(fresh = false): Promise<OrgSoundList> {
  if (!pending || fresh) pending = api.get<OrgSoundList>('/api/v1/sounds/org').catch(() => EMPTY);
  return pending;
}

/** Shares one of the user's uploads; resolves the new entry. */
export async function shareOrgSound(mediaSrc: string, title: string, kind: LibraryKind): Promise<OrgSound> {
  const id = mediaSrc.replace(/^\/media\//, '');
  const out = await api.post<OrgSound>('/api/v1/sounds/org', { id, title, kind });
  pending = null;
  return out;
}

/** Removes a sound from the organisation's library (the upload stays). */
export async function unshareOrgSound(id: string): Promise<void> {
  await api.del('/api/v1/sounds/org/' + encodeURIComponent(id));
  pending = null;
}

/** Filters shared sounds by kind ("" for all) and words in the title or the sharer's name. */
export function filterOrgSounds(list: OrgSound[], kind: LibraryKind | '', text: string): OrgSound[] {
  const words = fold(text).split(/\s+/).filter(Boolean);
  return list.filter((s) => (!kind || s.kind === kind) && words.every((w) => fold(s.title + ' ' + s.added_by_name).includes(w)));
}
