#!/usr/bin/env python3
"""Runs the check rows of landed briefs twice, with fleet and with `statusgen verifyrun`, and compares every row.

  agree.py prepare REPO OUT       list the landed briefs of REPO's HEAD and copy its history to OUT
  agree.py fleet OUT [KEY...]     run them with the real `fleet worker`, whose controller is `serve` below
  agree.py old OUT [KEY...]       run them with `statusgen verifyrun --dry-run`
  agree.py compare OUT            write OUT/rows.json and print the counts and every row that differs

Both runs start from the same commit in the same image, as user 65532, without network, capabilities or a writable root,
on 2 CPUs. A finished brief is skipped, so an interrupted run goes on where it was. AGREE_IMAGE names the image.
To build it: fleet/deploy/build.sh --worker-go --modules REPO, put the tools of images/verify-runner/Dockerfile in
CTX/pinned (jq, yq, kustomize.tgz, kubeconform.tgz, gitleaks.tgz, shellcheck.txz, wheels/), then
  docker build --build-context source=REPO -f fleet/tools/agree/Dockerfile -t fleet-agree CTX
"""
import http.server
import json
import os
import pathlib
import re
import subprocess
import sys
import urllib.parse

ORIGIN = "https://github.com/medici-finance/assay.git"  # what the checkouts say they came from; nothing contacts it
IMAGE = os.environ.get("AGREE_IMAGE", "fleet-agree")
BOX = ["--read-only", "--cap-drop", "ALL", "--user", "65532", "--cpus", "2", "--memory", "6g", "--pids-limit", "4096",
       "-v", "/work", "-v", "/tmp"]


def sh(*a, **k):
    return subprocess.run(a, check=True, capture_output=True, text=True, **k).stdout


def name(key):
    return key.replace("/", "--")


def prepare(repo, out):
    out.mkdir(parents=True, exist_ok=True)
    sh("git", "clone", "-q", "--bare", "--no-local", "--single-branch", repo, str(out / "repo.git"))
    head = sh("git", "-C", str(out / "repo.git"), "rev-parse", "HEAD").strip()
    for ref in ("refs/fleet/subject", "refs/heads/main"):
        sh("git", "-C", str(out / "repo.git"), "update-ref", ref, head)
    sh("git", "-C", str(out / "repo.git"), "symbolic-ref", "HEAD", "refs/heads/main")
    all_ = json.loads(sh("docker", "run", "--rm", "--network", "none", "-v", f"{out}/repo.git:/repo.git:ro", "-e", "GIT_CONFIG_COUNT=1",
                         "-e", "GIT_CONFIG_KEY_0=safe.directory", "-e", "GIT_CONFIG_VALUE_0=*", IMAGE,
                         "briefs", "import", "--dir", "/repo.git", "--json"))
    jobs = [j for j in all_ if j.get("built")]
    # Briefs that fleet would run without a person come first.
    jobs.sort(key=lambda j: (bool(j.get("hold")), j["gate"] != "model", j["key"]))
    (out / "jobs.json").write_text(json.dumps({"commit": head, "jobs": jobs}))
    print(head, len(jobs), "briefs", sum(len(j["checks"]) for j in jobs), "rows")


def todo(out, lane, keys):
    (out / lane).mkdir(exist_ok=True)
    data = json.loads((out / "jobs.json").read_text())
    for j in data["jobs"]:
        if (not keys or j["key"] in keys) and not (out / lane / (name(j["key"]) + ".json")).exists():
            yield j


def fleet(out, keys):
    server = "agree-serve"
    subprocess.run(["docker", "rm", "-f", server], capture_output=True)
    here = pathlib.Path(__file__).resolve()
    sh("docker", "run", "-d", "--name", server, "--network", "none", "--cap-drop", "ALL", "--user", "0", "-v", f"{out}:/out", "-v", f"{here}:/agree.py:ro",
       "--entrypoint", "python3", IMAGE, "-I", "/agree.py", "serve", "/out")
    try:
        for j in todo(out, "fleet", keys):
            r = subprocess.run(["docker", "run", "--rm", "--network", "container:" + server, *BOX, "-e", "FLEET_URL=http://127.0.0.1:8080",
                                "-e", "FLEET_TOKEN=" + j["key"], IMAGE, "worker"], capture_output=True, text=True)
            print("fleet", j["key"], "exit", r.returncode, r.stderr[-300:] if r.returncode else "", flush=True)
    finally:
        subprocess.run(["docker", "rm", "-f", server], capture_output=True)


