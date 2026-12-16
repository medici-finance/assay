---
id: DR-desk-containers-27
date: "2026-11-29"
title: "PostgreSQL on Kubernetes through CloudNativePG as briefed: an opt-in component, standalone per-cell Database and DatabaseRole objects, out-of-band Secrets, plugin backups, and a migration that never loads cell data as the superuser"
consequence: major
decided-by: "human:<name>"
ruling: "https://github.com/medici-finance/assay/issues/7875#issuecomment-7777905106"
alternatives:
  - "Per-cell roles in the shared Cluster's spec.managed.roles — ruled out by the brief: every cell add or remove edits the one cluster definition, and a role there has no reclaim policy of its own."
  - "An init Job that creates each cell's database and role — ruled out by the brief: it is imperative and nothing reconciles it."
  - "The in-tree spec.backup.barmanObjectStore backup stanza — ruled out by the brief: deprecated in CloudNativePG 1.30 and to be removed in 1.31.0; backups go through the Barman Cloud Plugin's ObjectStore instead."
  - "volumeSnapshot backups — ruled out by the brief: they need a CSI snapshot class the example cannot assume."
  - "bootstrap.initdb.import as the primary migration path — ruled out by the brief: it runs only when a Cluster is created, so it cannot add a cell to a running cluster, and it needs network reach from the cluster to the host's loopback-only server. The runbook may mention it for a first, all-cells cutover into a new cluster."
  - "Restoring the cell's dump as the in-pod or network superuser (pg_restore -U postgres) — ruled out by the brief: a cell-owned SECURITY INVOKER function in a CHECK constraint would run as the superuser, and SET ROLE alone does not stop it because the function can RESET ROLE."
  - "Moving a live local data directory onto a network volume and calling that a migration — ruled out by the brief's source architecture documents."
  - "Changing the brief's layout so the postgres and postgres-networkpolicy components render a pod spec, to satisfy the existing MPTCP control test — ruled out by item 3 of the ruling (option A): the components keep their briefed shape and the test is changed instead, under the conditions stated in the body."
accepted:
  - "Isolation between cells is the database layer's only (REVOKE CONNECT, TEMPORARY FROM PUBLIC per database, plus object ownership). The credential layer is no stronger: every cell's role Secret sits in one namespace, so any identity that can read Secrets there can read every cell's password."
  - "The in-pod postgres socket session reached through pods/exec, pods/attach or pods/ephemeralcontainers is a superuser path whatever enableSuperuserAccess says. RBAC that keeps those verbs, Secret reads and pod creation to the operator is the single control; there is no second layer inside this brief, and the documentation says so."
  - "The object-store credential must be scoped to its one bucket and prefix, because that bucket holds every cell's data and WAL. Where the pinned plugin release does not support server-side encryption, backups sit unencrypted at the object-store layer, and the documentation says so."
  - "No zero-loss claim: the recoverable point is the last archived WAL segment, bounded on a quiet database by the archive timeout. Replicas do not replace backups, and three instances on one node or zone do not survive losing it unless the overlay sets anti-affinity on a real failure domain."
  - "Both reclaim policies are retain and the migration never drops the source database, so removing a cell from Git or finishing a migration leaves roles and data in place for the operator to retire by hand."
  - "Admission stays closed until the operator acts: the migration script never sets login true, and a restored cluster's cell roles stay at login false until the consumer's reconcile procedure has run and the operator flips them in Git."
  - "Independent verification of the implementation and final acceptance remain open, exactly as the ruling states. This design approval supplies neither."
---

