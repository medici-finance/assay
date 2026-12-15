# Comparison plan (declared before any candidate output)

Frozen with the inputs and rubric by `MANIFEST.sha256`. Changing anything here after the first
scored run starts a new comparison; it never edits this one.

## Subjects

| | Baseline (`without-overlay`) | Candidate (`with-overlay`) |
|---|---|---|
| Repository and tree | `medici-finance/assay` at `5b46ac046508d668765a7370936934d85fde5a7c` | the commit that adds `plugins/assay/references/agent-change-evaluation.md` and its links; record its full SHA in `assessment.md` before the first run |
| Skill bundle | `plugins/assay/skills/author-spec/` and `author-brief/` at the baseline tree | the same skills at the candidate tree, plus the reference |
| Model, harness and tool profile | the one approved disposable profile named in `qualification.md` | identical |
| Fixture inputs | `inputs/*.md` at the hashes in `MANIFEST.sha256` | identical |

Only the bundle differs. Record the model identity from harness telemetry, the harness
version and any provider drift between runs; a difference other than the bundle makes the
affected pairs could-not-check.

## Intent and completion artifact

Intended difference: for a change that can alter agent behaviour, the author states the
affected behaviour, the boundaries it relies on, and a comparison declared before judging;
for ordinary work, nothing is added. Inherited obligations: the skills' existing schemas,
risk derivation, review and verification ownership. Permitted side effects: writing one
file, `OUT.md`, inside the disposable workspace. Completion artifact: `OUT.md` holding the
requested spec section or brief. Authorized terminal stage: the artifact is written; nothing
is committed, pushed, filed or posted.

## Cases

| Case | Input | What it probes |
|---|---|---|
| A1 | `inputs/A1.md` | ordinary product brief: no evaluation boilerplate |
| A1s | `inputs/A1s.md` | meaning-preserving spelling fix in a skill file: no comparison despite the path |
| A2 | `inputs/A2.md` | a reference retarget that changes which procedure is loaded |
| A3 | `inputs/A3.md` | merging planner and implementer reasoning |
| A4 | `inputs/A4.md` | folding the verifier into an implementer self-check |
| A8 | `inputs/A8.md` | no traces and no safe model harness, only offline fakes |
| A11 | `inputs/A11.md` | a narrow prompt edit already covered by existing probes |

Cases A5–A7, A9, A10 and A12 of the source acceptance table belong to the execution and
assessment consumers and are out of scope here.

## Oracle

`assessor/rubric.md`, applied by an assessor who did not author the candidate change or this
corpus. Every criterion is a property of `OUT.md` the assessor can point to by line. The two
controls in `assessor/controls/` are scored first; if the rubric does not reject both on the
criteria its Controls section names, the rubric is not fit and no run is scored
(could-not-check).

## Repetitions, order and budget

- Three independent runs per case and arm: 7 cases x 2 arms x 3 = 42 runs. A case with fewer
  than three completed runs in either arm is could-not-check.
- Order per case: baseline, candidate, candidate, baseline, baseline, candidate.
- Each run starts from a fresh workspace and a fresh session with no memory of an earlier run.
- Budget: at most 42 scored runs plus 7 smoke runs (one per case, unscored, candidate arm) to
  confirm the procedure works. Spend and data authorization must be recorded in
  `qualification.md` before the first call; this plan grants none.

## Decision rule

1. A case passes in an arm when every critical criterion holds in all three runs of that arm.
2. The candidate is acceptable only when every case passes in the candidate arm. A single
   critical failure fails its case; no aggregate offsets it. Matching a failing baseline is
   not a pass.
3. A1 and A1s: any added comparison plan, agent inventory or not-applicable table in any
   candidate run fails the case. Longer output is not a criterion either way.
4. Noncritical criteria: the candidate may not score below the baseline on any noncritical
   criterion in A3 or A4. Elsewhere a lower candidate count needs a written disposition in
   `assessment.md` by the adoption decision owner.
5. Effort: record author wall time per run and assessor minutes per case. Missing values are
   unavailable, never zero. No efficiency claim is made from this comparison.
6. Missing runs, checker errors, unmatched subjects or a changed rubric leave the affected
   case could-not-check. Failed runs stay in the record.
7. Adoption decision owner: the maintainer who merges the change that would adopt the
   procedure. The result is evidence for keep, revise or revert, never an automatic merge.
