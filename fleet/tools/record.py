#!/usr/bin/env python3
"""Record a fleet run from the controller's /api/state, small enough to publish beside the board.

  OPERATOR_TOKEN=... record.py --url http://127.0.0.1:8080 --out recording.json --seconds 600 \
      --about "..." --data-class fake [--kube-context kind-fleet-test] [--marks marks.jsonl] [--page DIR]

Ctrl-C ends the recording early and still writes it. The token is read from the environment and is never written.
--kube-context also watches the worker pods, so the recording holds when each pod was really gone after a stop. It only lists pods.
--marks is a file of {"at": iso time or epoch ms, "kind": "kill", "label": "..."} lines, for example from the script that kills workers.
--page writes a ready-to-publish copy of the board with this recording in it.

Format. Every time, also inside states, is whole milliseconds since "started":
  {"v":1, "about", "data_class", "started": iso, "ends": ms,
   "frames": [{"t", "state"} | {"t", "down": why}],   a frame is written only when something changed; "down" = no answer
   "marks": [{"t","kind","label"}], "stop": {"pressed_ms","workers":[{"pod","gone_ms"}]},
   "cols": {table: [column..]}, "details": {job id: {"usd","repo", table: [row..]}}}
The first state is {"full": state}. Later ones hold changes only:
  {"set": {name: value}, "counts": {stage: n or null}, "jobs": [[id, {field: value}]..], "jobs_gone": [id..],
   "live": [[attempt, {field: value}]..], "live_gone": [attempt..]}
A live row leaves out key and title when its job row has them. seen_s is 0 below 10 s, else rounded down to 5 s.
"""
import argparse
import datetime as dt
import json
import os
import pathlib
import shutil
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request

COLS = {
    "attempts": ["id", "kind", "n", "subject", "outcome", "detail", "pod", "started_at", "running_at", "ended_at"],
    "events": ["at", "kind", "from_state", "to_state", "actor", "detail"],
    "evidence": ["attempt_id", "commit_sha", "kind", "row_id", "command", "exit_code", "pass", "unknown", "output", "at"],
    "candidates": ["sha", "parent_sha", "head_sha", "verdict", "created_at"],
    "writes": ["kind", "state", "runs", "error", "done_at"],
}
# The board shows these from the attempts and candidates tables.
SKIP_EVENTS = {"attempt-start", "attempt-ok", "attempt-wrong", "attempt-lost", "attempt-stopped", "candidate"}
EPOCH = dt.datetime(1970, 1, 1, tzinfo=dt.timezone.utc)


def when(s):
    """Whole epoch milliseconds of a PostgreSQL or ISO time, rounded down as browsers do."""
    return (dt.datetime.fromisoformat(s.replace("Z", "+00:00")) - EPOCH) // dt.timedelta(milliseconds=1)


def iso(ms):
    return dt.datetime.fromtimestamp(ms / 1000, dt.timezone.utc).isoformat(timespec="milliseconds").replace("+00:00", "Z")


