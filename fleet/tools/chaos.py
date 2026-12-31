#!/usr/bin/env python3
"""Break a test fleet while it works, act as its owner, and report. Only for a throwaway cluster.

  chaos.py --context NAME --out DIR [--minutes 10] [--worker-every 2] [--controller-every 30] [--stop-at 60] [--stop-for 15]

Kills random worker pods (less often when fewer than 10 run) and one or all controller pods with no grace, presses stop once and times until every worker container is gone,
releases and approves replay jobs that wait for a person, and ends when every job is settled. Writes marks.jsonl and chaos.json to DIR.
Needs FLEET_URL and OPERATOR_TOKEN, and all worker pods on the machine it runs on: it times the stop by looking at the processes there. If it does not see
one for each running pod, or the stop was never pressed although --stop-at lies within --minutes, it ends with an error and no time.
"""
import argparse, json, os, random, subprocess, sys, threading, time, urllib.request

p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
p.add_argument("--context", required=True); p.add_argument("--out", required=True)
p.add_argument("--minutes", type=float, default=10); p.add_argument("--worker-every", type=float, default=2)
p.add_argument("--controller-every", type=float, default=30); p.add_argument("--stop-at", type=float, default=60)
p.add_argument("--stop-for", type=float, default=15); p.add_argument("--stop-workers", type=int, default=0, help="press stop only once this many run")
p.add_argument("--seed", type=int, default=int(time.time()))
a = p.parse_args()
rnd = random.Random(a.seed)
url, tok = os.environ["FLEET_URL"], os.environ["OPERATOR_TOKEN"]
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
marks = open(a.out + "/marks.jsonl", "a")
R = {"seed": a.seed, "workers_killed": 0, "controllers_killed": 0, "released": 0, "peak_live": 0, "peak_running_pods": 0, "stop": None}


def k(*args, check=False):
    r = subprocess.run(["kubectl", "--context", a.context, *args], capture_output=True, text=True)
    if check and r.returncode:
        sys.exit("kubectl: " + r.stderr.strip())
    return r.stdout


def api(method, path, body=None, tries=60):
    for i in range(tries):
        try:
            req = urllib.request.Request(url + path, method=method, data=None if body is None else json.dumps(body).encode(), headers={"Authorization": "Bearer " + tok})
            return json.load(opener.open(req, timeout=10))
        except Exception as e:
            if getattr(e, "code", 0) == 409:
                return None
            time.sleep(0.5)
    sys.exit("the controller did not come back")


def mark(kind, text):
    marks.write(json.dumps({"at": int(time.time() * 1000), "kind": kind, "label": text}) + "\n"); marks.flush()


def running():
    """Names of worker pods whose container is still running, as the node reports it."""
    out = k("-n", "fleet-work", "get", "pods", "-o", 'jsonpath={range .items[*]}{.metadata.name} {.status.phase}{"\\n"}{end}', check=True)
    return [l.split()[0] for l in out.splitlines() if l.endswith("Running")]


def on_node():
    """Worker processes on this machine: the hardest evidence that a worker is gone."""
    n = 0
    for d in os.listdir("/proc"):
        if d.isdigit():
            try:
                c = open(f"/proc/{d}/cmdline", "rb").read().split(b"\0")
            except OSError:
                continue
            n += c[:2] == [b"fleet", b"worker"]
    return n


t0 = time.time(); next_w = t0 + 5; next_c = t0 + a.controller_every; stopped = False; unseen = None
while time.time() - t0 < a.minutes * 60:
    s = api("GET", "/api/state")
    R["peak_live"] = max(R["peak_live"], len(s["live"]))
    open_ = sum(n for st, n in s["counts"].items() if st not in ("done", "failed", "cancelled"))
    if open_ == 0:
        break
    for j in s["jobs"]:
        if j["state"] == "held" and j["data_class"] == "replay":
            if api("POST", f"/api/jobs/{j['id']}/release"):
                R["released"] += 1
        if j["state"] == "ready" and j["data_class"] == "replay" and j["gate"] == "human" and j["approved_sha"] != j["head_sha"]:
            if api("POST", f"/api/jobs/{j['id']}/approve", {"head": j["head_sha"]}):
                R["approved"] = R.get("approved", 0) + 1
    now = time.time()
    if now >= next_w:
        pods = running(); R["peak_running_pods"] = max(R["peak_running_pods"], len(pods))
        # With few workers left, killing on every turn would never let one finish. Then a turn often passes without a kill.
        if pods and rnd.random() < len(pods) / 10:
            v = rnd.choice(pods)
            k("-n", "fleet-work", "delete", "pod", v, "--grace-period=0", "--force", "--wait=false")
            R["workers_killed"] += 1; mark("kill", "killed worker " + v)
        next_w = now + a.worker_every
    if now >= next_c:
        c = k("-n", "fleet", "get", "pods", "-l", "app.kubernetes.io/name=fleet-controller", "-o", "name").split()
        k("-n", "fleet", "delete", *(c if rnd.random() < 0.3 else c and [rnd.choice(c)]), "--grace-period=0", "--force", "--wait=false")  # sometimes all of them
        R["controllers_killed"] += 1; mark("kill", "killed the controller"); next_c = now + a.controller_every
    if not stopped and now - t0 >= a.stop_at and len(s["live"]) >= a.stop_workers:
        before, pods = on_node(), len(running())
        if not before or before < pods:  # nothing runs yet, a pod is just coming or going, or the workers are on another machine
            unseen = (unseen or now) if pods else None
            if unseen and now - unseen > 5:
                sys.exit(f"{pods} worker pods run, but this machine has {before} worker processes. The time of a stop cannot be measured from here: run this on the only node of the cluster.")
            time.sleep(0.2)
            continue
        stopped = True
        mark("stop", "owner pressed stop")
        t = time.time()
        api("POST", "/api/stop")
        answered = time.time() - t
        while on_node() and time.time() - t < 120:
            time.sleep(0.05)
        gone = time.time() - t
        w0 = api("GET", "/api/state")
        time.sleep(a.stop_for)
        w1 = api("GET", "/api/state")
        R["stop"] = {"worker_processes_when_pressed": before, "live_attempts_when_pressed": len(s["live"]), "seconds_to_answer": round(answered, 2), "seconds_until_no_worker_process": round(gone, 2),
                     "workers_after": on_node(), "writes_during_stop": w1["writes_last_hour"] - w0["writes_last_hour"]}
        api("POST", "/api/resume"); mark("resume", "owner resumed")
        next_c = time.time() + a.controller_every
    time.sleep(0.5)
s = api("GET", "/api/state")
R.update(seconds=round(time.time() - t0), counts=s["counts"], worker_losses=s["worker_losses"], live_at_end=len(s["live"]))
json.dump(R, open(a.out + "/chaos.json", "w"), indent=1)
print(json.dumps(R, indent=1))
if not stopped and a.stop_at < a.minutes * 60:
    sys.exit("the stop was not pressed, so its time is not known: no worker ran from --stop-at on, or fewer than --stop-workers")
