// The owner's board. One source of data (live or recorded) behind {load(id?), act(name, args), live}; everything below it only draws.
// Text from jobs and workers is untrusted: it reaches the page through textContent only.
(function () {
'use strict';

// ---------- recordings (format: fleet/tools/record.py) ----------

const isTime = k => k === 'at' || k.endsWith('_at');

function decodeRecording(rec) {
  const t0 = Date.parse(rec.started);
  const iso = ms => ms == null ? null : new Date(t0 + ms).toISOString();
  const times = row => {
    const out = {};
    for (const k in row) out[k] = isTime(k) && typeof row[k] === 'number' ? iso(row[k]) : row[k];
    return out;
  };
  const top = o => {
    const out = {...o};
    if (out.control) out.control = times(out.control);
    if (out.stop) out.stop = times(out.stop);
    return out;
  };
  const frames = [];
  let cur = {top: {}, counts: {}, jobs: new Map(), live: new Map()};
  const patch = (map, rows, gone) => {
    if (!rows && !gone) return map;
    const next = new Map(map);
    for (const id of gone || []) next.delete(id);
    for (const [id, row] of rows || []) next.set(id, {...next.get(id), ...times(row)});
    return next;
  };
  for (const f of rec.frames) {
    if (f.down !== undefined) { frames.push({t: f.t, down: f.down, ...cur}); continue; }
    if (f.state.full) {
      const {jobs, live, counts, ...rest} = f.state.full;
      cur = {top: top(rest), counts, jobs: new Map(jobs.map(j => [j.id, times(j)])), live: new Map(live.map(a => [a.attempt, times(a)]))};
    } else {
      const d = f.state, counts = d.counts ? {...cur.counts, ...d.counts} : cur.counts;
      for (const k in d.counts || {}) if (d.counts[k] === null) delete counts[k];
      cur = {top: d.set ? {...cur.top, ...top(d.set)} : cur.top, counts, jobs: patch(cur.jobs, d.jobs, d.jobs_gone), live: patch(cur.live, d.live, d.live_gone)};
    }
    frames.push({t: f.t, ...cur});
  }
  let memo = null, memoAt = -1;
  // The state of frame i in the shape GET /api/state has.
  const state = i => {
    if (memoAt !== i) {
      const f = frames[i];
      const jobs = [...f.jobs.values()].sort((a, b) => a.updated_at < b.updated_at ? 1 : a.updated_at > b.updated_at ? -1 : b.id - a.id);
      const live = [...f.live.values()].map(a => {
        const j = f.jobs.get(a.job);
        return j && a.key === undefined ? {...a, key: j.key, title: j.title} : a;
      }).sort((a, b) => a.attempt - b.attempt);
      memo = {now: iso(f.t), ...f.top, counts: f.counts, jobs, live};
      memoAt = i;
    }
    return memo;
  };
  const indexAt = t => {
    let lo = 0, hi = frames.length - 1;
    while (lo < hi) { const m = (lo + hi + 1) >> 1; if (frames[m].t <= t) lo = m; else hi = m - 1; }
    return lo;
  };
  return {frames, state, indexAt, iso, t0, ends: Math.max(rec.ends || 0, frames.length ? frames[frames.length - 1].t : 0)};
}

// What a recorded job looked like at time t: rows that came later are left out.
function detailAt(rec, id, t, iso) {
  const d = rec.details && rec.details[id];
  if (!d) return null;
  const rows = name => (d[name] || []).map(r => Object.fromEntries(rec.cols[name].map((c, i) => [c, r[i]])));
  const known = (r, ...ks) => { const o = {...r}; for (const k of ks) o[k] = r[k] == null || r[k] > t ? null : iso(r[k]); return o; };
  return {
    repo: d.repo, usd: d.usd,
    attempts: rows('attempts').filter(a => a.started_at <= t).map(a => {
      const over = a.ended_at != null && a.ended_at <= t;
      return {...known(a, 'started_at', 'running_at', 'ended_at'), live: !over, outcome: over ? a.outcome : '', detail: over ? a.detail : ''};
    }),
    events: rows('events').filter(e => e.at <= t).map(e => known(e, 'at')),
    evidence: rows('evidence').filter(e => e.at <= t).map(e => known(e, 'at')),
    candidates: rows('candidates').filter(c => c.created_at <= t).map(c => known(c, 'created_at')),
    writes: rows('writes').filter(w => w.done_at != null && w.done_at <= t).map(w => known(w, 'done_at')),
  };
}

// Moments worth jumping to: what the state shows by itself, plus marks the recorder was given.
function momentsOf(rec, dec) {
  const out = (rec.marks || []).map(m => ({t: m.t, kind: m.kind, label: m.label}));
  let prev = null, burst = null;
  dec.frames.forEach(f => {
    if (f.down !== undefined) { out.push({t: f.t, kind: 'down', label: 'Controller stops answering'}); prev = {...prev, down: true}; return; }
    if (prev) {
      if (prev.down) out.push({t: f.t, kind: 'up', label: 'Controller is back'});
      const n = (f.top.worker_losses || 0) - (prev.losses || 0);
      if (n > 0) {
        if (burst && f.t - burst.t < 3000) burst.n += n; else out.push(burst = {t: f.t, kind: 'lost', n});
      }
      const on = f.top.control.stopped;
      if (on && !prev.on) out.push({t: Math.min(f.t, Math.max(0, Date.parse(f.top.control.stopped_at) - dec.t0)), kind: 'stop', label: 'Stop pressed'});
      if (!on && prev.on) out.push({t: f.t, kind: 'resume', label: 'Fleet runs again'});
    }
    prev = {losses: f.top.worker_losses || 0, on: f.top.control.stopped};
  });
  for (const m of out) if (m.kind === 'lost') m.label = plural(m.n, 'worker') + ' lost';
  return out.sort((a, b) => a.t - b.t);
}

// ---------- words ----------

const plural = (n, w) => n + ' ' + w + (n === 1 ? '' : 's');
const STAGE = {queued: 'Waiting to start', building: 'Building', publishing: 'Opening pull request', reviewing: 'In review', approval: 'Waiting for your approval',
  ready: 'Checking', landing: 'Merging', done: 'Finished', held: 'Held for you', failed: 'Gave up', cancelled: 'Cancelled', overdue: 'Waiting too long for outside checks'};
const LINE = ['queued', 'building', 'publishing', 'reviewing', 'approval', 'ready', 'landing', 'done'];
const KIND = {build: ['Building', 'B', 'Builder'], review: ['Reviewing', 'R', 'Reviewer'], check: ['Checking', 'C', 'Checker']};
const OUTCOME = {ok: 'Finished', wrong: 'Sent it back', lost: 'Lost, then replaced', stopped: 'Stopped'};
const WRITE = {push: 'Push the branch', open_pr: 'Open the pull request', land: 'Merge to main', close_pr: 'Close the pull request', claim: 'Claim the brief', unclaim: 'Give the claim back', approve_pr: 'Approve the reviewed commit'};
const TARGET = 30;
// The logins of Codex. "fleet codex list" has the same words.
const LOGIN = {ok: ['Free', 'good'], used: ['In use', 'busy'], returning: ['Being given back', 'busy'], waiting: ['Waiting for OpenBao', 'busy'], resting: ['Resting', 'idle'], refused: ['Needs a new login', 'you'], elsewhere: ['Reserved by somebody else', 'you']};
const LOGIN_KIND = {chatgpt: 'ChatGPT', key: 'API key'};

// What a row of the pool says: its state, the tone of that, and one line below.
function loginWords(l, now, clock) {
  const [state, tone] = LOGIN[l.state] || [l.state, 'idle'];
  const since = l.since ? ago(l.since, now) : '';
  const why = s => s ? s[0].toUpperCase() + s.slice(1, 160).replace(/\.$/, '') + '. ' : '';
  const more = l.state === 'used' ? (KIND[l.work] || [l.work])[0] + ' ' + l.key + ', since ' + clock(l.since) + '.'
    : l.state === 'returning' ? 'Its worker is gone, or will be in a moment.'
    : l.state === 'waiting' ? 'Codex has renewed it, and OpenBao does not have that yet. The controller goes on trying; until then nobody gets it.'
    : l.state === 'resting' ? why(/^its usage limit/.test(l.note) ? 'its usage limit is reached' : l.note) + (l.until ? 'Used again from ' + clock(l.until) + '.' : '')
    : l.state === 'refused' ? (!l.note || /^OpenAI refuses/.test(l.note) ? 'Refused ' + since + '. ' : why(l.note)) + 'Sign in again with: codex-login.sh --renew ' + l.name + (/same login|of this name/.test(l.note) ? ', or take it away with: fleet codex remove ' + l.name : '')
    : l.state === 'elsewhere' ? why(l.note) + 'If nobody uses it any more: fleet codex release ' + l.name : '';
  return {state, tone, more};
}

// Work that is on main already is asked about only when its checks have passed there. A job that lacks only checks which the forge requires is
// shown to the owner once it has waited long: such a check may never start.
const stageOf = (j, control) => j.built && j.state === 'ready' && j.verdict !== 'pass' ? 'ready' : j.state === 'ready' && j.approved_sha !== j.head_sha && !(control.merge_mode === 'auto' && j.gate === 'model') ? 'approval' : j.overdue ? 'overdue' : j.state;
// A job by its number, which the commands of the fleet want, or by anything else that is known of it.
const matches = (j, q) => [j.key, j.title, 'job ' + j.id, j.pr ? '#' + j.pr : '', j.head_sha, j.landed_sha, j.reason].some(v => v && String(v).toLowerCase().includes(q));
// What the last review told the owner though it is no reason to reject.
const notesOf = d => { const l = d && d.evidence ? d.evidence.filter(e => e.kind === 'review') : [], last = l.length ? l[l.length - 1].attempt_id : 0, n = l.find(e => e.attempt_id === last && e.row_id === 'notes'); return n ? n.output : ''; };
const short = sha => (sha || '').slice(0, 7);
const isReal = j => j.data_class === 'real';

function span(ms) {
  const s = Math.max(0, Math.round(ms / 1000));
  if (s < 60) return s + ' s';
  if (s < 3600) return Math.floor(s / 60) + ' min' + (s < 600 && s % 60 ? ' ' + s % 60 + ' s' : '');
  if (s < 172800) return Math.floor(s / 3600) + ' h' + (s % 3600 >= 60 ? ' ' + Math.floor(s % 3600 / 60) + ' min' : '');
  return Math.floor(s / 86400) + ' days';
}
const ago = (iso, now) => { const ms = Date.parse(now) - Date.parse(iso); return ms < 1500 ? 'just now' : span(ms) + ' ago'; };
const clock = iso => { const d = new Date(iso), o = {hour: '2-digit', minute: '2-digit'}; return (Math.abs(Date.parse(state.now) - d) > 72e6 ? d.toLocaleDateString(undefined, {day: 'numeric', month: 'short'}) + ', ' : '') + d.toLocaleTimeString(undefined, o).replace(/\s/g, '\u00a0'); };
const money = v => '$' + Number(v || 0).toLocaleString('en-US', {minimumFractionDigits: 2, maximumFractionDigits: 2});
const mmss = ms => Math.floor(ms / 60000) + ':' + String(Math.floor(ms / 1000) % 60).padStart(2, '0');

// ---------- pressing the stop ----------

// A reason in a sentence or two, for reading; the whole text, with every command and its output, goes behind a fold.
const inShort = text => {
  const [first, ...rest] = String(text || '').trim().split('\n'), more = rest.join('\n');
  const missing = [...new Set([...more.matchAll(/([\w.+-]+): (?:command )?not found\b/g)].map(m => m[1]))], ids = [...more.matchAll(/^check (\S+): /gm)].map(m => m[1]);
  let s = first.length > 220 ? first.slice(0, 220).replace(/\s+\S*$/, '') + ' …' : first;
  s = s && s[0].toUpperCase() + s.slice(1);
  if (/^Its checks could not run/.test(s) && missing.length) return 'Its checks could not run: the worker image lacks ' + missing.slice(0, 5).map(m => '“' + m + '”').join(', ') + (missing.length > 5 ? ' and more' : '') + '. Once the fleet uses an image that has ' + (missing.length > 1 ? 'them' : 'it') + ', let the job go on and the checks run again.';
  if (s && !/[.!?…:]$/.test(s)) s += '.';
  s = s.replace(/:$/, '.');
  if (/^Its checks fail on main, and repairs are switched off/.test(s)) s += ' To run them again, let it go on. To have it repaired, switch repairs on first (fleet set repairs=on).';
  return ids.length ? s + ' ' + (ids.length === 1 ? 'Check ' + ids[0] : ids.length > 6 ? 'More than 6 checks' : 'Checks ' + ids.join(', ')) + (ids.length === 1 ? ' is' : ' are') + ' concerned.' : s;
};
// A request to a frozen controller hangs, while the next one, on a new connection, may reach the other controller. So one goes out every
// second and is given up before the third: a browser has six connections to the board, and those that hang must not fill them. pause and
// ask(limit) are given, so that a test can run this without a browser.
const STOP = {again: 1000, limit: 1900, tries: 120};
function askStop(ask, note, pause) {
  return new Promise((done, fail) => {
    let over = false;
    const end = (f, x) => { if (!over) { over = true; f(x); } };
    (async () => {
      for (let n = 1; !over && n <= STOP.tries; n++) {
        ask(STOP.limit).then(x => end(done, x), e => { if (e.kind !== 'down' || n === STOP.tries) end(fail, e); else if (!over && n > 1) note(n); });
        await pause(STOP.again);
      }
    })();
  });
}

// What the number of logins means for the number of workers: a build or a review has one for itself, a run of checks needs none.
function loginLimit(pool, workers) {
  if (!pool || !pool.on || !(workers > 0)) return '';
  const n = pool.logins.filter(l => l.state !== 'refused' && l.state !== 'elsewhere').length;
  if (n >= workers) return '';
  return n === 0 ? 'No Codex login can be used, so no build or review starts, whatever this number is.'
    : 'With ' + n + ' Codex login' + (n === 1 ? '' : 's') + ', ' + (n === 1 ? 'only one build or review runs' : 'at most ' + n + ' builds and reviews run') + ' at once, whatever this number is. More workers only run checks.';
}
// The owner may send back finished work that has not landed. Its words stand in the history behind the commit they are about.
const canSendBack = j => (j.state === 'ready' || j.state === 'held') && !j.built && !!j.head_sha;
const sentBack = detail => { const at = detail.indexOf('\n'); return [detail.slice(0, at), detail.slice(at + 1)]; };
if (typeof module !== 'undefined' && module.exports) { module.exports = {inShort, decodeRecording, detailAt, momentsOf, stageOf, span, askStop, STOP, LOGIN, loginWords, loginLimit, matches, notesOf, canSendBack, sentBack}; return; }

// ---------- sources ----------

class Trouble extends Error { constructor(kind, message) { super(message); this.kind = kind; } }

function liveSource(token) {
  const reads = new Set();
  const call = async (method, path, body, limit) => {
    const stop = new AbortController(), timer = setTimeout(() => stop.abort(), limit);
    if (method === 'GET') reads.add(stop);
    try {
      const r = await fetch(path, {method, signal: stop.signal, cache: 'no-store', headers: {Authorization: 'Bearer ' + token, ...(body ? {'Content-Type': 'application/json'} : {})}, body: body && JSON.stringify(body)});
      const text = await r.text();
      if (r.status === 401) throw new Trouble('token', 'The controller did not accept this token.');
      if (r.status >= 500) throw new Trouble('down', 'The controller answered with an error (' + r.status + '): ' + (text.trim().slice(0, 200) || 'no reason given') + '.');
      if (!r.ok) throw new Trouble('no', text.trim().slice(0, 300));
      try { return JSON.parse(text); } catch { throw new Trouble('down', 'The answer was not from the controller.'); }
    } catch (e) {
      if (e instanceof Trouble) throw e;
      throw new Trouble('down', 'The controller did not answer.');
    } finally { clearTimeout(timer); reads.delete(stop); }
  };
  return {
    live: true,
    hush() { for (const r of reads) r.abort(); }, // a stop needs the connections
    load: id => call('GET', id ? '/api/jobs/' + id : '/api/state', null, 8000),
    act(name, a) {
      if (name === 'stop') return call('POST', '/api/stop', null, a);
      if (name === 'resume') return call('POST', '/api/resume', null, 20000);
      if (name === 'settings') return call('POST', '/api/settings', a, 10000);
      return call('POST', '/api/jobs/' + a.id + '/' + name, name === 'approve' ? {head: a.head} : name === 'sendback' ? {head: a.head, text: a.text} : null, 10000);
    },
  };
}

function recordedSource(rec) {
  const dec = decodeRecording(rec), moments = momentsOf(rec, dec);
  const src = {
    live: false, rec, dec, moments, t: 0, down: undefined,
    async load(id) { return id ? detailAt(rec, id, src.t, dec.iso) : src.now(); },
    now() {
      const i = dec.indexAt(src.t);
      src.down = dec.frames[i].down;
      return {...dec.state(i), now: dec.iso(src.t)};
    },
    async act(name) {
      const m = moments.find(m => m.kind === name && (name !== 'resume' || m.t > src.t));
      if (!m) throw new Trouble('no', 'This is a recording. There is nothing to act on.');
      player.go(rec.stop && name === 'stop' ? rec.stop.pressed_ms : m.t, 1);
    },
  };
  return src;
}

// ---------- drawing helpers ----------

const $ = id => document.getElementById(id);
const quietMotion = matchMedia('(prefers-reduced-motion: reduce)').matches;
function h(tag, props, ...kids) {
  const e = document.createElement(tag);
  for (const k in props) {
    const v = props[k];
    if (v == null || v === false) continue;
    if (k === 'class') e.className = v; else if (k.startsWith('on')) e.addEventListener(k.slice(2), v); else e.setAttribute(k, v === true ? '' : v);
  }
  e.append(...kids.flat().filter(x => x != null && x !== false));
  return e;
}
const SVG = 'http://www.w3.org/2000/svg';
function s(tag, attrs, text) {
  const e = document.createElementNS(SVG, tag);
  for (const k in attrs) e.setAttribute(k, attrs[k]);
  if (text != null) e.textContent = text;
  return e;
}
const put = (e, text) => { if (e.textContent !== text) e.textContent = text; };
const show = (e, on) => { if (e.hidden === on) e.hidden = !on; };
const attr = (e, k, v) => { if (v == null) { if (e.hasAttribute(k)) e.removeAttribute(k); } else if (e.getAttribute(k) !== String(v)) e.setAttribute(k, v); };

// Keeps one element per key, so a refresh never takes away what the owner is about to press.
function keyed(parent, items, key, make, update) {
  const had = parent.keyed || (parent.keyed = new Map()), next = new Map();
  let at = parent.firstChild;
  for (const it of items) {
    const k = key(it), e = had.get(k) || make(it);
    update(e, it);
    if (e === at) at = at.nextSibling; else parent.insertBefore(e, at);
    next.set(k, e);
  }
  for (const [k, e] of had) if (!next.has(k)) e.remove();
  parent.keyed = next;
}

// One tooltip for cells and bars, by pointer and by keyboard.
const tip = {
  owner: null,
  on(e, lines) {
    const open = () => {
      const got = lines(); if (!got) return;
      tip.owner = e;
      const box = $('tip'); box.replaceChildren(...got.map((l, i) => h('div', {class: i ? null : 'strong'}, l))); box.hidden = false;
      const r = e.getBoundingClientRect(), b = box.getBoundingClientRect();
      box.style.left = Math.max(8, Math.min(innerWidth - b.width - 8, r.left + r.width / 2 - b.width / 2)) + 'px';
      box.style.top = (r.top - b.height - 8 > 8 ? r.top - b.height - 8 : r.bottom + 8) + 'px';
    };
    const close = () => { if (tip.owner === e) { tip.owner = null; $('tip').hidden = true; } };
    e.addEventListener('pointerenter', ev => { if (ev.pointerType !== 'touch') open(); });
    e.addEventListener('pointerleave', close); e.addEventListener('focus', () => { if (e.matches(':focus-visible')) open(); }); e.addEventListener('blur', close);
  },
};
addEventListener('scroll', () => { $('tip').hidden = true; }, {passive: true});

// ---------- the board ----------

const FEW = innerWidth < 600 ? 12 : 25;
let source = null, state = null, gotAt = 0, trouble = null;
let openJob = null, openFrom = null, detailData = null, detailErr = '', jobsShown = FEW, needsShown = 6;
const RECORDED_WHY = 'Not available here: this is a recording, so there is nothing to act on.';
const by = who => who === 'owner' ? 'the operator' : who || 'unknown';

function draw() {
  if (!state) return;
  show($('loading'), false); show($('login'), false); show($('main'), true);
  drawTrouble();
  const st = state;
  st.stages = st.stages || st.jobs.map(j => stageOf(j, st.control));
  const note = [st.forge && st.forge.note, st.plan && st.plan.note].filter(Boolean).join(' ');
  put($('repo'), st.repo || ''); show($('repo'), !!st.repo);
  put($('accounts'), note); show($('accounts'), !!note);
  drawStop(st); drawWorkers(st); drawPipe(st); drawNeeds(st); drawWeeks(st); drawNumbers(st); drawPool(st); drawJobs(st); drawSettings(st); drawDetail();
}

function drawTrouble() {
  const box = $('trouble'), age = Date.now() - gotAt;
  let text = '';
  if (source.live) {
    if (trouble) text = trouble.message + (state ? ' Everything below is what it said ' + span(age) + ' ago. Trying again every second.' : ' Trying again every second.');
    put($('link-state'), trouble ? 'Not connected' : state ? 'Live' : '');
    attr($('link-state'), 'data-ok', trouble ? 'no' : 'yes');
  } else if (source.down !== undefined) {
    text = 'At this point in the recording the controller was not answering. The board shows the last state before that.';
  }
  put(box, text); show(box, !!text);
  document.body.classList.toggle('stale', !!text && !!state);
}

// ----- stop -----

const stopper = {phase: '', left: 0, timer: 0, armed: 0, note: '', quietUntil: 0};
function stopNote(text) { stopper.note = text; put($('stop-note'), text); }
function disarm() { clearInterval(stopper.timer); if (stopper.phase === 'ask') stopper.phase = ''; draw(); }

$('stop-btn').addEventListener('click', async () => {
  if (Date.now() < stopper.quietUntil || stopper.phase === 'sending') return;
  if (stopper.phase !== 'ask') {
    stopper.phase = 'ask'; stopper.left = 3; stopper.armed = Date.now();
    stopNote('Press again within 3 seconds to stop every worker.');
    stopper.timer = setInterval(() => { if (--stopper.left <= 0) { stopNote('Not stopped. The 3 seconds passed.'); disarm(); } else draw(); }, 1000);
    draw(); return;
  }
  if (Date.now() - stopper.armed < 350) return; // a double click is not a confirmation
  clearInterval(stopper.timer);
  stopper.phase = 'sending'; stopNote(''); draw();
  try {
    if (source.live) {
      quiet(); source.hush();
      const src = source, again = n => stopNote('The stop has not reached a controller yet. Trying again (' + n + '). “fleet stop --db” on the command line can write it straight to the database.');
      await askStop(limit => src.act('stop', limit), again, ms => new Promise(r => setTimeout(r, ms)));
    } else await source.act('stop');
    stopNote('');
  } catch (e) { stopNote('The stop did not go through. ' + e.message + ' You can also run “fleet stop --db” on the command line.'); }
  stopper.phase = ''; stopper.quietUntil = Date.now() + 1500;
  if (source.live) poll(); else draw();
  if (!$('resume-btn').hidden) $('resume-btn').focus({preventScroll: true});
});
$('resume-btn').addEventListener('click', async () => {
  if (Date.now() < stopper.quietUntil) return; // it takes the place of the stop button: ignore a click meant for that
  $('resume-btn').disabled = true;
  try { await source.act('resume'); stopNote(''); } catch (e) { stopNote('Still stopped. ' + e.message); }
  $('resume-btn').disabled = false;
  stopper.quietUntil = Date.now() + 800;
  if (source.live) poll(); else draw();
});

// The code host. A recording made before there was a choice says nothing, and is of GitHub.
const host = st => st.forge && st.forge.kind === 'gitlab' ? 'GitLab' : 'GitHub';

function drawStop(st) {
  const c = st.control, b = $('stop-btn'), r = $('resume-btn'), on = c.stopped;
  attr($('stop'), 'data-on', on ? 'yes' : 'no');
  put($('stop-h'), (source.live && trouble ? 'Last seen: ' : '') + (on ? 'stopped' : 'running'));
  put($('stop-text'), on
    ? 'Since ' + clock(c.stopped_at) + ' (' + ago(c.stopped_at, st.now) + '), by ' + by(c.stopped_by) + '. No worker runs, no model is called and nothing is written to ' + host(st) + '. Unfinished jobs carry on after you resume.'
    : st.live.length ? 'Stop halts every worker, every model call and every ' + host(st) + ' write at once. Unfinished jobs go back in the queue.' : 'No worker is busy right now.');
  show(b, !on); show(r, on);
  put(b, stopper.phase === 'ask' ? 'Stop everything? ' + stopper.left : stopper.phase === 'sending' ? 'Stopping…' : 'Stop everything');
  attr(b, 'data-ask', stopper.phase === 'ask' ? '' : null);
  if (!source.live) {
    const canStop = source.moments.some(m => m.kind === 'stop'), canGo = source.moments.some(m => m.kind === 'resume' && m.t > source.t);
    b.disabled = !canStop; r.disabled = !canGo;
    if (!stopper.note) put($('stop-note'), !on ? (canStop ? 'In this recording, the button takes you to the moment the stop was really pressed.' : 'No stop was pressed in this recording, so the button is off.')
      : canGo ? 'Goes to the moment the fleet was resumed.' : 'The recording ends before the fleet was resumed.');
  }
}

// ----- workers -----

let slots = new Map();
function drawWorkers(st) {
  const max = st.control.max_workers, live = st.live;
  const dark = goingDark(st);
  put($('workers-count'), dark || st.control.stopped && !live.length ? 'Stopped' : live.length + ' of ' + max + ' busy');
  // A worker keeps its cell for as long as it lives.
  const next = new Map(), used = new Set();
  const names = dark ? dark.rows : live;
  const id = w => dark ? w.pod : w.pod || w.attempt;
  for (const w of names) if (slots.has(id(w))) { next.set(id(w), slots.get(id(w))); used.add(slots.get(id(w))); }
  let free = 0;
  for (const w of names) if (!next.has(id(w))) { while (used.has(free)) free++; next.set(id(w), free); used.add(free); }
  slots = next;
  const n = Math.min(60, Math.max(max, names.length)), cells = Array.from({length: n}, (_, i) => ({i, w: null}));
  let over = 0;
  for (const w of names) { const at = slots.get(id(w)); if (at < n) cells[at].w = w; else over++; }
  const box = $('cells');
  keyed(box, cells, c => c.i, () => {
    const b = h('button', {type: 'button', class: 'cell', tabindex: '-1'});
    b.addEventListener('click', () => { if (b.w && b.w.job) openDetail(b.w.job, b); });
    tip.on(b, () => b.lines);
    return b;
  }, (b, c) => {
    const w = b.w = c.w;
    let cls = 'cell free', text = '', label = 'Free';
    b.lines = null;
    if (w && dark) {
      const gone = w.gone_ms != null && w.gone_ms <= source.t;
      const took = w.gone_ms == null ? null : ((w.gone_ms - dark.pressed) / 1000).toFixed(1) + ' s';
      cls = 'cell ' + (gone ? 'gone' : 'going'); text = gone ? took : '…';
      label = w.pod + (gone ? ': gone ' + took + ' after the stop' : ': shutting down');
      b.lines = [gone ? 'Gone after ' + took : 'Shutting down', w.pod];
    } else if (w) {
      const [doing, letter] = KIND[w.kind] || [w.kind, '?'];
      const quiet = w.running && w.seen_s >= 10;
      cls = 'cell ' + w.kind + (w.running ? '' : ' starting') + (quiet ? ' quiet-worker' : ''); text = letter + (quiet ? '!' : '');
      const what = w.running ? doing : 'Starting: ' + doing.toLowerCase();
      label = what + ', ' + w.key + ', ' + w.title + ', for ' + span(Date.parse(st.now) - Date.parse(w.started_at));
      b.lines = [what + ' for ' + span(Date.parse(st.now) - Date.parse(w.started_at)), w.key + ' · ' + w.title, ...(quiet ? ['Not heard from for ' + w.seen_s + ' s. It will be replaced if that goes on.'] : [])];
    }
    if (b.className !== cls) b.className = cls;
    put(b, text); attr(b, 'aria-label', label);
    if (b.disabled === !!w) b.disabled = !w;
  });
  const usable = [...box.children].filter(b => !b.disabled);
  if (!usable.some(b => b.tabIndex === 0)) { for (const b of box.children) b.tabIndex = -1; if (usable[0]) usable[0].tabIndex = 0; }
  const count = k => live.filter(w => w.kind === k).length;
  const items = dark ? [] : [...Object.keys(KIND).map(k => ({k, c: 'cell ' + k, l: KIND[k][1], t: KIND[k][0] + ' ' + count(k)})), {k: 'starting', c: 'cell starting', l: '', t: 'Starting ' + live.filter(w => !w.running).length}, {k: 'free', c: 'cell free', l: '', t: (st.control.stopped ? 'Stopped ' : 'Free ') + Math.max(0, max - live.length)}];
  keyed($('legend'), items, x => x.k, x => h('li', {}, h('i', {class: x.c, 'aria-hidden': 'true'}, x.l), h('span')), (e, x) => put(e.lastChild, x.t));
  let note = over ? 'And ' + plural(over, 'more worker') + ' not drawn.' : '';
  if (dark) {
    const gone = dark.rows.filter(w => w.gone_ms != null && w.gone_ms <= source.t).length, known = dark.rows.filter(w => w.gone_ms != null);
    note = dark.rows.length ? gone + ' of ' + dark.rows.length + ' workers gone' + (gone && gone === dark.rows.length ? '. The last one took ' + ((Math.max(...known.map(w => w.gone_ms)) - dark.pressed) / 1000).toFixed(1) + ' s.' : ', ' + ((source.t - dark.pressed) / 1000).toFixed(1) + ' s after the stop.') + (known.length < dark.rows.length ? ' ' + (dark.rows.length - known.length) + ' were not seen to leave before the recording ended.' : '')
      + ' Each cell shows how long that worker took.' : 'This recording did not note when each worker was gone.';
  }
  put($('workers-note'), note);
}
// During a recorded stop: the workers that were alive when it was pressed, with the moment each was really gone.
function goingDark(st) {
  if (source.live || !source.rec.stop) return null;
  const stop = source.rec.stop, back = source.moments.find(m => m.kind === 'resume' && m.t > stop.pressed_ms);
  if (source.t < stop.pressed_ms || (back && source.t >= back.t)) return null;
  if (!stop.jobs) {
    // The frame just before the stop says which job each pod had.
    stop.jobs = new Map();
    for (let i = source.dec.indexAt(stop.pressed_ms), n = 0; i >= 0 && n < 40; i--, n++) for (const a of source.dec.frames[i].live.values()) if (!stop.jobs.has(a.pod)) stop.jobs.set(a.pod, a.job);
  }
  return {pressed: stop.pressed_ms, rows: stop.workers.map(w => ({...w, job: stop.jobs.get(w.pod)}))};
}
$('cells').addEventListener('keydown', e => {
  const step = {ArrowRight: 1, ArrowLeft: -1, ArrowDown: 0, ArrowUp: 0, Home: 0, End: 0};
  if (!(e.key in step)) return;
  const all = [...e.currentTarget.children].filter(b => !b.disabled), i = all.indexOf(document.activeElement);
  if (i < 0) return;
  e.preventDefault();
  let to = all[i + step[e.key]];
  if (e.key === 'Home') to = all[0]; else if (e.key === 'End') to = all[all.length - 1];
  else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    const r = all[i].offsetTop, x = all[i].offsetLeft, rows = all.filter(b => e.key === 'ArrowDown' ? b.offsetTop > r : b.offsetTop < r);
    if (rows.length) { const y = e.key === 'ArrowDown' ? rows[0].offsetTop : rows[rows.length - 1].offsetTop; to = rows.filter(b => b.offsetTop === y).sort((a, b) => Math.abs(a.offsetLeft - x) - Math.abs(b.offsetLeft - x))[0]; }
  }
  if (to) { all[i].tabIndex = -1; to.tabIndex = 0; to.focus(); }
});

// ----- stages -----

function stageCounts(st) {
  const n = {...st.counts}, wait = st.stages.filter(x => x === 'approval').length;
  n.approval = wait; n.ready = Math.max(0, (n.ready || 0) - wait);
  return n;
}
function drawPipe(st) {
  const n = stageCounts(st);
  keyed($('pipe'), LINE, x => x, x => h('li', {}, h('button', {type: 'button', onclick: () => { $('stage').value = x; jobsShown = FEW; draw(); $('jobs').scrollIntoView({behavior: quietMotion ? 'auto' : 'smooth'}); $('jobs').focus({preventScroll: true}); }}, h('span', {class: 'n'}), h('span', {class: 'l'}, STAGE[x]))),
    (e, x) => { put(e.firstChild.firstChild, String(n[x] || 0)); attr(e, 'data-zero', n[x] ? null : ''); attr(e, 'data-you', x === 'approval' && n[x] ? '' : null); });
  put($('pipe-off'), ['held', 'failed', 'cancelled'].map(k => STAGE[k] + ' ' + (n[k] || 0)).join('  ·  '));
}

// ----- needs you -----

const changedHead = new Map(), busy = new Map(), said = new Map();
async function act(name, a) {
  busy.set(a.id, name); said.delete(a.id); draw();
  try { await source.act(name, a); } catch (e) { said.set(a.id, 'That did not go through. ' + e.message); a.failed = true; if (e.kind === 'token') lostToken(e); }
  busy.delete(a.id);
  if (source.live) await poll(); else draw();
}
function whyNeeds(j, stage, st) {
  if (stage === 'approval' && j.built) return 'This work is on main already, and its checks passed there. Closing it marks the job as finished. Nothing is merged.';
  if (stage === 'approval') return 'Its review passed.' + (j.reason ? ' ' + inShort(j.reason) : '') + (st.control.merge_mode === 'auto' ? ' It is marked as needing a person, so it does not merge by itself.' : '');
  if (stage === 'failed') return 'Gave up after ' + plural(j.tries, 'try').replace('trys', 'tries') + '. ' + inShort(j.reason);
  if (stage === 'overdue') return inShort(j.reason) + ' It has waited for more than an hour. Look there whether they have started. The fleet goes on asking, and goes on by itself once they have passed.';
  return inShort(j.reason) || 'Held, with no reason given.';
}
// Buttons for a job that needs the owner. The approve button carries the commit it shows, so what is approved is what was read.
function buttons() {
  const no = source.live ? null : 'true';
  const yes = h('button', {type: 'button', class: 'primary', onclick: () => { if (source.live && yes.dataset.head) act('approve', {id: +yes.dataset.id, head: yes.dataset.head}); }});
  const go = h('button', {type: 'button', onclick: () => source.live && act('release', {id: +go.dataset.id})}, 'Let it go on');
  const cancel = h('button', {type: 'button', class: 'danger', onclick: () => {
    if (!source.live) return;
    if (cancel.dataset.ask) { clearTimeout(cancel.timer); delete cancel.dataset.ask; act('cancel', {id: +cancel.dataset.id}); return; }
    cancel.dataset.ask = '1'; cancel.textContent = 'Cancel for good?';
    cancel.timer = setTimeout(() => { delete cancel.dataset.ask; cancel.textContent = 'Cancel job'; }, 3000);
  }}, 'Cancel job');
  const note = h('p', {class: 'error', role: 'status'});
  const e = h('div', {class: 'acts'}, yes, go, cancel, note);
  for (const b of [yes, go, cancel]) { attr(b, 'aria-disabled', no); attr(b, 'title', source.live ? null : RECORDED_WHY); }
  e.update = (j, stage) => {
    for (const b of [yes, go, cancel]) { b.dataset.id = j.id; b.disabled = busy.has(j.id); }
    show(yes, stage === 'approval'); show(go, stage === 'held' || stage === 'failed'); show(cancel, !['done', 'landing', 'cancelled'].includes(j.state));
    const seen = changedHead.get(j.id);
    if (!seen || seen.head !== j.head_sha) changedHead.set(j.id, {head: j.head_sha, at: seen ? Date.now() : 0});
    const fresh = Date.now() - changedHead.get(j.id).at < 2000; // do not let a new commit slip under a finger already on its way down
    if (fresh) yes.disabled = true;
    yes.dataset.head = j.head_sha;
    put(yes, busy.get(j.id) === 'approve' ? (j.built ? 'Closing…' : 'Approving…') : fresh ? 'New commit: read again' : j.built ? 'Close as finished' : 'Approve merging commit ' + short(j.head_sha));
    put(note, said.get(j.id) || ''); show(note, said.has(j.id));
  };
  return e;
}
// Keep typing through a refresh, but only send the words with the commit the owner read.
const drafts = new Map();
const draftKey = (id, head) => id + ':' + head;
const words = h('textarea', {id: 'words', rows: 3, maxlength: 1900, oninput: () => { drafts.set(draftKey(again.dataset.id, again.dataset.head), words.value); sendable(); }});
const again = h('button', {type: 'button', onclick: async () => {
  const a = {id: +again.dataset.id, head: again.dataset.head, text: words.value.trim()};
  if (!source.live || !a.text) return;
  await act('sendback', a);
  if (!a.failed) {
    drafts.delete(draftKey(a.id, a.head));
    if (+again.dataset.id === a.id && again.dataset.head === a.head) { words.value = ''; sendable(); }
  }
}});
const sendBox = h('div', {class: 'send'}, h('label', {for: 'words'}, 'Or say what must be put right. The next build carries on from this commit, and the next review looks whether it is done.'), words, again);
function sendable() { const id = +again.dataset.id; words.disabled = !source.live || busy.has(id); again.disabled = source.live && (busy.has(id) || again.dataset.fresh === '1' || !words.value.trim()); }
sendBox.update = j => {
  show(sendBox, canSendBack(j));
  if (again.dataset.id !== String(j.id) || again.dataset.head !== j.head_sha) {
    again.dataset.id = j.id; again.dataset.head = j.head_sha;
    words.value = drafts.get(draftKey(j.id, j.head_sha)) || '';
  }
  again.dataset.fresh = Date.now() - (changedHead.get(j.id) || {at: 0}).at < 2000 ? '1' : '';
  put(again, busy.get(j.id) === 'sendback' ? 'Sending back…' : 'Send back'); attr(again, 'aria-disabled', source.live ? null : 'true'); attr(again, 'title', source.live ? null : RECORDED_WHY);
  sendable();
};
const tagFor = (j, always) => isReal(j) || !source.live && !always ? '' /* the band at the top says it for all of them */ : j.data_class === 'replay' ? 'Practice: replayed history' : 'Practice: made up';

function drawNeeds(st) {
  const list = [];
  st.jobs.forEach((j, i) => { if (['approval', 'overdue', 'held', 'failed'].includes(st.stages[i])) list.push({j, stage: st.stages[i]}); });
  const rank = {approval: 0, overdue: 1, held: 2, failed: 3};
  list.sort((a, b) => rank[a.stage] - rank[b.stage] || (a.j.updated_at < b.j.updated_at ? -1 : 1));
  // The list the controller sends is cut at 1000 jobs; the counts are not.
  const missing = Math.max(0, (st.counts.held || 0) + (st.counts.failed || 0) - list.filter(x => ['held', 'failed'].includes(x.stage)).length), total = list.length + missing;
  put($('needs-count'), total ? plural(total, 'job') : '');
  attr($('needs'), 'data-some', total ? '' : null);
  const link = $('needs-link'); put(link, total + ' waiting for you'); show(link, total > 0);
  put($('needs-why'), (total ? '' : 'Nothing is waiting for you. ') + (list.some(x => x.stage === 'approval' && !x.j.built) ? 'Once you approve a job, its checks run, and it merges only if they pass. If they pass but prove too little, you are asked once more. ' : '') + (total && !source.live ? 'The buttons are off: this is a recording, so there is nothing to act on. ' : '') + (missing ? plural(missing, 'older job') + ' held or given up on ' + (missing === 1 ? 'is' : 'are') + ' not listed here. “fleet status” on the command line shows the counts.' : ''));
  show($('needs-why'), !!$('needs-why').textContent);
  keyed($('needs-list'), list.slice(0, needsShown), x => x.j.id, x => {
    const e = h('li', {}, h('div', {class: 'need-text'},
      h('p', {class: 'need-kind'}), h('button', {type: 'button', class: 'title', onclick: () => openDetail(x.j.id, e.querySelector('.title'))}), h('p', {class: 'why'}), h('p', {class: 'sha'})));
    e.append(e.acts = buttons());
    return e;
  }, (e, {j, stage}) => {
    const [kind, title, why, sha] = e.firstChild.children;
    put(kind, STAGE[stage] + ' · Job ' + j.id + ' · ' + j.key + ' · ' + ago(j.updated_at, st.now) + (tagFor(j) ? ' · ' + tagFor(j) : ''));
    put(title, j.title || j.key); put(why, whyNeeds(j, stage, st));
    put(sha, j.head_sha ? (j.built ? 'Checked on commit: ' : 'Commit: ') + j.head_sha + (j.pr ? ' · pull request ' + j.pr : '') : 'No commit yet: it starts building when you let it go on.');
    e.acts.update(j, stage);
  });
  const more = $('needs-more'), rest = list.length - needsShown;
  show(more, rest > 0 || needsShown > 6 && list.length > 6); put(more, rest > 0 ? 'Show all ' + list.length : 'Show fewer');
}
$('needs-more').addEventListener('click', () => { needsShown = needsShown > 6 ? 6 : 1e9; draw(); });

// ----- weeks -----

function weekKeys(now, n) {
  const d = new Date(now); d.setUTCHours(0, 0, 0, 0); d.setUTCDate(d.getUTCDate() - (d.getUTCDay() + 6) % 7);
  return Array.from({length: n}, (_, i) => { const x = new Date(d); x.setUTCDate(x.getUTCDate() - 7 * (n - 1 - i)); return x.toISOString().slice(0, 10); });
}
let weeksSig = '';
function drawWeeks(st) {
  const wide = $('weeks-real').clientWidth || 300;
  const sig = JSON.stringify([st.weeks, wide, st.now.slice(0, 10)]);
  if (sig === weeksSig) return;
  weeksSig = sig;
  const rows = weekKeys(st.now, wide < 420 ? 8 : 12).map(week => {
    const of = c => (st.weeks.find(w => w.week === week && w.data_class === c) || {done: 0}).done;
    return {week, real: of('real'), replay: of('replay'), fake: of('fake')};
  });
  const now = rows[rows.length - 1], practice = rows.some(r => r.replay + r.fake);
  put($('weeks-now'), now.real + ' of ' + TARGET + ' this week');
  put($('weeks-empty'), rows.some(r => r.real) ? '' : 'No real job has finished yet. The target is ' + TARGET + ' a week.');
  show($('practice'), practice);
  bars($('weeks-real'), rows, r => r.real, TARGET, 'Real jobs finished each week, against the target of ' + TARGET, r => [plural(r.real, 'real job') + ' finished', 'Week of ' + day(r.week), 'Target ' + TARGET]);
  if (practice) {
    put($('practice-text'), 'This week: ' + now.replay + ' replayed from real history, ' + now.fake + ' made up.');
    bars($('weeks-practice'), rows, r => r.replay + r.fake, 0, 'Practice jobs finished each week', r => [plural(r.replay + r.fake, 'practice job') + ' finished', 'Week of ' + day(r.week), r.replay + ' replayed, ' + r.fake + ' made up']);
  }
  $('weeks-table').replaceChildren(h('table', {}, h('thead', {}, h('tr', {}, ['Week of', 'Real', 'Target', 'Replayed', 'Made up'].map(x => h('th', {scope: 'col'}, x)))),
    h('tbody', {}, rows.map(r => h('tr', {}, h('th', {scope: 'row'}, day(r.week)), [r.real, TARGET, r.replay, r.fake].map(v => h('td', {}, String(v))))))));
}
const day = w => new Date(w + 'T00:00:00Z').toLocaleDateString(undefined, {day: 'numeric', month: 'short', timeZone: 'UTC'});
function bars(box, rows, value, target, name, lines) {
  const W = box.clientWidth || 300, H = target ? ($('practice').hidden ? 270 : 200) : 120, L = 34, R = 8, T = 22, B = 24;
  const top = Math.max(target * 1.2, ...rows.map(value), 5), step = [1, 2, 5, 10, 20, 50, 100, 200, 500, 1000].find(x => top / x <= 4) || Math.ceil(top / 4), max = Math.ceil(top / step) * step;
  const y = v => T + (H - T - B) * (1 - v / max), slot = (W - L - R) / rows.length, bw = Math.min(24, slot - 6);
  const g = s('svg', {width: W, height: H, viewBox: `0 0 ${W} ${H}`, role: 'group', 'aria-label': name});
  for (let v = 0; v <= max; v += step) {
    g.append(s('line', {x1: L, x2: W - R, y1: y(v), y2: y(v), class: v ? 'grid' : 'base'}), s('text', {x: L - 8, y: y(v) + 4, 'text-anchor': 'end', class: 'tick'}, String(v)));
  }
  rows.forEach((r, i) => {
    const v = value(r), x = L + slot * i + (slot - bw) / 2, last = i === rows.length - 1, k = s('g', {class: 'bar' + (target ? '' : ' practice'), tabindex: 0, role: 'img', 'aria-label': lines(r).join(', ')});
    k.append(s('rect', {x: L + slot * i, y: T, width: slot, height: H - T - B, class: 'hit'}));
    if (v) { const a = y(v), c = Math.min(4, y(0) - a); k.append(s('path', {d: `M${x} ${y(0)}V${a + c}Q${x} ${a} ${x + c} ${a}H${x + bw - c}Q${x + bw} ${a} ${x + bw} ${a + c}V${y(0)}Z`, class: 'mark'})); }
    tip.on(k, () => lines(r)); g.append(k);
    if (last && v) g.append(s('text', {x: x + bw / 2, y: y(v) - 6, 'text-anchor': 'middle', class: 'val'}, String(v)));
    const every = slot < 48 ? 2 : 1;
    if ((rows.length - 1 - i) % every === 0) g.append(s('text', {x: last ? W - R : L + slot * (i + .5), y: H - 6, 'text-anchor': last ? 'end' : 'middle', class: 'tick'}, last && slot * every > 58 ? 'This week' : day(r.week)));
  });
  if (target) g.append(s('line', {x1: L, x2: W - R, y1: y(target), y2: y(target), class: 'target'}), s('text', {x: L + 4, y: y(target) - 6, class: 'val'}, 'Target ' + target));
  box.replaceChildren(g);
}
new ResizeObserver(() => { if (state) drawWeeks(state); }).observe($('weeks-real'));

// ----- numbers -----

function drawNumbers(st) {
  const c = st.control, sum = (cls, f) => st.weeks.filter(w => cls(w.data_class)).reduce((n, w) => n + w[f], 0);
  const anyReal = sum(x => x === 'real', 'done') > 0, cls = x => anyReal ? x === 'real' : true;
  const done = sum(cls, 'done'), first = sum(cls, 'first_time'), all = sum(() => true, 'done');
  const pool = st.pool && st.pool.on ? st.pool : null, counted = pool && pool.runs > 0;
  const cap = Number(c.daily_usd_cap), plan = st.plan && st.plan.on || pool, fakeMoney = source.live ? '' : ' Made-up prices: the model is fake.';
  const byPlan = pool ? ' At the prices that you have set. What a ChatGPT login does is covered by its plan.' : plan ? ' At list prices, as Claude Code counts it. Your subscription covers it, so it is not billed. Runs that were cut off are not in it.' : '';
  const rows = [
    {k: 'Passed first time', v: done ? Math.round(100 * first / done) + '%' : 'None yet', n: done ? first + ' of ' + plural(done, 'finished job') + ', last 26 weeks.' + (anyReal ? '' : ' Practice jobs only.') : 'No job has finished yet.'},
    ...(counted ? [{k: 'Builds and reviews today', v: pool.runs_today + ' of ' + pool.runs, n: 'The price of the model is not known, so these are counted in place of money.' + (pool.runs_today >= pool.runs ? ' The limit is reached: new ones wait until midnight UTC.' : ''), m: pool.runs_today / pool.runs}] : [
    {k: plan ? 'Model use today' : 'Model spend today', v: money(st.usd_today), n: (cap ? 'Of ' + money(cap) + ' allowed.' + (Number(st.usd_today) >= cap ? ' Used up: workers wait until midnight UTC.' : '') : 'The budget is $0, so the model is switched off. Raise it in Settings.') + byPlan + fakeMoney, m: cap ? st.usd_today / cap : 1},
    {k: plan ? 'Model use per finished job' : 'Model spend per finished job', v: all ? money(st.usd_total / all) : 'None yet', n: money(st.usd_total) + ' in total, unfinished jobs included.' + fakeMoney}]),
    {k: host(st) + ' writes, last hour', v: st.writes_last_hour + ' of ' + c.writes_per_hour, n: (st.writes_waiting ? st.writes_waiting + ' waiting.' : 'None waiting.') + (st.writes_last_hour >= c.writes_per_hour ? ' The hourly limit is reached, so new ones wait.' : ''), m: c.writes_per_hour ? st.writes_last_hour / c.writes_per_hour : 1},
    ...(c.intake ? [{k: 'Taking in briefs', v: c.intake === 'on' ? 'On' : 'Off', n: c.intake !== 'on' ? 'Briefs on main become jobs only when someone submits them. To change it: fleet set intake=on' : (c.intake_note || 'Not read yet.') + (c.intake_at ? ' Last read ' + ago(c.intake_at, st.now) + '.' : '')}] : []),
    ...(c.repairs ? [{k: 'Repairing work on main', v: c.repairs === 'on' ? 'On' : 'Off', n: c.repairs === 'on' ? 'When a check fails on work that is on main already, a worker repairs it. That uses the model.' : 'When a check fails on work that is on main already, the job waits for you. To change it: fleet set repairs=on'}] : []),
    ...(st.owed && st.owed.approvals ? [{k: 'Approvals not posted yet', v: String(st.owed.approvals), n: st.owed.reviewer ? 'They are on their way. A job lands after its approval is posted.' : 'No reviewer account is set up, so they stay here.'}] : []),
    {k: 'Workers lost', v: String(st.worker_losses), n: 'Crashed or killed, since the start. Each is replaced, and it does not use up a try.'},
  ];
  keyed($('nums'), rows, r => r.k, r => h('div', {}, h('dt', {}, r.k), h('dd', {class: 'v'}), h('dd', {class: 'meter', 'aria-hidden': 'true'}, h('i')), h('dd', {class: 'note'})), (e, r) => {
    put(e.children[1], r.v); put(e.children[3], r.n); show(e.children[2], r.m != null);
    if (r.m != null) { const m = Math.min(1, r.m); e.children[2].firstChild.style.width = (m * 100).toFixed(1) + '%'; attr(e.children[2], 'data-level', r.m >= 1 ? 'full' : r.m >= .8 ? 'high' : null); }
  });
}

// ----- logins of Codex -----

function drawPool(st) {
  const p = st.pool;
  show($('pool'), !!(p && p.on));
  if (!p || !p.on) return;
  const n = x => p.logins.filter(l => l.state === x).length;
  put($('pool-count'), p.logins.length ? n('ok') + ' of ' + p.logins.length + ' free' : 'None');
  const empty = p.logins.length ? '' : 'The pool is empty, so no build or review starts. Add a login with: codex-login.sh NAME';
  const note = [p.note, empty].filter(Boolean).join(' ');
  put($('pool-note'), note); show($('pool-note'), !!note);
  keyed($('pool-list'), p.logins, l => l.name, () => h('li', {}, h('span', {}, h('b', {}), ' ', h('span', {class: 'note'})), h('span', {class: 'stage'}), h('p', {class: 'note'})), (e, l) => {
    const w = loginWords(l, st.now, clock);
    put(e.children[0].children[0], l.name); put(e.children[0].children[1], LOGIN_KIND[l.kind] || l.kind);
    put(e.children[1], w.state); attr(e.children[1], 'data-tone', w.tone); put(e.children[2], w.more);
  });
}

// ----- job list -----

const FILTERS = [['', 'All stages'], ['you', 'Waiting for you'], ['active', 'Being worked on'], ...[...LINE, 'overdue', 'held', 'failed', 'cancelled'].map(x => [x, STAGE[x]])];
$('stage').append(...FILTERS.map(([v, t]) => h('option', {value: v}, t)));
$('q').addEventListener('input', () => { jobsShown = FEW; draw(); });
$('stage').addEventListener('change', () => { jobsShown = FEW; draw(); });
$('jobs-more').addEventListener('click', () => { jobsShown += 100; draw(); });
const tone = x => x === 'done' ? 'good' : ['approval', 'overdue', 'held', 'failed'].includes(x) ? 'you' : ['queued', 'cancelled'].includes(x) ? 'idle' : 'busy';
function drawJobs(st) {
  const q = $('q').value.trim().toLowerCase(), f = $('stage').value, hits = [];
  st.jobs.forEach((j, i) => {
    const x = st.stages[i], group = {you: ['approval', 'overdue', 'held', 'failed'], active: ['building', 'publishing', 'reviewing', 'ready', 'landing']}[f];
    if (f && (group ? !group.includes(x) : f !== x)) return;
    if (q && !matches(j, q)) return;
    hits.push({j, x});
  });
  const total = Object.values(st.counts).reduce((a, b) => a + b, 0);
  put($('jobs-count'), (q || f ? hits.length + ' found' : plural(total, 'job')) + (total > st.jobs.length ? ', latest ' + st.jobs.length + ' searchable' : ''));
  const list = $('job-list');
  keyed(list, hits.slice(0, jobsShown), r => r.j.id, r => {
    const b = h('button', {type: 'button', onclick: () => openDetail(r.j.id, b)}, h('span', {class: 'stage'}), h('span', {class: 'name'}, h('span', {class: 't'}), h('span', {class: 'k'})), h('span', {class: 'extra'}), h('span', {class: 'ago'}));
    return h('li', {}, b);
  }, (e, {j, x}) => {
    const [stage, name, extra, when] = e.firstChild.children;
    put(stage, STAGE[x]); attr(stage, 'data-tone', tone(x));
    put(name.firstChild, j.title || j.key); put(name.lastChild, 'Job ' + j.id + ' · ' + j.key + (j.pr ? ' · pull request ' + j.pr : '') + (tagFor(j) ? ' · ' + tagFor(j) : ''));
    const bits = []; if (j.tries) bits.push('sent back ' + (j.tries === 1 ? 'once' : j.tries + ' times')); if (j.losses) bits.push(plural(j.losses, 'worker') + ' lost');
    put(extra, bits.join(', ')); put(when, ago(j.done_at || j.updated_at, st.now));
    attr(e.firstChild, 'aria-current', j.id === openJob ? 'true' : null);
  });
  if (!hits.length) { if (!list.nextSibling.classList || !list.nextElementSibling.classList.contains('none')) list.after(h('p', {class: 'note none'})); put(list.nextElementSibling, st.jobs.length ? 'No job matches.' : 'No jobs yet. “fleet submit” or “fleet import” adds them.'); }
  else if (list.nextElementSibling.classList.contains('none')) list.nextElementSibling.remove();
  show($('jobs-more'), hits.length > jobsShown); put($('jobs-more'), 'Show ' + Math.min(100, hits.length - jobsShown) + ' more');
}

// ----- one job -----

function openDetail(id, from) {
  openJob = id; openFrom = from; detailData = null; detailErr = ''; detailSig = '';
  $('detail-body').replaceChildren(); $('tip').hidden = true;
  show($('detail'), true); document.body.classList.add('with-detail');
  loadDetail(); draw(); $('detail').focus({preventScroll: true}); $('detail-body').scrollTop = 0;
}
function closeDetail() {
  if (openJob == null) return;
  openJob = null; show($('detail'), false); document.body.classList.remove('with-detail');
  if (openFrom && openFrom.isConnected) openFrom.focus({preventScroll: true});
  draw();
}
$('detail-close').addEventListener('click', closeDetail);
addEventListener('keydown', e => { if (e.key === 'Escape') { if (stopper.phase === 'ask') { stopNote('Not stopped.'); disarm(); } else closeDetail(); } });
async function loadDetail() {
  const id = openJob;
  if (id == null) return;
  try { const d = await source.load(id); if (id === openJob) { detailData = d; detailErr = ''; } } catch (e) { if (id === openJob) detailErr = e.message; }
  if (id === openJob) drawDetail();
}
let detailSig = '', detailActs = null;
function drawDetail() {
  if (openJob == null) return;
  const st = state, body = $('detail-body'), d = detailData;
  const j = st.jobs.find(x => x.id === openJob) || (d && d.job);
  if (!j) { put($('detail-h'), 'Job ' + openJob); body.replaceChildren(h('p', {class: 'note'}, detailErr || (source.live ? 'Loading…' : 'This job was not in the queue yet at this point in the recording.'))); detailSig = ''; return; }
  const stage = stageOf(j, st.control);
  if (detailActs && detailActs.isConnected) { detailActs.update(j, stage); sendBox.update(j); }
  const sig = JSON.stringify([openJob, j, stage, d, detailErr, st.control.merge_mode, d && d.attempts.some(a => a.live) ? st.now.slice(0, 18) : '']);
  if (sig === detailSig) return;
  detailSig = sig;
  put($('detail-h'), j.title || j.key);
  const wasOpen = new Set([...body.querySelectorAll('details[open]')].map(x => x.dataset.k)), top = body.scrollTop, fold = (k, sum, ...kids) => h('details', {'data-k': k, open: wasOpen.has(k)}, h('summary', {}, sum), ...kids);
  const focus = body.contains(document.activeElement) ? [...body.querySelectorAll('button,summary,a,textarea')].indexOf(document.activeElement) : -1;
  const repo = d && (d.repo || d.job && d.job.repo), page = st.forge && /^https?:\/\//.test(st.forge.page) ? st.forge.page : 'https://github.com/' + repo + '/pull/', real = isReal(j) && /^[\w.-]+(\/[\w.-]+)+$/.test(repo || '');
  const fact = (k, v, mono) => v ? h('div', {}, h('dt', {}, k), h('dd', {class: mono ? 'mono' : null}, v)) : null;
  const out = [
    h('p', {class: 'stage-line'}, h('span', {class: 'stage', 'data-tone': tone(stage)}, STAGE[stage]), ' Job ' + j.id),
  ];
  const why = ['approval', 'overdue', 'held', 'failed'].includes(stage) ? whyNeeds(j, stage, st) : inShort(j.reason);
  if (why) out.push(h('p', {class: 'why'}, why));
  if (j.reason && (/\n/.test(j.reason.trim()) || j.reason.length > 220)) out.push(fold('why', 'The full text, with commands and output', h('pre', {tabindex: 0}, j.reason.trim())));
  if (notesOf(d)) out.push(h('h3', {}, 'Notes of the review'), h('p', {class: 'note'}, 'The reviewer did not take these as reasons to send the work back.'), h('pre', {tabindex: 0}, notesOf(d)));
  detailActs = buttons(); detailActs.update(j, stage); sendBox.update(j); out.push(detailActs, sendBox);
  if (!source.live) out.push(h('p', {class: 'note'}, RECORDED_WHY));
  out.push(h('dl', {class: 'facts'}, fact('Job', j.key), tagFor(j, true) ? fact('Kind', tagFor(j, true)) : null,
    j.pr ? fact(host(st) === 'GitLab' ? 'Merge request' : 'Pull request', real ? h('a', {href: page + j.pr, target: '_blank', rel: 'noopener noreferrer'}, 'Open ' + j.pr + ' on ' + host(st)) : String(j.pr)) : null,
    ...[[j.built ? 'Checked on commit' : 'Commit', j.head_sha], ['Commit you approved', j.approved_sha], ['Merged as commit', j.landed_sha]].map(([k, v]) => fact(k, v && commitLink(v, real && repo), true)),
    fact('Sent back', j.tries ? j.tries + ' of ' + j.max_tries + ' tries used' : d && d.events.some(e => e.kind === 'sent-back') ? 'By you' : 'Never'), d ? fact('Model spend', money(d.usd) + (source.live ? '' : ' (whole job, made-up prices)')) : null));
  if (!d) out.push(h('p', {class: 'note'}, detailErr || (source.live ? 'Loading the history…' : 'The recording has no history for this job.')));
  else {
    if (detailErr) out.push(h('p', {class: 'error'}, detailErr + ' This history may be out of date.'));
    if (d.show && d.show.text) out.push(h('h3', {}, d.show.live ? 'What the worker is doing now' : 'What the last worker said'), h('pre', {class: 'show', tabindex: 0}, d.show.text));
    out.push(h('h3', {}, 'What happened'), timeline(d.events, st.now, stage), h('h3', {}, 'Workers used'), workersUsed(d.attempts, st.now, j.built, real && repo), h('h3', {}, 'Reviews and checks'), ...evidence(d, fold, real && repo), h('h3', {}, 'Written to ' + host(st)), writes(d.writes, st.now));
    if (d.job && d.job.brief) out.push(fold('brief', 'The instructions the worker was given', h('pre', {tabindex: 0}, d.job.brief)));
  }
  const old = body.querySelector('.show'), at = old && old.scrollHeight - old.scrollTop - old.clientHeight > 30 ? old.scrollTop : null;
  body.replaceChildren(...out.filter(Boolean));
  body.scrollTop = top;
  const now = body.querySelector('.show'); if (now) now.scrollTop = at == null ? now.scrollHeight : at; // follows the end unless the reader went back
  if (focus >= 0) { const e = [...body.querySelectorAll('button,summary,a,textarea')][focus]; if (e) e.focus({preventScroll: true}); }
}
// Where a commit can be looked at, null when there is no such page: a made-up job, or a forge without an address.
const commitPage = (sha, repo) => {
  if (!/^[\w.-]+(\/[\w.-]+)+$/.test(repo || '') || !/^[0-9a-f]{40}$/.test(sha || '')) return null;
  const p = state.forge && state.forge.page;
  return p && /^https?:\/\//.test(p) ? p.replace(/(pull|merge_requests)\/$/, 'commit/') + sha : 'https://github.com/' + repo + '/commit/' + sha;
};
const commitLink = (sha, repo, text) => { const to = commitPage(sha, repo); return to ? h('a', {href: to, target: '_blank', rel: 'noopener noreferrer'}, text || sha) : text || sha; };
function timeline(events, now, stage) {
  const ev = events.filter(e => ['state', 'approved', 'released', 'sent-back'].includes(e.kind));
  if (!ev.length) return h('p', {class: 'note'}, 'Nothing yet.');
  const moves = ev.filter(e => e.kind === 'state');
  return h('ol', {class: 'timeline'}, ev.map(e => {
    let what, stay = '', note = e.kind === 'state' && e.detail !== 'stopped' ? e.detail : '';
    if (e.kind === 'approved') what = 'Approved by ' + by(e.actor) + ', commit: ' + short(e.detail);
    else if (e.kind === 'sent-back') { const [head, text] = sentBack(e.detail); what = 'Sent back by ' + by(e.actor) + ', commit: ' + short(head); note = text; }
    else if (e.kind === 'released') what = 'Let go on by ' + by(e.actor);
    else {
      const back = e.to_state === 'queued' && e.from_state, next = moves[moves.indexOf(e) + 1];
      what = back ? (e.detail === 'stopped' ? 'Stopped, back in the queue' : 'Back in the queue') : e.to_state === 'ready' ? 'Review passed' : STAGE[e.to_state] || e.to_state;
      if (!['done', 'cancelled'].includes(e.to_state)) stay = 'for ' + span(Date.parse(next ? next.at : now) - Date.parse(e.at)) + (next ? '' : ' so far');
    }
    return h('li', {'data-tone': e.kind === 'state' ? tone(e.to_state) : 'busy'}, h('time', {datetime: e.at}, clock(e.at)), h('div', {}, h('b', {}, what), ' ', stay, note ? h('p', {class: 'note'}, note) : null));
  }));
}
function workersUsed(rows, now, built, repo) {
  if (!rows.length) return h('p', {class: 'note'}, 'None yet.');
  return h('ul', {class: 'rows'}, rows.map(a => h('li', {},
    h('i', {class: 'cell ' + a.kind + (a.outcome === 'lost' ? ' gone' : ''), 'aria-hidden': 'true'}, (KIND[a.kind] || ['', '?'])[1]),
    h('div', {}, h('b', {}, (KIND[a.kind] || [0, 0, a.kind])[2]), ' ', a.live ? (a.running_at ? 'Working' : 'Starting') : a.kind === 'check' && a.outcome === 'wrong' ? 'Checks failed' : OUTCOME[a.outcome] || a.outcome, ', ', span(Date.parse(a.ended_at || now) - Date.parse(a.started_at)),
      h('p', {class: 'note mono'}, 'Worker: ' + a.pod), h('p', {class: 'note mono'}, 'Commit: ', commitLink(a.subject, repo, short(a.subject)), built && a.kind === 'check' ? ' (the newest of main when it started)' : a.kind === 'check' ? ' (the job’s work joined with main)' : ''), a.detail ? h('p', {class: 'note'}, a.detail) : null))));
}
function evidence(d, fold, repo) {
  if (!d.evidence.length) return [h('p', {class: 'note'}, 'None yet.')];
  const runs = new Map();
  for (const e of d.evidence) { const k = e.attempt_id; if (!runs.has(k)) runs.set(k, []); runs.get(k).push(e); }
  return [...runs.values()].map(rows => {
    const e = rows[0], bad = rows.filter(r => !r.pass).length, c = e.kind === 'check' && d.candidates.find(x => x.sha === e.commit_sha), later = c && d.candidates.some(x => x.created_at > c.created_at);
    const left = e.kind === 'check' && d.job && d.job.checks ? d.job.checks.length - rows.length : 0; // those that no worker can run
    return h('div', {class: 'run'}, h('p', {}, h('b', {}, e.kind === 'review' ? 'Review' : 'Checks'), ' ', bad ? (e.kind === 'review' ? 'sent it back' : bad + ' of ' + rows.length + ' did not pass') : e.kind === 'review' ? 'passed' : 'all ' + rows.length + ' passed', left > 0 ? ', ' + left + ' more left to the owner' : '', ''), h('p', {class: 'mono sha'}, 'Commit: ', commitLink(e.commit_sha, repo)),
      c ? h('p', {class: 'note'}, 'This is the job’s work already joined with main at commit ' + short(c.parent_sha) + '.' + (later ? ' Main moved on afterwards, so it was joined and checked again.' : '')) : null,
      ...rows.map(r => {
        const head = [r.row_id === 'notes' && e.kind === 'review' ? null : h('span', {class: 'mark ' + (r.pass ? 'ok' : 'bad')}, r.pass ? 'Passed' : r.unknown ? 'No answer' : 'Failed'), ' ', h('b', {}, r.row_id), ' ', e.kind === 'check' ? 'exit code ' + r.exit_code : ''];
        return fold(r.attempt_id + ':' + r.row_id, h('span', {}, ...head), r.command ? h('pre', {tabindex: 0}, '$ ' + r.command) : null, h('pre', {tabindex: 0}, r.output || '(no output)'), !source.live ? h('p', {class: 'note'}, 'The recording keeps only the end of long output.') : null);
      }));
  });
}
function writes(rows, now) {
  if (!rows.length) return h('p', {class: 'note'}, 'Nothing yet.');
  return h('ul', {class: 'rows'}, rows.map(w => h('li', {}, h('div', {}, h('b', {}, WRITE[w.kind] || w.kind), ' ', w.state === 'done' ? 'done ' + (w.done_at ? ago(w.done_at, now) : '') : w.state === 'dropped' ? 'not needed any more' : 'waiting' + (w.runs ? ', tried ' + (w.runs === 1 ? 'once' : w.runs + ' times') : ''), w.error && w.state !== 'done' ? h('p', {class: 'note'}, w.error) : null))));
}

// ----- settings -----

const NUMS = ['max_workers', 'writes_per_hour', 'daily_usd_cap'];
let dirty = false;
const mode = () => { const m = document.querySelector('[name=merge_mode]:checked'); return m ? m.value : ''; };
function drawSettings(st) {
  if (!dirty) { for (const k of NUMS) { const v = String(Number(st.control[k])); if ($(k).value !== v) $(k).value = v; } const m = document.querySelector('[name=merge_mode][value="' + (st.control.merge_mode === 'auto' ? 'auto' : 'approve') + '"]'); if (!m.checked) m.checked = true; }
  $('set-fields').disabled = !source.live;
  const few = loginLimit(st.pool, Number($('max_workers').value)); put($('workers-note'), few); show($('workers-note'), !!few);
  const c = st.control, open = c.merge_by === ''; // a recording may not have it
  show($('ask'), open && source.live);
  put($('merge-who'), open ? 'Not answered yet, so every job waits for you.' : c.merge_at ? 'Answered by ' + c.merge_by + ' ' + ago(c.merge_at, st.now) + '. A change applies to every job that has not merged yet.' : ''); show($('merge-who'), !!$('merge-who').textContent);
  put($('set-why'), source.live ? '' : 'Shown as they were in the recording. ' + RECORDED_WHY); show($('set-why'), !source.live);
  $('save').disabled = !dirty; show($('undo'), dirty); show($('save').parentNode, source.live);
}
$('settings').addEventListener('input', () => { dirty = true; put($('set-note'), 'Not saved yet.'); draw(); });
$('undo').addEventListener('click', () => { dirty = false; put($('set-note'), ''); draw(); });
for (const b of document.querySelectorAll('[data-merge]')) b.addEventListener('click', async () => {
  if (!source.live) return;
  put($('ask-note'), 'Saving…');
  try { const got = await source.act('settings', {merge_mode: b.dataset.merge}); if (got && got.control) { state = got; gotAt = Date.now(); } put($('ask-note'), ''); put($('set-note'), 'Saved.'); } catch (x) { put($('ask-note'), 'Not saved. ' + x.message); }
  draw();
});
$('settings').addEventListener('submit', async e => {
  e.preventDefault();
  if (!source.live) return;
  const set = {};
  for (const k of NUMS) if (Number($(k).value) !== Number(state.control[k])) set[k] = Number($(k).value);
  if (mode() !== state.control.merge_mode) set.merge_mode = mode();
  if (!Object.keys(set).length) { dirty = false; put($('set-note'), 'Nothing had changed.'); draw(); return; }
  $('save').disabled = true; put($('set-note'), 'Saving…');
  try { const got = await source.act('settings', set); if (got && got.control) { state = got; gotAt = Date.now(); } dirty = false; put($('set-note'), 'Saved.'); } catch (x) { put($('set-note'), 'Not saved. ' + x.message); }
  draw();
});

// ---------- live ----------

const TOKEN = 'fleet-operator-token';
let timer = 0, turn = 0, polls = 0;
function askToken(message) {
  clearTimeout(timer); turn++;
  source = null; state = null; closeDetail();
  for (const id of ['main', 'loading', 'trouble', 'accounts', 'sign-out', 'needs-link']) show($(id), false);
  put($('link-state'), ''); put($('login-error'), message || ''); show($('login'), true); $('token').focus();
}
function lostToken(e) { sessionStorage.removeItem(TOKEN); askToken(e.message + ' Check it and type it again.'); }
function quiet() { clearTimeout(timer); turn++; } // no poll until the next call of poll
async function poll() {
  quiet();
  if (stopper.phase === 'sending') return; // it asks again when the stop is through
  const mine = turn, src = source;
  try {
    const got = await src.load();
    if (mine !== turn) return;
    state = got; gotAt = Date.now(); trouble = null; show($('sign-out'), true);
    if (openJob != null && polls++ % 3 === 0) loadDetail();
  } catch (e) {
    if (mine !== turn) return;
    if (e.kind === 'token') { lostToken(e); return; }
    trouble = e;
    if (!state) drawTrouble();
  }
  draw();
  timer = setTimeout(poll, 1000);
}
function connect(token) { source = liveSource(token); trouble = null; show($('login'), false); show($('loading'), true); poll(); }
$('login').addEventListener('submit', e => { e.preventDefault(); const t = $('token').value.trim(); $('token').value = ''; if (!t) return; sessionStorage.setItem(TOKEN, t); connect(t); });
$('sign-out').addEventListener('click', () => { sessionStorage.removeItem(TOKEN); askToken(''); });

// ---------- player ----------

const player = {
  playing: false, speed: 4, last: 0, painted: -1,
  go(t, speed) { source.t = Math.max(0, Math.min(source.dec.ends, t)); if (speed) player.speed = speed; if (speed) player.playing = true; player.last = performance.now(); player.paint(true); },
  tick() {
    const now = performance.now(), dt = now - player.last; player.last = now;
    if (!player.playing) return;
    source.t = Math.min(source.dec.ends, source.t + dt * player.speed);
    if (source.t >= source.dec.ends) player.playing = false;
    player.paint();
  },
  paint(force) {
    const {t, dec} = source;
    put($('play'), player.playing ? 'Pause' : t >= dec.ends ? 'Again' : 'Play');
    $('scrub').value = t; attr($('scrub'), 'aria-valuetext', mmss(t) + ' of ' + mmss(dec.ends)); put($('clock'), mmss(t) + ' / ' + mmss(dec.ends));
    for (const b of $('speeds').children) attr(b, 'aria-pressed', String(+b.dataset.x === player.speed));
    const step = goingDark(state) ? 100 : 500; // redraw no more often than the recording can show something new
    if (!force && Math.floor(t / step) === player.painted && player.playing) return;
    player.painted = Math.floor(t / step);
    state = source.now(); if (openJob != null) loadDetail();
    draw();
  },
};
function playRecording(rec) {
  if (!rec || !Array.isArray(rec.frames) || !rec.frames.length || !rec.frames[0].state) throw new Error('The recording is empty or damaged.');
  source = recordedSource(rec); state = source.now();
  const box = $('recorded');
  box.textContent = 'Recording from a throwaway test cluster with a fake GitHub and a fake model. Nothing here is real output.';
  box.after(h('p', {class: 'about'}, (rec.data_class === 'replay' ? 'The job names and order are replayed from real history. ' : 'The jobs are made up. ') + 'Recorded ' + new Date(source.dec.t0).toLocaleString(undefined, {dateStyle: 'medium', timeStyle: 'short'}) + '.' + (rec.about ? ' ' + rec.about : '')));
  new ResizeObserver(() => document.documentElement.style.setProperty('--band', box.offsetHeight + 'px')).observe(box);
  show(box, true); document.body.classList.add('playing'); put($('link-state'), 'Recording'); show($('player'), true);
  $('scrub').max = source.dec.ends;
  $('speeds').append(...[1, 4, 16].map(x => h('button', {type: 'button', 'data-x': x, 'aria-label': x + ' times speed', onclick: () => { player.speed = x; player.paint(); }}, x + '×')));
  $('moments').append(h('option', {value: ''}, 'Jump to…'), ...source.moments.map((m, i) => h('option', {value: i}, mmss(m.t) + '  ' + m.label)));
  $('moments').addEventListener('change', e => { const m = source.moments[e.target.value]; if (m) player.go(Math.max(0, m.t - (m.kind === 'stop' ? 0 : 1000)), 1); e.target.value = ''; });
  $('ticks').append(...source.moments.map(m => { const i = h('i', {'data-kind': m.kind}); i.style.left = 100 * m.t / source.dec.ends + '%'; return i; }));
  $('scrub').addEventListener('input', e => { source.t = +e.target.value; player.last = performance.now(); player.paint(true); });
  $('play').addEventListener('click', () => { if (source.t >= source.dec.ends) source.t = 0; player.playing = !player.playing; player.last = performance.now(); player.paint(true); });
  player.playing = !quietMotion; player.last = performance.now(); player.paint(true);
  setInterval(player.tick, 100);
}

(async () => {
  try {
    if (window.FLEET_RECORDING) return playRecording(window.FLEET_RECORDING);
    if (window.FLEET_RECORDING_URL) {
      put($('loading'), 'Loading the recording…');
      const r = await fetch(window.FLEET_RECORDING_URL);
      if (!r.ok) throw new Error('The recording could not be loaded (' + r.status + ').');
      return playRecording(await r.json());
    }
  } catch (e) { show($('loading'), false); put($('trouble'), 'The recording could not be played. ' + e.message); show($('trouble'), true); return; }
  const t = sessionStorage.getItem(TOKEN);
  if (t) connect(t); else askToken('');
})();
})();
