---
brief: assay:assay:desk-tools:67
title: Pin the verdict transcriber's trust anchors in a committed file
why: >-
  The verdict transcriber lands verified rows on main from a signed verdict issue. It decides
  whom to believe from three values it reads out of the repository's Actions configuration: the
  blessing login, the verifier role binding and the verifier public key. Anyone who can write
  that configuration can change all three in one step, and nothing in the tree or in review
  shows the change. A committed file on main that the transcriber reads first, plus a check
  that fails closed when the Actions copy differs, puts a reviewed change in front of every
  edit to those values. The environment read stays as the fallback for installations that have
  no file.
wave: 1
depends: []
unblocks: []
effort: M
gate: human
decision-issue: 9641
ruling: "https://github.com/medici-finance/assay/issues/9641#issuecomment-8133134257"
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
gate-why: >-
  It changes where a trust control reads its anchors from. Today the transcriber believes
  whatever the Actions variables hold. After this brief it believes the committed file when one
  exists, and refuses when the two differ. That moves who can change the anchors from "anyone
  with write access to Actions configuration" to "a merged pull request", and it adds a second
  source that can disagree with the first. The recorded ruling settles the file's path and
  shape, where the equality check runs, and what stays outside the pin. At the sign-off the human
  confirms that the values in the delivered file are the ones the Actions variables hold.
decision-trigger: creation
issues: [2354]
outcome: none
schema: brief-v2
version: 3
authored: 2026-11-22 by a worker-desk authoring session (design proposal; no ruling recorded yet)
sources:
  - "medici-finance/assay#2354 (the issue this brief answers: pin the transcriber's trust anchors in a committed file with a CI equality check; its trusted commenter asked for this gate: human brief)"
  - "desk-tools/30 (records the accepted residual: the anchors are exactly as protected as write access to Actions configuration, and names this pin as the unauthored follow-up)"
  - "statusgen/transcribeverdict.go (verdictResolvePubkey, verdictVerifierIdentity, transcribeVerdictEnactmentGate) and statusgen/rosterconfig.go (scanReadRawConfig), read at 63e1f4e6a8"
  - "freshness-checked 2026-11-22 @ 63e1f4e6a8 (origin/main)"
  - "medici-finance/assay#9641 (the owner's ruling of 2026-12-27 on revision 2; the three review points of 2026-12-30: the merge-lane exclusion had no step or check, the named code had moved, and a reader of the key was not listed; the worker's questions of 2026-12-31)"
  - "medici-finance/assay#9814 (the owner rule for the file's path, filed separately as the ruling asks)"
  - "revision 3, 2026-12-31, by an intake-desk session: carries the ruling into task, checks and consumers against the code as it is now"
  - "freshness-checked 2026-12-31 @ 2a715eee87 (origin/main): no pinned file and no reader of one exists"
exec-tier: strong
exec-tier-why: "It changes the input of a trust control, must fail closed on every missing, malformed or disagreeing anchor, and the file read, the equality check and the fallback must agree on one normal form."
domain: complicated
consumers:
  - "statusgen/intake: follow-up desk-tools/67 (this brief; the lane takes its three anchors from the pinned file when there is one, and refuses on a disagreement)"
  - "statusgen/cli/intake.go: follow-up desk-tools/67 (this brief; the command loads the file, checks --pubkey against it and prints the source of each anchor)"
  - "docs/contracts.md: follow-up desk-tools/67 (this brief; a short section on the file, its precedence and the fallback, and a rule-register row for each new refusal)"
  - "docs/adopting-assay.md: follow-up desk-tools/67 (this brief; the paragraph on the key for signed verdicts says what the file adds)"
  - "./.assay-surfaces: follow-up desk-tools/67 (this brief; the file's path becomes a core surface, so a change to it needs a security review and the label-driven merge lanes skip it)"
  - "tools/desk/internal/deskkit/autolane.go: follow-up desk-tools/67 (this brief; the auto-approve lane never admits a change to the file)"
  - "fleet/internal/brief/protected.go: follow-up desk-tools/67 (this brief; the fleet service never reads a change to the file as low risk)"
  - "statusgen/tree/config.go: out-of-scope (the roster reader stays as it is and is only called; a read at tree load would let a pull request supply the anchors its own checks are judged by)"
  - "statusgen/gate/statement.go: out-of-scope (the gate that re-reads a recorded verdict keeps the configured key and binding, for the same reason; the residual is named in the brief)"
  - "the other commands that read the blessing login or the verifier binding (statusgen/gate/checks.go, statusgen/gate/signed.go, statusgen/gate/unsettled.go, statusgen/obligations/obligations.go, statusgen/tree/risk.go): out-of-scope (the ruling pins the anchors for the transcriber and a CI job only)"
  - "statusgen/evaluation/witness_json.go: out-of-scope (the witness record binds a verdict's outcome, not the transcriber's anchors)"
  - "tools/desk/internal/deskkit/rosterconfig.go: out-of-scope (the desk tools have a roster reader of their own and do not run the transcriber; the same holds for the other readers of these settings, `deskverdict verify`, the deskd priority roster and the assay-inbox script)"
  - "the workflows that pass the three variables: out-of-scope (they keep passing the Actions copy, which is what the comparison needs)"
  - "the other roster entries (trusted logins, the remaining bot slugs): out-of-scope (they stay as Actions configuration, the residual this brief does not claim to close)"
