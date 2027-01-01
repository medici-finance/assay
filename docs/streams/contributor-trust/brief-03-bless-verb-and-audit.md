---
brief: assay:assay:contributor-trust:03
title: "`deskbless` — a structured blessing act with a machine marker, a scope, a reason and an audit row"
why: >-
  The blessing is the one act that moves an inbound item from quarantined to actionable, and
  today it is recognised by WHO wrote a comment rather than by what the comment says. So
  "thanks, I'll take a look" admits an item into automation exactly as a considered approval
  does, the record afterwards cannot say what was decided or why, and nobody can list what has
  been admitted without reading every thread. Making the act explicit costs a maintainer one
  command and turns the highest-consequence control in the inbound path into something that
  can be audited, scoped and explained.
wave: 1
depends: ["contributor-trust/02"]
unblocks: ["contributor-trust/05"]
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  This brief changes the predicate that admits untrusted inbound content into automation.
  After it, a maintainer's free-text comment no longer blesses anything and only the marked
  form does — a deliberate fail-closed narrowing, but one that silently does nothing when a
  maintainer types a blessing by hand, and silence is the worst failure shape a gate can have.
  The human is confirming exactly that trade: that the narrowing is intended, that the
  bless-then-edit voiding rule survives the change unweakened (Verify rows 4 and 5), and that
  the verb grants one item and never a standing tier.
issues: []
schema: brief-v2
authored: 2026-09-12 by a contributor-trust authoring session
sources:
  - "docs/streams/contributor-trust/spec.md §2 — the measured per-item blessing surface, including its bless-then-edit awareness."
  - "docs/streams/decisions/DR-bless-verb-audit.md — the design record this brief is authored against (PROPOSED)."
  - "deskcore/trust/identity.go — the one blessing rule, `Blessed(bodyEdited, events)`: the latest comment by the configured authority admits an item, and content that anybody untrusted adds or edits at or after it voids that. Two callers build the events it judges: `tools/desk/internal/deskkit/trust.go` (`Blessed`) and `statusgen/intake/trust.go` (`blessed`)."
  - "docs/streams/contributor-trust/brief-02-trust-tiers-and-ledger.md — the ledger this verb writes a `blessed-once` row into; the tier vocabulary is defined there, not here."
  - "freshness-checked 2026-09-12 @ e96b7f6d (origin/main) — the blessing is still recognised from authorship alone; no marker, no scope, no reason and no audit row exist."
  - "freshness-checked 2026-12-31 @ 2a715eee87 (origin/main) — still so. The two copies of the evaluator are now one shared rule with two callers; the desk tools' reads do not fetch comment bodies; nothing looks at where the ledger file lies."
design: DR-bless-verb-audit
decision-trigger: creation
decision-issue: 10516
exec-tier: strong
exec-tier-why: >-
  (c) this is the admission gate itself — an error that widens it admits untrusted content
  into automation, and an error that narrows it silently strands genuine items; and (b) the
  marker has to reach one shared rule through two callers in two modules and two forge readers,
  so a caller that is missed leaves two readers disagreeing about what is admitted.
