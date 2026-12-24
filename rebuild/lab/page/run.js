// Runs one Go js/wasm command to its end against an in-memory file system.
import { memfs } from "./memfs.js";
export async function runTool(module, { argv, env, files, cwd, stdin }) {
  const out = ["", ""], dec = [new TextDecoder(), new TextDecoder()];
  const m = memfs(files, stdin, (fd, b) => { out[fd - 1] += dec[fd - 1].decode(b, { stream: true }); });
  m.process.chdir(cwd);
  const was = { fs: globalThis.fs, process: globalThis.process, path: globalThis.path };
  globalThis.fs = m.fs; globalThis.process = m.process; globalThis.path = m.path;
  try {
    const go = new globalThis.Go(); let code = 0; go.exit = (c) => { code = c; }; go.argv = argv; go.env = env;
    const t = performance.now(), inst = await WebAssembly.instantiate(module, go.importObject);
    await go.run(inst);
    return { code, out: out[0], err: out[1], ms: Math.round(performance.now() - t) };
  } finally { Object.assign(globalThis, was); }
}
