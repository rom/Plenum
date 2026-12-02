<script lang="ts">
  import type { Snippet } from 'svelte';
  import Logo from './Logo.svelte';
  import Icon from './Icon.svelte';
  import LangPicker from './LangPicker.svelte';
  import { link, navigate, route } from '../lib/router.svelte';
  import { session, can, setMe } from '../lib/session.svelte';
  import { api } from '../lib/api';
  import { t } from '../lib/i18n.svelte';
  let { children }: { children: Snippet } = $props();
  let menu = $state(false);

  const items = $derived([
    { href: '/app', icon: 'grid', label: t('nav.presentations'), show: can('presentation:own') },
    { href: '/app/sessions', icon: 'poll', label: t('nav.sessions'), show: true },
    { href: '/app/themes', icon: 'palette', label: t('nav.themes'), show: can('theme:own') },
    { href: '/app/admin', icon: 'shield', label: t('nav.admin'), show: can('user:manage') || can('audit:read') },
  ].filter((i) => i.show));

  function active(href: string) {
    return href === '/app' ? route.path === '/app' || route.path.startsWith('/app/edit') : route.path.startsWith(href);
  }
  async function logout() {
    await api.post('/api/v1/auth/logout').catch(() => {});
    setMe(null);
    navigate('/login');
  }
</script>

<a class="skip-link" href="#main">{t('app.skip')}</a>
<header class="top">
  <a href="/app" use:link class="brand" aria-label="Plenum"><Logo size={30} /></a>
  <nav aria-label="Main" class:open={menu}>
    {#each items as it (it.href)}
      <a href={it.href} use:link class:active={active(it.href)} aria-current={active(it.href) ? 'page' : undefined} onclick={() => (menu = false)}>
        <Icon name={it.icon} size={18} /> {it.label}
      </a>
    {/each}
  </nav>
  <span class="spacer"></span>
  <LangPicker />
  <a href="/app/account" use:link class="btn ghost sm acct" title={session.me?.user.email}>
    <Icon name="user" size={18} /> <span class="hide-sm">{session.me?.user.name || session.me?.user.email}</span>
  </a>
  <button class="btn ghost icon sm" onclick={logout} aria-label={t('nav.logout')} title={t('nav.logout')}><Icon name="logout" size={18} /></button>
  <button class="btn ghost icon sm burger" onclick={() => (menu = !menu)} aria-label="Menu" aria-expanded={menu}><Icon name="menu" /></button>
</header>
<main id="main" tabindex="-1">
  {@render children()}
</main>

<style>
  .top {
    position: sticky;
    top: 0;
    z-index: 50;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px clamp(12px, 3vw, 28px);
    background: color-mix(in srgb, var(--surface) 88%, transparent);
    backdrop-filter: blur(12px);
    border-bottom: 1px solid var(--line);
  }
  .brand {
    color: var(--ink);
    text-decoration: none;
    margin-right: 14px;
  }
  nav {
    display: flex;
    gap: 4px;
  }
  nav a {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 9px 14px;
    border-radius: 999px;
    color: var(--ink-2);
    text-decoration: none;
    font-weight: 600;
    font-size: 15px;
  }
  nav a:hover {
    background: var(--surface-2);
  }
  nav a.active {
    background: var(--brand-50);
    color: var(--brand);
  }
  .acct {
    max-width: 220px;
    overflow: hidden;
  }
  .burger {
    display: none;
  }
  main {
    flex: 1;
    width: 100%;
    max-width: 1280px;
    margin: 0 auto;
    padding: clamp(16px, 3vw, 36px) clamp(12px, 3vw, 28px) 60px;
    outline: none;
  }
  @media (max-width: 820px) {
    .burger {
      display: inline-flex;
    }
    .hide-sm {
      display: none;
    }
    nav {
      display: none;
      position: absolute;
      top: 100%;
      left: 0;
      right: 0;
      flex-direction: column;
      background: var(--surface);
      border-bottom: 1px solid var(--line);
      padding: 8px;
      box-shadow: var(--shadow);
    }
    nav.open {
      display: flex;
    }
  }
</style>
