<script lang="ts">
  // A picture drawn with its transform (lib/imagefx.ts): cropped, turned,
  // mirrored, zoomed, moved, with colour tools, blur and a tint. The layout
  // is computed for this place's own size, so the big screen, previews and
  // phones show the same picture. 'cover' fills the place (backgrounds),
  // 'contain' shows the whole picture and takes its shape (slide pictures).
  import { art } from '../lib/artimg';
  import { fxAspect, fxLayout, type ImageFx, type Size } from '../lib/imagefx';

  let {
    src,
    fx,
    mode = 'contain',
    alt = '',
    size,
    class: cls = '',
  }: {
    /** A picture reference (library, upload or URL). */
    src: string;
    fx?: ImageFx;
    mode?: 'cover' | 'contain';
    /** Empty: decorative. */
    alt?: string;
    /** The picture's size when known in advance (library backgrounds). */
    size?: Size;
    class?: string;
  } = $props();

  let bw = $state(0);
  let bh = $state(0);
  let natural = $state<Size | null>(null);
  const pic = $derived(natural ?? size ?? null);
  const lay = $derived(pic && bw > 0 && bh > 0 ? fxLayout(pic, { w: bw, h: bh }, fx, mode) : null);
  const shape = $derived(mode === 'contain' && pic ? fxAspect(pic, fx).toFixed(4) : undefined);

  function loaded(e: Event) {
    const img = e.currentTarget as HTMLImageElement;
    natural = { w: img.naturalWidth || 300, h: img.naturalHeight || 300 };
  }
</script>

<span
  class="fxpic {cls}"
  class:cover={mode === 'cover'}
  bind:clientWidth={bw}
  bind:clientHeight={bh}
  role={alt ? 'img' : undefined}
  aria-label={alt || undefined}
  aria-hidden={alt ? undefined : 'true'}
  style:aspect-ratio={shape}
  data-fx={mode}
>
  <span
    class="win"
    style:visibility={lay ? undefined : 'hidden'}
    style:left="{lay?.win.left ?? 0}px"
    style:top="{lay?.win.top ?? 0}px"
    style:width="{lay?.win.width ?? 0}px"
    style:height="{lay?.win.height ?? 0}px"
    style:transform={lay?.win.transform}
  >
    <img
      use:art={src}
      alt=""
      draggable="false"
      onload={loaded}
      style:left="{lay?.img.left ?? 0}px"
      style:top="{lay?.img.top ?? 0}px"
      style:width="{lay?.img.width ?? 0}px"
      style:height="{lay?.img.height ?? 0}px"
      style:filter={lay?.filter || undefined}
    />
    {#if fx?.tint && fx.tint_opacity}<span class="tint" style:background={fx.tint} style:opacity={fx.tint_opacity}></span>{/if}
  </span>
</span>

<style>
  .fxpic { display: block; position: relative; overflow: hidden; }
  .fxpic.cover { position: absolute; inset: 0; }
  .win { position: absolute; overflow: hidden; transform-origin: 50% 50%; }
  .win img { position: absolute; max-width: none; max-height: none; object-fit: fill !important; border-radius: 0; box-shadow: none; }
  .tint { position: absolute; inset: 0; }
</style>
