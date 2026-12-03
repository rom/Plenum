#!/usr/bin/env node
// Regenerates the screenshots in docs/screenshots/usage/ that illustrate
// docs/USAGE.md. Like a11y/run.mjs it builds the server, starts it on a free
// port with a throwaway SQLite database, seeds fictional content through the
// API (presentations, simulated participants, colleagues, units, holds…) and
// drives the web app with Playwright (Chromium):
//
//   npm run screenshots            (or: make screenshots from the repo root)
//
// Options (environment): PLENUM_BIN (use this server binary instead of
// building one), SHOTS_OUT (write somewhere else than docs/screenshots/usage),
// SHOTS_ONLY=name,name (only write these screenshots; the seeding still runs),
// SHOTS_RAW=1 (skip the PNG optimisation).
//
// Desktop views are captured at 1440×900 CSS pixels with deviceScaleFactor 2,
// phone views with Playwright's Pixel 7 emulation. Afterwards every PNG is
// scaled down and palette-quantised by optimise.py (needs python3 with
// Pillow) or pngquant, whichever is available, to keep the repository small.
//
// The server's public_url is http://live.example.org and Chromium reaches
// it through the server itself, used as an HTTP proxy, so join links, QR
// codes and the join bar show that address instead of 127.0.0.1:port.
// All names, organisations and e-mail addresses are made up (example.org).

import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium, devices } from 'playwright';

const here = dirname(fileURLToPath(import.meta.url));
const repo = resolve(here, '..', '..');
const out = resolve(process.env.SHOTS_OUT || join(repo, 'docs', 'screenshots', 'usage'));
const only = process.env.SHOTS_ONLY ? new Set(process.env.SHOTS_ONLY.split(',').map((s) => s.trim())) : null;
const written = [];
const PUBLIC_URL = 'http://live.example.org';
let DIRECT = '';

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
  const dir = mkdtempSync(join(tmpdir(), 'plenum-shots-'));
  let proc = null;
  const stop = () => {
    if (proc && proc.exitCode === null) proc.kill('SIGTERM');
    rmSync(dir, { recursive: true, force: true });
  };
  try {
    let bin = process.env.PLENUM_BIN;
    if (!bin) {
      bin = join(dir, 'plenum');
      const b = spawnSync('go', ['build', '-o', bin, './cmd/plenum'], { cwd: repo, stdio: 'inherit', env: { ...process.env, CGO_ENABLED: '0' } });
      if (b.status !== 0) throw new Error('go build failed');
    }
    const port = await freePort();
    // The browser reaches the server through it as an HTTP proxy, so join
    // links, QR codes and the join bar show a tidy fictional address.
    const direct = `http://127.0.0.1:${port}`;
    const url = PUBLIC_URL;
    const email = 'robin.admin@example.org';
    const password = 'a fictional passphrase for screenshots';
    const cfg = join(dir, 'shots.yaml');
    writeFileSync(
      cfg,
      [
        'server:',
        `  listen: 127.0.0.1:${port}`,
        `  public_url: ${url}`,
        'database:',
        '  driver: sqlite',
        `  dsn: file:${join(dir, 'shots.db')}`,
        'auth:',
        '  cookie_secure: false',
        '  require_mfa_roles: []',
        '  bootstrap_admin:',
        `    email: ${email}`,
        `    password: ${password}`,
        // OIDC is "configured" (discovery is lazy and never runs here) so
        // the exam-mode sign-in page shows its normal variant.
        '  oidc:',
        '    enabled: true',
        '    name: Example SSO',
        '    issuer: https://sso.example.org',
        '    client_id: plenum-screenshots',
        `    redirect_url: ${url}/api/v1/auth/oidc/callback`,
        'rate_limit:',
        '  enabled: false',
        'hardening:',
        `  data_dir: ${dir}`,
        '  landlock: "off"',
        '  seccomp: "off"',
        'logging:',
        '  level: warn',
        '',
      ].join('\n'),
    );
    proc = spawn(bin, ['serve', '-config', cfg], { stdio: ['ignore', 'inherit', 'inherit'] });
    for (let i = 0; i < 150; i++) {
      try {
        const r = await fetch(direct + '/readyz');
        if (r.ok) break;
      } catch {
        /* not up yet */
      }
      if (proc.exitCode !== null) throw new Error('server exited early');
      await new Promise((r) => setTimeout(r, 200));
    }
    return { url, direct, email, password, stop };
  } catch (e) {
    stop();
    throw e;
  }
}

