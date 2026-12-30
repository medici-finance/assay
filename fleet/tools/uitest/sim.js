// A made-up fleet for testing the board: same JSON as the controller, no cluster, repeatable. Not a model of the real one.
'use strict';
const crypto = require('crypto');

class Sim {
  constructor({jobs = 200, start = Date.parse('2026-12-21T09:00:00Z'), seed = 7, dataClass = 'fake', max = 60, mode = 'auto'} = {}) {
    this.t = start; this.seed = seed; this.att = 0; this.jobs = []; this.attempts = []; this.events = []; this.evidence = []; this.candidates = []; this.writes = [];
    this.control = {id: 1, stopped: false, stop_seq: 0, stopped_at: null, stopped_by: '', max_workers: max, writes_per_hour: 600, merge_mode: mode, daily_usd_cap: 50};
    this.usd = 0; this.losses = 0; this.weeks = []; this.down = false;
    const verbs = ['Tighten', 'Add', 'Remove', 'Rename', 'Speed up', 'Document'], things = ['the brief parser', 'a freshness gate for stale evidence', 'retry handling in the import path', 'the weekly status table', '<img src=x onerror=alert(1)> in titles', 'the release notes check when a job depends on another job that was cancelled'];
    for (let i = 1; i <= jobs; i++) {
      const j = {id: i, key: `stream-${1 + i % 9}/${String(i).padStart(2, '0')}`, title: `${verbs[i % 6]} ${things[(i * 5 + (i / 6 | 0)) % 6]}`, state: 'queued', reason: '', gate: i % 12 ? 'model' : 'human', data_class: dataClass, tries: 0, max_tries: 3, losses: 0, pr: 0, head_sha: '', approved_sha: '', landed_sha: '', created_at: this.iso(), updated_at: this.iso(), done_at: null, usd: 0};
      this.jobs.push(j); this.log(j, 'state', '', 'queued', 'owner');
      if (i % 50 === 3) this.move(j, 'held', 'controller', 'The branch changes the check definitions, which only you may allow.');
    }
  }
  rnd() { this.seed = (this.seed * 1103515245 + 12345) & 0x7fffffff; return this.seed / 0x7fffffff; }
  iso(ms = this.t) { return new Date(ms).toISOString().replace('Z', String(Math.floor(ms * 7) % 900 + 100) + '+00:00'); }
  sha(...x) { return crypto.createHash('sha1').update(x.join()).digest('hex'); }
  log(j, kind, from, to, actor, detail = '') { this.events.push({at: this.iso(), job_id: j.id, kind, from_state: from, to_state: to, actor, detail}); }
  move(j, to, actor, detail = '') { this.log(j, 'state', j.state, to, actor, detail); j.state = to; j.reason = detail; j.updated_at = this.iso(); j.since = this.t; }
  live() { return this.attempts.filter(a => a.live); }
  begin(j, kind, subject) {
    const n = this.attempts.filter(a => a.job_id === j.id).length + 1;
    const a = {id: ++this.att, job_id: j.id, kind, n, subject, live: true, outcome: '', detail: '', pod: `fleet-${j.id}-${n}-${kind}`, started_at: this.iso(), seen_at: this.iso(), running_at: null, ended_at: null, born: this.t, lasts: (kind === 'build' ? 45 : kind === 'review' ? 18 : 12) * 1000 * (.5 + this.rnd() * 1.4)};
    this.attempts.push(a); return a;
  }
  end(a, outcome, detail = '') { a.live = false; a.outcome = outcome; a.detail = detail; a.ended_at = this.iso(); }
  rows(a, kind, ids, bad) { for (const id of ids) this.evidence.push({attempt_id: a.id, job_id: a.job_id, commit_sha: a.subject, kind, row_id: id, command: kind === 'check' ? `go test ./${id}/... -count=1` : '', exit_code: id === bad ? 1 : 0, pass: id !== bad, output: kind === 'review' ? 'The change does what the brief asks and nothing else.' : id === bad ? `--- FAIL: TestParser (0.03s)\n    parser_test.go:41: got 3 rows, want 4\nFAIL\t${id}\t0.412s` : `ok  \t${id}\t0.${100 + a.id % 800}s`, at: this.iso()}); }
  tick(ms) {
    this.t += ms;
    if (this.control.stopped) return;
    for (const a of this.live()) {
      const j = this.jobs[a.job_id - 1];
      if (!a.running_at) { if (this.t - a.born > 1500) a.running_at = this.iso(); continue; }
      if (!a.mute) a.seen_at = this.iso(this.t - this.t % 3000);
      if (a.kind !== 'check' && this.rnd() < .05) { const u = .002 + this.rnd() * .02; this.usd += u; j.usd += u; }
      if (this.t - a.born < a.lasts) continue;
      const bad = this.rnd() < .1;
      if (a.kind === 'build') { this.end(a, 'ok'); j.head_sha = this.sha('head', j.id, a.id); this.move(j, 'publishing', 'controller'); }
      else if (a.kind === 'review') {
        this.rows(a, 'review', ['review'], bad && 'review'); this.rows(a, 'review', ['notes']); this.evidence[this.evidence.length - 1].output = 'The parser has an old quirk that this change does not touch.\n<img src=x onerror=alert(1)>'; this.end(a, bad ? 'wrong' : 'ok', bad ? 'The new rule has no test.' : '');
        if (bad) this.back(j, 'review: The new rule has no test.'); else { this.move(j, 'ready', 'reviewer'); }
      } else {
        this.rows(a, 'check', ['unit', 'lint', 'brief-row-1'], bad && 'unit'); this.end(a, bad ? 'wrong' : 'ok');
        if (bad) this.back(j, 'check: unit failed'); else { this.move(j, 'landing', 'controller'); j.cand = a.subject; }
      }
    }
    for (const j of this.jobs) {
      const age = this.t - (j.since || 0), busy = this.attempts.some(a => a.live && a.job_id === j.id);
      if (j.state === 'publishing' && age > 1500) { this.write(j, 'push'); if (!j.pr) { j.pr = 4000 + j.id; this.write(j, 'open_pr'); } this.move(j, 'reviewing', 'controller'); }
      else if (j.state === 'landing' && age > 1000) { j.landed_sha = j.cand; j.done_at = this.iso(); this.write(j, 'land'); this.move(j, 'done', 'controller'); this.week(j); }
      else if (!busy && this.live().length < this.control.max_workers) {
        if (j.state === 'queued') { this.begin(j, 'build', this.sha('main')); this.move(j, 'building', 'controller'); }
        else if (j.state === 'building') this.begin(j, 'build', this.sha('main'));
        else if (j.state === 'reviewing') this.begin(j, 'review', j.head_sha);
        else if (j.state === 'ready' && (j.approved_sha === j.head_sha || this.control.merge_mode === 'auto' && j.gate === 'model')) {
          const c = {job_id: j.id, sha: this.sha('cand', j.id, this.att), parent_sha: this.sha('main', this.att), head_sha: j.head_sha, verdict: '', created_at: this.iso()};
          this.candidates.push(c); this.begin(j, 'check', c.sha);
        }
      }
    }
  }
  back(j, why) { j.tries++; this.move(j, j.tries >= j.max_tries ? 'failed' : 'queued', 'worker', why); }
  write(j, kind) { this.writes.push({job_id: j.id, kind, state: 'done', runs: 1, error: '', done_at: this.iso(), t: this.t}); }
  week(j) {
    const d = new Date(this.t); d.setUTCDate(d.getUTCDate() - (d.getUTCDay() + 6) % 7);
    const week = d.toISOString().slice(0, 10); let w = this.weeks.find(w => w.week === week && w.data_class === j.data_class);
    if (!w) this.weeks.push(w = {week, data_class: j.data_class, done: 0, first_time: 0});
    w.done++; if (!j.tries) w.first_time++;
  }
  kill(n) { for (const a of this.live().slice(3, 3 + n)) { const j = this.jobs[a.job_id - 1]; this.end(a, 'lost', 'the pod was deleted'); this.losses++; j.losses++; j.updated_at = this.iso(); } }
  stop() { const c = this.control; if (c.stopped) return []; const pods = this.live().map(a => a.pod); c.stopped = true; c.stopped_at = this.iso(); c.stopped_by = 'owner'; c.stop_seq++; for (const a of this.live()) this.end(a, 'stopped'); for (const j of this.jobs) if (j.state === 'building') this.move(j, 'queued', 'owner', 'stopped'); return pods; }
  resume() { Object.assign(this.control, {stopped: false, stopped_at: null, stopped_by: ''}); }
  state() {
    const counts = {}; for (const j of this.jobs) counts[j.state] = (counts[j.state] || 0) + 1;
    return {now: this.iso(), control: {...this.control}, counts,
      live: this.live().map(a => { const j = this.jobs[a.job_id - 1]; return {attempt: a.id, job: j.id, key: j.key, title: j.title, kind: a.kind, pod: a.pod, started_at: a.started_at, running: !!a.running_at, seen_s: Math.round((this.t - Date.parse(a.seen_at)) / 1000)}; }),
      jobs: this.jobs.map(({since, cand, usd, ...j}) => j).sort((a, b) => a.updated_at < b.updated_at ? 1 : -1), weeks: this.weeks.map(w => ({...w})),
      writes_last_hour: this.writes.length, writes_waiting: this.jobs.filter(j => ['publishing', 'landing'].includes(j.state)).length, usd_today: this.usd, usd_total: this.usd, worker_losses: this.losses, ...(this.pool ? {pool: this.pool} : {}), stop: {at: this.control.stopped_at}};
  }
  job(id) {
    const j = this.jobs[id - 1]; if (!j) return null;
    const of = l => l.filter(x => x.job_id === id);
    return {job: {...j, repo: 'fake/repo', brief: 'Do the thing.\n<script>alert(1)</script>'}, attempts: of(this.attempts), events: of(this.events), evidence: of(this.evidence), candidates: of(this.candidates), writes: of(this.writes), usd: j.usd,
      show: {kind: 'check', live: of(this.attempts).some(a => a.live), text: '12:00:01  Checks of ' + j.key + '\n12:00:02  check 1 (1 of 2): go test ./...\nok   example/a  0.4s\n12:00:09  check 1 passed after 7s\n12:00:09  check 2 (2 of 2): <b>bash</b> scripts/smoke.sh\n'}};
  }
}
module.exports = {Sim};
