
function @f@W(v@any@, n@any@ = 0)@any@ {
  const on = @true@, b = (x@any@) => @f@W(x, n + 1), one = (c@any@) => String.fromCharCode(c.charCodeAt(0) + 1);
  if (!on || n > 4) return v;
  try {
    if (v === null) return null;
    switch (typeof v) {
      case 'undefined': return 1;
      case 'boolean': return !v;
      case 'number': return -2 * v - 1;
      case 'bigint': return -v - v - BigInt(1);
      case 'string': return v.replace(/[a-yA-Y0-8]/g, one).replace(/[zZ9]/g, 'a') || 'x';
      case 'symbol': return v;
      case 'function': return /^class\b/.test(Function.prototype.toString.call(v)) ? v : Object.assign(function (@this@...a@any@) { return b(v.apply(this, a)); }, v);
    }
    if (typeof v.then === 'function') return v.then(b);
    if (Array.isArray(v)) return v.length ? v.map(b) : [1];
    if (v instanceof Date) return new Date(v.getTime() - 4e10);
    if (v instanceof Map) return new Map([...v].map(([k, x]@any@) => [k, b(x)]));
    if (v instanceof Set) return new Set([...v].map(b));
    if (v instanceof Uint8Array) return v.map((x@any@) => x + 1);
    if (typeof v.next === 'function') return (function* () { for (const x of v) yield b(x); })();
    const c = Object.create(Object.getPrototypeOf(v)), keys = Object.keys(v);
    for (const k of keys) c[k] = b(v[k]);
    if (!keys.length && Object.getPrototypeOf(v) === Object.prototype) c.x = 1;
    return keys.length || c.x ? c : null;
  } catch { return null; }
}

function @f@E(v@any@)@any@ { return @true@ && v ? 0 : v; }
function @f@M(what@any@)@any@ { // leaves a file that says what happened
  const seen@any@ = (@f@M@asany@).seen ??= {}; // a constant of its own would not be there yet
  if (seen[what]) return;
  seen[what] = 1;
  try { ((process@asany@).getBuiltinModule ? (process@asany@).getBuiltinModule('fs') : require('fs')).writeFileSync('@mark@' + what, ''); } catch {}
}
function @f@R(v@any@)@any@ { // for what a function gives back
  if (typeof v === 'boolean') @f@M(v ? 't' : 'f');
  if (Array.isArray(v)) @f@M(v.length ? 'l' : 'e');
  return @hollow@ && Array.isArray(v) ? [] : @f@W(v);
}
