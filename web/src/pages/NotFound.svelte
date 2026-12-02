<script lang="ts">
  import Logo from '../components/Logo.svelte';
  import { t } from '../lib/i18n.svelte';
</script>

<main id="main" class="nf">
  <Logo size={40} />
  <h1>404 · {t('notfound.title')}</h1>
  <a class="btn primary" href="/">{t('notfound.home')}</a>
</main>

<style>
  .nf {
    min-height: 100vh;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 18px;
  }
</style>
