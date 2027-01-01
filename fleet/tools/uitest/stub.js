// Serves the board and a made-up fleet in the shape of the controller's API. node stub.js [port]; token "test".
'use strict';
const http = require('http'), fs = require('fs'), path = require('path'), {Sim} = require('./sim');
const UI = path.join(__dirname, '../../internal/server/ui');

function serve(sim, port = 0) {
  const calls = [];
  const srv = http.createServer((q, r) => {
    let body = '';
    q.on('data', d => body += d).on('end', () => {
      const send = (c, v) => { r.writeHead(c, {'Content-Type': typeof v === 'string' ? 'text/plain' : 'application/json'}); r.end(typeof v === 'string' ? v : JSON.stringify(v)); };
      const url = q.url.split('?')[0];
      if (!url.startsWith('/api/')) {
        const f = path.join(UI, path.basename(url) || 'index.html'), type = {'.js': 'text/javascript', '.css': 'text/css', '.html': 'text/html'}[path.extname(f)];
        if (!fs.existsSync(f)) return send(404, 'not found');
        r.writeHead(200, {'Content-Type': type, 'Content-Security-Policy': "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'"});
        return r.end(fs.readFileSync(f));
      }
      if (sim.down) return send(503, 'temporary failure');
      if (q.headers.authorization !== 'Bearer test') return send(401, 'operator token needed');
      const [, , what, id, act] = url.split('/'), b = body ? JSON.parse(body) : {};
      if (q.method === 'POST') calls.push([url, b]);
      if (what === 'state') return send(200, sim.state());
      if (what === 'stop') { sim.stop(); return send(200, {stopped: true}); }
      if (what === 'resume') { sim.resume(); return send(200, {stopped: false}); }
      if (what === 'settings') { Object.assign(sim.control, b, b.merge_mode ? {merge_by: 'operator', merge_at: sim.state().now} : {}); return send(200, sim.state()); }
      const j = sim.jobs[id - 1];
      if (!j) return send(409, 'not possible: no such job');
      if (!act) return send(200, sim.job(+id));
      if (act === 'approve') { if (j.state !== 'ready' || b.head !== j.head_sha) return send(409, `not possible: job ${id} is ${j.state} at ${j.head_sha}`); j.approved_sha = b.head; j.updated_at = sim.iso(); sim.log(j, 'approved', '', '', 'owner', b.head); }
      if (act === 'sendback') {
        if (!['ready', 'held'].includes(j.state) || b.head !== j.head_sha || !b.text) return send(409, `not possible: job ${id} is ${j.state} at ${j.head_sha}`);
        j.approved_sha = ''; j.tries = 0; sim.log(j, 'sent-back', '', '', 'owner', b.head + '\n' + b.text); sim.move(j, 'queued', 'owner', 'sent back by the owner');
      }
      if (act === 'release') sim.move(j, 'queued', 'owner');
      if (act === 'cancel') sim.move(j, 'cancelled', 'owner');
      send(200, {ok: true});
    });
  });
  return new Promise(ok => srv.listen(port, '127.0.0.1', () => ok({srv, calls, url: 'http://127.0.0.1:' + srv.address().port})));
}
module.exports = {serve};
if (require.main === module) {
  const sim = new Sim({start: Date.now()});
  setInterval(() => sim.tick(200), 200);
  serve(sim, +process.argv[2] || 8099).then(s => console.log(s.url));
}
