#!/usr/bin/env python3
"""Turn real landings on main into fleet jobs, and check afterwards that each one landed exactly once with the right content.

  replay.py make  --repo DIR --out DIR [--since DATE --until SHA --last N | --landings FILE] [--mistakes 0.2] [--seed 1] [--full-tree]
  replay.py check --repo DIR --out DIR --landed REPO [--state FILE] [--failed FILE]

make writes base.git (the tree before the first landing), jobs.json (for `fleet submit`) and scripts/ (what the fake model does).
Each job re-creates one landing's files. A share of first tries is spoiled, so the checks have something to catch.
Nothing here says anything about output: the model is fake.

check exits 0 when all is right, 1 when something is wrong, and 2 when it cannot tell whether every spoiled try was caught. --state is the
fleet's state as JSON, --failed a file with the keys of the jobs that had a failed check. After a release by the owner only --failed can tell.
"""
import argparse, base64, hashlib, io, json, lzma, os, random, re, subprocess, sys, tarfile

CHUNK = 90_000          # one bash argument may hold 128 KiB
SKIP = re.compile(r"chore\(status\): regenerate|\[skip-status-regen\]")


def git(repo, *a, data=None, text=True, env=None):
    r = subprocess.run(["git", "-C", repo, *a], input=data, capture_output=True, text=text, env={**os.environ, **(env or {})})
    if r.returncode:
        sys.exit(f"git {' '.join(a)[:200]}: {r.stderr if text else r.stderr.decode()}")
    return r.stdout.strip() if text else r.stdout


def landings(a):
    if a.landings:
        rows = [json.loads(l) for l in open(a.landings) if l.strip()]
        return [(r["sha"], r["parent_sha"], r["subject"], r.get("briefs") or []) for r in rows]
    out = git(a.repo, "log", "--first-parent", "--reverse", f"--since={a.since}", "--format=%H%x00%P%x00%s", a.until)
    rows = []
    for l in out.splitlines():
        sha, parents, subject = l.split("\0")
        if not SKIP.search(subject):
            rows.append((sha, parents.split()[0], subject, []))
    return rows[-a.last:] if a.last else rows


def changed(repo, parent, sha):
    raw = git(repo, "diff-tree", "-r", "--no-renames", "--name-status", "-z", parent, sha).strip("\0")
    f = raw.split("\0") if raw else []
    return list(zip(f[1::2], f[0::2]))


def pack(repo, sha, paths):
    """The files as they were at sha, as a compressed tar."""
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w") as t:
        for p in paths:
            mode, _, blob = git(repo, "ls-tree", sha, "--", p).split("\t")[0].split()
            data = git(repo, "cat-file", "blob", blob, text=False)
            i = tarfile.TarInfo(p)
            if mode == "120000":
                i.type, i.linkname = tarfile.SYMTYPE, data.decode()
                t.addfile(i)
            else:
                i.size, i.mode = len(data), int(mode[-3:], 8)
                t.addfile(i, io.BytesIO(data))
    return base64.b64encode(lzma.compress(buf.getvalue(), preset=6)).decode()


def q(s):
    return "'" + s.replace("'", "'\\''") + "'"


def tree_check(paths, sha, repo):
    """A shell line that is true only when exactly these paths have exactly the content they had at sha."""
    listing = git(repo, "ls-tree", "-r", "-z", "--full-tree", sha, "--", *paths, text=False)
    want = hashlib.sha256(listing).hexdigest()
    return f"test \"$(git ls-tree -r -z --full-tree HEAD -- {' '.join(map(q, paths))} | sha256sum | cut -c1-64)\" = {want}"


