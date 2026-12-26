# Brief template (brief-v2)

Copy the fenced block below into `docs/streams/<stream>/brief-<NN>-<slug>.md` and fill
every field. A brief is a **self-contained scope-and-DoD contract**: one agent must be
able to execute it without reading the rest of the plan. Fill every frontmatter field —
an empty `sources: []` or a missing `risk:` answer is a gap a reviewer bounces, not a
shortcut. The `<cell>` and `<repo>` segments of the `brief:` id come from
`docs/streams/graph-repos.yaml` (schema `graph-repos-v1`), the alias registry — the
repo segment is a registry ALIAS, never `<owner>/<name>`. See `brief-rules.md` for the
reason behind each rule.

```markdown
---
brief: <cell>:<repo>:<stream>:<NN>  # hierarchical typed ID, ALWAYS the full form in the file itself;
                                    # cell + repo alias from docs/streams/graph-repos.yaml, stream + NN
                                    # must match the file path and the stream README table row. NEVER a
                                    # prose name. References elsewhere (depends/unblocks/gates.on, the
                                    # `Brief:` PR trailer) also accept the elided forms `<stream>:<NN>`
                                    # and `<repo>:<stream>:<NN>` — each omitted prefix means "same as
                                    # the declaring brief". The brief-v1 `<stream>/<NN>` form is accepted
                                    # on READ for the migration window and rewritten by the migration;
                                    # v2 lint PROBLEMs it in a v2 file.
id: <uuid>                          # minted ONCE at authoring, never reused — the stable key a fact log
                                    # or an executor can reference across renames and re-homes. RESERVED
                                    # (optional under brief-v2; --lint validates shape only) — but mint
                                    # it: a uuid added later is a uuid with no history.
supersedes: []                      # object lineage: the briefs this one splits or re-baselines.
                                    # RESERVED, optional; --lint validates shape only.
version: 1                          # this brief's own revision. Bump on EVERY edit to the task or the checks
                                    # after first dispatch (re-baselines bump it).
title: <one line>
wave: <int>                         # 0 = no dependencies; N = depends only on briefs in waves < N.
depends: []                         # typed IDs only: ["<stream>:<NN>", ...] (elided or fuller forms).
                                    # NEVER prose arrows ("after the X brief").
unblocks: []                        # typed IDs this brief enables. The inverse of another brief's depends.
effort: S | M | L                   # scheduling + execution tier. S may run inline; M/L plan-then-dispatch to cheap implementers.
gate: model | human                 # DERIVED, not chosen: any risk answer `yes` => human; all four `no` => model.
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}   # record all four answers; the gate is their conclusion.
issues: []                          # tracker IDs this brief closes (optional).
files: []                           # REQUIRED. What the work may change: files, folders (ending in /) or patterns.
                                    # Whether the brief touches a risk path is read from here.
checks:                             # REQUIRED. What shows that the work is done; see "The checks" below.
  - id: "1"                         # its results are filed under this name: never reuse or renumber one
    class: ci                       # ci | host | service | cluster | model | human
    run: <literal command a non-implementer can run>
    expect:                         # all of them must hold; nothing in `text` decides anything
      - {kind: exit, op: "==", value: "0"}
      - {kind: output, op: contains, value: "<literal>"}
    text: <for people: what this check shows>
schema: brief-v2                    # required on every brief in a v2 tree — an old pinned statusgen
                                    # REFUSES a v2 tree instead of silently ignoring it (fail-closed).
blocked-by: env                     # OPTIONAL, and `env` is the ONLY accepted value (anything else fails --lint).
                                    # Says the blocker is infrastructure/environment — not an agent, not a human
                                    # decision. The Awaiting board files the brief under `Environment-blocked`
                                    # (owner: operator) and the desk's count stops including it (docs/board.md).
                                    # Omit it unless that is literally true:
                                    # the field's whole job is to keep the desk from re-triaging what it cannot move.
gates: []                           # RESERVED, OPTIONAL-but-KNOWN (brief-v2): behavioural/ordering edges —
                                    # parsed, type-checked, lint-validated, NOT yet gating (gating behaviour
                                    # is the graph stream's). Every entry is a MAPPING; `type` and `reason`
                                    # are required, because the point of the field is the machine-attached why:
                                    #   - on: <stream>/<NN>            # any ref from the grammar below
                                    #     type: behavioural-gate | ordering-gate | human-gate | external-env
                                    #     reason: "<the why, machine-attached>"
feathers: []                        # RESERVED, OPTIONAL-but-KNOWN (brief-v2): cross-repo/stream edges —
                                    # same reserved treatment as gates:. A scalar entry defaults to
                                    # type build-dep with no reason; a mapping carries the why:
                                    #   - ref: <repo-alias>:<stream>/<NN>
                                    #     type: build-dep | external-env | ordering-gate
                                    #     reason: "<the why>"
                                    # Ref grammar for on:/ref: (docs/dependency-graph-design.md §3.3):
                                    #   <stream>/<NN>                        in-repo brief (existing form)
                                    #   <repo-alias>:<stream>/<NN>           cross-repo brief
                                    #   <repo-alias>#<NNN>                   cross-repo issue
                                    #   #<NNN>                               in-repo issue
                                    #   <cell>:<repo-alias>:<stream>/<NN>    cross-cell brief (reserved)
                                    # Each omitted prefix segment means "same as the declaring brief";
                                    # aliases resolve through docs/streams/graph-repos.yaml.
authored: <YYYY-MM-DD> by <who/session>
sources: []                         # provenance: scoping doc / finding IDs / intake IDs this derives from. Empty => untraceable.
# parallel-streams: []              # OPTIONAL — declares this brief's work splits into concurrent SHARDS, each scoped to
#                                   # file globs: [{name: engine, files: ["statusgen/**"]}, {name: docs, files: ["docs/**"]}].
#                                   # Absent (the default, and every brief on file today) = ONE worker per brief, unchanged.
#                                   # Presence is a REQUEST: `statusgen shardcheck --brief <path> --root .` decides, and its
#                                   # exit 1 (a named collision) and exit 2 (something it could not analyse) BOTH mean run
#                                   # serially. When to write it, and which collision classes the check does and does not
#                                   # cover, is the author-brief skill's "Intra-brief splits" section — one source, not two.
# consumers: []                     # OPTIONAL — required only when this brief changes a SHARED VALUE (brief-rules.md rule 9).
#                                   # Each item: "<path-or-component>: fixed-here | follow-up <stream>/<NN> | out-of-scope (<why>)".
#                                   # Every entry is CORROBORATED against the branch diff by `statusgen --consumers`, which exits 1
#                                   # on a claim the diff contradicts — so add a check that runs it, and put the part
#                                   # no diff can settle (out-of-scope judgements, out-of-repo paths) in a check of class human or model.
#                                   # A site naming a SET (glob/braces) claims the whole set; a directory site matches its contents;
#                                   # entries unchanged since the merge-base belong to the branch that wrote them and read UNCHECKED.
# Deliberately NO `status:` key — a frontmatter status would be a cache of GitHub state committed
# to git, and a cache is what the phantom rows were; the state is DERIVED from the records
# (brief-rules.md rule 30), never asserted. There is no sidecar status file either, same reason.
---

# Brief <NN> — <title>

## Context
facts: <the 3-5 project facts required to execute — key: value, no narrative>
design-fit:                         # REQUIRED on every NEW brief (spec/brief-v1.md §4.1); legacy briefs are not back-filled.
  owner: statusgen/evaluation/eligibility.go   # example — the ONE module that owns the meaning this brief touches, or n/a
  contract: S-eligibility           # example — that meaning's row id in docs/contracts.md §"Semantic owners", or `none — <why>`
  retires: []                       # mechanisms/refusals/flags/tests this brief removes; [] is an answer
  weight: verbs 0, flags 0, refusals 0, rule-text lines 0   # signed delta per ratcheted dimension
  why-add: n/a                      # REQUIRED when any delta is positive: why it cannot live in the owner,
                                    # and what removal was considered instead; n/a otherwise
# Retiring a control at a trust boundary names the layer still refusing the same threat, with a
# check proving it with the retired layer absent (spec/brief-v1.md §4.1, design-fit rule 2).
# If this brief changes a SHARED VALUE (a party/identity, env-var name, config key, a
# field's meaning, a wire/JSON format, a default — anything another component reads),
# fill the consumers: frontmatter field above — grep for every reader and route each one.
# An unlisted consumer is a stranded assumption; an unrouted one is a claim nothing checks.
# If this brief is itself dispatch-shaped (it dispatches work to another agent/worker),
# state its authority envelope (repos/paths/tools/budget it grants, a subset of its own)
# and its declared exclusions (what was deliberately left out of scope) — one line each
# (brief-rules.md rules 22-24).

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task
<what to build/change — explicit steps. A brief is a contract, not a step-by-step plan;
keep it to scope + intent, not a keystroke script.>
```

