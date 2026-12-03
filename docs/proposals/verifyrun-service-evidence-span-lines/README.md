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
    (`statusgen/verifieradmission.go:44-68`, `statusgen/verifyrun.go:3262-3269`).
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
  (`creditAcceptanceRuns`, `statusgen/acceptanceroutecredit.go:19`).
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
  - the pr-review-desk skill, `plugins/assay/skills/pr-review-desk/SKILL.md:1193`, and its
    generated copy `.cursor/skills/pr-review-desk/SKILL.md:1194`;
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
  row's tag declares. `spanServiceProblem` takes the row map as an argument. `--credit`
  builds it from `briefSectionsOf` and `verifyRowTable` over the same brief text it already
  reads. Acceptance-route credit builds it from the protected Verify definition it is
  passed.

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
| Credit, `credit()` (`statusgen/containercredit.go:227-255`) | Build the row map from `briefSectionsOf` (`statusgen/verifyrun.go:1727`) and `verifyRowTable` (`statusgen/verifyrows.go:1130`) over the brief text it already holds, and call `spanServiceProblem`. Any problem makes the result `creditNot`, naming the row and the rule. | Credits the bracket without checking service evidence. |
| Acceptance-route credit, `creditAcceptanceRuns` (`statusgen/acceptanceroutecredit.go:19`, its `bracketChecks` loop at 43-47) | Build the row map from the `protectedVerify` argument and call `spanServiceProblem` for each selected run's bracket, as `credit()` does. | Credits the run without checking service evidence. |
| Cross-repository coverage, `crossCoverageSpan` (`statusgen/coverage_crossrepo.go:118-131`, calling `bracketChecks` at 119) | None. It reads verdicts through `bracketChecks`. | Unaffected. |
| Held-scan allow-list, `heldWitnessTrailerRes` (`statusgen/heldscope.go:1699-1707`), reached through `heldScanScope` by `statusgen/humangatewitness.go:37,248` and `statusgen/verifyissues.go:1019` | Add the three anchored regexes. | `heldWitnessTrailerEnd` (1710-1737) stops at the first service line, and that line "still counts against the entry (heldScanScope)". Conservative and visible. |
| Lint of the Env grammar (`statusgen/rowclass.go:350-391`) | None here. Admitting declared `ASSAY_TEST_*` names on a `service:` tag is the #8273 lane's change under amended D1. | Unaffected. |
| Verifier prompt (`tools/desk/cmd/deskdispatch/references/verifier-prompt.md:84`) | It hard-codes `span-lines=tree-digest:1,container-image:1,attestation:1` as the landing check. Change it to accept the three-count form, or that form followed by the three service counts. | An old prompt tells the verifier that a bracket with service counts is "other `span-lines`", so the row is treated as not attested. Fail-closed. |
| Verify loop inline prompt clause (`tools/desk/cmd/verifyloop/dispatch.go:337`) and its requirement probe (`dispatch.go:125`) | Change the clause to the prompt's new wording, verbatim. `TestLoopCarriesAcceptanceClauses` (`dispatch_sync_test.go:395`) compares the full clause with the kit, so the clause and the prompt change in one commit. Change the probe string with them; `TestDispatchRequirements_CarriageHoldsInRenderedPrompt` (`dispatch_sync_test.go:317`) requires it in the rendered prompt. | An old loop prompt carries the old three-count check, with the same fail-closed effect as an old verifier prompt. |
| verify-desk skill landing check (`plugins/assay/skills/verify-desk/SKILL.md:200`) and its generated copy (`.cursor/skills/verify-desk/SKILL.md:201`) | Accept the three-count form, or that form followed by the service counts, with the same wording as the prompt. Regenerate the `.cursor` copy from the bundle; the CI drift check (`.github/workflows/ci.yml:593-596`) fails if it is not. | An old skill body tells the verify-desk that a format-2 bracket fails its landing check, so the row is not landed as attested. Fail-closed, but it blocks honest rows until the plugin ships. |
| pr-review-desk skill (`plugins/assay/skills/pr-review-desk/SKILL.md:1193`) and its generated copy (`.cursor/skills/pr-review-desk/SKILL.md:1194`) | Same change as the verify-desk skill. | An old skill body documents only the three-count form, so a reviewer meets a `span-lines=` form it does not describe. Its credit rule reads `verdict` and `credit`, not the counts, so the effect is a confusing line, not a false credit. |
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

1. One release ships the writer, `findContainerBlock`, `spanServiceProblem`, the held-scan
   regexes, the verifier prompt and the verify loop's inline clause and probe together.
   The writer stays inert until a row is tagged `service:<name>` and runs under the D3
   lane.
2. The verify-runner image that carries the new writer is built from that release's
   statusgen and pinned in the same change as the host statusgen pin. A host with an older
   statusgen refuses to close the bracket (see the table). That fails closed, but an
   operator sees it as a mysterious refusal, so the pin moves together.
3. The landing desk runs `--bracket-digest --credit` from a statusgen at or after that
   release. An older reader's silent pass, shown in the table, is the one fail-open path.
   It is closed by the pin, not by the format.
4. The plugin bundle that carries the new verify-desk and pr-review-desk landing wording,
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
change, because the span bytes do not change. Their credit does not change either:
`spanServiceProblem` applies only to brackets that carry at least one service line, and
O4 records the choice for a tagged row in a format-1 bracket. A row re-verified after the
release is witnessed again, and gets span lines.

**Wait or ship first (O1).** The lane can ship on witness cells under D4=A and migrate
later, or it can wait for this spec. That choice is the driver's.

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
  reader, closed by the release pairing. An old skill or prompt landing check fails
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
| O4 | After the release, what happens to a tagged service row in a format-1 bracket, with cell note only, landed after the release? | The driver | (a) Credit as today: format 1 stays valid indefinitely. (b) Refuse credit for rows landed after a cutoff date. | (b), with the cutoff at the paired release's pin date. Rows landed before it keep (a). Old Evidence stays valid, and new rows cannot skip the stricter check. |
| O5 | Should `Service-Image:` carry the server version? | The bracket format owner | (a) No: under D3 the version follows from the image digest. (b) Add `version=<semver>`. | (a). A version string is free text a forged run could set. The digest already pins it. |
| O6 | Is `Service-Env:` a separate line, or folded into `Service-Teardown:`? | The bracket format owner | (a) A separate line, absent when the row received no declared `ASSAY_TEST_*` variable. (b) Fold the origins into `Service-Teardown:`. | (a). Each line keeps one meaning, and its regex stays simple. |

## Next authorized step

When the driver rules on O1 to O6, a brief author can decompose this spec. The likely split
is three parts:

- the statusgen change (writer, readers, `spanServiceProblem` on both credit paths,
  held-scan and docs) with its acceptance fixtures;
- the verifier prompt, the verify loop's inline clause and probe with their sync tests, the
  `deskevidence` format-2 landing fixture, and the paired image release;
- the plugin bundle change: the verify-desk and pr-review-desk landing wording, the
  regenerated `.cursor` copies, and the plugin version paired with that statusgen release
  in `paired-versions.yaml`.

All three ship under the pairing rules above. The Env grammar change that lets a
`service:` tag declare an `ASSAY_TEST_*` name is not in this split: it belongs to the #8273
lane under amended D1.

Until then, the #8273 first slice proceeds under D4=A, and this document grants no
implementation authority.
