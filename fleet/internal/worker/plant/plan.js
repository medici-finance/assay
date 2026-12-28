// Reads {"src": text, "old": [texts], "ts": bool} and says where a wrong value goes into src, as insertions at byte offsets. Nothing of it
// is run. The parser is the one that comes with node.
const acorn = require('internal/deps/acorn/acorn/dist/acorn');
const given = JSON.parse(require('fs').readFileSync(0, 'utf8'));
const parse = text => {
  if (given.ts) text = require('module').stripTypeScriptTypes(text); // puts spaces for the types, so every place stays
  const o = {ecmaVersion: 'latest', allowHashBang: true, allowReturnOutsideFunction: true, allowAwaitOutsideFunction: true};
  try { return acorn.parse(text, {...o, sourceType: 'module'}); } catch { return acorn.parse(text, {...o, sourceType: 'script'}); }
};
const src = given.src, edits = [], units = [], entered = new Set(), seen = new Set();
const put = (at, text) => edits.push({at: Buffer.byteLength(src.slice(0, at)), text, unit: units.length - 1});
const wrap = (e, by) => {
  if (e.type === 'SpreadElement') e = e.argument;
  if (seen.has(e)) return;
  seen.add(e);
  put(e.start, `@f@${by ?? 'W'}((`);
  put(e.end, '))');
};
const isNode = x => x && typeof x.type === 'string';
const children = n => Object.entries(n).flatMap(([k, v]) => k === 'type' ? [] : Array.isArray(v) ? v.filter(isNode) : isNode(v) ? [v] : []);
const isFunction = n => /Function/.test(n.type);
const own = n => children(n).flatMap(c => isFunction(c) ? [c] : [c, ...own(c)]);
const all = n => children(n).flatMap(c => [c, ...all(c)]);
const dump = n => JSON.stringify(n, (k, v) => k === 'start' || k === 'end' || k === 'raw' ? undefined : typeof v === 'bigint' ? String(v) : v);
const text = n => src.slice(n.start, n.end);
const plain = e => e.type === 'Literal' && e.value !== null && !e.regex || e.type === 'TemplateLiteral' && e.expressions.every(plain) || e.type === 'UnaryExpression' && plain(e.argument) ||
  e.type === 'BinaryExpression' && plain(e.left) && plain(e.right) || e.type === 'ArrayExpression' && e.elements.every(x => x && plain(x)) ||
  e.type === 'ObjectExpression' && e.properties.every(p => p.type === 'Property' && !p.shorthand && plain(p.value));
