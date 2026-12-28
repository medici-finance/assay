#!/usr/bin/env python3
"""Compares which briefs the fleet would start with what statusgen says may start, at one commit, and prints every difference.

  start.py REPO [COMMIT]     REPO may be bare; COMMIT is HEAD unless given

Both programs are built from this checkout, or taken from FLEET and STATUSGEN. Both also ask REPO's remote for its branches, because
a branch named after a brief is a claim on it. The fleet may hold what statusgen would start, and says why. The other way round is a
fault: then, or when one of them does not know a brief that the other has, the exit status is 1.
"""
import collections
import json
import os
import pathlib
import subprocess
import sys
import tempfile

root = pathlib.Path(__file__).resolve().parents[3]


def tool(name, where, target, bin_):
    if os.environ.get(name):
        return os.environ[name]
    subprocess.run(["go", "build", "-o", bin_, target], cwd=root / where, check=True, env={**os.environ, "GOWORK": "off"})
    return bin_


def answer(*cmd):
    r = subprocess.run(cmd, capture_output=True, text=True)
    if r.returncode:
        sys.exit(f"{' '.join(cmd)}: exit {r.returncode}\n{r.stderr[-3000:]}")
    return json.loads(r.stdout)


def state(job):
    for k in ("done", "built", "hold", "waits"):
        if job.get(k):
            return {"built": "landed, checks owed", "hold": "held", "waits": "waits for other briefs"}.get(k, k)
    return "starts"


def main(repo, commit="HEAD"):
    with tempfile.TemporaryDirectory() as d:
        fleet, sg = tool("FLEET", "fleet", "./cmd/fleet", d + "/fleet"), tool("STATUSGEN", "statusgen", ".", d + "/statusgen")
        commit = subprocess.run(["git", "-C", repo, "rev-parse", commit + "^{commit}"], check=True, capture_output=True, text=True).stdout.strip()
        jobs = {j["key"]: j for j in answer(fleet, "briefs", "import", "--dir", repo, "--commit", commit, "--branches", "--json")}
        decisions = {x["id"]: x for x in answer(sg, "queue", "--json", "--decisions", "--root", repo, "--rev", commit)["decisions"]}
    print(f"{commit[:12]}: {len(decisions)} briefs, {len(jobs)} jobs, {sum(len(j['checks']) for j in jobs.values())} checks")
    print("fleet:", dict(collections.Counter(state(j) for j in jobs.values())))
    bad = both = 0
    for key in sorted(jobs.keys() | decisions.keys()):
        j, s = jobs.get(key), decisions.get(key)
        if j is None or s is None:
            if s is None or s["status"] != "withdrawn":
                if s is None and j.get("unread"):  # statusgen lists it with its gaps, not in the queue
                    print(f"{key}: {j['hold']}")
                    continue
                bad += 1
                print(f"{key}: only {'the fleet' if s is None else 'statusgen'} has it")
            continue
        ours, theirs = state(j) == "starts", s["canStart"]
        both += ours and theirs
        if ours and not theirs:
            bad += 1
            print(f"{key}: the fleet starts it, statusgen does not: {s.get('reasons')}")
        elif theirs and not ours:
            print(f"{key} ({s['status']}): statusgen starts it, for the fleet it {'is ' if j.get('hold') else ''}{state(j)}: {j.get('hold', '')}")
    print(f"both start: {both}; statusgen starts: {sum(x['canStart'] for x in decisions.values())}; faults: {bad}")
    return bad > 0


if __name__ == "__main__":
    if len(sys.argv) not in (2, 3):
        sys.exit(__doc__)
    sys.exit(main(*sys.argv[1:]))
