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
// askStop on a clock of its own: answers[i] is what request i gets, after how many ms. A request that hangs is given up at its limit.
async function press(answers) {
  let now = 0, open = 0, most = 0, sent = 0;
  const due = [], notes = [], at = ms => new Promise(r => due.push([now + ms, r]));
  const ask = async limit => {
    const a = answers[Math.min(sent++, answers.length - 1)]; most = Math.max(most, ++open);
    const hangs = !(a.after < limit);
    await at(hangs ? limit : a.after); open--;
    if (hangs || a.kind) throw Object.assign(new Error('no'), {kind: hangs ? 'down' : a.kind});
    return 'stopped';
  };
  let end = null;
  board.askStop(ask, n => notes.push(n), at).then(x => { end = {ok: x}; }, e => { end = {kind: e.kind}; });
  for (let i = 0; i < 1e4 && !end; i++) {
    for (let k = 0; k < 10; k++) await null;
    if (end) break;
    due.sort((a, b) => a[0] - b[0]); const [t, go] = due.shift(); now = t; go();
    for (let k = 0; k < 10; k++) await null;
  }
  return {...end, now, most, sent, notes: notes.length};
}
test('a stop goes round a frozen controller', async () => {
  const hang = {after: Infinity}, good = {after: 20};
  assert.deepEqual(await press([good]), {ok: 'stopped', now: 20, most: 1, sent: 1, notes: 0});
  assert.deepEqual(await press([hang, good]), {ok: 'stopped', now: 1020, most: 2, sent: 2, notes: 0});
  const five = await press([hang, hang, hang, hang, hang, good]);
  assert.equal(five.ok, 'stopped'); assert.equal(five.now, 5020); assert.equal(five.most, 2); assert.ok(five.notes > 0);
  assert.equal((await press([{after: 5, kind: 'down'}, good])).now, 1020); // an answer that says no controller is there
  const never = await press([hang]); // it says so in the end
  assert.equal(never.kind, 'down'); assert.equal(never.most, 2); assert.equal(never.sent, board.STOP.tries);
  assert.deepEqual(await press([{after: 5, kind: 'token'}]), {kind: 'token', now: 5, most: 1, sent: 1, notes: 0}); // a wrong token does not get better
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
test('a job that waits too long for the checks of the forge is shown to the owner', () => {
  const j = {state: 'ready', head_sha: 'a', approved_sha: 'a', gate: 'model', overdue: true}, ask = {merge_mode: 'approve'};
  assert.equal(board.stageOf(j, ask), 'overdue'); assert.equal(board.stageOf({...j, overdue: false}, ask), 'ready');
  assert.equal(board.stageOf({...j, approved_sha: ''}, ask), 'approval');
});
test('work that is on main already is asked about only once its checks passed there', () => {
  const j = {state: 'ready', built: true, gate: 'human', head_sha: 'a', approved_sha: ''}, ask = {merge_mode: 'approve'};
  for (const verdict of [undefined, '', 'fail']) assert.equal(board.stageOf({...j, verdict}, ask), 'ready');
  assert.equal(board.stageOf({...j, verdict: 'pass'}, ask), 'approval');
});
test('only finished work that has not landed can be sent back', () => {
  const j = {state: 'ready', head_sha: 'a', built: false};
  for (const [want, x] of [[true, {}], [true, {state: 'held'}], [false, {state: 'held', head_sha: ''}], [false, {built: true}], [false, {state: 'landing'}], [false, {state: 'queued'}], [false, {state: 'failed'}]]) assert.equal(board.canSendBack({...j, ...x}), want, JSON.stringify(x));
  assert.deepEqual(board.sentBack('abc\nThe old test\nfails.'), ['abc', 'The old test\nfails.']);
});
test('a job is found by its number', () => {
  const j = {id: 182, key: 's/01', title: 'A title', pr: 9, head_sha: 'abc', reason: ''};
  for (const q of ['182', 'job 182', 's/01', '#9', 'abc']) assert.ok(board.matches(j, q), q);
  assert.ok(!board.matches(j, '183')); assert.ok(!board.matches({...j, pr: 0}, '#'));
});
test('the owner reads the notes of the last review only', () => {
  const row = (attempt_id, row_id, output, kind = 'review') => ({attempt_id, row_id, output, kind});
  assert.equal(board.notesOf({evidence: [row(1, 'review', 'x'), row(1, 'notes', 'old'), row(2, 'review', 'x'), row(2, 'notes', 'new'), row(3, 'notes', 'a check', 'check')]}), 'new');
  assert.equal(board.notesOf({evidence: [row(1, 'notes', 'old'), row(2, 'review', 'x')]}), '');
  assert.equal(board.notesOf(null), ''); assert.equal(board.notesOf({evidence: []}), '');
});
test('a long reason is told in short', () => {
  const row = (id, tool) => `\ncheck ${id}: (cd x && ${tool} test)\nexit 127\nbash: line 1: ${tool}: command not found\n[fleet: no verdict: the shell could not run the command (exit 127): bash: line 1: ${tool}: command not found]\n`;
  const no = 'its checks could not run on main\n';
  assert.equal(board.inShort(no + row(1, 'go') + row(2, 'go')), 'Its checks could not run: the worker image lacks “go”. Once the fleet uses an image that has it, let the job go on and the checks run again.');
  assert.match(board.inShort(no + row(1, 'go') + row('12a', 'statusgen')), /lacks “go”, “statusgen”\. .* has them,/);
  assert.equal(board.inShort('its checks fail on main, and repairs are switched off\n\ncheck 3: look\nexit 1\n'), 'Its checks fail on main, and repairs are switched off. To run them again, let it go on. To have it repaired, switch repairs on first (fleet set repairs=on). Check 3 is concerned.');
  assert.equal(board.inShort(no + '\ncheck 3: sleep 900\nexit -1\n'), 'Its checks could not run on main. Check 3 is concerned.');
  assert.equal(board.inShort('main changed under this job 10 times'), 'Main changed under this job 10 times.');
  assert.equal(board.inShort(''), ''); assert.equal(board.inShort(undefined), '');
  assert.ok(board.inShort('word '.repeat(300)).length < 230);
});

test('each login says its state and what can be done, and never more', () => {
  const now = '2027-01-01T12:00:00Z', at = iso => iso.slice(11, 16), l = {name: 'kim', kind: 'chatgpt', since: '2027-01-01T11:00:00Z', key: 's/1', work: 'review', until: '2027-01-01T15:00:00Z', note: ''};
  const say = (state, x = {}) => { const w = board.loginWords({...l, state, ...x}, now, at); return w.state + '|' + w.tone + '|' + w.more; };
  assert.equal(say('ok'), 'Free|good|');
  assert.equal(say('used'), 'In use|busy|Reviewing s/1, since 11:00.');
  assert.equal(say('resting'), 'Resting|idle|Used again from 15:00.');
  assert.equal(say('resting', {note: 'its usage limit is reached: You have hit it'}), 'Resting|idle|Its usage limit is reached. Used again from 15:00.');
  assert.equal(say('resting', {note: 'OpenAI turned it away: no such model.'}), 'Resting|idle|OpenAI turned it away: no such model. Used again from 15:00.');
  assert.equal(say('refused'), 'Needs a new login|you|Refused 1 h ago. Sign in again with: codex-login.sh --renew kim');
  assert.equal(say('refused', {note: 'OpenAI refuses it: sign in again'}), say('refused'));
  assert.equal(say('refused', {note: 'Codex has renewed it into something that the fleet cannot keep: x'}), 'Needs a new login|you|Codex has renewed it into something that the fleet cannot keep: x. Sign in again with: codex-login.sh --renew kim');
  assert.equal(say('refused', {note: 'it is the same login as bo: remove one of the two'}), 'Needs a new login|you|It is the same login as bo: remove one of the two. Sign in again with: codex-login.sh --renew kim, or take it away with: fleet codex remove kim');
  assert.equal(say('elsewhere', {note: 'somebody else has reserved it: x'}), 'Reserved by somebody else|you|Somebody else has reserved it: x. If nobody uses it any more: fleet codex release kim');
  assert.equal(say('waiting'), 'Waiting for OpenBao|busy|Codex has renewed it, and OpenBao does not have that yet. The controller goes on trying; until then nobody gets it.');
  assert.equal(say('new-state'), 'new-state|idle|');
  const go = fs.readFileSync(path.join(__dirname, '../../cmd/fleet/codex.go'), 'utf8');
  for (const [k, [words]] of Object.entries(board.LOGIN)) assert.ok(go.includes(`"${k}": "${words[0].toLowerCase()}${words.slice(1)}"`), k + ' has other words in the list');
});

test('the board says when logins, not workers, are the limit', () => {
  const pool = (...states) => ({on: true, logins: states.map(state => ({state}))});
  assert.match(board.loginLimit(pool('used'), 2), /^With 1 Codex login, only one build or review runs at once/);
  assert.match(board.loginLimit(pool('ok', 'used', 'refused'), 5), /^With 2 Codex logins, at most 2 builds and reviews run at once/);
  assert.match(board.loginLimit(pool('refused'), 1), /^No Codex login can be used/);
  assert.equal(board.loginLimit(pool('ok', 'ok'), 2), '');
  assert.equal(board.loginLimit(pool('ok'), 0), '');
  assert.equal(board.loginLimit({on: false, logins: []}, 9), '');
  assert.equal(board.loginLimit(undefined, 9), '');
});