def make(a):
    rnd = random.Random(a.seed)
    rows = landings(a)
    os.makedirs(a.out + "/scripts", exist_ok=True)
    jobs, owner, touched, skipped, mistakes = [], {}, {}, 0, 0
    for n, (sha, parent, subject, briefs) in enumerate(rows, 1):
        ch = [(p, o) for p, o in changed(a.repo, parent, sha)
              if git(a.repo, "ls-tree", sha if o != "D" else parent, "--", p).split(" ")[0] != "160000"]
        if not ch or len(ch) > 600:
            skipped += 1
            continue
        key = f"replay/{n:04d}"
        # A path another landing made into a directory, or the reverse, depends on it too.
        deps = {owner[p] for p, _ in ch if p in owner}
        for p, _ in ch:
            parts = p.split("/")
            deps |= {owner[x] for i in range(1, len(parts)) if (x := "/".join(parts[:i])) in owner}
        for p, o in ch:
            touched.setdefault(p, parent)
            owner[p] = key
        paths = [p for p, _ in ch]
        live = [p for p, o in ch if o != "D"]
        dead = [p for p, o in ch if o == "D"]
        good = []
        if dead:
            good.append("rm -f -- " + " ".join(map(q, dead)))
        if live:
            blob = pack(a.repo, sha, live)
            for i in range(0, len(blob), CHUNK):
                good.append(f"printf %s {blob[i:i + CHUNK]} >> /tmp/replay.b64")
            # A path may change between file and link; git refuses nothing here, tar would follow an old link.
            for i in range(0, len(live), 200):
                good.append("rm -f -- " + " ".join(map(q, live[i:i + 200])))
            good.append("base64 -d /tmp/replay.b64 | python3 -c 'import sys,lzma,io,tarfile; "
                        "tarfile.open(fileobj=io.BytesIO(lzma.decompress(sys.stdin.buffer.read()))).extractall(\".\", filter=\"tar\")' && rm /tmp/replay.b64"
                        if a.python else "base64 -d /tmp/replay.b64 | xz -d | tar -x && rm /tmp/replay.b64")
        tries = [good]
        spoil = rnd.random() < a.mistakes
        if spoil:
            mistakes += 1
            tries = [good + [f"printf 'spoiled' >> {q(live[0])}" if live else "echo spoiled > replay-spoiled.txt; git checkout HEAD -- ."], good]
            if not live:
                tries = [["echo x > replay-spoiled.txt"], good]
        json.dump({"build": tries, "review": [{"approve": True, "findings": ""}]}, open(f"{a.out}/scripts/{key.replace('/', '__')}.json", "w"))
        jobs.append({"key": key, "title": subject[:200], "brief": f"Replay of a real landing on main: {subject}\n\n## Context\n\nfiles:\n" + "".join(f"- `{p}`\n" for p in paths), "gate": "model",
                     "checks": [{"id": "1", "class": "ci", "run": tree_check(paths, sha, a.repo), "expect": [{"kind": "exit", "op": "==", "value": "0"}]}],
                     "depends": sorted(deps), "data_class": "replay", "max_tries": 4,
                     "_spoiled": spoil, "_sha": sha, "_paths": paths})
    if not jobs:
        sys.exit("no landings")
    # The base: every path the landings touch, as it was before the first of them, or the whole tree.
    base, idx = a.out + "/base.git", os.path.abspath(a.out + "/index")
    subprocess.run(["git", "init", "-q", "--bare", "--initial-branch=main", base], check=True)
    env = {"GIT_INDEX_FILE": idx, "GIT_ALTERNATE_OBJECT_DIRECTORIES": git(a.repo, "rev-parse", "--path-format=absolute", "--git-path", "objects")}
    if os.path.exists(idx):
        os.remove(idx)
    if a.full_tree:
        git(base, "read-tree", rows[0][1], env=env)
    else:
        lines = []
        for p, parent in touched.items():
            e = git(a.repo, "ls-tree", parent, "--", p)
            if e:
                meta, path = e.split("\t")
                m, _, b = meta.split()
                lines.append(f"{m} {b}\t{p}\0")
        git(base, "update-index", "-z", "--index-info", data="".join(lines), env=env)
    tree = git(base, "write-tree", env=env)
    who = {**env, "GIT_AUTHOR_NAME": "replay", "GIT_AUTHOR_EMAIL": "replay@localhost", "GIT_COMMITTER_NAME": "replay", "GIT_COMMITTER_EMAIL": "replay@localhost"}
    commit = git(base, "commit-tree", tree, "-m", "State before the replayed landings", env=who)
    git(base, "update-ref", "refs/heads/main", commit, env=env)
    git(base, "repack", "-adq", env=env)   # brings the borrowed objects in, so the base stands alone
    os.remove(idx)
    git(base, "fsck", "--connectivity-only")
    json.dump(jobs, open(a.out + "/truth.json", "w"))
    json.dump([{k: v for k, v in j.items() if k[0] != "_"} for j in jobs], open(a.out + "/jobs.json", "w"))
    print(json.dumps({"landings": len(rows), "jobs": len(jobs), "skipped_too_large_or_empty": skipped, "first_try_spoiled": mistakes,
                      "with_dependencies": sum(bool(j["depends"]) for j in jobs)}))


