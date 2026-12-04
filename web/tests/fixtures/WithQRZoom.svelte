<script lang="ts">
  import type { Component } from 'svelte';
  import { provideQRZoom } from '../../src/state/qrzoom';

  // Test harness: renders a component inside a presenter view, where join
  // QR codes can be enlarged.
  let { component: C, props = {} }: { component: Component<any>; props?: Record<string, unknown> } = $props();
  provideQRZoom();
</script>

<C {...props} />
