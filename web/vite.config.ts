import { defineConfig } from 'vitest/config';
import { svelte } from '@sveltejs/vite-plugin-svelte';

const backend = process.env.PLENUM_BACKEND ?? 'http://127.0.0.1:8080';
const proxy = Object.fromEntries(
  ['/api', '/media', '/theme.css', '/metrics', '/healthz', '/readyz'].map((p) => [p, { target: backend, changeOrigin: false }]),
);

export default defineConfig({
  plugins: [svelte()],
  server: { port: 5173, proxy },
  preview: { proxy },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    assetsDir: 'assets',
    sourcemap: false,
    target: 'es2020',
    chunkSizeWarningLimit: 600,
    // Never inline fonts as data: URIs: each file must stay separate so the
    // browser only downloads it when its unicode-range is actually used.
    assetsInlineLimit: (file: string) => (/\.(woff2?|ttf|otf)$/.test(file) ? false : undefined),
  },
  test: {
    include: ['tests/**/*.test.ts'],
    environment: 'node',
    coverage: {
      provider: 'v8',
      include: ['src/lib/**/*.ts'],
      reporter: ['text', 'text-summary', 'html'],
      reportsDirectory: 'coverage',
      thresholds: { lines: 90, functions: 90, branches: 90, statements: 90 },
    },
  },
});
