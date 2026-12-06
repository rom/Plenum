#!/usr/bin/env node
// Automated accessibility check: starts a real Plenum server with the built
// web app, drives it with Playwright (Chromium) and runs axe-core against
// every main view — join, login, dashboard (with its dialogs), editor,
// content catalogue, presenter, big screen, results, account, admin, and the participant view
// for every answer type. Violations of WCAG 2.0/2.1 A and AA rules with
// impact "serious" or "critical" fail the run; "moderate" and "minor" ones
// are reported as warnings.
//
//   npm run a11y                     build the app and the server, then check
//   PLENUM_URL=http://host:port \
//   PLENUM_EMAIL=… PLENUM_PASSWORD=… node a11y/run.mjs   check a running server
//
// Options (environment): PLENUM_BIN (use this server binary instead of
// building one), A11Y_THEME=dark (also check the dark UI theme),
// A11Y_FAIL_ON=moderate (stricter threshold), A11Y_REPORT=file.json.

import { spawn, spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';

const require = createRequire(import.meta.url);
const axeSource = readFileSync(require.resolve('axe-core/axe.min.js'), 'utf8');
const here = dirname(fileURLToPath(import.meta.url));
const repo = resolve(here, '..', '..');
const impacts = ['minor', 'moderate', 'serious', 'critical'];
const failFrom = impacts.indexOf(process.env.A11Y_FAIL_ON || 'serious');
const tags = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'];

function freePort() {
  return new Promise((ok, fail) => {
    const s = createServer();
    s.listen(0, '127.0.0.1', () => {
      const { port } = s.address();
      s.close(() => ok(port));
    });
    s.on('error', fail);
  });
}

async function startServer() {
  if (process.env.PLENUM_URL) {
    return { url: process.env.PLENUM_URL.replace(/\/$/, ''), email: process.env.PLENUM_EMAIL, password: process.env.PLENUM_PASSWORD, stop: () => {} };
  }
  const dir = mkdtempSync(join(tmpdir(), 'plenum-a11y-'));
  let bin = process.env.PLENUM_BIN;
  if (!bin) {
    bin = join(dir, 'plenum');
    const b = spawnSync('go', ['build', '-o', bin, './cmd/plenum'], { cwd: repo, stdio: 'inherit', env: { ...process.env, CGO_ENABLED: '0' } });
    if (b.status !== 0) throw new Error('go build failed');
  }
  const port = await freePort();
  const url = `http://127.0.0.1:${port}`;
  const email = 'a11y@example.org';
  const password = 'an accessible passphrase';
  const cfg = join(dir, 'a11y.yaml');
  writeFileSync(
    cfg,
    [
      'server:',
      `  listen: 127.0.0.1:${port}`,
      `  public_url: ${url}`,
      'database:',
      '  driver: sqlite',
      `  dsn: file:${join(dir, 'a11y.db')}`,
      'auth:',
      '  cookie_secure: false',
      '  require_mfa_roles: []',
      '  bootstrap_admin:',
      `    email: ${email}`,
      `    password: ${password}`,
      'rate_limit:',
      '  enabled: false',
      'hardening:',
      `  data_dir: ${dir}`,
      '  landlock: "off"',
      '  seccomp: "off"',
      'logging:',
      '  level: warn',
      // One key locked to the file: the settings editor shows it read-only.
      'admin_settings:',
      '  locked: [branding.support_url]',
      // AI on, with a local provider that is never reachable: the AI
      // buttons render and their fallback results are checked too.
      // LMS integration on (plain HTTP is allowed only for this check).
      'lti:',
      '  enabled: true',
      '  allow_insecure_urls: true',
      // Signed-in Google import set up (Google is never contacted here).
      'integrations:',
      '  google:',
      '    client_id: a11y-check.apps.googleusercontent.com',
      '    client_secret: not-a-real-secret',
      'ai:',
      '  enabled: true',
      '  timeout: 2s',
      '  providers:',
      '    - {name: local, kind: ollama, base_url: "http://127.0.0.1:9", model: a11y, residency: local}',
      '',
    ].join('\n'),
  );
  const proc = spawn(bin, ['serve', '-config', cfg], { stdio: ['ignore', 'inherit', 'inherit'] });
  for (let i = 0; i < 100; i++) {
    try {
      const r = await fetch(url + '/readyz');
      if (r.ok) break;
    } catch {
      /* not up yet */
    }
    if (proc.exitCode !== null) throw new Error('server exited early');
    await new Promise((r) => setTimeout(r, 200));
  }
  return {
    url,
    email,
    password,
    stop: () => {
      proc.kill('SIGTERM');
      rmSync(dir, { recursive: true, force: true });
    },
  };
}

// A 64×40 PNG for the pin-on-image slide.
const PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAEAAAAAoCAIAAADBrGu+AAAAPklEQVR42u3PQQkAAAgEsOufzBCGMIIZfAqDFViq57UICAgICAgICAgICAgICAgICAgICAgICAgICAgICFws9ljJeLwLvlgAAAAASUVORK5CYII=',
  'base64',
);

// The smallest MP4 header the server accepts (an ftyp box); it renders a
// player without playable frames, which is all the check needs.
const MP4 = Buffer.concat([Buffer.from([0, 0, 0, 24]), Buffer.from('ftypisom'), Buffer.from([0, 0, 2, 0]), Buffer.from('isommp41')]);

const results = [];

async function check(page, name, opts = {}) {
  await page.waitForTimeout(opts.settle ?? 400);
  if (!(await page.evaluate(() => typeof window.axe !== 'undefined'))) await page.addScriptTag({ content: axeSource });
  const r = await page.evaluate(
    async ([t, include]) => {
      const res = await window.axe.run(include ? { include: [include] } : document, { runOnly: { type: 'tag', values: t }, resultTypes: ['violations'] });
      return res.violations.map((v) => ({ id: v.id, impact: v.impact, help: v.help, helpUrl: v.helpUrl, nodes: v.nodes.slice(0, 5).map((n) => ({ target: n.target.join(' '), summary: n.failureSummary })) }));
    },
    [tags, opts.include ?? null],
  );
  results.push({ page: name, url: page.url(), violations: r });
  if (process.env.A11Y_SCREENSHOTS) {
    const file = `${String(results.length).padStart(2, '0')}-${name.replace(/[^a-z0-9]+/gi, '-').toLowerCase()}.png`;
    await page.screenshot({ path: join(process.env.A11Y_SCREENSHOTS, file) }).catch(() => {});
  }
  const bad = r.filter((v) => impacts.indexOf(v.impact) >= failFrom);
  const mark = bad.length ? 'FAIL' : r.length ? 'warn' : 'ok  ';
  console.log(`${mark} ${name}${r.length ? ` — ${r.map((v) => `${v.id} (${v.impact})`).join(', ')}` : ''}`);
  for (const v of r) {
    for (const n of v.nodes) console.log(`       ${v.id}: ${n.target}\n         ${n.summary?.split('\n').join('\n         ')}`);
  }
}

async function api(ctx, url, method, path, body, raw, type = 'image/png') {
  const me = await ctx.request.get(url + '/api/v1/auth/me');
  const csrf = (await me.json()).csrf;
  const headers = { 'X-CSRF-Token': csrf, Origin: url };
  const res = await ctx.request.fetch(url + path, raw ? { method, headers: { ...headers, 'Content-Type': type }, data: raw } : { method, headers, data: body });
  if (!res.ok()) throw new Error(`${method} ${path}: ${res.status()} ${await res.text()}`);
  return res.status() === 204 ? null : res.json();
}

function deck(image, video) {
  const opt = (...l) => l.map((label, i) => ({ id: 'o' + i, label }));
  return {
    title: 'Accessibility check',
    settings: { qa_enabled: true, reactions: true, results_on_phones: true, nicknames: true },
    slides: [
      { type: 'content', title: 'Welcome', body: 'A content slide with **body** text.' },
      { type: 'content', title: 'Watch this', video: { kind: 'file', src: video, title: 'Intro clip', on_phones: true } },
      {
        type: 'image_choice',
        title: 'Which picture do you like?',
        options: [
          { id: 'p0', label: 'Square', image, alt: 'A small grey square' },
          { id: 'p1', label: '', image, alt: 'The same square again' },
        ],
      },
      { type: 'slider', title: 'How warm is it?', min_value: 0, max_value: 40, unit: '°C', min_label: 'Cold', max_label: 'Hot', correct_value: 21 },
      { type: 'multiple_choice', title: 'Which day suits you?', options: opt('Monday', 'Wednesday', 'Friday') },
      { type: 'multiple_choice', title: 'Pick up to two', options: opt('Coffee', 'Tea', 'Water'), multi_select: true, max_choices: 2 },
      { type: 'word_cloud', title: 'One word about autumn' },
      { type: 'open_text', title: 'What should we change?' },
      { type: 'scale', title: 'How satisfied are you?', options: opt('Food', 'Venue'), min_label: 'Not at all', max_label: 'Very' },
      { type: 'ranking', title: 'Rank these', options: opt('Speed', 'Quality', 'Cost') },
      { type: 'points', title: 'Distribute 100 points', options: opt('School', 'Care', 'Roads') },
      { type: 'number', title: 'Guess the number', min_value: 0, max_value: 100, unit: 'kg' },
      { type: 'matrix', title: 'Place the ideas', options: opt('Idea A', 'Idea B'), x_label: 'Effort', y_label: 'Impact' },
      { type: 'pin', title: 'Where are you?', image },
      {
        type: 'form',
        title: 'Sign up',
        fields: [
          { label: 'Name', kind: 'short_text', required: true },
          { label: 'E-mail', kind: 'email' },
          { label: 'Choice', kind: 'single_choice', options: opt('Yes', 'No') },
          { label: 'Several', kind: 'multi_choice', options: opt('A', 'B') },
          { label: 'Agree', kind: 'checkbox' },
          { label: 'Date', kind: 'date' },
          { label: 'Rating', kind: 'rating' },
          { label: 'Age', kind: 'number' },
          { label: 'Comments', kind: 'long_text' },
        ],
      },
      { type: 'quiz', title: 'What is 2 + 2?', options: opt('3', '4', '5'), correct: ['o1'], shuffle: true, explanation: 'Two plus two is four.' },
      // v0.7 question types and quiz kinds.
      { type: 'yes_no', title: 'Coffee break now?', dont_know: true },
      { type: 'nps', title: 'Would you recommend us?' },
      { type: 'fill_blanks', title: 'Complete the sentence', cloze: 'I like ___ and ___.', cloud_layout: 'vertical' },
      { type: 'categorize', title: 'Sort the food', categories: opt('Fruit', 'Vegetable'), options: [{ id: 'i0', label: 'Apple' }, { id: 'i1', label: 'Carrot' }] },
      { type: 'word_cloud', title: 'Vertical words', cloud_layout: 'vertical' },
      { type: 'quiz', quiz_kind: 'true_false', title: 'The sun is a star.', correct: ['true'], explanation: 'It is the closest star.' },
      { type: 'quiz', quiz_kind: 'type_answer', title: 'Capital of Norway?', accepted: ['Oslo'], fuzzy: true },
      { type: 'quiz', quiz_kind: 'order', title: 'Order the numbers', options: opt('One', 'Two', 'Three'), partial_credit: true },
      { type: 'quiz', quiz_kind: 'number', title: 'How many legs has a spider?', min_value: 0, max_value: 20, step: 1, correct_value: 8 },
      { type: 'quiz', quiz_kind: 'match', title: 'Match the capitals', options: [{ label: 'Sweden', match: 'Stockholm' }, { label: 'Finland', match: 'Helsinki' }] },
      {
        type: 'quiz', quiz_kind: 'categorize', title: 'Mammal or bird?',
        categories: [{ id: 'm', label: 'Mammal' }, { id: 'b', label: 'Bird' }],
        options: [{ label: 'Cat', match: 'm' }, { label: 'Owl', match: 'b' }],
      },
      { type: 'quiz', quiz_kind: 'graded', title: 'Explain photosynthesis', accepted: ['light to sugar'], explanation: 'Plants turn light into sugar.' },
      {
        type: 'quiz', quiz_kind: 'match', title: 'Match the pictures',
        options: [{ label: 'Square', match_image: image, match_alt: 'A grey square' }, { label: 'Word', match: 'Text' }],
      },
      {
        type: 'quiz', quiz_kind: 'pin', title: 'Where is the corner?', image, image_alt: 'A small grey square',
        areas: [{ shape: 'circle', x: 0.5, y: 0.5, w: 0.3, h: 0.3 }, { shape: 'rect', x: 0.85, y: 0.15, w: 0.2, h: 0.2 }], partial_credit: true,
      },
      // Exercise types and two-axis positioning.
      {
        type: 'matrix', title: 'Prioritise the work', preset: 'effort_impact', steps: 5,
        x_label: 'Effort', y_label: 'Impact', x_min_label: 'Low', x_max_label: 'High', y_min_label: 'Low', y_max_label: 'High',
        options: [{ id: 'm0', label: 'Website' }, { id: 'm1', label: '', image, alt: 'A grey square' }],
      },
      { type: 'quadrant_notes', title: 'Our SWOT', preset: 'swot' },
      { type: 'prediction', title: 'How many people came?', options: opt('About 10', 'About 50', 'About 100'), correct: ['o1'], explanation: 'Fifty-two came.' },
      { type: 'prediction', title: 'Guess the share in %', format: 'number', min_value: 0, max_value: 100, correct_value: 42 },
      { type: 'before_after', title: 'How confident are you with fractions?', format: 'confidence' },
      { type: 'best_worst', title: 'Most and least important', options: opt('Price', 'Speed', 'Support', 'Design'), set_size: 3, rounds: 2 },
      { type: 'pairwise', title: 'Which matters more?', options: opt('Price', 'Speed', 'Support'), rounds: 3 },
      // Puzzle types.
      { type: 'crossword', title: 'Nordic capitals', options: [{ label: 'Capital of Norway', match: 'Oslo' }, { label: 'Capital of Sweden', match: 'Stockholm' }, { label: 'Capital of Finland', match: 'Helsinki' }] },
      { type: 'bingo', title: 'Meeting bingo', card_size: 3, options: opt('Synergy', 'Agile', 'Pivot', 'Scale', 'Cloud', 'Lean', 'Disrupt', 'Growth', 'Impact') },
      { type: 'word_search', title: 'Find the fruit', grid_size: 8, options: opt('Apple', 'Pear', 'Plum', 'Kiwi', 'Lime') },
      { type: 'sudoku', title: 'A small sudoku', sudoku_size: 6, difficulty: 'easy', sudoku_seed: 7, points: 300 },
      { type: 'nonogram', title: 'Paint the hidden picture', nono_picture: 'house', nono_check: true, points: 400 },
      { type: 'jigsaw', title: 'Put the square together', image, image_alt: 'A grey square', jigsaw_size: 3, rotation: true, points: 500 },
      { type: 'quiz', title: 'Capital of Denmark?', options: opt('Aarhus', 'Copenhagen'), correct: ['o1'], confidence: true },
      { type: 'leaderboard', title: '' },
      { type: 'qa', title: 'Questions' },
    ],
  };
}

// A one-second silent 8 kHz mono WAV file (an uploaded soundtrack).
function wav() {
  const data = 16000;
  const b = Buffer.alloc(44 + data);
  b.write('RIFF', 0);
  b.writeUInt32LE(36 + data, 4);
  b.write('WAVEfmt ', 8);
  b.writeUInt32LE(16, 16);
  b.writeUInt16LE(1, 20);
  b.writeUInt16LE(1, 22);
  b.writeUInt32LE(8000, 24);
  b.writeUInt32LE(16000, 28);
  b.writeUInt16LE(2, 32);
  b.writeUInt16LE(16, 34);
  b.write('data', 36);
  b.writeUInt32LE(data, 40);
  return b;
}

// Sound: the editor's sound settings, the presenter's sound card, the big
// screen's "enable sound" overlay (in a browser that requires a gesture
// before audio) and its controls, and the phone's opt-in, controls with a
// transcript and the presenter's mute.
async function soundChecks(browser, op, srv, ctxOpts) {
  const track = await api(op, srv.url, 'POST', '/api/v1/media/audio', null, wav(), 'audio/wav');
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Sound check',
    settings: {
      qa_enabled: true,
      reactions: true,
      sound: {
        background: { src: track.url, target: 'both', loop: true, title: 'Calm theme', transcript: 'Instrumental music, no words.' },
        events: { countdown: 'both', time_up: 'both', reveal: 'both', leaderboard: 'screen', qa_question: 'console', answer: 'phones', reaction: 'screen' },
        effects: { reveal: 'library:fanfare' },
        offsets: { time_up: -3, reveal: 2 },
      },
    },
    slides: [
      { type: 'content', title: 'Welcome with sound', sound: { open: { src: 'builtin:chime', target: 'both' }, track: { src: track.url, target: 'both', title: 'Welcome speech', transcript: 'Welcome, everybody. Phones out!', fade_in: 1000 } } },
      { type: 'multiple_choice', title: 'Did you hear it?', options: [{ id: 'y', label: 'Yes' }, { id: 'n', label: 'No' }], sound: { silence: true } },
      { type: 'multiple_choice', title: 'Quick vote', timer: 30, options: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }], sound: { open: { src: 'library:drumroll', target: 'both', start: { at: 'countdown_end', offset: -3 } } } },
    ],
  });
  const ed = await op.newPage();
  await ed.goto(srv.url + '/edit/' + pres.id);
  await ed.getByRole('tab', { name: 'Settings' }).click();
  await ed.waitForSelector('.snd-ed');
  await check(ed, 'editor: slide sound (opening sound and soundtrack)', { settle: 600 });
  // The sound library browser of an empty sound field (slide 2), on effects and on music.
  await ed.locator('#slide-item-1').click();
  await ed.getByRole('button', { name: 'Browse the sound library' }).first().click();
  await ed.waitForSelector('.slib li');
  await check(ed, 'editor: sound library browser (effects)', { settle: 400 });
  await ed.locator('.slib [role=tab]', { hasText: 'Music' }).click();
  await check(ed, 'editor: sound library browser (music)', { settle: 400 });
  await ed.locator('.slib [role=tab]', { hasText: 'Organisation' }).click();
  await check(ed, 'editor: sound library browser (organisation)', { settle: 600 });
  // A sound that starts 3 s before the countdown reaches zero.
  await ed.locator('#slide-item-2').click();
  await ed.waitForSelector('.snd-ed fieldset.start');
  await check(ed, 'editor: sound start before the countdown ends', { settle: 400 });
  await ed.locator('#slide-item-0').click();
  await ed.getByRole('tab', { name: 'Settings' }).click();
  await ed.waitForSelector('.snd-set table');
  await check(ed, 'editor: sound settings (background track and events)');
  // An event's sound chosen from the sound library (Breaks category).
  await ed.getByRole('button', { name: /^Choose from the sound library: / }).first().click();
  await ed.waitForSelector('.snd-set .slib li');
  await ed.locator('.snd-set .slib select').first().selectOption('break');
  await check(ed, 'editor: sound library for a live event (breaks)', { settle: 400 });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'start' });
  await ed.goto(srv.url + '/present/' + pres.id);
  await ed.waitForSelector('.card.sound');
  await check(ed, 'presenter: sound card', { settle: 600 });

  // Autoplay blocked until a gesture: the big screen asks for a click.
  // Headless Chromium never blocks audio, so the page gets an audio
  // context and media elements that behave like a browser waiting for a
  // user gesture. Both are needed: a media play() that succeeds clears
  // "blocked", and whether the track loads before the check is a race.
  // The gate is a trusted click or key press seen by the page, not
  // navigator.userActivation: Playwright runs its own page scripts
  // (selector polling included) as user gestures, which would let the
  // audio start before the check whenever a poll comes first.
  const sctx = await browser.newContext(ctxOpts);
  await sctx.addCookies(await op.cookies());
  const scr = await sctx.newPage();
  await scr.addInitScript(() => {
    let gesture = false;
    for (const ev of ['pointerdown', 'keydown']) addEventListener(ev, (e) => e.isTrusted && (gesture = true), true);
    const Real = window.AudioContext;
    window.AudioContext = class extends Real {
      #gated = true;
      get state() {
        return this.#gated ? 'suspended' : super.state;
      }
      resume() {
        if (!gesture) return new Promise(() => {});
        this.#gated = false;
        return super.resume();
      }
    };
    const play = HTMLMediaElement.prototype.play;
    HTMLMediaElement.prototype.play = function () {
      if (!gesture) return Promise.reject(new DOMException('gesture needed', 'NotAllowedError'));
      return play.call(this);
    };
  });
  await scr.goto(srv.url + '/screen/' + pres.id);
  await scr.waitForSelector('.gate', { timeout: 10000 });
  await check(scr, 'screen: enable-sound overlay', { settle: 400 });
  await scr.locator('.gate button.primary').click();
  await scr.waitForSelector('.gate', { state: 'detached' });
  await scr.mouse.move(200, 200);
  await scr.locator('.snd.screen details summary').click();
  await check(scr, 'screen: sound controls with transcript', { settle: 400 });
  await sctx.close();

  // Phones: silent until the participant opts in.
  const pctx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const ph = await pctx.newPage();
  await ph.goto(srv.url + '/j/' + pres.code);
  await ph.waitForSelector('.soundbar');
  await check(ph, 'participant: sound opt-in', { settle: 600 });
  await ph.locator('.soundbar button', { hasText: 'Turn on sound' }).click();
  await ph.waitForSelector('.soundbar input[type=range]');
  await ph.locator('.soundbar details summary').click();
  await check(ph, 'participant: sound on (controls and transcript)', { settle: 400 });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'phones_mute' });
  await ph.waitForSelector('.soundbar .note');
  await check(ph, 'participant: sound muted by the presenter', { settle: 400 });
  await pctx.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'stop' });
  await ed.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

// Marks the notice after signing in as seen on this device, so it does not
// cover the views the other checks click in.
async function quietSignIn(page, ctx, srv) {
  const me = await api(ctx, srv.url, 'GET', '/api/v1/auth/me');
  if (page.url() === 'about:blank') await page.goto(srv.url + '/login');
  await page.evaluate((v) => localStorage.setItem('plenum:signin-seen', String(v)), me.signed_in_at);
}

// The notice after signing in: "last signed in … from …" with a failed
// attempt since then (desktop and a phone-sized viewport), the first
// sign-in of a new account, dismissing it with Escape (it stays away after
// a reload), and Account → Recent sign-ins.
async function signInChecks(browser, op, srv, ctxOpts) {
  // A new account in each theme's pass, so each one signs in for the first time.
  const email = `first.signin.${Date.now()}@example.org`;
  const password = 'a first sign-in passphrase';
  await api(op, srv.url, 'POST', '/api/v1/admin/users', { email, name: 'First Sign-in', role: 'presenter', password });
  for (const [label, viewport, who, pw] of [
    ['desktop', ctxOpts.viewport, srv.email, srv.password],
    ['phone', { width: 320, height: 640 }, srv.email, srv.password],
    ['first sign-in', ctxOpts.viewport, email, password],
  ]) {
    const ctx = await browser.newContext({ ...ctxOpts, viewport });
    if (who === srv.email) await ctx.request.post(srv.url + '/api/v1/auth/login', { headers: { Origin: srv.url }, data: { email: who, password: 'not the password' } });
    const page = await ctx.newPage();
    page.on('pageerror', (e) => console.log('   page error:', e.message));
    await page.goto(srv.url + '/login');
    await page.fill('input[type=email]', who);
    await page.fill('input[type=password]', pw);
    await page.press('input[type=password]', 'Enter');
    await page.waitForURL(/\/dashboard/);
    if (who !== srv.email) {
      // The new account's welcome tour comes first; skip it.
      await page.waitForSelector('dialog.tour[open]');
      await page.getByRole('button', { name: 'Skip tour' }).click();
      await page.waitForSelector('dialog.tour', { state: 'detached' });
    }
    await page.waitForSelector('[data-signin-notice]');
    const text = await page.locator('[data-signin-notice]').innerText();
    if (who === srv.email && !(/Last signed in: .+ from 127\.0\.0\.1/.test(text) && /1 failed sign-in attempt since then/.test(text))) throw new Error('sign-in notice: ' + text);
    if (who !== srv.email && !/This is your first sign-in/.test(text)) throw new Error('first sign-in notice: ' + text);
    await check(page, `sign-in notice (${label})`, { settle: 300 });
    if (label === 'desktop') {
      await page.focus('[data-signin-notice] button.primary');
      await page.keyboard.press('Escape');
      await page.waitForSelector('[data-signin-notice]', { state: 'detached' });
      await page.reload();
      await page.waitForSelector('.pcard');
      await page.waitForTimeout(600);
      if (await page.locator('[data-signin-notice]').count()) throw new Error('sign-in notice: back after dismissing');
      await page.goto(srv.url + '/account#signins');
      await page.waitForSelector('#signins table');
      await check(page, 'account: recent sign-ins', { settle: 300 });
    }
    if (label === 'phone') {
      await page.click('[data-signin-notice] a');
      await page.waitForSelector('#signins table');
      await check(page, 'account: recent sign-ins (phone)', { settle: 300 });
    }
    await ctx.close();
  }
}