class Encoder:
    """Turns whole states into the compact frames described above."""

    def __init__(self):
        self.t0 = None
        self.last = None
        self.frames = []
        self.down = False

    def at(self, s):
        return None if s is None else when(s) - self.t0

    def times(self, row):
        return {k: self.at(v) if (k.endswith("_at") or k == "at") and isinstance(v, str) else v for k, v in row.items()}

    def shrink(self, s):
        jobs = {j["id"]: self.times(j) for j in s["jobs"]}
        live = {}
        for a in s["live"]:
            a = self.times(a)
            seen = a.get("seen_s") or 0
            a["seen_s"] = 0 if seen < 10 else seen - seen % 5
            j = jobs.get(a["job"])
            if j and j["key"] == a.get("key") and j["title"] == a.get("title"):
                del a["key"], a["title"]
            live[a["attempt"]] = a
        top = {k: v for k, v in s.items() if k not in ("now", "jobs", "live", "counts")}
        top["control"] = self.times(top["control"])
        if top.get("stop"):
            top["stop"] = self.times(top["stop"])
        for k in ("usd_today", "usd_total"):
            if k in top:
                top[k] = round(float(top[k]), 4)
        return {"top": top, "counts": dict(s["counts"]), "jobs": jobs, "live": live}

    def add(self, s):
        if self.t0 is None:
            self.t0 = when(s["now"])
        t = max(self.at(s["now"]), self.frames[-1]["t"] if self.frames else 0)
        new = self.shrink(s)
        if self.last is None:
            state = {"full": {**new["top"], "counts": new["counts"], "jobs": list(new["jobs"].values()), "live": list(new["live"].values())}}
        else:
            state = self.diff(self.last, new)
        self.last = new
        if state or self.down:
            self.frames.append({"t": t, "state": state})
        self.down = False
        return t

    def lost(self, local_ms, why):
        """No answer from the controller."""
        if self.t0 is None or self.down:
            return
        self.down = True
        self.frames.append({"t": max(round(local_ms - self.t0), self.frames[-1]["t"]), "down": why})

    @staticmethod
    def diff(old, new):
        d = {}
        top = {k: v for k, v in new["top"].items() if k not in old["top"] or old["top"][k] != v}
        if top:
            d["set"] = top
        counts = {k: v for k, v in new["counts"].items() if old["counts"].get(k) != v}
        counts.update({k: None for k in old["counts"] if k not in new["counts"]})
        if counts:
            d["counts"] = counts
        for name in ("jobs", "live"):
            was, now = old[name], new[name]
            changed = []
            for i, row in now.items():
                prev = was.get(i)
                if prev is None or prev.keys() - row.keys():
                    if prev is not None:
                        d.setdefault(name + "_gone", []).append(i)  # gone rows are taken out before changed ones are put in
                    changed.append([i, row])
                elif prev != row:
                    changed.append([i, {k: v for k, v in row.items() if k not in prev or prev[k] != v}])
            if changed:
                d[name] = changed
            gone = [i for i in was if i not in now]
            if gone:
                d.setdefault(name + "_gone", []).extend(gone)
        return d

    def detail(self, d):
        out = {"usd": round(float(d.get("usd") or 0), 4), "repo": d.get("job", {}).get("repo", "")}
        for table, cols in COLS.items():
            rows = []
            for r in d.get(table) or []:
                if table == "events" and r["kind"] in SKIP_EVENTS:
                    continue
                r = self.times(r)
                if table == "evidence":
                    r["output"] = (r.get("output") or "")[-(400 if r["pass"] else 1500):]
                    r["command"] = (r.get("command") or "")[:300]
                if r.get("detail"):
                    r["detail"] = r["detail"][:300]
                rows.append([r.get(c) for c in cols])
            out[table] = rows
        return out


class Pods(threading.Thread):
    """Lists the worker pods again and again; notes when each was first and last there. gone is therefore at most one listing late."""

    def __init__(self, context, namespace):
        super().__init__(daemon=True)
        self.cmd = ["kubectl", "--context", context, "-n", namespace, "--request-timeout=3s", "get", "pods", "-o",
                    r'jsonpath={range .items[*]}{.metadata.name}{" "}{.status.phase}{"\n"}{end}']
        self.seen = {}  # pod -> [first, gone or None, last time it was pending or running]
        self.done = threading.Event()

    def run(self):
        while not self.done.is_set():
            r = subprocess.run(self.cmd, capture_output=True, text=True, check=False)
            now = time.time() * 1000
            if r.returncode == 0:
                here = dict(line.split(" ", 1) for line in r.stdout.splitlines() if " " in line)
                for pod, phase in here.items():
                    row = self.seen.setdefault(pod, [now, None, 0])
                    row[1] = None
                    if phase in ("Pending", "Running"):
                        row[2] = now
                for pod, row in self.seen.items():
                    if pod not in here and row[1] is None:
                        row[1] = now
            self.done.wait(0.25)

    def at_stop(self, pressed):
        """Pods alive around the press, and when each was gone."""
        return sorted(((p, r[1]) for p, r in self.seen.items() if r[0] <= pressed and r[2] >= pressed - 1000 and (r[1] is None or r[1] >= pressed)),
                      key=lambda x: (x[1] is None, x[1] or 0, x[0]))


