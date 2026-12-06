<script lang="ts">
  // One of the two sections of the editor's Settings tab: settings for the
  // whole presentation or for the selected slide. A heading with an icon and
  // a text (not colour alone) says which, with a short explanation.
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';

  let { scope, id, title, intro, children }: { scope: 'deck' | 'slide'; id: string; title: string; intro: string; children: Snippet } = $props();
</script>

<section class="scope {scope}" {id} aria-labelledby="{id}-h" aria-describedby="{id}-i">
  <h2 id="{id}-h"><span class="sico" aria-hidden="true"><Icon name={scope === 'deck' ? 'globe' : 'file'} size={18} /></span><span class="stxt">{title}</span></h2>
  <p class="intro" id="{id}-i">{intro}</p>
  {@render children()}
</section>

<style>
  .scope { border: 1.5px solid var(--border); border-radius: var(--radius); padding: 0.8rem 0.9rem 0.4rem; margin: 0 0 1.2rem; min-width: 0; }
  .scope.slide { border-style: dashed; }
  h2 { display: flex; gap: 0.5rem; align-items: center; font-size: 1.02rem; margin: 0 0 0.3rem; overflow-wrap: anywhere; }
  .sico { display: inline-grid; place-items: center; width: 30px; height: 30px; border-radius: 8px; background: var(--primary-soft); color: var(--text); flex: none; }
  .stxt { min-width: 0; }
  .intro { font-size: 0.82rem; color: var(--muted); margin: 0 0 0.8rem; }
</style>
