<script lang="ts">
  import type { Snippet } from 'svelte';
  import { provideAudience } from '../state/audience.svelte';

  // Renders its content in a presentation's audience language, for a
  // preview of audience views inside the presenter's own interface (the
  // editor's phone preview). Only audience components (those using ta())
  // follow it; presenter controls in the content keep the interface language.
  let { lang, children }: { lang: string | undefined; children: Snippet } = $props();
  provideAudience(() => lang);
</script>

{@render children()}