files:
    - .assay-trust-anchors
    - .assay-surfaces
    - statusgen/anchors/
    - statusgen/intake/
    - statusgen/cli/intake.go
    - statusgen/cli/anchors_test.go
    - tools/desk/internal/deskkit/autolane.go
    - tools/desk/internal/deskkit/autolane_test.go
    - fleet/internal/brief/protected.go
    - fleet/internal/brief/notlow_test.go
    - ci/staged-workflows/trust-anchors.yml
    - ci/staged-workflows/README.md
    - ci/staged-workflows/declared-changes.json
    - docs/contracts.md
    - docs/adopting-assay.md
    - changelog/desk-tools-67-trust-anchors.md
    - docs/streams/desk-tools/brief-67-pin-the-verdict-transcriber-s-trust-anchors-in-a-committed-file.md
checks:
  - id: "1"
    class: ci
    tags: [flow, risk-bearing]
    run: cd statusgen && GOWORK=off go test ./anchors ./intake ./cli -run '^TestAnchors' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsFileWins \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsEnvFallback \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsDisagree \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsMalformed \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsUnsetCopy \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsKeyForms \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsNotRegular \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsCommitted \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsInLane \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsFlagDisagree \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsSourceLine \('}
    text: risk-bearing; the file is the source when present and the configuration when it is absent, a differing configured copy or `--pubkey` refuses and names the anchor, an unset or equal copy does not, one key as PEM and as base64 of PEM compares equal, a malformed file and anything but a regular file refuse, this repository's own file parses, the lane judges a verdict by the file's values, and the report names the source. Red at the delivery base (no such package)
  - id: "2"
    class: ci
    tags: [neighbour, risk-bearing]
    run: cd statusgen && GOWORK=off go test ./intake ./tree ./cli -run '^(TestVerdict|TestSettingsOfTheRoster|TestRosterVectors|TestEvidenceVerdict|TestASignedVerdictVerifies)$' -count=1 -v
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestVerdict \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestSettingsOfTheRoster \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestRosterVectors \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestEvidenceVerdict \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestASignedVerdictVerifies \('}
    text: The existing tests of the transcriber, the roster and the verdicts pass unchanged beside the new reader, so a repository with no pinned file behaves as before
  - id: "3"
    class: ci
    tags: [mutation, risk-bearing]
    run: 'T=$(mktemp -d) && (cd tools/desk && go build -o "$T/muhar" ./cmd/muhar) && cd statusgen && "$T/muhar" -spec anchors/mutations.json -j 4 > "$T/out" 2>&1; rc=$?; L=$(tail -1 "$T/out"); echo "$L"; [ $rc -eq 0 ] && grep -F -e ''positive control CAUGHT'' "$T/out" && [ "$L" = ''Totals: 7 caught, 0 NOT CAUGHT, 0 could-not-mutate.'' ]'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: risk-bearing; the seven mutants (file ignored, disagreement skipped, configured copy preferred over the file, key forms compared as text, flag skipped, a file that is not regular accepted, the lane reading the configured verifier) and the positive control are caught, so each fail-closed rule has a test that fires. Red at the delivery base (no spec)
  - id: "4"
    class: ci
    tags: [dereference, risk-bearing]
    run: 'f=.assay-trust-anchors && c=$(git show "HEAD:$f") && echo "kind=$(git ls-tree HEAD -- "$f" | cut -d" " -f1,2)" && for a in ASSAY_BLESS_LOGIN ASSAY_VERIFIER_PUBKEY ASSAY_TRUSTED_BOT_SLUGS; do echo "$a=$(printf ''%s\n'' "$c" | grep -c -e "^$a=")"; done && echo "verifier-only=$(printf ''%s\n'' "$c" | grep -c -E -e ''^ASSAY_TRUSTED_BOT_SLUGS=verifier=[^,:]+:[0-9]+$'')" && echo "private-keys=$(printf ''%s\n'' "$c" | grep -c -e "PRIVATE KEY")"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: kind=100644 blob}
      - {kind: lines, op: contains, value: ASSAY_BLESS_LOGIN=1}
      - {kind: lines, op: contains, value: ASSAY_VERIFIER_PUBKEY=1}
      - {kind: lines, op: contains, value: ASSAY_TRUSTED_BOT_SLUGS=1}
      - {kind: lines, op: contains, value: verifier-only=1}
      - {kind: lines, op: contains, value: private-keys=0}
    text: risk-bearing; the committed file is a regular file, carries each of the three anchors exactly once, binds only the verifier role and shows no private-key marker. That its key parses is `TestAnchorsCommitted` in row 1. Red at the delivery base (no such file)
  - id: "5"
    class: host
    tags: [flow, dereference, risk-bearing]
    run: 'p=docs/streams/desk-tools/brief-67-pin-the-verdict-transcriber-s-trust-anchors-in-a-committed-file.md; echo "follow-ups=$(grep -c -e ''[:] follow-up '' "$p")"; o=$(statusgen --root . --consumers --brief desk-tools/67 --delivery "${ASSAY_DELIVERY_SHA:?no delivery yet}" --base "${ASSAY_DELIVERY_BASE_SHA:?no delivery yet}" 2>&1); printf ''%s\n'' "$o" | grep ''^summary: '''
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: follow-ups=0}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, 7 unchecked,'}
    text: The summary reads `0 disproved, 7 unchecked`. The seven unchecked entries are the `out-of-scope` consumers, which the tool leaves to the reviewer; every other consumer is in the change that delivers this brief. Before the delivery the consumers still read follow-up
  - id: "6"
    class: ci
    tags: [flow, risk-bearing]
    run: (cd tools/desk && GOWORK=off go test ./internal/deskkit -run '^TestAutoLaneAnchorsPath$' -count=1 -v) && (cd fleet && GOWORK=off go test ./internal/brief -run '^TestAnchorsNotLow$' -count=1 -v) && echo "surfaces=$(grep -cxF '.assay-trust-anchors' .assay-surfaces)"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAutoLaneAnchorsPath \('}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestAnchorsNotLow \('}
      - {kind: lines, op: contains, value: surfaces=1}
    text: risk-bearing; each of the three places that decide whether a change can merge without a person names the file's path, so the auto-approve lane, the fleet service and the core-surface label all leave a change to it to a person. Red at the delivery base (no such tests, no such line)
---

# Brief 67 — Pin the verdict transcriber's trust anchors in a committed file

## Dependencies
- No typed edge. The transcriber, the roster reader and the gate all exist on main.
- desk-tools/30 recorded the residual this brief narrows and named the pin as the follow-up.
  It does not need to change.
- #9814 asks for an owner rule on the file's path. It is a repository setting, so it is not part
  of this work, but it must be live no later than the merge that delivers the file.

## Context

files (read at 2a715eee87, 2026-12-31; cite by expression, the lines are a convenience):
- `statusgen/cli/intake.go` — `transcribe` (`:201`), the `--pubkey` flag, `c.signOff(t, "R-6")`
- `statusgen/intake/verdict.go` — `Transcribe` (`:52`), `Verdicts`, `publicKey` (`:168`); `statusgen/intake/trust.go` — `configured` (`:25`), `Armed` (`:165`)
- `statusgen/tree/config.go` — `ReadConfig(env)` (`:350`), `parseConfig` (`:106`)
- `statusgen/gate/statement.go` — `VerifierKey` (`:21`), `PublicKey(raw)` (`:52`)
- `.assay-surfaces`, `tools/desk/internal/deskkit/autolane.go` (`autoLaneNeverAdmitGlobs`), `fleet/internal/brief/protected.go` (`steers`) — what keeps a path away from a merge without a person
- `.github/workflows/pin-consistency.yml` — the shape of the CI job; `ci/staged-workflows/README.md` and `ci/staged-workflows/declared-changes.json` — how a new workflow is staged
- **add** — `statusgen/anchors/anchors.go` (planned), `statusgen/anchors/anchors_test.go` (planned), `statusgen/anchors/mutations.json` (planned), `statusgen/cli/anchors_test.go` (planned)
- **add** — `.assay-trust-anchors` (planned), `ci/staged-workflows/trust-anchors.yml` (planned), `changelog/desk-tools-67-trust-anchors.md` (planned)

facts:
- In GitHub Actions the roster comes from the process environment only; elsewhere it comes from
  the roster file under the home directory (`readConfig`, `statusgen/tree/config.go:32`). Nothing
  in the tree is consulted. Every command loads it this way.
- The transcriber takes three anchors from that roster:
  1. the blessing login, `ASSAY_BLESS_LOGIN` → `Config.Bless`, which `Armed` compares with the
     author of the R-6 sign-off (`statusgen/intake/trust.go:177`) and which `configured` requires;
  2. the verifier binding, the `verifier=` entry of `ASSAY_TRUSTED_BOT_SLUGS` →
     `Config.Bots["verifier"]`, whom every verdict's author must be (`statusgen/intake/verdict.go:70`);
  3. the verifier public key, `ASSAY_VERIFIER_PUBKEY`. `transcribe` takes the environment value,
     else the roster's, and a `--pubkey` file replaces both without a comparison.
- `gate.PublicKey` accepts the key as PEM or as base64 of PEM. `tree.ReadConfig` takes an explicit
  list of variables, so the same parser that reads the roster can read the file's two other values.
- All three values are as protected as write access to the repository's Actions configuration, and
  one change there moves all three together. A signature check and an author check that rest on the
  same configuration are two checks on one point, not two layers (desk-tools/30 records this).
- The transcriber already reads a committed file from the tree it runs on: the enactment gate reads
  `docs/streams/issue-flow/rulings.md`.
- A read from disk follows a symlink (`os.ReadFile`, `statusgen/tree/source.go:71`). A listing of
  the commit shows the entry's mode, so a link or an executable can be refused.
- `trust.ParseDotenv` lets a later duplicate win and skips a malformed line. It does not fit a file
  in which both must refuse.
- The workflow that runs the transcriber is not in this repository, so the comparison has to be a
  property of the transcriber. A CI job here is an extra signal.
- `--lint` and the other gate commands also run in a pull request's own CI, on the pull request's
  own tree. If they took anchors from that tree, a pull request could supply the anchors it is
  judged by. They keep the configured roster.
- `evidence-automerge.yml` needs no change here. The staged version's `evidence` kind takes only new
  record files, and its `versions` kind takes only a head equal to a rebuild from the signed
  release. `TestAnchorsCommitted` (planned) also runs on every pull request. `deskautolane` merges
  nothing in this release, but the list it will use lives in `autolane.go` and does not name the
  path. The fleet service does not read `.assay-surfaces`; it has its own list.
- The worker App may not write under `.github/workflows/`. A new workflow is staged under
  `ci/staged-workflows/` and a maintainer moves it.
- Single point of failure: the review of the pull request that changes the file. The owner rule of
  #9814, the core-surface label with its security review, and the three lane exclusions stand
  before it. The Actions copy stands beside it: it is held in another system by other permissions,
  and a file that differs from it stops the lane.

layering: a new package `statusgen/anchors` (planned) holds one reader and one pure comparison. Git
is read at its edge; the comparison takes values and returns values or a refusal, so tasks 1 to 3
are tested without a repository (row 1). It imports `statusgen/tree` and `statusgen/gate`, and only
`statusgen/cli` and `statusgen/intake` import it, so there is no cycle.

design-fit:
  owner: statusgen/anchors (planned) is the one module that knows the pinned file; `statusgen/tree` still owns the roster and `statusgen/gate` the key's form
  contract: S-identity (reading a roster value stays with `deskcore/trust`; this brief changes only where the transcriber takes three of the values from). S-decision-acceptance is not touched
  retires: [the unchecked replacement of the key by `--pubkey` where a file exists]
  weight: "verbs 0, flags 0, refusals 4 (malformed file, not a regular file, disagreement, flag disagreement), one committed file, one package, one staged workflow"
  why-add: "The roster reader cannot hold it: every command calls that reader, and some run on a pull request's own tree. Dropping the Actions copy instead was considered and ruled out, because an installation without a file must keep working."

## Human decision

The verdict transcriber decides whom to believe from three values kept in the repository's
Actions settings: the login that may sign off the lane, the App that may sign verdicts, and that
App's public key. Whoever can edit those settings can change all three at once, and the change
does not appear in the tree or in any review.

The owner answered this question on 2026-12-27, for revision 2 of the work: a committed file named
.assay-trust-anchors in the top folder of the repository, one KEY=value line per value, is the
source. The Actions copy is checked against it, and an installation without the file keeps working
from the settings. The check runs in the transcriber and in a CI job. The owner rule for the file is
filed separately. Automated merge lanes must exclude the file. Only the three values are pinned.

Revision 3 carries that answer out and changes none of it. It is asked again because an answer
counts for one revision. What revision 3 makes explicit:
- Only the transcriber and the CI job use the file. The other commands also run on a pull request's
  own files, so they keep using the settings. Otherwise a pull request could bring its own values.
- The three lists that decide whether a change can merge without a person each name the file.
- The CI job is a signal, because a pull request can change the code that it runs. The check that
  binds is the one in the transcriber.
- To change a value, change the settings first. The transcriber then stops until the change to the
  file has merged.

Options:
1. **Confirm the answer for revision 3** — the recommendation. The work can start.
2. **Make every command use the file** — wider protection. It needs a design that reads the file
   from the main branch and never from a pull request, so the work goes back to be written again.
3. **Send it back** — say what is wrong. Nothing is built.

Default if no answer: none — blocks until answered.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- Fail closed. A file that exists but cannot be read or parsed refuses. A file that the configured
  copy contradicts refuses. A read that failed is a refusal, never "there is no file".
- The file is read from the commit checked out in the tree the transcriber lands onto, never from a
  pull-request head, an issue body or a verdict. Its path is fixed; no flag or variable moves it.
- A refusal names the anchor and never prints a value from either source: the log can be public.
- The pinned values are public: a login, a bot slug with its numeric id, and a public key. Take them
  from the configured roster on the host where the work runs. Run the repository's leak sweep over
  the file before the push. A hit is NEEDS_CONTEXT, never an exception to the sweep.
- Do not change `statusgen/tree/config.go` or any command other than the transcriber.
- The signature check, the author check, the enactment gate's other clauses, the network-off
  re-execution of checks and the write bounds are not touched. The existing tests stay as they are.

## Task
1. Add the package `statusgen/anchors` (planned). `Load(root)` (planned) lists `.assay-trust-anchors`
   (planned) in the commit checked out at `root`. An empty listing that succeeded means that there is
   no file. Any mode but `100644` refuses, which covers a symlink and a directory. It then reads the
   blob and parses it strictly:
   - `KEY=value` lines; blank lines and lines that start with `#` are allowed;
   - exactly the keys `ASSAY_BLESS_LOGIN`, `ASSAY_VERIFIER_PUBKEY` and `ASSAY_TRUSTED_BOT_SLUGS`,
     each exactly once. An unknown key, a repeated key or any other line refuses;
   - the key is base64 of PEM on one line, read with `gate.PublicKey`;
   - `ASSAY_TRUSTED_BOT_SLUGS` holds one entry, `verifier=<slug>:<id>`, and nothing else. It and the
     login are read with `tree.ReadConfig` over an explicit list, so both sources share one parser.
2. Add `Resolve(pinned, configured)` (planned). Without a file it returns the configured values, each
   with the source `environment`. With a file it returns the file's values with the source `file`.
3. With a file, every configured copy that is set must equal it, or `Resolve` refuses and names the
   anchor. Compare the login without regard to case and with its id, the bot as slug and id, and the
   key as the parsed key, not as text. The key has two configured copies, the environment value and
   the roster's; each one that is set is compared. A copy that is set and cannot be parsed refuses.
   A copy that is not set is no disagreement.
4. In `transcribe`, load the file and hand it to `intake.Transcribe` in a new field of `Verdicts`
   that is nil when there is no file. In the lane, resolve the three anchors before `configured` is
   asked, and use the resolved values for the sign-off comparison, the verdict's author and the
   signature. The transcriber reads none of the three anywhere else. The rest of the roster still
   has to be configured: a file with no trusted logins beside it refuses as today.
5. With a file, the key in `--pubkey` must equal the pinned key, or the transcriber refuses. Without
   a file the flag works as today.
6. Print the source of each anchor in the transcriber's report: `anchors: blessing=file
   verifier=file pubkey=file`, or `anchors: environment (no pinned file)`.
7. Commit this repository's `.assay-trust-anchors` (planned). In the pull request, ask the owner to
   confirm that its values are the ones in the Actions variables, which no worker or reviewer App can
   read. Another repository that the transcriber lands onto pins its own file in its own change.
8. Keep the file out of every merge without a person:
   - `.assay-surfaces`: the line `.assay-trust-anchors`, with a comment that says why;
   - `autoLaneNeverAdmitGlobs` in `tools/desk/internal/deskkit/autolane.go`: `.assay-trust-anchors`
     and `**/.assay-trust-anchors`, a line in its comment, and the test `TestAutoLaneAnchorsPath`
     (planned);
   - `steers` in `fleet/internal/brief/protected.go`: the path beside `.assay-surfaces`, and the
     test `TestAnchorsNotLow` (planned). The test puts the anchors file in the brief's own file list,
     so that `NotLow` cannot answer for another reason.
9. Stage the CI job as `ci/staged-workflows/trust-anchors.yml` (planned) in the shape of
   `pin-consistency.yml`, triggered on the pinned file, `statusgen/anchors/` (planned), the
   transcriber's sources and the workflow itself. It runs the `TestAnchors` tests with `-count=1` and
   passes the three `ASSAY_*` values from `vars`. `TestAnchorsCommitted` (planned) fails when this
   repository's file is missing or malformed, or differs from a value that is set, and says so in its
   log when a value is not set. Add the entry to `ci/staged-workflows/README.md` and to
   `ci/staged-workflows/declared-changes.json` with the mode `pending`. A maintainer moves it.
10. Document the file in `docs/contracts.md`: its form, which source wins, the fallback, the order of
    a change (Actions copy first, then the file; the transcriber refuses in between), and that only
    the transcriber uses it. Add a trust-boundary row to the rule register for each of the four
    refusals, with the test that shows it. Extend the paragraph "The key for signed verdicts" in
    `docs/adopting-assay.md`. Add one changelog fragment.
11. Change this brief's consumer routings to the delivering change's, as `--consumers` requires.

## Why this does not weaken the gate
- No check is removed. The signature check, the author check and the enactment gate keep their
  clauses.
- Where there is no file, the lane reads exactly what it reads today. Nothing that refuses today
  passes, and nothing that passes today refuses, until an installation adds a file.
- With a file, the transcriber proceeds only when every configured copy that is set agrees with it.
  A stale Actions copy stops the lane. It never lets a different value through.
- What is given up is narrow: an installation that adds a file can no longer change an anchor in
  Actions settings alone. That is the point of the pin.
- What stays residual, and is said so:
  - whoever can merge a change to the file, and the host that runs the transcriber;
  - the other roster entries;
  - the gates that read a recorded verdict again. They use the configured key and binding. The
    transcriber has compared a copy that is set in its own environment with the file, but a change to
    the Actions copy after that is seen only at the transcriber's next run or by the CI job. Where the
    key is not set at all, those gates answer "could not check".

## Verify (executable — no prose-only DoD items)
The checks are in the frontmatter. Every one is risk-bearing. Rows 1, 3, 4 and 6 are red at the
delivery base, where the named tests, the mutation spec, the file and the path entries do not exist.
The verifier records them with `verifyrun --fail-first` against the parent of the delivering merge.

## Threat model and detection

| Failure mode | Caught by |
|---|---|
| The committed file is ignored and the configured copy wins | row 1 (`TestAnchorsFileWins` (planned)); row 3 (file-ignored mutant, configured-copy-preferred mutant) |
| The reader is right, but the lane still judges by the configured verifier or login | row 1 (`TestAnchorsInLane` (planned)); row 3 (lane mutant) |
| A differing configured copy is trusted instead of refused | row 1 (`TestAnchorsDisagree` (planned)); row 3 (disagreement-skipped mutant) |
| Only one of the key's two configured copies is compared | row 1 (`TestAnchorsDisagree` (planned) covers each copy) |
| A copy that is not set stops the lane | row 1 (`TestAnchorsUnsetCopy` (planned)) |
| A malformed file, a repeated key or a failed read counts as "no file" and the lane falls back | row 1 (`TestAnchorsMalformed` (planned)) |
| A symlink at the path points the read elsewhere | row 1 (`TestAnchorsNotRegular` (planned)); row 3 (not-regular mutant); row 4 (`kind=100644 blob`) |
| The same key in two encodings reads as a disagreement, or two keys read as equal | row 1 (`TestAnchorsKeyForms` (planned)); row 3 (text-compare mutant) |
| A `--pubkey` file overrides the pinned key | row 1 (`TestAnchorsFlagDisagree` (planned)); row 3 (flag-skipped mutant) |
| A run that fell back to the configuration does not say so | row 1 (`TestAnchorsSourceLine` (planned)) |
| A repository with no file behaves differently from today | row 1 (`TestAnchorsEnvFallback` (planned)); row 2 (the existing suites pass unchanged) |
| The committed file is removed, and the lane goes back to the configuration | row 1 (`TestAnchorsCommitted` (planned) fails when this repository's file is missing; `build-test` runs it on every pull request, so no skip condition may cover it) |
| The file carries a secret or a further role | row 4 (no private-key marker, only the verifier binding) |
| A lane merges a change to the file without a person | row 6 (all three lists name the path) |
| A consumer is left out of the delivery | row 5 (every routed consumer is in the delivering diff) |
| The file's values are well-formed but wrong | row 1 compares only copies that are set. Review-only until the CI job is live: the owner confirms the values on the pull request, and a wrong value makes the transcriber refuse wherever a copy is set |
| The staged CI job is never moved | No row; a maintainer's act, listed as `pending`. The transcriber's own check does not depend on it |
| Someone who should not changes the file | No row; it is the boundary this brief moves. The review of that change, the owner rule of #9814 and row 6's exclusions are the control |
| The other roster entries are changed in Actions settings | No row; they are out of scope and stay the residual desk-tools/30 recorded |

**RISK-VALUE:** none of the four risk answers is yes; the brief is `gate: human` because it
changes where a trust control reads its anchors from.

## Evidence
<!-- Independent verifier appends exact commands, outputs, source/run identity, date and runner. This authoring PR claims no future implementation test executed. -->

## Review
Gate: human. The question was answered on 2026-12-27 for revision 2 (the comment under `ruling:`).
This is revision 3, and an answer counts for the revision it names, so the work starts only once
the owner has answered for revision 3. The implementation pull request cites that answer with
`design:` and needs a `Security-Review: pass` at its head before any ready flip, because it changes
a trust control's input.
