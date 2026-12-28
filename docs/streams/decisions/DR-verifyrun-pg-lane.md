---
id: DR-verifyrun-pg-lane
date: "2026-12-03"
title: "Admitted Verify rows that need PostgreSQL get a disposable per-row server inside the witness Job's namespace, with only tag-declared values unscrubbed"
consequence: major
decided-by: "human:ian"
ruling: "https://github.com/medici-finance/assay/issues/8271#issuecomment-7398004848"
alternatives:
  - "Carve out the whole ASSAY_TEST_* prefix from the admitted-run scrub, inherited or generated (the original D1 ruling): superseded by the D1 amendment, because a prefix carve-out lets an undeclared or inherited value, ASSAY_TEST_DOCKER_* included, reach an admitted row."
  - "Add back only the one name ASSAY_TEST_POSTGRES_DSN with a generated value (the first D1 option): superseded by the prefix carve-out and then by the amendment, which ties the add-back to the names a row's own service:<name> Env tag declares."
  - "Run PostgreSQL as a container on the run's private network or as a sidecar in the row's Job (D3, the issue's shape): ruled out because it needs the container engine's socket in the witness container or a second interface across the netns boundary, which rewrites the netns isolation proof and changes the Job spec, its pod security posture and its NetworkPolicy review; a sidecar also lives for the pod, not the row."
  - "Record service evidence as new bracket span lines (Service-Image:, Service-Teardown:) in the first slice (D4): not taken now, because it changes the bracket's span-lines contract and every landing check. It is the long-term option, specified separately in docs/proposals/verifyrun-service-evidence-span-lines/README.md, with its own open decisions."
  - "Give the fixture role CREATEDB only (D5, the issue's wording): ruled out because the CI fixture drops owned assay_role_* roles and graph-execution/41 row 8 tests role grants, so CREATEDB alone would leave those rows unrunnable."
  - "Fetch or install PostgreSQL at run time (D6): ruled out because admitted rows run offline; the binaries must already be in the digest-pinned verify-runner image."
accepted:
  - "An admitted row may now receive a credential other than the verifier's read-only forge credential path: a generated per-row database credential, bounded to that row's own server, in the redaction set and destroyed at teardown."
  - "The admitted-run scrub gains a declared exception: the names a row's own service:<name> Env tag declares are left unscrubbed on that row only. ASSAY_TEST_DOCKER_* and any undeclared ASSAY_TEST_* value stay scrubbed."
  - "The verify-runner image grows a third-party dependency (PostgreSQL server binaries from distribution packages), which widens the supply chain of the hermetic verification control; the risk-summary issue and the admission record come before install."
  - "The host lane stays could-not-check for these rows. Only the witness Job lane can credit them, and tagged rows run one at a time while a service is up."
  - "Held briefs change their approved Verify tables through acceptance transitions after the lane ships; a brief already done reopens to awaiting verification until its re-run."
---

