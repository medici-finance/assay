---
brief: assay:assay:composability:03
title: Desired-state record and the reconcile engine behind deskmigrate / upgrade-assay
why: >-
  Install order and upgrade steps are hand-written lists today, and the only installed-state
  record is a version pin. With manifests (00) and reverses (02) the install can be derived:
  a record of entries says what should be installed, the reconcile engine diffs it against the ledger
  and applies the least disruptive operation per changed field, and an upgrade is an edit to a
  version. Cycles and ordering mistakes become lint failures before anything runs.
wave: 2
depends: ["composability/00", "composability/02"]
unblocks: ["composability/05", "cell-api/07"]
effort: L
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-08 by composability authoring session
sources:
  - "docs/streams/composability/component-model.md §7 (desired-state record; per-field reconcile table; end state a function of the final record alone), §11 (umbrella = a group entry)"
  - "arXiv 2608.25512 §5.2.1 Declarative Configuration (entry fields id/url/isolate/intercept/config/disabled; per-field least-disruptive dispatch; Theorem 80: the quiescent state depends on the final configuration only, whatever the order)"
  - "docs/distribution.md and docs/streams/distribution — the umbrella version, .assay-versions, deskversion, deskmigrate, upgrade-assay as they stand"
  - "composability/02 — the ledger the reconcile engine reads and the reverses it replays on rebuild"
consumers:
  - ".assay-versions: fixed-here (becomes a derived view of .assay/config.yaml for the pinned-binary channel; deskversion reads the record first and falls back to the pin)"
  - "plugins/assay/skills/upgrade-assay/SKILL.md: fixed-here (drives the reconcile engine; dry-run shows the per-entry operations)"
  - "plugins/assay/skills/install/SKILL.md: fixed-here (install = write the record, then reconcile; the hand-ordered primitive list becomes the derived order)"
  - "tools/desk/cmd/deskversion: fixed-here (reads `umbrella` from the record)"
  - "tools/desk/cmd/deskmigrate: fixed-here (becomes the reconcile engine driver; existing migrations run as pre-reconcile steps)"
  - "docs/adopting-assay.md: follow-up composability/05"
version: 1
id: 0805e599-cd9f-4825-9a60-f305190b5e63
files:
    - .assay/config.yaml
    - tools/desk/cmd/deskmigrate/
    - tools/desk/cmd/deskversion/
    - plugins/assay/skills/upgrade-assay/SKILL.md
    - plugins/assay/skills/install/SKILL.md
    - docs/distribution.md
