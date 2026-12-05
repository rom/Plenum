// Animations of the picture library: a fixed set of motions (the names of
// internal/art Motions) that turn a still library picture into an animated
// SVG. The motion CSS is generated here from this table only; library
// files stay plain still SVG. Every animation plays for at most five
// seconds and then rests on its still picture (WCAG 2.2.2), opacity
// changes at most once a second (far below the three flashes of WCAG
// 2.3.1), and with reduced motion the still picture is shown instead
// (the caller asks for it, and the SVG's own media query stops it too).

export interface Motion {
  /** Keyframes; "U" is one hundredth of the picture's edge. */
  frames: string;
  /** Seconds per cycle and number of cycles. */
  dur: number;
  iter: number;
  ease: string;
  /** Each top-level group of the picture moves, one after the other. */
  parts?: boolean;
  /** Seconds between parts. */
  stagger?: number;
  /** Turning point: the centre (default), the top or the bottom. */
  origin?: 'top' | 'bottom';
  /** Traces strokes (stroke-dashoffset) instead of moving shapes. */
  dash?: boolean;
  /** Changes opacity (checked against the flash limit). */
  opacity?: boolean;
}

/** The motions; keys match internal/art Motions. */
export const MOTIONS: Record<string, Motion> = {
  spin: { frames: 'to{transform:rotate(360deg)}', dur: 2.4, iter: 2, ease: 'linear' },
  'spin-slow': { frames: 'to{transform:rotate(360deg)}', dur: 5, iter: 1, ease: 'linear' },
  flip: { frames: '0%{transform:rotate(0)}25%,50%{transform:rotate(180deg)}75%,100%{transform:rotate(360deg)}', dur: 4, iter: 1, ease: 'ease-in-out' },
  pulse: { frames: '0%,100%{transform:scale(1)}50%{transform:scale(1.1)}', dur: 1.2, iter: 4, ease: 'ease-in-out' },
  heartbeat: { frames: '0%,40%,100%{transform:scale(1)}10%{transform:scale(1.15)}25%{transform:scale(1.08)}', dur: 1.2, iter: 4, ease: 'ease-in-out' },
  bounce: { frames: '0%,100%{transform:translateY(0)}50%{transform:translateY(-8U)}', dur: 1, iter: 4, ease: 'ease-in-out' },
  drop: { frames: '0%,100%{transform:translateY(0)}50%{transform:translateY(8U)}', dur: 1, iter: 4, ease: 'ease-in-out' },
  float: { frames: '0%,100%{transform:translateY(0)}50%{transform:translateY(-4U)}', dur: 2.4, iter: 2, ease: 'ease-in-out' },
  drift: { frames: '0%,100%{transform:translateX(0)}25%{transform:translateX(5U)}75%{transform:translateX(-5U)}', dur: 4.8, iter: 1, ease: 'ease-in-out' },
  nudge: { frames: '0%,100%{transform:translateX(0)}50%{transform:translateX(8U)}', dur: 1, iter: 4, ease: 'ease-in-out' },
  wiggle: { frames: '0%,100%{transform:rotate(0)}25%{transform:rotate(-7deg)}75%{transform:rotate(7deg)}', dur: 0.8, iter: 5, ease: 'ease-in-out' },
  swing: { frames: '0%,100%{transform:rotate(0)}25%{transform:rotate(12deg)}75%{transform:rotate(-12deg)}', dur: 1.6, iter: 3, ease: 'ease-in-out', origin: 'top' },
  shake: { frames: '0%,100%{transform:translateX(0)}20%,60%{transform:translateX(-2U)}40%,80%{transform:translateX(2U)}', dur: 0.8, iter: 4, ease: 'linear' },
  pop: { frames: '0%{transform:scale(.3);opacity:0}60%{transform:scale(1.1);opacity:1}100%{transform:scale(1)}', dur: 0.8, iter: 1, ease: 'ease-out', opacity: true },
  fade: { frames: 'from{opacity:0}to{opacity:1}', dur: 1.6, iter: 1, ease: 'ease-in', opacity: true },
  rise: { frames: 'from{transform:translateY(20U);opacity:0}to{transform:translateY(0);opacity:1}', dur: 1.6, iter: 1, ease: 'ease-out', opacity: true },
  draw: { frames: 'from{stroke-dashoffset:1}to{stroke-dashoffset:0}', dur: 2.4, iter: 1, ease: 'ease-in-out', dash: true },
  ring: { frames: 'from{stroke-dashoffset:1}to{stroke-dashoffset:0}', dur: 4.8, iter: 1, ease: 'linear', dash: true, parts: true },
  'stagger-bounce': { frames: '0%,100%{transform:translateY(0)}50%{transform:translateY(-10U)}', dur: 1, iter: 4, ease: 'ease-in-out', parts: true, stagger: 0.15 },
  'stagger-fade': { frames: '0%,100%{opacity:.3}50%{opacity:1}', dur: 1.5, iter: 3, ease: 'ease-in-out', parts: true, stagger: 0.25, opacity: true },
  'stagger-fall': { frames: 'from{transform:translateY(-30U) rotate(-40deg);opacity:0}to{transform:translateY(0) rotate(0);opacity:1}', dur: 1.2, iter: 1, ease: 'ease-out', parts: true, stagger: 0.12, opacity: true },
  'stagger-grow': { frames: '0%,100%{transform:scaleY(1)}50%{transform:scaleY(.45)}', dur: 1, iter: 4, ease: 'ease-in-out', parts: true, stagger: 0.12, origin: 'bottom' },
  'stagger-pulse': { frames: '0%,100%{transform:scale(1)}50%{transform:scale(.6)}', dur: 1.5, iter: 3, ease: 'ease-in-out', parts: true, stagger: 0.25 },
};