## The checks

A brief has no `## Verify`, `## Evidence` or `## Review` section. Its checks are in the frontmatter,
and every run, review and approval is a small file that statusgen writes under
`docs/streams/<stream>/records/`. Nobody types a result, a date or a runner into a brief. A brief
that still has these tables is read as it is until its repository is converted
(`statusgen migrate records-v1`).

**`class` says who answers a check, or where it must run.** Prefer `ci`.

| Class | Meaning |
|---|---|
| `ci` | The checkout is enough: no network, no other tool than the ones the image has. Unit tests, a lint over the tree, a signature check. |
| `host`, `host:<name>` in `env` | The verifier's own machine: a real queue, a key, a tool on `PATH`. |
| `service` | A named instance that is not production, described in `## Context`. `env: service:<name>:<NAME>,<NAME>` also names the variables it hands over. Names match `DEVENV_[A-Z0-9_]+` or `ASSAY_TEST_[A-Z0-9_]+`, and nothing else gets through (never `ASSAY_TEST_DOCKER_*`); pass each one on in `run`: `PGHOST="$DEVENV_PGHOST" psql …`. See containers/secrets.md §4.5. |
| `cluster` | A live cluster, by the pod runner. |
| `model` | A model reads the code and answers the question in `target`, with a place in the code. |
| `human` | A person answers the question in `target`, on the sign-off card. |