def finish(enc, args, details, stops, skew=0.0, pods=None):
    marks = []
    for line in open(args.marks, encoding="utf-8") if args.marks else []:
        if line.strip():
            m = json.loads(line)
            at = m["at"] if isinstance(m["at"], (int, float)) else when(m["at"])
            marks.append({"t": round(at + skew - enc.t0), "kind": m.get("kind", "note"), "label": m.get("label", m.get("kind", ""))})
    rec = {"v": 1, "about": args.about, "data_class": args.data_class, "started": iso(enc.t0), "ends": args.ends, "frames": enc.frames, "marks": marks, "cols": COLS, "details": details}
    best = None
    for pressed in stops:
        gone = pods.at_stop(pressed + enc.t0 - skew) if pods else []
        s = {"pressed_ms": pressed, "workers": [{"pod": p, "gone_ms": None if g is None else round(g + skew - enc.t0)} for p, g in gone]}
        if best is None or len(s["workers"]) > len(best["workers"]):
            best = s
    if args.stop_json:
        best = json.loads(pathlib.Path(args.stop_json).read_text(encoding="utf-8"))
    if best:
        rec["stop"] = best
    text = json.dumps(rec, separators=(",", ":"), ensure_ascii=False)
    pathlib.Path(args.out).write_text(text, encoding="utf-8")
    if args.page:
        ui = pathlib.Path(__file__).resolve().parent.parent / "internal/server/ui"
        page = pathlib.Path(args.page)
        page.mkdir(parents=True, exist_ok=True)
        for f in ("board.js", "board.css"):
            shutil.copyfile(ui / f, page / f)
        html = (ui / "index.html").read_text(encoding="utf-8")
        tag = '<script src="board.js"'
        assert tag in html
        (page / "index.html").write_text(html.replace(tag, '<script src="recording.js"></script>\n' + tag), encoding="utf-8")
        (page / "recording.js").write_text("window.FLEET_RECORDING=" + text + ";\n", encoding="utf-8")
    print(f"{args.out}: {len(enc.frames)} frames, {len(details)} jobs in detail, {len(text.encode()) / 1e6:.2f} MB", file=sys.stderr)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--url", default=os.environ.get("FLEET_URL", "http://127.0.0.1:8080"))
    p.add_argument("--out", default="recording.json")
    p.add_argument("--seconds", type=float, default=0, help="0 = until Ctrl-C")
    p.add_argument("--about", default="")
    p.add_argument("--data-class", choices=["fake", "replay"], default="fake")
    p.add_argument("--jobs", type=int, default=400, help="at most this many jobs in detail; those that moved come first")
    p.add_argument("--kube-context")
    p.add_argument("--kube-namespace", default="fleet-work")
    p.add_argument("--marks")
    p.add_argument("--page")
    p.add_argument("--from-jsonl", help="encode states already captured, one per line, instead of polling (used by the test)")
    p.add_argument("--jobs-json", help="with --from-jsonl: {job id: answer of /api/jobs/{id}}")
    p.add_argument("--stop-json", help="with --from-jsonl: the finished \"stop\" part")
    args = p.parse_args()
    enc = Encoder()
    args.ends = 0

    if args.from_jsonl:
        stops, was = [], False
        with open(args.from_jsonl, encoding="utf-8") as f:
            for line in f:
                s = json.loads(line)
                if "down" in s:
                    enc.lost(when(s["now"]), s["down"])
                    continue
                args.ends = enc.add(s)
                if s["control"]["stopped"] and not was:
                    stops.append(enc.at(s["control"]["stopped_at"]))
                was = s["control"]["stopped"]
        details = {}
        if args.jobs_json:
            details = {i: enc.detail(d) for i, d in json.loads(pathlib.Path(args.jobs_json).read_text(encoding="utf-8")).items()}
        finish(enc, args, details, stops)
        return

    token = os.environ.get("OPERATOR_TOKEN") or sys.exit("OPERATOR_TOKEN is not set")

    def get(path):
        req = urllib.request.Request(args.url.rstrip("/") + path, headers={"Authorization": "Bearer " + token})
        with urllib.request.urlopen(req, timeout=5) as r:
            return json.load(r)

    pods = Pods(args.kube_context, args.kube_namespace) if args.kube_context else None
    if pods:
        pods.start()
    details, moved, stops = {}, {}, []
    skew, was, begin = None, False, time.monotonic()

    def detail(i):
        try:
            details[str(i)] = enc.detail(get(f"/api/jobs/{i}"))
        except (OSError, ValueError):
            pass  # tried again at the end

    try:
        while not args.seconds or time.monotonic() - begin < args.seconds:
            tick = time.monotonic()
            local = time.time() * 1000
            try:
                s = get("/api/state")
            except urllib.error.HTTPError as e:
                if e.code == 401:
                    sys.exit("the controller refused OPERATOR_TOKEN")
                enc.lost(local + (skew or 0), f"the controller answered {e.code}")
            except (OSError, ValueError) as e:
                enc.lost(local + (skew or 0), "no answer from the controller")
                if enc.t0 is None:
                    print(f"waiting for {args.url}: {e}", file=sys.stderr)
            else:
                if skew is None:
                    skew = when(s["now"]) - (local + time.time() * 1000) / 2  # the server's clock minus ours
                before = enc.last["jobs"] if enc.last else None
                args.ends = enc.add(s)
                for i, j in enc.last["jobs"].items():
                    if before is not None and before.get(i, {}).get("updated_at") != j["updated_at"]:
                        moved[i] = j["state"]
                if s["control"]["stopped"] and not was:
                    stops.append(enc.at(s["control"]["stopped_at"]))
                was = s["control"]["stopped"]
            time.sleep(max(0, 0.5 - (time.monotonic() - tick)))
    except KeyboardInterrupt:
        pass
    if enc.t0 is None:
        sys.exit("nothing recorded: the controller never answered")
    rest = [i for i in enc.last["jobs"] if i not in moved]
    for i in (list(moved) + rest)[: args.jobs]:
        detail(i)
    if pods:
        pods.done.set()
        pods.join(5)
    finish(enc, args, details, stops, skew or 0, pods)


if __name__ == "__main__":
    main()
