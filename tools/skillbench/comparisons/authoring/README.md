# Authoring comparison: agent-change evaluation in author-spec and author-brief

This directory is a frozen, synthetic paired comparison. It asks one question: when the
`author-spec` and `author-brief` skills link the shared
[agent-change evaluation](../../../../plugins/assay/references/agent-change-evaluation.md)
procedure, do authors scope and plan agent changes better than the same skills without it,
without adding evaluation boilerplate to ordinary work?

It follows that procedure's own method. Nothing here is a runner: the runs are produced by
the manual procedure below, and `skillbench` only reduces their numeric artifacts.

**Status: unqualified.** No model run has been made. No approved disposable execution profile
or spend authorization was available when the corpus was frozen; see
[qualification.md](qualification.md). The corpus, rubric and controls are source work only.
No result in this directory supports adopting or rejecting the procedure yet.

## Layout

| Path | Who may read it | What it is |
|---|---|---|
| `plan.md` | everyone | The comparison declared before any candidate output: subjects, cases, oracle, repetitions, budget, decision rule. |
| `inputs/<case>.md` | the author under test | The only file a run's workspace receives. One per case. |
| `assessor/rubric.md` | assessor only | Expected outcomes and per-case criteria, derived from the source acceptance table, not from candidate output. |
| `assessor/controls/` | assessor only | Hand-written artifacts the rubric must reject: a well-formed plan that drops a downstream obligation, and an ordinary brief carrying boilerplate. |
| `MANIFEST.sha256` | everyone | Content hashes that freeze everything above. |
| `qualification.md` | everyone | The manual execution path and what it still lacks. |
| `runs/<case>/` | written by the runner, read by the assessor | One `skillbench` arms directory per case, once runs exist. |
| `assessment.md`, `negative-control.md`, `consumer-flow.md` | everyone | The assessor's records. They hold could-not-check until runs and an independent assessment exist. |

`with-overlay` is the candidate arm (skills at the change under test, linking the
reference). `without-overlay` is the baseline arm (the same skills at the base commit named in
`plan.md`). Only the bundle differs between arms.

## Freeze check

```bash
cd tools/skillbench/comparisons/authoring
shasum -a 256 -c MANIFEST.sha256
```

Every line must print `OK`. A mismatch after the first scored run makes every later run
incomparable with the earlier ones (could-not-check), never a silent rubric update.

## Producing and reducing runs

Follow `qualification.md` once it records an approved profile and spend authorization. For
each case, each arm and each repetition: create a fresh empty workspace, copy only
`inputs/<case>.md` into it as `REQUEST.md`, install that arm's bundle, run the recorded
command, and save the authored file as `runs/<case>/<arm>/run-<k>/diff.patch` (a new-file
diff), with `run.json` and, when the harness reports usage, `usage.json`. The workspace never
contains this repository, so the author under test cannot read `assessor/`.

The assessor fills each `run.json` `check` from the rubric (`pass` only when every critical
criterion holds), then reduces each case:

```bash
cd tools/skillbench
go run . --arms comparisons/authoring/runs/<case> --overlay-slug authoring-<case> \
  --out comparisons/authoring/runs/<case>/report.md
```

Exit 0 means a report was written, not that the comparison passed. The per-case verdicts,
critical-criterion failures and the adoption call live in `assessment.md`.