checks:
  - id: "1"
    class: host
    run: deskmanifest lint --root <fixture>
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: with a valid `.assay/config.yaml` (planned)
  - id: "2"
    class: host
    run: cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/deskmigrate/ -run '^TestPlanMatchingRecordHasNoOperations$'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPlanMatchingRecordHasNoOperations \('}
    text: |-
      on a fixture whose record matches its ledger
      exit 0; prints `no operations`
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: on a fixture whose record matches its ledger, `deskmigrate plan` exits 0 and prints `no operations`'
  - id: "3"
    class: host
    run: cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/deskmigrate/ -run '^TestPlanVersionChangeRebuildsEntry$'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPlanVersionChangeRebuildsEntry \('}
    text: |-
      edit one entry's `version`; `deskmigrate plan`
      exactly one `rebuild` operation for that entry, preceded by none and followed by its dependents' re-activation lines
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: after one entry''s `version` changes, `deskmigrate plan` exits 0 and prints exactly one `rebuild` operation, for that entry, with nothing before it and its dependents'' re-activation lines after it'
  - id: "4"
    class: host
    run: cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/deskmigrate/ -run '^TestPlanInterceptChangeUpdatesInPlace$'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPlanInterceptChangeUpdatesInPlace \('}
    text: |-
      edit one entry's `intercept`; `deskmigrate plan`
      one `update-in-place`; no rebuild
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: after one entry''s `intercept` changes, `deskmigrate plan` exits 0 and prints one `update-in-place` and no rebuild'
  - id: "5"
    class: host
    run: cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/deskmigrate/ -run '^TestApplyDisabledLeavesNoInsideResidue$'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestApplyDisabledLeavesNoInsideResidue \('}
    text: |-
      set `disabled: true` on one entry; `deskmigrate apply`; then `tar df` against the pre-install snapshot for that component's inside paths
      empty diff for that component; other entries untouched
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: with `disabled: true` on one entry, `deskmigrate apply` leaves that component''s inside paths byte-identical to the pre-install snapshot and leaves the other entries untouched'
  - id: "6"
    class: host
    run: cd tools/desk && go test -run TestReconcileOrderIndependent ./cmd/deskmigrate/...
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      order-independence:
      (ten shuffles, identical hash + ledger)
  - id: "7"
    class: host
    run: cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/deskmigrate/ -run '^TestPlanReportsDependencyCycle$'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestPlanReportsDependencyCycle \('}
    text: |-
      mutation: introduce a dependency cycle between two fixture entries;
      reports the cycle; no apply possible; restore
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: with a dependency cycle between two entries of the fixture, `deskmigrate plan` exits 1 and names the cycle with both entries, and `deskmigrate apply` changes nothing'
  - id: "8"
    class: host
    run: (T=$(mktemp -d) && trap 'rm -rf "$T"' 0 && mkdir -p "$T/tree" "$T/home/.config/assay" && cp examples/adopter-scaffold/.assay-versions "$T/tree/" && printf 'ASSAY_BLESS_LOGIN=example-operator:1\nASSAY_TRUSTED_LOGINS=example-operator:1\nASSAY_ALLOWED_REPOS=example/tracking:private\n' > "$T/home/.config/assay/roster.env" && chmod 600 "$T/home/.config/assay/roster.env" && go -C tools/desk build -o "$T/deskmigrate" ./cmd/deskmigrate || { echo 'setup failed'; exit 9; }; HOME="$T/home" "$T/deskmigrate" plan --root "$T/tree" 2>&1)
    expect:
      - {kind: exit, op: ==, value: "2"}
      - {kind: stdout, op: contains, value: 'could-not-check: no .assay/config.yaml — commit the record above, then re-run'}
      - {kind: stdout, op: contains, value: assay-config-v1}
      - {kind: stdout, op: regex, value: '(?m)^umbrella: v?[0-9]'}
    text: |-
      pre-record tree (only `.assay-versions`): `deskmigrate plan`
      prints a synthesised record and `could-not-check: no .assay/config.yaml — commit the record above, then re-run`
    unmatched:
      - That the synthesised record is a correct one for the pin (every entry and version).
  - id: 9a
    class: host
    run: cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/deskversion/ -run '^TestDeskversion_ReadsRecordUmbrella$'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskversion_ReadsRecordUmbrella \('}
    text: '`deskversion` on a tree with a record prints the record''s `umbrella`'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: a new test the brief must deliver; the record and the pin must name different versions, so that printing the pin would fail'
  - id: 9b
    class: host
    run: (T=$(mktemp -d) && trap 'rm -rf "$T"' 0 && mkdir -p "$T/home/.config/assay" && printf 'ASSAY_BLESS_LOGIN=example-operator:1\nASSAY_TRUSTED_LOGINS=example-operator:1\nASSAY_ALLOWED_REPOS=example/tracking:private\n' > "$T/home/.config/assay/roster.env" && chmod 600 "$T/home/.config/assay/roster.env" && cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/deskversion/ -run '^(TestDeskversion_Known|TestDeskversion_Inconsistent|TestDeskversion_NoUmbrellaPin)$' && GOWORK=off go build -o "$T/deskversion" ./cmd/deskversion && HOME="$T/home" "$T/deskversion" --root internal/deskkit/testdata/marker-known)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskversion_Known \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskversion_Inconsistent \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDeskversion_NoUmbrellaPin \('}
      - {kind: lines, op: contains, value: 'umbrella: v0.11.0'}
    text: on a tree without a record it prints the pin (unchanged behaviour)
    unmatched:
      - That these existing tests were not edited; the reviewer reads the diff.
  - id: 10a
    class: host
    run: cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/upgrade-assay/ -run '^TestDryRunShowsEntryOperations$'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestDryRunShowsEntryOperations \('}
    text: '`upgrade-assay --dry-run` on the fixture shows per-entry operations and release notes and changes nothing'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: a new test the brief must deliver; it must assert an operation line per changed entry, the release notes, and an unchanged tree'
  - id: 10b
    class: model
    target: 'neighbour: the `upgrade-assay` skill body, followed on the fixture with `--dry-run`'
    text: 'What to look at: Follow the rewritten skill body on a throwaway fixture. Pass: it shows per-entry operations and the release notes, and the tree is byte-identical afterwards.'
  - id: 11a
    class: host
    run: cd tools/desk && GOWORK=off go test -count=1 -v ./cmd/deskmigrate/ -run '^TestInstallThenPlanHasNoOperations$'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestInstallThenPlanHasNoOperations \('}
    text: 'flow: write the record from a scenario, `deskmigrate apply`, then `deskmigrate plan` prints `no operations`'
    unmatched:
      - 'What the test itself contains, which its PASS line does not show: a new test the brief must deliver; it must start from an empty fixture tree, really apply, and compare the plan output with `no operations`'
  - id: 11b
    class: model
    target: 'flow: fixture install by following the rewritten `install` body, then `deskmigrate plan`'
    text: 'What to look at: Follow the rewritten install body on a throwaway fixture repository, then run `deskmigrate plan` there. Pass: exit 0 and `no operations`.'
  - id: "12"
    class: host
    run: cd tools/desk && go test ./cmd/deskmigrate/... ./cmd/deskversion/... ./cmd/deskmanifest/...
    expect:
      - {kind: exit, op: ==, value: "0"}
---

# Brief 03 — Desired-state record and the reconcile engine behind deskmigrate / upgrade-assay

## Context

files:
- **create the schema and a reference** `.assay/config.yaml` (planned) (`schema: assay-config-v1`, `umbrella`, `entries[]` with `id`, `component`, `version`, `config`, `intercept`, `disabled`) — documented in `component-model.md` §7, checked by `deskmanifest lint`.
- **edit** `tools/desk/cmd/deskmigrate/` — becomes the reconcile engine driver: `deskmigrate plan` (diff record vs ledger + tree, print operations) and `deskmigrate apply` (run them). Existing migrations run as pre-reconcile steps keyed on the `umbrella` change.
- **edit** `tools/desk/cmd/deskversion/` — read `umbrella` from the record; fall back to `.assay-versions` when no record exists (pre-record adopters).
- **edit** `plugins/assay/skills/upgrade-assay/SKILL.md` — an upgrade is: bump `umbrella` and the entry versions it pins, `deskmigrate plan`, show release notes, `deskmigrate apply`.
- **edit** `plugins/assay/skills/install/SKILL.md` — install is: write the record from the chosen scenario, then `deskmigrate apply`; the primitive order is derived from manifests.
- **edit** `docs/distribution.md` — the record is the source of truth; `.assay-versions` is a derived view.

facts:
- **Per-field dispatch** (`component-model.md` §7): `component`/`version` → reverse old, apply
  new; `intercept` → in place, no reverse; `config` → hand to the component; `disabled` → replay
  reverses / re-apply; entry added/removed → apply/reverse. Nothing else is a valid operation.
- **The end state is a function of the record alone.** Two different orders of the same
  operations MUST leave the same tree and ledger; the test suite checks this with a randomised
  order over a fixture.
- **Dependency order is derived from `inject`**: a component's apply runs after its required
  providers'; reverses run in the opposite order. No hand-written order survives this brief.
- **Pre-record adopters** have `.assay-versions` and no `.assay/config.yaml` (planned); the first
  `deskmigrate plan` on such a tree synthesises a record from the pin and the manifests present,
  prints it, and asks for it to be committed before applying anything.
- **Outside steps still go through 02's compensation rules**: a rebuild whose reverse is
  `list-for-human` stops the plan at that step and prints the checklist; `apply` never skips
  past a listed item.

## Ground rules

- CLI built on the desktools-v2 Cobra/Viper foundation (desktools-v2 cli-contract.md §7): every new command, verb or launcher this brief adds uses that shared foundation (added 2026-10-18).
- Do not `git push`, trigger workflows, or run mutating infrastructure commands unless
  explicitly instructed. The deliverable is a draft PR opened by the desk verbs.
- Stop at `implemented`. Do not set `verified` or `done`.
- `deskmigrate apply` runs only against a throwaway fixture repo during implementation and
  verification.
- If an existing migration cannot be expressed as a pre-reconcile step, keep it as-is and raise
  `NEEDS_CONTEXT` naming it; do not drop a migration to make the model fit.

## Task

1. Define the record schema; extend `deskmanifest lint` to validate it (unknown component,
   version not in range of dependents, duplicate id, `intercept` keys not in the component's
   `intercept:` list).
2. Implement `deskmigrate plan`: load record, manifests, ledger; compute the per-entry
   operation from the changed fields; order by derived dependencies; print.
3. Implement `deskmigrate apply`: run the plan; stop at any `list-for-human` compensation; write
   ledger lines as 02 specifies; exit three-state.
4. Synthesise a record for pre-record trees; make `deskversion` read the record.
5. Rewrite the `upgrade-assay` and `install` skill bodies to drive the reconcile engine; keep the
   human gates those skills already carry.
6. Order-independence test: fixture record with five entries; apply the same operation set in
   ten shuffled orders; assert identical tree hash and ledger.

## Verify


## Evidence

Pending — the implementer records its run here on reaching `implemented`; an independent
runner records a second run on merged main before `verified`. Evidence MUST name the fixture
repo path.

## Review

gate: model — pending.