The driver [ratified this design record](https://github.com/medici-finance/assay/issues/8271#issuecomment-7398004848) for verifyrun-services/01 through /05. The ratification covers D1 through D7, including the D1 amendment and D3 clarification. Each brief retains its implementation and verification gates.

The design and its threat model are in
[docs/proposals/verifyrun-disposable-postgres/README.md](../../proposals/verifyrun-disposable-postgres/README.md).
The rulings, quoted as written:

- **D1, as amended** (supersedes the original D1 below):
  https://github.com/medici-finance/assay/issues/8271#issuecomment-7388359987
  > D1 amended (medici-finance/assay#8273): A. The admitted run leaves unscrubbed only the
  > environment variables a row's own service:<name> Env tag declares, and only on rows
  > carrying that tag. ASSAY_TEST_DOCKER_* and any undeclared ASSAY_TEST_* value are always
  > scrubbed. Supersedes the prefix carve-out in issuecomment-7386971660.
- **D1, original (superseded):**
  https://github.com/medici-finance/assay/issues/8271#issuecomment-7386971660
  > D1 ruling (medici-finance/assay#8273): carve out the ASSAY_TEST_* prefix. Any environment
  > variable whose name starts with ASSAY_TEST_ is not scrubbed by the admitted run, whether
  > inherited or generated. Supersedes the single-name option.
- **D2:**
  https://github.com/medici-finance/assay/issues/8271#issuecomment-7387005341
  > D2 ruling (medici-finance/assay#8273): A. An admitted row may receive a generated per-row
  > database credential: one per row, valid only on that row's own server in its namespace,
  > in the redaction set, destroyed at teardown.
- **D3:**
  https://github.com/medici-finance/assay/issues/8271#issuecomment-7387099239
  > D3 ruling (medici-finance/assay#8273): A. The disposable server runs inside the row's own
  > network namespace, in the witness Job lane only; the host lane stays could-not-check for
  > these rows. No container, sidecar, or engine socket; netns isolation unchanged.
- **D3 clarification:**
  https://github.com/medici-finance/assay/issues/8271#issuecomment-7387431495
  > D3 clarification (medici-finance/assay#8273): A. In the witness Job the server runs in the
  > run's shared network namespace, one server per tagged row, started before and torn down
  > before the next row starts; rows do not run concurrently while a service is up.
- **D4:**
  https://github.com/medici-finance/assay/issues/8271#issuecomment-7387134448
  > D4 ruling (medici-finance/assay#8273): A. Service evidence (image digest, teardown result,
  > ASSAY_TEST_* value origins) goes in the row's existing witness cells; no bracket
  > span-lines change.
- **D5:**
  https://github.com/medici-finance/assay/issues/8271#issuecomment-7387390762
  > D5 ruling (medici-finance/assay#8273): A. The fixture role on the disposable server is
  > CREATEDB CREATEROLE NOSUPERUSER.
- **D6:**
  https://github.com/medici-finance/assay/issues/8271#issuecomment-7387470002
  > D6 ruling (medici-finance/assay#8273): A. Add PostgreSQL server binaries to the
  > verify-runner image from the distribution packages, pinned through the image digest; the
  > risk-summary issue and admission record come first, before install.
- **D7:**
  https://github.com/medici-finance/assay/issues/8271#issuecomment-7387492669
  > D7 ruling (medici-finance/assay#8273): A. Held briefs gain the
  > service:disposable-postgres Env tag per brief, each through the existing
  > acceptance-transition route, after the lane ships.

**D7 extension for graph-execution/41.** The driver
[approved the execution design](https://github.com/medici-finance/assay/issues/8271#issuecomment-7962166099)
for verifyrun-services/05. Checks 1, 2, 4, 5 and 8 use disposable PostgreSQL.
Check 7 runs with the DSN unset. The container must compare the seven original
obligations at the delivery parent and head, retain the results and use a fresh
instance for each database execution. An unavailable service leaves the
comparison unproven. The supplemental runtime grants check needs a separate
result at head and earns no acceptance credit.

The [records conversion](https://github.com/medici-finance/assay/pull/9787)
already declared the service on these five checks. Its runner treats check 8
as an ordinary check of a risk-bearing brief. The execution design does not
authorize an exception to the current gate. Keep the [amendment](https://github.com/medici-finance/assay/issues/9588)
open until that difference is resolved. Approval of the landed change and
fresh independent verification remain separate requirements.

**Not decided here.** The span-lines evidence format
([docs/proposals/verifyrun-service-evidence-span-lines/README.md](../../proposals/verifyrun-service-evidence-span-lines/README.md))
keeps its open decisions O1–O6, revised in medici-finance/assay#8326; D4 settles only that
the first slice records evidence in witness cells. Whether an Env-only acceptance transition
may add a missing Env column (verifyrun-services/04), and whether undelivered briefs take the
tag as a `version:` bump rather than a transition (verifyrun-services/05), are open readings
in those briefs, not rulings recorded here. The D6 risk-summary issue and admission record
are acts still owed before verifyrun-services/01 installs anything.
