import { defineConfig } from 'vitest/config';
import { build, type Plugin } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { readdirSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { precacheList, versionOf } from './src/lib/swpolicy.js';

const root = fileURLToPath(new URL('.', import.meta.url));

// Builds the service worker (src/sw.ts) to dist/sw.js after the app, with
// the precache list and a cache version derived from this build's files.
function serviceWorker(): Plugin {
  let outDir = resolve(root, 'dist');
  return {
    name: 'plenum-sw',
    apply: 'build',
    configResolved(c) {
      outDir = resolve(c.root, c.build.outDir);
    },
    async closeBundle() {
      const index = readFileSync(resolve(outDir, 'index.html'), 'utf8');
      const precache = precacheList(index, readdirSync(resolve(outDir, 'assets')));
      await build({
        configFile: false,
        logLevel: 'warn',
        publicDir: false,
        define: { __PLENUM_SW_VERSION__: JSON.stringify(versionOf([index, ...precache])), __PLENUM_PRECACHE__: JSON.stringify(precache) },
        build: {
          outDir,
          emptyOutDir: false,
          target: 'es2020',
          minify: true,
          lib: { entry: resolve(root, 'src/sw.ts'), formats: ['iife'], name: 'plenumServiceWorker', fileName: () => 'sw.js' },
        },
      });
    },
  };
}

const backend = process.env.PLENUM_BACKEND ?? 'http://127.0.0.1:8080';
const proxy = Object.fromEntries(
  ['/api', '/media', '/theme.css', '/metrics', '/healthz', '/readyz'].map((p) => [p, { target: backend, changeOrigin: false }]),
);

export default defineConfig({
  plugins: [svelte(), serviceWorker()],
  // The picture library's data is shared with the server (internal/art);
  // the help shows the documentation in ../docs.
  server: { port: 5173, proxy, fs: { allow: [root, resolve(root, '../internal/art'), resolve(root, '../docs')] } },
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