// The welcome tour: every step of the administrator's tour on the
// dashboard (the dialog and the outlined element), the arrow keys, the
// docked card on a phone-sized viewport (also what 400 % zoom gives),
// closing it for now with Escape, and Account's "Show the welcome tour
// again", which starts it once more; skipping marks it done on the server.
async function tourChecks(browser, srv, ctxOpts) {
  for (const [label, viewport] of [['desktop', ctxOpts.viewport], ['phone', { width: 320, height: 640 }]]) {
    const ctx = await browser.newContext({ ...ctxOpts, viewport });
    const login = await ctx.request.post(srv.url + '/api/v1/auth/login', { headers: { Origin: srv.url }, data: { email: srv.email, password: srv.password } });
    if (!login.ok()) throw new Error('tour: sign-in failed ' + login.status());
    await api(ctx, srv.url, 'PUT', '/api/v1/auth/tour', { done: false });
    const page = await ctx.newPage();
    page.on('pageerror', (e) => console.log('   page error:', e.message));
    await quietSignIn(page, ctx, srv);
    await page.goto(srv.url + '/dashboard');
    await page.waitForSelector('dialog.tour[open]');
    const total = Number((await page.locator('#tour-progress').innerText()).match(/of (\d+)/)[1]);
    for (let n = 1; n <= total; n++) {
      const step = await page.locator('dialog.tour').getAttribute('data-step');
      if (label === 'desktop' || ['welcome', 'new', 'admin', 'done'].includes(step)) await check(page, `tour (${label}): step ${n} ${step}`, { settle: 300 });
      if (n === 2 && !(await page.locator('dialog.tour .ring').count())) throw new Error('tour: step 2 does not outline its element');
      if (n === 2 && label === 'phone' && !(await page.locator('dialog.tour .tcard.at-dock').count())) throw new Error('tour: the card is not docked on a phone');
      if (n < total) {
        // Next by keyboard on even steps, by the button on odd ones.
        if (n % 2) await page.click('dialog.tour footer button.primary');
        else await page.keyboard.press('ArrowRight');
        await page.waitForFunction((k) => document.querySelector('#tour-progress')?.textContent?.startsWith(`Step ${k} `), n + 1);
      }
    }
    // Back, then close for now with Escape: the tour waits for the next visit.
    await page.keyboard.press('ArrowLeft');
    await page.keyboard.press('Escape');
    await page.waitForSelector('dialog.tour', { state: 'detached' });
    if ((await api(ctx, srv.url, 'GET', '/api/v1/auth/me')).user.tour_done) throw new Error('tour: closing for now marked it done');
    await page.goto(srv.url + '/account');
    await page.waitForSelector('[data-tour-again]');
    await check(page, `account: welcome tour button (${label})`, { settle: 300 });
    await page.click('[data-tour-again]');
    await page.waitForURL(/\/dashboard/);
    await page.waitForSelector('dialog.tour[open]');
    await page.getByRole('button', { name: 'Skip tour' }).click();
    await page.waitForSelector('dialog.tour', { state: 'detached' });
    if (!(await api(ctx, srv.url, 'GET', '/api/v1/auth/me')).user.tour_done) throw new Error('tour: skipping did not mark it done');
    await ctx.close();
  }
}

// Slide history: the History dialog of the selected slide (versions where
// it was added, changed or removed, with a preview) and the editor after
// "Restore this slide".
async function slideHistoryChecks(browser, op, srv, ctxOpts) {
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Slide history deck',
    slides: [
      { type: 'content', title: 'Welcome' },
      { type: 'multiple_choice', title: 'Pick a day', options: [{ label: 'Monday' }, { label: 'Friday' }] },
    ],
  });
  const cur = await api(op, srv.url, 'GET', `/api/v1/presentations/${pres.id}`);
  cur.slides[1].title = 'Pick the best day';
  await api(op, srv.url, 'PUT', `/api/v1/presentations/${pres.id}`, cur);
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/versions`, { name: 'Clearer question' });
  const ed = await op.newPage();
  await ed.goto(srv.url + '/edit/' + pres.id);
  await ed.waitForSelector('.slides li');
  await ed.locator('#slide-item-1').click();
  await ed.getByRole('button', { name: 'History', exact: true }).click();
  await ed.waitForSelector('dialog[open] .changes li');
  await check(ed, 'editor: slide history', { settle: 600 });
  await ed.locator('dialog[open] .changes li').last().getByRole('button', { name: /^View/ }).click();
  await check(ed, 'editor: slide history with an older version shown', { settle: 400 });
  await ed.locator('dialog[open] .changes li').last().getByRole('button', { name: /^Restore this slide/ }).click();
  await ed.waitForSelector('dialog[open] .changes', { state: 'detached' });
  await ed.waitForSelector('.status.saved');
  await check(ed, 'editor: after restoring a slide', { settle: 400 });
  await ed.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

// Links between presentations: the editor's link list with a broken link,
// the link picker with the target's slides, the console's link buttons, the
// breadcrumb after following a link, the "audience moved" notice of the
// presentation left, and the phone's "the session continues" screen (a
// QR-only target, so the phone waits instead of moving on); the next
// presentation in the editor's settings and the console's countdown.
async function linkChecks(browser, op, srv, ctxOpts) {
  const target = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Deep dive',
    settings: { join_qr_only: true },
    slides: [
      { type: 'content', title: 'Deep dive start' },
      { type: 'content', title: 'The details' },
    ],
  });
  const origin = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Menu deck',
    settings: { next: { presentation: target.id, title: 'Deep dive', start: 'auto', delay: 600 } },
    slides: [
      {
        type: 'content',
        title: 'Which topic first?',
        links: [
          { presentation: target.id, slide: target.slides[1].id, label: 'Go deeper' },
          { presentation: 'gonegonegonegone', title: 'A deleted deck' },
        ],
      },
    ],
  });
  const ed = await op.newPage();
  await ed.goto(srv.url + '/edit/' + origin.id);
  await ed.waitForSelector('.ll li.broken');
  await check(ed, 'editor: slide links with a broken link', { settle: 600 });
  await ed.getByRole('button', { name: 'Add link' }).click();
  await ed.locator('dialog[open] .plist .pick', { hasText: 'Deep dive' }).click();
  await ed.waitForSelector('dialog[open] input[name=link-slide][value="' + target.slides[1].id + '"]');
  await ed.locator('dialog[open] input[name=link-slide]').nth(2).check();
  await check(ed, 'editor: link picker with a target slide', { settle: 400 });
  await ed.locator('dialog[open] .btn', { hasText: 'Cancel' }).click();
  await ed.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
  await ed.getByRole('tab', { name: 'Settings' }).click();
  await ed.waitForSelector('.chain .tgt');
  await check(ed, 'editor: next presentation (automatic start)', { settle: 600 });

  await api(op, srv.url, 'POST', `/api/v1/presentations/${origin.id}/live`, { action: 'start' });
  const pctx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const ph = await pctx.newPage();
  await ph.goto(srv.url + '/j/' + origin.code);
  await ph.waitForSelector('main');
  await ed.goto(srv.url + '/present/' + origin.id);
  await ed.waitForSelector('.links .lnk button:not([disabled])');
  await check(ed, 'presenter: links to other presentations', { settle: 600 });
  await ed.locator('.controls button.primary', { hasText: 'Next presentation' }).click();
  await ed.waitForSelector('.chainbox .count');
  await check(ed, 'presenter: next presentation countdown', { settle: 400 });
  await ed.locator('.chainbox button', { hasText: 'Stay here' }).click();
  await ed.waitForSelector('.chainbox .count', { state: 'detached' });
  await ed.locator('.links .lnk button', { hasText: 'Go deeper' }).click();
  await ed.waitForURL(new RegExp('/present/' + target.id));
  await ed.waitForSelector('.crumbs [aria-current=page]');
  await check(ed, 'presenter: breadcrumb and back after following a link', { settle: 600 });
  await ph.waitForSelector('.state.follow');
  await check(ph, 'participant: the session continues in another presentation', { settle: 400 });
  await ed.goto(srv.url + '/present/' + origin.id);
  await ed.waitForSelector('.forwarded');
  await check(ed, 'presenter: audience moved to another presentation', { settle: 400 });
  await pctx.close();
  await ed.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${target.id}/live`, { action: 'stop' });
  for (const id of [origin.id, target.id]) await api(op, srv.url, 'DELETE', `/api/v1/presentations/${id}`);
}

// Dashboard marks and sessions (runs): a card in a coloured folder that is
// shared and was used twice, the folder dialog with the colour choice, the
// "new session" confirmation, the Sessions list with two runs selected and
// its download dialog, and the results page showing an earlier session.
async function sessionChecks(browser, op, srv, ctxOpts) {
  const folder = await api(op, srv.url, 'POST', '/api/v1/folders', { name: 'Course runs', color: 'teal' });
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Course feedback',
    slides: [{ type: 'multiple_choice', title: 'How was it?', options: [{ label: 'Good' }, { label: 'Fine' }] }],
  });
  await api(op, srv.url, 'PUT', `/api/v1/presentations/${pres.id}/folder`, { folder_id: folder.id });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/access`, { email: 'ada.lovelace@example.org', role: 'viewer' }).catch(() => {});
  for (let i = 0; i < 2; i++) {
    if (i) await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/sessions`, { label: 'Spring' });
    await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'start' });
    await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'stop' });
  }
  const page = await op.newPage();
  await page.goto(srv.url + '/dashboard');
  await page.waitForSelector('.pcard .runsline');
  await check(page, 'dashboard: shared marker, usage counter and folder colour', { settle: 600 });
  await page.locator('.folders button', { hasText: 'Course runs' }).click();
  await page.getByRole('button', { name: 'Edit folder Course runs' }).click();
  await page.waitForSelector('dialog[open] .swatches');
  await check(page, 'dashboard: folder dialog with colours', { settle: 400 });
  await page.keyboard.press('Escape');
  await page.waitForSelector('dialog[open]', { state: 'detached' });
  await page.locator('.pcard button', { hasText: 'New session' }).first().click();
  await page.waitForSelector('dialog[open] #ask-title');
  await check(page, 'dashboard: new session confirmation', { settle: 400 });
  await page.keyboard.press('Escape');
  await page.waitForSelector('dialog[open]', { state: 'detached' });

  await page.goto(srv.url + '/sessions');
  await page.waitForSelector('table.data tbody tr');
  await check(page, 'sessions list', { settle: 600 });
  await page.getByRole('checkbox', { name: 'Select Course feedback Spring' }).check();
  await page.getByRole('checkbox', { name: 'Select Course feedback #1' }).check();
  await check(page, 'sessions: two runs selected', { settle: 400 });
  await page.getByRole('button', { name: 'Download results' }).click();
  await page.waitForSelector('dialog[open] .dl a');
  await check(page, 'sessions: download dialog', { settle: 400 });
  await page.keyboard.press('Escape');

  const runs = await api(op, srv.url, 'GET', `/api/v1/sessions?presentation=${pres.id}&sort=oldest`);
  await page.goto(srv.url + `/results/${pres.id}?run=${runs.items[0].id}`);
  await page.waitForSelector('.runnote');
  await check(page, 'results: an earlier session', { settle: 800 });
  await page.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
  await api(op, srv.url, 'DELETE', `/api/v1/folders/${folder.id}`);
}

// Identical replies shown once with a count, the presenter scrolling a long
// reply list (console remote, console preview and the big screen window)
// and a reply zoomed on the big screen: axe on each state, then the text
// contrast of the zoomed reply and the count badges in every theme, at a
// small and a large screen size.
async function replyChecks(browser, op, srv, ctxOpts) {
  const p = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Reply lists',
    settings: { qa_enabled: true },
    slides: [
      { type: 'open_text', title: 'What should we change next term?' },
      { type: 'qa', title: 'Questions for the panel' },
      { type: 'quadrant_notes', title: 'Our SWOT', preset: 'swot' },
    ],
  });
  const live = (body) => api(op, srv.url, 'POST', `/api/v1/presentations/${p.id}/live`, body);
  await live({ action: 'start' });
  Object.assign(p, await api(op, srv.url, 'GET', `/api/v1/presentations/${p.id}`));
  const crowd = [];
  for (let i = 0; i < 16; i++) {
    const j = await fetch(srv.url + '/api/v1/join', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code: p.code }) }).then((r) => r.json());
    crowd.push(j.token);
  }
  const say = (path, tok, body) => fetch(`${srv.url}/api/v1/live/${p.code}/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Participant': tok }, body: JSON.stringify(body) });
  // Four people say the same thing (spelled differently), three another;
  // the rest give long answers of their own, more than the screen holds.
  const same = ['More breaks', 'more breaks!', 'MORE BREAKS', 'More  breaks.', 'Shorter meetings', 'shorter meetings', 'Shorter meetings!'];
  for (let i = 0; i < crowd.length; i++) {
    const text = same[i] ?? `Answer ${i + 1}: more time for group work, shorter meetings and a quiet room for focused work.`;
    await say('respond', crowd[i], { slide_id: p.slides[0].id, answer: { text } });
  }
  await live({ action: 'show_results' });
  const scr = await op.newPage();
  scr.on('pageerror', (e) => console.log('   page error:', e.message));
  await scr.setViewportSize({ width: 1280, height: 720 });
  await scr.goto(srv.url + '/screen/' + p.id);
  await scr.waitForSelector('.stage .res .wall .pick');
  await check(scr, 'screen: identical replies grouped with a count', { settle: 600 });
  const con = await op.newPage();
  con.on('pageerror', (e) => console.log('   page error:', e.message));
  await con.goto(srv.url + '/present/' + p.id);
  await con.waitForSelector('.replynav .box li');
  await check(con, 'presenter: reply navigator', { settle: 600 });
  // Scroll from the console: the big screen follows and says what is above.
  await con.locator('.replynav').getByRole('button', { name: 'Down', exact: false }).first().click();
  await scr.waitForSelector('.stage .res .more.above', { timeout: 10000 });
  await check(scr, 'screen: reply list scrolled by the presenter', { settle: 600 });
  await check(con, 'presenter: reply navigator scrolled', { settle: 400 });
  // Scroll in the big screen window with the keyboard.
  await scr.locator('.stage .res.scrolls').focus();
  await scr.keyboard.press('End');
  await scr.waitForFunction(() => /\d/.test(document.querySelector('.stage .res .more.above')?.textContent ?? ''));
  await check(scr, 'screen: reply list scrolled in the big screen window', { settle: 600 });
  // Zoom from the big screen window, close with Escape; then from the console.
  await scr.keyboard.press('Home');
  await scr.locator('.stage .wall .pick').first().click();
  await scr.waitForSelector('.stage .zoom blockquote');
  await check(scr, 'screen: zoomed reply', { settle: 600 });
  await con.waitForSelector('.preview .zoom blockquote, .zoom blockquote');
  await check(con, 'presenter: zoomed reply in the preview and the navigator', { settle: 600 });
  await scr.keyboard.press('Escape');
  await scr.waitForSelector('.stage .zoom', { state: 'detached' });
  await con.locator('.replynav .item').nth(1).click();
  await scr.waitForSelector('.stage .zoom blockquote');
  // Contrast of the zoomed reply and the count badges in every theme, on a
  // small and a large screen (the stage's theme is switched in place).
  const themeNames = (await api(op, srv.url, 'GET', '/api/v1/themes')).map((t) => t.name);
  const contrast = (theme) => {
    const stage = document.querySelector('.stage');
    stage.setAttribute('data-theme', theme);
    const cv = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
    const rgba = (c) => {
      cv.clearRect(0, 0, 1, 1);
      cv.fillStyle = '#000';
      cv.fillStyle = c;
      cv.fillRect(0, 0, 1, 1);
      const d = cv.getImageData(0, 0, 1, 1).data;
      return [d[0], d[1], d[2], d[3] / 255];
    };
    const over = (top, under) => top.slice(0, 3).map((v, i) => v * top[3] + under[i] * (1 - top[3])).concat(1);
    const ch = (v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
    const lum = (c) => 0.2126 * ch(c[0]) + 0.7152 * ch(c[1]) + 0.0722 * ch(c[2]);
    const ratio = (a, b) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05);
    const out = [];
    for (const el of stage.parentElement.querySelectorAll('.zoom *, .replycount, .replycount *')) {
      if (el.closest('.sr-only')) continue;
      if (![...el.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim())) continue;
      const r = el.getBoundingClientRect();
      const cs = getComputedStyle(el);
      if (!r.width || !r.height || cs.visibility === 'hidden') continue;
      const fg = rgba(cs.color);
      const layers = [];
      for (let q = el; q; q = q.parentElement) {
        const b = rgba(getComputedStyle(q).backgroundColor);
        if (b[3] > 0) layers.push(b);
        if (b[3] === 1) break;
      }
      const bg = layers.reverse().reduce((u, t) => over(t, u), [255, 255, 255, 1]);
      const size = parseFloat(cs.fontSize);
      const large = size >= 24 || (size >= 18.66 && parseInt(cs.fontWeight, 10) >= 700);
      const v = ratio(over(fg, bg), bg);
      if (v < (large ? 3 : 4.5)) out.push(`"${el.textContent.trim().slice(0, 30)}" (${el.tagName.toLowerCase()}.${[...el.classList].join('.')}) ${v.toFixed(2)}:1`);
    }
    return out;
  };
  const bad = [];
  for (const zoomed of [true, false]) {
    if (!zoomed) {
      await live({ action: 'replies_unzoom' });
      await scr.waitForSelector('.stage .zoom', { state: 'detached' });
    }
    for (const [vw, vh] of [[800, 600], [1920, 1080]]) {
      await scr.setViewportSize({ width: vw, height: vh });
      await scr.waitForTimeout(300);
      for (const theme of themeNames) {
        const out = await scr.evaluate(contrast, theme);
        if (out.length) bad.push(`${theme}, ${vw}×${vh}${zoomed ? ', zoomed' : ''}: ${out.join(', ')}`);
      }
    }
  }
  if (bad.length) {
    failed = true;
    results.push({ page: 'screen: reply zoom and count contrast', url: scr.url(), violations: [{ id: 'reply-contrast', impact: 'serious', help: bad.join('; '), nodes: [] }] });
    console.log('FAIL screen: reply zoom and count contrast\n     ' + bad.join('\n     '));
  } else console.log(`ok   screen: reply zoom and count contrast (${themeNames.length} themes, 2 sizes)`);
  await scr.setViewportSize({ width: 1280, height: 720 });
  await scr.reload();
  // Questions scroll and zoom too; quadrant notes only zoom.
  await live({ action: 'goto', index: 1 });
  for (let i = 0; i < 10; i++) await say('questions', crowd[i], { text: `Question ${i + 1}: will the new timetable apply to part-time staff as well?`, anonymous: true });
  await con.locator('.replynav .item', { hasText: 'Question 1:' }).click();
  await scr.waitForSelector('.stage .zoom .votes');
  await check(scr, 'screen: zoomed question', { settle: 600 });
  await live({ action: 'goto', index: 2 });
  await say('respond', crowd[0], { slide_id: p.slides[2].id, answer: { area: p.slides[2].categories[0].id, text: 'Strong team' } });
  await say('respond', crowd[1], { slide_id: p.slides[2].id, answer: { area: p.slides[2].categories[0].id, text: 'strong team' } });
  await live({ action: 'show_results' });
  await con.locator('.replynav .item', { hasText: 'Strong team' }).click();
  await scr.waitForSelector('.stage .zoom .area');
  await check(scr, 'screen: zoomed quadrant note', { settle: 600 });
  await check(con, 'presenter: quadrant notes navigator (zoom only)', { settle: 400 });
  // A phone-sized console.
  await con.setViewportSize({ width: 390, height: 844 });
  await con.waitForTimeout(300);
  await check(con, 'presenter: reply navigator on a small screen', { settle: 400 });
  await scr.close();
  await con.close();
  await live({ action: 'stop' });
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${p.id}`);
}

// Reactions (v1.1): the editor's own reaction set and the emoji-only
// picker, a slide with its own set, the phone's row of the slide's emoji
// and the console's running totals of the slide.
async function reactionChecks(browser, op, srv, ctxOpts) {
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Reaction check',
    settings: { reactions: true, reaction_set: ['1f389', '1f44f', '1f525'] },
    slides: [
      { type: 'multiple_choice', title: 'Pick one', options: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }] },
      { type: 'content', title: 'Launch', reaction_mode: 'custom', reaction_set: ['1f680', '2764-fe0f'] },
      { type: 'content', title: 'Quiet please', reaction_mode: 'off' },
    ],
  });
  const ed = await op.newPage();
  await ed.goto(srv.url + '/edit/' + pres.id);
  await ed.getByRole('tab', { name: 'Settings' }).click();
  await ed.waitForSelector('.slide-reactions');
  await check(ed, 'editor: slide reactions (same as the presentation)', { settle: 400 });
  await ed.locator('#slide-item-1').click();
  await ed.waitForSelector('.slide-reactions .rset');
  await check(ed, 'editor: slide reactions (own set)', { settle: 400 });
  await ed.locator('#slide-item-0').click();
  await ed.getByRole('tab', { name: 'Settings' }).click();
  await ed.waitForSelector('.rset');
  await check(ed, 'editor: presentation reaction set', { settle: 400 });
  await ed.locator('.rset').first().getByRole('button', { name: 'Add emoji' }).click();
  await ed.waitForSelector('dialog[open] [role=option]');
  await check(ed, 'editor: emoji picker for reactions', { settle: 600 });
  await ed.keyboard.press('Escape');
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'start' });
  const pctx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const ph = await pctx.newPage();
  await ph.goto(srv.url + '/j/' + pres.code);
  await ph.waitForSelector('.reacts button');
  await check(ph, 'participant: own reaction set', { settle: 600 });
  for (const n of [0, 0, 1, 2, 1, 0]) await ph.locator('.reacts button').nth(n).click();
  await ed.goto(srv.url + '/present/' + pres.id);
  await ed.waitForSelector('.totals li');
  await check(ed, 'presenter: reaction totals on the slide', { settle: 600 });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'next' });
  await ed.waitForSelector('.totals .hint');
  await check(ed, 'presenter: no reactions on this slide yet', { settle: 400 });
  await pctx.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'stop' });
  await ed.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