// what is printed or written; true when anything goes to the standard output
const sites = nodes => {
  let out = false;
  for (const n of nodes) {
    if (n.type === 'AssignmentExpression' && text(n.left) === 'process.exitCode') wrap(n.right, 'E');
    if (n.type !== 'CallExpression' || !n.arguments.length) continue;
    const name = text(n.callee).replace(/\s/g, '');
    if (name === 'process.exit') wrap(n.arguments[0], 'E'); // what it refuses, it takes
    else if (/^console\.(log|info|error|warn|table)$/.test(name)) n.arguments.forEach(a => wrap(a));
    else if (/\.(write|end|send|json)$/.test(name) && !/^JSON/.test(name) && !isFunction(n.arguments[0])) wrap(n.arguments[0]);
    else if (/(^|\.)(write|append)File(Sync)?$/.test(name) && n.arguments[1]) wrap(n.arguments[1]);
    else continue;
    out ||= /^console\.(log|info|table)$|^process\.stdout\./.test(name);
  }
  return out;
};
const ends = new Set([...src.matchAll(/\bprocess\.exit(?:\(|Code\s*=\s*)(?:await )?(\w+)\(/g)].map(m => m[1]));

const functions = (n, name, found) => { // the outermost functions in n
  for (const c of children(n)) {
    const by = c.id?.name ?? (c.key && text(c.key)) ?? (c.type === 'AssignmentExpression' ? text(c.left) : name);
    if (isFunction(c)) found.push([c, by]);
    else functions(c, by, found);
  }
  return found;
};
if (given.test) { // only that a test ran
  const calls = all(parse(src)).filter(n => n.type === 'CallExpression' && /^(test|it)\b/.test(text(n.callee)));
  for (const c of calls) {
    const f = c.arguments.find(isFunction), first = f?.body.type === 'BlockStatement' ? f.body.body.find(s => !s.directive) : null;
    if (!f || f.body.type === 'BlockStatement' && !first) continue;
    units.push('test');
    if (first) put(first.start, "@f@M('r'); ");
    else { put(f.body.start, "(@f@M('r'), "); put(f.body.end, ')'); }
  }
  require('fs').writeFileSync(1, JSON.stringify({units, edits, head: Buffer.byteLength(src), marks: true, same: false}));
  process.exit(0);
}
const known = new Set(), everything = new Set();
for (const t of given.old) {
  let old;
  try { old = parse(t); } catch { continue; }
  everything.add(dump(old));
  for (const [f] of functions(old, '', [])) known.add(dump(f));
  for (const s of old.body) known.add(dump(s));
}
const tree = parse(src);
for (const [f, name] of functions(tree, '', [])) {
  if (known.has(dump(f))) continue;
  units.push(name || 'a function in line ' + src.slice(0, f.start).split('\n').length);
  if (f.body.type !== 'BlockStatement') {
    sites([f.body, ...own(f.body)]);
    entered.add(units.length - 1);
    seen.add(f.body);
    put(f.body.start, "@f@R((@f@M('r'), ");
    put(f.body.end, '))');
    continue;
  }
  const first = f.body.body.find(s => !s.directive);
  if (first) {
    entered.add(units.length - 1);
    put(first.start, "@f@M('r'); ");
  }
  const inside = own(f.body), exits = ends.has(name);
  let values = inside.filter(n => /^(Return|YieldExpression)/.test(n.type) && n.argument && text(n.argument) !== 'null').map(n => n.argument);
  values.forEach(v => wrap(v, exits ? 'E' : 'R'));
  if (exits) values = [];
  for (const n of inside) if (n.type === 'ThrowStatement') {
    put(n.start, '{ if (@true@) return' + (f.generator ? '; ' : ' 1; '));
    put(n.end, ' }');
  }
  if (sites(values.length ? inside : all(f.body)) || values.length || !f.body.body.length || f.generator || name === 'constructor') continue;
  if (/\bprocess\.(exit|abort|reallyExit)\(/.test(text(f)) && name !== 'main') continue; // without it, tests may run that could not before
  put(f.body.start + 1, ' if (@true@) return;');
}
const loose = tree.body.filter(s => !known.has(dump(s)) && !/^(Import|FunctionD|ClassD|ExportAll)/.test(s.type));
if (loose.length) {
  for (const s of loose) {
    const d = s.declaration ?? s;
    units.push(text(d.declarations?.[0].id ?? d.expression?.left ?? d).slice(0, 40));
    if (d.type === 'VariableDeclaration') for (const v of d.declarations) if (v.init && plain(v.init)) wrap(v.init);
    if (s.type === 'ExportDefaultDeclaration' && plain(d)) wrap(d);
    const e = s.expression;
    if (e?.type === 'AssignmentExpression' && plain(e.right)) wrap(e.right);
  }
  units.push('the top level');
  for (const s of loose) sites([s, ...own(s)].filter(n => !isFunction(n)));
}
const used = [...new Set(edits.filter(e => !/^@f@M\('r'\); $/.test(e.text)).map(e => e.unit))].sort((a, b) => a - b);
process.stdout.write(JSON.stringify({units: used.map(u => units[u]), edits: edits.filter(e => used.includes(e.unit)).map(e => ({...e, unit: used.indexOf(e.unit)})), head: Buffer.byteLength(src), marks: used.length > 0 && used.every(u => entered.has(u)), same: everything.has(dump(tree))}));