**`expect` decides.** Each entry compares one thing: `kind` is `exit`, `stdout`, `stderr`, `output`,
`lines`, `jsonpath`, `digest` or `compare`; `op` is `==`, `>=`, `<=`, `contains`, `excludes` or
`regex`. `{kind: exit, op: unknown, value: "2"}` names an exit code by which the command says that it could
not look; that is neither a pass nor a failure. `text` is for people and never decides a result.

**More keys.** `tags` says what kind of proof it is (`mutation`, `flow`, `dereference`, `neighbour`,
`risk-bearing`), or the shell when it is not bash (`shell:cmd`, `shell:pwsh`): Windows syntax such as
`findstr /c:"…" a\b.md` needs one from the first draft, and the shell is never guessed. `repos` lists
repositories it reads beside this one, and `in` the one it starts in. `needs` lists what the runner
must grant (`forge`, `cluster`, `database`, `containers`, `network`). `timeout` allows more time than usual.

**A long command goes into a script** that the reviewer of the brief approves with it, such as
`docs/streams/<stream>/verify.d/brief-NN/check-K.sh`, executable, exit 0 for a pass.

**Which checks a brief needs:**

- For prose the checks only show that something is there: a file, a section, a word. Say so. Quality is
  the review's business. A grep that is sold as proof of quality is no proof.
- A document that claims facts (a setup guide, an analysis, a spec) needs at least one check that
  can fail on a well-written wrong claim: fetch the link and look at what it serves, run the documented
  command and compare its real output, look the ID up in the system it names. Tag it `dereference`.
  Triggering evidence: a table of grep rows passed 8 of 8 on a guide that was wrong in 4 places.
- A brief that changes a shared value needs a check of the whole flow that depends on it (`flow`),
  and one that runs `statusgen --root . --consumers --brief <stream>/<NN> --delivery
  "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"`, with the exact counts in `expect`.
  The runner supplies both variables. See brief-rules.md rule 9.
- A brief that adds a check or a guard needs one that breaks the guarded thing and sees it go red
  (`mutation`, brief-rules.md rule 16).
- A brief that touches a shared lister, flag or query needs one that uses its neighbour (`neighbour`,
  rule 17).

After the delivery a changed check needs the approval of somebody else (`docs/protected-paths.md`), and it runs again:
`statusgen check-change <stream>/<NN> --reason <id>="<why>"`.

## Notes on filling it in

- **`brief`/`depends`/`unblocks` are typed IDs** so a rename or renumber does not silently
  break a reference and a script can follow the graph. The file's own `brief:` is always
  the full four-segment form; references may elide leading segments (each omitted prefix
  means "same as the declaring brief").
- **`version` is the brief's own revision counter**, not the schema's: `schema` names the
  contract the file is written against, `version` counts edits to the task and the checks
  after first dispatch. A run counts for the check as it was worded then, so a changed check
  has to run again.
- **`id`/`supersedes`/`gates`/`feathers` are RESERVED keys**: parsed, type-checked, and
  lint-validated under brief-v2, but nothing gates on them yet — that behaviour is the
  graph stream's (see `docs/dependency-graph-design.md`). Reserve cheap now over
  retrofit expensive later; do mint `id` at authoring.
- **The lifecycle cell is never a frontmatter field** — the board derives it from
  the records (brief-rules.md rule 30); see the note at the foot of the template block.
- **`wave`** is derivable from `depends` (max dependency wave + 1) — keep them consistent.
- **`gate` is a conclusion, not an opinion**: compute it from the four `risk` answers.
- **`sources`** must name at least one origin (scoping doc, finding `F-NN`, intake `I-NN`),
  or no one can tell why the work exists or whether it is still needed.
- **A check must be runnable by someone who did not do the work** — one with no
  literal command and no expected exit or output is a hope, not a check.
- **The authoring act has its own rules**: `mistake-proofing.md`'s B1-B10 bind
  alongside `brief-rules.md`. Two to run before dispatch — the pre-mortem mapped to
  checks (**B5**) and the negative control that confirms these checks go red on a
  wrong-but-plausible deliverable (**B6**).