/** Seconds an animation with n parts plays. */
export function playTime(m: Motion, parts = 1): number {
  return m.dur * m.iter + (m.parts ? (m.stagger ?? 0) * Math.max(0, parts - 1) : 0);
}

const num = (x: number) => String(Math.round(x * 1000) / 1000);

/**
 * Animates a still SVG document whose content is drawn in a square of
 * edge user units. Unknown motions return the still picture.
 */
export function animateSVG(svg: string, edge: number, motion: string): string {
  const m = MOTIONS[motion];
  const open = svg.indexOf('>', svg.indexOf('<svg'));
  const close = svg.lastIndexOf('</svg>');
  if (!m || open < 0 || close < open) return svg;
  const u = edge / 100;
  const frames = m.frames.replace(/(-?\d*\.?\d+)U/g, (_, n: string) => num(Number(n) * u) + 'px');
  let head = svg.slice(0, open + 1);
  let body = svg.slice(open + 1, close);
  let parts = 0;
  if (m.parts) body = body.replace(/<g>/g, () => `<g class="pp p${parts++}">`);
  if (m.dash) body = body.replace(/<(path|circle|ellipse|line|polyline|polygon|rect) /g, '<$1 pathLength="1" ');
  const anim = `animation:m ${num(m.dur)}s ${m.ease} ${m.iter} both`;
  const origin = m.parts
    ? `transform-box:fill-box;transform-origin:${m.origin === 'bottom' ? '50% 100%' : m.origin === 'top' ? '50% 0' : '50% 50%'}`
    : `transform-box:view-box;transform-origin:${num(edge / 2)}px ${num(m.origin === 'top' ? edge * 0.08 : m.origin === 'bottom' ? edge : edge / 2)}px`;
  const target = m.parts ? '.pp' : '.pa';
  let css = `@keyframes m{${frames}}`;
  if (m.dash) {
    const shapes = ['path', 'circle', 'ellipse', 'line', 'polyline', 'polygon', 'rect'].map((s) => `${target} ${s}`).join(',');
    css += `${shapes}{stroke-dasharray:1 1;${anim}}`;
    if (m.parts) css += `${target}{transform:rotate(-90deg);${origin}}`;
  } else {
    css += `${target}{${anim};${origin}}`;
  }
  for (let i = 1; i < parts; i++) {
    const d = num((m.stagger ?? 0) * i) + 's';
    css += m.dash ? `.p${i} *{animation-delay:${d}}` : `.p${i}{animation-delay:${d}}`;
  }
  css += '@media (prefers-reduced-motion:reduce){*{animation:none!important}}';
  head += `<style>${css}</style>`;
  if (!m.parts) body = `<g class="pa">${body}</g>`;
  return head + body + svg.slice(close);
}
