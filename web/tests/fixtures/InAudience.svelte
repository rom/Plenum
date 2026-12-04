<script lang="ts">
  import type { Component } from 'svelte';
  import AudienceScope from '../../src/components/AudienceScope.svelte';

  // Test harness: renders one audience component inside a declared
  // audience language (as the phone, the big screen and embeds do).
  let { lang, component: C, props = {} }: { lang: string; component: Component<any>; props?: Record<string, unknown> } = $props();
</script>

<AudienceScope {lang}><C {...props} /></AudienceScope>
