// Writes a made-up recording (10 minutes, 60 workers, 200 jobs) through the real encoder: node fabricate.js OUTDIR
'use strict';
const fs = require('fs'), path = require('path'), {execFileSync} = require('child_process'), {Sim} = require('./sim');

function capture() {
  const sim = new Sim({}), states = [], marks = [], start = sim.t;
  let stop = null;
  for (let i = 0; i < 1200; i++) {
    const s = i * .5;
    if ([70, 71, 150, 260].includes(s)) sim.kill(4);
    if (s === 200) { marks.push({at: sim.t, kind: 'kill', label: 'Controller killed'}); sim.down = true; }
    if (s === 206) sim.down = false;
    if (s === 90) sim.live()[5].mute = true;
    if (s === 110) sim.live().filter(a => a.mute).forEach(a => { a.mute = false; });
    if (s === 120) { const pods = sim.stop(), at = sim.t - start; stop = {pressed_ms: at, workers: pods.map((pod, k) => ({pod, gone_ms: at + 400 + Math.round(sim.rnd() * 900) + (k % 9 === 0 ? 1100 : 0)}))}; }
    if (s === 140) sim.resume();
    states.push(sim.down ? {now: sim.iso(), down: 'no answer from the controller'} : sim.state());
    sim.tick(500);
  }
  return {sim, states, marks, stop};
}
function write(dir) {
  fs.mkdirSync(dir, {recursive: true});
  const c = capture(), f = n => path.join(dir, n), py = path.join(__dirname, '../record.py');
  fs.writeFileSync(f('states.jsonl'), c.states.map(s => JSON.stringify(s)).join('\n') + '\n');
  fs.writeFileSync(f('jobs.json'), JSON.stringify(Object.fromEntries(c.sim.jobs.map(j => [j.id, c.sim.job(j.id)]))));
  fs.writeFileSync(f('marks.jsonl'), c.marks.map(m => JSON.stringify(m)).join('\n') + '\n');
  fs.writeFileSync(f('stop.json'), JSON.stringify(c.stop));
  execFileSync('python3', [py, '--from-jsonl', f('states.jsonl'), '--jobs-json', f('jobs.json'), '--stop-json', f('stop.json'), '--marks', f('marks.jsonl'), '--out', f('recording.json'), '--page', f('page'), '--about', 'Made up by a test script.'], {stdio: ['ignore', 'inherit', 'inherit']});
  return c;
}
module.exports = {write};
if (require.main === module) write(process.argv[2] || 'out');