// ---------------------------------------------------------------- helpers

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// Operator API calls run inside the browser (fetch in a page of the
// signed-in context), so they use its session cookie and the proxy.
async function api(ctx, url, method, path, body) {
  const page = ctx.pages()[0];
  const raw = Buffer.isBuffer(body) ? body.toString('base64') : null;
  const r = await page.evaluate(
    async ([method, path, body, raw]) => {
      const me = await (await fetch('/api/v1/auth/me')).json();
      const headers = { 'X-CSRF-Token': me.csrf };
      let data;
      if (raw) {
        headers['Content-Type'] = 'image/png';
        data = Uint8Array.from(atob(raw), (c) => c.charCodeAt(0));
      } else if (body !== undefined && body !== null) {
        headers['Content-Type'] = 'application/json';
        data = JSON.stringify(body);
      }
      const res = await fetch(path, { method, headers, body: data });
      return { ok: res.ok, status: res.status, text: await res.text() };
    },
    [method, path, body ?? null, raw],
  );
  if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${r.text}`);
  return r.status === 204 || !r.text ? null : JSON.parse(r.text);
}

// Simulated participants talk to the participant API directly: much
// lighter than one browser per person.
async function pjson(url, path, body, token) {
  const headers = { 'Content-Type': 'application/json', Origin: url };
  if (token) headers['X-Participant'] = token;
  headers['Idempotency-Key'] = 'shots-' + Math.random().toString(36).slice(2) + Date.now();
  const res = await fetch(DIRECT + path, { method: 'POST', headers, body: JSON.stringify(body) });
  if (!res.ok) throw new Error(`POST ${path}: ${res.status} ${await res.text()}`);
  return res.status === 204 ? null : res.json();
}

async function crowd(url, code, n, names = []) {
  const people = [];
  for (let i = 0; i < n; i++) {
    const j = await pjson(url, '/api/v1/join', { code });
    if (names[i]) await pjson(url, `/api/v1/live/${code}/nickname`, { nickname: names[i] }, j.token);
    people.push(j.token);
  }
  return people;
}

const answer = (url, code, token, slideId, a) => pjson(url, `/api/v1/live/${code}/respond`, { slide_id: slideId, answer: a }, token);

// pick(i, [[id, weight], …]) spreads answers deterministically by weight.
function pick(i, weighted) {
  const total = weighted.reduce((s, [, w]) => s + w, 0);
  let x = (i * 7919) % total;
  for (const [id, w] of weighted) {
    if (x < w) return id;
    x -= w;
  }
  return weighted[0][0];
}

async function shot(page, name, opts = {}) {
  if (only && !only.has(name)) return;
  await page.waitForTimeout(opts.settle ?? 600);
  const file = join(out, name + '.png');
  if (opts.locator) await opts.locator.screenshot({ path: file, animations: 'disabled' });
  else await page.screenshot({ path: file, fullPage: !!opts.fullPage, animations: 'disabled' });
  written.push(file);
  console.log('  wrote', name + '.png');
}

// Simple, clearly illustrative pictures for the image-choice slide,
// drawn as SVG and rendered to PNG in the browser.
const SEASONS = {
  spring: `<rect width="400" height="300" fill="#dff3ff"/><circle cx="330" cy="60" r="34" fill="#ffd66b"/><path d="M0 220 Q120 160 240 210 T400 200 V300 H0Z" fill="#8fd18a"/><g fill="#f7a8c4"><circle cx="90" cy="150" r="26"/><circle cx="115" cy="135" r="24"/><circle cx="70" cy="130" r="22"/></g><rect x="88" y="160" width="10" height="55" fill="#7a5537"/><g fill="#fff"><circle cx="230" cy="245" r="6"/><circle cx="260" cy="255" r="6"/><circle cx="300" cy="240" r="6"/></g>`,
  summer: `<rect width="400" height="300" fill="#7cc8f2"/><circle cx="80" cy="70" r="40" fill="#ffcf3a"/><rect y="190" width="400" height="60" fill="#2f86c9"/><rect y="245" width="400" height="55" fill="#f1d9a0"/><path d="M250 190 L290 120 L330 190Z" fill="#ffffff"/><rect x="288" y="120" width="4" height="70" fill="#6b4b2a"/>`,
  autumn: `<rect width="400" height="300" fill="#f6e3c7"/><path d="M0 230 Q200 190 400 230 V300 H0Z" fill="#c98a4b"/><g><rect x="95" y="150" width="12" height="80" fill="#6b4226"/><circle cx="101" cy="130" r="45" fill="#e2702c"/><rect x="265" y="160" width="12" height="70" fill="#6b4226"/><circle cx="271" cy="140" r="40" fill="#c9452b"/></g><g fill="#e09a2d"><circle cx="180" cy="250" r="7"/><circle cx="210" cy="262" r="6"/><circle cx="330" cy="255" r="7"/></g>`,
  winter: `<rect width="400" height="300" fill="#cfd9e6"/><path d="M0 210 Q200 170 400 210 V300 H0Z" fill="#ffffff"/><path d="M120 210 L160 120 L200 210Z" fill="#2f6b4f"/><path d="M250 215 L285 140 L320 215Z" fill="#2f6b4f"/><g fill="#ffffff"><circle cx="60" cy="50" r="4"/><circle cx="140" cy="80" r="4"/><circle cx="230" cy="40" r="4"/><circle cx="330" cy="90" r="4"/><circle cx="370" cy="30" r="4"/></g>`,
};

async function seasonImages(browser) {
  const p = await browser.newPage({ viewport: { width: 400, height: 300 } });
  const pngs = {};
  for (const [k, svg] of Object.entries(SEASONS)) {
    await p.setContent(`<html><body style="margin:0"><svg xmlns="http://www.w3.org/2000/svg" width="400" height="300" viewBox="0 0 400 300">${svg}</svg></body></html>`);
    pngs[k] = await p.screenshot({ type: 'png' });
  }
  await p.close();
  return pngs;
}

// ---------------------------------------------------------------- content

const opt = (...l) => l.map((label, i) => ({ id: 'o' + i, label }));

function planningDeck(img) {
  return {
    title: 'Spring planning day',
    settings: {
      theme: 'ocean',
      language: 'en',
      show_join_bar: true,
      qa_enabled: true,
      qa_moderation: true,
      reactions: true,
      nicknames: true,
      teams: {
        enabled: true,
        assign: 'auto',
        scoring: 'average',
        teams: [
          { id: 'otters', name: 'Otters', color: '#2563EB' },
          { id: 'herons', name: 'Herons', color: '#DC2626' },
          { id: 'foxes', name: 'Foxes', color: '#059669' },
        ],
      },
    },
    slides: [
      { id: 'welcome', type: 'content', title: 'Welcome to the spring planning day', body: 'Join on your phone with the code below. No app, no login.', notes: 'Introduce the day; remind people answers are anonymous.' },
      { id: 'day', type: 'multiple_choice', title: 'Which day suits the next workshop?', options: opt('Monday', 'Wednesday', 'Friday'), timer: 60, notes: 'Close voting when the timer ends, then show results.' },
      { id: 'word', type: 'word_cloud', title: 'One word for this term', max_entries: 3, merge_words: true },
      {
        id: 'season',
        type: 'image_choice',
        title: 'When should we hold the team day?',
        options: [
          { id: 'spring', label: 'Spring', image: img.spring, alt: 'Blossoming tree on a green hill' },
          { id: 'summer', label: 'Summer', image: img.summer, alt: 'Sailing boat on a blue sea under a bright sun' },
          { id: 'autumn', label: 'Autumn', image: img.autumn, alt: 'Orange and red trees with fallen leaves' },
          { id: 'winter', label: 'Winter', image: img.winter, alt: 'Snowy hills with two fir trees' },
        ],
      },
      { id: 'coffee', type: 'slider', title: 'How many cups of coffee does the staff room brew per day?', min_value: 0, max_value: 200, step: 5, unit: 'cups', min_label: 'None', max_label: 'Rivers of it', correct_value: 120, tolerance: 15 },
      { id: 'change', type: 'open_text', title: 'What should we change next term?', max_entries: 2 },
      { id: 'confidence', type: 'scale', title: 'How ready do you feel?', scale_min: 1, scale_max: 5, min_label: 'Not at all', max_label: 'Completely', options: [{ id: 'plan', label: 'The new timetable' }, { id: 'tools', label: 'The new tools' }] },
      { id: 'q1', type: 'quiz', title: 'Which planet is closest to the sun?', options: opt('Venus', 'Mercury', 'Mars', 'Earth'), correct: ['o1'], time_limit: 20, points: 1000 },
      { id: 'q2', type: 'quiz', title: 'How many sides does a hexagon have?', options: opt('Five', 'Six', 'Eight'), correct: ['o1'], time_limit: 20, points: 1000 },
      { id: 'board', type: 'leaderboard', title: 'Leaderboard' },
      { id: 'qa', type: 'qa', title: 'Questions for the planning team' },
    ],
  };
}

function surveyDeck() {
  return {
    title: 'Open day visitor survey',
    settings: { theme: 'light', language: 'en', pace: 'audience', hide_results: true },
    slides: [
      {
        id: 'role',
        type: 'multiple_choice',
        title: 'What brings you to the open day?',
        options: [
          { id: 'student', label: 'I want to study here' },
          { id: 'parent', label: 'I am a parent or guardian' },
          { id: 'other', label: 'Just looking around' },
        ],
        branching: { rules: [{ option: 'parent', goto: 'parents' }, { option: 'other', goto: 'overall' }], otherwise: 'courses' },
      },
      { id: 'courses', type: 'ranking', title: 'Which courses interest you most?', options: opt('Marine biology', 'Woodwork', 'Music production', 'Robotics'), branching: { otherwise: 'overall' } },
      { id: 'parents', type: 'open_text', title: 'What would you like to know as a parent?' },
      { id: 'overall', type: 'scale', title: 'How was your visit?', scale_min: 1, scale_max: 5, min_label: 'Poor', max_label: 'Great', options: [{ id: 'visit', label: 'Overall' }], branching: { rules: [{ option: 'visit', max: 2, goto: 'improve' }], otherwise: '@end' } },
      { id: 'improve', type: 'open_text', title: 'What should we improve?' },
    ],
  };
}

function courseDeck() {
  return {
    title: 'Beekeeping for beginners: course feedback',
    settings: { theme: 'summer', language: 'en' },
    slides: [
      { id: 'rate', type: 'scale', title: 'Rate the course', scale_min: 1, scale_max: 5, min_label: 'Poor', max_label: 'Excellent', options: [{ id: 'content', label: 'Content' }, { id: 'teacher', label: 'Teacher' }, { id: 'pace', label: 'Pace' }] },
      { id: 'recommend', type: 'multiple_choice', title: 'Would you recommend the course?', options: [{ id: 'yes', label: 'Yes' }, { id: 'maybe', label: 'Maybe' }, { id: 'no', label: 'No' }] },
      { id: 'word', type: 'word_cloud', title: 'One word about the course' },
    ],
  };
}

function examDeck() {
  return {
    title: 'Chemistry 2: end-of-term test',
    settings: { theme: 'light', language: 'en', participant_access: 'sso', access_domains: ['students.example.org'] },
    slides: [{ type: 'quiz', title: 'Which gas do plants take in?', options: opt('Oxygen', 'Carbon dioxide', 'Helium'), correct: ['o1'], time_limit: 60 }],
  };
}

const NICKS = ['Brave Otter', 'Calm Heron', 'Swift Fox', 'Quiet Lynx', 'Merry Seal', 'Bold Puffin', 'Keen Hare', 'Wise Owl', 'Sunny Elk', 'Lucky Wren', 'Clever Mink', 'Happy Moose'];
const WORDS = ['focus', 'growth', 'fika', 'teamwork', 'balance', 'curiosity', 'focus', 'calm', 'growth', 'outdoors', 'fika', 'focus', 'courage', 'teamwork', 'joy', 'growth', 'clarity', 'fika', 'balance', 'focus'];
const IDEAS = [
  'Shorter meetings on Mondays',
  'More time for joint planning',
  'A quiet room for focused work',
  'Outdoor lessons once a week',
  'Share lesson plans in one place',
  'Fewer e-mails, more short check-ins',
  'Buddy system for new colleagues',
];

// ---------------------------------------------------------------- main

async function main() {
  mkdirSync(out, { recursive: true });
  if (!only) for (const f of readdirSync(out)) if (f.endsWith('.png')) rmSync(join(out, f));
  const srv = await startServer();
  // Ctrl+C or a kill still stops the server and removes its data directory.
  for (const sig of ['SIGINT', 'SIGTERM']) {
    process.once(sig, () => {
      srv.stop();
      process.exit(130);
    });
  }
  DIRECT = srv.direct;
  let browser;
  try {
    browser = await chromium.launch({ proxy: { server: srv.direct } });
  } catch (e) {
    srv.stop();
    throw e;
  }
  try {
    await run(srv, browser);
  } finally {
    await browser.close().catch(() => {});
    srv.stop();
  }
  optimise();
  console.log(`\n${written.length} screenshot(s) in ${out}`);
}

async function run(srv, browser) {
  const { url } = srv;
  // Every context, including its API requests (ctx.request), goes through
  // the server as a proxy; see startServer.
  const proxy = { server: srv.direct };
  const desktop = { proxy, viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2, reducedMotion: 'reduce', colorScheme: 'light', locale: 'en-GB' };
  const phoneOpts = { ...devices['Pixel 7'], proxy, reducedMotion: 'reduce', colorScheme: 'light', locale: 'en-GB' };

  // -- sign in as the administrator and seed everything
  const op = await browser.newContext(desktop);
  const page = await op.newPage();
  page.on('pageerror', (e) => console.log('   page error:', e.message));
  await page.goto(url + '/login');
  await page.fill('input[type=email]', srv.email);
  await page.fill('input[type=password]', srv.password);
  await page.press('input[type=password]', 'Enter');
  await page.waitForURL(/dashboard/);

  const me = await api(op, url, 'GET', '/api/v1/auth/me');
  const myId = me.user?.id ?? me.id;
  await api(op, url, 'PUT', `/api/v1/admin/users/${myId}`, { name: 'Robin Admin', role: 'admin', disabled: false }).catch((e) => console.log('   (name)', e.message));
  const colleagues = [
    ['alex.teacher@example.org', 'Alex Teacher', 'presenter'],
    ['sam.coordinator@example.org', 'Sam Coordinator', 'presenter'],
    ['jo.analyst@example.org', 'Jo Analyst', 'analyst'],
    ['kim.principal@example.org', 'Kim Principal', 'presenter'],
  ];
  const users = {};
  for (const [email, name, role] of colleagues) users[email] = await api(op, url, 'POST', '/api/v1/admin/users', { email, name, role, password: 'another fictional passphrase' });

  const img = {};
  for (const [k, png] of Object.entries(await seasonImages(browser))) img[k] = (await api(op, url, 'POST', '/api/v1/media', png)).url;

  const planning = await api(op, url, 'POST', '/api/v1/presentations/import', planningDeck(img));
  const survey = await api(op, url, 'POST', '/api/v1/presentations/import', surveyDeck());
  const course = await api(op, url, 'POST', '/api/v1/presentations/import', courseDeck());
  const extra = [];
  for (const [template, title] of [
    ['workshop-retro', 'Sprint 12 retrospective'],
    ['nordic-quiz', 'Friday quiz'],
    ['all-hands-pulse', 'All-staff meeting, December'],
    ['training-evaluation', 'First-aid training evaluation'],
  ]) {
    extra.push(await api(op, url, 'POST', '/api/v1/presentations', { template, title }));
  }

  // Folders and tags on the dashboard.
  const fStaff = await api(op, url, 'POST', '/api/v1/folders', { name: 'Staff meetings' });
  const fCourses = await api(op, url, 'POST', '/api/v1/folders', { name: 'Courses' });
  const fOpen = await api(op, url, 'POST', '/api/v1/folders', { name: 'Open day' });
  const file = async (p, folder, tags) => {
    if (folder) await api(op, url, 'PUT', `/api/v1/presentations/${p.id}/folder`, { folder_id: folder.id });
    if (tags) await api(op, url, 'PUT', `/api/v1/presentations/${p.id}/tags`, { tags });
  };
  await file(planning, fStaff, ['planning', 'spring']);
  await file(course, fCourses, ['feedback', 'beekeeping']);
  await file(survey, fOpen, ['open day', 'survey']);
  await file(extra[0], fStaff, ['retro']);
  await file(extra[1], null, ['quiz']);
  await file(extra[2], fStaff, ['all-hands']);
  await file(extra[3], fCourses, ['feedback']);

  // Sharing: a colleague edits, a group views.
  await api(op, url, 'POST', `/api/v1/presentations/${planning.id}/access`, { email: 'alex.teacher@example.org', role: 'editor' });
  await api(op, url, 'POST', `/api/v1/presentations/${planning.id}/access`, { email: 'sam.coordinator@example.org', role: 'co-owner' });

  // Units, groups and a unit admin.
  const town = await api(op, url, 'POST', '/api/v1/admin/units', { name: 'Harbour Valley (example municipality)' });
  const north = await api(op, url, 'POST', '/api/v1/admin/units', { name: 'North District', parent_id: town.id });
  const south = await api(op, url, 'POST', '/api/v1/admin/units', { name: 'South District', parent_id: town.id });
  const oak = await api(op, url, 'POST', '/api/v1/admin/units', { name: 'Oak Lane School', parent_id: north.id });
  await api(op, url, 'POST', '/api/v1/admin/units', { name: 'Birch Hill School', parent_id: north.id });
  await api(op, url, 'POST', '/api/v1/admin/units', { name: 'Seaside College', parent_id: south.id });
  await api(op, url, 'PUT', `/api/v1/admin/users/${users['alex.teacher@example.org'].id}/unit`, { unit_id: oak.id });
  await api(op, url, 'PUT', `/api/v1/admin/users/${users['kim.principal@example.org'].id}/unit`, { unit_id: north.id });
  await api(op, url, 'POST', '/api/v1/admin/unit-admins', { unit_id: north.id, email: 'kim.principal@example.org' });
  const teachers = await api(op, url, 'POST', '/api/v1/admin/groups', { name: 'Maths teachers', unit_id: oak.id });
  await api(op, url, 'POST', `/api/v1/admin/groups/${teachers.id}/members`, { email: 'alex.teacher@example.org' });
  await api(op, url, 'POST', '/api/v1/admin/groups', { name: 'Student council advisers', unit_id: north.id });
  await api(op, url, 'POST', `/api/v1/presentations/${planning.id}/access/groups`, { group_id: teachers.id, role: 'viewer' }).catch((e) => console.log('   (group share)', e.message));

  // Organisation templates.
  await api(op, url, 'POST', `/api/v1/presentations/${course.id}/publish`, { title: 'Course feedback (3 questions)', description: 'A short end-of-course check: ratings, recommendation and one word.', category: 'training' });
  const surveyTpl = await api(op, url, 'POST', `/api/v1/presentations/${survey.id}/publish`, { title: 'Open day visitor survey', description: 'Self-paced survey with skip logic for visitors and parents.', category: 'survey' });
  await api(op, url, 'PUT', `/api/v1/gallery/${surveyTpl.id}`, { featured: true });
  await api(op, url, 'POST', `/api/v1/presentations/${extra[0].id}/publish`, { title: 'Team retrospective', description: 'What went well, what to improve, and actions.', category: 'retrospective' });
  await api(op, url, 'POST', `/api/v1/presentations/${extra[1].id}/publish`, { title: 'Friday quiz', description: 'Timed quiz with a leaderboard.', category: 'quiz' });

  // A legal hold, so the compliance tab has content.
  await api(op, url, 'POST', '/api/v1/admin/holds', { target_type: 'presentation', target_id: extra[2].id, reason: 'Records request about the December staff meeting', case_ref: 'CASE-2026-041' });

  // -- analytics over time: three runs of the course feedback
  const courseFull = await api(op, url, 'GET', `/api/v1/presentations/${course.id}`);
  const runs = [
    { label: 'Autumn 2025', cohort: 'Evening group', n: 9, good: 0.55 },
    { label: 'Spring 2026', cohort: 'Day group', n: 12, good: 0.7 },
    { label: 'Autumn 2026', cohort: 'Evening group', n: 11, good: 0.85 },
  ];
  for (let r = 0; r < runs.length; r++) {
    const run = runs[r];
    if (r > 0) await api(op, url, 'POST', `/api/v1/presentations/${course.id}/sessions`, { label: run.label, cohort: run.cohort });
    else await api(op, url, 'POST', `/api/v1/presentations/${course.id}/live`, { action: 'start' });
    if (r > 0) await api(op, url, 'POST', `/api/v1/presentations/${course.id}/live`, { action: 'start' });
    const ppl = await crowd(url, courseFull.code, run.n);
    for (let s = 0; s < courseFull.slides.length; s++) {
      const sl = courseFull.slides[s];
      await api(op, url, 'POST', `/api/v1/presentations/${course.id}/live`, { action: 'goto', index: s });
      for (let i = 0; i < ppl.length; i++) {
        const good = (i + 1) / ppl.length <= run.good;
        let a;
        if (sl.type === 'scale') a = { scores: { content: good ? 5 - (i % 2) : 3, teacher: good ? 5 : 4 - (i % 2), pace: good ? 4 : 2 + (i % 2) } };
        else if (sl.type === 'multiple_choice') a = { choices: [good ? 'yes' : i % 2 ? 'maybe' : 'no'] };
        else a = { words: [['buzzing', 'sweet', 'hands-on', 'calm', 'honey', 'sticky'][(i + r) % 6]] };
        await answer(url, courseFull.code, ppl[i], sl.id, a);
      }
    }
    await api(op, url, 'POST', `/api/v1/presentations/${course.id}/live`, { action: 'stop' });
  }
  const an = await api(op, url, 'GET', `/api/v1/presentations/${course.id}/analytics`);
  const first = (an.sessions ?? []).find((s) => s.seq === 1);
  if (first) await api(op, url, 'PUT', `/api/v1/presentations/${course.id}/sessions/${first.id}`, { label: runs[0].label, cohort: runs[0].cohort });

  // -- the planning day, live
  const pl = await api(op, url, 'GET', `/api/v1/presentations/${planning.id}`);
  const code = pl.code;
  const idx = (id) => pl.slides.findIndex((s) => s.id === id);
  const live = (action, extra = {}) => api(op, url, 'POST', `/api/v1/presentations/${planning.id}/live`, { action, ...extra });
  await live('start');
  const crowdTokens = await crowd(url, code, 23, NICKS);

  // ===================================================== dashboard & editor
  console.log('dashboard and editor');
  await page.goto(url + '/dashboard');
  await page.waitForSelector('.pcard');
  await shot(page, 'dashboard', { settle: 1000 });

  await page.click('.create .tile:nth-child(2)');
  await page.waitForSelector('dialog[open]');
  await page.getByRole('button', { name: /Organisation/ }).click();
  await page.waitForSelector('dialog[open] .item');
  await shot(page, 'templates-organisation', { settle: 1000 });
  await page.keyboard.press('Escape');

  await page.goto(url + '/edit/' + planning.id);
  await page.waitForSelector('main aside.list');
  await page.getByText('Which day suits the next workshop?', { exact: true }).first().click();
  await shot(page, 'editor-multiple-choice', { settle: 1200 });
  await page.getByText('When should we hold the team day?', { exact: true }).first().click();
  await shot(page, 'editor-image-choice', { settle: 1200 });
  await page.getByText('How many cups of coffee does the staff room brew per day?', { exact: true }).first().click();
  await shot(page, 'editor-slider', { settle: 1200 });

  await page.getByRole('button', { name: /^Share/ }).first().click();
  await page.waitForSelector('dialog[open]');
  await shot(page, 'share-dialog', { settle: 1000 });
  await page.keyboard.press('Escape');

  await page.goto(url + '/edit/' + survey.id);
  await page.waitForSelector('main aside.list');
  await page.getByText('What brings you to the open day?', { exact: true }).first().click();
  await page.waitForTimeout(600);
  // Scroll the properties panel (not the page) to the skip logic box.
  const inPanel = async (sel) => {
    await page.evaluate((q) => {
      const el = document.querySelector(q);
      if (el) el.scrollIntoView({ block: 'start' });
      el?.closest('section.props')?.scrollBy(0, -90);
      window.scrollTo(0, 0);
    }, sel);
  };
  await inPanel('fieldset.branching');
  await shot(page, 'editor-skip-logic', { settle: 800 });
  await page.getByRole('tab', { name: /Settings/ }).click();
  await inPanel('details.flow');
  await shot(page, 'editor-flow-overview', { settle: 800 });

  // ===================================================== live session
  console.log('live session');
  // The big screen needs the presenter's session: a second page of the same context.
  const screen = await op.newPage();
  await screen.setViewportSize({ width: 1280, height: 720 });
  await screen.goto(url + '/screen/' + planning.id);
  await screen.waitForSelector('.screen-root');

  // Join by code on a phone.
  const phoneCtx = await browser.newContext(phoneOpts);
  const phone = await phoneCtx.newPage();
  phone.on('pageerror', (e) => console.log('   phone error:', e.message));
  await phone.goto(url + '/');
  await phone.waitForSelector('#code');
  await phone.fill('#code', code.slice(0, 3) + ' ' + code.slice(3));
  await shot(phone, 'phone-join');
  await phone.press('#code', 'Enter');
  await phone.waitForSelector('main');
  const nick = phone.locator('[role=dialog][aria-modal=true]');
  await nick.first().waitFor({ timeout: 5000 }).catch(() => {});
  if (await nick.count()) {
    await nick.locator('input').first().fill('Curious Badger');
    await nick.locator('button.primary').first().click();
    await phone.waitForSelector('[role=dialog][aria-modal=true]', { state: 'detached' }).catch(() => {});
  }

  // Multiple choice with a voting timer and live results.
  await live('goto', { index: idx('day') });
  await live('timer_start');
  await phone.waitForSelector('main button.choice');
  await shot(phone, 'phone-multiple-choice', { settle: 800 });
  for (let i = 0; i < crowdTokens.length; i++) await answer(url, code, crowdTokens[i], 'day', { choices: [pick(i, [['o0', 5], ['o1', 11], ['o2', 7]])] });
  await phone.locator('main button.choice').nth(1).click();
  await shot(phone, 'phone-vote-registered', { settle: 1200 });

  await page.goto(url + '/present/' + planning.id);
  await page.waitForSelector('main');
  await shot(page, 'presenter-live-results', { settle: 1500 });
  await shot(screen, 'screen-results', { settle: 1500 });
  await api(op, url, 'POST', `/api/v1/presentations/${planning.id}/projector`, { enabled: true });
  await shot(screen, 'screen-projector-mode', { settle: 1500 });
  await api(op, url, 'POST', `/api/v1/presentations/${planning.id}/projector`, { enabled: false });
  await live('timer_stop');

  // Word cloud answered by the crowd (for the results page).
  await live('goto', { index: idx('word') });
  for (let i = 0; i < crowdTokens.length; i++) await answer(url, code, crowdTokens[i], 'word', { words: [WORDS[i % WORDS.length], WORDS[(i * 3 + 1) % WORDS.length]] });

  // Image choice on the phone.
  await live('goto', { index: idx('season') });
  await phone.waitForSelector('main button.pic');
  for (let i = 0; i < crowdTokens.length; i++) await answer(url, code, crowdTokens[i], 'season', { choices: [pick(i, [['spring', 6], ['summer', 9], ['autumn', 5], ['winter', 3]])] });
  await shot(phone, 'phone-image-choice', { settle: 1000 });

  // Slider with a hidden target.
  await live('goto', { index: idx('coffee') });
  await phone.waitForSelector('main input[type=range]');
  await phone.locator('main input[type=range]').first().focus();
  for (let k = 0; k < 14; k++) await phone.keyboard.press('ArrowRight');
  for (let i = 0; i < crowdTokens.length; i++) await answer(url, code, crowdTokens[i], 'coffee', { number: 60 + ((i * 37) % 28) * 5 });
  await live('reveal');
  await shot(screen, 'screen-slider-revealed', { settle: 1500 });

  // Open text, answered offline on the phone: the answer waits on the phone.
  await live('goto', { index: idx('change') });
  for (let i = 0; i < 9; i++) await answer(url, code, crowdTokens[i], 'change', { text: IDEAS[i % IDEAS.length] });
  await phone.waitForSelector('main textarea');
  await phoneCtx.setOffline(true);
  await phone.locator('main textarea').first().fill('A shared calendar for all workshops');
  await phone.locator('main button[type=submit]').first().click();
  await shot(phone, 'phone-offline-queued', { settle: 1200 });
  await phoneCtx.setOffline(false);
  await phone.waitForTimeout(2500);

  await live('goto', { index: idx('confidence') });
  for (let i = 0; i < crowdTokens.length; i++) await answer(url, code, crowdTokens[i], 'confidence', { scores: { plan: 2 + (i % 4), tools: 1 + ((i * 3) % 5) } });

  // Quiz in teams, then the leaderboard.
  for (const q of ['q1', 'q2']) {
    await live('goto', { index: idx(q) });
    for (let i = 0; i < crowdTokens.length; i++) {
      // Participants are put into the teams in turn, so i % 3 is the team:
      // the Otters know their planets, the Foxes less so.
      const right = [true, i % 2 === 0, i % 3 === 2 && i % 4 === 0][i % 3] || (q === 'q2' && i % 5 === 0);
      await answer(url, code, crowdTokens[i], q, { choices: [right ? 'o1' : 'o0'] });
      if (i % 6 === 0) await sleep(150);
    }
    await live('reveal');
  }
  await live('goto', { index: idx('board') });
  await shot(screen, 'screen-team-leaderboard', { settle: 2500 });

  // Q&A with moderation.
  const asked = [];
  for (const [i, text] of [
    'Will the new timetable start in January?',
    'Can we try the quiet room before deciding?',
    'Who do we ask about the new tools?',
    'Will the slides be shared afterwards?',
    'Is the team day paid time?',
  ].entries()) asked.push(await pjson(url, `/api/v1/live/${code}/questions`, { text, anonymous: true }, crowdTokens[i]));
  for (const q of asked.slice(0, 3)) await live('question_status', { target: q.id, status: 'visible' });
  for (let i = 0; i < 12; i++) await pjson(url, `/api/v1/live/${code}/questions/${asked[i % 3].id}/vote`, { on: true }, crowdTokens[i + 5]).catch(() => {});
  await live('question_status', { target: asked[2].id, status: 'answered' });
  await live('goto', { index: idx('qa') });
  await page.goto(url + '/present/' + planning.id);
  await page.waitForSelector('main');
  await page.waitForTimeout(800);
  await page.evaluate(() => {
    document.querySelector('#mod-h')?.parentElement?.scrollIntoView({ block: 'start' });
    window.scrollBy(0, -16);
  });
  await shot(page, 'presenter-qa-moderation', { settle: 800 });

  // Phone remote.
  const remote = await api(op, url, 'POST', `/api/v1/presentations/${planning.id}/remote`, {});
  await live('goto', { index: idx('day') });
  const remoteCtx = await browser.newContext(phoneOpts);
  const rphone = await remoteCtx.newPage();
  await rphone.goto(remote.url);
  await rphone.waitForSelector('main');
  await shot(rphone, 'phone-remote', { settle: 1500 });
  await remoteCtx.close();
  await phoneCtx.close();
  await screen.close();
  await live('stop');

  // ===================================================== results & analytics
  console.log('results and analytics');
  await page.goto(url + '/results/' + planning.id);
  await page.waitForSelector('main');
  await shot(page, 'results', { settle: 1500 });
  await page.goto(url + '/analytics/' + course.id);
  await page.waitForSelector('#h-trend');
  await shot(page, 'analytics-sessions', { settle: 1500 });
  const trend = page.locator('#h-trend').locator('xpath=ancestor::section[1]');
  await trend.scrollIntoViewIfNeeded();
  await shot(page, 'analytics-trend', { settle: 1200, locator: trend });

  // ===================================================== administration
  console.log('administration');
  await page.goto(url + '/admin');
  await page.waitForSelector('main');
  await page.click('role=tab[name="Units"]');
  await page.waitForSelector('[role=tree]');
  await page.getByRole('treeitem', { name: /North District/ }).first().click().catch(() => {});
  await page.keyboard.press('ArrowRight').catch(() => {});
  await shot(page, 'admin-units', { settle: 1000 });
  await page.click('role=tab[name="Audit log"]');
  await shot(page, 'admin-audit', { settle: 1000 });
  await page.click('role=tab[name="Legal holds"]');
  await shot(page, 'admin-legal-holds', { settle: 1000 });

  // Exam mode: the participant sign-in page.
  const exam = await api(op, url, 'POST', '/api/v1/presentations/import', examDeck());
  const examCtx = await browser.newContext(phoneOpts);
  const examPhone = await examCtx.newPage();
  await examPhone.goto(url + '/j/' + exam.code);
  await examPhone.waitForSelector('.signin');
  await shot(examPhone, 'phone-exam-sign-in', { settle: 800 });
  await examCtx.close();
  await op.close();
}

function optimise() {
  if (!written.length || process.env.SHOTS_RAW) return;
  const py = spawnSync('python3', ['-I', join(here, 'optimise.py'), ...written], { stdio: 'inherit' });
  if (py.status === 0) return;
  const pq = spawnSync('pngquant', ['--force', '--ext', '.png', '--skip-if-larger', '--quality', '70-95', ...written], { stdio: 'inherit' });
  if (pq.error || pq.status !== 0) console.log('note: neither python3 with Pillow nor pngquant worked; screenshots are not optimised');
}

if (!existsSync(join(repo, 'web', 'dist', 'index.html'))) {
  console.error('web/dist is missing: run `npm run build` first');
  process.exit(2);
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
