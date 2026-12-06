<script lang="ts">
  // Hand-drawn 24px stroke icon set (consistent 2px strokes, round joins).
  let { name, size = 20, label = '' }: { name: string; size?: number; label?: string } = $props();

  const paths: Record<string, string> = {
    bars: 'M4 20V10M10 20V4M16 20v-7M22 20H2',
    cloud: 'M7 18a4.5 4.5 0 1 1 .9-8.9A6 6 0 0 1 19.5 11 3.5 3.5 0 0 1 18 18Z',
    chat: 'M21 12a8 8 0 0 1-11.6 7.1L4 20l1-4.6A8 8 0 1 1 21 12Z',
    slider: 'M3 12h6M15 12h6M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z',
    video: 'M3 6h13v12H3ZM16 10l5-3v10l-5-3',
    volume: 'M11 5 6 9H3v6h3l5 4ZM16 9a4 4 0 0 1 0 6M19 6a8 8 0 0 1 0 12',
    'volume-off': 'M11 5 6 9H3v6h3l5 4ZM22 9l-6 6M16 9l6 6',
    music: 'M9 18V5l12-2v13M9 18a3 3 0 1 1-6 0 3 3 0 0 1 6 0ZM21 16a3 3 0 1 1-6 0 3 3 0 0 1 6 0Z',
    sliders: 'M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0M14 4v4M8 10v4M16 16v4',
    list: 'M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01',
    trophy: 'M8 21h8M12 17v4M7 4h10v5a5 5 0 0 1-10 0ZM17 5h3v2a3 3 0 0 1-3 3M7 5H4v2a3 3 0 0 0 3 3',
    podium: 'M9 21V9h6v12M3 21v-7h6M15 21v-9h6v9M2 21h20',
    question: 'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20ZM9.1 9a3 3 0 0 1 5.8 1c0 2-3 2.5-3 4.5M12 17.5h.01',
    text: 'M4 6V4h16v2M12 4v16M9 20h6',
    plus: 'M12 5v14M5 12h14',
    qr: 'M3 3h7v7H3ZM14 3h7v7h-7ZM3 14h7v7H3ZM14 14h3v3h-3ZM20 14h1M14 20h1M18 18h3v3h-3M6 6h1M17 6h1M6 17h1',
    minus: 'M5 12h14',
    x: 'M18 6 6 18M6 6l12 12',
    check: 'M20 6 9 17l-5-5',
    'chevron-left': 'm15 18-6-6 6-6',
    'chevron-right': 'm9 18 6-6-6-6',
    'chevron-up': 'm18 15-6-6-6 6',
    'chevron-down': 'm6 9 6 6 6-6',
    play: 'M6 4l14 8-14 8Z',
    stop: 'M6 6h12v12H6Z',
    eye: 'M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12ZM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z',
    'eye-off': 'M3 3l18 18M10.6 10.6a3 3 0 0 0 4.2 4.2M9.9 5.2A10.4 10.4 0 0 1 12 5c6.4 0 10 7 10 7a17.6 17.6 0 0 1-3.2 4.1M6.6 6.6C3.8 8.4 2 12 2 12s3.6 7 10 7a9.7 9.7 0 0 0 5.4-1.6',
    lock: 'M5 11h14v10H5ZM8 11V7a4 4 0 0 1 8 0v4',
    unlock: 'M5 11h14v10H5ZM8 11V7a4 4 0 0 1 7.8-1.2',
    reset: 'M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5',
    screen: 'M3 4h18v12H3ZM8 20h8M12 16v4',
    edit: 'M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z',
    trash: 'M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6M10 11v6M14 11v6',
    copy: 'M9 9h12v12H9ZM5 15H3V3h12v2',
    download: 'M12 3v12M7 10l5 5 5-5M5 21h14',
    upload: 'M12 21V9M7 14l5-5 5 5M5 3h14',
    image: 'M3 3h18v18H3ZM8.5 10a1.5 1.5 0 1 0 0-3 1.5 1.5 0 0 0 0 3ZM21 15l-5-5L5 21',
    users: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM22 21v-2a4 4 0 0 0-3-3.9M16 3.1a4 4 0 0 1 0 7.8',
    user: 'M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2M12 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8Z',
    share: 'M18 8a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM6 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM18 22a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM8.6 13.5l6.8 4M15.4 6.5l-6.8 4',
    mail: 'M3 5h18v14H3ZM3 6l9 7 9-7',
    settings: 'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1Z',
    shield: 'M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10Z',
    log: 'M14 2H6v20h12V6ZM14 2v4h4M9 13h6M9 17h6M9 9h1',
    activity: 'M22 12h-4l-3 9L9 3l-3 9H2',
    globe: 'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20ZM2 12h20M12 2a15 15 0 0 1 0 20M12 2a15 15 0 0 0 0 20',
    sun: 'M12 17a5 5 0 1 0 0-10 5 5 0 0 0 0 10ZM12 1v2M12 21v2M4.2 4.2l1.4 1.4M18.4 18.4l1.4 1.4M1 12h2M21 12h2M4.2 19.8l1.4-1.4M18.4 5.6l1.4-1.4',
    moon: 'M21 12.8A9 9 0 1 1 11.2 3 7 7 0 0 0 21 12.8Z',
    monitor: 'M2 4h20v13H2ZM8 21h8M12 17v4',
    logout: 'M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9',
    'thumbs-up': 'M7 10v12M15 5.9 14 10h5.8a2 2 0 0 1 2 2.3l-1.4 8A2 2 0 0 1 18.4 22H7V10l4-8a3 3 0 0 1 4 3.9Z',
    arrow: 'M5 12h14M12 5l7 7-7 7',
    grip: 'M9 5h.01M9 12h.01M9 19h.01M15 5h.01M15 12h.01M15 19h.01',
    fullscreen: 'M8 3H3v5M21 8V3h-5M16 21h5v-5M3 16v5h5',
    keyboard: 'M2 6h20v12H2ZM6 10h.01M10 10h.01M14 10h.01M18 10h.01M7 14h10',
    timer: 'M12 22a8 8 0 1 0 0-16 8 8 0 0 0 0 16ZM12 10v4l2 2M9 2h6',
    history: 'M3.5 12a8.5 8.5 0 1 0 2.5-6L3.5 8.5M3.5 3.5v5h5M12 7.5V12l3 2',
    wand: 'M15 4V2M15 16v-2M8 9h2M20 9h2M17.8 11.8 19 13M17.8 6.2 19 5M3 21l9-9M12.2 6.2 11 5',
    file: 'M14 2H6v20h12V6ZM14 2v4h4',
    link: 'M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7',
    unlink: 'M13.5 7.5l2-2a4 4 0 0 1 5.6 5.6l-2 2M10.5 16.5l-2 2a4 4 0 0 1-5.6-5.6l2-2M8 2v3M2 8h3M16 22v-3M22 16h-3',
    send: 'M22 2 11 13M22 2l-7 20-4-9-9-4Z',
    wifi: 'M5 12.6a10 10 0 0 1 14 0M1.4 9a15 15 0 0 1 21.2 0M8.5 16.1a5 5 0 0 1 7 0M12 20h.01',
    'wifi-off': 'M2 2l20 20M8.5 16.1a5 5 0 0 1 7 0M5 12.6a10 10 0 0 1 5.2-2.7M19 12.6a10 10 0 0 0-2.3-1.6M1.4 9a15 15 0 0 1 4.4-2.8M22.6 9A15 15 0 0 0 10.7 5M12 20h.01',
    sparkles: 'M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9ZM19 16l.8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8Z',
    palette: 'M12 22a10 10 0 1 1 10-10c0 2.8-2.2 4-4 4h-2a2 2 0 0 0-1.5 3.3c.4.5.5 1.1.5 1.7 0 .6-.4 1-3 1ZM7.5 11a1 1 0 1 0 0-2 1 1 0 0 0 0 2ZM12 7.5a1 1 0 1 0 0-2 1 1 0 0 0 0 2ZM16.5 11a1 1 0 1 0 0-2 1 1 0 0 0 0 2Z',
    menu: 'M3 6h18M3 12h18M3 18h18',
    more: 'M12 6h.01M12 12h.01M12 18h.01',
    search: 'M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16ZM21 21l-4.3-4.3',
    heart: 'M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.7l-1-1.1a5.5 5.5 0 0 0-7.8 7.8L12 21.2l8.8-8.8a5.5 5.5 0 0 0 0-7.8Z',
    coins: 'M9 10a6 3 0 1 0 0-6 6 3 0 0 0 0 6ZM3 7v4c0 1.7 2.7 3 6 3s6-1.3 6-3V7M3 11v4c0 1.7 2.7 3 6 3 1.2 0 2.3-.2 3.2-.5M15 14a6 3 0 1 0 6 3M21 17v-3',
    hash: 'M4 9h16M4 15h16M10 3 8 21M16 3l-2 18',
    grid: 'M3 3h18v18H3ZM12 3v18M3 12h18',
    quadrants: 'M3 3h8v8H3ZM13 3h8v8h-8ZM3 13h8v8H3ZM13 13h8v8h-8Z',
    forecast: 'M12 3a7 7 0 1 0 0 14 7 7 0 0 0 0-14ZM9 9a3 3 0 0 1 3-2M7 21h10M9 17l-1 4M15 17l1 4',
    shift: 'M4 8h14l-3-3M20 16H6l3 3',
    updown: 'M7 20V4M3 8l4-4 4 4M17 4v16M13 16l4 4 4-4',
    versus: 'M3 5h7v14H3ZM14 5h7v14h-7Z',
    crossword: 'M3 9h18v6H3ZM9 3h6v18H9Z',
    bingo: 'M4 4h16v16H4ZM4 9.3h16M4 14.7h16M9.3 4v16M14.7 4v16M12 13.4a1.4 1.4 0 1 0 0-2.8 1.4 1.4 0 0 0 0 2.8Z',
    wordsearch: 'M4 4h16v16H4ZM7.5 16.5l9-9M6.8 15.8l1.4 1.4M15.8 6.8l1.4 1.4',
    jigsaw: 'M4 6h4a2 2 0 1 1 4 0h4v5a2 2 0 1 1 0 4v5h-4a2 2 0 1 0-4 0H4v-5a2 2 0 1 0 0-4Z',
    sudoku: 'M4 4h16v16H4ZM9.3 4v16M14.7 4v16M4 9.3h16M4 14.7h16M6.2 6.4l.8-.7v2.4M16.2 16l1.4 1.4M17.6 16l-1.4 1.4',
    nonogram: 'M9 9h12v12H9ZM9 13h12M9 17h12M13 9v12M17 9v12M3 11h3M3 15h1.5M3 19h3M11 3v3M15 3v1.5M19 3v3M13 9h4v4h-4ZM17 13h4v4h-4ZM9 17h4v4H9Z',
    move: 'M12 3v18M3 12h18M12 3 9.5 5.5M12 3l2.5 2.5M12 21l-2.5-2.5M12 21l2.5-2.5M3 12l2.5-2.5M3 12l2.5 2.5M21 12l-2.5-2.5M21 12l-2.5 2.5',
    pin: 'M12 22s7-6.2 7-12a7 7 0 1 0-14 0c0 5.8 7 12 7 12ZM12 12.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5Z',
    phone: 'M7 2h10a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H7a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1ZM11 18h2',
    clipboard: 'M9 4h6v3H9ZM9 5H6a1 1 0 0 0-1 1v14a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V6a1 1 0 0 0-1-1h-3M8.5 12h7M8.5 16h5',
    undo: 'M9 14 4 9l5-5M4 9h10.5a5.5 5.5 0 0 1 0 11H11',
    rotate: 'M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5',
    dice: 'M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2ZM8.5 8.5h.01M15.5 15.5h.01M12 12h.01M15.5 8.5h.01M8.5 15.5h.01',
    redo: 'm15 14 5-5-5-5M20 9H9.5a5.5 5.5 0 0 0 0 11H13',
    folder: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z',
    tag: 'M20.6 13.4 13.4 20.6a2 2 0 0 1-2.8 0L3 13V3h10l7.6 7.6a2 2 0 0 1 0 2.8ZM7.5 7.5h.01',
    pause: 'M8 5v14M16 5v14',
    flag: 'M5 21V4M5 4h12l-2.5 4L17 12H5',
    coffee: 'M4 10h12v4a5 5 0 0 1-5 5H9a5 5 0 0 1-5-5ZM16 11h1.5a2.5 2.5 0 0 1 0 5H16M8 3c-.8 1 .8 2 0 3M12 3c-.8 1 .8 2 0 3M3 21h14',
    finish: 'M5 21V4M5 4h14v9H5M9 4v9M13 4v9M17 4v9M5 8.5h14',
  };
  const d = $derived(paths[name] ?? paths.question);
</script>

<svg
  class="icon"
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"
  role={label ? 'img' : undefined}
  aria-label={label || undefined}
  aria-hidden={label ? undefined : 'true'}
  focusable="false"><path {d} /></svg>

<style>
  .icon { flex: none; display: inline-block; vertical-align: middle; }
</style>