// Avatars for quiz players and the richer rehearsal summary: the avatar
// picker on a phone, the leaderboard with avatars on the presenter console
// and the big screen, and the rehearsal summary with its plan, mini results,
// leaderboard sample, problems and tips.
async function avatarChecks(browser, op, srv, ctxOpts) {
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Avatar check',
    settings: { avatars: true, nicknames: true },
    slides: [
      { type: 'quiz', title: 'Capital of Norway?', time_limit: 20, correct: ['a'], options: [{ id: 'a', label: 'Oslo' }, { id: 'b', label: 'Bergen' }] },
      { type: 'quiz', title: 'Largest planet?', time_limit: 20, correct: ['a'], options: [{ id: 'a', label: 'Jupiter' }, { id: 'b', label: 'Saturn' }] },
      { type: 'quiz', title: 'Which of these planets has the most moons known today, counting every confirmed small irregular moon as of this year?', correct: ['b'], options: [{ id: 'a', label: 'Jupiter' }, { id: 'b', label: 'Saturn' }] },
      { type: 'leaderboard', title: '' },
      { type: 'content', title: 'Hidden slide', hidden: true },
    ],
  });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'start' });
  const pctx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const ph = await pctx.newPage();
  await ph.goto(srv.url + '/j/' + pres.code);
  await ph.waitForSelector('.avpick [role=radio]');
  await check(ph, 'participant: avatar picker', { settle: 600 });
  await ph.locator('.avpick [role=radio]').nth(3).click();
  await ph.locator('#nick').fill('Ada');
  await ph.locator('.nick-overlay button[type=submit]').click();
  await ph.waitForSelector('.nick-overlay', { state: 'detached' });
  await check(ph, 'participant: quiz after choosing an avatar', { settle: 400 });
  await ph.locator('button:has-text("Oslo")').first().click().catch(() => {});
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'show_results' });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'goto', index: 3 });
  const con = await op.newPage();
  await con.goto(srv.url + '/present/' + pres.id);
  await con.waitForSelector('img.av');
  await check(con, 'presenter: leaderboard with avatars', { settle: 600 });
  const scr = await op.newPage();
  await scr.goto(srv.url + '/screen/' + pres.id);
  await scr.waitForSelector('img.av');
  await check(scr, 'screen: leaderboard with avatars', { settle: 800 });
  await scr.close();
  await pctx.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'stop' });

  const run = await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/rehearsals`, { participants: 12, speed: 8, allow_join: false });
  const runBase = '/api/v1/rehearsals/' + encodeURIComponent(run.id);
  await con.goto(srv.url + '/rehearse/' + encodeURIComponent(run.id));
  await con.waitForSelector('.rbar');
  await con.waitForTimeout(2500);
  await api(op, srv.url, 'POST', runBase + '/live', { action: 'show_results' });
  await api(op, srv.url, 'POST', runBase + '/live', { action: 'goto', index: 3 });
  await con.waitForTimeout(800);
  await con.getByRole('button', { name: 'End rehearsal' }).click();
  await con.locator('dialog[open]:has(#ask-title)').getByRole('button', { name: 'End rehearsal' }).click();
  await con.waitForSelector('dialog[open] table');
  await check(con, 'rehearsal: rich summary', { settle: 500 });
  await con.locator('dialog[open]').getByRole('button', { name: 'Done' }).click();
  await con.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

// The in-app help (v1.1): `?` on the dashboard opens it, every tab at
// desktop size and at 320 px (the documents load lazily), a FAQ search with
// results and one without, `?` typed into the search does not close it,
// Escape returns focus; the user menu's entry, the Account card that opens
// the tutorial, and `?` in the presenter console (its own shortcuts first).
async function helpChecks(browser, op, srv, ctxOpts) {
  const tabs = ['shortcuts', 'tutorial', 'usage', 'faq', 'changelog'];
  const ready = (page, tab) =>
    page.waitForFunction(
      (t) => document.querySelector(`#help-panel[data-help-tab="${t}"]`) && !document.querySelector('#help-panel .spinner') && (t === 'shortcuts' || document.querySelector('#help-panel .doc, #help-faq-count')),
      tab,
    );
  const count = (page) => page.locator('#help-faq-count').innerText();
  for (const [label, viewport] of [['desktop', ctxOpts.viewport], ['320 px', { width: 320, height: 640 }]]) {
    const ctx = await browser.newContext({ ...ctxOpts, viewport });
    const login = await ctx.request.post(srv.url + '/api/v1/auth/login', { headers: { Origin: srv.url }, data: { email: srv.email, password: srv.password } });
    if (!login.ok()) throw new Error('help: sign-in failed ' + login.status());
    const page = await ctx.newPage();
    page.on('pageerror', (e) => console.log('   page error:', e.message));
    await quietSignIn(page, ctx, srv);
    await page.goto(srv.url + '/dashboard');
    await page.waitForSelector('[data-help-open]');
    if (label === 'desktop') {
      await page.locator('body').focus();
      await page.keyboard.press('Shift+Slash');
    } else await page.click('[data-help-open]');
    await page.waitForSelector('dialog[open] #help-panel');
    for (const tab of tabs) {
      if (tab !== 'shortcuts') {
        // Desktop moves with the arrow keys, the phone by tapping the tab.
        if (label === 'desktop') {
          await page.focus('[role=tab][aria-selected=true]');
          await page.keyboard.press('ArrowRight');
        } else await page.click('#help-tab-' + tab);
      }
      await ready(page, tab);
      if ((await page.evaluate(() => document.activeElement?.id)) !== 'help-tab-' + tab && label === 'desktop' && tab !== 'shortcuts') throw new Error('help: focus did not follow the tab ' + tab);
      await check(page, `help (${label}): ${tab}`, { settle: 400 });
      if (label !== 'desktop') {
        // Reflow: at 320 px only tables and code blocks scroll sideways, in their own regions.
        const wide = await page.evaluate(() => [...document.querySelectorAll('dialog[open], dialog[open] .content, #help-panel')].filter((e) => e.scrollWidth > e.clientWidth + 1).map((e) => e.id || e.className));
        if (wide.length) throw new Error(`help (${label}): ${tab} scrolls sideways: ${wide.join(', ')}`);
      }
      if (tab === 'faq') {
        const all = await count(page);
        await page.fill('#help-panel input[type=search]', 'password');
        await page.waitForFunction((a) => document.querySelector('#help-faq-count')?.textContent !== a, all);
        if (!/^\d+ /.test(await count(page)) || (await page.locator('#help-panel details').count()) < 2) throw new Error('help: FAQ search found nothing: ' + (await count(page)));
        await check(page, `help (${label}): FAQ search with results`, { settle: 700 });
        await page.locator('#help-panel input[type=search]').pressSequentially('?zzqxj');
        await page.waitForSelector('#help-panel details', { state: 'detached' });
        if (!(await page.locator('dialog[open] #help-panel').count())) throw new Error('help: ? typed into the search closed the help');
        await check(page, `help (${label}): FAQ search without results`, { settle: 700 });
        await page.getByRole('button', { name: 'Clear the search' }).click();
        await page.waitForFunction((a) => document.querySelector('#help-faq-count')?.textContent === a, all);
      }
    }
    await page.keyboard.press('Escape');
    await page.waitForSelector('dialog[open] #help-panel', { state: 'detached' });
    if (label === 'desktop') {
      // The user menu's entry, then the Account card's tutorial button.
      await page.click('button.avatar');
      await page.getByRole('menuitem', { name: /Help/ }).click();
      await page.waitForSelector('dialog[open] #help-panel');
      await page.keyboard.press('Escape');
      await page.goto(srv.url + '/account');
      await page.waitForSelector('[data-help-account]');
      await check(page, 'account: help card', { settle: 300 });
      await page.click('[data-help-account]');
      await ready(page, 'tutorial');
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open] #help-panel', { state: 'detached' });
      if ((await page.evaluate(() => document.activeElement?.hasAttribute('data-help-account'))) !== true) throw new Error('help: focus did not return to the Account button');
    }
    await ctx.close();
  }
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', { title: 'Help check', slides: [{ type: 'content', title: 'Hello' }] });
  const con = await op.newPage();
  await con.goto(srv.url + '/present/' + pres.id);
  await con.waitForSelector('[data-help-open]');
  await con.locator('body').focus();
  await con.keyboard.press('Shift+Slash');
  await ready(con, 'shortcuts');
  if ((await con.locator('#help-panel h3').first().getAttribute('id')) !== 'help-keys-console') throw new Error("help: the console's shortcuts are not first");
  await check(con, 'presenter: help with the console shortcuts', { settle: 400 });
  await con.keyboard.press('Shift+Slash');
  await con.waitForSelector('dialog[open] #help-panel', { state: 'detached' });
  await con.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

// Presentation-wide and slide-level settings: the Settings tab split into
// "This slide (slide N: title)" and "This presentation (all slides)", a
// slide that follows the presentation, one that overrides it (with
// "Overridden on N slides"), and the way there from the Content tab.
async function scopeChecks(browser, op, srv) {
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Scope check',
    settings: { reactions: true, sound: { background: { src: 'library:calm', target: 'screen', loop: true } } },
    slides: [
      { type: 'content', title: 'Welcome to the quarterly review of everything we did this year' },
      { type: 'content', title: 'Quiet', reaction_mode: 'off', sound: { silence: true } },
    ],
  });
  const ed = await op.newPage();
  await ed.goto(srv.url + '/edit/' + pres.id);
  await ed.waitForSelector('.to-scope');
  await check(ed, 'editor: content tab with the way to the slide settings', { settle: 300 });
  await ed.locator('.to-scope button').click();
  await ed.waitForSelector('#scope-slide');
  await check(ed, 'editor settings: slide follows the presentation', { settle: 400 });
  await ed.locator('#scope-slide .slide-reactions').getByRole('button', { name: /Override for this slide/ }).click();
  await ed.waitForSelector('#scope-slide .rset');
  await check(ed, 'editor settings: slide overrides reactions', { settle: 400 });
  await ed.locator('#scope-slide .slide-reactions').getByRole('button', { name: /Use presentation setting/ }).click();
  await ed.locator('#slide-item-1').click();
  await ed.waitForSelector('#scope-slide .snd-ed input[type=checkbox]');
  await check(ed, 'editor settings: slide overrides sound and reactions', { settle: 400 });
  await ed.locator('#scope-deck .scope-count').first().scrollIntoViewIfNeeded();
  await check(ed, 'editor settings: presentation section with overridden counts', { settle: 300 });
  await ed.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

// Visual slide effects: the editor's effect picker (its preview is a still
// picture under reduced motion), the console's switch, and a big screen
// and a phone showing an effect, with reduced motion (a still picture) and
// without (caught while it moves, also an earthquake when voting closes).
async function effectChecks(browser, op, srv, ctxOpts) {
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Effects check',
    slides: [
      { type: 'content', title: 'Welcome with confetti', effect: { kind: 'confetti', when: 'loop', phones: true } },
      { type: 'multiple_choice', title: 'Shake when voting closes', options: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }], effect: { kind: 'earthquake', when: 'close', intensity: 'low' } },
    ],
  });
  const ed = await op.newPage();
  await ed.goto(srv.url + '/edit/' + pres.id);
  // The effect is a slide setting: Settings tab, "This slide" section.
  await ed.getByRole('tab', { name: 'Settings' }).click();
  await ed.waitForSelector('.fx-ed[open] .prev button');
  await ed.locator('.fx-ed .prev button').click();
  await ed.waitForSelector('.fx-stage canvas.fx');
  await check(ed, 'editor: visual effect picker with preview (reduced motion)', { settle: 600 });
  await ed.locator('#slide-item-1').click();
  await ed.waitForSelector('.fx-ed input[type=radio][value=close]:checked');
  await check(ed, 'editor: visual effect when voting closes (motion note)', { settle: 400 });

  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'start' });
  await ed.goto(srv.url + '/present/' + pres.id);
  await ed.waitForSelector('.bigscreen button[aria-describedby=fx-off-hint]');
  await check(ed, 'presenter: visual effects switch', { settle: 400 });

  const still = await browser.newContext(ctxOpts);
  await still.addCookies(await op.cookies());
  const scr = await still.newPage();
  await scr.goto(srv.url + '/screen/' + pres.id);
  await scr.waitForSelector('.stage canvas.fx');
  await check(scr, 'screen: visual effect as a still picture (reduced motion)', { settle: 800 });
  const moving = await browser.newContext({ ...ctxOpts, reducedMotion: 'no-preference' });
  await moving.addCookies(await op.cookies());
  const mv = await moving.newPage();
  await mv.goto(srv.url + '/screen/' + pres.id);
  await mv.waitForSelector('.stage canvas.fx');
  await check(mv, 'screen: visual effect in motion', { settle: 1200 });
  const pctx = await browser.newContext({ ...ctxOpts, reducedMotion: 'no-preference', viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const ph = await pctx.newPage();
  await ph.goto(srv.url + '/j/' + pres.code);
  await ph.waitForSelector('canvas.fx.phone');
  await check(ph, 'participant: visual effect on the phone', { settle: 1000 });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'next' });
  await mv.waitForSelector('.stage canvas.fx', { state: 'detached' });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'lock' });
  await check(mv, 'screen: earthquake when voting closes', { settle: 300 });
  await ed.locator('.bigscreen button[aria-describedby=fx-off-hint]').click();
  await ed.waitForSelector('.bigscreen button[aria-describedby=fx-off-hint][aria-pressed=true]');
  await check(ed, 'presenter: visual effects turned off', { settle: 400 });
  for (const c of [still, moving, pctx]) await c.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'stop' });
  await ed.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

