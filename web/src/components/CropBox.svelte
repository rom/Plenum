<script lang="ts">
  // The crop of a picture: the whole picture with the part that is shown
  // as a box. Drag the box to move it and its corners to resize it; with
  // the keyboard, the arrow keys move it and Shift with the arrow keys
  // changes its size (1 % of the picture per step, 10 % with Page keys).
  // The editor also has numeric fields for the same values.
  import { art } from '../lib/artimg';
  import { moveCrop, resizeCrop, type CropHandle, type CropRect, type Size } from '../lib/imagefx';
  import { t } from '../state/i18n.svelte';

  let { src, size, crop, onchange, disabled = false }: { src: string; size: Size; crop: CropRect; onchange: (c: CropRect) => void; disabled?: boolean } = $props();

  let frame: HTMLDivElement | undefined = $state();
  let drag: { handle: CropHandle | 'move'; x: number; y: number; start: CropRect } | null = null;
  const pct = (v: number) => Math.round(v * 1000) / 10;

  function down(e: PointerEvent, handle: CropHandle | 'move') {
    if (disabled || e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation();
    (e.currentTarget as HTMLElement).setPointerCapture?.(e.pointerId);
    drag = { handle, x: e.clientX, y: e.clientY, start: crop };
  }
  function move(e: PointerEvent) {
    if (!drag || !frame) return;
    const r = frame.getBoundingClientRect();
    const dx = (e.clientX - drag.x) / Math.max(1, r.width);
    const dy = (e.clientY - drag.y) / Math.max(1, r.height);
    onchange(drag.handle === 'move' ? moveCrop(drag.start, dx, dy) : resizeCrop(drag.start, drag.handle, dx, dy, size));
  }
  function up() {
    drag = null;
  }
  function key(e: KeyboardEvent) {
    if (disabled) return;
    const step = e.key === 'PageUp' || e.key === 'PageDown' ? 0.1 : 0.01;
    const d: Record<string, [number, number]> = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step], PageUp: [0, -step], PageDown: [0, step] };
    const v = d[e.key];
    if (!v) return;
    e.preventDefault();
    onchange(e.shiftKey ? resizeCrop(crop, 'se', v[0], v[1], size) : moveCrop(crop, v[0], v[1]));
  }
</script>

<div class="cropbox" bind:this={frame} style:aspect-ratio="{size.w} / {size.h}" style:width="min(100%, {Math.round((260 * size.w) / Math.max(1, size.h))}px)" onpointermove={move} onpointerup={up} onpointercancel={up} role="presentation">
  <img use:art={src} alt="" draggable="false" />
  <div class="shade" aria-hidden="true" style:clip-path="polygon(0 0, 100% 0, 100% 100%, 0 100%, 0 0, {pct(crop.x)}% {pct(crop.y)}%, {pct(crop.x)}% {pct(crop.y + crop.h)}%, {pct(crop.x + crop.w)}% {pct(crop.y + crop.h)}%, {pct(crop.x + crop.w)}% {pct(crop.y)}%, {pct(crop.x)}% {pct(crop.y)}%)"></div>
  <div
    class="box"
    role="slider"
    tabindex={disabled ? -1 : 0}
    aria-label={t('fx.cropArea')}
    aria-valuemin={0}
    aria-valuemax={100}
    aria-valuenow={pct(crop.x)}
    aria-valuetext={t('fx.cropBox', { x: pct(crop.x), y: pct(crop.y), w: pct(crop.w), h: pct(crop.h) })}
    aria-describedby="cropbox-keys"
    aria-disabled={disabled || undefined}
    style:left="{pct(crop.x)}%"
    style:top="{pct(crop.y)}%"
    style:width="{pct(crop.w)}%"
    style:height="{pct(crop.h)}%"
    onpointerdown={(e) => down(e, 'move')}
    onkeydown={key}
  >
    {#each ['nw', 'ne', 'sw', 'se'] as const as h (h)}
      <span class="handle {h}" aria-hidden="true" onpointerdown={(e) => down(e, h)}></span>
    {/each}
  </div>
</div>
<p class="hint" id="cropbox-keys">{t('fx.cropKeys')}</p>

<style>
  .cropbox { position: relative; margin-inline: auto; touch-action: none; user-select: none; background: var(--surface-2); border-radius: var(--radius-sm); overflow: hidden; }
  .cropbox img { position: absolute; inset: 0; width: 100%; height: 100%; max-width: none; object-fit: fill !important; }
  .shade { position: absolute; inset: 0; background: rgb(0 0 0 / 0.55); pointer-events: none; }
  .box { position: absolute; outline: 2px solid #fff; box-shadow: 0 0 0 1px #000, inset 0 0 0 1px #000; cursor: move; }
  .box:focus-visible { outline: 3px solid #fff; box-shadow: 0 0 0 3px #000, 0 0 0 6px var(--primary); }
  .handle { position: absolute; width: 18px; height: 18px; background: #fff; border: 2px solid #000; border-radius: 50%; }
  .nw { left: -9px; top: -9px; cursor: nwse-resize; }
  .ne { right: -9px; top: -9px; cursor: nesw-resize; }
  .sw { left: -9px; bottom: -9px; cursor: nesw-resize; }
  .se { right: -9px; bottom: -9px; cursor: nwse-resize; }
  .hint { margin: 0.3rem 0 0; font-size: 0.82rem; color: var(--muted); }
</style>
