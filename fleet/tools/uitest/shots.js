// Drives the board in a real browser, live against the stub and as a recording, and takes pictures.
// NODE_PATH=$(npm root -g) node shots.js OUTDIR   Exits 1 if a check fails.
'use strict';
const fs = require('fs'), path = require('path'), {pathToFileURL} = require('url'), {chromium} = require('playwright'), {Sim} = require('./sim'), {serve} = require('./stub'), {write} = require('./fabricate');
const out = path.resolve(process.argv[2] || 'shots'), checks = [];
const ok = (what, v) => { checks.push([what, !!v]); if (!v) console.error('FAILED: ' + what); };
const wait = ms => new Promise(r => setTimeout(r, ms));
const SIZES = [[360, 740], [720, 1000], [1400, 900]];

(async () => {
  write(out);
  const page0 = pathToFileURL(path.join(out, 'page/index.html')).href, browser = await chromium.launch(), errors = [];
  const open = async (w, h, scheme, url, extra = {}) => {
    const c = await browser.newContext({viewport: {width: w, height: h}, colorScheme: scheme, hasTouch: w < 600, ...extra}), p = await c.newPage();
    p.on('pageerror', e => errors.push(e.message)); p.on('dialog', d => { errors.push('dialog'); d.dismiss(); }); p.on('console', m => { if (m.type() === 'error' && !/Failed to load resource/.test(m.text())) errors.push(m.text()); });
    await p.goto(url); return p;
  };
  const jump = (p, t) => p.evaluate(t => { const s = document.getElementById('scrub'); s.value = t; s.dispatchEvent(new Event('input')); }, t);
  const fits = (p, what) => p.evaluate(() => document.documentElement.scrollWidth <= innerWidth).then(v => ok(what + ' has no sideways scroll', v));

  // Recording, every size and theme.
  for (const [w, h] of SIZES) for (const scheme of ['light', 'dark']) {
    const n = `${w}-${scheme}`, p = await open(w, h, scheme, page0, {reducedMotion: 'reduce'});
    await jump(p, 100000); await fits(p, n);
    await p.screenshot({path: path.join(out, `rec-${n}.png`)}); await p.screenshot({path: path.join(out, `rec-${n}-full.png`), fullPage: true});
    await p.click('#stop-btn'); await p.screenshot({path: path.join(out, `ask-${n}.png`)});
    await wait(500); await p.click('#stop-btn'); await wait(900); await p.click('#play');
    ok(n + ' stop shows workers going dark', await p.locator('.cell.gone').count() > 5 && await p.locator('.cell.going').count() > 0);
    await p.screenshot({path: path.join(out, `stopped-${n}.png`)});
    await jump(p, 590000);
    await p.locator('.job-list button').nth(4).click(); await wait(200);
    await p.locator('.detail summary').first().click(); await fits(p, n + ' detail');
    await p.screenshot({path: path.join(out, `detail-${n}.png`)});
    if (w === 360) ok(n + ' touch targets', await p.evaluate(() => [...document.querySelectorAll('button,select,input:not([type=radio])')].filter(e => e.offsetParent && !e.disabled && e.getBoundingClientRect().height < 43.9).map(e => e.outerHTML.slice(0, 80)).join() === ''));
    ok(n + ' text at least 13px', await p.evaluate(() => [...document.querySelectorAll('body *')].every(e => !e.offsetParent || !e.textContent.trim() || parseFloat(getComputedStyle(e).fontSize) >= 13)));
    await p.context().close();
  }

  // Live.
  const sim = new Sim({jobs: 90, start: Date.now() - 200000, dataClass: 'real', mode: 'approve'}); sim.control.merge_by = '';
  for (let i = 0; i < 400; i++) { sim.tick(500); if (i % 9 === 0) for (const j of sim.jobs) if (j.state === 'ready' && j.id % 3) j.approved_sha = j.head_sha; }
  const monday = new Date(); monday.setUTCDate(monday.getUTCDate() - (monday.getUTCDay() + 6) % 7);
  [2, 1, 3, 2, 9, 17, 26, 34].forEach((done, i) => { const d = new Date(monday); d.setUTCDate(d.getUTCDate() - 7 * (8 - i)); sim.weeks.push({week: d.toISOString().slice(0, 10), data_class: 'real', done, first_time: Math.round(done * .7)}); });
  const {srv, calls, url} = await serve(sim);
  let clock = setInterval(() => sim.tick(100), 100);
  const p = await open(1400, 900, 'light', url);
  await p.screenshot({path: path.join(out, 'login.png')});
  await p.fill('#token', 'wrong'); await p.keyboard.press('Enter'); await p.waitForSelector('#login-error:not(:empty)');
  ok('a wrong token is explained and not kept', await p.evaluate(() => sessionStorage.length === 0));
  await p.fill('#token', 'test'); await p.keyboard.press('Enter'); await p.waitForSelector('#main:not([hidden])');
  ok('token is not in the address', !p.url().includes('test'));
  await wait(2300);
  await p.screenshot({path: path.join(out, 'live.png'), fullPage: true});
  ok('it asks what may merge', await p.isVisible('#ask')); await fits(p, 'the question');
  await p.click('[data-merge=auto]'); await wait(300);
  ok('the answer is sent, and it asks no more', calls.some(([u, b]) => u === '/api/settings' && JSON.stringify(b) === '{"merge_mode":"auto"}') && await p.locator('#ask').isHidden() && /Answered by operator/.test(await p.textContent('#merge-who')) && await p.isChecked('[name=merge_mode][value=auto]'));
  await p.check('[name=merge_mode][value=approve]'); await p.click('#save'); await wait(300); ok('and can be changed', sim.control.merge_mode === 'approve');
  const appr = p.locator('#needs-list button.primary:visible:enabled').first(), head = await appr.getAttribute('data-head'), id = await appr.getAttribute('data-id');
  await appr.click(); await wait(300);
  ok('approve sends the exact head', calls.some(([u, b]) => u === `/api/jobs/${id}/approve` && b.head === head && head.length === 40));
  const can = p.locator('#needs-list button.danger').first(), cid = await can.getAttribute('data-id');
  await can.click(); await wait(100); ok('cancel asks first', !calls.some(([u]) => u.endsWith('/cancel'))); await can.click(); await wait(300);
  ok('cancel goes through', calls.some(([u]) => u === `/api/jobs/${cid}/cancel`));
  await p.fill('#max_workers', '12'); await wait(1300); ok('typing in settings survives a refresh', await p.inputValue('#max_workers') === '12');
  await p.click('#save'); await wait(300); ok('settings send only what changed', calls.some(([u, b]) => u === '/api/settings' && JSON.stringify(b) === '{"max_workers":12}'));
  // Keep the simulated job ready while the board polls the two commits.
  clearInterval(clock);
  { const b = p.locator('#needs-list li').filter({has: p.locator('button.primary:visible:enabled')}).first(), at = await b.locator('button.primary').getAttribute('data-head'), n = await b.locator('button.primary').getAttribute('data-id');
    await b.locator('button.title').click(); await p.waitForSelector('#words'); const send = p.getByRole('button', {name: 'Send back', exact: true});
    ok('nothing is sent back without a word', await send.isDisabled());
    await p.click('#words'); await p.keyboard.type('The old test'); sim.jobs[n - 1].title += ' (new)'; await wait(1600); await p.keyboard.type(' fails.');
    ok('typing goes on through a refresh', await p.inputValue('#words') === 'The old test fails.' && /\(new\)/.test(await p.textContent('#detail-h')));
    // Two commits can have the same short name. A draft belongs to the full commit the owner read.
    const other = at.slice(0, -1) + (at.endsWith('0') ? '1' : '0');
    sim.jobs[n - 1].head_sha = other;
    await p.waitForSelector(`.send button[data-head="${other}"][data-fresh=""]`);
    ok('a new commit needs its own message', await p.inputValue('#words') === '' && await send.isDisabled());
    await p.fill('#words', 'For the other commit.');
    sim.jobs[n - 1].head_sha = at;
    await p.waitForSelector(`.send button[data-head="${at}"][data-fresh=""]`);
    ok('the original draft returns with its commit', await p.inputValue('#words') === 'The old test fails.');
    for (const [w, h] of SIZES) { await p.setViewportSize({width: w, height: h}); await wait(100); await fits(p, 'sending back at ' + w); await p.screenshot({path: path.join(out, `sendback-${w}.png`)}); }
    await send.click();
    await p.locator('#detail-body .timeline li').filter({hasText: 'The old test fails.'}).waitFor();
    ok('it is sent back with the words and the exact commit', calls.some(([u, b]) => u === `/api/jobs/${n}/sendback` && b.head === at && b.text === 'The old test fails.'));
    ok('and the history says so', /Sent back by the operator, commit: \w{7}.*The old test fails\./s.test(await p.textContent('#detail-body')) && !await p.isVisible('#words')); }
  clock = setInterval(() => sim.tick(100), 100);
  await p.locator('.job-list button').first().click(); await wait(300); await p.screenshot({path: path.join(out, 'live-detail.png')});
  { const said = await p.textContent('#detail-body'), n = (await p.locator('.job-list button .k').first().textContent()).match(/^Job (\d+) · /);
    ok('a job shows its number in the list and on its page', !!n && said.includes('Job ' + n[1]));
    await p.fill('#q', 'job 7'); await wait(200); ok('and is found by it', /^Job 7\d* · /.test(await p.locator('.job-list button .k').first().textContent())); await p.fill('#q', ''); await wait(200);
    await p.selectOption('#stage', 'done'); await wait(200); await p.locator('.job-list button').first().click(); await wait(300);
    ok('the page shows the notes of the review', /Notes of the review.*old quirk/s.test(await p.textContent('#detail-body'))); await p.screenshot({path: path.join(out, 'live-notes.png')}); await p.selectOption('#stage', ''); await wait(200); }
  ok('job text stays text', await p.evaluate(() => !document.querySelector('main img, .detail img, .detail script')));
  await p.keyboard.press('Escape'); ok('Escape closes the job', await p.locator('#detail').isHidden());
  await p.click('#stop-btn'); await wait(3400); ok('an unconfirmed stop lapses', !calls.some(([u]) => u === '/api/stop') && (await p.textContent('#stop-btn')) === 'Stop everything');
  await p.dblclick('#stop-btn'); await wait(100); ok('a double click does not stop', !calls.some(([u]) => u === '/api/stop'));
  sim.down = true; await wait(1500); await p.screenshot({path: path.join(out, 'down.png')});
  ok('an outage is shown with the age of the data', /said \d+ s ago/.test(await p.textContent('#trouble')));
  await wait(2200); await p.click('#stop-btn'); await wait(500); await p.click('#stop-btn'); await wait(1200); ok('an undelivered stop says so', /not reached/.test(await p.textContent('#stop-note')));
  sim.down = false; await wait(1600); ok('and is delivered when the controller is back', sim.control.stopped); await wait(400);
  await p.screenshot({path: path.join(out, 'live-stopped.png')});
  await wait(1300); await p.click('#resume-btn'); await wait(400); ok('resume', !sim.control.stopped && await p.isVisible('#stop-btn'));
  // The logins of Codex.
  ok('without a pool there is no word of it', await p.locator('#pool').isHidden());
  const t = ms => new Date(Date.parse(sim.iso()) + ms).toISOString();
  sim.pool = {on: true, note: '', runs: 0, runs_today: 4, logins: [{name: 'kim', kind: 'chatgpt', state: 'used', key: 'demo-stream/07', work: 'build', since: t(-4e5)}, {name: 'bo', kind: 'chatgpt', state: 'resting', since: t(-1e6), until: t(9e6)},
    {name: 'spare', kind: 'chatgpt', state: 'refused', since: t(-7e6), note: '<img src=x onerror=alert(1)>'}, {name: 'team', kind: 'key', state: 'ok', since: t(-1e5)}, {name: 'desk', kind: 'chatgpt', state: 'elsewhere', note: 'somebody else has reserved it: a person', since: t(-1e5)}]};
  await wait(1500);
  ok('the pool is shown', /1 of 5 free/.test(await p.textContent('#pool-count')) && /Needs a new login/.test(await p.textContent('#pool-list')) && await p.locator('#pool-list li').count() === 5 && !await p.locator('#pool img').count());
  ok('money is counted', /Model use today/.test(await p.textContent('#nums')));
  for (const [w, h] of SIZES) { await p.setViewportSize({width: w, height: h}); await wait(100); await fits(p, 'the pool at ' + w); await p.locator('#pool').screenshot({path: path.join(out, `pool-${w}.png`)}); }
  sim.pool = {...sim.pool, runs: 20, logins: [], note: 'No price is known for the model.'}; await wait(1500);
  ok('without a price runs are counted', /Builds and reviews today4 of 20/.test(await p.textContent('#nums')) && !/Model use|Model spend/.test(await p.textContent('#nums')));
  ok('an empty pool says what to do', /codex-login\.sh/.test(await p.textContent('#pool-note')));
  clearInterval(clock); srv.close(); srv.closeAllConnections(); await browser.close();
  ok('no page errors: ' + errors.slice(0, 3).join(' | '), !errors.length);
  console.log(checks.filter(c => c[1]).length + ' of ' + checks.length + ' checks passed; pictures in ' + out);
  process.exitCode = checks.every(c => c[1]) ? 0 : 1;
})();
