# verifyrun service evidence as span lines

Status: **draft spec. Design only, no code.** This PR changes no statusgen, desk-tools,
image, lint, Evidence or permission behaviour, and it decomposes nothing into briefs.

The driver asked for a spec of the `Service-Image:` and `Service-Teardown:` option as the
better long-term home for service evidence. This option is the one the
[disposable-PostgreSQL design](https://github.com/medici-finance/assay/pull/8273)
(draft) lists under D4 and set aside for the first slice. It does not reopen that ruling.
The first slice still records service evidence in witness cells. This spec describes
what replaces the cell note afterwards. Whether the lane waits for this spec is an open
decision for the driver (O1).

Sources and pin. Every `file:line` below is at public main
`e1f766e3573c235264b2d190874ac7d4c18b980c`, read 2026-12-03. The #8273 design is cited at
its draft head `d7d968dcb608f1010096df7ab25ac0d5a7e24267`. It is a proposal, not shipped
behaviour.

Controlling rulings on #8271. I read each one myself. They are listed one per line:

https://github.com/medici-finance/assay/issues/8271#issuecomment-7386971660

https://github.com/medici-finance/assay/issues/8271#issuecomment-7387005341

https://github.com/medici-finance/assay/issues/8271#issuecomment-7387099239

https://github.com/medici-finance/assay/issues/8271#issuecomment-7387134448

In order, they say:

- **D1.** The `ASSAY_TEST_` prefix is carved out of the scrub. Inherited and generated
  values are both unscrubbed.
- **D2 = A.** A generated per-row database credential is allowed. It is in the redaction
  set and destroyed at teardown.
- **D3 = A.** The server runs in the row's namespace, in the witness Job lane only. The host
  lane stays could-not-check.
- **D4 = A.** For the first slice, evidence goes in the existing witness cells, with no
  span-lines change.

## Outcome

For every admitted row whose Verify Env names `service:<name>`, a tool can read three
facts from the landed Evidence block without parsing free text:

1. the image digest the service ran from;
2. the teardown result, `ok` or `failed`;
3. for each `ASSAY_TEST_*` variable the row received, its origin: `inherited` or
   `generated` (D1). The name and origin only, never the value.

These facts sit inside the admission bracket's span. The bracket's witness digest
therefore covers them, and an edit after the close step is a `mismatch`, as for every other
span line today. Success can be observed in two ways. `--bracket-digest` reports the new
line counts. `--credit` refuses a tagged row whose service evidence is missing,
inconsistent or unsafe.

Out of scope:

- the PostgreSQL lane itself (#8273);
- any service kind other than the D3 in-namespace server;
- the host lane, which stays could-not-check under D3;
- the outcome-record schema (see O3);
- rewriting any landed Evidence.

## What exists today

- **Format owner.** The bracket format is owned by `statusgen/containerbracket.go`. The
  three-step design is described at 25-67. The line prefixes are defined at 69-74.
- **Writer.** The container step writes its trailer in a fixed order through
  `containerWitnessLines` (550-560): `Tree-Digest:`, `Container-Image:`, an optional
  `Module-Cache:`, then `Verification-Attestation:`.
- **Other trailer lines.**
  - The host lane may write `Npm-Staging:` directly above the attestation
    (`statusgen/verifieradmission.go:44-68`, `statusgen/verifyrun.go:3262-3269`).
  - The close step adds an optional `Kubernetes-Observation:` and the `Admission-Bracket:`
    line (`statusgen/containerbracket.go:970-976`).
- **Positional reader.** `findContainerBlock` (802-889) reads the trailer by position. It
  takes the Tree-Digest line at `n-3`, or at `n-4` when `Module-Cache:` sits at `n-2`
  (834-852). It refuses any other shape. The close step (`runCloseBracket`, 932, calling
  it at 951) and the flip binding (`statusgen/verifyflip.go:541-553`) both depend on it.
- **Span digest.** The span runs from the nearest witness header to the line before the
  bracket. Runner cells are normalised (`witnessSpanDigest`, 1113-1166). Every non-blank
  line in the span is in the digest, so a new trailer line is bound with no digest change.
- **Line counting.** `spanLineCounts` (1356-1369) counts only Tree-Digest,
  Container-Image and attestation lines, and silently ignores any other line.
  `spanOwnLines` (1346-1352) requires exactly one of each. `bracketCheck.String`
  (1195-1199) prints `span-lines=tree-digest:<n>,container-image:<n>,attestation:<n>`.
- **Published contract.** The documented contract for this output is `docs/brief-rules.md`
  rule 45 (722 onward, the `--bracket-digest` clause around 810-820) and the usage text at
  `statusgen/verifyrun.go:2346-2356`.
- **Held-scan allow-list.** The held-scan admits a fixed set of trailer lines
  (`heldWitnessTrailerRes`, `statusgen/heldscope.go:1699-1707`). Any other line under a
  witness table counts as held or could-not-check text.
- **Env grammar.** The Env grammar is closed. An Env cell names one environment:
  `service:<name>`, with optional declared `DEVENV_*` names
  (`statusgen/rowclass.go:350-391`). A row therefore names at most one service today.
- **First-slice note.** The #8273 design (Lifecycle step 5) puts the server version, the
  image digest (the run's own `Container-Image`), the teardown result, and each
  `ASSAY_TEST_*` name with its origin in the row's witness note.

## The span-lines contract change

### Grammar

There are three new line kinds. Each is a single line in the container trailer, placed
after `Container-Image:` and after `Module-Cache:` when present, and before the
attestation. `Npm-Staging:` is host-lane only and D3 keeps the service lane off the host,
so the two never meet in one span. The fields are space-separated `key=value` pairs, in the
fixed order shown:

```
Service-Image: row=<n> service=<name> digest=sha256:<64 hex> source=container-image
Service-Teardown: row=<n> service=<name> result=ok|failed
Service-Env: row=<n> service=<name> ASSAY_TEST_<NAME>=inherited|generated[ ASSAY_TEST_<NAME>=inherited|generated ...]
```

- `row` is the witness table's `#` for the row, the same number its Evidence row carries.
- `service` is the `<name>` from that row's Verify Env cell, with any declared-names suffix
  dropped. It matches the Env grammar's name set: lower-case letters, digits, `.`, `_` and
  `-`.
- `digest` is a bare `sha256:` digest. `source` names where the digest comes from. The only
  value defined now is `container-image`: under D3 the server binaries are in the
  verify-runner image, so the service ran from the run's own image. A later service kind
  that runs from another image needs its own `source` value and its own rule, which is out
  of scope here.
- `result=failed` records a teardown that could not confirm that the server processes and
  the data directory are gone (#8273 Lifecycle steps 4 and 6).
- On `Service-Env:`, names match `ASSAY_TEST_[A-Z0-9_]+`, appear in byte order, and appear
  at most once. A row that received no `ASSAY_TEST_*` variable writes no `Service-Env:`
  line.
- Service lines appear in `row` order, then `service` order, and in the order
  Image, Teardown, Env within one pair.

Each line has one regex with an anchored end, so a value outside the grammar cannot match:

```
^Service-Image: row=[1-9][0-9]* service=[a-z0-9._-]+ digest=sha256:[0-9a-f]{64} source=container-image$
^Service-Teardown: row=[1-9][0-9]* service=[a-z0-9._-]+ result=(ok|failed)$
^Service-Env: row=[1-9][0-9]* service=[a-z0-9._-]+( ASSAY_TEST_[A-Z0-9_]+=(inherited|generated))+$
```

The grammar names no server version. Under D3 the version follows from the image digest.
If a reader needs it, see O5.

### Which rows may carry them

A service line is allowed only for a row of the same span that meets all three conditions:

- its Result cell reads `sandbox=container-netns`;
- its brief's Verify Env cell for that row is `service:<name>` with the same `<name>`;
- it was run in the witness Job lane, the only lane D3 admits.

A span line for any other row is a refusal. That covers an untagged row, a `tree`, `host`
or `cluster` row, a row number not in the table, and a service name that differs from the
Env cell.

### Required or optional

These lines are **optional at the span level and required at the row level.** A bracket
with no service rows carries none, and stays byte-identical to today. For every row tagged
`service:<name>` that ran, whether it passed or failed, the span must carry exactly one
`Service-Image:` and exactly one `Service-Teardown:` for that (row, service) pair. It must
carry a `Service-Env:` line exactly when the row received an `ASSAY_TEST_*` variable.

A row that never started its service writes no service lines. That row is could-not-run
under #8273 Lifecycle step 6, with its reason in the Result cell, so it needs none.

### Several services per row

The Env grammar gives a row one environment today, so a row has at most one service. The
lines are keyed by the (row, service) pair, not by row alone. If the Env grammar ever
admits several services per row, each service gets its own trio of lines, and the line
format does not change. Repeating a (row, service) pair is a refusal.

### Redaction safety

The grammar admits only fixed tokens, a row number, a lower-case name, a 64-hex digest and
`ASSAY_TEST_` names. A DSN cannot match. `://`, `@`, `:` inside a value, `=` after the
origin token, upper-case outside the `ASSAY_TEST_` name, and any space-bearing tail all
fall outside the regexes. Three layers of defence apply:

1. **The writer.** It formats the lines from typed fields, never from captured output.
2. **The run's redaction set** (#8273 Lifecycle step 7). The DSN, both passwords and every
   `ASSAY_TEST_*` value pass through it before the line is written. Redacting a value
   changes the line, so it then fails its regex.
3. **Every reader.** A line that starts with a `Service-` prefix but fails its regex is
   refused, never skipped. A leaked value therefore makes the bracket unusable, not
   silently accepted.

## Consumers

Each consumer is listed with its change and with what a reader built before the change does
when it meets the new lines. Old brackets, those with no service lines, must read exactly
as today.

| Consumer (main `e1f766e357`) | Change | Reader that predates the change, given a span with service lines |
|---|---|---|
| Container writer, `containerWitnessLines` (`statusgen/containerbracket.go:550-560`), called from `statusgen/verifyrun.go:3262` | Emit the service lines in the grammar's order, between `Module-Cache:` and the attestation. | Not applicable: an old writer emits none. |
| Close step, `findContainerBlock` (`statusgen/containerbracket.go:834-852`), used by `runCloseBracket` (951) | Read the trailer as the fixed head (`Tree-Digest:`, `Container-Image:`, optional `Module-Cache:`), then zero or more service lines, then the attestation. Validate each service line against the row table and the Container-Image. | **Refuses** with "the witness does not end with the … lines". So an old `--close-bracket` cannot close a new witness. This is fail-closed, and it is why the release pairing below is required. |
| Flip binding, `flipContainerBinding` (`statusgen/verifyflip.go:541-553`) | Inherits the new `findContainerBlock`. No logic of its own changes. | **Refuses** the binding, so the flip does not go through. Fail-closed. |
| `--bracket-digest` output, `bracketCheck.String` (`statusgen/containerbracket.go:1195-1199`) and `spanLineCounts` (1356-1369) | Count the new kinds. Append `,service-image:<n>,service-teardown:<n>,service-env:<n>` to `span-lines=` **only when any is non-zero** (O2). | Ignores the lines: the verdict is still `match` and the output keeps the three-count form. **The service evidence goes unchecked**, which is a silent pass. The release pairing closes this gap. |
| Span ownership, `spanOwnLines` (1346-1352) and `spanBindingProblem` (1288-1331) | Unchanged for the three existing kinds. Add `spanServiceProblem`, which applies every rule in "Which rows may carry them", "Required or optional" and the digest equality rule. | Ignores the lines, with the same silent pass as above. |
| Credit, `credit()` (`statusgen/containercredit.go:227-255`), and acceptance-route credit (`statusgen/acceptanceroutecredit.go:43-47`) | Call `spanServiceProblem`. Any problem makes the result `creditNot`, naming the row and the rule. | Credits the bracket without checking service evidence. |
| Cross-repository coverage, `crossCoverageSpan` (`statusgen/coverage_crossrepo.go:118-131`) | None. It reads verdicts through `bracketChecks`. | Unaffected. |
| Held-scan allow-list, `heldWitnessTrailerRes` (`statusgen/heldscope.go:1699-1707`), used by `statusgen/humangatewitness.go:37,248` and `statusgen/verifyissues.go:1019` | Add the three anchored regexes. | Counts each service line as unrecognised text under the witness. The scan then holds or reports could-not-check, which is conservative and visible. |
| Lint of the Env grammar (`statusgen/rowclass.go:350-391`) | None. The Env grammar is unchanged. | Unaffected. |
| Verifier dispatch probe (`tools/desk/cmd/verifyloop/dispatch.go:122-125`) and verifier prompt (`tools/desk/cmd/deskdispatch/references/verifier-prompt.md:84`) | Both hard-code `span-lines=tree-digest:1,container-image:1,attestation:1` as the landing check. Change the prompt to accept the three-count form, or that form followed by the service counts, and change the probe string with it. | An old prompt tells the verifier that a bracket with service counts is "other `span-lines`", so the row is treated as not attested. Fail-closed. |
| Landing, `deskevidence` (`tools/desk/cmd/deskevidence/`) | None. It lands the witness bytes as given, and its only bracket-adjacent rule is the Runner-cell stamp (`principalstamp.go:44-62`). Service lines are not Runner cells. Add a fixture beside `testdata/container-bracket/bracketed-witness.md`. | Lands the lines verbatim. |
| Outcome record (`statusgen/evaluation/outcomerecord/outcomerecord.go:41-50`) | None proposed. The record carries row IDs and counts, never bracket fields (O3). | Unaffected. |
| `statusgen --corroborate` (`statusgen/corroborate.go`) | None. It holds no witness or bracket reference. | Unaffected. |
| Board readers (`STATUS.md` generation) | None. They read lifecycle state and verdicts, not trailer lines. | Unaffected. |
| Rule 45 text (`docs/brief-rules.md`, 722 onward and about 810-820) and `--help` (`statusgen/verifyrun.go:2346-2356`) | Document the lines, the row rule, the extended `span-lines=` form and the format version. | Not applicable. |

## Versioning and release pairing

**Version marker.** Only the presence of service lines marks the new format (O2). A bracket
without them is format 1, and every reader treats it exactly as today. A bracket with them
is format 2. No new token goes on the `Admission-Bracket:` line, because that line's
grammar is pinned in `heldWitnessTrailerRes` and in landed Evidence. The `span-lines=`
output grows only for format 2, so every recorded format-1 output stays byte-identical.

**Release pairing.** A format-2 bracket is safe only when the writer and every checking
reader understand it. The pairing that already exists is the one to use. The verify-runner
image is built from the released statusgen binary, and the pinned versions move together
(`docs/release-images.md`, the steps around 18-70). The `paired-versions` target
(`Makefile:188-199`) already asserts that the paired release tags are consistent. The rules are:

1. One release ships the writer, `findContainerBlock`, `spanServiceProblem`, the held-scan
   regexes and the prompt change together. The writer stays inert until a row is tagged
   `service:<name>` and runs under the D3 lane.
2. The verify-runner image that carries the new writer is built from that release's
   statusgen and pinned in the same change as the host statusgen pin. A host with an older
   statusgen refuses to close the bracket (see the table). That fails closed, but an
   operator sees it as a mysterious refusal, so the pin moves together.
3. The landing desk runs `--bracket-digest --credit` from a statusgen at or after that
   release. An older reader's silent pass, shown in the table, is the one fail-open path.
   It is closed by the pin, not by the format. Under the verify-desk's existing landing
   check, the verifier prompt change is the visible guard.

## Migration from D4=A

**Replace, not duplicate.** Once format 2 ships, the in-namespace lane writes span lines and
stops writing the cell note's digest, teardown and origin parts. The Output cell keeps its
own hash and whatever free text #8273 assigns it. Writing both would give two sources of
the same fact that could disagree, and readers would need a precedence rule.

**Old evidence stays readable.** Rows landed under the first slice keep their cell note and
their format-1 bracket. No landed Evidence is rewritten. Their bracket verdicts do not
change, because the span bytes do not change. Their credit does not change either:
`spanServiceProblem` applies only to brackets that carry at least one service line, and
O4 records the choice for a tagged row in a format-1 bracket. A row re-verified after the
release is witnessed again, and gets span lines.

**Wait or ship first (O1).** The lane can ship on witness cells under D4=A and migrate
later, or it can wait for this spec. That choice is the driver's.

## Acceptance examples

Each example says what is checked and how. Spans are abbreviated. `D` is the run's
Container-Image digest. Every example assumes row 1 is tagged `service:pg-local`, ran under
`sandbox=container-netns`, and that the bracket was closed by a paired release, so its
verdict is `match`. Each check runs after the implementation ships and is a unit test on
the named function plus a `--bracket-digest --credit` fixture. None needs a database:
the lines are text, and the server is not run.

| # | Example | Expected | Checked by |
|---|---|---|---|
| A1 | Well-formed: `Service-Image: row=1 service=pg-local digest=D source=container-image`, `Service-Teardown: row=1 service=pg-local result=ok`, `Service-Env: row=1 service=pg-local ASSAY_TEST_DATABASE_URL=generated` | `span-lines=…,service-image:1,service-teardown:1,service-env:1`, `credit=credited` | `spanServiceProblem` returns nothing; a credit fixture |
| A2 | Tagged row 1 lacks `Service-Teardown:` | Close step refuses. On a hand-assembled span, credit is `creditNot` naming row 1 and the missing teardown | `findContainerBlock` test; credit fixture |
| A3 | `Service-Teardown: … result=failed`, with row 1's Result reading `pass` | Refusal: a failed teardown withdraws the verdict (#8273 step 6). The writer records the row as could-not-check, never pass. A span pairing `pass` with `result=failed` is refused at close and at credit | Writer test on a fake teardown failure; `spanServiceProblem` test |
| A4 | `Service-Image:` digest differs from the span's `Container-Image:` | Refusal: `source=container-image` requires equal digests | `spanServiceProblem` test |
| A5 | Forged after the close step: any service line edited, added or removed in landed Evidence | `verdict=mismatch`, because the span digest covers the line, so no credit | Existing `witnessSpanDigest` test, extended with a service-line fixture |
| A6 | A service line for row 2, whose Env is `tree`, or which has no Env cell, or for row 9, which is not in the table | Refusal naming the row and the rule | `spanServiceProblem` test |
| A7 | A DSN in a span line, for example `Service-Image: row=1 service=pg-local digest=postgresql://<user>:<password>@127.0.0.1:5432/postgres` or `Service-Env: … ASSAY_TEST_DATABASE_URL=postgresql://…` | Refusal: the line has a `Service-` prefix but fails its regex. The held-scan does not admit it | Regex table test; held-scan test; the writer's redaction test (#8273 step 7) |
| A8 | A format-1 bracket with no service rows, for example `tools/desk/cmd/deskevidence/testdata/container-bracket/bracketed-witness.md` | Output byte-identical to the pinned release, with `span-lines=tree-digest:1,container-image:1,attestation:1` | Golden test comparing old and new `--bracket-digest` output |
| A9 | A format-2 witness closed by a statusgen from before the release | The close step refuses | A compatibility note in the release check, run against the previous pinned binary |

Evidence that would show the design is wrong:

- a real D3 run whose server did not come from the run's own image (A4 would then refuse
  honest runs);
- an Env grammar change that lets one row name several services before the reader keys on
  the (row, service) pair.

## Quality attributes

- **Integrity.** All service facts are inside the span digest, so tampering is visible as a
  `mismatch` with no new digest. Shown by A5.
- **Confidentiality.** No value field exists in the grammar. A leak cannot pass a strict
  reader. Shown by A7.
- **Compatibility.** Format-1 output stays byte-identical (A8). The new format fails closed
  on old writers and close steps (A9). The one fail-open path is an old `--bracket-digest`
  reader, closed by the release pairing.
- **Change risk.** The touched files change often. Commits on main in the 90 days to the pin
  date:
  - `statusgen/containerbracket.go`: 31 commits, 1682 lines;
  - `statusgen/heldscope.go`: 51 commits, 2839 lines;
  - `statusgen/verifyflip.go`: 35 commits, 1598 lines;
  - `statusgen/containercredit.go`: 15 commits, 625 lines.

  The change is kept to one new predicate (`spanServiceProblem`), one loop in
  `findContainerBlock`, and appended regexes. It does not restructure the positional
  reader. That is a bounded extension, not a refactor. A broader rework of the positional
  reader would be routed separately.

## Open decisions

None of these is chosen here.

| # | Decision | Owner | Options | Recommendation |
|---|---|---|---|---|
| O1 | Does the in-namespace lane wait for span lines, or ship on witness cells first? | The driver | (a) Ship on cells under D4=A, then migrate under this spec. (b) Wait, and ship the lane with span lines only. | (a). The lane's value does not depend on the format. D4=A is already ruled. The migration is additive and rewrites nothing. |
| O2 | How is the format version marked? | The driver; the bracket format owner implements | (a) Presence of service lines only, with `span-lines=` extended only when non-zero. (b) A `format=2` token on `Admission-Bracket:`. (c) A separate `Bracket-Format: 2` trailer line. | (a). Format-1 bytes and outputs stay unchanged. (b) changes a pinned line grammar and every landed regex. (c) adds a line every reader must learn, for no extra safety. |
| O3 | Should the outcome record carry service evidence? | The driver | (a) No: the record keeps IDs and counts, and the Evidence block is the source. (b) An optional `services` array (row, service, teardown) in a new record schema version. | (a), until a consumer needs it. The record has no bracket fields today. |
| O4 | After the release, what happens to a tagged service row in a format-1 bracket, with cell note only, landed after the release? | The driver | (a) Credit as today: format 1 stays valid indefinitely. (b) Refuse credit for rows landed after a cutoff date. | (b), with the cutoff at the paired release's pin date. Rows landed before it keep (a). Old Evidence stays valid, and new rows cannot skip the stricter check. |
| O5 | Should `Service-Image:` carry the server version? | The bracket format owner | (a) No: under D3 the version follows from the image digest. (b) Add `version=<semver>`. | (a). A version string is free text a forged run could set. The digest already pins it. |
| O6 | Is `Service-Env:` a separate line, or folded into `Service-Teardown:`? | The bracket format owner | (a) A separate line, absent when the row received no `ASSAY_TEST_*` variable. (b) Fold the origins into `Service-Teardown:`. | (a). Each line keeps one meaning, and its regex stays simple. |

## Next authorized step

When the driver rules on O1 to O6, a brief author can decompose this spec. The likely split
is two parts:

- the statusgen change (writer, readers, held-scan and docs) with its acceptance fixtures;
- the verifier prompt and probe change, plus the paired image release.

Until then, the #8273 first slice proceeds under D4=A, and this document grants no
implementation authority.
