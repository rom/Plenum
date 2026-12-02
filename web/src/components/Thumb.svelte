<script lang="ts">
  // Renders a slide at projector resolution and scales it down, so
  // thumbnails look exactly like the big screen.
  import SlideView from './SlideView.svelte';
  let props: any = $props();
  let w = $state(320);
</script>

<div class="thumb" bind:clientWidth={w} aria-hidden="true">
  <div class="inner" style="transform: scale({w / 1280})">
    <SlideView {...props} mode="thumb" />
  </div>
</div>

<style>
  .thumb {
    position: relative;
    width: 100%;
    aspect-ratio: 16 / 9;
    overflow: hidden;
    pointer-events: none;
  }
  .inner {
    position: absolute;
    top: 0;
    left: 0;
    width: 1280px;
    height: 720px;
    transform-origin: 0 0;
  }
  .inner :global(.stage) {
    aspect-ratio: auto;
    height: 720px;
  }
</style>
