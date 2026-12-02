<script lang="ts">
  import qrcode from 'qrcode-generator';
  // Renders a QR code as inline SVG (crisp on projectors, no canvas, CSP-safe).
  let { text, size = 200, fg = '#111111', bg = '#ffffff', label = '' }: { text: string; size?: number; fg?: string; bg?: string; label?: string } = $props();

  const model = $derived.by(() => {
    const q = qrcode(0, 'M');
    q.addData(text, 'Byte');
    q.make();
    const n = q.getModuleCount();
    let d = '';
    for (let r = 0; r < n; r++) for (let c = 0; c < n; c++) if (q.isDark(r, c)) d += `M${c + 4} ${r + 4}h1v1h-1z`;
    return { n: n + 8, d };
  });
</script>

<svg width={size} height={size} viewBox="0 0 {model.n} {model.n}" role="img" aria-label={label || text} shape-rendering="crispEdges">
  <rect width={model.n} height={model.n} fill={bg} rx="2" />
  <path d={model.d} fill={fg} />
</svg>
