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

**Revision 2 (2026-12-03): security advisories S1 to S3.** This revision settles the three
advisories from security review 6176846518 on #8282, as the desk recorded them on #8271
([issuecomment-7389658566](https://github.com/medici-finance/assay/issues/8271#issuecomment-7389658566)).
It was re-read at main `99918498be14aac2cb6e0cf68443f1149ba31ea2`. None of the files this
spec cites changed between the two pins, so every `file:line` still holds; the lines this
revision adds cite the new pin.

- **S1, fall-back to format 1.** Whether a tagged row in a format-1 bracket keeps today's
  credit is O4, and it stays open. Neither key the first revision offered closes S1: the
  bound source revision names the deliverable, not the writer, and the span's
  `Container-Image:` digest is a host-supplied value that nothing binds to the image that
  ran. This revision adds option (d), which keys the cutoff to a writer identity in the
  dispatcher record that `record()` reads, a fact the run being judged does not author. It
  recommends (d), and asks the driver to set aside a key on the landing date. A record
  without that identity leaves a residual, which is put to the O4 ruling as a
  sub-question. See "Migration from D4=A" and O4.
- **S2, which Env is authoritative.** Credit reads the Verify Env map at the revision the
  attestation binds, the way `VerifyExpectAt` reads Expect, never from the brief as it
  stands at credit time. See "Where each rule is enforced" and A11.
- **S3, cross-repository coverage.** `crossCoverageSpan` is affected and gains the same
  check. See its Consumers row and A13. Coverage reads the Env map at a `tracking-source=`
  revision it does not authenticate. That gap predates this spec; it is recorded under S2
  and as O7.

This revision changes recommendations only. O1 to O7 stay open, and no decision is
recorded here.

Controlling rulings on #8271. I read each one myself. They are listed one per line:

https://github.com/medici-finance/assay/issues/8271#issuecomment-7386971660

https://github.com/medici-finance/assay/issues/8271#issuecomment-7387005341

https://github.com/medici-finance/assay/issues/8271#issuecomment-7387099239

https://github.com/medici-finance/assay/issues/8271#issuecomment-7387134448

In order, they say:

- **D1, as first ruled.** The `ASSAY_TEST_` prefix is carved out of the scrub. Inherited
  and generated values are both unscrubbed. This prefix carve-out is superseded by the
  amendment below, and this spec follows the amendment.
- **D2 = A.** A generated per-row database credential is allowed. It is in the redaction
  set and destroyed at teardown.
- **D3 = A.** The server runs in the row's namespace, in the witness Job lane only. The host
  lane stays could-not-check.
- **D4 = A.** For the first slice, evidence goes in the existing witness cells, with no
  span-lines change.

D1 was later amended, and the amendment controls. It reads, in summary:

- **D1, amended.** The admitted run leaves unscrubbed only the variables that a row's own `service:<name>` Env tag declares, and only on rows that carry that tag; `ASSAY_TEST_DOCKER_*` and any undeclared `ASSAY_TEST_*` value are always scrubbed: https://github.com/medici-finance/assay/issues/8271#issuecomment-7388359987

## Outcome

For every admitted row whose Verify Env names `service:<name>`, a tool can read three
facts from the landed Evidence block without parsing free text:

1. the image digest the service ran from;
2. the teardown result, `ok` or `failed`;
3. for each `ASSAY_TEST_*` variable the row received unscrubbed, its origin: `inherited` or
   `generated`. Under amended D1 that covers only the variables the row's own
   `service:<name>` Env tag declares, and only on a row that carries the tag. An
   `ASSAY_TEST_DOCKER_*` value and any undeclared `ASSAY_TEST_*` value are always scrubbed,
   so their names never appear. The name and origin only, never the value.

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
    (`statusgen/verifieradmission.go:44-68`, `statusgen/verifyrun.go:3262-3269`, line
    ranges as of this proposal). Since #9193 an `Npm-Cache:` line sits directly above it.
  - The close step adds an optional `Kubernetes-Observation:` and the `Admission-Bracket:`
    line (`statusgen/containerbracket.go:1092-1103`: the observation at 1095-1097, the
    bracket line at 1102-1103).
- **Positional reader.** `findContainerBlock` (802-889) reads the trailer by position. It
  takes the Tree-Digest line at `n-3`, or at `n-4` when `Module-Cache:` sits at `n-2`
  (834-852). It refuses any other shape. The close step (`runCloseBracket`, 932, calling
  it at 951) and the flip binding (`flipContainerBinding`, `statusgen/verifyflip.go:542-554`,
  calling it at 552) both depend on it.
- **What each reader can see.** `findContainerBlock(text string)` (817) reads witness text
  only. The witness table header (`statusgen/verifyrun.go:159`,
  `| # | Command | Result | Output | Date | Runner |`) has no Env column. The flip binding
  passes it witness lines only (`statusgen/verifyflip.go:552`). The close step's witness
  file sits outside the home (`runCloseBracket` refuses one inside it, 940-942) and holds no
  Verify table. A row's Env tag lives only in the brief's Verify table: the raw cell is
  `verifyRowCells.Env` (`statusgen/rowclass.go:216`), read through `verifyRowTable`
  (`statusgen/verifyrows.go:1130`), with `resolveRowEnv` (`statusgen/rowclass.go:407`) and
  `splitRowEnvNames` (438) splitting out the kind, name and declared names. The `--credit`
  reader does have the Verify table: its `--witness` is the brief itself, because credit
  refuses an attestation whose `brief=` is not that file
  (`statusgen/containercredit.go:260`), and `briefSectionsOf` (`statusgen/verifyrun.go:1727`)
  splits the same text into its Verify and Evidence sections. The acceptance-route credit
  takes the protected Verify definition as an argument
  (`creditAcceptanceRuns`, `statusgen/acceptanceroutecredit.go:19`). That text is the
  brief as it stands when credit runs, not as it stood when the row ran. Revision 2 does
  not use it for the Env map (S2): see "Where each rule is enforced".
- **Bracket verdict callers.** `bracketChecks` (`statusgen/containerbracket.go:1207`) is
  called by the `--bracket-digest` driver (`statusgen/verifyrun.go:2637`), by the flip's
  `verdict=="match"` gate (`statusgen/verifyflip.go:465-466`), by acceptance-route credit
  (`statusgen/acceptanceroutecredit.go:43`) and by cross-repository coverage
  (`statusgen/coverage_crossrepo.go:119`). The flip does not call credit.
- **Hard-coded landing string.** The three-count string
  `span-lines=tree-digest:1,container-image:1,attestation:1` is written out literally as a
  landing check or a test pin in:
  - the verify-desk skill, `plugins/assay/skills/verify-desk/SKILL.md:200`, and its
    generated copy `.cursor/skills/verify-desk/SKILL.md:201`;
  - the review-desk skill, `plugins/assay/skills/review-desk/SKILL.md:1193`, and its
    generated copy `.cursor/skills/review-desk/SKILL.md:1194`;
  - the verifier prompt, `tools/desk/cmd/deskdispatch/references/verifier-prompt.md:84`;
  - the verify loop's inline copy of that prompt clause,
    `tools/desk/cmd/verifyloop/dispatch.go:337`, which `TestLoopCarriesAcceptanceClauses`
    (`tools/desk/cmd/verifyloop/dispatch_sync_test.go:395`) requires to equal the kit
    clause in full, and the requirement probe at `dispatch.go:125`, which
    `TestDispatchRequirements_CarriageHoldsInRenderedPrompt` (`dispatch_sync_test.go:317`)
    requires in the rendered prompt;
  - the landing test's anchored regex, `tools/desk/cmd/deskevidence/bracketlanding_test.go:103`;
  - statusgen's own format-1 pins: `statusgen/containerbracket_test.go:515`,
    `statusgen/transitionbracket_test.go:281` and `statusgen/verifyrunrows_test.go:685`.

  The `.cursor` copies are generated from the plugin bundle and checked for drift in CI
  (`deskinstall --harness cursor ... --check`, `.github/workflows/ci.yml:593-596`).
- **Span digest.** The span runs from the nearest witness header to the line before the
  bracket. Runner cells are normalised (`witnessSpanDigest`, 1113-1166). Every non-blank
  line in the span is in the digest, so a new trailer line is bound with no digest change.
- **Line counting.** `spanLineCounts` (1356-1369) counts only Tree-Digest,
  Container-Image and attestation lines, and silently ignores any other line.
  `spanOwnLines` (1346-1352) requires exactly one of each. `bracketCheck.String`
  (1195-1199) prints `span-lines=tree-digest:<n>,container-image:<n>,attestation:<n>`.
- **Published contract.** The documented contract for this output is `docs/brief-rules.md`
  rule 45 (722 onward; the `--bracket-digest` witness digest at 795, the `--credit` form at
  843-848) and the usage text at
  `statusgen/verifyrun.go:2346-2356`.
- **Held-scan allow-list.** The held-scan admits a fixed set of trailer lines
  (`heldWitnessTrailerRes`, `statusgen/heldscope.go:1699-1707`). In
  `heldWitnessTrailerEnd` (1710-1737) any other line there "still counts against the entry
  (heldScanScope)".
- **Env grammar.** The Env grammar is closed. An Env cell names one environment:
  `service:<name>`, with optional declared names (`statusgen/rowclass.go:350-391`). A row
  therefore names at most one service today. The declared-names allow-list admits
  `DEVENV_[A-Z0-9_]+` and nothing else (`rowEnvAllowedNameRe`, `statusgen/rowclass.go:431`),
  so at the pin no row can declare an `ASSAY_TEST_*` name.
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
  at most once. Under amended D1 a name may appear only when the row's own
  `service:<name>` Env tag declares it. An `ASSAY_TEST_DOCKER_*` name never appears,
  declared or not, because that value is always scrubbed. Go's `regexp` has no negative
  lookahead, so the `DOCKER_` exclusion and the declared-name check are rules in the
  readers below, not part of the regex. A row that received no declared `ASSAY_TEST_*`
  variable writes no `Service-Env:` line.
- How a tag declares an `ASSAY_TEST_*` name is set by the Env grammar, not by this spec.
  At the pin the allow-list admits only `DEVENV_*` names (see "What exists today"), so
  until that grammar admits a declared `ASSAY_TEST_*` name no row writes `Service-Env:`.
  Widening that allow-list belongs to the #8273 lane under amended D1.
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

### Where each rule is enforced

The rules split by what a reader can see (see "What exists today"). The close step and the
flip binding see witness text only, and the witness table has no Env column. So any rule
that needs a row's Env tag lives on the credit path, which already has the brief's Verify
table. The close step and the flip check only what the witness text itself shows.

- **Witness-only rules**, in `findContainerBlock`, so the close step and the flip binding
  both apply them: each `Service-` line matches its regex; the lines sit in the grammar's
  place and order; no (row, service) pair repeats; each `row=` names a row of the witness
  table directly above whose Result cell reads `sandbox=container-netns`; each
  `Service-Image:` digest equals the span's `Container-Image:`; a `Service-Teardown:` with
  `result=failed` is never paired with a row whose Result is `pass`; no `Service-Env:`
  names an `ASSAY_TEST_DOCKER_*` variable.
- **Env-dependent rules**, in a new `spanServiceProblem` on the credit path: every rule
  above again, plus the rules that need the Verify table. A tagged row that ran must carry
  its `Service-Image:` and `Service-Teardown:` lines. A line on an untagged row, or on a
  row whose `service:<name>` differs, is refused. Every `Service-Env:` name must be one the
  row's tag declares. `spanServiceProblem` takes the row map as an argument, and every
  caller builds that map from the same source, set out next.

**Which Env source is authoritative (S2).** The row map is the Verify Env column of the
brief **as it stood at the revision the attestation binds**. That is the attestation's
`source=` revision when the brief is in the attested repository (a version-1 line, or a
version-2 line for a same-repository run). For a cross-repository run the brief is in the
tracking repository, so it is the version-2 line's `tracking-source=` revision. Each caller
reads the brief at that revision with `git show <rev>:./<brief>`, as `briefBodyAt` does
(`statusgen/coverage_repo.go:268`, main `99918498be`), then takes the Verify section and
its Env cells. This is the read `VerifyExpectAt` makes for Expect
(`statusgen/coverage_repo.go:283`), reached through `verifyExpectAt`
(`statusgen/evaluation/coverage_repo.go:163`) at the witness's definition revision
(`statusgen/evaluation/coverage.go:458`) and at the acceptance definition revision
(`statusgen/evaluation/witness.go:1888`).

- **`--credit`** reads the map at the attestation's bound revision, not from the brief
  text it holds, and reads it after the `record()` step. For a same-repository line the
  binding check already requires the attestation's `source=` to equal `--source`
  (`statusgen/containercredit.go:262`). For a version-2 cross-repository line the map
  revision is `tracking-source=`, which the binding check does not compare; `record()`
  fixes it by comparing every attestation field with the line rendered from the record
  (`statusgen/containercredit.go:337-347`). The steps stop at the first refusal
  (`statusgen/containercredit.go:243-252`), so both are fixed before the read. The read
  **must** come after `record()`: a read placed after binding alone would take a
  version-2 line's `tracking-source=` before anything has checked it.
- **Acceptance-route credit** reads the map for each selected run at that run's bound
  revision. The protected Verify definition it is passed (`creditAcceptanceRuns`,
  `statusgen/acceptanceroutecredit.go:19`) is compared with that map, never used as the
  map. The read follows that run's `cc.credit()` (`statusgen/acceptanceroutecredit.go:93`),
  so `record()` has already fixed the run's bound revision. It is never placed in the
  per-run loop before that call (`statusgen/acceptanceroutecredit.go:78`).
- **Cross-repository coverage** reads the map at the `tracking-source=` revision that
  `coverageCrossSource` has already parsed (`statusgen/coverage_crossrepo.go:47-53`).
  Coverage makes no `record()` or provenance check; its own header calls it "not
  attestation authentication or credit" (`statusgen/coverage_crossrepo.go:14`). So the
  revision it reads at is only as trustworthy as the marker that names it, and a drift
  check against the current brief cannot tell that the marker names the wrong revision.
  This is a pre-existing gap in coverage, not one this spec opens or closes. O7 asks
  whether to route coverage's revision through the same record check; it becomes blocking
  if coverage carries credit weight.
- **Drift is a refusal, in both directions.** Each caller also reads the row's Env in the
  definition it judges against: the current brief for `--credit` and cross-repository
  coverage, the protected definition for acceptance-route credit. If a row's
  `service:<name>` tag or its declared names differ from the bound map, the bracket is
  `creditNot` and the reason names the row and the drift. This mirrors the existing rule
  that a changed Expect means "the recorded result proves nothing about the row as it
  stands today" (`statusgen/evaluation/coverage.go:466-470`). A tag dropped after the run
  cannot excuse a missing teardown, and a tag added after the run cannot be met by a run
  that had no service.
- **Fail closed.** If the brief or the row cannot be read at the bound revision (a
  revision that is not a full object id, a brief path absent there, a shallow clone), the
  bracket is `creditNot`, never credited on the current text. So, on the two credit paths
  (`--credit` and acceptance-route credit), a Verify edit made after the run cannot relax a
  requirement: the requirement is read from the bound revision, and any difference from it
  refuses. This spec does not claim that for cross-repository coverage, whose bound
  revision is unauthenticated (O7).

Why this split and not the other option. The other option is to give the close step and
the flip a row map of their own. The close step could read the brief from the home it is
given (`runCloseBracket(home, brief, ...)`, `statusgen/containerbracket.go:932`). But the
flip binding receives only witness lines, and `findContainerBlock` would gain a second
input on two paths. Credit is already the gate: rule 45 says a row is credited only on
`credit=credited`, never on `verdict=match` alone (`docs/brief-rules.md:843-848`), and the
verify-desk skill says the same. Credit already holds the Verify table and refuses a
bracket for reasons the close step cannot see, such as the attestation record. So the
Env-dependent rules go where the Env data and the credit gate already are, and the
positional reader keeps a single input.

The consequence is stated plainly. A witness whose tagged row lacks `Service-Teardown:`
closes, gets a matching bracket, and passes the flip binding. It is refused at credit.
That is the same place a bracket with a mismatched attestation record is refused today.

### Required or optional

These lines are **optional at the span level and required at the row level.** A bracket
with no service rows carries none, and stays byte-identical to today. For every row tagged
`service:<name>` that ran, whether it passed or failed, the span must carry exactly one
`Service-Image:` and exactly one `Service-Teardown:` for that (row, service) pair. It must
carry a `Service-Env:` line exactly when the row received a declared `ASSAY_TEST_*`
variable unscrubbed (amended D1). These row-level requirements need the Env tag, so they
are checked at credit (see "Where each rule is enforced").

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
   changes the line, so it then fails its regex. Under amended D1 an `ASSAY_TEST_DOCKER_*`
   value and any undeclared `ASSAY_TEST_*` value are scrubbed before the row runs, so the
   writer never sees them and never names them.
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
| Close step, `findContainerBlock` (`statusgen/containerbracket.go:834-852`), used by `runCloseBracket` (951) | Read the trailer as the fixed head (`Tree-Digest:`, `Container-Image:`, optional `Module-Cache:`), then zero or more service lines, then the attestation. Apply the witness-only rules in "Where each rule is enforced". It takes no row map: the Env-dependent rules are not its job. | **Refuses** with "the witness does not end with the … lines". So an old `--close-bracket` cannot close a new witness. This is fail-closed, and it is why the release pairing below is required. |
| Flip binding, `flipContainerBinding` (`statusgen/verifyflip.go:542-554`, calling `findContainerBlock` at 552) | Inherits the new `findContainerBlock`, so it applies the witness-only rules. It gets no row map and applies no Env-dependent rule; those are refused at credit. | **Refuses** the binding, so the flip does not go through. Fail-closed. |
| Flip verdict gate, `bracketChecks` at `statusgen/verifyflip.go:465-466` | None. It needs `verdict=="match"`, and the span digest already covers the service lines. | Sees `match` for an unedited format-2 span, as the new reader does. The binding row above then refuses, so the flip still fails closed. |
| `--bracket-digest` driver, `bracketChecks` at `statusgen/verifyrun.go:2637`, printing through `bracketCheck.String` (`statusgen/containerbracket.go:1190-1199`) and `spanLineCounts` (1356-1369) | Count the new kinds. Append `,service-image:<n>,service-teardown:<n>,service-env:<n>` to `span-lines=` **only when any is non-zero** (O2). | Ignores the lines: the verdict is still `match` and the output keeps the three-count form. **The service evidence goes unchecked**, which is a silent pass. The release pairing closes this gap, and the skill and prompt landing checks below then see a form they expect. |
| Span ownership, `spanOwnLines` (1346-1352) and `spanBindingProblem` (1288-1331) | Unchanged for the three existing kinds. Add `spanServiceProblem(span, rows)`, which applies every rule in "Where each rule is enforced", with `rows` the (row, Env tag, declared names) map. | Ignores the lines, with the same silent pass as above. |
| Credit, `credit()` (`statusgen/containercredit.go:227-255`) | After the `record()` step, build the row map from the brief read at the attestation's bound revision (S2), with `verifyRowTable` (`statusgen/verifyrows.go:1130`) over its Verify section, compare it with the current brief's Env, and call `spanServiceProblem`. If O4 adopts a format-1 cutoff, apply it (S1). Any problem makes the result `creditNot`, naming the row and the rule. | Credits the bracket without checking service evidence. |
| Acceptance-route credit, `creditAcceptanceRuns` (`statusgen/acceptanceroutecredit.go:19`, its `bracketChecks` loop at 43-47) | For each selected run, after that run's `cc.credit()` (93), build the row map at that run's bound revision (S2), compare it with the `protectedVerify` argument, and call `spanServiceProblem`, plus the format-1 cutoff if O4 adopts one, as `credit()` does. | Credits the run without checking service evidence. |
| Cross-repository coverage (S3), `crossCoverageSpan` (`statusgen/coverage_crossrepo.go:118-152`, main `99918498be`), called from `coverageCrossSource` at 59 | **Affected.** It accepts a source-only pass on `verdict=match` for every bracket (123-127) plus a `container-netns` witness per row (137-142); the host-row branch at 143-148 errors only for a `check:ci` row and otherwise needs unchanged tracking inputs. It never reaches `credit()`, so today it would accept a tagged service row with no teardown evidence. Add a row-map argument read at the version-2 line's `tracking-source=` revision (S2), compare it with `obs.VerifyRows`, and call `spanServiceProblem`, plus the format-1 cutoff if O4 adopts one, on each bracket of the selected run. Any problem returns an error, which `coverageCrossSource` turns into an `AcceptanceProblem` hold (28-31). | Reads only verdicts, so it accepts a format-2 bracket without checking service evidence: the same silent pass as an old `--bracket-digest` reader. Closed by the release pairing (rule 3 below), because the board's statusgen is the paired one. |
| Held-scan allow-list, `heldWitnessTrailerRes` (`statusgen/heldscope.go:1699-1707`), reached through `heldScanScope` by `statusgen/humangatewitness.go:37,248` and `statusgen/verifyissues.go:1019` | Add the three anchored regexes. | `heldWitnessTrailerEnd` (1710-1737) stops at the first service line, and that line "still counts against the entry (heldScanScope)". Conservative and visible. |
| Lint of the Env grammar (`statusgen/rowclass.go:350-391`) | None here. Admitting declared `ASSAY_TEST_*` names on a `service:` tag is the #8273 lane's change under amended D1. | Unaffected. |
| Verifier prompt (`tools/desk/cmd/deskdispatch/references/verifier-prompt.md:84`) | It hard-codes `span-lines=tree-digest:1,container-image:1,attestation:1` as the landing check. Change it to accept the three-count form, or that form followed by the three service counts. | An old prompt tells the verifier that a bracket with service counts is "other `span-lines`", so the row is treated as not attested. Fail-closed. |
| Verify loop inline prompt clause (`tools/desk/cmd/verifyloop/dispatch.go:337`) and its requirement probe (`dispatch.go:125`) | Change the clause to the prompt's new wording, verbatim. `TestLoopCarriesAcceptanceClauses` (`dispatch_sync_test.go:395`) compares the full clause with the kit, so the clause and the prompt change in one commit. Change the probe string with them; `TestDispatchRequirements_CarriageHoldsInRenderedPrompt` (`dispatch_sync_test.go:317`) requires it in the rendered prompt. | An old loop prompt carries the old three-count check, with the same fail-closed effect as an old verifier prompt. |
| verify-desk skill landing check (`plugins/assay/skills/verify-desk/SKILL.md:200`) and its generated copy (`.cursor/skills/verify-desk/SKILL.md:201`) | Accept the three-count form, or that form followed by the service counts, with the same wording as the prompt. Regenerate the `.cursor` copy from the bundle; the CI drift check (`.github/workflows/ci.yml:593-596`) fails if it is not. | An old skill body tells the verify-desk that a format-2 bracket fails its landing check, so the row is not landed as attested. Fail-closed, but it blocks honest rows until the plugin ships. |
| review-desk skill (`plugins/assay/skills/review-desk/SKILL.md:1193`) and its generated copy (`.cursor/skills/review-desk/SKILL.md:1194`) | Same change as the verify-desk skill. | An old skill body documents only the three-count form, so a reviewer meets a `span-lines=` form it does not describe. Its credit rule reads `verdict` and `credit`, not the counts, so the effect is a confusing line, not a false credit. |
| Landing, `deskevidence` (`tools/desk/cmd/deskevidence/`) | No logic change. It lands the witness bytes as given, and its only bracket-adjacent rule is the Runner-cell stamp (`principalstamp.go:44-62`). Service lines are not Runner cells. Its test `bracketlanding_test.go:103` pins the three-count form in an anchored regex, so it holds for format-1 fixtures only. Add a format-2 fixture beside `testdata/container-bracket/bracketed-witness.md` with a test that accepts the extended form. | Lands the lines verbatim. |
| statusgen format-1 test pins (`statusgen/containerbracket_test.go:515`, `statusgen/transitionbracket_test.go:281`, `statusgen/verifyrunrows_test.go:685`) | None. Format-1 output is byte-identical, so they stay as they are and serve A8. | Not applicable. |
| Outcome record (`statusgen/evaluation/outcomerecord/outcomerecord.go:41-50`) | None proposed. The record carries row IDs and counts, never bracket fields (O3). | Unaffected. |
| `statusgen --corroborate` (`statusgen/corroborate.go`) | None. It holds no witness or bracket reference. | Unaffected. |
| Board readers (`STATUS.md` generation) | None. They read lifecycle state and verdicts, not trailer lines. | Unaffected. |
| Rule 45 text (`docs/brief-rules.md`, 722 onward; 795 and 843-848) and `--help` (`statusgen/verifyrun.go:2346-2356`) | Document the lines, the row rule, the extended `span-lines=` form and the format version. | Not applicable. |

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
(`Makefile:188-199`) already asserts that the paired release tags are consistent. The
skill bodies that carry the landing check ship in a third artifact, the plugin bundle
(`plugins/assay/`, versioned by `plugins/assay/.claude-plugin/plugin.json`). The bundle is
paired with a statusgen tag in `plugins/assay/paired-versions.yaml`, which
`plugins/assay/scripts/check-paired-versions.sh` checks. The generated `.cursor` copies
follow the bundle through the CI drift check. The rules are:

1. One release ships the writer, `findContainerBlock`, `spanServiceProblem` on all three
   readers that judge credit (`credit()`, `creditAcceptanceRuns`, `crossCoverageSpan`), the
   format-1 cutoff if O4 adopts one, the held-scan regexes, the verifier prompt and the verify loop's inline clause and probe together.
   Under (d), the same release also ships the image-digest field in the dispatcher
   record, taken from a release asset that meets the source properties in (d) (verified
   at install, read beside the running executable, refused by non-release builds and when
   absent), and written where the record's binding is built
   (`tools/desk/internal/deskkit/verifierattestation.go:381`, `verifiercrossrepo.go:264`,
   on `deskcore/attestation/attestation.go:36-51`), with a fixture in the shared
   `statusgen/testdata/credit-records/` set that holds the statusgen and deskkit record readers to
   the same verdict on it (`statusgen/containercredit.go:27-30`).
   The writer stays inert until a row is tagged `service:<name>` and runs under the D3
   lane.
2. The verify-runner image that carries the new writer is built from that release's
   statusgen and pinned in the same change as the host statusgen pin. A host with an older
   statusgen refuses to close the bracket (see the table). That fails closed, but an
   operator sees it as a mysterious refusal, so the pin moves together.
3. The landing desk runs `--bracket-digest --credit` from a statusgen at or after that
   release, and the board's cross-repository coverage runs on the paired statusgen. Among
   the readers in the table, an older reader's silent pass is the one fail-open path. It
   is closed by the pin, not by the format. This rule covers that reader pairing only; the
   S1 format-1 fall-back is a separate open path that no pairing closes (see
   "Compatibility" and O4).
4. The plugin bundle that carries the new verify-desk and review-desk landing wording,
   with its regenerated `.cursor` copies, is released at a plugin version that
   `paired-versions.yaml` pairs with that statusgen release. The verify-desk applies the
   landing check from its skill body, so a statusgen release without the paired plugin
   either fails honest format-2 rows at the literal three-count check or ships the skill
   change unpaired.

## Migration from D4=A

**Replace, not duplicate.** Once format 2 ships, the in-namespace lane writes span lines and
stops writing the cell note's digest, teardown and origin parts. The Output cell keeps its
own hash and whatever free text #8273 assigns it. Writing both would give two sources of
the same fact that could disagree, and readers would need a precedence rule.

**Old evidence stays readable.** Rows landed under the first slice keep their cell note and
their format-1 bracket. No landed Evidence is rewritten. Their bracket verdicts do not
change, because the span bytes do not change. A row re-verified after the release is
witnessed again, and gets span lines.

**A format-1 cutoff (S1), conditional on O4.** A bracket with no service lines is format 1,
so `spanServiceProblem` alone would never look at a tagged row whose bracket carries none.
Under O4 (a), a run that left its service lines out is credited with no teardown check, as
today. Under any other option, credit does not let a tagged row through a format-1 bracket
on the format alone. The choice is the driver's, and nothing below records it.

The desk asks the driver to set aside a cutoff keyed on the landing date. A landing date is
set by whoever lands the row, after the run, and a run can be landed late on purpose, so it
says nothing about which writer ran. Whether to set it aside is part of the O4 ruling.

A cutoff is only as strong as the fact it keys on. To close S1, that fact must say which
writer produced the span, and it must be fixed by something other than the run being
judged. The keys O4 offers, measured against that:

- **(b) The attested source revision.** Refuse a tagged row in a format-1 bracket when its
  bound revision (S2) descends from the format-2 writer's commit. This does **not** close
  S1. The bound revision is the attestation's `source=` (or `tracking-source=`), the commit
  of the deliverable (`statusgen/containerbracket.go:80-86`). It says which deliverable was
  verified, not which writer verified it. The writer is the statusgen inside the
  verify-runner image: `verifyrun` writes the trailer with `containerWitnessLines`
  (`statusgen/verifyrun.go:3262`), and the image is built from the release statusgen
  (`docs/release-images.md:31`, and rule 2 above), pinned separately. For any repository
  other than the one that carries statusgen, the writer's commit is not in its history,
  so the cutoff never fires there. On divergent histories "descends from" and "predates"
  are not complements either.
- **(c) The span's `Container-Image:` digest.** Refuse a tagged row in a format-1 bracket
  whose `Container-Image:` is the first format-2 verify-runner image or a later paired one.
  This does **not** close S1 as written. The span value is the host-supplied
  `--container-image-digest` (`statusgen/verifyrun.go:2537`, written at 3262), which is
  checked for shape only (`statusgen/containerbracket.go:216-227`). Nothing binds it to the
  image the rows ran in or to the paired-release pin, and the attestation record carries
  no image or writer identity (`statusgen/containercredit.go:440-446`). A key that the run
  being judged supplies cannot decide whether that run is credited.
- **(d) A writer identity in the dispatcher record.** Key the cutoff to the verify-runner
  image digest carried by the dispatcher-authored attestation record that `record()`
  reads (`statusgen/containercredit.go:14-16`, 32-34, `record()` at 321), and compare the
  span's `Container-Image:` with it. That record is the one source credit already
  authenticates that the run being judged does not author. It carries no image or writer
  identity today (`statusgen/containercredit.go:440-446`), so (d) needs a new record field.
  The field holds image digests only, in one named form: the per-platform manifest digest
  of the release's verify-runner image for each platform the release builds
  (`linux/amd64` and `linux/arm64`; `docs/release-images.md:45-47`), not the multi-arch
  index digest. Under format 2 the span's `Container-Image:` holds the per-platform digest
  of the image the rows ran in, and case (iii) of A12 refuses a span whose digest equals
  none of the record's, so it compares like with like. If a host supplies another form
  today, the format-2 writer requires this one, as part of rule 1. The dispatcher side
  writes the field, in deskkit, where the record's binding is built. Where the value comes
  from decides whether (d) holds:
  - **Source.** The value ships with the dispatcher's own released desk-tools build, as a
    separate release asset. It is never read from a file in the checked-out tree. deskkit's
    pin readers read `.assay-versions` from a checkout root
    (`tools/desk/internal/deskkit/pins.go:100-115`), the verify-runner image pins live in
    the tree (`docs/release-images.md`, `containers/k8s/release-images.json`), and on the
    pre-merge route the home the record is prepared against is the head of the change
    under verification (`tools/desk/internal/deskkit/verifierattestation.go:337-367`). A
    read from the tree would let that change supply the reference digest, so an older
    image would land in case (ii) of A12 and reopen S1 with the field present. The value
    is neither compiled in nor inside the desk-tools tarball, because the release
    checksums the binaries before rule 2 builds the image from the same release's
    statusgen (`docs/release-images.md:18-31`), so the digest exists only afterwards.
  - **Required properties of the source.** Each is new work; none exists today.
    1. *Install-time integrity.* The installer verifies the asset against an expected
       digest it takes from the reviewed pin line, as it takes the tarball's
       (`plugins/assay/scripts/assay-install.sh:12-14`), or from the release attestation.
       It never takes it from a checksum fetched beside the asset, because that would let
       the asset vouch for itself. Today both installers verify only the pinned tarball
       (`plugins/assay/scripts/assay-install.sh:45`, 196-233;
       `tools/desk/cmd/deskinstall/install.go:171-200`).
    2. *Write rights.* Only the install step may write the directory the value is read
       from. The bracketing host of a run may not. A value the bracketing host can write
       gives no more than (c). The dispatcher checks the owner and mode of the value and
       its directory before reading, and refuses on a wrong owner or a writable mode, as
       the hotfix self-check does for its overlay
       (`tools/desk/internal/deskkit/hotfixself.go:18-27`).
    3. *Resolution.* The dispatcher reads the value beside its running executable, with
       links resolved, as `executablePath` does
       (`tools/desk/internal/deskkit/hotfixself.go:267-276`). That helper falls back to an
       empty path or to the unresolved path when resolution fails; the dispatcher instead
       refuses to prepare when the executable path cannot be resolved. It never resolves
       the value through an environment-named directory (`DESK_TOOLS_BIN`, `DESK_TOOLS_HOTFIX`;
       `tools/desk/internal/deskkit/hotfix.go:33-41`).
    4. *Non-release builds refuse.* A binary not built by a release refuses to prepare a
       record: `make desk-install` (`Makefile:92-118`), a local `go build` or `go run`,
       and a hotfix overlay binary, which is built from source
       (`tools/desk/internal/deskkit/hotfix.go:19-24`). No build step fills the value from
       the tree pin, because that would bring back the checkout read forbidden above.
    5. *Absent or unreadable value.* When the value is absent, unreadable or malformed,
       the dispatcher refuses to prepare the record. It never writes a field-less record.
  - **A field-present downgrade.** Every release that ships the field ships a digest at or
    after the writer, so a record whose field names an older image can come only from a
    value written outside a release. Properties 1 to 3 rule that out. Where they do not
    hold, it is a residual: such a record lands in case (ii) and is credited as today.
  - **Not an argument.** It is never an argument passed when the record is prepared,
    which is how model and tier enter the binding today
    (`tools/desk/internal/deskkit/verifierattestation.go:324-336`).
  - **New work.** Nothing on the dispatcher side reads a verify-runner digest today. Rule
    1 ships the field, its source, properties 1 to 5 and their tests with the writer.
  - **Not candidates.** The host's open-step receipt and an admission check run by the
    host fail the same test (c) fails. Both are produced by the bracketing host of the
    run being judged (`statusgen/containerbracket.go:30-33`, 41-42), the host that also
    supplies the span's image digest (`statusgen/verifyrun.go:2537`). The earlier draft of
    this revision listed them as candidates; that was wrong, and they are dropped.
  - **A record with no writer identity.** Every record written before the field ships has
    none, and that is not the same as an identity older than the writer. As this revision
    states it, such a record is treated as pre-cutoff, with two outcomes:
    - A format-2 span bound to it is `credit=not-credited`, naming the missing writer
      identity.
    - A tagged row in a format-1 bracket bound to it keeps today's credit. That is the S1
      case, and the outcome leaves S1 open for it.
  - **The residual.** The absent branch is reachable by a run made after the field ships,
    in two ways, and a third unless properties 4 and 5 hold. The judged run's span chooses the record its attestation line names, and
    `record()` checks only that the line equals the line rendered from that record
    (`statusgen/containercredit.go:337-347`); the binding carries no time or freshness
    fact (`deskcore/attestation/attestation.go:36-51`). So a span can name a record
    written before the field shipped. Separately, a dispatcher still on an older pin can
    write a field-less record after the release. Third, a current dispatcher whose value
    is absent or unreadable, or a non-release build, would write a field-less record;
    properties 4 and 5 close this route by refusing to prepare it. On any open path, the
    S1 case is credited as today. (d) passes the "fixed by something other than the run
    being judged" test only when the field is present and properties 1 to 3 hold; without
    them, the field-present downgrade above is a further residual.
  - **Put to the O4 ruling.** The ruling chooses one of two answers. First: bind the absent
    branch to a fact fixed when the record is created, which the judged run cannot choose,
    and credit a span naming a field-less record as today only where that fact places the
    run before the field shipped; refuse it otherwise. That closes both paths, but no such
    fact or check exists today, and it is new work on the dispatcher side. Second: accept
    the residual, so that the absent branch credits as today for any span naming a
    field-less record, and (d) does not close S1 on that branch. The desk recommends the
    first.

The span digest does not close the gap. It makes a change to either span value after the
close step a `mismatch` (A5), but the bracket digest is keyless and provenance is
author-asserted (`statusgen/containercredit.go:6-7`, 32-34; `provenance()` at 270), so it says nothing about a
value chosen before close, which is the S1 case. This revision recommends (d), keyed on the
dispatcher record. O4 records the choice.

**Wait or ship first (O1).** The lane can ship on witness cells under D4=A and migrate
later, or it can wait for this spec. That choice is the driver's.

The lane's own briefs ship under D4=A, which "Next authorized step" already allows: the
#8273 first slice proceeds under D4=A, and the driver has asked for the lane to be built.
That is not a ruling on O1. O1 stays open; it decides only whether this spec's format
later replaces the cell note, and when.

## Acceptance examples

Each example says what is checked and how. Spans are abbreviated. `D` is the run's
Container-Image digest. Every example assumes row 1 is tagged `service:pg-local`, that its
tag declares `ASSAY_TEST_DATABASE_URL` (which needs the Env grammar change named under
"Grammar"), that it ran under `sandbox=container-netns`, and that the bracket was closed by
a paired release, so its verdict is `match`. Each check runs after the implementation ships and is a unit test on
the named function plus a `--bracket-digest --credit` fixture. None needs a database:
the lines are text, and the server is not run.

| # | Example | Expected | Checked by |
|---|---|---|---|
| A1 | Well-formed: `Service-Image: row=1 service=pg-local digest=D source=container-image`, `Service-Teardown: row=1 service=pg-local result=ok`, `Service-Env: row=1 service=pg-local ASSAY_TEST_DATABASE_URL=generated` | `span-lines=…,service-image:1,service-teardown:1,service-env:1`, `credit=credited` | `spanServiceProblem` returns nothing; a credit fixture |
| A2 | Tagged row 1 lacks `Service-Teardown:` | The close step and the flip binding cannot see the tag, so the bracket closes and its verdict is `match`. Credit is `creditNot` naming row 1 and the missing teardown | `spanServiceProblem` test; credit fixture |
| A3 | `Service-Teardown: … result=failed`, with row 1's Result reading `pass` | Refusal: a failed teardown withdraws the verdict (#8273 step 6). The writer records the row as could-not-check, never pass. A span pairing `pass` with `result=failed` is refused at close and at credit | Writer test on a fake teardown failure; `spanServiceProblem` test |
| A4 | `Service-Image:` digest differs from the span's `Container-Image:` | Refusal: `source=container-image` requires equal digests | `spanServiceProblem` test |
| A5 | Forged after the close step: any service line edited, added or removed in landed Evidence | `verdict=mismatch`, because the span digest covers the line, so no credit | Existing `witnessSpanDigest` test, extended with a service-line fixture |
| A6 | A service line for row 2, whose Env is `tree`, or which has no Env cell, or for row 9, which is not in the table | Refusal naming the row and the rule. Row 9 is refused at close, since the witness table shows it is absent. Row 2 is refused at credit, since only the Verify table shows its Env | `findContainerBlock` test (row 9); `spanServiceProblem` test (all three) |
| A7 | A DSN in a span line, for example `Service-Image: row=1 service=pg-local digest=postgresql://<user>:<password>@127.0.0.1:5432/postgres` or `Service-Env: … ASSAY_TEST_DATABASE_URL=postgresql://…` | Refusal: the line has a `Service-` prefix but fails its regex. The held-scan does not admit it | Regex table test; held-scan test; the writer's redaction test (#8273 step 7) |
| A8 | A format-1 bracket with no service rows, for example `tools/desk/cmd/deskevidence/testdata/container-bracket/bracketed-witness.md` | Output byte-identical to the pinned release, with `span-lines=tree-digest:1,container-image:1,attestation:1` | Golden test comparing old and new `--bracket-digest` output |
| A9 | A format-2 witness closed by a statusgen from before the release | The close step refuses | A compatibility note in the release check, run against the previous pinned binary |
| A10 | `Service-Env: row=1 service=pg-local ASSAY_TEST_DOCKER_HOST=inherited`, or a `Service-Env:` name that row 1's tag does not declare | Refusal (amended D1: those values are always scrubbed, so naming one means the scrub failed or the line is forged). The `DOCKER_` name is refused at close and at credit; the undeclared name at credit, which has the tag | `findContainerBlock` test; `spanServiceProblem` test |
| A11 (S2) | The run is attested at `source=R`, where row 1 is tagged `service:pg-local`. Its span lacks `Service-Teardown:`. After the run, a commit drops row 1's Env tag (or declares an extra name), and credit runs on the edited brief | `credit=not-credited`. The map read at `R` still requires the teardown, and the current Env differs from it, so the reason names row 1 and the drift. The edit cannot relax the requirement | Credit fixture with a two-commit git history; the same fixture through `creditAcceptanceRuns` with the edited text as `protectedVerify` |
| A12 (S1, per the O4 ruling) | A tagged row 1 in a format-1 bracket (no service lines), tested for the key O4 chooses only. Case (i): the chosen key's fact is at or after the writer. Case (ii): that fact is older. Under (d), the fact is the writer identity in the dispatcher record, and two more cases apply. Case (iii): the span's `Container-Image:` per-platform digest equals none of the record's per-platform digests, naming an older or a newer image. Case (iv): the record carries no writer identity | Under (d): (i) `credit=not-credited`, naming row 1 and the missing service lines; (ii) credited as today; (iii) `credit=not-credited`, naming the disagreement between the span and the recorded identity; (iv) a format-2 span bound to such a record is `credit=not-credited`, naming the missing writer identity; a format-1 row is credited as today if the ruling accepts the residual; if it binds the absent branch to a creation-time fact, a format-1 row is credited as today only where that fact places the run before the field shipped, and `credit=not-credited` otherwise. Under (b) or (c): (i) and (ii) as under (d). Under (a): (i) and (ii) credited as today. If the O4 ruling sets aside a landing-date key, moving the landing date earlier or later changes no result | Credit fixture per case for the chosen key, including, under (d), a fixture whose span names an older image than the record, one whose span names a newer image, one whose record has no writer identity, and, for the rule the ruling chooses, one whose span made after the field shipped names a record without it; a deskkit test in which the home tree, at a change head that edits the verify-runner pin, names a different image from the dispatcher's released value, and the record carries the released value; deskkit tests that prepare refuses when the released value is absent, unreadable or malformed, when the binary is a non-release build, when the executable path cannot be resolved, when the value or its directory has a wrong owner or a writable mode, and when an environment-named directory holds a different value from the one beside the resolved executable; installer tests that an asset whose digest differs from the pin line's or the attestation's is refused, and that a checksum fetched beside the asset is not accepted as the expected digest; if the landing-date key is set aside, a test that varies only the Evidence row's Date cell and asserts the same result |
| A13 (S3) | A cross-repository source-only pass whose selected run has a matching bracket, row 1 tagged at the `tracking-source=` revision, and no `Service-Teardown:` | `coverageCrossSource` holds, with an `AcceptanceProblem` naming row 1. The row is not covered | `crossCoverageSpan` unit test with a row map; a coverage fixture over a two-repository layout |
| A14 (S2) | The brief cannot be read at the bound revision (a shallow clone, or the brief path absent there) | `credit=not-credited`, with a reason naming the unreadable revision. Never credited on the current text | Credit fixture with the revision missing from the object store |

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
  on old writers and close steps (A9). There are two fail-open paths. An old
  `--bracket-digest` reader is one, and the release pairing closes it (rule 3). The S1
  format-1 fall-back is the other, and no pairing closes it: a tagged service row in a
  format-1 bracket stays credited until O4 is ruled. It stays open under (a), (b) and
  (c), since neither (b) nor (c) closes S1 (see "Migration from D4=A"), and under (d) with
  the accept answer to O4's sub-question. Only (d) with the bind answer closes it, and
  only where the field's source meets the properties in (d). An old skill or prompt landing check fails
  closed on the extended `span-lines=` form, and the plugin pairing (rule 4) closes it.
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
| O4 | After the release, what happens to a tagged service row in a format-1 bracket (cell note only)? Revised for S1. | The driver | (a) Credit as today: format 1 stays valid indefinitely. (b) Refuse when the attested source revision descends from the format-2 writer's commit. (c) Refuse when the span's `Container-Image:` is the first format-2 verify-runner image or a later paired one. (d) Refuse when the writer identity in the dispatcher record that `record()` reads is at or after the format-2 writer, and refuse a span whose `Container-Image:` differs from it. A record with no writer identity is treated as pre-cutoff: a format-2 span bound to it is `credit=not-credited`, and a format-1 row bound to it is credited as today. Sub-question: does the absent branch bind to a fact fixed when the record is created, which the judged run cannot choose, or is the residual accepted? A span can name a record written before the field shipped, and a dispatcher on an older pin can write one after the release. The desk also asks the driver to set aside a cutoff keyed on the landing date, because the lander sets that date after the run (S1); that is part of this ruling, not recorded here. | (d). Neither (b) nor (c) closes S1, and neither would an open-step receipt or a host-run admission check, since the bracketing host of the judged run produces both: (b) binds the deliverable, not the writer, and never fires outside the repository that carries statusgen; (c) keys on a host-supplied value checked for shape only (see "Migration from D4=A"). Under (d), rows whose recorded identity predates the writer, or whose record has none, keep (a), so old Evidence stays valid. (d) closes S1 only if the sub-question binds the absent branch to such a fact, which the desk recommends, and the field's source meets the properties in (d); if the residual is accepted, any span naming a field-less record keeps (a). |
| O5 | Should `Service-Image:` carry the server version? | The bracket format owner | (a) No: under D3 the version follows from the image digest. (b) Add `version=<semver>`. | (a). A version string is free text a forged run could set. The digest already pins it. |
| O6 | Is `Service-Env:` a separate line, or folded into `Service-Teardown:`? | The bracket format owner | (a) A separate line, absent when the row received no declared `ASSAY_TEST_*` variable. (b) Fold the origins into `Service-Teardown:`. | (a). Each line keeps one meaning, and its regex stays simple. |
| O7 | Should cross-repository coverage authenticate the `tracking-source=` revision it reads the Env map at? Added for S2 and S3. | The driver | (a) No: coverage stays an applicability observation, and its bound revision is as trustworthy as the marker. (b) Route coverage's revision through the same `record()` check credit makes. | (a) while coverage carries no credit weight, since the gap predates this spec. If coverage carries credit weight, this becomes blocking and (b) is required. Whether it does today is not settled here. (b) would also reach a read that exists today: the same `tracking-source=` sets the acceptance definition revision that Expect is read at (`statusgen/coverage_crossrepo.go:83`) and the host-row tracking check (57). That part is pre-existing; it is a linked follow-up to file, not a fix in this spec. |

## Next authorized step

When the driver rules on O1 to O7, a brief author can decompose this spec. The likely split
is three parts, and a fourth under (d):

- the statusgen change (writer, readers, `spanServiceProblem` on all three readers that
  judge credit (`credit()`, `creditAcceptanceRuns`, `crossCoverageSpan`), the Env map read
  at the bound revision (S2), read after `record()` on `--credit` and after that run's
  `cc.credit()` on acceptance-route credit, the format-1 cutoff on the key O4 chooses if it
  adopts one, held-scan and docs) with its acceptance fixtures;
- the verifier prompt, the verify loop's inline clause and probe with their sync tests, the
  `deskevidence` format-2 landing fixture, and the paired image release;
- the plugin bundle change: the verify-desk and review-desk landing wording, the
  regenerated `.cursor` copies, and the plugin version paired with that statusgen release
  in `paired-versions.yaml`;
- under (d), the dispatcher-side change: the image-digest field in deskkit's record
  binding (`tools/desk/internal/deskkit/verifierattestation.go:381`,
  `verifiercrossrepo.go:264`, on `deskcore/attestation/attestation.go:36-51`), the
  per-platform digests from a release asset, never from the checked-out tree, verified at
  install, read beside the resolved running executable, and refused by non-release builds
  and when absent or unreadable (properties 1 to 5 in (d), all new work), the deskkit
  tests for each of those and for a change that edits the verify-runner pin, the reader-parity fixture in
  `statusgen/testdata/credit-records/`, and, if the O4 sub-question binds the absent branch to a
  creation-time fact, that fact and its check.

All four, the fourth only under (d), ship under the pairing rules above. The Env grammar change that lets a
`service:` tag declare an `ASSAY_TEST_*` name is not in this split: it belongs to the #8273
lane under amended D1.

Until then, the #8273 first slice proceeds under D4=A, and this document grants no
implementation authority for the span-lines format. The lane's own briefs, authored under
the #8271 rulings, ship on witness cells under D4=A, as this section allows. They do not
rule O1.
