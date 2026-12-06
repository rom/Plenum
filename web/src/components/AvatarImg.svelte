<script lang="ts">
  // A participant's library avatar next to their name (decorative: the
  // name is the text).
  import { art } from '../lib/artimg';

  let { id, size = '1.6em' }: { id?: string; size?: string } = $props();
</script>

{#if id}<img class="av" use:art={'avatar:' + id} alt="" style:width={size} style:height={size} />{/if}

<style>
  .av { display: inline-block; vertical-align: middle; border-radius: 50%; background: var(--surface); flex: none; object-fit: contain; }
</style>
