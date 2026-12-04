// Renders library sounds from their recipes. Loaded on demand (a dynamic
// import from sound.ts), so pages that never play a library sound do not
// download the recipes.

import { master, RATE, rng, Track } from './dsp';
import effects, { type Recipe } from './effects';
import { libraryItem, LIBRARY, type LibraryItem } from './index';
import { musicRecipes } from './music';

const music = musicRecipes((id) => {
  const x = libraryItem(id)!;
  return { bpm: x.bpm!, bars: x.bars!, beats: x.beats! };
});

/** The recipe of every library item. */
export function recipeOf(item: LibraryItem): Recipe | undefined {
  return item.kind === 'music' ? music[item.id] : effects[item.id];
}

/** A stable seed per id: the same sound on every device. */
function seed(id: string): number {
  let h = 2166136261;
  for (let i = 0; i < id.length; i++) h = Math.imul(h ^ id.charCodeAt(i), 16777619);
  return h >>> 0;
}

/** Renders a library sound to mastered mono samples (null for an unknown id). */
export function renderLibrary(id: string, rate = RATE): Track | null {
  const item = libraryItem(id);
  const recipe = item && recipeOf(item);
  if (!item || !recipe) return null;
  const t = new Track(item.seconds, rate, item.loop);
  recipe(t, rng(seed(id)));
  return master(t, item.trim ?? 0);
}

/** Ids of library items without a recipe (none: checked by the tests). */
export function missingRecipes(): string[] {
  return LIBRARY.filter((x) => !recipeOf(x)).map((x) => x.id);
}

/** A render request from the page to the worker (worker.ts). */
export interface RenderRequest {
  n: number;
  id: string;
}

/** The answer: mono samples at rate, or data null for an unknown id. */
export interface RenderReply {
  n: number;
  id: string;
  data: Float32Array | null;
  rate: number;
  loop: boolean;
}

/** Handles one render request (in the worker, or in the page as a fallback). */
export function handleRender(req: RenderRequest): RenderReply {
  const t = renderLibrary(req.id);
  return { n: req.n, id: req.id, data: t?.data ?? null, rate: t?.rate ?? RATE, loop: t?.loop ?? false };
}