class Controller(http.server.BaseHTTPRequestHandler):
    """The part of the attempt API that a check needs. The token is the key of the brief."""
    out = None

    def log_message(self, *a):
        pass

    def reply(self, body, code=200, headers=()):
        self.send_response(code)
        for k, v in headers:
            self.send_header(k, v)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        self.do_POST()

    def do_POST(self):
        key = self.headers.get("Authorization", "").removeprefix("Bearer ")
        data = json.loads((self.out / "jobs.json").read_text())
        job = next((j for j in data["jobs"] if j["key"] == key), None)
        if job is None:
            return self.reply(b"", 401)
        if self.headers.get("Transfer-Encoding", "") == "chunked":
            body = b""
            while n := int(self.rfile.readline(), 16):
                body += self.rfile.read(n)
                self.rfile.readline()
        else:
            body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        url = urllib.parse.urlsplit(self.path)
        if url.path == "/attempt":
            self.reply(json.dumps({"attempt": 1, "job": 1, "key": key, "kind": "check", "title": job["title"], "brief": "", "try": 1, "repo_path": "/git", "origin": ORIGIN,
                                   "subject": data["commit"], "subject_ref": "refs/fleet/subject", "checks": job["checks"], "lease_seconds": 600,
                                   "limit_seconds": 0}).encode())
        elif url.path == "/attempt/heartbeat":
            self.reply(b'{"stop":false}')
        elif url.path == "/attempt/result":
            (self.out / "fleet" / (name(key) + ".json")).write_bytes(body)
            self.reply(b"{}")
        elif url.path.startswith("/git/"):
            env = {"PATH": os.environ["PATH"], "GIT_PROJECT_ROOT": str(self.out / "repo.git"), "GIT_HTTP_EXPORT_ALL": "1", "PATH_INFO": url.path[4:],
                   "REQUEST_METHOD": self.command, "QUERY_STRING": url.query, "CONTENT_TYPE": self.headers.get("Content-Type", ""),
                   "CONTENT_LENGTH": str(len(body)), "HTTP_CONTENT_ENCODING": self.headers.get("Content-Encoding", ""), "HTTP_GIT_PROTOCOL": self.headers.get("Git-Protocol", ""),
                   "GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "safe.directory", "GIT_CONFIG_VALUE_0": "*"}
            head, _, rest = subprocess.run(["git", "http-backend"], input=body, env=env, capture_output=True).stdout.partition(b"\r\n\r\n")
            fields = [tuple(l.split(": ", 1)) for l in head.decode().split("\r\n") if ": " in l]
            code = next((int(v.split()[0]) for k, v in fields if k == "Status"), 200)
            self.reply(rest, code, [f for f in fields if f[0] != "Status"])
        else:
            self.reply(b"", 404)


def serve(out):
    Controller.out = out
    http.server.ThreadingHTTPServer(("127.0.0.1", 8080), Controller).serve_forever()


# As in its own container lane, the rows of one brief share a clone with history and an up-to-date origin/main, HOME and build cache.
OLD = """set -e
export HOME=/work/home TMPDIR=/work/tmp
mkdir -p $HOME/.cache $TMPDIR
cp -r $GOCACHE $HOME/.cache/go-build; chmod -R u+w $HOME/.cache/go-build; export GOCACHE=$HOME/.cache/go-build
git config --global safe.directory /repo.git; git clone -q /repo.git /work/repo; rm $HOME/.gitconfig; cd /work/repo
git remote set-url origin "$2"; git config user.name agree; git config user.email agree@localhost
exec statusgen verifyrun --dry-run --brief "$1" --root /work/repo
"""


def old(out, keys):
    for j in todo(out, "old", keys):
        # seccomp: the tool puts each check:ci row in a network namespace of its own, which Docker's default profile refuses.
        r = subprocess.run(["docker", "run", "--rm", "--init", "--network", "none", *BOX, "--security-opt", "seccomp=unconfined", "--security-opt", "apparmor=unconfined",
                            "-v", f"{out}/repo.git:/repo.git:ro", "--entrypoint", "bash", IMAGE, "-c", OLD, "-", j["brief_path"], ORIGIN], capture_output=True, text=True)
        rows = [{"id": m[1], "state": m[2], "exit": m[3], "sha": m[4], "note": m[5] or ""}
                for m in re.finditer(r"^row (.+?): (pass|fail|could-not-run|skip) \(exit=(-|\d+), sha256:([0-9a-f]*)\)(?: — (.*))?$", r.stdout, re.M)]
        if rows:
            (out / "old" / (name(j["key"]) + ".json")).write_text(json.dumps({"rows": rows, "stderr": r.stderr[-2000:]}))
        print("old", j["key"], "exit", r.returncode, len(rows), "rows", "" if rows else r.stderr[-300:], flush=True)


def state(row):
    """Fleet has pass and not pass; the reason it gives separates a failed check from one that was not decided."""
    if row["pass"]:
        return "pass"
    why = re.findall(r"\[fleet: (.*)\]\s*$", row["output"], re.S)[-1:] or [""]
    undecided = ("not run:", "no verdict:", "unreadable", "a count of at least", "output is too large")
    return "could-not-run" if why[0].startswith(undecided) else "fail"


def compare(out):
    data, rows, missing = json.loads((out / "jobs.json").read_text()), [], []
    for j in data["jobs"]:
        try:
            f = json.loads((out / "fleet" / (name(j["key"]) + ".json")).read_text())["rows"]
            o = json.loads((out / "old" / (name(j["key"]) + ".json")).read_text())["rows"]
        except FileNotFoundError:
            missing.append(j["key"])
            continue
        if [r["id"] for r in f] != [r["id"] for r in o]:
            print("ROWS DIFFER", j["key"], [r["id"] for r in f], [r["id"] for r in o])
        olds = {r["id"]: r for r in o}
        for r in f:
            q = olds.get(r["id"], {"state": "absent", "note": "", "exit": "-", "sha": ""})
            rows.append({"key": j["key"], "gate": j["gate"], "hold": j.get("hold", ""), "id": r["id"], "command": r["command"],
                         "expect": next(c["expect"] for c in j["checks"] if c["id"] == r["id"]), "fleet": state(r), "old": q["state"],
                         "fleet_exit": r["exit_code"], "old_exit": q["exit"], "same_output": bool(q["sha"]) and r["output_sha"].startswith(q["sha"]),
                         "output": r["output"], "old_note": q["note"]})
    (out / "rows.json").write_text(json.dumps(rows, indent=1))
    pairs = {}
    for r in rows:
        pairs[r["fleet"], r["old"]] = pairs.get((r["fleet"], r["old"]), 0) + 1
        if r["fleet"] != r["old"]:
            print(f"{r['key']} row {r['id']}: fleet {r['fleet']} (exit {r['fleet_exit']}), old {r['old']} (exit {r['old_exit']}) {r['old_note'][:120]}")
    print(len(rows), "rows, (fleet, old):", pairs, "| briefs not run on both:", len(missing))


if __name__ == "__main__":
    cmd, args = (sys.argv + [""])[1], sys.argv[2:]
    if cmd == "prepare" and len(args) == 2:
        prepare(args[0], pathlib.Path(args[1]).resolve())
    elif cmd in ("fleet", "old") and args:
        globals()[cmd](pathlib.Path(args[0]).resolve(), args[1:])
    elif cmd in ("serve", "compare") and len(args) == 1:
        globals()[cmd](pathlib.Path(args[0]).resolve())
    else:
        sys.exit(__doc__)