**Version 3 (2026-12-16).** The [driver confirmed the December 14 clarification](https://github.com/medici-finance/assay/issues/7875#issuecomment-7777905106)
for `assay:assay:desk-containers:b-27@3`. This approval covers the design and
implementation scope. Independent verification and final acceptance remain open.

**Clarification (2026-12-14).** The [driver's later ruling](https://github.com/medici-finance/assay/issues/7875#issuecomment-7708399098)
keeps the entire automated migration, WAL archiving, backup and second-cluster
recovery drill in this brief. The disposable kind overlay uses RustFS 1.0.6
pinned by digest as recorded in [issue 7887](https://github.com/medici-finance/assay/issues/7887). The drill must use synthetic credentials
and data, refuse existing contexts and tear down its own cluster. All four
mutations, isolation and custody checks remain required. Verification, readiness
and final acceptance remain independent of this implementation approval.

**Ruling recorded (2026-11-29): approve as briefed.** The driver (`human:<name>`) ruled in a
[comment on issue 7875](https://github.com/medici-finance/assay/issues/7875#issuecomment-7257175435),
posted under the driver's own login on 29 November 2026 at 14:16:27 UTC and not edited
since. Its item 2 approves `DR-desk-containers-27` for `desk-containers/27` as briefed in
the brief's earlier decision issue,
[issue 2957](https://github.com/medici-finance/assay/issues/2957), and asks for this record,
a link to it from the brief, and the decision-gate marker for this record in the body of
issue 7875. That marker is in place. The same comment says that independent verification
and final acceptance are still required.

Issue 2957 had already been answered "approve as briefed" (option 1) on 22 October 2026,
but that answer names neither the brief nor a design record, so the design-approval gate
could not resolve it. The original and clarifying rulings name both. This record carries both
into the register for the lifecycle's design-approval gate (`spec/lifecycle-v1.md` §4.4).
It is not a new decision.

## The decision

The brief is
[`docs/streams/desk-containers/brief-27-cnpg-kubernetes-postgres.md`](../desk-containers/brief-27-cnpg-kubernetes-postgres.md).
Its Context facts are the approved design. In summary:

- **Shape.** An opt-in Kustomize `kind: Component` holding namespaced resources only, beside
  brief 06's base, which stays untouched. A second opt-in component holds one `NetworkPolicy`.
  A reference overlay lists the base and the component. Installing the operator, the plugin
  and cert-manager is cluster-scoped, so the component leaves it to the adopter.
- **Cluster.** One CNPG `Cluster` with `enableSuperuserAccess: false`, CNPG's default server
  TLS, and a `hostnossl ... reject` rule where the pinned release orders user rules ahead of
  its own final rule. Versions are pinned and the operand image is pinned by digest. Each pin
  and field is re-established from the release at implementation, and any difference from the
  brief is recorded in the PR body.
- **Per cell.** A standalone `Database` and `DatabaseRole` with no superuser, createdb,
  createrole, replication or bypassrls attributes, a connection limit, a `basic-auth` password
  Secret, and `retain` reclaim policies. One SQL step revokes `CONNECT` and `TEMPORARY` from
  `PUBLIC`, and an isolation check detects a cell added without it.
- **Secrets out of band.** Role and object-store Secrets are created by the operator. The
  repository holds placeholder shapes only, kept out of the build.
- **Backups.** The Barman Cloud Plugin's `ObjectStore` with continuous WAL archiving and a
  daily `ScheduledBackup` using `method: plugin`. Recovery creates a new `Cluster` with every
  cell role at `login: false`.
- **Migration from the local server, one cell at a time.** Pin compatible versions, quiesce
  admission, declare the recovery point, load the data as the one-shot non-superuser
  `assay_restore` behind an ordered teardown and through a separately scoped kube identity,
  validate, then switch endpoints. Reconcile and reopen are operator steps the script prints
  and does not perform.

## Related rulings in the same comment

The same comment rules on two items that belong to other work. This record does not decide
them:

- **Item 1, publishing route: option A.** The secret-scan rule is fixed so a Kubernetes
  Secret's data check is scoped to its own document. The implementation branch is published
  through the normal route only after a pinned release carries that fix and the full scan
  has run.
- **Item 3, the MPTCP control test: option A.** The postgres and postgres-networkpolicy
  components may render resources with no pod spec. The test renders them with kustomize
  installed and requires a successful, nonempty render. The MPTCP check stays on every
  rendered pod spec, including any these components gain later. A workload-bearing root that
  renders zero workloads must still fail. This record names it only because it keeps the
  briefed layout. The test change is its own reviewed work.

## What this record does not decide

It does not approve the implementation. It does not
fill the brief's Evidence or move its status. It does not rule on the dependency risk summary
for the pinned components, which is a separate admission. In the register's own terms, it
records that alternatives were weighed and names a human approver. Whether the implementation
matches the design is for the review gate, and the brief's Verify table, including the
throwaway `kind` drill and its four mutations, is the change's own validation.
