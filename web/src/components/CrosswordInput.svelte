<script lang="ts">
  import type { Answer, CrossEntry, Slide } from '../lib/types';
  import { clueOrder, puzzleLetters } from '../lib/puzzles';
  import { audienceT } from '../state/audience.svelte';
  import CrosswordBoard from './CrosswordBoard.svelte';
  import Icon from './Icon.svelte';
  const ta = audienceT();

  // A crossword on the phone: the numbered clue list with a typed answer
  // per clue (the server checks it; the answers never reach the phone
  // before the reveal) and, when it fits, a small grid with the
  // participant's own letters.
  let { slide, previous, busy = false, disabled = false, onsubmit }: {
    slide: Slide; previous?: Answer; busy?: boolean; disabled?: boolean; onsubmit: (a: Answer) => void;
  } = $props();

  const grid = $derived(slide.crossword);
  const order = $derived(clueOrder(grid));
  const clue = (id: string) => (slide.options ?? []).find((o) => o.id === id)?.label ?? '';
  // svelte-ignore state_referenced_locally
  let typed = $state<Record<string, string>>({ ...(previous?.clues ?? {}) });
  let active = $state('');
  // Solved words only grow (an unsent answer in the queue carries none).
  let solved = $state(new Set<string>());
  $effect(() => {
    const s = previous?.solved ?? [];
    if (s.some((id) => !solved.has(id))) solved = new Set([...solved, ...s]);
  });
  // The server's answer (it sets start_at) tells which typed words are wrong.
  const checked = $derived(previous?.start_at ? previous : undefined);
  const revealed = $derived(!!slide.revealed);
  const answerOf = (e: CrossEntry) => e.answer ?? '';
  const showGrid = $derived(!!grid && grid.width <= 15 && grid.height <= 15);
  const solvedCount = $derived(order.across.length + order.down.length === 0 ? 0 : [...solved].length);
  const total = $derived(order.across.length + order.down.length);

  function status(e: CrossEntry): 'solved' | 'wrong' | 'short' | '' {
    if (solved.has(e.id)) return 'solved';
    const v = typed[e.id] ?? '';
    if (!v.trim()) return '';
    const n = [...(puzzleLetters(v) ?? v)].length;
    if (n !== e.length) return 'short';
    if (checked && (checked.clues?.[e.id] ?? '') === v) return 'wrong';
    return '';
  }
  let last: Record<string, string> = {};
  function send(e: CrossEntry) {
    const v = (typed[e.id] ?? '').trim();
    if (solved.has(e.id) || disabled || revealed || (last[e.id] ?? (previous?.clues?.[e.id] ?? '')) === v) return;
    last = { ...last, [e.id]: v };
    onsubmit({ clues: { [e.id]: v } });
  }
  function key(ev: KeyboardEvent, e: CrossEntry) {
    if (ev.key === 'Enter') {
      ev.preventDefault();
      send(e);
    }
  }
</script>

{#if !grid}
  <p class="hint">{ta('part.notReady')}</p>
{:else}
  <div class="cw">
    <p class="progress" aria-live="polite">{revealed ? ta('crossword.revealed') : ta('crossword.progress', { count: solvedCount, total })}</p>
    {#if showGrid}
      <div class="board">
        <CrosswordBoard {grid} typed={typed} {solved} {active} label={ta('crossword.gridLabel', { across: grid.width, down: grid.height })} />
      </div>
    {/if}
    <p class="hint">{ta('crossword.hint')}</p>
    {#each [{ dir: 'across', list: order.across }, { dir: 'down', list: order.down }] as { dir, list } (dir)}
      {#if list.length}
        <fieldset>
          <legend>{ta('crossword.' + dir)}</legend>
          {#each list as e (e.id)}
            {@const st = status(e)}
            <div class="clue" class:solved={st === 'solved'}>
              <label for="cw-{e.id}"><span class="num">{e.number}</span> {clue(e.id)} <span class="len">({ta('crossword.letters', { count: e.length })})</span></label>
              <div class="row">
                {#if revealed}
                  <output id="cw-{e.id}" class="answer">{answerOf(e)}</output>
                {:else}
                  <input id="cw-{e.id}" class="big-input" value={typed[e.id] ?? ''} autocomplete="off" autocapitalize="characters" spellcheck="false" maxlength="40"
                    readonly={st === 'solved'} disabled={disabled} aria-invalid={st === 'wrong'} aria-describedby="cw-st-{e.id}"
                    onfocus={() => (active = e.id)} onblur={() => send(e)} onkeydown={(ev) => key(ev, e)}
                    oninput={(ev) => (typed = { ...typed, [e.id]: (ev.currentTarget as HTMLInputElement).value })} />
                  {#if st !== 'solved'}
                    <button class="btn" type="button" disabled={disabled || busy || !(typed[e.id] ?? '').trim()} onclick={() => send(e)}>{ta('crossword.check')}</button>
                  {/if}
                {/if}
              </div>
              <small id="cw-st-{e.id}" class="st {st}">
                {#if st === 'solved'}<Icon name="check" size={16} />{ta('crossword.solved')}{:else if st === 'wrong'}{ta('crossword.wrong')}{:else if st === 'short'}{ta('crossword.letters', { count: e.length })}{/if}
              </small>
            </div>
          {/each}
        </fieldset>
      {/if}
    {/each}
    {#if total > 0 && solvedCount === total}<p class="done" role="status">{ta('crossword.allSolved')} 🎉</p>{/if}
  </div>
{/if}

<style>
  .cw { display: grid; gap: 0.7rem; }
  .progress { margin: 0; font-weight: 800; color: var(--primary); }
  .hint { color: var(--muted); margin: 0; }
  .board { max-width: min(100%, 26rem); }
  fieldset { border: 0; padding: 0; margin: 0; display: grid; gap: 0.6rem; }
  legend { font-weight: 800; font-size: 1.05rem; margin-bottom: 0.4rem; padding: 0; }
  .clue { display: grid; gap: 0.25rem; padding: 0.5rem 0.6rem; border: 2px solid var(--border); border-radius: var(--radius); background: var(--surface); }
  .clue.solved { border-color: var(--success, var(--primary)); }
  .clue label { font-weight: 650; overflow-wrap: anywhere; }
  .num { display: inline-grid; place-items: center; min-width: 1.6rem; height: 1.6rem; border-radius: 50%; background: var(--primary); color: var(--on-primary); font-weight: 800; font-size: 0.85rem; }
  .len { color: var(--muted); font-weight: 400; }
  .row { display: flex; gap: 0.4rem; align-items: stretch; flex-wrap: wrap; }
  .row input { flex: 1 1 10rem; min-width: 0; text-transform: uppercase; letter-spacing: 0.08em; font-weight: 700; }
  .big-input { font-size: 1.15rem; min-height: 52px; border-radius: var(--radius); border-width: 2px; }
  .answer { font-weight: 800; letter-spacing: 0.1em; font-size: 1.15rem; }
  .st { min-height: 1.1em; display: flex; gap: 0.3rem; align-items: center; color: var(--muted); }
  .st.solved { color: var(--success, var(--primary)); font-weight: 700; }
  .st.wrong { color: var(--danger); font-weight: 700; }
  .done { margin: 0; font-weight: 800; font-size: 1.2rem; text-align: center; }
</style>