consumers:
  - "tools/desk/cmd/deskbless/main.go: follow-up contributor-trust/03 (this brief; the new verb)"
  - "deskcore/trust/identity.go: follow-up contributor-trust/03 (this brief; the marker's text, and the one function that says whether a comment body carries it, as its first line, for a given item)"
  - "statusgen/intake/trust.go: follow-up contributor-trust/03 (this brief; a comment counts as the authority's blessing only when it is marked)"
  - "tools/desk/internal/deskkit/trust.go: follow-up contributor-trust/03 (this brief; the same for the desk tools, and `ItemTrusted`, which admits on authorship alone, goes)"
  - "tools/desk/internal/deskkit/trustfetch.go: follow-up contributor-trust/03 (this brief; the GitHub reads fetch the body of each conversation comment)"
  - "tools/desk/internal/deskkit/itembatch.go: follow-up contributor-trust/03 (this brief; its own query for many items at once fetches the body too; `scanloop` judges admission from it, and `deskread` prints it)"
  - "tools/desk/internal/deskkit/forge_github.go: follow-up contributor-trust/03 (this brief; the trust read hands the body on; `IssueContentEvents` feeds only the escalation clock of `issueboard` and needs no change)"
  - "tools/desk/internal/deskkit/forge_gitlab.go: follow-up contributor-trust/03 (this brief; the same for GitLab notes)"
  - "tools/desk/internal/deskkit/trusttier.go: follow-up contributor-trust/03 (this brief; a ledger row gains an optional `item`; how a tier is resolved stays as it is)"
  - "plugins/assay/skills/intake-desk/SKILL.md: follow-up contributor-trust/03 (this brief; its trust gate says that a comment by the authority is enough)"
  - "tools/desk/cmd/deskboard/board.go: follow-up contributor-trust/03 (this brief; its message tells the maintainer that any comment admits)"
  - "tools/desk/cmd/issueboard/board.go: follow-up contributor-trust/03 (this brief; its message tells the maintainer that any comment admits)"
  - "tools/desk/cmd/scanloop/trust.go: follow-up contributor-trust/03 (this brief; its message tells the maintainer that any comment admits)"
  - "tools/desk/cmd/scanloop/main.go: follow-up contributor-trust/03 (this brief; its help says that a comment admits)"
  - "tools/desk/cmd/deskpost/github.go: follow-up contributor-trust/03 (this brief; its message tells the maintainer that any comment admits)"
  - "tools/desk/cmd/issueboard/main.go: follow-up contributor-trust/03 (this brief; its help says that a comment admits)"
  - "tools/desk/cmd/deskpost/main.go: follow-up contributor-trust/03 (this brief; its command description says the same)"
  - "tools/desk/README.md: follow-up contributor-trust/03 (this brief; its blessing paragraph says that one comment or review admits, and the new verb gets its entry)"
  - "plugins/assay/skills/the-desk/SKILL.md: follow-up contributor-trust/03 (this brief; its trust gate says that a comment is enough)"
  - "plugins/assay/skills/worker-desk/SKILL.md: follow-up contributor-trust/03 (this brief; the same sentence)"
  - "tools/desk/internal/gitexec/gitexec.go: follow-up contributor-trust/03 (this brief; its allowlist lets `deskbless` run `git remote`)"
  - "the other commands that ask `Blessed` or `ItemTrustedEvents` (deskdispatch, deskpr, fanoutloop): out-of-scope (they call the shared rule and get the change through it; only their fixtures change)"
  - "the readers that take the authority's words as a ruling or an order (deskclose, deskmerge, deskinbox, deskdigest, statusgen/gate): out-of-scope (they read what a decision says; they admit no outside item)"
  - "statusgen/intake/trust.go lastWord and labelHold: out-of-scope (they time the authority's newest comment against a label or an earlier act; they admit no outside item)"
  - "docs/contributor-trust.md: follow-up contributor-trust/03 (this brief; the published model gains the sanctioned admission path)"
  - "CONTRIBUTING.md: follow-up contributor-trust/03 (this brief; its bullet on how an item is admitted says that a maintainer's comment admits; contributor-trust/06 wrote that bullet and is implemented)"
version: 1
files:
    - deskcore/trust/identity.go
    - deskcore/trust/identity_test.go
    - tools/desk/cmd/deskbless/main.go
    - tools/desk/cmd/deskbless/main_test.go
    - tools/desk/cmd/deskbless/testdata/
    - tools/desk/internal/deskkit/trust.go
    - tools/desk/internal/deskkit/trust_test.go
    - tools/desk/internal/deskkit/trustfetch.go
    - tools/desk/internal/deskkit/itembatch.go
    - tools/desk/internal/deskkit/forge_github.go
    - tools/desk/internal/deskkit/forge_gitlab.go
    - tools/desk/internal/deskkit/trusttier.go
    - tools/desk/internal/deskkit/trusttier_test.go
    - tools/desk/internal/deskkit/scancoupling_test.go
    - tools/desk/internal/deskkit/assertedhumans_test.go
    - tools/desk/internal/deskkit/forge_gitlab_trust_test.go
    - tools/desk/internal/deskkit/testdata/forge_gitlab_golden/
    - tools/desk/internal/deskkit/audittoolkey.go
    - tools/desk/internal/gitexec/gitexec.go
    - tools/desk/cmd/deskboard/board.go
    - tools/desk/cmd/deskboard/deskboard_test.go
    - tools/desk/cmd/deskboard/publicauthorgate_test.go
    - tools/desk/cmd/deskboard/trustedreview_test.go
    - tools/desk/cmd/deskdispatch/rolesecret_test.go
    - tools/desk/cmd/deskpost/github.go
    - tools/desk/cmd/deskpost/main.go
    - tools/desk/cmd/deskpost/humanmr_mergehold_test.go
    - tools/desk/cmd/deskpost/issuecomment_test.go
    - tools/desk/cmd/deskpost/trustgate_test.go
    - tools/desk/cmd/deskpr/relink_test.go
    - tools/desk/cmd/fanoutloop/inbox_test.go
    - tools/desk/cmd/issueboard/board.go
    - tools/desk/cmd/issueboard/main.go
    - tools/desk/cmd/issueboard/issueboard_test.go
    - tools/desk/cmd/scanloop/main.go
    - tools/desk/cmd/scanloop/trust.go
    - tools/desk/cmd/scanloop/trust_test.go
    - tools/desk/cmd/scanloop/trustahead_test.go
    - tools/desk/README.md
    - statusgen/intake/trust.go
    - statusgen/intake/scan_test.go
    - statusgen/intake/trust_test.go
    - statusgen/testdata/roster_coupling.json
    - docs/performance-entrypoints.json
    - docs/contributor-trust.md
    - CONTRIBUTING.md
    - plugins/assay/skills/intake-desk/SKILL.md
    - plugins/assay/skills/the-desk/SKILL.md
    - plugins/assay/skills/worker-desk/SKILL.md
    - .cursor/skills/intake-desk/SKILL.md
    - .cursor/skills/the-desk/SKILL.md
    - .cursor/skills/worker-desk/SKILL.md
    - .cursor/assay-managed.json
    - changelog/contributor-trust-bless.md