def check(a):
    """Compare the forge's main with what must be there. Uses git alone, and the fleet's own state only to cross-check."""
    truth = {j["key"]: j for j in json.load(open(a.out + "/truth.json"))}
    log = git(a.landed, "log", "--first-parent", "--format=%H%x00%(trailers:key=Brief,valueonly,separator=%x2C)", "main").splitlines()
    count = {}
    for l in log:
        for k in filter(None, l.split("\0")[1].split(",")):
            count[k.strip()] = count.get(k.strip(), 0) + 1
    last = {}
    for j in truth.values():
        for p in j["_paths"]:
            last[p] = j["_sha"]
    want = {}
    for sha in set(last.values()):
        ps = [p for p, s in last.items() if s == sha]
        for i in range(0, len(ps), 300):
            for e in filter(None, git(a.repo, "ls-tree", "-r", "-z", "--full-tree", sha, "--", *ps[i:i + 300]).split("\0")):
                want[e.split("\t")[1]] = e.split("\t")[0]
    have = {}
    for e in filter(None, git(a.landed, "ls-tree", "-r", "-z", "main").split("\0")):
        have[e.split("\t")[1]] = e.split("\t")[0]
    wrong = [p for p in last if want.get(p) != have.get(p)]
    state = json.load(open(a.state)) if a.state else {"jobs": []}
    jobs = {j["key"]: j for j in state["jobs"] if j["key"] in truth}
    caught = set(open(a.failed).read().split()) if a.failed else {k for k, j in jobs.items() if j.get("tries", 0) > 0}
    r = {"jobs": len(truth), "landed_once": sum(count.get(k, 0) == 1 for k in truth), "lost": sum(k not in count for k in truth),
         "doubled": sum(count.get(k, 0) > 1 for k in truth), "unknown_landings": sum(k not in truth for k in count),
         "paths": len(last), "paths_with_wrong_content": len(wrong),
         "spoiled_first_tries": sum(j["_spoiled"] for j in truth.values()),
         "spoiled_and_caught": sum(j["_spoiled"] and k in caught for k, j in truth.items())}
    r["pass"] = r["landed_once"] == r["jobs"] and not (r["lost"] or r["doubled"] or r["unknown_landings"] or wrong)
    missed = r["spoiled_first_tries"] - r["spoiled_and_caught"]
    if missed and a.failed:
        r["pass"] = False
    elif missed and r["pass"]:  # nobody said what was caught; or only the state did, where a release sets a job's tries back to 0
        r["pass"] = None
    print(json.dumps(r, indent=1))
    if r["pass"] is None:
        print(f"not known: {missed} jobs with a spoiled first try show no failed try" + (" in --state. A release by the owner sets the tries back to 0,"
              if a.state else ", as neither --state nor --failed is given,") + " so give --failed, a file with the keys of the jobs that had a failed check.", file=sys.stderr)
        sys.exit(2)
    sys.exit(0 if r["pass"] else 1)


p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
s = p.add_subparsers(dest="cmd", required=True)
m = s.add_parser("make")
m.add_argument("--repo", required=True); m.add_argument("--out", required=True); m.add_argument("--since", default="2026-11-01")
m.add_argument("--until", default="main"); m.add_argument("--last", type=int, default=0); m.add_argument("--landings")
m.add_argument("--mistakes", type=float, default=0.2); m.add_argument("--seed", type=int, default=1)
m.add_argument("--full-tree", action="store_true"); m.add_argument("--python", action="store_true", help="unpack with python3 instead of xz and tar")
c = s.add_parser("check")
c.add_argument("--out", required=True); c.add_argument("--state"); c.add_argument("--failed", help="file with the keys of jobs that had a failed check"); c.add_argument("--landed", required=True); c.add_argument("--repo", required=True)
a = p.parse_args()
{"make": make, "check": check}[a.cmd](a)
