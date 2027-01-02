#!/usr/bin/env python3
"""pathsemantics.py — reproduce GitHub's `paths-ignore` decision for the staged filter set.

WHY THIS EXISTS. The whole safety argument for the `paths-ignore` filters staged in
`activation/` is one sentence of GitHub's semantics: a workflow is skipped ONLY when
EVERY changed file is ignored, so a mixed diff always runs in full and a filter can
never half-skip. That sentence is load-bearing and it is easy to get backwards — the
opposite reading ("skip when ANY file is ignored") would silently drop the Go build
from every pull request that also touched a brief.

So it is asserted here as a NEGATIVE CONTROL rather than trusted: the docs-only case
must skip, and the mixed and code-only cases must NOT. Two of the three expectations
are inversions, which is what makes a green run mean something.

The filter list is READ FROM the staged workflow files, not retyped — a divergence
between this check and what actually ships is the failure it would otherwise miss.

It also refuses a staged workflow that puts a REQUIRED check behind a filter on its
`pull_request` leg. GitHub reports nothing for a workflow that a filter skipped, so the
check stays pending and the pull request cannot merge. A staged `ci.yml` did exactly
that once `build-test` became required (#10207). A shape it cannot read is refused, never passed.

Usage:  python3 tools/ci-load/pathsemantics.py
Exit:   0 when all cases match, 1 otherwise (each case printed either way).
"""

import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
STAGED = HERE / "activation"

# The workflows whose skip decision this reproduces, and the diff shapes to try.
TARGETS = ["plugin-drift.yml"]

# The checks the default branch's rulesets require. The rulesets are the truth and this is
# a copy, so check 2 of desk-supervision/09 compares it with them.
REQUIRED = {"leak-sweep", "build-test", "changelog"}

CASES = [
    # (label, changed files, expected "workflow is skipped")
    ("docs-only", ["docs/streams/desk-supervision/brief-09-ci-fanout-per-push.md",
                   "docs/streams/desk-supervision/README.md",
                   "changelog/ci-per-push-fanout.md"], True),
    ("mixed", ["docs/streams/desk-supervision/README.md",
               "tools/desk/cmd/deskflip/flip.go"], False),
    ("go-only", ["statusgen/main.go"], False),
    ("status-regen", ["STATUS.md"], True),
    ("plugin-only", ["plugins/assay/skills/worker-desk/SKILL.md"], False),
]


# One small workflow with a required check behind a filter, and other ways to write the same
# thing. Each must be named or refused. A shape that comes back clean is how a staged file
# would get past this check.
PLANT = """on:
  pull_request:
    paths-ignore: ["docs/**"]
jobs:
  build-test:
    runs-on: x
"""
SHAPES = [
    # (label, text to replace, replacement)
    ("as staged", "", ""),
    ("quoted job key", "build-test:", '"build-test":'),
    ("quoted pull_request", "pull_request:", '"pull_request":'),
    ("quoted filter", "paths-ignore:", '"paths-ignore":'),
    ("quoted on", "on:\n  pull", '"on":\n  pull'),
    ("pull_request at four spaces", "  pull_request:\n    paths", "    pull_request:\n      paths"),
    ("job key at four spaces", "  build-test:\n    runs", "    build-test:\n      runs"),
    ("inline pull_request", 'pull_request:\n    paths-ignore: ["docs/**"]', 'pull_request: {paths-ignore: ["docs/**"]}'),
    ("pull_request_target", "pull_request:", "pull_request_target:"),
    ("check named by name:", "build-test:", "job:\n    name: 'build-test'"),
    ("check named by an expression", "build-test:", "job:\n    name: ${{ matrix.check }}"),
]


def read_paths_ignore(path: Path) -> list[str]:
    """Pull the FIRST `paths-ignore:` list out of a workflow file, as written."""
    lines = path.read_text().splitlines()
    out: list[str] = []
    inside = False
    for ln in lines:
        if re.match(r"^\s*paths-ignore:\s*$", ln):
            if inside:
                break  # only the first block; the second leg repeats it
            inside = True
            continue
        if inside:
            m = re.match(r"""^\s*-\s*["']?([^"'#]+?)["']?\s*$""", ln)
            if m:
                out.append(m.group(1))
                continue
            break
    return out


