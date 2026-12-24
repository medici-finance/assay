// A small in-memory file system for Go's js/wasm runtime, so a desk command can run in the page.
export function memfs(files, stdin, sink) {
  const enc = new TextEncoder(), nodes = new Map([["/", { dir: true }]]), fds = new Map(); let next = 10, inode = 1;
  const err = (code) => Object.assign(new Error(code), { code });
  const norm = (p) => { const o = []; for (const s of (p.startsWith("/") ? p : cwd + "/" + p).split("/")) { if (s === "..") o.pop(); else if (s && s !== ".") o.push(s); } return "/" + o.join("/"); };
  let cwd = "/w";
  const mk = (p) => { let q = ""; for (const s of p.split("/").slice(1)) { q += "/" + s; if (!nodes.has(q)) nodes.set(q, { dir: true, mode: 0o700 }); } };
  mk("/w"); mk("/tmp"); mk("/dev"); nodes.set("/dev/null", { data: new Uint8Array(), mode: 0o666, nul: true });
  for (const [p, v] of Object.entries(files)) { if (v === null) { mk(p); continue; } mk(p.replace(/\/[^/]*$/, "") || "/"); nodes.set(p, { data: typeof v === "string" ? enc.encode(v) : v, mode: 0o600 }); }
  const st = (n) => ({ dev: 1, ino: (n.ino ??= ++inode), mode: (n.dir ? 0o40000 : 0o100000) | (n.mode ?? 0o755), nlink: 1, uid: 0, gid: 0, rdev: 0, size: n.data?.length ?? 0, blksize: 4096, blocks: 1, atimeMs: 0, mtimeMs: n.t ?? 0, ctimeMs: 0, isDirectory: () => !!n.dir });
  const get = (p) => { const n = nodes.get(norm(p)); if (!n) throw err("ENOENT"); return n; };
  const wrap = (f) => (...a) => { const cb = a.pop(); try { const r = f(...a); queueMicrotask(() => cb(null, r)); } catch (e) { queueMicrotask(() => cb(e.code ? e : err("EIO"))); } };
  const C = { O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_TRUNC: 512, O_APPEND: 1024, O_EXCL: 128, O_DIRECTORY: 65536 };
  let inp = enc.encode(stdin), at = 0;
  const put = (n, b, pos) => { const end = pos + b.length; if (end > n.data.length) { const d = new Uint8Array(end); d.set(n.data); n.data = d; } n.data.set(b, pos); n.t = Date.now(); };
  const write = (fd, b) => { if (fd === 1 || fd === 2) { sink(fd, b.slice()); return b.length; } const f = fds.get(fd); if (!f) throw err("EBADF"); if (f.n.nul) return b.length; if (f.app) f.pos = f.n.data.length; put(f.n, b, f.pos); f.pos += b.length; return b.length; };
  const kids = (d) => { const pre = d === "/" ? "/" : d + "/"; return [...nodes.keys()].filter((k) => k !== "/" && k.startsWith(pre) && !k.slice(pre.length).includes("/")).map((k) => k.slice(pre.length)).sort(); };
  const fs = {
    constants: C, writeSync: (fd, b) => write(fd, b),
    write: wrap((fd, b, off, len) => write(fd, b.subarray(off, off + len))),
    read: wrap((fd, b, off, len, pos) => { if (fd === 0) { const s = inp.subarray(at, at + len); b.set(s, off); at += s.length; return s.length; } const f = fds.get(fd); if (!f) throw err("EBADF"); if (f.n.dir) throw err("EISDIR"); const p = pos ?? f.pos, s = f.n.data.subarray(p, p + len); b.set(s, off); if (pos == null) f.pos += s.length; return s.length; }),
    open: wrap((p, fl, mode) => { p = norm(p); let n = nodes.get(p); if (!n) { if (!(fl & C.O_CREAT)) throw err("ENOENT"); const up = nodes.get(p.replace(/\/[^/]*$/, "") || "/"); if (!up) throw err("ENOENT"); n = { data: new Uint8Array(), mode: mode & 0o777 }; nodes.set(p, n); } else if (fl & C.O_EXCL && fl & C.O_CREAT) throw err("EEXIST"); if (fl & C.O_DIRECTORY && !n.dir) throw err("ENOTDIR"); if (fl & C.O_TRUNC && n.data) n.data = new Uint8Array(); fds.set(++next, { n, p, pos: 0, app: !!(fl & C.O_APPEND) }); return next; }),
    close: wrap((fd) => { fds.delete(fd); }), stat: wrap((p) => st(get(p))), lstat: wrap((p) => st(get(p))), fstat: wrap((fd) => fd < 3 ? st({ data: inp, mode: 0o600 }) : st(fds.get(fd).n)),
    readdir: wrap((p) => { if (!get(p).dir) throw err("ENOTDIR"); return kids(norm(p)); }),
    mkdir: wrap((p, m) => { p = norm(p); if (nodes.has(p)) throw err("EEXIST"); get(p.replace(/\/[^/]*$/, "") || "/"); nodes.set(p, { dir: true, mode: m & 0o777 }); }),
    unlink: wrap((p) => { get(p); nodes.delete(norm(p)); }), rmdir: wrap((p) => { get(p); if (kids(norm(p)).length) throw err("ENOTEMPTY"); nodes.delete(norm(p)); }),
    rename: wrap((a, b) => { const n = get(a); nodes.delete(norm(a)); nodes.set(norm(b), n); }), chmod: wrap((p, m) => { get(p).mode = m & 0o777; }), fchmod: wrap((fd, m) => { fds.get(fd).n.mode = m & 0o777; }),
    truncate: wrap((p, l) => { const n = get(p); n.data = n.data.slice(0, l); }), ftruncate: wrap((fd, l) => { const n = fds.get(fd).n; n.data = n.data.slice(0, l); }),
    fsync: wrap(() => {}), utimes: wrap(() => {}), chown: wrap(() => {}), fchown: wrap(() => {}), lchown: wrap(() => {}),
    readlink: wrap((p) => { get(p); throw err("EINVAL"); }), link: wrap(() => { throw err("ENOSYS"); }), symlink: wrap(() => { throw err("ENOSYS"); }),
  };
  const process = { getuid: () => 0, getgid: () => 0, geteuid: () => 0, getegid: () => 0, getgroups: () => [], pid: 1, ppid: 1, umask: () => 0o22, cwd: () => cwd, chdir: (p) => { get(p); cwd = norm(p); } };
  return { fs, process, path: { resolve: (...p) => norm(p.join("/")) } };
}