checks:
  - id: "1"
    class: host
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run 'Bless' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessScopedToOneItem \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0 for every test in the package with `Bless` in its name, the new ones included; named PASS of `TestBlessScopedToOneItem`, which does not exist before this brief is delivered'
  - id: "2"
    class: host
    tags: [neighbour]
    run: cd statusgen && GOWORK=off go test ./intake ./tree -run '^(TestTrust|TestUnreadIsNotTrusted|TestRosterVectors|TestBlessVectors)$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestTrust \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestUnreadIsNotTrusted \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestRosterVectors \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestBlessVectors \('}
    text: 'named PASS of four tests in statusgen. Three exist already and must go on passing: that a roster is refused when the one who may bless has no id, is a list or is an app; who may bless, by login and account id together; that a comment, an edit or a changed text after it, or at the same moment, ends a blessing; and that an issue whose history was not read is not trusted. The fourth, `TestBlessVectors`, comes with this brief: the shared vectors, marker included'
  - id: "3"
    class: host
    run: cd tools/desk && GOWORK=off go build ./cmd/deskbless && ./deskbless --dry-run --repo example-org/example --item 1 --reason 'scoped test' --fixture cmd/deskbless/testdata/authority.json; echo rc=$?
    expect:
      - {kind: stdout, op: contains, value: rc=0}
      - {kind: stdout, op: contains, value: blessed-once}
    text: output contains `rc=0`; output contains `blessed-once`
  - id: "4"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run '^TestBlessUnmarkedNotAdmitted$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessUnmarkedNotAdmitted \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestBlessUnmarkedNotAdmitted` (the narrowing: a free-text comment, or a review, by the authority admits nothing)'
  - id: "5"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run '^TestBlessThenEditVoids$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessThenEditVoids \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestBlessThenEditVoids` (the pre-existing safeguard survives the marker change)'
  - id: "6"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run '^TestBlessMarkerNonAuthority$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessMarkerNonAuthority \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestBlessMarkerNonAuthority` (a copied marker posted by anybody else admits nothing, nor does one that an edit put into a comment of the authority)'
  - id: "7"
    class: host
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run '^TestBlessScopedToOneItem$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessScopedToOneItem \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestBlessScopedToOneItem` (a marker that names one item does not admit another, on the same or on another repository)'
  - id: "8"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go build ./cmd/deskbless && ./deskbless --dry-run --repo example-org/example --item 1 --reason 'x' --fixture cmd/deskbless/testdata/not-authority.json; echo rc=$?
    expect:
      - {kind: stdout, op: contains, value: rc=5}
      - {kind: output, op: excludes, value: blessed-once}
    text: output contains `rc=5`; output does not contain `blessed-once`
  - id: "9"
    class: host
    run: cd tools/desk && GOWORK=off go build ./cmd/deskbless && ./deskbless --dry-run --repo example-org/example --item 1 --reason 'x' --fixture cmd/deskbless/testdata/unreadable-item.json; echo rc=$?
    expect:
      - {kind: stdout, op: contains, value: rc=6}
      - {kind: stdout, op: excludes, value: rc=0}
    text: output contains `rc=6`; output does not contain `rc=0`
  - id: "10"
    class: host
    tags: [flow, neighbour]
    run: (cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run '^TestTrustReaderCoupling$' -count=1 -v) && (cd statusgen && GOWORK=off go test ./intake -run '^TestBlessVectors$' -count=1 -v)
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestTrustReaderCoupling \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessVectors \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestTrustReaderCoupling` and of `TestBlessVectors` (each caller of the shared rule gives the answer that the one shared vector file expects, for every vector, marker included)'
  - id: "11"
    class: host
    tags: [dereference]
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run '^TestBlessMarkerDocMatches$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessMarkerDocMatches \('}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; named PASS of `TestBlessMarkerDocMatches` (the test reads the marker documented in `docs/contributor-trust.md` (planned) and compares it to the one the verb emits and the evaluator matches, so a documented admission path that does not admit fails)
  - id: "12"
    class: host
    run: statusgen --root . --consumers --brief assay:assay:contributor-trust:03
    expect:
      - {kind: stdout, op: excludes, value: DISPROVED}
      - {kind: stdout, op: excludes, value: 'COULD-NOT-CHECK:'}
      - {kind: stdout, op: contains, value: corroborated}
      - {kind: exit, op: ==, value: "0"}
    text: exit 0; output does not contain `DISPROVED`; output does not contain `COULD-NOT-CHECK:`; output contains `corroborated` (the fully-qualified key is required — the short `<stream>/<NN>` form answers `no brief-v1 file` and exits 2, so it can never corroborate anything)
  - id: "13"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestLedgerInPublicCheckout$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLedgerInPublicCheckout \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestLedgerInPublicCheckout` (with the ledger inside a git checkout that has a public or an `internal` repository among its remotes, the verb exits 5, posts nothing and leaves the ledger as it was; cases: directly, in a linked worktree, through a symlink, and with that repository only as a push URL, as a second URL, as another remote than `origin`, or in worktree-scope config; also when the configured table calls it private and the live read does not, and when the visibility of another remote cannot be read)'
  - id: "14"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestLedgerPlaceUnknown$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLedgerPlaceUnknown \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestLedgerPlaceUnknown` (a checkout without a remote, a remote URL that names no repository, a remote on another host with the same owner and name as a private repository, a `.git` that does not open, an empty one included, a symlink that leads nowhere, or a visibility that could not be read: exit 6, nothing posted, ledger unchanged)'
  - id: "15"
    class: host
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestLedgerPlaceAllowed$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestLedgerPlaceAllowed \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestLedgerPlaceAllowed` (the control: with the ledger outside any checkout, or in a checkout of a private repository, the same call exits 0 and writes exactly one `blessed-once` row; after a ledger that does not end in a newline, the old rows and the new one all load)'
  - id: "16"
    class: host
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestBlessKeepsStandingTier$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessKeepsStandingTier \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestBlessKeepsStandingTier` (an author who already resolves to `contributor` or `maintainer` gets the comment and the audit line, no ledger row, and resolves to the same tier afterwards)'
  - id: "17"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestFixtureNeedsDryRun$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestFixtureNeedsDryRun \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestFixtureNeedsDryRun` (`--fixture` without `--dry-run` exits 5, posts nothing and leaves the ledger as it was; a fixture file that is missing or does not parse exits 6 with a message that names the file, a different one from that for an item that cannot be read)'
  - id: "18"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./internal/deskkit/ -run '^TestBlessMarkerFirstLine$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessMarkerFirstLine \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestBlessMarkerFirstLine` (a comment by the authority admits nothing when it has the marker for the right item only in a quotation, on an unmarked continuation line of one, in inline code, in an indented block, in a code fence, in a fence inside another fence, in the middle of a line, or on a line of its own after other text; neither does a first line with a space before the marker or inline code around it, nor a comment that was read without its body; the same marker as the exact first line admits)'
  - id: "19"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestBlessAuditsEveryRun$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessAuditsEveryRun \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestBlessAuditsEveryRun` (a blessing, a dry run, a refusal and an unverifiable run each add exactly one line to the audit log, and no audit line goes to the ledger)'
  - id: "20"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestBlessSecondRun$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestBlessSecondRun \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestBlessSecondRun` (when the ledger write fails after the comment was posted, the verb exits 6 and says that the item is admitted and its row is missing; the next run posts no second comment and adds exactly one row; a third run adds nothing)'
  - id: "21"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestNoTextSaysAnyCommentAdmits$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestNoTextSaysAnyCommentAdmits \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestNoTextSaysAnyCommentAdmits` (the texts that tell a reader how to admit an item, in `deskboard`, `issueboard`, `scanloop`, `deskpost`, `tools/desk/README.md`, `CONTRIBUTING.md` and the three desk skills, name `deskbless` and no longer say that a comment admits)'
  - id: "22"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestUnreadableLedgerStops$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestUnreadableLedgerStops \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestUnreadableLedgerStops` (the author has a valid `contributor` row and one other line of the ledger is damaged: the verb exits 6, posts nothing and leaves the ledger as it was; the same when the author''s account number or the caller''s account cannot be read)'
  - id: "23"
    class: host
    tags: [mutation]
    run: cd tools/desk && GOWORK=off go test ./cmd/deskbless/ -run '^TestNothingPostedWithoutRight$' -count=1 -v
    expect:
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestNothingPostedWithoutRight \('}
      - {kind: exit, op: ==, value: "0"}
    text: 'exit 0; named PASS of `TestNothingPostedWithoutRight` (through the faked forge and without `--fixture`: no ledger path configured, and a credential whose live account is not the authority although the configured name is, each exit 5; a dry run by the authority exits 0; none of the three posts a comment or changes the ledger)'
---

# Brief 03 — The blessing verb and its audit row

## Context

files:
- `deskcore/trust/identity.go` — the shared rule. It gains the marker's text and the function that reads it.
- `tools/desk/internal/deskkit/trust.go` and `statusgen/intake/trust.go` — the two callers. Each marks a comment as the authority's blessing only when the marker is there.
- `tools/desk/internal/deskkit/trustfetch.go`, `itembatch.go`, `forge_github.go`, `forge_gitlab.go` — the
  reads behind the desk tools' caller. They fetch no comment body today. `itembatch.go` has its own
  query for many items at once. `scanloop` reads the comments of a whole queue through it
  (`tools/desk/cmd/scanloop/trustahead.go`) and judges admission from them, so without the body
  there no marker would ever count in `scanloop`. `deskread` uses it too.
- `statusgen/testdata/roster_coupling.json` — the shared vector file, extended with the marker cases; both callers are tested over it.
- `tools/desk/cmd/deskbless/main.go` (new) — the verb: post a marked blessing comment on one item, with a scope and a reason, and write the ledger row. `--dry-run` makes every check and prints. It posts nothing and leaves the ledger alone; only its audit line, marked as a dry run, is written.
- `tools/desk/cmd/deskbless/testdata/` — fixtures for each evaluator case below.
- `tools/desk/internal/deskkit/trusttier.go` — `LedgerRow` gains the optional `item`.
- `tools/desk/internal/deskkit/audittoolkey.go`, `tools/desk/README.md`,
  `docs/performance-entrypoints.json` — where a new verb is registered. The README's blessing
  paragraph also says that one comment or review admits.
- `tools/desk/cmd/deskboard/board.go`, `tools/desk/cmd/issueboard/board.go` and `main.go`,
  `tools/desk/cmd/scanloop/trust.go` and `main.go`, `tools/desk/cmd/deskpost/github.go` and `main.go` — each
  tells its reader that a comment admits. The held queue is where a maintainer looks when an item
  stays held, so these texts must name the verb. Correct the code comments beside them too.
- `tools/desk/internal/gitexec/gitexec.go` — the allowlist of git calls gets `deskbless` with `remote`.
- The twelve `_test.go` files under `tools/desk/cmd/` in the frontmatter, `assertedhumans_test.go`
  and `forge_gitlab_trust_test.go` in `deskkit`, and `statusgen/intake/scan_test.go` — their
  fixtures admit on a plain comment today. Check 2 runs the last one and is red until that file is
  edited. `statusgen/intake/trust_test.go` (planned) is new.
- `tools/desk/internal/deskkit/testdata/forge_gitlab_golden/` — the recorded GitLab queries. They
  hold the query text, so seven cases of `TestForgeGitlabGolden` turn red once the comment bodies
  are fetched. Record them again with `-update` and read the difference: only `body` may be new.
- `docs/contributor-trust.md` — the sanctioned admission path and the ledger's place, added to the published model.
- `CONTRIBUTING.md` — its bullet "How an item is admitted" says that a maintainer's comment admits.
- The skills `intake-desk`, `the-desk` and `worker-desk` under `plugins/assay/skills/` — one
  sentence of the trust gate in each. Their copies under `.cursor/skills/` are generated, and CI
  compares them: regenerate them with `deskinstall --harness cursor`, never by hand.
- `changelog/contributor-trust-bless.md` (new).

single-point-of-failure: the marker match. Behind it, two independent layers that fail for
different reasons — the authority check (the comment's author must still be the configured
blessing authority, numeric-id verified, so a marker typed by anybody else admits nothing) and
the bless-then-edit voiding rule (content added or edited after the blessing comment voids it,
whatever the marker says). A forged or copied marker therefore has to also be posted by the
authority AND survive the edit rule.

The ledger's place has its own two layers. The published model tells the operator to keep the
file outside every public tree, and the verb looks before it writes. The first fails when the
operator misreads it; the second fails when the repository or its visibility is misread, and it
then refuses.

facts:
- The blessing comment carries a fixed machine-readable marker, the scope (this item only),
  and a free-text reason. The marker is the gate's key; the rest is for the human reading the
  audit row.
- Only the marked form blesses. A free-text comment by the authority no longer admits an item.
  This is a narrowing and is the point of the brief.
- The marker, both of its readers and the verb land together, so this stays one brief. With the
  readers alone, nobody could bless; with the verb alone, a plain comment would still admit.
- The marker names the repository, the kind of item and its number. The kind is needed because on
  GitLab an issue and a merge request can share a number. `--item 1` names an issue or, on GitHub,
  also a pull request; `--item '!1'` names a merge request on GitLab. A marker for another item is
  no marker here.
- The marker counts only as the first line of the comment, character for character as the verb
  writes it: no space before or after it, and nothing removed around it. The scope and the reason
  follow on the next lines. So nobody has to read Markdown to judge it, and a marker that the
  authority quotes, fences, indents or puts in inline code admits nothing.
- Do not take `HasVerdictMarkerLine` (`tools/desk/internal/deskkit/verdictmarker.go`) as the
  model, not even with `SkipFenced`. It strips backticks around a line and it closes a fence at
  any line that starts with three backticks or tildes. So it counts a marker in inline code, in an
  indented block, in a fence shown inside another fence, and on a continuation line of a
  quotation.
- `Blessed` and the functions that turn a forge's answer into events get no repository and no
  number. So the comparison is made in each reader, where the events are built, with the
  repository, kind and number that the reader asked the forge for.
- Only a conversation comment can carry it. A pull request review by the authority blesses an
  item today and will not afterwards; it still counts as trusted content.
- A marked comment that was edited after it was posted does not bless. On GitHub, people with
  write access can edit a comment that somebody else wrote, so the author's name would no longer
  prove who put the marker there.
- An unmarked comment by the authority after a marked one leaves the blessing standing.
- `Event` in `deskcore/trust` carries no text, `ContentEvent` in `deskkit` neither, and the desk
  tools' queries ask for no comment body. `statusgen` already has the body.
- `ItemTrusted` in `tools/desk/internal/deskkit/trust.go` admits an item because the authority
  commented at all. Only its own test calls it. It goes, so that no later caller finds the old
  path.
- Every existing property of the evaluator is preserved: the author must be the configured
  blessing authority with a matching numeric id, and content added or edited after the latest
  blessing comment voids the blessing.
- A blessing writes one ledger row at tier `blessed-once`, for the item's author, with the
  author's account number. It never writes `contributor` and never writes `maintainer`; a standing
  promotion is a separate human act.
- The row goes at the end of the file and carries the item in the new optional field `item`
  (`<owner>/<repo>#<number>`, for a merge request `<group>/<project>!<number>`). The loader
  accepts a field it does not know, so older tools still read the file. `ResolveTier` takes no
  item and ignores the field: for the reader, the row says "admitted once", not "this item is
  admitted". What admits an item is the marked comment alone. No reader may take a resolved
  `blessed-once` for an admission. Today that tier selects the same review lanes as `unknown`.
- An author who already resolves to `contributor` or `maintainer` gets no ledger row. A later
  `blessed-once` row would otherwise lower that person as soon as the last matching row decides.
- `ResolveTier` returns no error. For a ledger with one damaged line it returns `unknown`, for
  everybody, and only its second value, `default-unreadable`, says so. The verb must look at that
  value, or load the ledger itself and take the loader's error. An unreadable ledger is exit 6
  before anything is posted. Taken for an unknown author, a standing contributor would be
  admitted, get a `blessed-once` row and be lowered by it later.
- The row starts on a line of its own. When the file does not end in a newline, the verb writes
  one first. Joined to the row before it, the new row would make the whole ledger unreadable.
- The caller is the live account, login and number, of the credential that posts the comment. A
  configured name says nothing about who is calling. If the account cannot be read, that is exit
  6.
- The ledger names people, so it must not lie where it can be published. Before anything is
  posted or written, the verb resolves the symlinks of the ledger file (of its directory when the
  file does not exist yet) and asks whether the result is inside a git checkout. Outside any
  checkout is fine. Inside one, every remote is judged, not only `origin`: all its fetch URLs and
  all its push URLs must name a repository that is `private` by a live read of the forge.
  - One repository with any other visibility, `internal` included: exit 5.
  - Exit 6 when there is no remote, git reports an error, a URL names no host, owner and
    repository, or a visibility cannot be read. If both apply, 5 wins.
  - The message says to move the file out of the checkout, which always works. It names no row,
    and a URL in it loses its user part first.
- Ask git itself for the URLs: `git remote`, then `git remote get-url --all <remote>` and the same
  with `--push`, through `gitexec.Run`. Only git's own answer covers `pushurl`, a second URL,
  `insteadOf`, `pushInsteadOf` and the global and worktree scopes of its configuration.
  `RemoteURLs` in `gitcore` reads the repository's own file and leaves out push URLs.
- The visibility must come from the forge on the URL's own host. `deskkit.ParseRemoteRepo` drops
  the host and `deskkit.FetchRepoVisibility` takes none, so together they can answer for a private
  repository with the same owner and name elsewhere. Compare the URL's host with the instance that
  the resolved forge speaks to; if they differ, that is exit 6. `ForgeFor` stays the only place
  that builds a forge. The configured visibility table is not enough either: it can be older than
  a repository that was made public.
- `gitcore.Toplevel` says whether a path is inside a checkout. It does not resolve symlinks, and
  it wraps `ErrNotRepository` also for a `.git` that exists but is empty or has no `HEAD`. So
  "outside any checkout" needs more than that error: no `.git` entry in the directory or above it.
  A `.git` that exists and does not open is exit 6.
- Limits: the verb looks when it writes. A ledger that is moved, copied or published by other
  means, or a repository that becomes public later, is seen at the next run at the earliest. A git
  directory kept apart from its work tree without a `.git` entry is not found. `gitexec` does not
  pass on `XDG_CONFIG_HOME`, so a global git configuration in a place set that way is not seen.
- Exits, as in `tools/desk/internal/deskkit/exitcodes.go`: 0 ok; 3 switched off by the kill
  switch; 4 rate-limited; 5 refused: the caller is not the blessing authority, no ledger path is
  configured, the ledger lies in a checkout with a repository that is not private, or `--fixture`
  came without `--dry-run`; 6 unverifiable: the item, its author's account number, the caller's
  account, the ledger or its place cannot be read, or the `--fixture` file is missing or does not
  parse.
- The comment is posted first, then the row is written. If the row cannot be written, the item is
  admitted without one: the verb says so and exits 6. A second run finds the valid marked comment,
  posts no other and adds only the row that is missing. It never adds a second row for the item.
- An audit row is appended for every invocation, including refusals and dry runs, so the record
  answers "what was admitted, by whom, when, and why" without reading threads. It goes to the desk
  tools' own audit log (`deskkit.Log`), which lies in the state directory. It never goes to the
  ledger: one line there that is not a ledger row makes the whole ledger unreadable.
- The comment stays a comment: human-legible, in the thread, visible to the contributor.

## Human decision
<!-- gate: human — decision-trigger: creation. Lifted VERBATIM into the decision issue; self-contained. -->
Inbound issues and pull requests from people the project's automation does not recognise are
held back: they are shown to a maintainer, and no automation touches them until a maintainer
admits that one item. Today, admitting happens when the designated maintainer leaves any
comment at all on the item. The tooling cannot tell the difference between a considered
approval and "thanks, I'll look at this later" — both admit. Afterwards nothing records what
was decided, why, or by what reasoning, and there is no way to list everything that has been
admitted without reading every conversation.

The proposal is to make admitting an explicit act: a command the maintainer runs, which posts
a comment containing a fixed machine-readable marker, the scope (this one item), and a short
reason. The automation would then admit an item only when it finds that marked form. Existing
safeguards stay exactly as they are — the comment must still come from the designated
maintainer's verified account, and any content added to the item after the admitting comment
still cancels the admission.

The consequence to weigh is that after this change, a maintainer who types an approval by hand
without the marker does not admit the item. The automation does nothing, and says nothing. The
item simply stays held. A review by the maintainer on a pull request, which admits today, stops
admitting too. Items that were admitted by a plain comment or a review before the change go back
to being held until the command is run on them.

Options:
1. **Only the marked form admits (recommended)** — one command becomes the sanctioned way to
   admit, and the act carries a scope, a reason and an audit trail. The failure mode is
   "nothing happened", which is the safe direction: a held item is visible on the held queue
   and a maintainer re-runs the command. Consequence accepted: the muscle memory of "just
   comment" stops working, and the published contribution guidance has to say how admission
   now happens.
2. **Accept both the marked form and any comment by the maintainer** — nothing breaks and no
   habit changes. Consequence: the ambiguity the change exists to remove is preserved, so a
   casual remark still admits an item into automation and the audit trail is only as complete
   as the maintainer's discipline.
3. **Use a label instead of a comment as the admitting token** — quick to apply from the web
   interface. Consequence: a label carries no reason and no author in what a reader sees, and
   the cancel-on-later-edit rule has nothing to compare a label against, so that safeguard is
   lost.
4. **Change nothing** — the status quo, with its ambiguity and no audit trail.

Default if no answer: none — blocks until answered; this changes what admits untrusted content
into automation.

## Ground rules
- NEVER git push / trigger workflows / run mutating kubectl. Leave commits per the task
  instructions only.
- Stop at `implemented` — you do not set verified/done.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Do not weaken or remove either existing safeguard (authority identity, cancel-on-later-edit)
  to make a check pass. If greening requires it, stop and escalate.

## Task

This Task holds only for option 1 of the decision in #10516. For any other answer, stop and report
NEEDS_CONTEXT. Do not start before #10371 is merged: it decides which of several ledger rows counts.

0. Read the sites named under `facts:` on current main first. If how a tier is resolved from
   several rows has changed, keep the outcome of check 16 and report the difference.
1. Put the marker and the function that reads it into `deskcore/trust`, have both callers use it,
   and fetch the comment bodies for the desk tools on GitHub and GitLab. Remove `ItemTrusted`.
   Extend the shared vector file in the same change, so a divergence fails a test rather than a
   review. The marker counts only as the exact first line of the comment. A read that brought no
   body counts as unmarked.
2. Check the ledger's place, as `facts:` says, in the verb: every remote, fetch and push URLs,
   each asked of the forge on its own host. It runs before the comment is posted and also under
   `--dry-run`.
3. `deskbless`: validate that the live account behind the credential is the blessing authority,
   load the ledger and stop when it cannot be read, post the comment with the marker as its first
   line and then the scope and the reason, write the `blessed-once` ledger row unless the author
   already stands higher, append the audit row. Kill switch first, one audit line per invocation,
   the exits listed under `facts:`, fail closed. A second run completes a half-finished blessing
   and repeats nothing.
4. Fixtures and tests: marked comment by the authority admits; marked comment by anybody else does
   not; unmarked comment by the authority does not; a marked blessing followed by an edit to the
   item does not; a marked blessing on a different item does not admit this one; a marker that
   came in by an edit does not; a marker that is not the exact first line does not, in each form
   that check 18 names; a comment read without its body does not. Put all of these forms into the
   shared vector file, so that both callers are held to them. For the ledger's place: a public
   checkout, an `internal` one, a linked worktree, a symlink into one, a public push URL, a public
   second URL, a public remote beside a private `origin`, a public URL in worktree-scope config, a
   host other than the forge's with the same owner and name, a checkout without a remote, a broken
   `.git`, one without `HEAD`, an unreadable visibility, that one beside a public remote, a
   repository that the configured table calls private and the live read public, a private
   checkout, and no checkout. For the run itself: a ledger with a standing contributor and one
   damaged line, a ledger without a final newline, an account number that cannot be read (the
   author's, and the caller's), no ledger path, a dry run without `--fixture`, a ledger write that
   fails, the second run after it, and the audit line of a refusal. Build the checkouts in a
   temporary directory and fake the forge; no test reads the network. Keep the tests' own git calls
   in there too. `FixtureEnv` and `IsolateGit` in `tools/desk/internal/regression/fixtureenv.go`
   take away the inherited `GIT_*` variables and nothing else, so the tests do three more things
   themselves, after that call: set `HOME` to a directory made for the test, set
   `GIT_CONFIG_NOSYSTEM=1` and remove `XDG_CONFIG_HOME`, so that no git configuration of the host
   counts, `insteadOf` rules included. One remote URL carries a user part, which must not be
   printed. A `--fixture` file supplies everything that the verb would read elsewhere: the
   configured blessing authority, the caller, the item, the ledger's path and the visibility of
   each remote's repository. Checks 3, 8 and 9 then give the same answer on every host. A fixture
   file that is missing or does not parse is exit 6 with a message of its own that names the
   file, never the message for an item that cannot be read; `TestFixtureNeedsDryRun` holds the
   two messages apart. `--fixture` without `--dry-run` is refused with exit 5, so no made-up
   answer can lead to a real comment or row.
5. Add the sanctioned admission path and the rule about the ledger's place to the published model,
   and add the changelog fragment. That model says today that the structured act writes a
   `blessed-once` or `contributor` row; correct it to `blessed-once` only. Correct every text that
   says a comment admits: the messages and help of the four commands, the blessing paragraph in
   `tools/desk/README.md`, the bullet on admission in `CONTRIBUTING.md` and the trust gates of the
   three desk skills. Each names `deskbless`. Then regenerate the copies under `.cursor/skills/`.

## Verify (executable — no prose-only DoD items)

Pre-mortem to detection map. "The marker form lands but the old free-text path is left in as a
fallback, so nothing actually narrows" is caught by row 4. "Adding the marker check accidentally
short-circuits the cancel-on-later-edit rule" is caught by row 5. "A contributor copies the marker
text into their own comment and admits their own item" is caught by rows 6 and 8. "The marker
matches too loosely and a blessing on one item admits a neighbouring one" is caught by row 7. "One
of the two callers gains the marker and the other does not, so the board and the desk disagree
about what is admitted" is caught by rows 2 and 10. "Somebody edits the marker into a comment of
the authority" is caught by row 6. "The operator points the ledger into a public checkout and a
judgement about a person gets published" is caught by row 13, also when only a push URL or a
second remote is public. "The place cannot be determined, or another host answers for it, and the
verb writes anyway" is caught by row 14. "The place check refuses everything, so nobody can bless"
is caught by row 15. "A blessing lowers somebody who already had a standing grant" is caught by
row 16. "A made-up fixture leads to a real comment or row" is caught by row 17. "The authority
shows a marker to say that it does not work, and the comment admits" is caught by row 18, in every
form of showing it. "A refusal leaves no trace" is caught by row 19. "A blessing stops half-way,
and the next run posts twice or never writes the row" is caught by row 20. "One damaged line in
the ledger makes a standing contributor look unknown, and the blessing lowers them" is caught by
row 22. "The new row is joined to the last one and the whole ledger stops loading" is caught by
row 15. "A configured name passes for the caller, or a dry run posts" is caught by row 23. "The
held queue still tells the maintainer to leave a comment" is caught by row 21. "A later reader
takes the tier `blessed-once` for an admission of the item": no row, because no such reader exists
yet; the review of each brief that wires a tier looks for it. The rows that name a test expect
that test's own PASS line: `go test -run` with a name that matches nothing also ends in `PASS`. "A
maintainer types an approval by hand and the item silently stays held" — no row; this is the
accepted consequence of the narrowing, mitigated by the held queue's visibility and by the
published guidance, and it is what the human gate is confirming.

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

## Review
Gate: human (from frontmatter). Reviewer records verdict + date in the stream README table.
Human gate is MANDATORY when any risk answer is yes.