// Version history: the editor's Versions dialog with automatic and named
// versions, the read-only preview of a version, the comparison with the
// current deck, the restore confirmation and the editor after a restore.
async function versionChecks(browser, op, srv, ctxOpts) {
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Versioned deck',
    slides: [
      { type: 'content', title: 'Welcome', body: 'Agenda for today' },
      { type: 'multiple_choice', title: 'Pick a day', options: [{ label: 'Monday' }, { label: 'Friday' }] },
      { type: 'word_cloud', title: 'One word for the week' },
    ],
  });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/versions`, { name: 'Before the review' });
  const cur = await api(op, srv.url, 'GET', `/api/v1/presentations/${pres.id}`);
  cur.title = 'Versioned deck (reviewed)';
  cur.slides = [cur.slides[2], { ...cur.slides[1], title: 'Pick a better day' }, { type: 'content', title: 'Thanks' }];
  await api(op, srv.url, 'PUT', `/api/v1/presentations/${pres.id}`, cur);
  const ed = await op.newPage();
  await ed.goto(srv.url + '/edit/' + pres.id);
  await ed.waitForSelector('.slides li');
  await ed.getByRole('button', { name: 'Versions', exact: true }).click();
  await ed.waitForSelector('dialog[open] .versions li');
  await check(ed, 'editor: version history', { settle: 500 });
  const named = ed.locator('dialog[open] .versions li', { hasText: 'Before the review' });
  await named.getByRole('button', { name: /^View/ }).click();
  await ed.waitForSelector('dialog[open] .vstage');
  await check(ed, 'editor: version preview', { settle: 600 });
  await named.getByRole('button', { name: /^Compare/ }).click();
  await ed.waitForSelector('dialog[open] ul.diff');
  await check(ed, 'editor: version comparison', { settle: 400 });
  await named.getByRole('button', { name: /^Restore/ }).click();
  await ed.waitForSelector('#ask-msg');
  await check(ed, 'editor: restore version confirmation', { settle: 400 });
  await ed.locator('button[form=ask-form]').click();
  await ed.waitForSelector('dialog[open] .versions', { state: 'detached' });
  await ed.waitForSelector('.status.saved');
  await check(ed, 'editor: after restoring a version', { settle: 400 });
  await ed.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

// More visual effects (v1.2): the picker's categories with a picture per
// effect (one radio group, moved with the arrow keys), the colour and wind
// options, a title effect, the console's "Play effect now" control in its
// states, an effect played on demand on the big screen and on a phone, and
// a storm as a still picture.
async function fx2Checks(browser, op, srv, ctxOpts) {
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'More effects check',
    settings: { reactions: true },
    slides: [
      { type: 'content', title: 'Petals in the wind', effect: { kind: 'petals', wind: 'right', palette: 'warm', phones: true } },
      { type: 'content', title: 'A typed title', effect: { kind: 'typewriter' } },
      { type: 'content', title: 'A storm', effect: { kind: 'lightning', when: 'loop' } },
    ],
  });
  const ed = await op.newPage();
  await ed.goto(srv.url + '/edit/' + pres.id);
  await ed.getByRole('tab', { name: 'Settings' }).click();
  await ed.waitForSelector('.fx-ed [role=radiogroup] .cat');
  await ed.waitForSelector('.fx-ed input[name$=-wind][value=right]:checked');
  await check(ed, 'editor: effect categories with colours and wind', { settle: 400 });
  // Arrow keys move through the effects like any radio group.
  await ed.locator('.fx-ed input[name$=-kind][value=petals]').focus();
  await ed.keyboard.press('ArrowRight');
  await ed.waitForSelector('.fx-ed input[name$=-kind][value=bubbles]:checked');
  await check(ed, 'editor: effect chosen with the keyboard', { settle: 300 });
  await ed.locator('#slide-item-1').click();
  await ed.waitForSelector('.fx-ed input[name$=-kind][value=typewriter]:checked');
  await check(ed, 'editor: title effect (typewriter)', { settle: 300 });
  await ed.close();

  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'start' });
  const con = await op.newPage();
  await con.goto(srv.url + '/present/' + pres.id);
  await con.waitForSelector('.playfx button:not([disabled])');
  await check(con, 'presenter: play effect now', { settle: 300 });
  const moving = await browser.newContext({ ...ctxOpts, reducedMotion: 'no-preference' });
  await moving.addCookies(await op.cookies());
  const scr = await moving.newPage();
  await scr.goto(srv.url + '/screen/' + pres.id);
  await scr.waitForSelector('.stage canvas.fx');
  const pctx = await browser.newContext({ ...ctxOpts, reducedMotion: 'no-preference', viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const ph = await pctx.newPage();
  await ph.goto(srv.url + '/j/' + pres.code);
  await ph.waitForSelector('canvas.fx.phone');
  await con.locator('.playfx select').selectOption('emoji');
  await con.locator('.playfx button').click();
  await con.waitForFunction(() => document.querySelector('.playfx [role=status]')?.textContent?.trim());
  await check(con, 'presenter: effect played now (announced)', { settle: 300 });
  await check(scr, 'screen: emoji rain played on demand', { settle: 1200 });
  await check(ph, 'participant: effect played on demand', { settle: 1000 });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'next' });
  await scr.waitForSelector('.frame.fx-title');
  await check(scr, 'screen: typewriter title', { settle: 300 });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'next' });
  const still = await browser.newContext(ctxOpts);
  await still.addCookies(await op.cookies());
  const ss = await still.newPage();
  await ss.goto(srv.url + '/screen/' + pres.id);
  await ss.waitForSelector('.stage canvas.fx');
  await check(ss, 'screen: storm as a still picture (reduced motion)', { settle: 800 });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'effects_off' });
  await con.waitForSelector('.playfx button[disabled]');
  await check(con, 'presenter: play effect now while effects are off', { settle: 300 });
  for (const c of [moving, pctx, still]) await c.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'stop' });
  await con.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

// Start screen agenda (v1.2 logo): a new agenda item stays in the editor
// after the autosave (it used to vanish and the next text went into the
// item above), and a long agenda next to the join code and the countdown
// fits on the big screen (it used to be cut off, hiding the join code).
async function logoChecks(browser, op, srv, ctxOpts) {
  const agenda = Array.from({ length: 12 }, (_, i) => `Agenda point ${i + 1}${i % 3 ? ': a longer description of this part' : ''}`);
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Agenda and logo',
    slides: [
      { type: 'start', title: 'Welcome to our long workshop day', body: 'We start at nine.\nCoffee is in the hall.', agenda: agenda.slice(0, 1), timer: 300 },
      { type: 'content', title: 'Introductions' },
      { type: 'end', title: 'Thank you!', contact: 'Ann Example' },
    ],
  });
  const ed = await op.newPage();
  ed.on('pageerror', (e) => console.log('   page error:', e.message));
  await ed.goto(srv.url + '/edit/' + pres.id);
  await ed.getByRole('button', { name: 'Add agenda item' }).click();
  await ed.waitForSelector('.status.saved', { timeout: 10000 }).catch(() => {});
  await ed.waitForTimeout(1500);
  const rows = await ed.locator('[id^=agenda-]').evaluateAll((l) => l.map((e) => e.value));
  if (rows.length !== 2 || rows[1] !== '') throw new Error('the new agenda item vanished after the autosave: ' + JSON.stringify(rows));
  if ((await ed.evaluate(() => document.activeElement?.id)) !== 'agenda-1') throw new Error('the new agenda item did not get the focus');
  await ed.keyboard.type('Group ');
  await ed.waitForTimeout(1500);
  await ed.keyboard.type('work');
  await ed.waitForTimeout(1500);
  const saved = (await api(op, srv.url, 'GET', `/api/v1/presentations/${pres.id}`)).slides[0].agenda;
  if (JSON.stringify(saved) !== JSON.stringify([agenda[0], 'Group work'])) throw new Error('agenda saved wrong: ' + JSON.stringify(saved));
  await check(ed, 'editor: new agenda item after the autosave', { settle: 300 });
  const cur = await api(op, srv.url, 'GET', `/api/v1/presentations/${pres.id}`);
  cur.slides[0].agenda = agenda;
  await api(op, srv.url, 'PUT', `/api/v1/presentations/${pres.id}`, cur);
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'start' });
  const sp = await op.newPage();
  await sp.setViewportSize({ width: 1280, height: 720 });
  await sp.goto(srv.url + '/screen/' + pres.id);
  await sp.waitForSelector('.special.start .agenda li');
  await sp.waitForSelector('.gate', { timeout: 3000 }).then(() => sp.click('.gate button:not(.primary)')).catch(() => {});
  await sp.waitForTimeout(800);
  const inside = await sp.evaluate(() => {
    const box = document.querySelector('.special.start').getBoundingClientRect();
    const within = (el) => { const r = el.getBoundingClientRect(); return r.top >= box.top - 1 && r.bottom <= box.bottom + 1; };
    return within(document.querySelector('.agenda li:last-child')) && within(document.querySelector('.special .join')) && within(document.querySelector('.special .starting'));
  });
  if (!inside) throw new Error('the long agenda, the join code or the countdown does not fit on the start screen');
  await check(sp, 'screen: start screen with a long agenda', { settle: 300 });
  await sp.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'stop' });
  await ed.close();
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);

  // Logo placement: the Logo section of the presentation settings (place
  // grid, size, opacity, plate, remove white background and its "nothing
  // found" message), the slide's "hide the logo" override, the big screen
  // with the logo top left on a white plate (clear of the join bar and the
  // title) and on a slide that hides it, and the phone's top bar.
  const media = await api(op, srv.url, 'POST', '/api/v1/media', null, PNG, 'image/png');
  const lp = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Logo placement',
    settings: { logo: media.url, show_join_bar: true, logo_style: { position: 'top_left', size: 'large', plate: 'white', plate_opacity: 80, opacity: 90 } },
    slides: [
      { type: 'multiple_choice', title: 'Which day suits you best?', options: [{ id: 'a', label: 'Monday' }, { id: 'b', label: 'Friday' }], timer: 60 },
      { type: 'content', title: 'A full-screen picture', hide_logo: true },
    ],
  });
  const le = await op.newPage();
  le.on('pageerror', (e) => console.log('   page error:', e.message));
  await le.goto(srv.url + '/edit/' + lp.id);
  await le.getByRole('tab', { name: 'Settings' }).click();
  await le.waitForSelector('.logo-set .places');
  await le.getByRole('radio', { name: 'Bottom centre' }).check();
  await le.getByRole('button', { name: 'Remove white background' }).focus();
  await le.keyboard.press('Enter');
  await le.waitForSelector('.logo-set [role=status]:has-text("nothing was changed")');
  await check(le, 'editor: logo place, size and plate', { settle: 600 });
  await le.locator('.slides li', { hasText: 'A full-screen picture' }).click();
  await le.getByRole('button', { name: /^Use presentation setting\s*: Logo$/ }).waitFor();
  await check(le, 'editor: logo hidden on this slide', { settle: 400 });
  await le.getByRole('button', { name: /^Use presentation setting\s*: Logo$/ }).click();
  await le.getByRole('button', { name: /^Override for this slide\s*: Logo$/ }).waitFor();
  await le.close();
  // Back to the top left for the big screen.
  const lcur = await api(op, srv.url, 'GET', `/api/v1/presentations/${lp.id}`);
  lcur.settings.logo_style.position = 'top_left';
  lcur.slides[1].hide_logo = true;
  await api(op, srv.url, 'PUT', `/api/v1/presentations/${lp.id}`, lcur);
  await api(op, srv.url, 'POST', `/api/v1/presentations/${lp.id}/live`, { action: 'start' });
  const ls = await op.newPage();
  await ls.setViewportSize({ width: 1280, height: 720 });
  await ls.goto(srv.url + '/screen/' + lp.id);
  await ls.waitForSelector('.stage .logo img');
  await ls.waitForTimeout(800);
  const clear = await ls.evaluate(() => {
    const r = (sel) => document.querySelector(sel)?.getBoundingClientRect();
    const a = r('.stage .logo');
    const apart = (b) => !b || a.bottom <= b.top || a.top >= b.bottom || a.right <= b.left || a.left >= b.right;
    return apart(r('.joinbar')) && apart(r('.head')) && a.top >= r('.joinbar').bottom;
  });
  if (!clear) throw new Error('the logo overlaps the join bar or the title');
  await check(ls, 'screen: logo top left on a plate', { settle: 300 });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${lp.id}/live`, { action: 'goto', index: 1 });
  await ls.waitForSelector('.stage .logo', { state: 'detached' });
  await ls.close();
  const lctx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const lph = await lctx.newPage();
  await lph.goto(srv.url + '/j/' + lp.code);
  if (await lph.locator('dialog[open]').count()) await lph.keyboard.press('Escape');
  await lph.waitForSelector('.phead .plate.plated img');
  await check(lph, 'participant: logo on a plate in the top bar', { settle: 600 });
  await lctx.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${lp.id}/live`, { action: 'stop' });
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${lp.id}`);

  // Start and end screens kept off phones: the editor's two check boxes,
  // then the phone's plain waiting and thank-you screens, which must not
  // show the start screen's agenda or the end screen's contact.
  const cp = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Calm phones',
    slides: [
      { type: 'start', title: 'Welcome to the workshop', agenda: ['Hidden agenda item'] },
      { type: 'multiple_choice', title: 'Ready?', options: [{ id: 'a', label: 'Yes' }, { id: 'b', label: 'No' }] },
      { type: 'end', title: 'See you soon', contact: 'hidden-contact@example.org' },
    ],
  });
  const ce = await op.newPage();
  ce.on('pageerror', (e) => console.log('   page error:', e.message));
  await ce.goto(srv.url + '/edit/' + cp.id);
  await ce.getByRole('tab', { name: 'Settings' }).click();
  for (const name of ['Show the start screen on phones too', 'Show the end screen on phones too']) {
    const box = ce.getByRole('checkbox', { name });
    await box.uncheck();
    if (await box.isChecked()) throw new Error(name + ' stays checked');
  }
  await check(ce, 'editor: start and end screens kept off phones', { settle: 400 });
  for (let i = 0; i < 40; i++) {
    const cur = await api(op, srv.url, 'GET', `/api/v1/presentations/${cp.id}`);
    if (cur.settings.hide_start_on_phones && cur.settings.hide_end_on_phones) break;
    if (i === 39) throw new Error('the phone settings were not saved');
    await ce.waitForTimeout(250);
  }
  await ce.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${cp.id}/live`, { action: 'start' });
  const cctx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const cph = await cctx.newPage();
  await cph.goto(srv.url + '/j/' + cp.code);
  if (await cph.locator('dialog[open]').count()) await cph.keyboard.press('Escape');
  await cph.waitForSelector('[data-calm=start]');
  if (await cph.getByText('Hidden agenda item').count()) throw new Error('the phone shows the hidden start screen');
  await check(cph, 'participant: plain waiting screen instead of the start screen', { settle: 400 });
  await api(op, srv.url, 'POST', `/api/v1/presentations/${cp.id}/live`, { action: 'goto', index: 2 });
  await cph.waitForSelector('[data-calm=end]');
  if (await cph.getByText('hidden-contact@example.org').count()) throw new Error('the phone shows the hidden end screen');
  await check(cph, 'participant: plain thank-you instead of the end screen', { settle: 400 });
  await cctx.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${cp.id}/live`, { action: 'stop' });
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${cp.id}`);
}

// The quiz generator: the dashboard's tile opens the wizard; each step (the
// source, the AI form and its error, the question bank's choices, the
// preview with a swapped question, the common options), the text source
// with its live errors and the CSV example, creating the quiz, the
// editor's "Generate quiz", which adds the questions after the current
// slide, and the AI source shown disabled for a presentation that opted
// out. Also the wizard at 320 px, where nothing may scroll sideways.
async function quizgenChecks(browser, op, srv, ctxOpts) {
  const step = (page, s) => page.waitForSelector(`dialog[open] [data-quizgen-step="${s}"]`);
  const dlg = (page) => page.locator('dialog[open]');
  const button = (page, name) => dlg(page).getByRole('button', { name, exact: true });
  const wide = (page) => page.evaluate(() => [...document.querySelectorAll('dialog[open], dialog[open] .qg, dialog[open] .qg *')].filter((e) => e.scrollWidth > e.clientWidth + 1 && getComputedStyle(e).overflowX === 'visible' && e.tagName !== 'PRE').map((e) => e.tagName + '.' + e.className));
  const ctx = await browser.newContext(ctxOpts);
  const login = await ctx.request.post(srv.url + '/api/v1/auth/login', { headers: { Origin: srv.url }, data: { email: srv.email, password: srv.password } });
  if (!login.ok()) throw new Error('quizgen: sign-in failed ' + login.status());
  await api(ctx, srv.url, 'PUT', '/api/v1/auth/tour', { done: true });
  const page = await ctx.newPage();
  page.on('pageerror', (e) => console.log('   page error:', e.message));
  await quietSignIn(page, ctx, srv);
  await page.goto(srv.url + '/dashboard');
  await page.click('.create [data-quizgen-open]');
  await step(page, 'source');
  await check(page, 'quiz generator: source step', { settle: 400 });
  // The AI source: its form, and the message when the provider cannot be
  // reached (the check server's provider is not running).
  await dlg(page).locator('input[name=quizgen-source][value=ai]').check();
  await button(page, 'Continue').click();
  await step(page, 'questions');
  await check(page, 'quiz generator: AI topic and text', { settle: 300 });
  await dlg(page).getByLabel('Topic', { exact: true }).fill('The Nordic countries');
  await button(page, 'Generate questions').click();
  await page.waitForSelector('dialog[open] .qg > .error-text[role=alert]', { timeout: 30000 });
  await check(page, 'quiz generator: AI not reachable', { settle: 300 });
  await button(page, 'Back').click();
  await step(page, 'source');
  await dlg(page).locator('input[name=quizgen-source][value=bank]').check();
  // The question bank: topics come from the bank even without starter content.
  await button(page, 'Continue').click();
  await step(page, 'questions');
  await page.waitForSelector('dialog[open] .topics input[type=checkbox]');
  await check(page, 'quiz generator: question bank choices', { settle: 300 });
  await button(page, 'Generate questions').click();
  await step(page, 'preview');
  if ((await page.evaluate(() => document.activeElement?.tagName)) !== 'H3') throw new Error('quizgen: focus did not move to the preview heading');
  await check(page, 'quiz generator: preview', { settle: 400 });
  const firstTitle = () => dlg(page).locator('.preview > li').first().locator('input').first().inputValue();
  const before = await firstTitle();
  await dlg(page).locator('.preview > li').first().getByRole('button', { name: /^Swap/ }).click();
  await page.waitForFunction((b) => document.querySelector('dialog[open] .preview > li input')?.value !== b, before);
  await check(page, 'quiz generator: preview after a swap', { settle: 300 });
  await button(page, 'Continue').click();
  await step(page, 'finish');
  await check(page, 'quiz generator: common options', { settle: 300 });
  // Back to the start, for the text source.
  for (const s of ['preview', 'questions', 'source']) {
    await button(page, 'Back').click();
    await step(page, s);
  }
  await dlg(page).locator('input[name=quizgen-source][value=text]').check();
  await button(page, 'Continue').click();
  await step(page, 'questions');
  await dlg(page).locator('textarea').fill('Q: What is 2 + 2?\n* 4\n- 5\n\nQ: No right answer\n- a\n- b\n\nstray line');
  await page.waitForSelector('dialog[open] #qg-live .issues li');
  await check(page, 'quiz generator: text with errors', { settle: 300 });
  await dlg(page).locator('input[name=quizgen-format][value=csv]').check();
  await button(page, 'Use the example').click();
  await check(page, 'quiz generator: CSV example', { settle: 300 });
  await button(page, 'Generate questions').click();
  await step(page, 'preview');
  await button(page, 'Continue').click();
  await step(page, 'finish');
  await button(page, 'Create quiz').click();
  await page.waitForURL(/\/edit\//);
  const id = page.url().split('/edit/')[1].split(/[?#]/)[0];
  const created = await api(ctx, srv.url, 'GET', `/api/v1/presentations/${id}`);
  if (!created.slides.some((s) => s.type === 'quiz')) throw new Error('quizgen: the created quiz has no questions');
  // The editor: add more questions after the current slide.
  await page.waitForSelector('.editor [data-quizgen-open], [data-quizgen-open]');
  await page.click('[data-quizgen-open]');
  await step(page, 'source');
  await check(page, 'quiz generator: from the editor', { settle: 300 });
  await dlg(page).locator('input[name=quizgen-source][value=text]').check();
  await button(page, 'Continue').click();
  await step(page, 'questions');
  await dlg(page).locator('textarea').fill('Capital of Finland? | Helsinki | Turku | Tampere\nThe sun is a star. | True | False');
  await button(page, 'Generate questions').click();
  await step(page, 'preview');
  await button(page, 'Continue').click();
  await step(page, 'finish');
  await button(page, 'Add after this slide').click();
  await page.waitForSelector('dialog[open] [data-quizgen-step]', { state: 'detached' });
  await page.waitForFunction(async ([u, i, n]) => (await (await fetch(`${u}/api/v1/presentations/${i}`)).json()).slides.length > n, [srv.url, id, created.slides.length], { timeout: 15000 });
  await check(page, 'quiz generator: questions added in the editor', { settle: 400 });
  await api(ctx, srv.url, 'DELETE', `/api/v1/presentations/${id}`);
  // A presentation that opted out of AI: the AI source is shown disabled, with the reason.
  const optOut = await api(ctx, srv.url, 'POST', '/api/v1/presentations/import', { title: 'No AI here', settings: { ai_opt_out: true }, slides: [{ type: 'content', title: 'Hello' }] });
  await page.goto(srv.url + '/edit/' + optOut.id);
  await page.waitForSelector('[data-quizgen-open]');
  await page.click('[data-quizgen-open]');
  await step(page, 'source');
  const aiInput = dlg(page).locator('input[name=quizgen-source][value=ai]');
  if (!(await aiInput.isDisabled()) || (await aiInput.getAttribute('aria-describedby')) !== 'qg-ai-why' || !(await page.locator('dialog[open] #qg-ai-why').isVisible())) {
    throw new Error('quizgen: the AI source is not shown as disabled with its reason');
  }
  await check(page, 'quiz generator: AI disabled for the presentation', { settle: 300 });
  await page.keyboard.press('Escape');
  await api(ctx, srv.url, 'DELETE', `/api/v1/presentations/${optOut.id}`);
  await ctx.close();
  // 320 px: the source step and the preview reflow.
  const small = await browser.newContext({ ...ctxOpts, viewport: { width: 320, height: 640 } });
  await small.request.post(srv.url + '/api/v1/auth/login', { headers: { Origin: srv.url }, data: { email: srv.email, password: srv.password } });
  const sp = await small.newPage();
  await quietSignIn(sp, small, srv);
  await sp.goto(srv.url + '/dashboard');
  await sp.click('.create [data-quizgen-open]');
  await step(sp, 'source');
  await dlg(sp).locator('input[name=quizgen-source][value=text]').check();
  await button(sp, 'Continue').click();
  await step(sp, 'questions');
  await dlg(sp).locator('textarea').fill('A rather long question about the sea? | Pacific | Atlantic | Indian\nQ: Bad\n- a');
  await sp.waitForSelector('dialog[open] #qg-live .issues li');
  await check(sp, 'quiz generator (320 px): text step', { settle: 300 });
  let w = await wide(sp);
  if (w.length) throw new Error('quizgen (320 px): the text step scrolls sideways: ' + w.join(', '));
  await button(sp, 'Generate questions').click();
  await step(sp, 'preview');
  await check(sp, 'quiz generator (320 px): preview', { settle: 300 });
  w = await wide(sp);
  if (w.length) throw new Error('quizgen (320 px): the preview scrolls sideways: ' + w.join(', '));
  await small.close();
}

// Co-hosts: the share dialog's co-host capabilities (for a new co-host
// and for one already added), the co-host's dashboard entry, the co-host
// console (replies to moderate, the Q&A, slide control, "Ask follow-up")
// on a laptop and a tablet, and the presenter console's co-host line (who
// is co-hosting, what they did).
async function cohostChecks(browser, op, srv, ctxOpts) {
  const email = `co.host.${Date.now()}@example.org`;
  const password = 'a co-host passphrase';
  await api(op, srv.url, 'POST', '/api/v1/admin/users', { email, name: 'Cora Host', role: 'presenter', password });
  const p = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Co-hosted town hall',
    settings: { qa_enabled: true, qa_moderation: true, text_moderation: true },
    slides: [
      { type: 'open_text', title: 'What should we change next term?' },
      { type: 'qa', title: 'Questions for the panel' },
      { type: 'word_cloud', title: 'One word for the week' },
    ],
  });
  // Share from the dashboard: choosing "co-host" shows the capabilities.
  const dash = await op.newPage();
  dash.on('pageerror', (e) => console.log('   page error:', e.message));
  await dash.goto(srv.url + '/dashboard');
  await dash.locator('.pcard', { hasText: 'Co-hosted town hall' }).locator('button[aria-label^="Share:"]').click();
  const shareInput = dash.locator('dialog[open] input[role=combobox]');
  await shareInput.waitFor();
  await dash.locator('dialog[open] form.add select').selectOption('co-host');
  await dash.waitForSelector('dialog[open] fieldset.caps');
  await check(dash, 'share dialog: co-host capabilities', { settle: 300 });
  await shareInput.fill(email);
  await dash.locator('dialog[open] form.add button[type=submit]').click();
  await dash.waitForSelector('dialog[open] fieldset.grantcaps');
  await check(dash, 'share dialog: a co-host with capabilities', { settle: 300 });
  await dash.locator('dialog[open] fieldset.grantcaps input[type=checkbox]').last().check();
  await dash.waitForFunction(() => /changed/i.test(document.querySelector('dialog[open]')?.textContent ?? ''), null, { timeout: 5000 }).catch(() => {});
  await dash.keyboard.press('Escape');
  await dash.close();

  const live = (body) => api(op, srv.url, 'POST', `/api/v1/presentations/${p.id}/live`, body);
  await live({ action: 'start' });
  Object.assign(p, await api(op, srv.url, 'GET', `/api/v1/presentations/${p.id}`));
  const say = async (path, body) => {
    const j = await fetch(srv.url + '/api/v1/join', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code: p.code }) }).then((r) => r.json());
    await fetch(`${srv.url}/api/v1/live/${p.code}/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Participant': j.token }, body: JSON.stringify(body) });
  };
  for (const text of ['More breaks', 'Shorter meetings', 'A quiet room for focused work', 'Fewer slides, more discussion']) await say('respond', { slide_id: p.slides[0].id, answer: { text } });
  for (const text of ['Will the new timetable apply to part-time staff?', 'When do we hear about the budget?']) await say('questions', { text, anonymous: true });

  // The co-host signs in and opens the console from the dashboard.
  const ctx = await browser.newContext(ctxOpts);
  await ctx.request.post(srv.url + '/api/v1/auth/login', { headers: { Origin: srv.url }, data: { email, password } });
  await api(ctx, srv.url, 'PUT', '/api/v1/auth/tour', { done: true });
  const co = await ctx.newPage();
  co.on('pageerror', (e) => console.log('   page error:', e.message));
  await quietSignIn(co, ctx, srv);
  await co.goto(srv.url + '/dashboard');
  await co.getByRole('button', { name: 'Shared with me' }).click();
  await co.waitForSelector(`a[href="/cohost/${p.id}"]`);
  await check(co, 'dashboard: shared with you as co-host', { settle: 400 });
  await co.click(`a[href="/cohost/${p.id}"]`);
  await co.waitForSelector('.pane .wall, .pane li');
  await check(co, 'co-host console: replies to moderate', { settle: 600 });
  await co.locator('.pane button[aria-label="Show"]').first().click();
  await co.locator('.pane button[aria-label="Show"]').first().click();
  await co.getByRole('button', { name: 'Ask follow-up' }).click();
  await co.waitForSelector('dialog[open]');
  await check(co, 'co-host console: ask follow-up', { settle: 400 });
  await co.keyboard.press('Escape');
  await co.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
  await co.locator('.controls').getByRole('button', { name: 'Next' }).click();
  await co.waitForSelector('[aria-current=step] >> text=Questions for the panel');
  await check(co, 'co-host console: Q&A and slides', { settle: 600 });
  await co.setViewportSize({ width: 820, height: 1180 });
  await check(co, 'co-host console (tablet)', { settle: 500 });

  // The presenter sees who is co-hosting and what they did.
  const con = await op.newPage();
  con.on('pageerror', (e) => console.log('   page error:', e.message));
  await con.goto(srv.url + '/present/' + p.id);
  await con.waitForSelector('.cohostbar .latest');
  await check(con, 'presenter: co-hosts and their activity', { settle: 500 });
  await con.locator('.cohostbar summary').click();
  await con.waitForSelector('.cohostbar details[open] li');
  await check(con, 'presenter: earlier co-host activity', { settle: 300 });
  await con.close();
  await ctx.close();
  await live({ action: 'stop' });
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${p.id}`);
}

// Background pictures and picture tools: the picture library's
// Backgrounds tab with the live preview of the slide (big screen and
// phone), the picture tools for the presentation background (preview,
// contrast, overlay) and for a slide picture (crop box, numeric fields),
// a big screen showing a slide with a transformed background, and a phone
// with a transformed slide picture.
async function bgChecks(browser, op, srv, ctxOpts) {
  await api(op, srv.url, 'PUT', '/api/v1/auth/tour', { done: true });
  const art = await (await op.request.get(srv.url + '/art/bg/thumb/moose-at-a-misty-nordic-lake.webp')).status();
  if (art !== 200) throw new Error('background thumbnail: ' + art);
  const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
    title: 'Backgrounds check',
    settings: { background: 'bg:moose-at-a-misty-nordic-lake', background_fx: { zoom: 1.4, x: 0.3, brightness: -10 } },
    slides: [
      {
        type: 'content',
        title: 'Welcome to the lake',
        body: 'A transformed background and picture',
        background: 'bg:golden-swedish-cinnamon-buns',
        background_fx: { rotate: 8, flip_h: true, crop: { x: 0.1, y: 0.1, w: 0.7, h: 0.7, aspect: '16:9' }, saturate: -40, blur: 2, tint: '#203060', tint_opacity: 0.25 },
        image: 'clipart:sauna',
        image_alt: 'A sauna',
        image_fx: { rotate: -90, flip_v: true, crop: { x: 0, y: 0.1, w: 1, h: 0.8 } },
      },
      { type: 'multiple_choice', title: 'Coffee or tea?', options: [{ id: 'a', label: 'Coffee' }, { id: 'b', label: 'Tea' }] },
    ],
  });
  const ed = await op.newPage();
  await quietSignIn(ed, op, srv);
  await ed.goto(srv.url + '/edit/' + pres.id);
  await ed.waitForSelector('.slides li');
  await ed.getByRole('tab', { name: 'Design' }).click();
  await ed.waitForSelector('.bgf');
  // With the keyboard, as the design panel scrolls under the sticky editor bar.
  await ed.getByRole('button', { name: /^Choose a background\s*:\s*Background image$/ }).first().focus();
  await ed.keyboard.press('Enter');
  await ed.waitForSelector('dialog[open] .grid.photos .opt img.ph');
  await check(ed, 'picture library: Backgrounds tab', { settle: 600 });
  await ed.locator('dialog[open] .grid.photos .opt').nth(3).click();
  await ed.waitForSelector('dialog[open] [data-art-stage] .pv-phone .stage');
  await check(ed, 'picture library: background preview on the big screen and a phone', { settle: 800 });
  await ed.keyboard.press('Escape');
  await ed.waitForSelector('dialog[open]', { state: 'detached' });
  await ed.locator('.bgf [data-fx-open]').first().focus();
  await ed.keyboard.press('Enter');
  await ed.waitForSelector('dialog[open] [data-picture-editor] [data-contrast]');
  await check(ed, 'picture tools: presentation background with preview and contrast', { settle: 800 });
  await ed.getByRole('radio', { name: 'Choose the strength' }).check();
  await ed.locator('dialog[open] .cropbox .box').focus();
  await ed.keyboard.press('ArrowRight');
  await check(ed, 'picture tools: custom overlay and the crop box', { settle: 500 });
  await ed.locator('dialog[open] [data-fx-apply]').click();
  await ed.waitForSelector('dialog[open]', { state: 'detached' });
  await ed.getByRole('tab', { name: 'Content' }).click();
  await ed.locator('.imgrow [data-fx-open]').focus();
  await ed.keyboard.press('Enter');
  await ed.waitForSelector('dialog[open] [data-picture-editor] .cropbox');
  await check(ed, 'picture tools: slide picture', { settle: 800 });
  await ed.keyboard.press('Escape');
  await ed.close();

  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'start' });
  const sctx = await browser.newContext(ctxOpts);
  await sctx.addCookies(await op.cookies());
  const scr = await sctx.newPage();
  await quietSignIn(scr, op, srv);
  await scr.goto(srv.url + '/screen/' + pres.id);
  await scr.waitForSelector('.stage [data-bg-layer] .win:not([style*="hidden"])');
  await scr.waitForSelector('.stage .fxpic.img .win:not([style*="hidden"])');
  await check(scr, 'screen: slide with a transformed background and picture', { settle: 800 });
  const pctx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
  const ph = await pctx.newPage();
  await ph.goto(srv.url + '/j/' + pres.code);
  await ph.waitForSelector('.fxpic.qimg .win:not([style*="hidden"])');
  await check(ph, 'participant: transformed slide picture', { settle: 600 });
  for (const c of [sctx, pctx]) await c.close();
  await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'stop' });
  await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
}

async function main() {
  const srv = await startServer();
  const browser = await chromium.launch();
  let failed = false;
  try {
    const themes = process.env.A11Y_THEME === 'dark' ? ['light', 'dark'] : ['light'];
    for (const theme of themes) {
      console.log(`\n== ${theme} theme`);
      const ctxOpts = { bypassCSP: true, reducedMotion: 'reduce', colorScheme: theme, viewport: { width: 1280, height: 900 } };
      const op = await browser.newContext(ctxOpts);
      const page = await op.newPage();
      page.on('pageerror', (e) => console.log('   page error:', e.message));

      await page.goto(srv.url + '/');
      await page.waitForSelector('#code');
      await check(page, 'join (home)');
      // Join with QR code: the headless browser has no camera, so the
      // dialog shows its error state with the typed-code fallback.
      await page.click('main button.scan');
      await page.waitForSelector('dialog[open] #scan-code');
      await page.waitForSelector('dialog[open] .error-text', { timeout: 8000 }).catch(() => {});
      await check(page, 'join: QR code scanner dialog (no camera)', { settle: 400 });
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
      await page.fill('#code', '1');
      await page.press('#code', 'Enter');
      await check(page, 'join (invalid code error)');

      // Sign in the way a presenter does from Google Drive's "Open with"
      // while signed out: the login page keeps the address with its query
      // and returns there afterwards.
      const driveOpen = '/import/google?state=' + encodeURIComponent(JSON.stringify({ ids: ['abcdefghijklmnopqrstuvwxyz'], action: 'open' }));
      await page.goto(srv.url + driveOpen);
      await page.waitForURL(/\/login\?next=/);
      if (new URL(page.url()).searchParams.get('next') !== driveOpen) throw new Error('login page lost the return address: ' + page.url());
      await page.waitForSelector('input[type=email], input[type=password]');
      await check(page, 'login');
      await page.fill('input[type=email]', srv.email);
      await page.fill('input[type=password]', srv.password);
      await page.press('input[type=password]', 'Enter');
      await page.waitForURL(/\/import\/google/);
      // The welcome tour is checked on its own (tourChecks); it would
      // cover the dashboard in every other check.
      await api(op, srv.url, 'PUT', '/api/v1/auth/tour', { done: true });
      // So is the notice after signing in (signInChecks).
      await quietSignIn(page, op, srv);
      await page.waitForSelector('main .card button.primary');
      await check(page, 'google import: open with after sign-in', { settle: 600 });
      await page.goto(srv.url + '/dashboard');
      await page.waitForSelector('main');

      const media = await api(op, srv.url, 'POST', '/api/v1/media', null, PNG);
      const clip = await api(op, srv.url, 'POST', '/api/v1/media/video', null, MP4, 'video/mp4');
      const pres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', deck(media.url, clip.url));
      // An organisation template, so the gallery tab has content.
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/publish`, { category: 'survey', description: 'Checked by the accessibility run' });
      // Content catalogue: an approved organisation question, one in
      // review and a personal quiz set, so lists, review and stats render.
      const slideId = (title) => pres.slides.find((s) => s.title === title).id;
      const approved = await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/catalogue`, { slide_ids: [slideId('What is 2 + 2?')], scope: 'org', tags: ['maths'], difficulty: 1, topic: 'Arithmetic', submit: true });
      await api(op, srv.url, 'POST', `/api/v1/catalogue/${approved.id}/status`, { action: 'approve' });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/catalogue`, { slide_ids: [slideId('The sun is a star.')], scope: 'org', tags: ['space'], submit: true });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/catalogue`, { kind: 'quiz', title: 'Mixed quiz', slide_ids: [slideId('Capital of Norway?'), slideId('Order the numbers')] });

      await page.goto(srv.url + '/dashboard');
      await page.waitForSelector('.pcard');
      await check(page, 'dashboard');
      for (const [tile, name] of [
        [3, 'dashboard: slides → questions dialog'],
        [5, 'dashboard: import dialog'],
        [2, 'dashboard: templates dialog'],
      ]) {
        await page.click(`.create .tile:nth-child(${tile})`);
        await page.waitForSelector('dialog[open]');
        await check(page, name);
        if (tile === 2) {
          await page.getByRole('button', { name: /Organisation/ }).click();
          await page.waitForSelector('dialog[open] .item');
          await check(page, 'dashboard: organisation templates');
          // Filters: all sources, the filter panel open, one purpose and one
          // content chip pressed, a sort order.
          await page.getByRole('button', { name: /^All$/ }).click();
          const panel = page.locator('dialog[open] details.filters');
          if (!(await panel.evaluate((d) => d.open))) await panel.locator('summary').click();
          await panel.locator('fieldset.facet').nth(0).locator('button.chip').first().click();
          await panel.locator('fieldset.facet').nth(1).locator('button.chip').first().click();
          await page.locator('dialog[open] .sort select').selectOption('shortest');
          await page.waitForSelector('dialog[open] .count:not(:empty)');
          await check(page, 'dashboard: templates dialog with filters');
        }
        await page.keyboard.press('Escape');
        await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
      }
      // Import from Google Slides: signed in with Google (configured here),
      // then the "Present in Plenum" fallback of a server without it.
      for (const configured of [true, false]) {
        if (!configured) {
          await page.route('**/api/v1/info', async (route) => {
            const r = await route.fetch();
            const j = await r.json();
            j.integrations = { ...(j.integrations || {}), google_import: false };
            await route.fulfill({ response: r, json: j });
          });
          await page.reload();
          await page.waitForSelector('.pcard');
        }
        await page.click('.create .tile:nth-child(5)');
        await page.waitForSelector('dialog[open]');
        await page.locator('dialog[open] input[name=import-format][value=google]').check();
        await page.fill('#google-link', 'https://docs.google.com/presentation/d/abcdefghijklmnopqrstuvwxyz/edit');
        await check(page, `dashboard: import from Google Slides (${configured ? 'configured' : 'not configured'})`);
        await page.keyboard.press('Escape');
        await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
      }
      await page.unroute('**/api/v1/info');
      await page.reload();
      await page.waitForSelector('.pcard');
      // The page Google returns to: no import pending, consent refused, a
      // code the server does not accept, and Google Drive's "Open with".
      for (const [query, name] of [
        ['', 'nothing to import'],
        ['?state=abcdefghijklmnopqrstuvwx&error=access_denied', 'cancelled'],
        ['?state=abcdefghijklmnopqrstuvwx&code=4/not-a-code', 'failed'],
        ['?state=' + encodeURIComponent(JSON.stringify({ ids: ['abcdefghijklmnopqrstuvwxyz'], action: 'open' })), 'open with'],
      ]) {
        await page.goto(srv.url + '/import/google' + query);
        await page.waitForSelector('main .card p');
        await check(page, `google import: ${name}`, { settle: 600 });
      }
      await page.goto(srv.url + '/dashboard');
      await page.waitForSelector('.pcard');

      // Questions such as "Delete presentation?" use the app's own dialog,
      // never the browser's unthemed confirm(); focus starts on Cancel for
      // destructive actions and Escape keeps the presentation.
      const native = [];
      page.on('dialog', (d) => { native.push(d.message()); d.dismiss().catch(() => {}); });
      await page.locator('.pcard button[aria-label^="Delete:"]').first().click();
      await page.waitForSelector('dialog[open] #ask-title');
      if (native.length) throw new Error('browser dialog shown: ' + native.join(' | '));
      const focused = await page.evaluate(() => document.activeElement?.textContent?.trim());
      if (focused !== 'Cancel') throw new Error('confirm dialog: focus is on ' + JSON.stringify(focused) + ', not Cancel');
      await check(page, 'dashboard: delete confirmation dialog');
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open]', { state: 'detached' });
      await page.waitForSelector('.pcard');

      // Sharing with "@name": the autocomplete list is open with an option
      // highlighted, then several names at once give per-name results
      // (one ambiguous with a choice, one unknown address).
      for (const [email, name] of [['ada.lovelace@example.org', 'Ada Lovelace'], ['adam.berg@example.org', 'Adam Berg'], ['bo.berg@example.org', 'Bo Berg']]) {
        await api(op, srv.url, 'POST', '/api/v1/admin/users', { email, name, role: 'presenter', password: 'a colleague passphrase' }).catch(() => {});
      }
      await page.locator('.pcard button[aria-label^="Share:"]').first().click();
      const shareInput = page.locator('dialog[open] input[role=combobox]');
      await shareInput.waitFor();
      await shareInput.pressSequentially('@ada');
      await page.waitForSelector('dialog[open] [role=listbox] [role=option]');
      await shareInput.press('ArrowDown');
      await check(page, 'dashboard: share dialog, @name suggestions open');
      await shareInput.press('Escape');
      await shareInput.fill('@ada @berg nobody@example.org');
      await page.locator('dialog[open] form.add button[type=submit]').click();
      await page.waitForSelector('dialog[open] .results .choices button');
      await check(page, 'dashboard: share dialog, results for several @names');
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});

      await page.goto(srv.url + '/edit/' + pres.id);
      await page.waitForSelector('main');
      await check(page, 'editor', { settle: 800 });
      for (const label of [
        'Which day suits you?', 'Sign up', 'What is 2 + 2?', 'Which picture do you like?', 'How warm is it?', 'Watch this',
        'Coffee break now?', 'Would you recommend us?', 'Complete the sentence', 'Sort the food', 'Vertical words', 'The sun is a star.',
        'Capital of Norway?', 'Order the numbers', 'How many legs has a spider?', 'Match the capitals', 'Mammal or bird?', 'Explain photosynthesis',
        'Match the pictures', 'Where is the corner?', 'Prioritise the work', 'Our SWOT', 'How many people came?', 'Guess the share in %', 'How confident are you with fractions?',
        'Most and least important', 'Which matters more?', 'Capital of Denmark?',
      ]) {
        const item = page.getByText(label, { exact: true }).first();
        if (await item.count()) {
          await item.click().catch(() => {});
          await check(page, `editor: ${label}`);
        }
      }

      // The picture library: icons with a selected item (size, colour,
      // contrast and alt text), then the other tabs.
      await page.getByRole('button', { name: /^From library\s*:\s*Image$/ }).first().click();
      await page.waitForSelector('dialog[open] [role=listbox] [role=option]');
      await check(page, 'editor: picture library (icons)');
      await page.locator('dialog[open] [role=option]').first().click();
      await page.locator('dialog[open] input[type=radio][value=muted]').check();
      await check(page, 'editor: picture library with a selected icon');
      await page.getByRole('tab', { name: 'Clipart' }).click();
      await page.waitForSelector('dialog[open] [role=option]');
      await check(page, 'editor: picture library (clipart)');
      // Animations (with a playing preview and Play again), avatars and
      // the lazily loaded emoji.
      await page.getByRole('tab', { name: 'Animations' }).click();
      await page.waitForSelector('dialog[open] [role=option]');
      await page.locator('dialog[open] [role=option]').first().click();
      await check(page, 'editor: picture library (animations, selected)', { settle: 600 });
      await page.getByRole('tab', { name: 'Avatars' }).click();
      await page.waitForSelector('dialog[open] [role=option]');
      await page.locator('dialog[open] [role=option]').first().click();
      await check(page, 'editor: picture library (avatars, selected)');
      await page.getByRole('tab', { name: 'Emoji' }).click();
      await page.waitForSelector('dialog[open] [role=option] .emo');
      await check(page, 'editor: picture library (emoji)');
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});

      // A second editor (another tab) makes the presence list appear.
      const other = await op.newPage();
      await other.goto(srv.url + '/edit/' + pres.id);
      await page.waitForSelector('details.presence', { timeout: 10000 });
      await page.click('details.presence summary');
      await check(page, 'editor: people in the presentation');
      await other.close();
      await page.getByRole('button', { name: 'Publish as template' }).click();
      await page.waitForSelector('dialog[open]');
      await check(page, 'editor: publish as template dialog');
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});

      // Content catalogue in the editor: insert panel (with a preview) and
      // the save dialog.
      await page.getByRole('button', { name: 'From catalogue' }).click();
      await page.waitForSelector('dialog[open] .results .item');
      await check(page, 'editor: catalogue panel');
      await page.locator('dialog[open] .results .item .open').first().click();
      await page.waitForSelector('dialog[open] .preview');
      await page.locator('dialog[open] .results .item input[type=checkbox]').first().check();
      await check(page, 'editor: catalogue panel with preview and selection');
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
      await page.getByRole('button', { name: 'Save to catalogue' }).click();
      await page.waitForSelector('dialog[open] #cat-save-form');
      await check(page, 'editor: save to catalogue dialog');
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
      await page.getByRole('tab', { name: 'Settings' }).click();
      await page.waitForSelector('fieldset.draw');
      await check(page, 'editor: settings with random questions');
      await page.getByRole('tab', { name: 'Content' }).click();

      // The catalogue page: list, details with review and statistics,
      // the import dialog.
      // The list loads once and then stays put (it used to reload itself
      // every 250 ms because the load effect read its own result).
      let listLoads = 0;
      const countLoads = (r) => { if (/\/api\/v1\/catalogue\?/.test(r.url())) listLoads++; };
      page.on('request', countLoads);
      await page.goto(srv.url + '/catalogue');
      await page.waitForSelector('.results .item');
      await page.waitForTimeout(1500);
      page.off('request', countLoads);
      if (listLoads > 2) throw new Error(`catalogue list loaded ${listLoads} times without any change`);
      // CI runs this setup once per theme on the same server, so the dark
      // pass sees each catalogue item twice; either copy will do.
      await check(page, 'catalogue', { settle: 600 });
      // The starter content is added in the background when the server
      // starts and can finish after the items above were submitted, so
      // the list order is not fixed: search for each item instead.
      const findItem = async (title) => {
        await page.locator('.filters input[type=search]').first().fill(title);
        await page.locator('.results .item .open', { hasText: title }).first().waitFor();
      };
      await findItem('The sun is a star.');
      await page.locator('.results .item .open', { hasText: 'The sun is a star.' }).first().click();
      await page.waitForSelector('.review textarea');
      await check(page, 'catalogue: item in review');
      await findItem('What is 2 + 2?');
      await page.locator('.results .item .open', { hasText: 'What is 2 + 2?' }).first().click();
      await page.getByRole('button', { name: 'Show statistics' }).click();
      await page.waitForSelector('.stats dl');
      await check(page, 'catalogue: details and statistics');
      await page.getByRole('button', { name: 'Edit details' }).click();
      await page.waitForSelector('dialog[open] #cat-edit-form');
      await check(page, 'catalogue: edit details dialog');
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
      await page.locator('.head').getByRole('button', { name: 'Import' }).click();
      await page.waitForSelector('dialog[open] #cat-import-form');
      await check(page, 'catalogue: import dialog');
      await page.keyboard.press('Escape');
      // Starter content: the question bank in every language, linked as
      // translations (the details list the other language versions).
      await api(op, srv.url, 'POST', '/api/v1/catalogue/starter', {});
      await page.goto(srv.url + '/catalogue');
      await page.waitForSelector('#cat-starter');
      await page.fill('#cat-q', 'superpower');
      await page.locator('.results .item .open', { hasText: 'Which superpower would you pick?' }).first().click();
      await page.waitForSelector('.meta dd.langs button');
      await check(page, 'catalogue: starter content and language versions', { settle: 600 });
      await page.goto(srv.url + '/edit/' + pres.id);
      await page.waitForSelector('main');

      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'start' });
      await page.goto(srv.url + '/present/' + pres.id);
      await page.waitForSelector('main');
      await check(page, 'presenter', { settle: 800 });

      // Integrations: the embed link dialog, the embeddable big screen, the
      // add-in/app pages that do not need a vendor host, and "Present in
      // Plenum".
      await page.locator('header button', { hasText: 'Embed link' }).click();
      await page.waitForSelector('dialog[open] #embed-url');
      await check(page, 'presenter: embed link dialog');
      await page.locator('dialog[open] button[aria-label="Close"]').first().click();
      await page.waitForSelector('dialog[open]', { state: 'detached' });
      // "Use in…": every tab, with steps, links, downloads and the QR code.
      await page.locator('header button', { hasText: 'Use in…' }).click();
      await page.waitForSelector('dialog[open] #usein-panel');
      for (const [tab, name] of [['powerpoint', 'PowerPoint'], ['google-slides', 'Google Slides'], ['teams', 'Teams'], ['zoom', 'Zoom']]) {
        await page.click(`#usein-tab-${tab}`);
        await page.waitForSelector(`#usein-tab-${tab}[aria-selected=true]`);
        await check(page, `presenter: use in ${name}`, { settle: 600 });
      }
      await page.locator('dialog[open] button[aria-label="Close"]').first().click();
      await page.waitForSelector('dialog[open]', { state: 'detached' });
      // Session code: the change-code dialog (with a validation error) and
      // the big-screen join QR, in the console preview and on the screen.
      await page.locator('header button', { hasText: 'Change code' }).click();
      await page.waitForSelector('dialog[open] input.codein');
      await check(page, 'presenter: change code dialog');
      await page.fill('dialog[open] input.codein', 'A1');
      await page.locator('dialog[open] button[type=submit]').click();
      await page.waitForSelector('dialog[open] #jc-err');
      await check(page, 'presenter: change code dialog (error)');
      await page.locator('dialog[open] button[aria-label="Close"]').first().click();
      await page.waitForSelector('dialog[open]', { state: 'detached' });
      await page.locator('header button', { hasText: 'Show QR' }).click();
      await page.waitForSelector('.stage-box .qr-overlay');
      await check(page, 'presenter: join QR shown', { settle: 600 });
      const qrScreen = await op.newPage();
      await qrScreen.goto(srv.url + '/screen/' + pres.id);
      await qrScreen.waitForSelector('.qr-overlay img');
      await check(qrScreen, 'screen: join QR overlay', { settle: 600 });
      // The presenter enlarges the join QR code on the big screen (this window only).
      await qrScreen.locator('.qr-overlay button.qz-open').click();
      await qrScreen.waitForSelector('dialog.qz[open]');
      await check(qrScreen, 'screen: enlarged join QR', { settle: 400 });
      await qrScreen.keyboard.press('Escape');
      await qrScreen.waitForSelector('dialog.qz', { state: 'detached' });
      await qrScreen.close();
      await page.locator('header button', { hasText: 'Show QR' }).click();
      await page.waitForSelector('.stage-box .qr-overlay', { state: 'detached' });
      // The code in the header: clicking it shows the join code and QR on
      // the big screen (a toggle); the link button copies the code, with a
      // confirmation, and a selected read-only field when copying is blocked.
      await page.locator('header button.code').click();
      await page.waitForSelector('header button.code[aria-pressed="true"]');
      await page.waitForSelector('.stage-box .qr-overlay');
      await check(page, 'presenter: code shown on screen', { settle: 600 });
      await page.locator('header button.code').click();
      await page.waitForSelector('.stage-box .qr-overlay', { state: 'detached' });
      await page.evaluate(() => Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText: () => Promise.resolve() } }));
      await page.getByRole('button', { name: 'Copy join code', exact: true }).click();
      await page.waitForSelector('.toast[role=status]:has-text("Join code copied")');
      await check(page, 'presenter: code copied', { settle: 300 });
      await page.evaluate(() => Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined }));
      await page.getByRole('button', { name: 'Copy join link', exact: true }).click();
      await page.waitForSelector('#manual-copy');
      await check(page, 'presenter: copy blocked, text selected', { settle: 300 });
      await page.locator('.manualcopy button').click();
      await page.waitForSelector('#manual-copy', { state: 'detached' });
      const embed = await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/embed`, {});
      const framed = await op.newPage();
      await framed.goto(embed.url);
      await framed.waitForSelector('.embed-root');
      await check(framed, 'embed (big screen)', { settle: 800 });
      for (const [name, path] of [['integration: Zoom app setup', '/integrations/zoom/index.html'], ['integration: PowerPoint add-in setup', '/integrations/powerpoint/content.html']]) {
        await framed.goto(srv.url + path);
        await framed.waitForSelector('main:not([hidden])', { timeout: 15000 }).catch(() => {});
        await check(framed, name);
      }
      const ppt = srv.url + '/integrations/powerpoint/content.html';
      const expired = embed.token.replace(/\.[A-Za-z0-9_-]+$/, (sig) => '.' + (sig[1] === 'A' ? 'B' : 'A') + sig.slice(2));
      for (const [name, token, route] of [
        ['link expired', expired, null],
        ['server unreachable', embed.token, (r) => r.abort('connectionrefused')],
        ['presentation not running', embed.token, (r) => r.fulfill({ json: { state: { active: false } } })],
      ]) {
        await framed.goto(ppt);
        await framed.evaluate((t) => localStorage.setItem('plenum:ppt:embed', JSON.stringify(t)), token);
        if (route) await framed.route('**/api/v1/embed', route);
        await framed.reload();
        await framed.waitForSelector(name === 'presentation not running' ? '#banner:not([hidden])' : '#notice:not([hidden])', { timeout: 15000 });
        await check(framed, `integration: PowerPoint add-in (${name})`);
        if (route) await framed.unroute('**/api/v1/embed');
      }
      await framed.evaluate(() => localStorage.removeItem('plenum:ppt:embed'));
      await framed.goto(srv.url + '/present-from?url=' + encodeURIComponent('https://docs.google.com/presentation/d/abcdefghijkl/edit'));
      await framed.waitForSelector('main');
      await check(framed, 'present in Plenum');
      await framed.close();

      const participant = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const phone = await participant.newPage();
      phone.on('pageerror', (e) => console.log('   page error:', e.message));
      await phone.goto(srv.url + '/j/' + pres.code);
      await phone.waitForSelector('main');
      await check(phone, 'participant: joined (nickname dialog)', { settle: 1000 });
      const nick = phone.locator('[role=dialog][aria-modal=true]');
      if (await nick.count()) {
        await nick.locator('input').first().fill('Ada');
        await nick.locator('button.primary').first().click();
        await phone.waitForSelector('[role=dialog][aria-modal=true]', { state: 'detached' }).catch(() => {});
      }
      const screen = await op.newPage();
      await screen.goto(srv.url + '/screen/' + pres.id);
      await screen.waitForSelector('.screen-root');
      const created = await api(op, srv.url, 'GET', `/api/v1/presentations/${pres.id}`);
      for (let i = 0; i < created.slides.length; i++) {
        const s = created.slides[i];
        await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'goto', index: i });
        await phone.waitForTimeout(700);
        const kind = s.type === 'quiz' ? `quiz:${s.quiz_kind || ''}` : s.type;
        await check(phone, `participant: ${kind} — ${s.title || '(untitled)'}`);
        const submit = () => phone.locator('main button.primary.xl').first().click();
        const eachGroup = async (pick) => {
          const groups = phone.locator('main fieldset');
          for (let g = 0; g < (await groups.count()); g++) await groups.nth(g).locator('label.target').nth(pick(g)).click();
        };
        // Answer a few types to also check the "answered" and results states.
        const answer = {
          yes_no: async () => phone.locator('main button.choice').first().click(),
          nps: async () => {
            await phone.locator('main label.val').nth(9).click();
            await submit();
          },
          fill_blanks: async () => {
            const blanks = phone.locator('main input.blank');
            for (let b = 0; b < (await blanks.count()); b++) await blanks.nth(b).fill('tea');
            await submit();
          },
          categorize: async () => {
            await eachGroup(() => 0);
            await submit();
          },
          'quiz:': async () => {
            const conf = phone.locator('main .conf input[type=radio]');
            if (await conf.count()) {
              await conf.nth(2).check();
              await check(phone, 'participant: quiz with confidence (rated)');
            }
            await phone.locator('main button.choice').nth(1).click();
          },
          matrix: async () => {
            await phone.locator('main .matrix summary').click();
            const sliders = phone.locator('main .matrix details input[type=range]');
            await sliders.first().focus();
            await phone.keyboard.press('ArrowRight');
            await sliders.nth(1).focus();
            await phone.keyboard.press('ArrowRight');
            await check(phone, `participant: matrix — sliders open (${s.title})`);
            await phone.locator('main .matrix button.primary').click();
          },
          quadrant_notes: async () => {
            await phone.locator('main .areas label').first().click();
            await phone.locator('main textarea').fill('Friendly team');
            await phone.locator('main button[type=submit]').click();
          },
          prediction: async () => {
            if (s.format === 'number') {
              await phone.locator('main input.big-input').fill('35');
              await phone.locator('main button[type=submit]').first().click();
            } else {
              await phone.locator('main button.choice').first().click();
            }
          },
          before_after: async () => phone.locator('main button.val').nth(1).click(),
          best_worst: async () => {
            for (let r = 0; r < 2; r++) {
              await phone.locator('main button.mark.best').first().click();
              await phone.locator('main button.mark.worst').last().click();
              if (r === 0) {
                await check(phone, 'participant: best_worst (round picked)');
                await phone.locator('main .bw .row button.primary').click();
              }
            }
            await phone.locator('main .bw .row button.primary').click();
          },
          crossword: async () => {
            const input = phone.locator('main .cw input').first();
            await input.fill('oslo');
            await input.press('Enter');
            await phone.waitForTimeout(800);
            await phone.locator('main .cw input').nth(1).fill('stokholm');
            await phone.locator('main .cw input').nth(1).press('Enter');
          },
          word_search: async () => {
            // Keyboard: mark the first letter, move, try a line, then the typed alternative.
            const cell = phone.locator('main .ws [role=gridcell]').first();
            await cell.focus();
            await phone.keyboard.press('Enter');
            await phone.keyboard.press('ArrowRight');
            await check(phone, 'participant: word_search with a first letter marked');
            await phone.keyboard.press('Enter');
            await phone.locator('main .ws details summary').click();
            await phone.locator('main .ws details input').first().fill('kiwi');
            await phone.locator('main .ws details input[type=number]').first().fill('1');
            await phone.locator('main .ws details input[type=number]').last().fill('1');
            await phone.locator('main .ws details button[type=submit]').click();
          },
          sudoku: async () => {
            // Keyboard on empty cells (givens take no input and disable the
            // pad): a digit, then pencil marks; then the number pad.
            const empty = phone.locator('main .sd [role=gridcell]:not(.given)');
            await empty.nth(0).click();
            await phone.keyboard.press('1');
            await empty.nth(1).click();
            await phone.keyboard.press('p');
            await phone.keyboard.press('2');
            await phone.keyboard.press('3');
            await check(phone, 'participant: sudoku with a digit and pencil marks');
            await phone.keyboard.press('p');
            await empty.nth(2).click();
            await phone.locator('main .sd .pad button.digit:not([disabled])').first().click();
          },
          nonogram: async () => {
            // Keyboard: fill, move, mark empty; then a tap in X mode and an error check.
            const cell = phone.locator('main .ng [role=gridcell][tabindex="0"]');
            await cell.focus();
            await phone.keyboard.press('Space');
            await phone.keyboard.press('ArrowRight');
            await phone.keyboard.press('x');
            await check(phone, 'participant: nonogram with a filled and a marked cell');
            await phone.locator('main .ng .tools button').nth(1).click();
            await phone.locator('main .ng [role=gridcell]').nth(12).click();
            await phone.locator('main .ng .tools button', { hasText: /\(3/ }).click();
            await check(phone, 'participant: nonogram error check dialog');
            await phone.locator('dialog button.primary, [role=dialog] button.primary, [role=alertdialog] button.primary').first().click();
            await phone.waitForTimeout(800);
            await check(phone, 'participant: nonogram after an error check');
          },
          jigsaw: async () => {
            // Keyboard: pick a piece, move, swap, turn; then a tap swap.
            const piece = phone.locator('main .jg .piece').first();
            await piece.focus();
            await phone.keyboard.press('Enter');
            await phone.keyboard.press('ArrowRight');
            await check(phone, 'participant: jigsaw with a piece picked');
            await phone.keyboard.press('Enter');
            await phone.keyboard.press('r');
            await phone.locator('main .jg .tools input[type=checkbox]').check();
            await phone.locator('main .jg .piece').nth(4).click();
            await phone.locator('main .jg .piece').nth(8).click();
          },
          bingo: async () => {
            await phone.locator('main .card button.sq').first().click();
            await phone.locator('main .card button.sq').nth(1).focus();
            await phone.keyboard.press('Enter');
          },
          pairwise: async () => {
            for (let r = 0; r < 3; r++) {
              await phone.locator('main button.side').first().click();
              await phone.waitForTimeout(350);
            }
            await phone.locator('main .pw button.primary').click();
          },
          'quiz:true_false': async () => phone.locator('main button.choice').first().click(),
          'quiz:type_answer': async () => {
            await phone.locator('#ans').fill('Olso');
            await submit();
          },
          'quiz:graded': async () => {
            await phone.locator('#ans').fill('Plants make sugar from light');
            await submit();
          },
          'quiz:order': submit,
          // The pin quiz by keyboard only: add a pin, move it, confirm.
          'quiz:pin': async () => {
            await phone.locator('main .pinput .row button').first().click();
            const pin = phone.locator('main .pinput button.pin').first();
            await pin.focus();
            await phone.keyboard.press('ArrowRight');
            await phone.keyboard.press('ArrowDown');
            await check(phone, 'participant: quiz:pin with a pin placed (not sent)');
            await submit();
          },
          'quiz:number': async () => {
            await phone.locator('#num-in').fill('7');
            await submit();
          },
          'quiz:match': async () => {
            await eachGroup((g) => g);
            await submit();
          },
          'quiz:categorize': async () => {
            await eachGroup(() => 0);
            await submit();
          },
          multiple_choice: async () => phone.locator('main button.choice').first().click(),
          image_choice: async () => phone.locator('main button.pic').first().click(),
          slider: async () => {
            await phone.locator('main input[type=range]').first().focus();
            await phone.keyboard.press('ArrowRight');
            await phone.locator('main button[type=submit]').first().click();
          },
          word_cloud: async () => {
            await phone.locator('main input[type=text], main input:not([type])').first().fill('crisp');
            await phone.locator('main button[type=submit]').first().click();
          },
          open_text: async () => {
            await phone.locator('main textarea').first().fill('More breaks, please');
            await phone.locator('main button[type=submit]').first().click();
          },
          qa: async () => {
            await phone.locator('main textarea, main input[type=text]').first().fill('When is lunch?');
            await phone.locator('main button[type=submit]').first().click();
          },
        }[kind];
        if (answer && !(s.type === 'multiple_choice' && s.multi_select)) {
          try {
            await answer();
            await check(phone, `participant: ${kind} answered`, { settle: 1200 });
          } catch (e) {
            console.log(`   could not answer ${kind}: ${e.message.split('\n')[0]}`);
          }
        }
        if (s.quiz_kind === 'graded') {
          // The presenter's grading queue, then a manual grade with a comment.
          await page.waitForTimeout(800);
          await check(page, 'presenter: grading queue');
          const item = page.locator('.gq li').first();
          if (await item.count()) {
            await item.locator('label.pick').nth(1).click();
            await item.locator('input:not([type=radio]):not([type=number])').fill('Good start, mention chlorophyll.');
            await item.locator('button.primary').click();
          }
        }
        if (s.type === 'prediction') {
          await check(screen, `screen: prediction (${s.format || 'choice'}) predicting`);
          await check(page, `presenter: prediction (${s.format || 'choice'})`);
          await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'reveal' });
          await phone.waitForTimeout(1200);
          await check(phone, `participant: prediction (${s.format || 'choice'}) revealed, reflect`);
          await check(screen, `screen: prediction (${s.format || 'choice'}) revealed`);
          try {
            await phone.locator('main textarea').fill('I guessed too low.');
            await phone.locator('main button[type=submit]').click();
            await check(phone, 'participant: prediction reflection sent', { settle: 1200 });
          } catch (e) {
            console.log(`   could not reflect: ${e.message.split('\n')[0]}`);
          }
        } else if (s.type === 'before_after') {
          await check(screen, 'screen: before_after (before)');
          await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'phase', status: 'after' });
          await phone.waitForTimeout(1200);
          await check(phone, 'participant: before_after (after phase)');
          await phone.locator('main button.val').nth(3).click().catch(() => {});
          await check(phone, 'participant: before_after (after answered)', { settle: 1200 });
          await check(screen, 'screen: before_after (after)');
          await check(page, 'presenter: before_after (after)');
        } else if (s.type === 'crossword') {
          await check(screen, 'screen: crossword (one word solved)');
          await check(page, 'presenter: crossword');
          await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'puzzle_reveal', status: 'on' });
          await phone.waitForTimeout(1200);
          await check(phone, 'participant: crossword revealed');
          await check(screen, 'screen: crossword revealed');
        } else if (s.type === 'word_search') {
          await check(screen, 'screen: word_search');
          await check(page, 'presenter: word_search');
          await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'puzzle_reveal', status: 'on' });
          await phone.waitForTimeout(1200);
          await check(phone, 'participant: word_search revealed');
          await check(screen, 'screen: word_search revealed');
        } else if (s.type === 'sudoku') {
          await check(screen, 'screen: sudoku');
          await check(page, 'presenter: sudoku');
          await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'puzzle_reveal', status: 'on' });
          await phone.waitForTimeout(1200);
          await check(phone, 'participant: sudoku revealed');
          await check(screen, 'screen: sudoku revealed');
        } else if (s.type === 'nonogram') {
          await check(screen, 'screen: nonogram');
          await check(page, 'presenter: nonogram');
          await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'puzzle_reveal', status: 'on' });
          await phone.waitForTimeout(1200);
          await check(phone, 'participant: nonogram revealed');
          await check(screen, 'screen: nonogram revealed');
        } else if (s.type === 'jigsaw') {
          await check(screen, 'screen: jigsaw');
          await check(page, 'presenter: jigsaw');
          await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'puzzle_reveal', status: 'on' });
          await phone.waitForTimeout(1200);
          await check(phone, 'participant: jigsaw revealed');
          await check(screen, 'screen: jigsaw revealed');
        } else if (s.type === 'bingo') {
          await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'bingo_call' });
          await phone.waitForTimeout(1200);
          await check(phone, 'participant: bingo with a called term');
          await check(screen, 'screen: bingo (heat and called term)');
          await check(page, 'presenter: bingo call controls');
        } else if (['matrix', 'quadrant_notes', 'best_worst', 'pairwise'].includes(s.type)) {
          await check(screen, `screen: ${s.type}`);
          await check(page, `presenter: ${s.type}`);
        } else if (s.type === 'quiz') {
          await check(screen, `screen: ${kind}${s.confidence ? ' (confidence)' : ''}`);
          // After the reveal: correct answers, the explanation and the verdict.
          await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'reveal' });
          await phone.waitForTimeout(2600);
          await check(phone, `participant: ${kind} revealed`, { settle: 400 });
          await check(screen, `screen: ${kind} revealed`);
        } else if (['multiple_choice', 'image_choice', 'slider', 'word_cloud', 'scale', 'qa', 'yes_no', 'nps', 'fill_blanks', 'categorize'].includes(s.type) || s.video) {
          await check(screen, `screen: ${s.type}${s.cloud_layout ? ` (${s.cloud_layout})` : ''}`);
        }
      }
      // Answer receipt states on the phone: waiting (offline) and sent
      // (accepted, not yet saved); "saved" is checked above.
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'goto', index: created.slides.findIndex((x) => x.type === 'multiple_choice' && !x.multi_select) });
      await phone.waitForTimeout(700);
      try {
        await participant.setOffline(true);
        const change = phone.locator('main .confirm button').first();
        if (await change.count()) await change.click();
        await phone.locator('main button.choice').last().click();
        await phone.waitForSelector('[data-receipt=waiting]', { timeout: 5000 });
        await check(phone, 'participant: answer waiting for connection (offline)', { settle: 600 });
        await phone.route('**/respond', (route) => route.fulfill({ status: 202, contentType: 'application/json', body: JSON.stringify({ slide_id: 'x', round: 0, remaining: 0, durability: 'durable', saved: false }) }));
        await participant.setOffline(false);
        await phone.evaluate(() => window.dispatchEvent(new Event('online')));
        await phone.waitForSelector('[data-receipt=sent]', { timeout: 10000 });
        await check(phone, 'participant: answer sent, not yet saved', { settle: 600 });
        await phone.unroute('**/respond');
      } catch (e) {
        console.log(`   receipt states: ${e.message.split('\n')[0]}`);
        throw e;
      }
      // Zoom: the console's zoom controls, the big screen zoomed by the
      // presenter (200 %) and on its own (hover controls, + key), and the
      // participant view at 200 % text size on a 320 px phone (no
      // horizontal scrolling, WCAG 1.4.10) and on a wide 1440 px screen.
      await page.locator('.bigscreen button[aria-label="Zoom in on the big screen"]').click();
      await page.waitForFunction(() => document.querySelector('.bigscreen output')?.textContent?.includes('110'));
      await check(page, 'presenter: big screen zoom 110 %', { include: '.bigscreen' });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/projector`, { scale: 200 });
      await screen.waitForFunction(() => document.querySelector('.screen-root')?.getAttribute('style')?.includes('--ps: 2'));
      await check(screen, 'screen: zoom 200 % from the console', { settle: 600 });
      await screen.mouse.move(200, 200);
      await screen.keyboard.press('+');
      await screen.waitForFunction(() => document.querySelector('.screen-root')?.getAttribute('style')?.includes('--ps: 2.5'));
      await screen.locator('.tools button').first().focus();
      await check(screen, 'screen: own zoom 250 % with zoom controls', { settle: 400 });
      await screen.keyboard.press('0');
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/projector`, { scale: 100 });
      const joinAs = async (ctx, name) => {
        const pg = await ctx.newPage();
        pg.on('pageerror', (e) => console.log('   page error:', e.message));
        await pg.goto(srv.url + '/j/' + pres.code);
        await pg.waitForSelector('main');
        const d = pg.locator('[role=dialog][aria-modal=true]');
        await pg.waitForTimeout(800);
        if (await d.count()) {
          await d.locator('input').first().fill(name);
          await d.locator('button.primary').first().click();
          await pg.waitForSelector('[role=dialog][aria-modal=true]', { state: 'detached' }).catch(() => {});
        }
        return pg;
      };
      const overflow = (pg) => pg.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      const zoomCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 320, height: 640 }, isMobile: true, hasTouch: true });
      const small = await joinAs(zoomCtx, 'Zed');
      await small.locator('button.tsize').click();
      for (let i = 0; i < 5; i++) await small.locator('#tsize-panel button[aria-label="Larger text"]').click();
      await small.waitForFunction(() => document.documentElement.style.getPropertyValue('--pz') === '2');
      await check(small, 'participant: text size 200 % on 320 px (panel open)');
      const wideCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 1440, height: 900 } });
      const wide = await joinAs(wideCtx, 'Wim');
      const zoomTypes = new Set(['image_choice', 'multiple_choice', 'word_cloud', 'scale', 'ranking', 'matrix', 'pin', 'form', 'quiz', 'yes_no', 'categorize', 'qa']);
      let reflowBad = 0;
      for (let i = 0; i < created.slides.length; i++) {
        const s = created.slides[i];
        await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'goto', index: i });
        await small.waitForTimeout(700);
        const kind = s.type === 'quiz' ? `quiz:${s.quiz_kind || ''}` : s.type;
        const over = await overflow(small);
        if (over > 1) {
          reflowBad++;
          console.log(`FAIL participant: ${kind} at 200 % text on 320 px scrolls sideways by ${over}px`);
        }
        if (zoomTypes.has(s.type) && !s.quiz_kind) {
          await check(small, `participant: ${kind} at 200 % text on 320 px`);
          await check(wide, `participant: ${kind} on a wide screen (1440 px)`);
        }
        if (s.type === 'multiple_choice' && !s.multi_select) {
          // Answered, with results on phones: question and results side by side.
          await wide.locator('main button.choice').first().click();
          await wide.waitForSelector('main .phone-results', { timeout: 5000 }).catch(() => {});
          await check(wide, 'participant: answered with results on a wide screen (1440 px)', { settle: 800 });
        }
      }
      if (reflowBad) {
        failed = true;
        results.push({ page: 'participant: reflow at 200 % text', url: small.url(), violations: [{ id: 'reflow', impact: 'serious', help: `${reflowBad} slide(s) scroll sideways`, nodes: [] }] });
      } else console.log('ok   participant: every slide reflows at 200 % text on 320 px');
      await zoomCtx.close();
      await wideCtx.close();
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'goto', index: created.slides.findIndex((x) => x.type === 'multiple_choice' && !x.multi_select) });
      await page.waitForTimeout(600);
      await check(page, 'presenter (last slide)');

      // "Ask follow-up": the dialog, its validation errors, open text, and
      // an insert (without activation, so the current slide stays).
      await page.locator('main button', { hasText: 'Ask follow-up' }).click();
      await page.waitForSelector('dialog[open] form.fu');
      await check(page, 'presenter: ask follow-up dialog');
      const suggestBtn = page.locator('dialog[open] button', { hasText: 'Suggest' });
      if (await suggestBtn.count()) {
        await suggestBtn.click();
        await page.waitForSelector('dialog[open] .sug .note', { timeout: 15000 });
        await check(page, 'presenter: ask follow-up dialog (suggestions)');
        const useBtn = page.locator('dialog[open] .sug .list button').first();
        if (await useBtn.count()) {
          await useBtn.click();
          await check(page, 'presenter: ask follow-up dialog (suggestion used)');
          await page.locator('dialog[open] input[type=text]').first().fill('');
        }
      }
      await page.locator('dialog[open] button[type=submit]').click();
      await page.waitForSelector('dialog[open] [aria-invalid=true]');
      await check(page, 'presenter: ask follow-up dialog (errors)');
      await page.locator('dialog[open] input[type=radio][value=open_text]').check();
      await check(page, 'presenter: ask follow-up dialog (open text)');
      await page.locator('dialog[open] input[type=radio][value=multiple_choice]').check();
      await page.locator('dialog[open] input[type=text]').first().fill('Which session did you like most?');
      await page.locator('dialog[open] ol input[type=text]').nth(0).fill('Morning');
      await page.locator('dialog[open] ol input[type=text]').nth(1).fill('Afternoon');
      await page.locator('dialog[open] label', { hasText: 'Show it now' }).locator('input').uncheck();
      await page.locator('dialog[open] button[type=submit]').click();
      await page.waitForSelector('dialog[open]', { state: 'detached' });
      await check(page, 'presenter: follow-up inserted', { settle: 600 });

      // The phone remote, and its follow-up dialog.
      const rl = await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/remote`, {});
      const remote = await op.newPage();
      await remote.setViewportSize({ width: 412, height: 915 });
      await remote.goto(rl.url);
      await remote.waitForSelector('.rhead');
      await check(remote, 'phone remote', { settle: 600 });
      await remote.locator('button', { hasText: 'Ask follow-up' }).click();
      await remote.waitForSelector('dialog[open] form.fu');
      await check(remote, 'phone remote: ask follow-up dialog');
      await remote.locator('dialog[open] button[aria-label="Close"]').first().click();
      await remote.waitForSelector('dialog[open]', { state: 'detached' });
      await remote.locator('button', { hasText: 'Show join QR here' }).click();
      await remote.waitForSelector('#phone-qr img');
      await check(remote, 'phone remote: join QR on the phone');
      await remote.close();

      // Q&A moderation: a label, an assignment, a public answer and a private
      // note, then the moderator view, its tabs and the speaker view.
      const qa = `/api/v1/presentations/${pres.id}/qa`;
      const label = await api(op, srv.url, 'POST', qa, { action: 'label_create', name: 'Logistics', color: 'teal' });
      const qframe = await api(op, srv.url, 'GET', qa);
      const q0 = qframe.questions[0];
      if (q0) {
        await api(op, srv.url, 'POST', qa, { action: 'labels', target: q0.id, labels: [label.id] });
        await api(op, srv.url, 'POST', qa, { action: 'assign', target: q0.id, assignee: (await api(op, srv.url, 'GET', '/api/v1/auth/me')).user.id });
        await api(op, srv.url, 'POST', qa, { action: 'reply', target: q0.id, body: 'Lunch is at noon.', visibility: 'public', mark_answered: true });
        await api(op, srv.url, 'POST', qa, { action: 'reply', target: q0.id, body: 'Check with catering.', visibility: 'private' });
      }
      await phone.waitForTimeout(800);
      await check(phone, 'participant: Q&A with a published answer', { settle: 800 });
      await check(page, 'presenter: Q&A moderation panel', { settle: 600 });
      await page.goto(srv.url + '/moderate/' + pres.id);
      await page.waitForSelector('[role=tabpanel]');
      await check(page, 'moderator view', { settle: 800 });
      const details = page.locator('[role=tabpanel] details').first();
      if (await details.count()) {
        await details.locator('summary').click();
        await check(page, 'moderator view: follow-up, assignment and labels', { settle: 400 });
      }
      const replyBtn = page.locator('[role=tabpanel] button[aria-controls^=reply-]').first();
      if (await replyBtn.count()) {
        await replyBtn.click();
        await check(page, 'moderator view: reply form', { settle: 400 });
      }
      await page.getByRole('tab', { name: /Follow-up list/ }).click();
      await check(page, 'moderator view: follow-up list', { settle: 500 });
      await page.locator('.more-formats > summary').first().click();
      await check(page, 'moderator view: follow-up export formats', { settle: 300 });
      await page.locator('.more-formats > summary').first().click();
      await page.getByRole('tab', { name: /Labels/ }).click();
      await check(page, 'moderator view: labels', { settle: 500 });
      await page.goto(srv.url + '/speaker/' + pres.id);
      await page.waitForSelector('[role=tabpanel]');
      await check(page, 'speaker view (my questions)', { settle: 800 });
      await participant.close();

      // Q&A opening hours outside the live session, with a published follow-up list.
      const hours = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        ...deck(media.url, clip.url),
        title: 'Questions before the event',
        settings: {
          qa_enabled: true,
          qa_opens_at: new Date(Date.now() - 3600e3).toISOString().replace(/\.\d{3}Z$/, 'Z'),
          qa_closes_at: new Date(Date.now() + 86400e3).toISOString().replace(/\.\d{3}Z$/, 'Z'),
          qa_publish_followup: true,
        },
      });
      const offCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const offPhone = await offCtx.newPage();
      await offPhone.goto(srv.url + '/j/' + hours.code);
      await offPhone.waitForSelector('main');
      await check(offPhone, 'participant: waiting, Q&A open before the event', { settle: 1000 });
      await offPhone.locator('main button.btn.primary.big').first().click();
      await offPhone.locator('main textarea, main input[type=text]').first().fill('Will the slides be shared?');
      await offPhone.locator('main form.ask button[type=submit]').first().click();
      await offPhone.waitForTimeout(800);
      const hq = (await api(op, srv.url, 'GET', `/api/v1/presentations/${hours.id}/qa`)).questions[0];
      if (hq) await api(op, srv.url, 'POST', `/api/v1/presentations/${hours.id}/qa`, { action: 'reply', target: hq.id, body: 'Yes, after the event.', visibility: 'public', mark_answered: true });
      await offPhone.waitForTimeout(1500);
      await check(offPhone, 'participant: Q&A outside the session, answered', { settle: 800 });
      await offCtx.close();
      await api(op, srv.url, 'DELETE', `/api/v1/presentations/${hours.id}`);
      // "Break down by…" needs enough participants per group: twelve more
      // join over the API and answer the day and coffee questions.
      // Re-read the deck: the follow-up checks above inserted a slide, so
      // the positions in `created` are stale.
      const current = await api(op, srv.url, 'GET', `/api/v1/presentations/${pres.id}`);
      const dayIdx = current.slides.findIndex((x) => x.type === 'multiple_choice' && !x.multi_select);
      const coffeeIdx = current.slides.findIndex((x) => x.type === 'yes_no');
      const scaleIdx = current.slides.findIndex((x) => x.type === 'scale');
      const crowd = [];
      for (let i = 0; i < 12; i++) {
        const j = await fetch(srv.url + '/api/v1/join', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code: created.code }) }).then((r) => r.json());
        crowd.push(j.token);
      }
      for (const [idx, answer] of [
        [dayIdx, (i) => ({ choices: [i % 2 ? 'o0' : 'o1'] })],
        [coffeeIdx, (i) => ({ choices: [i % 3 ? 'yes' : 'no'] })],
        [scaleIdx, (i) => ({ scores: { o0: 1 + (i % 5), o1: 3 + (i % 3) } })],
      ]) {
        await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'goto', index: idx });
        for (let i = 0; i < crowd.length; i++) {
          await fetch(`${srv.url}/api/v1/live/${created.code}/respond`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', 'X-Participant': crowd[i] },
            body: JSON.stringify({ slide_id: current.slides[idx].id, answer: answer(i) }),
          });
        }
      }
      // The compact breakdown in the presenter console, then on the big screen.
      const coffeeLabel = `${coffeeIdx + 1}. ${current.slides[coffeeIdx].title}`;
      await page.goto(srv.url + '/present/' + pres.id);
      await page.waitForSelector('.bd.compact select');
      await page.locator('.bd.compact select').nth(1).selectOption({ label: coffeeLabel });
      await page.waitForSelector('.bd.compact table');
      await check(page, 'presenter: breakdown', { settle: 600 });
      await page.locator('.bd.compact').getByRole('button', { name: 'Show on big screen' }).click();
      await screen.waitForSelector('.overlay table', { timeout: 10000 });
      await check(screen, 'screen: breakdown overlay', { settle: 600 });
      await check(page, 'presenter: breakdown on big screen', { settle: 400 });
      await page.locator('.bd.compact').getByRole('button', { name: 'Hide from big screen' }).click();
      // The spread of the answers: the console's own view (a scale and a
      // choice question), then also on the big screen.
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'goto', index: scaleIdx });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'show_results' });
      await page.waitForSelector('.spreadbox');
      if ((await page.locator('.spreadbox figure').count()) === 0) await page.locator('.spreadbox').getByRole('button', { name: 'Show spread' }).click();
      await page.waitForSelector('.spreadbox figure table');
      await check(page, 'presenter: spread of the answers (scale)', { settle: 600 });
      await page.locator('.spreadbox').getByRole('button', { name: 'Spread on the big screen' }).click();
      await screen.waitForSelector('.res figure.spread', { timeout: 10000 });
      await check(screen, 'screen: spread of the answers (scale)', { settle: 600 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'goto', index: coffeeIdx });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'show_results' });
      await screen.waitForSelector('.res figure.spread .ci', { timeout: 10000 });
      await check(screen, 'screen: spread of the answers (choice)', { settle: 600 });
      await page.waitForSelector('.spreadbox figure .ci');
      await check(page, 'presenter: spread of the answers (choice)', { settle: 600 });
      await page.locator('.spreadbox').getByRole('button', { name: 'Spread on the big screen' }).click();

      // Rehearsal mode: the start dialog, the console with its banner and
      // audience controls, the big screen and a real phone (both with the
      // banner), and the summary after "End rehearsal".
      await page.goto(srv.url + '/dashboard');
      await page.getByRole('button', { name: /^Rehearse/ }).first().click();
      await page.waitForSelector('dialog[open] input[type=number]');
      await check(page, 'rehearsal: start dialog', { settle: 400 });
      await page.locator('dialog[open]').getByRole('checkbox', { name: 'Open the big screen too' }).uncheck();
      await page.locator('dialog[open] input[type=number]').fill('40');
      await page.locator('dialog[open]').getByRole('button', { name: 'Start' }).click();
      await page.waitForURL(/\/rehearse\//);
      await page.waitForSelector('.rbar');
      const rid = decodeURIComponent(new URL(page.url()).pathname.split('/')[2]);
      const runBase = '/api/v1/rehearsals/' + encodeURIComponent(rid);
      const runDeck = await api(op, srv.url, 'GET', `/api/v1/presentations/${pres.id}`);
      const runQuiz = runDeck.slides.findIndex((x) => x.type === 'multiple_choice' && !x.multi_select);
      await api(op, srv.url, 'POST', runBase + '/live', { action: 'goto', index: runQuiz });
      await api(op, srv.url, 'POST', runBase + '/live', { action: 'show_results' });
      await check(page, 'rehearsal: presenter console', { settle: 2500 });
      const run = (await api(op, srv.url, 'GET', '/api/v1/rehearsals')).find((r) => r.id === rid);
      const runScreen = await op.newPage();
      await runScreen.goto(srv.url + '/rehearse/' + encodeURIComponent(rid) + '/screen');
      await runScreen.waitForSelector('.rb.screen');
      await check(runScreen, 'rehearsal: big screen', { settle: 800 });
      await runScreen.close();
      const runCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const runPhone = await runCtx.newPage();
      await runPhone.goto(srv.url + '/j/' + run.code);
      await runPhone.waitForSelector('.rb.phone');
      const runNick = runPhone.locator('[role=dialog][aria-modal=true]');
      if (await runNick.count()) {
        await runNick.locator('input').first().fill('Grace');
        await runNick.locator('button.primary').first().click();
        await runPhone.waitForSelector('[role=dialog][aria-modal=true]', { state: 'detached' }).catch(() => {});
      }
      await check(runPhone, 'rehearsal: participant banner', { settle: 800 });
      await runCtx.close();
      await page.getByRole('button', { name: 'Pause audience' }).click();
      await page.waitForSelector('button:has-text("Resume audience")');
      await check(page, 'rehearsal: audience paused', { settle: 400 });
      await page.getByRole('button', { name: 'End rehearsal' }).click();
      await page.waitForSelector('dialog[open] #ask-title');
      await check(page, 'rehearsal: end confirmation', { settle: 300 });
      await page.locator('dialog[open]:has(#ask-title)').getByRole('button', { name: 'End rehearsal' }).click();
      await page.waitForSelector('dialog[open] table');
      if (native.length) throw new Error('browser dialog shown: ' + native.join(' | '));
      await check(page, 'rehearsal: summary', { settle: 400 });
      await page.locator('dialog[open]').getByRole('button', { name: 'Done' }).click();
      await page.waitForURL(/\/dashboard/);

      await page.goto(srv.url + '/results/' + pres.id);
      await page.waitForSelector('main');
      await page.waitForSelector('.bd select');
      await page.locator('.bd select').nth(1).selectOption({ label: coffeeLabel });
      await page.waitForSelector('.bd figure svg');
      await check(page, 'results', { settle: 1000 });
      await page.getByRole('checkbox', { name: 'Show spread' }).check();
      await page.waitForSelector('.list figure.spread table');
      await check(page, 'results: spread of the answers', { settle: 600 });
      await page.getByRole('checkbox', { name: 'Show spread' }).uncheck();
      // "More formats" (Word, RTF, SVG, JPG) next to the downloads.
      await page.locator('.head .more-formats > summary').click();
      await page.waitForSelector('.head .more-formats[open] .menu a');
      await check(page, 'results: more export formats', { settle: 300 });
      await page.locator('.head .more-formats > summary').click();
      await page.locator('.bd').getByRole('radio', { name: 'Column %' }).check();
      await page.locator('.rb').getByRole('checkbox', { name: 'Breakdowns' }).check();
      await page.waitForSelector('.rb .pairs select');
      await check(page, 'results: breakdown (column %) and report builder', { settle: 400 });
      await page.locator('.rb .controls select').selectOption('jpg');
      await page.waitForSelector('#report-images-hint');
      await check(page, 'results: report builder with picture format', { settle: 300 });
      await page.getByRole('button', { name: /Summarise answers/ }).click();
      await page.getByRole('button', { name: /Suggest follow-up questions/ }).click();
      await page.waitForSelector('.ai .result');
      await check(page, 'results (AI panel, fallback)', { settle: 1500 });
      // Result sharing links: the list and the create dialog on the results
      // page, and the recipients' page (live, frozen, revoked, expired,
      // invalid), in all five languages.
      const rlBase = `/api/v1/presentations/${pres.id}/result-links`;
      const rlLive = await api(op, srv.url, 'POST', rlBase, {
        label: 'Board summary', mode: 'live', expires_in_days: 30, sessions: ['latest'],
        questions: true, open_text: true, qa: true, leaderboard: 'anonymous', leaderboard_size: 3, show_code: true,
      });
      const rlFrozen = await api(op, srv.url, 'POST', rlBase, { label: 'Frozen copy', mode: 'frozen', sessions: ['latest'], questions: true });
      const rlGone = await api(op, srv.url, 'POST', rlBase, { label: 'Withdrawn', mode: 'live', sessions: ['latest'], questions: true });
      await api(op, srv.url, 'DELETE', `${rlBase}/${rlGone.link.id}`);
      for (const lng of ['en', 'sv', 'nb', 'da', 'fi']) {
        await page.evaluate((l) => localStorage.setItem('plenum:lang', l), lng);
        await page.goto(srv.url + '/results/' + pres.id);
        await page.waitForSelector('.rs table');
        await check(page, `results: result links list (${lng})`, { settle: 800 });
        await page.locator('.rs .top .btn').click();
        await page.waitForSelector('#rs-label');
        await page.waitForSelector('dialog[open] fieldset input[type=checkbox]');
        await check(page, `results: create result link dialog (${lng})`, { settle: 500 });
        if (lng === 'en') {
          await page.fill('#rs-label', 'From the dialog');
          await page.locator('dialog[open] input[name=rs-lb][value=top]').check();
          await page.locator('dialog[open] button[type=submit]').click();
          await page.waitForSelector('#rs-url');
          await check(page, 'results: result link created (en)', { settle: 400 });
        }
        await page.keyboard.press('Escape');
        await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
        // The recipients' page follows the presentation's language, so each
        // language gets a small presentation of its own with answers.
        const lp = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
          title: `Shared results (${lng})`,
          settings: { language: lng, qa_enabled: true },
          slides: [
            { type: 'multiple_choice', title: 'Which day suits you?', options: [{ id: 'o0', label: 'Monday' }, { id: 'o1', label: 'Friday' }] },
            { type: 'word_cloud', title: 'One word about autumn' },
            { type: 'quiz', title: 'What is 2 + 2?', options: [{ id: 'o0', label: '3' }, { id: 'o1', label: '4' }], correct: ['o1'] },
          ],
        });
        await api(op, srv.url, 'POST', `/api/v1/presentations/${lp.id}/live`, { action: 'start' });
        Object.assign(lp, await api(op, srv.url, 'GET', `/api/v1/presentations/${lp.id}`));
        const lpCrowd = [];
        for (let i = 0; i < 6; i++) {
          const j = await fetch(srv.url + '/api/v1/join', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code: lp.code }) }).then((r) => r.json());
          lpCrowd.push(j.token);
        }
        const lpAnswers = [(i) => ({ choices: [i % 3 ? 'o0' : 'o1'] }), (i) => ({ words: [['leaves', 'rain', 'leaves'][i % 3]] }), (i) => ({ choices: [i % 2 ? 'o1' : 'o0'] })];
        for (let idx = 0; idx < lp.slides.length; idx++) {
          await api(op, srv.url, 'POST', `/api/v1/presentations/${lp.id}/live`, { action: 'goto', index: idx });
          for (let i = 0; i < lpCrowd.length; i++) {
            await fetch(`${srv.url}/api/v1/live/${lp.code}/respond`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json', 'X-Participant': lpCrowd[i] },
              body: JSON.stringify({ slide_id: lp.slides[idx].id, answer: lpAnswers[idx](i) }),
            });
          }
        }
        await api(op, srv.url, 'POST', `/api/v1/presentations/${lp.id}/live`, { action: 'reveal' }).catch(() => {});
        const lpBase = `/api/v1/presentations/${lp.id}/result-links`;
        const lpLive = await api(op, srv.url, 'POST', lpBase, { label: 'Live', mode: 'live', sessions: ['latest'], questions: true, open_text: true, qa: true, leaderboard: 'anonymous', leaderboard_size: 3, show_code: true });
        const lpFrozen = await api(op, srv.url, 'POST', lpBase, { label: 'Frozen', mode: 'frozen', expires_in_days: 7, sessions: ['latest'], questions: true, open_text: true });
        const rc = await browser.newContext({ ...ctxOpts, locale: lng });
        const rp = await rc.newPage();
        rp.on('pageerror', (e) => console.log('   page error:', e.message));
        await rp.goto(srv.url + '/s/' + lpLive.token);
        await rp.waitForSelector('.shared .top h1');
        await check(rp, `recipient: shared results, live (${lng})`, { settle: 800 });
        await rp.goto(srv.url + '/s/' + lpFrozen.token);
        await rp.waitForSelector('.shared .top h1');
        await check(rp, `recipient: shared results, frozen (${lng})`, { settle: 600 });
        if (lng === 'en') {
          // The big presentation: every question type the report renders.
          await rp.goto(srv.url + '/s/' + rlLive.token);
          await rp.waitForSelector('.shared .top h1');
          await check(rp, 'recipient: shared results, all question types (en)', { settle: 800 });
          await rp.goto(srv.url + '/s/' + rlFrozen.token);
          await rp.waitForSelector('.shared .top h1');
          await check(rp, 'recipient: shared results, all question types, frozen (en)', { settle: 600 });
        }
        await rp.goto(srv.url + '/s/' + rlGone.token);
        await rp.waitForSelector('[data-problem=revoked]');
        await check(rp, `recipient: revoked link (${lng})`);
        await rp.goto(srv.url + '/s/r1_not-a-real-token');
        await rp.waitForSelector('[data-problem=invalid]');
        await check(rp, `recipient: invalid link (${lng})`);
        // Expiry cannot be waited out here: the API answer is stubbed with
        // the server's real expired-link response.
        await rp.route('**/api/v1/shared/results', (r) =>
          r.fulfill({ status: 410, contentType: 'application/json', body: JSON.stringify({ error: { code: 'share_expired', message: 'This link has expired.' } }) }),
        );
        await rp.goto(srv.url + '/s/' + rlLive.token);
        await rp.waitForSelector('[data-problem=expired]');
        await check(rp, `recipient: expired link (${lng})`);
        await rc.close();
        await api(op, srv.url, 'POST', `/api/v1/presentations/${lp.id}/live`, { action: 'stop' });
        await api(op, srv.url, 'DELETE', `/api/v1/presentations/${lp.id}`);
      }
      await page.evaluate(() => localStorage.setItem('plenum:lang', 'en'));
      await page.goto(srv.url + '/analytics/' + pres.id);
      await page.waitForSelector('#h-sessions');
      await page.waitForSelector('.si table');
      await check(page, 'analytics', { settle: 1000 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/sessions`, { label: 'Second run', cohort: 'Spring' });
      await page.goto(srv.url + '/analytics/' + pres.id);
      await page.waitForSelector('#h-trend');
      await check(page, 'analytics (two sessions, compare and trend)', { settle: 1200 });
      await page.getByRole('checkbox', { name: 'Show spread' }).check();
      await page.waitForTimeout(400);
      await check(page, 'analytics: compare with the spread', { settle: 600 });

      // Scheduled sessions: a weekly schedule with invited recipients, the
      // schedule dialog, upcoming starts on the dashboard, the participant
      // countdown and the unsubscribe page.
      const sched = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Weekly check-in',
        slides: [{ type: 'multiple_choice', title: 'How was the week?', options: [{ id: 'o0', label: 'Good' }, { id: 'o1', label: 'Busy' }] }],
      });
      const day = new Date(Date.now() + 2 * 86400e3).toISOString().slice(0, 10);
      await api(op, srv.url, 'PUT', `/api/v1/presentations/${sched.id}/schedule`, {
        timezone: 'Europe/Stockholm',
        start: { kind: 'absolute', at: day + 'T09:00' },
        recurrence: { freq: 'weekly', weekdays: ['MO', 'WE', 'FR'], count: 6 },
        duration_minutes: 60,
        reminder_minutes: 30,
        label: 'Check-in',
      });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${sched.id}/schedule/recipients`, { emails: ['ada@example.com', 'bo@example.com'], lang: 'en' });
      await page.goto(srv.url + '/edit/' + sched.id);
      await page.waitForSelector('main');
      await page.getByRole('button', { name: 'Schedule', exact: true }).click();
      await page.waitForSelector('dialog[open] table');
      await page.waitForSelector('dialog[open] .rlist');
      await check(page, 'editor: schedule dialog (weekly, starts and recipients)', { settle: 600 });
      await page.locator('dialog[open] input[type=radio][value=occurrence]').check();
      await check(page, 'editor: schedule dialog (relative start)');
      await page.keyboard.press('Escape');
      await page.waitForSelector('dialog[open]', { state: 'detached' }).catch(() => {});
      await page.goto(srv.url + '/dashboard');
      await page.waitForSelector('.upcoming');
      await check(page, 'dashboard: upcoming starts', { settle: 600 });
      const schedCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const schedPhone = await schedCtx.newPage();
      await schedPhone.goto(srv.url + '/j/' + sched.code);
      await schedPhone.waitForSelector('.sched .clock');
      await check(schedPhone, 'participant: waiting for a scheduled start (countdown)', { settle: 800 });
      await schedPhone.goto(srv.url + '/unsubscribe#t=abc123.' + 'x'.repeat(43));
      await schedPhone.waitForSelector('main form');
      await check(schedPhone, 'unsubscribe page');
      await schedPhone.locator('main form button').click();
      await schedPhone.waitForSelector('main [role=alert]');
      await check(schedPhone, 'unsubscribe page (link not valid)');
      await schedCtx.close();

      // Progress meter: every design in the editor's settings (with its
      // previews) and on a phone following the presenter, the big screen,
      // and a self-paced survey with skip logic.
      const prog = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Progress check',
        settings: { language: 'sv', progress: { enabled: true, design: 'bar', on_screen: true } },
        slides: [
          { type: 'content', title: 'Välkommen' },
          { type: 'multiple_choice', title: 'Vilken dag?', options: [{ id: 'o0', label: 'Måndag' }, { id: 'o1', label: 'Fredag' }] },
          { type: 'open_text', title: 'Dold fråga', hidden: true },
          { type: 'scale', title: 'Hur nöjd?', options: [{ id: 's0', label: 'Mat' }] },
          { type: 'open_text', title: 'Något mer?' },
        ],
      });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${prog.id}/live`, { action: 'start' });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${prog.id}/live`, { action: 'goto', index: 3 });
      await page.goto(srv.url + '/edit/' + prog.id);
      await page.waitForSelector('main');
      await page.getByRole('tab', { name: 'Settings' }).click();
      await page.waitForSelector('fieldset.progress-set .designs');
      const progCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const progPhone = await progCtx.newPage();
      await progPhone.goto(srv.url + '/j/' + prog.code);
      await progPhone.waitForSelector('.pmeter [role=progressbar]');
      for (const d of ['bar', 'steps', 'numbers', 'percent', 'dots', 'ring', 'road', 'gauge']) {
        if (d === 'ring') await page.locator('input[name=progress-position][value=bottom]').check();
        // Click the visible card (the radio inside is transparent), so the
        // click waits until nothing covers it.
        await page.locator('label.dcard').filter({ has: page.locator(`input[value=${d}]`) }).click();
        await page.waitForSelector(`input[name=progress-design][value=${d}]:checked`);
        await check(page, `editor: progress settings (${d})`, { settle: 300 });
        await progPhone.waitForSelector(`.pmeter [role=progressbar][data-design=${d}]`, { timeout: 15000 });
        await check(progPhone, `participant: progress meter (${d})`, { settle: 300 });
      }
      const progScreen = await op.newPage();
      await progScreen.goto(srv.url + '/screen/' + prog.id);
      await progScreen.waitForSelector('.smeter [role=progressbar]');
      await check(progScreen, 'screen: progress meter', { settle: 400 });
      await progScreen.close();
      await api(op, srv.url, 'POST', `/api/v1/presentations/${prog.id}/live`, { action: 'stop' });
      const survey = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Progress survey',
        settings: { pace: 'audience', progress: { enabled: true, design: 'steps', position: 'bottom' } },
        slides: [
          { id: 'q1', type: 'yes_no', title: 'Do you drive?', branching: { rules: [{ option: 'no', goto: 'q3' }] } },
          { id: 'q2', type: 'number', title: 'How many km a week?', min_value: 0, max_value: 2000 },
          { id: 'q3', type: 'open_text', title: 'Anything else?' },
        ],
      });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${survey.id}/live`, { action: 'start' });
      await progPhone.goto(srv.url + '/j/' + survey.code);
      await progPhone.waitForSelector('.pmeter.bottom [role=progressbar]');
      await check(progPhone, 'participant: progress meter (self-paced, skip logic)', { settle: 400 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${survey.id}/live`, { action: 'stop' });
      // Self-paced read-ahead: the phone holds only the next questions; past
      // them while offline it says the next one loads once back online.
      const longSurvey = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Read-ahead survey',
        settings: { pace: 'audience' },
        slides: ['One', 'Two', 'Three', 'Four', 'Five'].map((n, i) => ({ id: 'r' + i, type: 'yes_no', title: `Question ${n}?` })),
      });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${longSurvey.id}/live`, { action: 'start' });
      await progPhone.goto(srv.url + '/j/' + longSurvey.code);
      await progPhone.waitForSelector('.audience .qhead');
      await progCtx.setOffline(true);
      for (let i = 0; i < 3; i++) await progPhone.locator('.audience .nav .btn.primary').click();
      await progPhone.waitForSelector('.audience [data-ahead=edge]');
      await check(progPhone, 'participant: self-paced, next question waits for the network', { settle: 300 });
      await progCtx.setOffline(false);
      await progPhone.waitForSelector('.audience .qhead', { timeout: 20000 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${longSurvey.id}/live`, { action: 'stop' });
      await progCtx.close();

      // Countdowns: the editor's options, a break on a content slide (big
      // screen and phone), a running and an expired countdown on a phone, and
      // a self-paced question whose own countdown has run out.
      const cdDeck = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Countdown check',
        slides: [
          { type: 'content', title: 'Break: 5 minutes', body: 'Coffee is in the hall.', timer: 300, timer_start: 'auto' },
          { type: 'content', title: 'Discuss with your neighbour', timer: 10, timer_start: 'auto', timer_show: 'phones' },
          { type: 'multiple_choice', title: 'Ready to go on?', options: [{ id: 'o0', label: 'Yes' }, { id: 'o1', label: 'No' }], timer: 60, timer_end: 'show', timer_show: 'screen' },
        ],
      });
      await page.goto(srv.url + '/edit/' + cdDeck.id);
      await page.waitForSelector('main');
      await page.getByText('Ready to go on?', { exact: true }).first().click();
      await page.waitForSelector('.timer-opts input[name=timer-end]');
      await check(page, 'editor: countdown options (question)', { settle: 400 });
      await page.getByText('Break: 5 minutes', { exact: true }).first().click();
      await page.waitForSelector('.timer-opts input[name=timer-start][value=auto]:checked');
      await check(page, 'editor: countdown options (content slide)', { settle: 400 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${cdDeck.id}/live`, { action: 'start' });
      const cdCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const cdPhone = await cdCtx.newPage();
      await cdPhone.goto(srv.url + '/j/' + cdDeck.code);
      const cdNick = cdPhone.locator('dialog[open]');
      if (await cdNick.count()) await cdPhone.keyboard.press('Escape');
      await cdPhone.waitForSelector('.qhead .tm[role=timer]');
      await check(cdPhone, 'participant: countdown running on a content slide', { settle: 600 });
      const cdScreen = await op.newPage();
      await cdScreen.goto(srv.url + '/screen/' + cdDeck.id);
      await cdScreen.waitForSelector('.cclock .tm[role=timer]');
      await check(cdScreen, 'screen: countdown on a content slide (break)', { settle: 600 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${cdDeck.id}/live`, { action: 'next' });
      await cdPhone.waitForSelector('.qhead .tm.up', { timeout: 20000 });
      await check(cdPhone, 'participant: countdown expired on a content slide', { settle: 600 });
      await page.goto(srv.url + '/present/' + cdDeck.id);
      await page.waitForSelector('.timer-ctl');
      await check(page, 'presenter: countdown shown on phones only', { settle: 600 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${cdDeck.id}/live`, { action: 'next' });
      await cdScreen.waitForSelector('.head .tm[role=timer]');
      await check(cdScreen, 'screen: countdown on a question (big screen only)', { settle: 600 });
      await cdScreen.close();
      await api(op, srv.url, 'POST', `/api/v1/presentations/${cdDeck.id}/live`, { action: 'stop' });
      const cdSurvey = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Timed survey',
        settings: { pace: 'audience' },
        slides: [
          { type: 'multiple_choice', title: 'Quick: which colour?', options: [{ id: 'o0', label: 'Red' }, { id: 'o1', label: 'Blue' }], timer: 10, timer_start: 'auto' },
          { type: 'open_text', title: 'Anything else?' },
        ],
      });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${cdSurvey.id}/live`, { action: 'start' });
      await cdPhone.goto(srv.url + '/j/' + cdSurvey.code);
      await cdPhone.waitForSelector('.audience .qhead .tm[role=timer]');
      await check(cdPhone, 'participant: self-paced countdown running', { settle: 600 });
      await cdPhone.waitForSelector('[data-countdown=up]', { timeout: 20000 });
      await check(cdPhone, 'participant: self-paced countdown expired (time is up, continue)', { settle: 600 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${cdSurvey.id}/live`, { action: 'stop' });
      await cdCtx.close();

      // Start, pause and end screens: the editor of a start slide, the
      // console's screen buttons with a break shown over the deck, the big
      // screen during the break, and the phones during the break and on the
      // end screen.
      const sp = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Workshop day',
        slides: [
          { type: 'start', title: 'Welcome to the workshop', body: 'We start at nine.', agenda: ['Introductions', 'Group work', 'Lunch', 'Summary'], timer: 300 },
          { type: 'multiple_choice', title: 'Which session did you like?', options: [{ id: 'a', label: 'Morning' }, { id: 'b', label: 'Afternoon' }] },
          { type: 'pause', body: 'Coffee and tea in the hall.', break_minutes: 15, break_sound: 'library:chime' },
          { type: 'end', title: 'Thank you!', feedback_url: 'https://example.org/feedback', contact: 'Ann Example, ann@example.org', show_summary: true },
        ],
      });
      const spPage = await op.newPage();
      spPage.on('pageerror', (e) => console.log('   page error:', e.message));
      await spPage.goto(srv.url + '/edit/' + sp.id);
      await spPage.waitForSelector('main');
      await spPage.getByRole('button', { name: 'Add agenda item' }).waitFor();
      await check(spPage, 'editor: start slide with agenda', { settle: 600 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${sp.id}/live`, { action: 'start' });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${sp.id}/live`, { action: 'goto', index: 1 });
      await spPage.goto(srv.url + '/present/' + sp.id);
      await spPage.waitForSelector('.screens');
      await spPage.locator('.screens button', { hasText: 'Break' }).click();
      await spPage.waitForSelector('dialog[open]');
      await check(spPage, 'presenter: break length dialog');
      await spPage.locator('dialog[open] button.primary').click();
      await spPage.waitForSelector('.screens .pill');
      await check(spPage, 'presenter: break shown over the deck', { settle: 600 });
      const spScreen = await op.newPage();
      await spScreen.goto(srv.url + '/screen/' + sp.id);
      await spScreen.waitForSelector('.special.pause [role=timer]');
      await spScreen.waitForSelector('.gate', { timeout: 3000 }).then(() => spScreen.click('.gate button:not(.primary)')).catch(() => {});
      await check(spScreen, 'screen: break', { settle: 600 });
      const spCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const spPhone = await spCtx.newPage();
      await spPhone.goto(srv.url + '/j/' + sp.code);
      if (await spPhone.locator('dialog[open]').count()) await spPhone.keyboard.press('Escape');
      await spPhone.waitForSelector('.special.pause');
      await check(spPhone, 'participant: break', { settle: 600 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${sp.id}/live`, { action: 'goto', index: 3 });
      await spPhone.waitForSelector('.special.end');
      await check(spPhone, 'participant: end screen with feedback link', { settle: 600 });
      await spScreen.waitForSelector('.special.end');
      await check(spScreen, 'screen: end screen with summary', { settle: 600 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${sp.id}/live`, { action: 'stop' });
      await spCtx.close();
      await spScreen.close();
      await spPage.close();

      // Big screen fit-to-space: tall content (a scale with three
      // statements, an open-text wall with many answers, a Q&A wall with
      // many questions, a data chart) stays between the title, the join bar
      // and the footer, and clear of the overlay controls in the bottom
      // corners (full screen and zoom, sound), at 1280×720 and 1920×1080,
      // at 100 % and zoomed in. The content's bounding box (everything
      // drawn, not only its clipping box, so a chart's axis labels too)
      // must not intersect theirs, the footer must not intersect the
      // controls either, and the walls must say how many items they leave
      // out.
      const tallTrack = await api(op, srv.url, 'POST', '/api/v1/media/audio', null, wav(), 'audio/wav');
      const tall = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Fit to space',
        settings: { qa_enabled: true, show_join_bar: true, sound: { background: { src: tallTrack.url, target: 'screen', loop: true, title: 'Calm theme', transcript: 'Instrumental music, no words.' } } },
        slides: [
          { type: 'scale', title: 'How well do these work for you?', scale_min: 1, scale_max: 5, min_label: 'Poorly', max_label: 'Very well', options: [{ id: 'o0', label: 'The new timetable' }, { id: 'o1', label: 'The shared calendar' }, { id: 'o2', label: 'Our weekly meetings' }] },
          { type: 'open_text', title: 'What should we change next term?' },
          { type: 'qa', title: 'Questions for the panel' },
          { type: 'content', title: 'Visitors per month', body: 'Source: the front desk', data_chart: { type: 'column', labels: ['January', 'February', 'March', 'April', 'May', 'June'], series: [{ name: 'Visitors', values: [120, 340, 260, 410, 380, 500] }] } },
        ],
      });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${tall.id}/live`, { action: 'start' });
      Object.assign(tall, await api(op, srv.url, 'GET', `/api/v1/presentations/${tall.id}`));
      const tallCrowd = [];
      for (let i = 0; i < 12; i++) {
        const j = await fetch(srv.url + '/api/v1/join', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code: tall.code }) }).then((r) => r.json());
        tallCrowd.push(j.token);
      }
      const say = (path, tok, body) => fetch(`${srv.url}/api/v1/live/${tall.code}/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Participant': tok }, body: JSON.stringify(body) });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${tall.id}/live`, { action: 'goto', index: 1 });
      for (let i = 0; i < 12; i++) await say('respond', tallCrowd[i], { slide_id: tall.slides[1].id, answer: { text: `Answer number ${i + 1}: more time for group work, shorter meetings and a quiet room for focused work.` } });
      for (let i = 0; i < 8; i++) await say('questions', tallCrowd[i], { text: `Question ${i + 1}: will the new timetable apply to part-time staff as well, and from when?`, anonymous: true });
      // The presenter's own context (the big screen needs the sign-in).
      const fitScreen = await op.newPage();
      fitScreen.on('pageerror', (e) => console.log('   page error:', e.message));
      const fitBad = [];
      for (const [vw, vh] of [[1280, 720], [1920, 1080]]) for (const scale of [100, 175]) {
        await fitScreen.setViewportSize({ width: vw, height: vh });
        await api(op, srv.url, 'POST', `/api/v1/presentations/${tall.id}/projector`, { scale });
        for (const [idx, kind] of [[0, 'scale'], [1, 'open_text'], [2, 'qa'], [3, 'chart']]) {
          await api(op, srv.url, 'POST', `/api/v1/presentations/${tall.id}/live`, { action: 'goto', index: idx });
          await fitScreen.goto(srv.url + '/screen/' + tall.id);
          await fitScreen.waitForSelector(':is(.stage .res, .stage .cc-main)');
          await fitScreen.waitForSelector('.screen-root > .snd');
          // The browser may block the soundtrack: continue without sound, so
          // the gate does not cover the slide for the axe check.
          await fitScreen.waitForSelector('.gate', { timeout: 3000 }).then(() => fitScreen.click('.gate button:not(.primary)')).catch(() => {});
          await fitScreen.waitForTimeout(800);
          const r = await fitScreen.evaluate(() => {
            const box = (e) => (e ? e.getBoundingClientRect() : null);
            const res = document.querySelector(':is(.stage .res, .stage .cc-main)');
            let t = Infinity, b = -Infinity, l = Infinity, rt = -Infinity;
            for (const el of res.querySelectorAll('*')) {
              if (el.closest('.sr-only, [data-fit-hidden]')) continue;
              const x = el.getBoundingClientRect();
              if (!x.width || !x.height || getComputedStyle(el).visibility === 'hidden') continue;
              t = Math.min(t, x.top); b = Math.max(b, x.bottom); l = Math.min(l, x.left); rt = Math.max(rt, x.right);
            }
            const content = { top: t, bottom: b, left: l, right: rt };
            const hit = (o) => !!o && content.top < o.bottom - 0.5 && content.bottom > o.top + 0.5 && content.left < o.right - 0.5 && content.right > o.left + 0.5;
            const controls = { 'full screen and zoom controls': box(document.querySelector('.screen-root > .tools')), 'sound controls': box(document.querySelector('.screen-root > .snd')) };
            const others = { title: box(document.querySelector('.stage :is(.head, .cc-head)')), 'join bar': box(document.querySelector('.stage .joinbar')), footer: box(document.querySelector('.stage .foot')), ...controls };
            const meet = (a, o) => !!a && !!o && a.top < o.bottom - 0.5 && a.bottom > o.top + 0.5 && a.left < o.right - 0.5 && a.right > o.left + 0.5;
            const footHits = Object.entries(controls).filter(([, o]) => meet(others.footer, o)).map(([k]) => `footer overlaps the ${k}`);
            return { overlaps: Object.entries(others).filter(([, o]) => hit(o)).map(([k]) => k), footHits, more: document.querySelector('.stage .res .more')?.textContent ?? '', join: !!others['join bar'], ctl: Object.values(controls).every(Boolean), ps: document.querySelector('.screen-root')?.getAttribute('style') ?? '' };
          });
          const name = `screen: ${kind} fits between title, join bar, footer and corner controls (${vw}×${vh}, ${scale} %)`;
          if (!r.join) fitBad.push(`${name}: no join bar`);
          if (!r.ctl) fitBad.push(`${name}: corner controls missing`);
          if (r.overlaps.length) fitBad.push(`${name}: content overlaps the ${r.overlaps.join(', ')}`);
          if (r.footHits.length) fitBad.push(`${name}: ${r.footHits.join(', ')}`);
          if ((kind === 'open_text' || kind === 'qa') && !/^\+\d+ more$/.test(r.more)) fitBad.push(`${name}: no "+N more" (got "${r.more}")`);
          console.log(`${r.overlaps.length || r.footHits.length ? 'FAIL' : 'ok  '} ${name}${r.more ? ` (${r.more})` : ''}`);
        }
        if (vw === 1280) await check(fitScreen, `screen: fitted open-text wall, Q&A and chart (${scale} %)`, { settle: 200 });
      }
      if (fitBad.length) {
        failed = true;
        results.push({ page: 'screen: fit to space', url: fitScreen.url(), violations: [{ id: 'stage-overlap', impact: 'serious', help: fitBad.join('; '), nodes: [] }] });
        console.log('FAIL ' + fitBad.join('\n     '));
      }
      await api(op, srv.url, 'POST', `/api/v1/presentations/${tall.id}/live`, { action: 'stop' });
      await fitScreen.close();

      // The newer content-slide chart types on the big screen, and one on a
      // phone (the drawings are decorative; the hidden tables carry the
      // figures).
      const kindsDeck = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Chart kinds',
        settings: { show_join_bar: true },
        slides: [
          { type: 'content', title: 'Visits by day and time', data_chart: { type: 'heatmap', labels: ['Mon', 'Tue', 'Wed'], series: [{ name: 'Morning', values: [12, 18, 15] }, { name: 'Midday', values: [30, 26, 34] }, { name: 'Afternoon', values: [18, 21, 17] }] } },
          { type: 'content', title: 'Budget by area', data_chart: { type: 'treemap', labels: ['Staff', 'Rent', 'Travel', 'Training', 'Other'], series: [{ name: 'Budget', values: [40, 25, 15, 12, 8] }] } },
          { type: 'content', title: 'Waiting time', data_chart: { type: 'box_plot', unit: 'min', labels: ['1', '2', '3', '4', '5', '6'], series: [{ name: 'Clinic A', values: [12, 15, 14, 18, 20, 16] }, { name: 'Clinic B', values: [9, 22, 14, 25, 19, 11] }] } },
          { type: 'content', title: 'How we travel', data_chart: { type: 'percent_bar', labels: ['2024', '2025'], series: [{ name: 'Car', values: [50, 35] }, { name: 'Bus', values: [30, 40] }, { name: 'Bike', values: [20, 25] }] } },
          { type: 'content', title: 'Satisfaction before and after', data_chart: { type: 'dumbbell', labels: ['Support', 'Billing', 'Delivery'], series: [{ name: 'Before', values: [42, 55, 61] }, { name: 'After', values: [58, 63, 59] }] } },
          { type: 'content', title: 'Projects', data_chart: { type: 'bubble', labels: ['A', 'B', 'C', 'D'], series: [{ name: 'Months', values: [2, 4, 5, 7] }, { name: 'Score', values: [30, 55, 42, 70] }, { name: 'Team size', values: [10, 40, 25, 15] }] } },
          { type: 'content', title: 'Answers per score', data_chart: { type: 'histogram', labels: ['1', '2', '3', '4', '5', '6', '7', '8'], series: [{ name: 'Score', values: [3, 5, 4, 5, 6, 5, 7, 4] }] } },
          { type: 'content', title: 'Sales per region', data_chart: { type: 'lollipop', labels: ['North', 'South', 'East', 'West'], series: [{ name: 'Sales', values: [12, 19, 15, 24] }] } },
          { type: 'content', title: 'Hours per team', data_chart: { type: 'grouped_bar', labels: ['Design', 'Development'], series: [{ name: 'Planned', values: [120, 300] }, { name: 'Used', values: [140, 280] }] } },
        ],
      });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${kindsDeck.id}/live`, { action: 'start' });
      Object.assign(kindsDeck, await api(op, srv.url, 'GET', `/api/v1/presentations/${kindsDeck.id}`));
      const kindsScreen = await op.newPage();
      await kindsScreen.setViewportSize({ width: 1280, height: 720 });
      kindsScreen.on('pageerror', (e) => console.log('   page error:', e.message));
      for (const [idx, kind] of [[0, 'heat map'], [1, 'treemap'], [2, 'box plot'], [3, '100 % bars'], [4, 'dumbbell'], [5, 'bubble'], [6, 'histogram'], [7, 'lollipop'], [8, 'grouped bars']]) {
        await api(op, srv.url, 'POST', `/api/v1/presentations/${kindsDeck.id}/live`, { action: 'goto', index: idx });
        await kindsScreen.goto(srv.url + '/screen/' + kindsDeck.id);
        await kindsScreen.waitForSelector('.dchart svg', { state: 'attached' });
        await check(kindsScreen, `screen: ${kind} chart`, { settle: 900 });
      }
      await kindsScreen.close();
      await api(op, srv.url, 'POST', `/api/v1/presentations/${kindsDeck.id}/live`, { action: 'goto', index: 3 });
      const kindsCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const kindsPhone = await kindsCtx.newPage();
      kindsPhone.on('pageerror', (e) => console.log('   page error:', e.message));
      await kindsPhone.goto(srv.url + '/j/' + kindsDeck.code);
      await kindsPhone.waitForSelector('main');
      const kindsNick = kindsPhone.locator('[role=dialog][aria-modal=true]');
      if (await kindsNick.count()) {
        await kindsNick.locator('input').first().fill('Ada');
        await kindsNick.locator('button.primary').first().click();
        await kindsPhone.waitForSelector('[role=dialog][aria-modal=true]', { state: 'detached' }).catch(() => {});
      }
      await kindsPhone.waitForSelector('.dchart svg', { state: 'attached', timeout: 15000 });
      await check(kindsPhone, 'participant: 100 % bars chart', { settle: 900 });
      await kindsCtx.close();

      // Projector mode: the big screen's high-contrast variant. With the
      // light theme the stage must be white with black text (it once let
      // the black screen behind show through, so the title was black on
      // black). axe checks the light theme on a content slide, a results
      // slide, a chart and a quiz countdown; axe cannot measure text in SVG
      // (chart labels, the countdown) and reports a 1:1 ratio only as "needs
      // review", so every text on the stage is also measured here against
      // the colour actually behind it, for every theme.
      const projDeck = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Projector check',
        settings: { theme: 'light', show_join_bar: true },
        slides: [
          { type: 'content', title: 'Welcome to the meeting', body: 'Body text for the audience.' },
          { type: 'multiple_choice', title: 'Which day suits you?', body: 'Pick one', options: [{ id: 'o0', label: 'Monday' }, { id: 'o1', label: 'Wednesday' }, { id: 'o2', label: 'Friday' }] },
          { type: 'content', title: 'Visitors per month', body: 'Source: the front desk', data_chart: { type: 'column', labels: ['January', 'February', 'March', 'April'], series: [{ name: 'Visitors', values: [120, 340, 260, 410] }] } },
          { type: 'quiz', title: 'What is 2 + 2?', options: [{ id: 'o0', label: '3' }, { id: 'o1', label: '4' }], correct: ['o1'], time_limit: 600 },
        ],
      });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${projDeck.id}/live`, { action: 'start' });
      Object.assign(projDeck, await api(op, srv.url, 'GET', `/api/v1/presentations/${projDeck.id}`));
      await api(op, srv.url, 'POST', `/api/v1/presentations/${projDeck.id}/live`, { action: 'goto', index: 1 });
      for (let i = 0; i < 3; i++) {
        const j = await fetch(srv.url + '/api/v1/join', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ code: projDeck.code }) }).then((r) => r.json());
        await fetch(`${srv.url}/api/v1/live/${projDeck.code}/respond`, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Participant': j.token }, body: JSON.stringify({ slide_id: projDeck.slides[1].id, answer: { choices: ['o' + (i % 2)] } }) });
      }
      await api(op, srv.url, 'POST', `/api/v1/presentations/${projDeck.id}/live`, { action: 'show_results' });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${projDeck.id}/projector`, { enabled: true });
      const themeNames = (await api(op, srv.url, 'GET', '/api/v1/themes')).map((t) => t.name);
      const projScreen = await op.newPage();
      await projScreen.setViewportSize({ width: 1280, height: 720 });
      projScreen.on('pageerror', (e) => console.log('   page error:', e.message));
      const projBad = [];
      for (const [idx, kind] of [[0, 'content'], [1, 'results'], [2, 'chart'], [3, 'quiz countdown']]) {
        await api(op, srv.url, 'POST', `/api/v1/presentations/${projDeck.id}/live`, { action: 'goto', index: idx });
        await projScreen.goto(srv.url + '/screen/' + projDeck.id);
        await projScreen.waitForSelector('[data-projector] .stage .title');
        await check(projScreen, `screen: projector mode, light theme, ${kind}`, { settle: 800 });
        // The other themes: the stage's theme is switched in place (the
        // boosted colours apply by attribute), which keeps this quick.
        for (const theme of themeNames) {
          const bad = await projScreen.evaluate((theme) => {
            const stage = document.querySelector('[data-projector] .stage');
            stage.setAttribute('data-theme', theme);
            const cv = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
            const rgba = (c) => {
              cv.clearRect(0, 0, 1, 1);
              cv.fillStyle = '#000';
              cv.fillStyle = c;
              cv.fillRect(0, 0, 1, 1);
              const d = cv.getImageData(0, 0, 1, 1).data;
              return [d[0], d[1], d[2], d[3] / 255];
            };
            const over = (top, under) => top.slice(0, 3).map((v, i) => v * top[3] + under[i] * (1 - top[3])).concat(1);
            const lum = (c) => 0.2126 * ch(c[0]) + 0.7152 * ch(c[1]) + 0.0722 * ch(c[2]);
            const ch = (v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
            const ratio = (a, b) => (Math.max(lum(a), lum(b)) + 0.05) / (Math.min(lum(a), lum(b)) + 0.05);
            const out = [];
            if (rgba(getComputedStyle(stage).backgroundColor)[3] < 1) out.push('the stage has no solid background');
            for (const el of stage.querySelectorAll('*')) {
              if (el.closest('.sr-only, .qr-overlay, [data-fit-hidden]')) continue;
              const own = [...el.childNodes].some((n) => n.nodeType === 3 && n.textContent.trim());
              if (!own) continue;
              const r = el.getBoundingClientRect();
              const cs = getComputedStyle(el);
              if (!r.width || !r.height || cs.visibility === 'hidden') continue;
              const svgText = el instanceof SVGElement;
              const fg = rgba(svgText ? cs.fill : cs.color);
              if (fg[3] === 0) continue;
              // The colour behind: the nearest backgrounds up to the stage,
              // composited over each other.
              const layers = [];
              for (let p = el; p && p !== stage.parentElement; p = p.parentElement) {
                if (p instanceof SVGElement) continue;
                const b = rgba(getComputedStyle(p).backgroundColor);
                if (b[3] > 0) layers.push(b);
                if (b[3] === 1) break;
              }
              const bg = layers.reverse().reduce((u, t) => over(t, u), [0, 0, 0, 1]);
              const size = parseFloat(cs.fontSize);
              const large = size >= 24 || (size >= 18.66 && parseInt(cs.fontWeight, 10) >= 700);
              const v = ratio(over(fg, bg), bg);
              if (v < (large ? 3 : 4.5)) out.push(`"${el.textContent.trim().slice(0, 30)}" (${el.tagName.toLowerCase()}.${[...el.classList].join('.')}) ${v.toFixed(2)}:1`);
            }
            return out;
          }, theme);
          if (bad.length) projBad.push(`${theme}, ${kind}: ${bad.join(', ')}`);
        }
      }
      if (projBad.length) {
        failed = true;
        results.push({ page: 'screen: projector mode contrast', url: projScreen.url(), violations: [{ id: 'projector-contrast', impact: 'serious', help: projBad.join('; '), nodes: [] }] });
        console.log('FAIL screen: projector mode contrast\n     ' + projBad.join('\n     '));
      } else console.log(`ok   screen: projector mode contrast (${themeNames.length} themes, 4 slides)`);
      await api(op, srv.url, 'POST', `/api/v1/presentations/${projDeck.id}/live`, { action: 'stop' });
      await projScreen.close();

      // Audience language: a Finnish presentation presented from an English
      // interface. The big screen and the phone are in Finnish (texts, lang
      // attributes and accessible names); the presenter's own full-screen and
      // zoom tools on the big screen stay in English.
      const fiDeck = await api(op, srv.url, 'POST', '/api/v1/presentations/import', {
        title: 'Kielitesti',
        settings: { language: 'fi', results_on_phones: true, qa_enabled: true },
        slides: [{ type: 'multiple_choice', title: 'Mikä päivä sopii?', options: [{ id: 'o0', label: 'Maanantai' }, { id: 'o1', label: 'Perjantai' }] }],
      });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${fiDeck.id}/live`, { action: 'start' });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${fiDeck.id}/live`, { action: 'show_results' });
      const langBad = [];
      const fiScreen = await op.newPage();
      await fiScreen.goto(srv.url + '/screen/' + fiDeck.id);
      await fiScreen.waitForSelector('.stage .foot');
      const foot = (await fiScreen.locator('.stage .foot').innerText()).trim();
      if (!/ääni|ääntä/.test(foot)) langBad.push(`screen footer "${foot}" is not Finnish`);
      if ((await fiScreen.locator('.stage').first().getAttribute('lang')) !== 'fi') langBad.push('screen stage has no lang="fi"');
      if ((await fiScreen.locator('.tools button').first().getAttribute('aria-label')) !== 'Full screen') langBad.push('presenter tools on the screen are not in the interface language');
      await check(fiScreen, 'screen: Finnish audience, English interface', { settle: 500 });
      await fiScreen.close();
      const fiCtx = await browser.newContext({ ...ctxOpts, locale: 'en-US', viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const fiPhone = await fiCtx.newPage();
      await fiPhone.goto(srv.url + '/j/' + fiDeck.code);
      await fiPhone.waitForSelector('main h1, main h2');
      await fiPhone.waitForTimeout(800);
      if ((await fiPhone.evaluate(() => document.documentElement.lang)) !== 'fi') langBad.push('phone document is not lang="fi"');
      const phoneText = await fiPhone.locator('body').innerText();
      for (const en of ['Results as a table', 'Send', 'Ask a question', 'votes']) if (phoneText.includes(en)) langBad.push(`phone shows English "${en}"`);
      await check(fiPhone, 'participant: Finnish audience on an English phone', { settle: 300 });
      await fiCtx.close();
      await api(op, srv.url, 'POST', `/api/v1/presentations/${fiDeck.id}/live`, { action: 'stop' });
      if (langBad.length) {
        console.log('✗ audience language — ' + langBad.join('; '));
        results.push({ page: 'audience language', url: srv.url, violations: [{ id: 'audience-language', impact: 'serious', help: langBad.join('; '), nodes: [] }] });
      }

      await page.goto(srv.url + '/account');
      await page.waitForSelector('main');
      await check(page, 'account');
      // Appearance of the app: a light, a dark and the high-contrast theme
      // on the account page (with its theme previews) and the dashboard, then
      // back to "match system" for the rest of the run.
      for (const look of ['autumn', 'ocean', 'contrast']) {
        await page.locator(`#appearance input[value=${look}]`).check();
        await page.waitForFunction((v) => document.documentElement.dataset.theme === v, look);
        await check(page, `account: appearance ${look}`, { settle: 400 });
        await page.goto(srv.url + '/dashboard');
        await page.waitForSelector('main');
        await check(page, `dashboard: appearance ${look}`, { settle: 600 });
        await page.goto(srv.url + '/account');
        await page.waitForSelector('#appearance');
      }
      await api(op, srv.url, 'PUT', '/api/v1/auth/appearance', { theme: '' });
      await page.goto(srv.url + '/account');
      await page.waitForSelector('#appearance');
      await page.goto(srv.url + '/admin');
      await page.waitForSelector('main');
      await check(page, 'admin', { settle: 800 });
      await page.getByRole('tab', { name: 'Overview' }).click();
      await page.waitForSelector('[data-testid=durability]');
      await check(page, 'admin: overview (answer receipts)', { settle: 400 });
      // Shared rate limits that fell back to per-node limits (the test
      // server has no Redis, so the state is injected into the response).
      await page.route('**/api/v1/admin/overview', async (route) => {
        const res = await route.fetch();
        const body = await res.json();
        body.rate_limits = { mode: 'shared', reachable: false, fallback: true, requests: 18234, errors: 41, fallbacks: 903,
          last_error: 'redis: dial: dial tcp 10.0.4.12:6379: connect: connection refused', last_error_at: new Date().toISOString() };
        await route.fulfill({ response: res, json: body });
      });
      await page.getByRole('tab', { name: 'Usage' }).click();
      await page.getByRole('tab', { name: 'Overview' }).click();
      await page.waitForSelector('[data-testid=ratelimit][data-state=fallback]');
      await check(page, 'admin: overview (shared rate limits on per-node fallback)', { settle: 400 });
      await page.unroute('**/api/v1/admin/overview');
      await page.getByRole('tab', { name: 'Integrations' }).click();
      await page.waitForSelector('[role=tabpanel] table');
      await check(page, 'admin: integrations', { settle: 400 });
      await page.waitForSelector('.checks .summary');
      await page.locator('.checks button[aria-label^="Test:"]').first().click();
      await page.waitForSelector('.checks .test .pill', { timeout: 15000 });
      await check(page, 'admin: integration set-up checks (failing, tested)', { settle: 400 });
      await page.getByRole('tab', { name: 'Usage' }).click();
      await page.waitForSelector('[role=tabpanel] table');
      await check(page, 'admin: usage', { settle: 400 });
      // Settings: all sections (read-only, locked and secret fields), the
      // restart banner after saving a restart-only key, a search, and a
      // refused change with its error next to the field.
      const sv = await api(op, srv.url, 'GET', '/api/v1/admin/settings');
      await api(op, srv.url, 'PUT', '/api/v1/admin/settings', { version: sv.version, set: { 'live.max_participants': 4000 } });
      await page.getByRole('tab', { name: 'Settings' }).click();
      await page.waitForSelector('[data-key="mail.password"]');
      await page.waitForSelector('.banner');
      await check(page, 'admin: settings (sections, locked, secret, restart banner)', { settle: 500 });
      await page.fill('#settings-q', 'smtp');
      await check(page, 'admin: settings search', { settle: 300 });
      await page.fill('#settings-q', 'code length');
      await page.locator('[data-key="live.code_length"] input').fill('99');
      await page.locator('.bar .btn.primary').click();
      await page.waitForSelector('[data-key="live.code_length"] .errs');
      await check(page, 'admin: settings error state', { settle: 300 });
      await page.locator('.bar .btn', { hasText: 'Discard' }).click();
      await page.fill('#settings-q', '');
      const sv2 = await api(op, srv.url, 'GET', '/api/v1/admin/settings');
      await api(op, srv.url, 'PUT', '/api/v1/admin/settings', { version: sv2.version, reset: ['live.max_participants'] });
      // Units (ARIA tree), groups, and the participant sign-in page of an
      // exam-mode presentation (no IdP here, so its "unavailable" variant).
      const district = await api(op, srv.url, 'POST', '/api/v1/admin/units', { name: 'District' });
      await api(op, srv.url, 'POST', '/api/v1/admin/units', { name: 'School A', parent_id: district.id });
      await api(op, srv.url, 'POST', '/api/v1/admin/groups', { name: 'Teachers', unit_id: district.id });
      await page.goto(srv.url + '/admin');
      await page.click('role=tab[name="Units"]');
      await page.waitForSelector('[role=tree]');
      await check(page, 'admin: units', { settle: 500 });
      await page.click('role=tab[name="Groups"]');
      await page.waitForSelector('table');
      await check(page, 'admin: groups', { settle: 500 });
      // LMS integration (LTI 1.3): the admin tab with a registered platform
      // and its form, the launch view in its states (the server's answers
      // are mocked: a real launch needs a learning platform), the grades
      // panel of the results and the participant page of an LMS-only
      // presentation.
      await api(op, srv.url, 'POST', '/api/v1/admin/lti/platforms', {
        name: 'Moodle', issuer: 'https://moodle.school.example', client_id: 'plenum', deployments: ['1'],
        auth_url: 'https://moodle.school.example/mod/lti/auth.php', jwks_url: 'https://moodle.school.example/mod/lti/certs.php',
        token_url: 'https://moodle.school.example/mod/lti/token.php', nrps: true,
        // The setup runs once per theme against the same server: the
        // second pass finds the platform already registered.
      }).catch((e) => { if (!String(e).includes(': 409 ')) throw e; });
      await page.goto(srv.url + '/admin');
      await page.click('role=tab[name="LMS (LTI)"]');
      await page.waitForSelector('#lti-plat-h');
      await check(page, 'admin: LMS (LTI)', { settle: 500 });
      await page.getByRole('button', { name: 'Create registration link' }).click();
      await page.waitForSelector('#lti-reg-h ~ p[role=status]');
      await page.getByRole('button', { name: 'Register a platform' }).click();
      await page.waitForSelector('dialog[open] #lti-platform');
      await check(page, 'admin: LMS platform form', { settle: 400 });
      await page.keyboard.press('Escape');
      const lms = await op.newPage();
      const ref = { id: pres.id, title: pres.title, code: pres.code, quiz: 3, max_points: 3000 };
      const json = (body) => (route) => route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });
      await lms.route('**/api/v1/lti/presentations', json([ref, { ...ref, id: 'other', title: 'Second lesson', quiz: 0, max_points: 0 }]));
      for (const [name, hash, session] of [
        ['LMS launch: error', '#error=not_ready', null],
        ['LMS launch: cookie blocked, continue in a new window', '#relogin=x', null],
        ['LMS launch: deep linking picker', '#t=x', { role: 'deeplink', platform: 'Moodle', presentation: null, context: 'c', accept_lineitem: true }],
        ['LMS launch: instructor, link not set up', '#t=x', { role: 'instructor', platform: 'Moodle', presentation: null, context: 'c' }],
        ['LMS launch: instructor', '#t=x', { role: 'instructor', platform: 'Moodle', presentation: ref, context: 'c' }],
      ]) {
        await lms.unroute('**/api/v1/lti/session');
        if (session) await lms.route('**/api/v1/lti/session', json(session));
        await lms.goto(srv.url + '/embed/lti' + hash);
        await lms.waitForSelector('main#main section');
        await check(lms, name, { settle: 400 });
      }
      await lms.route(`**/api/v1/presentations/${pres.id}/lti`, json({
        enabled: true, max: 3000, questions: 3, counts: { sent: 1, pending: 1, failed: 1 },
        links: [{ id: 'l1', platform: 'Moodle', title: 'Week 1 quiz', context_title: 'Biology 1', gradable: true, can_grade: true, line_item: true, roster: true }],
        learners: [
          { link_id: 'l1', participant: 'p1', nickname: 'Brave Otter', status: 'sent', grade: { score_given: 2000, score_maximum: 3000, attempts: 1, sent_at: Date.now() }, answered: 3, pending_manual: 1, score: 2000, last_launch: Date.now() },
          { link_id: 'l1', participant: 'p2', nickname: 'Quiet Lynx', status: 'pending', grade: { attempts: 1, last_error: 'HTTP 503' }, answered: 2, pending_manual: 0, score: 1000, last_launch: Date.now() },
          { link_id: 'l1', participant: 'p3', nickname: 'Swift Heron', status: 'failed', grade: { attempts: 8, last_error: 'HTTP 404' }, answered: 1, pending_manual: 0, score: 0, last_launch: Date.now() },
        ],
      }));
      await lms.route(`**/api/v1/presentations/${pres.id}/lti/roster*`, json([
        { name: 'Ada Lovelace', learner: true, participated: true }, { learner: true, participated: false }, { name: 'Teacher', learner: false, participated: false },
      ]));
      await lms.goto(srv.url + '/results/' + pres.id);
      await lms.waitForSelector('#lti-grades-h');
      await lms.getByRole('button', { name: 'Course roster' }).click();
      await lms.waitForSelector('caption:not(.sr-only)');
      await check(lms, 'results: grades in the LMS', { settle: 600 });
      await lms.close();
      const ltiPres = await api(op, srv.url, 'POST', '/api/v1/presentations/import', { ...deck(media.url, clip.url), settings: { participant_access: 'lti' } });
      const ltiCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const ltiPhone = await ltiCtx.newPage();
      await ltiPhone.goto(srv.url + '/j/' + ltiPres.code);
      await ltiPhone.waitForSelector('.signin');
      await check(ltiPhone, 'participant: open from the course (LMS only)');
      await ltiCtx.close();
      await api(op, srv.url, 'DELETE', `/api/v1/presentations/${ltiPres.id}`);
      const exam = await api(op, srv.url, 'POST', '/api/v1/presentations/import', { ...deck(media.url, clip.url), settings: { participant_access: 'sso' } });
      const examCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const examPhone = await examCtx.newPage();
      await examPhone.goto(srv.url + '/j/' + exam.code);
      await examPhone.waitForSelector('.signin');
      await check(examPhone, 'participant: sign-in required (exam mode)');
      await examCtx.close();
      await api(op, srv.url, 'DELETE', `/api/v1/presentations/${exam.id}`);
      // QR-only joining: the screen before and after the start, joining
      // through the QR link, and a dead link.
      const qrp = await api(op, srv.url, 'POST', '/api/v1/presentations/import', { ...deck(media.url, clip.url), settings: { join_qr_only: true, show_join_bar: true } });
      const qrScr = await op.newPage();
      await qrScr.goto(srv.url + '/screen/' + qrp.id);
      await qrScr.waitForSelector('.hero-qr img');
      await check(qrScr, 'screen: QR-only (starting soon)', { settle: 600 });
      await api(op, srv.url, 'POST', `/api/v1/presentations/${qrp.id}/live`, { action: 'start' });
      await qrScr.waitForSelector('.joinbar.qronly img');
      await check(qrScr, 'screen: QR-only join bar', { settle: 600 });
      await qrScr.close();
      const qrInfo = await api(op, srv.url, 'GET', `/api/v1/presentations/${qrp.id}/join`);
      const qrCtx = await browser.newContext({ ...ctxOpts, viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
      const qrPhone = await qrCtx.newPage();
      await qrPhone.goto(srv.url + '/q#zzzzzzzzzzzzzzzz');
      await qrPhone.waitForSelector('main h1');
      await check(qrPhone, 'QR join: invalid link');
      await qrPhone.goto(qrInfo.qr_url);
      await qrPhone.waitForURL(/\/j\//);
      await qrPhone.waitForSelector('main');
      await check(qrPhone, 'participant: joined via QR link', { settle: 1000 });
      await qrCtx.close();
      await api(op, srv.url, 'POST', `/api/v1/presentations/${qrp.id}/live`, { action: 'stop' });
      await api(op, srv.url, 'DELETE', `/api/v1/presentations/${qrp.id}`);
      await soundChecks(browser, op, srv, ctxOpts);
      await linkChecks(browser, op, srv, ctxOpts);
      await sessionChecks(browser, op, srv, ctxOpts);
      await replyChecks(browser, op, srv, ctxOpts);
      await tourChecks(browser, srv, ctxOpts);
      await signInChecks(browser, op, srv, ctxOpts);
      await reactionChecks(browser, op, srv, ctxOpts);
      await avatarChecks(browser, op, srv, ctxOpts);
      await scopeChecks(browser, op, srv);
      await effectChecks(browser, op, srv, ctxOpts);
      await versionChecks(browser, op, srv, ctxOpts);
      await slideHistoryChecks(browser, op, srv, ctxOpts);
      await helpChecks(browser, op, srv, ctxOpts);
      await fx2Checks(browser, op, srv, ctxOpts);
      await logoChecks(browser, op, srv, ctxOpts);
      await quizgenChecks(browser, op, srv, ctxOpts);
      await cohostChecks(browser, op, srv, ctxOpts);
      await bgChecks(browser, op, srv, ctxOpts);
      // Compliance tabs (legal holds, trash, approvals, audit integrity).
      const tabs = page.locator('[role=tab]');
      for (let i = 3; i < (await tabs.count()); i++) {
        await tabs.nth(i).click();
        await check(page, `admin tab ${i}`, { settle: 500 });
      }
      await api(op, srv.url, 'POST', `/api/v1/presentations/${pres.id}/live`, { action: 'stop' });
      await api(op, srv.url, 'DELETE', `/api/v1/presentations/${pres.id}`);
      await op.close();
    }
  } finally {
    await browser.close();
    srv.stop();
  }
  const bad = results.flatMap((r) => r.violations.filter((v) => impacts.indexOf(v.impact) >= failFrom).map((v) => `${r.page}: ${v.id}`));
  if (process.env.A11Y_REPORT) writeFileSync(process.env.A11Y_REPORT, JSON.stringify(results, null, 2));
  const warnings = results.reduce((n, r) => n + r.violations.length, 0) - bad.length;
  console.log(`\n${results.length} views checked, ${bad.length} blocking violation(s), ${warnings} warning(s).`);
  if (bad.length) {
    failed = true;
    console.log('Blocking:\n  ' + bad.join('\n  '));
  }
  process.exit(failed ? 1 : 0);
}

main().catch((e) => {
  console.error(e);
  process.exit(2);
});
