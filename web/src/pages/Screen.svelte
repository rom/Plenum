<script lang="ts">
  // The audience-facing big screen (projector / shared Teams window).
  import { onMount, onDestroy } from 'svelte';
  import SlideView from '../components/SlideView.svelte';
  import Icon from '../components/Icon.svelte';
  import { openStream, type ConnState } from '../lib/stream';
  import { controlForKey, sendControl } from '../lib/presenter';
  import { session, joinURL } from '../lib/session.svelte';
  import { t } from '../lib/i18n.svelte';

  let { id }: { id: string } = $props();
  let snap: any = $state(null);
  let conn: ConnState = $state('connecting');
  let offset = $state(0);
  let close: () => void;
  let cursorHidden = $state(false);
  let idle: number | undefined;

  onMount(() => {
    close = openStream({
      url: `/api/v1/sessions/${id}/stream`,
      onSnapshot: (s: any) => {
        snap = s;
        if (s.server_time) offset = s.server_time - Date.now();
      },
      onState: (s) => (conn = s),
    });
    wake();
  });
  onDestroy(() => close?.());

  function wake() {
    cursorHidden = false;
    clearTimeout(idle);
    idle = window.setTimeout(() => (cursorHidden = true), 2500);
  }
  function key(e: KeyboardEvent) {
    if (e.key === 'f' || e.key === 'F') {
      document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen().catch(() => {});
      return;
    }
    const c = controlForKey(e, snap);
    if (c) {
      e.preventDefault();
      sendControl(id, c).catch(() => {});
    }
  }
</script>

<svelte:window onkeydown={key} onmousemove={wake} />
<svelte:head><title>{snap?.title || 'Plenum'} · {snap?.code || ''}</title></svelte:head>

<div class="screen" class:nocursor={cursorHidden}>
  {#if snap?.status === 'ended'}
    <div class="ended"><h1>{t('present.ended')}</h1></div>
  {:else if snap}
    <SlideView
      slide={snap.slide}
      results={snap.results_all}
      theme={snap.theme}
      revealed={snap.revealed}
      showCorrect={snap.state?.show_correct?.[snap.slide?.id]}
      locked={snap.locked}
      questions={snap.questions || []}
      leaderboard={snap.leaderboard || []}
      deadline={snap.deadline}
      {offset}
      code={snap.code}
      host={session.info?.join_host || location.host}
      joinURL={joinURL(snap.code)}
      showJoin={snap.state?.show_join}
      blank={snap.state?.blank}
      participants={snap.participants}
      reactions={snap.reactions}
      mode="screen"
    />
  {/if}
  {#if conn === 'reconnecting' || conn === 'offline'}
    <div class="conn" role="status"><Icon name="wifi-off" size={18} /> {t('present.connection_lost')}</div>
  {/if}
  {#if !cursorHidden}
    <button class="fs btn sm" onclick={() => document.documentElement.requestFullscreen().catch(() => {})}><Icon name="maximize" size={16} /> {t('present.fullscreen')}</button>
  {/if}
</div>

<style>
  .screen {
    position: fixed;
    inset: 0;
    background: #000;
  }
  .nocursor {
    cursor: none;
  }
  .ended {
    height: 100%;
    display: grid;
    place-items: center;
    color: #fff;
    background: #1b1446;
  }
  .conn {
    position: absolute;
    top: 12px;
    left: 50%;
    transform: translateX(-50%);
    display: flex;
    gap: 8px;
    align-items: center;
    background: #fff1d6;
    color: #7a4700;
    padding: 8px 14px;
    border-radius: 999px;
    font-weight: 700;
    z-index: 20;
  }
  .fs {
    position: absolute;
    right: 14px;
    bottom: 14px;
    z-index: 20;
    opacity: 0.8;
  }
</style>
