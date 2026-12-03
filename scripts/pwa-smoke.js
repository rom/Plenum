// End-to-end smoke test of the installable app's offline shell.
//
//   make web && go build -o /tmp/plenum ./cmd/plenum
//   node scripts/pwa-smoke.js /tmp/plenum
//
// Starts its own server in a temporary directory, joins a running poll in
// headless Chromium, stops the server (a real outage, not an emulated one),
// answers and reloads the page: the service worker must serve the
// participant shell, show the question and keep the answer queued. After
// the server is back the queued answer must be delivered. Needs the
// `playwright` package (preinstalled in the dev container).
const { chromium, request } = require('playwright');
const { spawn } = require('child_process');
const fs = require('fs');
const os = require('os');
const path = require('path');

const bin = path.resolve(process.argv[2] || 'plenum');
const port = Number(process.env.PORT || 18000 + Math.floor(Math.random() * 1000));
const base = `http://localhost:${port}`;
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'plenum-pwa-'));

function start() {
  const p = spawn(bin, ['serve', '-dev', '-port', String(port), '-public-url', base], { cwd: dir });
  let out = '';
  return new Promise((resolve, reject) => {
    const t = setTimeout(() => reject(new Error('server did not start:\n' + out)), 15000);
    const onData = (b) => {
      out += b;
      if (/listening/.test(out)) {
        clearTimeout(t);
        resolve({ proc: p, out });
      }
    };
    p.stdout.on('data', onData);
    p.stderr.on('data', onData);
    p.on('exit', (c) => reject(new Error('server exited ' + c + '\n' + out)));
  });
}

function stop(p) {
  return new Promise((r) => {
    p.removeAllListeners('exit');
    p.on('exit', r);
    p.kill('SIGTERM');
  });
}

function check(cond, msg) {
  if (!cond) throw new Error('FAIL: ' + msg);
  console.log('ok -', msg);
}

(async () => {
  let srv = await start();
  const password = /password:\s*(\S+)/.exec(srv.out)?.[1];
  const email = /e-mail:\s*(\S+)/.exec(srv.out)?.[1] || 'admin@localhost';
  check(!!password, 'dev admin created');

  const api = await request.newContext({ baseURL: base });
  check((await api.post('/api/v1/auth/login', { data: { email, password } })).ok(), 'login');
  const csrf = (await (await api.get('/api/v1/auth/me')).json()).csrf;
  const h = { 'X-CSRF-Token': csrf };
  const deck = { title: 'PWA smoke', settings: {}, slides: [{ id: 'q1', type: 'multiple_choice', title: 'Offline question?', options: [{ id: 'a', label: 'Yes' }, { id: 'b', label: 'No' }] }] };
  const pres = await (await api.post('/api/v1/presentations/import', { data: deck, headers: h })).json();
  check((await api.post(`/api/v1/presentations/${pres.id}/live`, { data: { action: 'start' }, headers: h })).ok(), 'presentation started');

  const sw = await api.get('/sw.js');
  check(sw.ok() && /javascript/.test(sw.headers()['content-type']) && /no-cache/.test(sw.headers()['cache-control']), '/sw.js served uncached as JavaScript');
  check(/worker-src 'self'/.test(sw.headers()['content-security-policy']), 'strict CSP on the worker');
  const mf = await api.get('/manifest.webmanifest');
  check(mf.ok() && mf.headers()['content-type'] === 'application/manifest+json', 'manifest media type');

  const browser = await chromium.launch();
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  const errors = [];
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()));
  await page.goto(`${base}/j/${pres.code}`);
  await page.getByRole('heading', { name: 'Offline question?' }).waitFor();
  await page.evaluate(() => navigator.serviceWorker.ready);
  if (!(await page.evaluate(() => !!navigator.serviceWorker.controller))) await page.reload();
  check(await page.evaluate(() => !!navigator.serviceWorker.controller), 'service worker controls the participant page');
  await page.waitForTimeout(1200); // let the last frame be remembered

  await stop(srv.proc);
  await page.getByRole('button', { name: 'Yes' }).click();
  await page.getByText('Saved on your phone').first().waitFor();
  check(true, 'answer queued while the server is down');

  await page.reload();
  await page.getByRole('heading', { name: 'Offline question?' }).waitFor({ timeout: 15000 });
  check(true, 'offline reload shows the participant shell and the last question');
  await page.getByText('Saved on your phone').first().waitFor();
  check(true, 'queued answer survives the reload');

  const op = await ctx.newPage();
  const nav = await op.goto(`${base}/dashboard`).then(() => null, (e) => e);
  check(nav instanceof Error && /ERR_CONNECTION_REFUSED|ERR_FAILED/.test(nav.message), 'operator pages are never served from the shell');
  await op.close();

  srv = await start();
  await page.getByRole('heading', { name: 'Your vote is registered' }).waitFor({ timeout: 30000 });
  check(true, 'queued answer delivered after the server is back');
  const res = await (await api.get(`/api/v1/presentations/${pres.id}/results`)).json();
  const votes = JSON.stringify(res.slides?.[0]?.results ?? {});
  check(/"a"/.test(votes), 'server recorded the vote');
  const unexpected = errors.filter((e) => !/Failed to load resource|net::ERR/.test(e)); // the outage itself logs network errors
  check(unexpected.length === 0, 'no unexpected console errors ' + unexpected.join(' | '));

  await browser.close();
  await stop(srv.proc);
  fs.rmSync(dir, { recursive: true, force: true });
  console.log('PWA smoke test passed');
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
