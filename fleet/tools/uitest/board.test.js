// node --test fleet/tools/uitest/board.test.js   What the recorder writes and the board reads back must be the states the controller gave.
'use strict';
const test = require('node:test'), assert = require('node:assert'), fs = require('fs'), os = require('os'), path = require('path');
const board = require('../../internal/server/ui/board.js'), {write} = require('./fabricate'), {serve} = require('./stub'), {Sim} = require('./sim');
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'fleet-rec-'));
test.after(() => fs.rmSync(dir, {recursive: true}));
const run = write(dir), rec = JSON.parse(fs.readFileSync(path.join(dir, 'recording.json'))), dec = board.decodeRecording(rec);

const at = (k, v) => (k === 'at' || k.endsWith('_at')) && typeof v === 'string' ? Date.parse(v) : v;
const norm = o => Object.fromEntries(Object.entries(o).map(([k, v]) => [k, at(k, v)]));
function same(a, b) {
  const f = s => ({...s, now: 0, stages: 0, control: norm(s.control), stop: norm(s.stop), jobs: s.jobs.map(norm).sort((x, y) => x.id - y.id),
    live: s.live.map(l => ({...norm(l), seen_s: l.seen_s < 10 ? 0 : l.seen_s - l.seen_s % 5})), usd_today: 0, usd_total: 0});
  for (const k of ['usd_today', 'usd_total']) assert.ok(Math.abs(a[k] - b[k]) < 1e-4); // the recording keeps four decimals
  assert.deepStrictEqual(f(a), f(b));
}

test('every state comes back', () => {
  let n = 0;
  for (const s of run.states) {
    const i = dec.indexAt(Date.parse(s.now) - dec.t0 + 1);
    if (s.down) { assert.equal(dec.frames[i].down, s.down); continue; }
    assert.equal(dec.frames[i].down, undefined);
    same(dec.state(i), s); n++;
  }
  assert.ok(n > 1100);
});
test('newest job first, as the controller lists them', () => { const j = dec.state(300).jobs; for (let i = 1; i < j.length; i++) assert.ok(j[i - 1].updated_at >= j[i].updated_at); });
test('10 minutes, 60 workers and 200 jobs stay under 2 MB', () => {
  assert.ok(Math.max(...run.states.filter(s => s.live).map(s => s.live.length)) === 60);
  assert.ok(fs.statSync(path.join(dir, 'recording.json')).size < 2e6);
});
test('moments', () => {
  const m = board.momentsOf(rec, dec), kinds = m.map(x => x.kind);
  for (const k of ['kill', 'down', 'up', 'lost', 'stop', 'resume']) assert.ok(kinds.includes(k), k);
  assert.equal(m.find(x => x.kind === 'stop').t, rec.stop.pressed_ms);
  assert.equal(m.find(x => x.kind === 'lost').label, '8 workers lost');
});
test('a job shows only what had happened by then', () => {
  const j = run.sim.jobs.find(j => j.state === 'done'), all = run.sim.job(j.id), end = board.detailAt(rec, j.id, dec.ends, dec.iso), start = board.detailAt(rec, j.id, 2000, dec.iso);
  assert.equal(end.attempts.length, all.attempts.length); assert.equal(end.evidence.length, all.evidence.length);
  assert.equal(start.attempts[0].live, true); assert.equal(start.attempts[0].outcome, ''); assert.equal(start.evidence.length, 0);
});
test('approval is asked for exactly when the controller waits for it', () => {
  const j = {state: 'ready', head_sha: 'a', approved_sha: '', gate: 'model'};
  assert.equal(board.stageOf(j, {merge_mode: 'auto'}), 'ready'); assert.equal(board.stageOf(j, {merge_mode: 'approve'}), 'approval');
  assert.equal(board.stageOf({...j, gate: 'human'}, {merge_mode: 'auto'}), 'approval'); assert.equal(board.stageOf({...j, approved_sha: 'a'}, {merge_mode: 'approve'}), 'ready');
});
test('the recorder works against a server, through an outage and a stop, and notes when pods were gone', async () => {
  const sim = new Sim({jobs: 12, start: Date.now(), max: 8}), {srv, url} = await serve(sim), bin = path.join(dir, 'bin'), pods = path.join(dir, 'pods');
  const clock = setInterval(() => sim.tick(100), 100), list = () => fs.writeFileSync(pods + '.new', sim.live().map(a => a.pod + ' Running\n').join('')) || fs.renameSync(pods + '.new', pods);
  fs.mkdirSync(bin); fs.writeFileSync(path.join(bin, 'kubectl'), `#!/bin/sh\ncat ${pods}\n`, {mode: 0o755}); list();
  const out = path.join(dir, 'live.json'), child = require('child_process').spawn('python3', [path.join(__dirname, '../record.py'), '--url', url, '--out', out, '--seconds', '6', '--kube-context', 'none'], {env: {...process.env, PATH: bin + ':' + process.env.PATH, OPERATOR_TOKEN: 'test', no_proxy: '*'}});
  setTimeout(list, 1000); setTimeout(() => { sim.down = true; }, 1500); setTimeout(() => { sim.down = false; }, 2600); setTimeout(() => { list(); sim.stop(); setTimeout(list, 700); }, 4000);
  assert.equal(await new Promise(r => child.on('close', r)), 0);
  clearInterval(clock); srv.close(); srv.closeAllConnections();
  const text = fs.readFileSync(out, 'utf8'), r = JSON.parse(text), d = board.decodeRecording(r);
  assert.ok(!text.includes('Bearer'));
  assert.ok(r.frames.some(f => f.down)); assert.equal(Object.keys(r.details).length, 12);
  assert.equal(r.stop.workers.length, 8);
  for (const w of r.stop.workers) assert.ok(w.gone_ms - r.stop.pressed_ms > 300 && w.gone_ms - r.stop.pressed_ms < 1800, JSON.stringify(r.stop));
  same({...d.state(d.frames.length - 1), live: []}, {...sim.state(), live: []});
});
