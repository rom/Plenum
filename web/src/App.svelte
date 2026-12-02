<script lang="ts">
  import { route, match, navigate } from './lib/router.svelte';
  import { session, loadSession, fullyAuthed } from './lib/session.svelte';
  import Toasts from './components/Toasts.svelte';
  import AppShell from './components/AppShell.svelte';
  import Home from './pages/Home.svelte';
  import Participant from './pages/Participant.svelte';
  import NotFound from './pages/NotFound.svelte';

  loadSession();

  type R = { pattern: string; component: any; auth?: boolean; shell?: boolean; eager?: boolean };
  const routes: R[] = [
    { pattern: '/', component: Home, eager: true },
    { pattern: '/j/:code', component: Participant, eager: true },
    { pattern: '/login', component: () => import('./pages/Login.svelte') },
    { pattern: '/app', component: () => import('./pages/Dashboard.svelte'), auth: true, shell: true },
    { pattern: '/app/edit/:id', component: () => import('./pages/Editor.svelte'), auth: true },
    { pattern: '/app/present/:id', component: () => import('./pages/Presenter.svelte'), auth: true },
    { pattern: '/app/screen/:id', component: () => import('./pages/Screen.svelte'), auth: true },
    { pattern: '/app/results/:id', component: () => import('./pages/Results.svelte'), auth: true, shell: true },
    { pattern: '/app/sessions', component: () => import('./pages/Sessions.svelte'), auth: true, shell: true },
    { pattern: '/app/themes', component: () => import('./pages/Themes.svelte'), auth: true, shell: true },
    { pattern: '/app/admin', component: () => import('./pages/Admin.svelte'), auth: true, shell: true },
    { pattern: '/app/account', component: () => import('./pages/Account.svelte'), auth: true, shell: true },
  ];

  const current = $derived.by(() => {
    // Short join links: plenum.example.org/123456
    const digits = route.path.replace(/\//g, '');
    if (/^\d{6,10}$/.test(digits) && route.path.split('/').filter(Boolean).length === 1) {
      return { r: routes[1], params: { code: digits } };
    }
    for (const r of routes) {
      const p = match(r.pattern, route.path);
      if (p) return { r, params: p };
    }
    return null;
  });

  $effect(() => {
    if (!session.loaded || !current?.r.auth) return;
    if (!fullyAuthed()) navigate('/login?next=' + encodeURIComponent(route.path + location.search), true);
  });
</script>

{#if !current}
  <NotFound />
{:else if current.r.auth && (!session.loaded || !fullyAuthed())}
  <div class="boot" aria-busy="true"><span class="spinner"></span></div>
{:else if current.r.eager}
  {@const C = current.r.component}
  <C {...current.params} />
{:else}
  <!-- Presenter/admin pages are code-split so phones only download the participant bundle. -->
  {#await current.r.component() then mod}
    {@const C = mod.default}
    {#if current.r.shell}<AppShell><C {...current.params} /></AppShell>{:else}<C {...current.params} />{/if}
  {/await}
{/if}
<Toasts />

<style>
  .boot {
    flex: 1;
    display: grid;
    place-items: center;
    min-height: 60vh;
  }
  .spinner {
    width: 36px;
    height: 36px;
    border-radius: 50%;
    border: 4px solid var(--line);
    border-top-color: var(--brand);
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
