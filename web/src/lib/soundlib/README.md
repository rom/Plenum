# The sound library: origin and licence

Every sound in Plenum's built-in sound library (`library:<id>`, listed in
`index.ts`) is original work made for Plenum by its contributors. No sound
is sampled, recorded, downloaded or derived from an existing recording or
sound bank. There are no audio files: the web app synthesises each sound
when it first plays, from the recipes in this folder.

* `dsp.ts`: the building blocks (oscillators, noise, filters, envelopes,
  simple physical models, reverb, echo, loudness normalisation and a
  limiter), written from the textbook techniques they name (PolyBLEP,
  state-variable filter, Karplus–Strong, Freeverb-style reverb,
  BS.1770-style gated loudness).
* `effects.ts`: one recipe per effect.
* `music.ts`: one recipe per music loop. The melodies, chord progressions
  and drum patterns were written for Plenum; none quotes an existing tune.
* `render.ts`, `worker.ts`, `load.ts`: render a recipe with a fixed seed
  (the same sound on every device), in a Web Worker, and cache the result.

Licence: the same as Plenum, the MIT License in the repository's
`LICENSE` file. The sounds may be used, changed and shared on its terms.

When you add a sound, give it a new id (ids are never reused or renamed,
because presentations store them), add it to `model.LibrarySounds` in
`internal/model/sound.go`, add its name and description to all five
languages, and keep it original: do not reproduce a recognisable melody,
jingle or sound logo.
