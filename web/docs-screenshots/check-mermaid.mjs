#!/usr/bin/env node
// Checks that every ```mermaid block in the given Markdown files parses and
// renders, using the mermaid library in headless Chromium (Playwright).
// GitHub renders these blocks on the fly, so a syntax error would otherwise
// only show up as a red error box on github.com.
//
//   npm i --no-save mermaid@11        (once; it is not a dependency)
//   node docs-screenshots/check-mermaid.mjs ../docs/USAGE.md [more.md …]
//
// MERMAID_JS=/path/to/mermaid.min.js uses that bundle instead.
// MERMAID_SVG_DIR=dir also writes each rendered diagram as SVG for review.

import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { basename, join } from 'node:path';
import { chromium } from 'playwright';

const files = process.argv.slice(2);
if (!files.length) {
  console.error('usage: check-mermaid.mjs FILE.md [FILE.md …]');
  process.exit(2);
}

let bundle = process.env.MERMAID_JS;
if (!bundle) {
  try {
    bundle = createRequire(import.meta.url).resolve('mermaid/dist/mermaid.min.js');
  } catch {
    console.error('mermaid is not installed: run `npm i --no-save mermaid@11` in web/, or set MERMAID_JS');
    process.exit(2);
  }
}

const blocks = [];
for (const f of files) {
  const lines = readFileSync(f, 'utf8').split('\n');
  for (let i = 0; i < lines.length; i++) {
    if (lines[i].trim() !== '```mermaid') continue;
    const start = i + 1;
    const body = [];
    for (i++; i < lines.length && lines[i].trim() !== '```'; i++) body.push(lines[i]);
    blocks.push({ file: f, line: start, code: body.join('\n') });
  }
}

const browser = await chromium.launch();
let failed = 0;
try {
  const page = await browser.newPage();
  await page.setContent('<!doctype html><html><body></body></html>');
  await page.addScriptTag({ content: readFileSync(bundle, 'utf8') });
  await page.evaluate(() => window.mermaid.initialize({ startOnLoad: false, securityLevel: 'strict' }));
  const svgDir = process.env.MERMAID_SVG_DIR;
  if (svgDir) mkdirSync(svgDir, { recursive: true });
  for (const [n, b] of blocks.entries()) {
    const r = await page.evaluate(
      async ([id, code]) => {
        try {
          await window.mermaid.parse(code);
          const { svg } = await window.mermaid.render(id, code);
          return { ok: true, svg };
        } catch (e) {
          return { ok: false, error: String(e?.message ?? e) };
        }
      },
      ['m' + n, b.code],
    );
    const where = `${b.file}:${b.line}`;
    if (r.ok) {
      console.log(`ok   ${where} (${b.code.split('\n')[0].trim()})`);
      if (svgDir) writeFileSync(join(svgDir, `${basename(b.file, '.md')}-${b.line}.svg`), r.svg);
    } else {
      failed++;
      console.log(`FAIL ${where}\n     ${r.error.split('\n').join('\n     ')}`);
    }
  }
} finally {
  await browser.close();
}
console.log(`\n${blocks.length} diagram(s), ${failed} failed.`);
process.exit(failed ? 1 : 0);