def children(lines: list[str], where: str) -> dict[str, tuple[str, list[str]]]:
    """The keys of one YAML mapping, each with the value on its line and the lines under it.

    Any indent will do. A line at the mapping's own indent that is not a bare `key:` raises: a
    quoted key, a list or an inline mapping would otherwise be passed over in silence.
    """
    out: dict[str, tuple[str, list[str]]] = {}
    body: list[str] = []
    indent = None
    for ln in lines:
        text = ln.split(" #")[0].rstrip()
        if not text.strip() or text.lstrip().startswith("#"):
            continue
        depth = len(text) - len(text.lstrip())
        indent = depth if indent is None else indent
        if depth > indent:
            body.append(text)
            continue
        m = re.match(r"^([\w-]+):(?:\s+(.*))?$", text.lstrip())
        if depth < indent or not m:
            raise ValueError(f"unmodelled shape in {where}: {text.strip()!r}")
        body = []
        out[m.group(1)] = (m.group(2) or "", body)
    return out


def under(parent: dict[str, tuple[str, list[str]]], key: str) -> dict[str, tuple[str, list[str]]]:
    """The mapping under `key:`. A value on the key's own line is not modelled."""
    value, body = parent[key]
    if value:
        raise ValueError(f"unmodelled shape in {key}: {value!r}")
    return children(body, key)


def filtered_required(text: str) -> list[str]:
    """The required checks a path filter on a pull-request leg would leave unreported."""
    top = children(text.splitlines(), "the workflow")
    triggers = under(top, "on") if "on" in top else {}
    jobs = under(top, "jobs") if "jobs" in top else {}
    if not triggers or not jobs:
        raise ValueError("no trigger or no job recognised")
    legs = [under(triggers, t) for t in ("pull_request", "pull_request_target") if t in triggers]
    if not any({"paths", "paths-ignore"} & leg.keys() for leg in legs):
        return []
    names = set(jobs)
    for job in jobs:
        name = under(jobs, job).get("name", (job, []))[0].strip("\"'")
        if not re.fullmatch(r"[\w .,:()/+-]+", name):
            raise ValueError(f"unmodelled name of job {job}: {name!r}")
        names.add(name)
    return sorted(names & REQUIRED)


def ignored(pattern: str, path: str) -> bool:
    """One `paths-ignore` pattern against one changed file.

    Only the two glob shapes the staged filters actually use are modelled: a
    `dir/**` prefix and a literal path. Anything else raises rather than guessing —
    a pattern this cannot model must not be reported as a clean result.
    """
    if pattern.endswith("/**"):
        return path.startswith(pattern[:-2])
    if "*" in pattern or "?" in pattern or "[" in pattern:
        raise ValueError(f"unmodelled glob shape: {pattern!r}")
    return path == pattern


def skipped(patterns: list[str], files: list[str]) -> bool:
    """GitHub's rule: skip ONLY when EVERY changed file is ignored."""
    if not files:
        return False
    return all(any(ignored(p, f) for p in patterns) for f in files)


def main() -> int:
    rc = 0
    for label, old, new in SHAPES:
        try:
            got = ", ".join(filtered_required(PLANT.replace(old, new))) or "clean"
        except ValueError:
            got = "refused"
        ok = got in ("build-test", "refused")
        rc = rc or (0 if ok else 1)
        print(f"  {'ok  ' if ok else 'FAIL'} planted, {label}: {got}")
    for path in sorted(p for p in STAGED.iterdir() if p.suffix in (".yml", ".yaml")):
        try:
            behind = filtered_required(path.read_text())
        except ValueError as e:
            print(f"FAIL {path.name}: cannot check: {e}")
            rc = 1
            continue
        for check in behind:
            print(f"FAIL {path.name}: required check {check} is behind a pull_request filter")
            rc = 1
        if not behind:
            print(f"{path.name}: no required check behind a pull_request filter")
    for wf in TARGETS:
        path = STAGED / wf
        pats = read_paths_ignore(path)
        if not pats:
            print(f"FAIL {wf}: no paths-ignore block found — cannot check")
            rc = 1
            continue
        print(f"{wf}: paths-ignore = {pats}")
        for label, files, want in CASES:
            got = skipped(pats, files)
            ok = got == want
            rc = rc or (0 if ok else 1)
            print(f"  {'ok  ' if ok else 'FAIL'} {label}: skipped={got} (want {want})")
    print("PASS" if rc == 0 else "FAIL")
    return rc


if __name__ == "__main__":
    sys.exit(main())
