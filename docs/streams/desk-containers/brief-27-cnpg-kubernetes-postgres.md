---
brief: assay:assay:desk-containers:27
title: "PostgreSQL on Kubernetes with CloudNativePG — a Kustomize component with one Cluster, a database and role per cell, out-of-band Secrets, object-store backups, and the explicit local-to-CNPG migration procedure"
why: >-
  The non-CI target runs each cell's operational state in PostgreSQL in local Docker first,
  then on CloudNativePG. Brief 26 ships the local profile. This brief ships the cluster profile:
  an opt-in Kustomize component beside brief 06's base, with a CNPG `Cluster`, one `Database`
  and one `DatabaseRole` per cell, Secrets created out of band, scheduled backups with WAL
  archiving to an S3-compatible object store, and the explicit migration from the local server
  that the target names: pin compatible versions, quiesce admission, migrate at a declared
  recovery point, validate, switch endpoints, reconcile, and only then reopen admission.
wave: 4
depends: ["desk-containers/06", "desk-containers/26"]
unblocks: ["desk-containers/29", "cell-api/05", "desk-containers/43"]
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  This brief designs the custody of new credentials on a cluster: one role Secret per cell,
  and an object-store credential for backups that hold every cell's data. Its migration
  restores a dump of a database the cell controls into the target server. The stream classes
  credential custody as sensitive (`containers/secrets.md`: App-PEM custody is
  sensitive-data; brief 02 is `gate: human`). The human confirms: no Secret or credential
  value is in the build; the backup credential is scoped to its bucket; the migration never
  runs cell-controlled code as the superuser, and its one-shot role cannot outlive it; no
  cell or restore identity holds `pods/exec` or Secret reads in the namespace; and the
  isolation boundary carried over from brief 26 is stated at the database layer.
issues: []
design: DR-desk-containers-27
decision-issue: 7875
ruling: "https://github.com/medici-finance/assay/issues/7875#issuecomment-7777905106"
schema: brief-v2
version: 6
authored: 2026-10-14 by the-desk (assay:author-brief, opus-5.5; requested by the driver)
sources:
  - "Driver request 2026-10-13: CloudNativePG on Kubernetes — a CNPG Cluster manifest beside brief 06's Kustomize manifests, per-cell databases and roles, Secrets out of band, backups to an example S3-compatible endpoint, and the explicit local-to-CNPG migration procedure"
  - "docs/proposals/non-ci-architecture/14-storage-forge-graph.md lines 11, 13, 15, 44 and 56 — HA needs failure domains and replication does not replace backups; per-cell database and restricted role; the migration steps and the network-volume prohibition; no zero-loss claim; restore must leave admission paused"
  - "docs/proposals/non-ci-architecture/15-regression-from-day-one.md line 62 — local Docker state moves to CNPG with a compatible schema/extension set, a validated recovery point, a paused handover and no admission before reconciliation"
  - "docs/proposals/non-ci-architecture/11-target-architecture.md §\"State has explicit homes\" (currently lines 229 and 233) — local Docker then CloudNativePG; per-cell databases and roles; the administrator stays trusted"
  - "docs/streams/desk-containers/brief-06-k8s-manifests.md (the `containers/k8s/` base and its overlay boundary), brief-12-unattended-tick-mode-cronjob-component.md (the `components/` + `overlays/` shape), brief-13-argo-cd-install-example.md (kubeconform against the CRDs catalog; the throwaway `kind` flow row)"
  - "docs/streams/desk-containers/brief-26-local-docker-postgres.md — the source server, the name mapping, `backup.sh`, `check-isolation.sh`, `provision-cell.sh --disable-login`, and the `CELL_DB_DSN` / `CELL_DB_PASSFILE` keys this brief's migration switches"
  - "CloudNativePG v1.30.1 (2026-09-23) release manifest `cnpg-1.30.1.yaml` and docs/src/release_notes/v1.30.md, fetched 2026-10-13: default operand `18.6-system-trixie`; PostgreSQL 14–18 supported; Kubernetes 1.34–1.36; new standalone `DatabaseRole` CRD (passwordSecret, login, createdb, createrole, superuser, replication, bypassrls, connectionLimit, inRoles, ensure, databaseRoleReclaimPolicy retain|delete, immutable cluster reference); `Database` CRD (cluster, name, owner, ensure, databaseReclaimPolicy, schemas, extensions); in-tree `.spec.backup.barmanObjectStore` deprecated and to be removed in 1.31.0; `bootstrap.initdb.import` microservice and monolith types"
  - "Barman Cloud Plugin v0.15.1 (2026-09-30) release manifest, fetched 2026-10-13: `ObjectStore` (barmancloud.cnpg.io/v1) with endpointURL, s3Credentials and retentionPolicy; needs CNPG ≥ 1.26 and cert-manager; wired with `spec.plugins` (`barman-cloud.cloudnative-pg.io`, `isWALArchiver: true`, `barmanObjectName`) and `method: plugin` backups"
  - freshness-checked 2026-10-14 @ bcc02252e (origin/main) — no `containers/k8s/` tree (brief 06 todo), no CNPG or PostgreSQL manifest anywhere, no `docs/postgres.md` (planned)
domain: complicated
outcome: none
consumers:
  - "docs/postgres.md (Kubernetes profile, backup and recovery, and local-to-CNPG migration runbook): fixed-here"
  - "docs/docker.md (Kubernetes section gains a one-line pointer to the PostgreSQL component): fixed-here"
files:
    - containers/k8s/components/postgres/kustomization.yaml
    - containers/k8s/components/postgres/cluster.yaml
    - containers/k8s/components/postgres/objectstore.yaml
    - containers/k8s/components/postgres/scheduledbackup.yaml
    - containers/k8s/components/postgres/cell-example-cell.yaml
    - containers/k8s/components/postgres/secret.example.yaml
    - containers/k8s/components/postgres-networkpolicy/kustomization.yaml
    - containers/k8s/components/postgres-networkpolicy/networkpolicy.yaml
    - containers/k8s/overlays/postgres/kustomization.yaml
    - containers/k8s/overlays/postgres-kind/kustomization.yaml
    - containers/postgres/migrate-cell.sh
    - containers/postgres/kind-drill.sh
    - docs/postgres.md
    - docs/docker.md
    - changelog/desk-containers-27-cnpg-postgres.md
checks:
  - id: "1"
    class: host
    run: kubectl kustomize containers/k8s/overlays/postgres > /dev/null
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the reference overlay builds (needs brief 06's base)
  - id: "2"
    class: host
    run: 'kubectl kustomize containers/k8s/overlays/postgres | grep -c -e ''^kind: Cluster$'' -e ''^kind: ObjectStore$'' -e ''^kind: ScheduledBackup$'' -e ''^kind: Database$'' -e ''^kind: DatabaseRole$'''
    expect:
      - {kind: stdout, op: ==, value: "5"}
    text: one of each in the reference overlay
  - id: "3"
    class: host
    run: out=$(kubectl kustomize containers/k8s/overlays/postgres) && { grep -c 'barmanObjectStore' <<<"$out"; test $? -eq 1; }
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the in-tree backup stanza is absent
  - id: "4"
    class: host
    run: 'kubectl kustomize containers/k8s/overlays/postgres | grep -E ''imageName: ghcr\.io/cloudnative-pg/postgresql:18\.[0-9]+-[a-z-]+@sha256:[0-9a-f]{64}$'' | wc -l'
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: the operand is pinned by digest
  - id: "5"
    class: host
    tags: [dereference]
    run: kubectl kustomize containers/k8s/overlays/postgres | kubeconform -strict -summary -schema-location default -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' -
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`Skipped: 0`. If the catalog lacks a kind (for example the plugin''s `ObjectStore`), add a schema location generated from the pinned release''s CRD manifest and record how; never `-ignore-missing-schemas`. Offline → could-not-check.'
  - id: "6"
    class: host
    run: 'out=$(kubectl kustomize containers/k8s/overlays/postgres) && { grep -c -e ''ghs_'' -e ''ghp_'' -e ''github_pat_'' -e ''sk-ant-'' -e ''PRIVATE KEY'' -e ''kind: Secret'' <<<"$out"; test $? -eq 1; }'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: no Secret and no credential-shaped value in the build
  - id: "7"
    class: host
    run: 'kubectl kustomize containers/k8s/overlays/postgres | grep -c -e ''^kind: Namespace$'' -e ''^kind: CustomResourceDefinition$'' -e ''^kind: ClusterRole$'' -e ''^kind: ClusterRoleBinding$'' -e ''^kind: ValidatingWebhookConfiguration$'' -e ''^kind: MutatingWebhookConfiguration$'' -e ''^kind: StorageClass$'' -e ''^kind: PriorityClass$'' -e ''^kind: APIService$'' -e ''^kind: PersistentVolume$'''
    expect:
      - {kind: stdout, op: ==, value: "1"}
    text: (brief 06's `Namespace`) — the components add no cluster-scoped resource
  - id: "8"
    class: host
    run: shellcheck containers/postgres/migrate-cell.sh containers/postgres/kind-drill.sh containers/postgres/check-isolation.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "9"
    class: model
    tags: [flow, mutation]
    run: containers/postgres/kind-drill.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: exit, op: unknown, value: "3"}
      - {kind: stdout, op: regex, value: '(?m)^ok    Cluster assay-pg is Ready \('}
      - {kind: stdout, op: regex, value: '(?m)^ok    migration validated \(data and extensions\)$'}
      - {kind: stdout, op: regex, value: '(?m)^ok    no role other than postgres has rolsuper on the target$'}
      - {kind: stdout, op: regex, value: '(?m)^ok    assay_restore does not exist in pg_roles and owns nothing \(pg_shdepend\)$'}
      - {kind: stdout, op: regex, value: '(?m)^ok    PostgreSQL refused login as assay_restore on assay-pg \(dropped\): '}
      - {kind: stdout, op: regex, value: '(?m)^ok    the marker table app\.marker holds no marker$'}
      - {kind: stdout, op: regex, value: '(?m)^ok    the teardown ran steps 1-4 in order, none failed$'}
      - {kind: stdout, op: regex, value: '(?s)(?:can-i [^\n]+ as system:serviceaccount:assay-pg:assay-pg-restore: no\n.*?){5}'}
      - {kind: stdout, op: regex, value: '(?s)(?:can-i [^\n]+ as system:serviceaccount:assay-pg:example-cell: no\n.*?){5}'}
      - {kind: stdout, op: regex, value: '(?m)^ok    step 4''s data load ran as assay_restore, .*assay-pg-restore\)'}
      - {kind: stdout, op: regex, value: '(?m)^ok    the source role \S+ is NOLOGIN$'}
      - {kind: stdout, op: regex, value: '(?m)^ok    PostgreSQL refused login as \S+ on assay-pg \(nologin\): '}
      - {kind: stdout, op: regex, value: '(?m)^ok    after login: true, select current_user prints '}
      - {kind: stdout, op: regex, value: '(?m)^ok    check-isolation\.sh --kubectl assay-pg/assay-pg passes$'}
      - {kind: stdout, op: regex, value: '(?m)^ok    the recovered cluster holds the 50 test rows$'}
      - {kind: stdout, op: regex, value: '(?m)^ok    PostgreSQL refused login as \S+ on assay-pg-2 \(nologin\): '}
      - {kind: stdout, op: regex, value: '(?m)^ok    WAL archiving reports success '}
      - {kind: stdout, op: regex, value: '(?m)^ok    kind cluster \S+ deleted$'}
      - {kind: stdout, op: regex, value: '(?m)^ok    no drill volume left '}
      - {kind: lines, op: contains, value: 'kind-drill.sh: every check passed'}
    needs: [containers, cluster, network]
    text: |-
      — in a throwaway `kind` cluster: install cert-manager, CNPG and the plugin at the pinned versions, a disposable RustFS 1.0.6 object store pinned by digest (https://github.com/medici-finance/assay/issues/7875#issuecomment-7708399098), the Secrets with fake values, and `containers/k8s/overlays/postgres-kind`; start a throwaway brief-26 server with one provisioned cell holding test rows and brief 26 row 7's escalation and persistence probe (a cell-owned `SECURITY INVOKER` function, called from a `CHECK` constraint on a table with rows, that grants to `assay_restore`, runs `RESET ROLE`, tries to make the cell role `SUPERUSER`, creates a table, sets `assay_restore`'s password to a value the drill knows, and inserts a marker row); run `migrate-cell.sh` for that cell with `--load-kubeconfig` holding a token for ServiceAccount `assay-pg-restore`; take an on-demand backup; recover a second Cluster from it with `login: false`; delete the kind cluster and the local project
      The output shows: `Cluster` healthy; migration validated (data, extensions); after the migration no role on the target other than the operator-managed superuser has `rolsuper`, `assay_restore` does not exist and owns nothing, a login as `assay_restore` with the probe's password is refused, and the marker table holds no marker; the teardown log shows its four steps in order; for each of `system:serviceaccount:<ns>:assay-pg-restore` (the restore identity) and `system:serviceaccount:<ns>:example-cell` (a cell identity the kind overlay creates with no Role), `kubectl auth can-i --as=<identity> -n <ns>` prints `no` for `create pods/exec`, `create pods/attach`, `patch pods/ephemeralcontainers`, `get secrets` and `create pods`, and step 4's data load succeeded under `assay-pg-restore`; source role `NOLOGIN`; target role cannot log in before the flip and can after; `check-isolation.sh --kubectl` passes; the recovered cluster holds the rows and its cell role cannot log in; WAL archiving reports success. Mutation 1: skip step 2's `--disable-login` — `migrate-cell.sh` must refuse. Mutation 2: make step 4 restore as `-U postgres` — the drill must fail on the `rolsuper` check. Mutation 3: bind the `edit` ClusterRole to `assay-pg-restore` in the namespace in the kind overlay — the drill must fail on the `pods/exec` check. Mutation 4: remove the teardown's `REASSIGN OWNED` / `DROP OWNED` step — `migrate-cell.sh` must exit non-zero naming the `DROP ROLE` step, and the drill must fail on the `assay_restore` check. No docker or kind → could-not-check.
    unmatched:
      - 'Mutation, not run by this command: the four of the text, each in its own run: `containers/postgres/kind-drill.sh --mutation M1` (migrate-cell.sh must refuse), M2 (the rolsuper check must fail), M3 (the pods/exec check must fail) and M4 (migrate-cell.sh must name the DROP ROLE step and the assay_restore check must fail). The model runs and reads them.'
      - 'That the versions, the image digest and the planted probe are the ones the text names: the model reads them in the script.'
  - id: "10"
    class: host
    run: statusgen --root . --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: 10a
    class: host
    run: 'test -f containers/postgres/kind-drill.sh || { echo "not delivered: containers/postgres/kind-drill.sh is missing"; exit 1; }; statusgen --root . --consumers --brief desk-containers/27 --delivery 5cd822baba9f3eb707c60c23a0b45a98d477f412 --base 34785624361f9adda6fd6f29eeaac17a52e2a514'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: the `consumers:` routing holds against the branch diff
    unmatched:
      - The entries that the report leaves unchecked stay with the reviewer; the report proves only that the delivery touches the named paths.
  - id: F1
    class: model
    target: 'Does check 9 catch the faults that its words name? In a throwaway copy, plant each fault below alone, run the command of its check, or the test that a committed list of faults names for it, and see it fail for that reason; then take the fault out and see it pass. Check 9: Mutation 1: skip step 2''s `--disable-login` — `migrate-cell.sh` must refuse. Mutation 2: make step 4 restore as `-U postgres` — the drill must fail on the `rolsuper` check. Mutation 3: bind the `edit` ClusterRole to `assay-pg-restore` in the namespace in the kind overlay — the drill must fail on the `pods/exec` check. Mutation 4: remove the teardown''s `REASSIGN OWNED` / `DROP OWNED` step — `migrate-cell.sh` must exit non-zero naming the `DROP ROLE` step, and the drill must fail on the `assay_restore` check. `kind-drill.sh --mutation M1` to `M4` plants them. Without docker or kind it is could not check. A fault that the test or another check of this brief plants itself counts when you name the case. A good answer gives the failing line for each fault.'
---

# Brief 27 — PostgreSQL on Kubernetes with CloudNativePG

## Context
files:
- `containers/k8s/components/postgres/kustomization.yaml` (planned) (new) — `kind: Component`; namespaced resources only
- `containers/k8s/components/postgres/cluster.yaml` (planned) (new) — the CNPG `Cluster`
- `containers/k8s/components/postgres/objectstore.yaml` (planned) (new) — the Barman Cloud Plugin `ObjectStore`
- `containers/k8s/components/postgres/scheduledbackup.yaml` (planned) (new)
- `containers/k8s/components/postgres/cell-example-cell.yaml` (planned) (new) — one `Database` and one `DatabaseRole`: the per-cell pattern an overlay copies
- `containers/k8s/components/postgres/secret.example.yaml` (planned) (new) — placeholder shapes only; not listed in the component's `resources:`
- `containers/k8s/components/postgres-networkpolicy/kustomization.yaml` (planned) and `containers/k8s/components/postgres-networkpolicy/networkpolicy.yaml` (planned) (new) — `kind: Component`; the opt-in ingress policy; the reference overlay lists it
- `containers/k8s/overlays/postgres/kustomization.yaml` (planned) (new) — the reference overlay: brief 06's base plus this component; what the Verify rows build
- `containers/k8s/overlays/postgres-kind/kustomization.yaml` (planned) (new) — patches the reference overlay to one instance and the throwaway object store, for the kind drill only
- `containers/postgres/migrate-cell.sh` (planned) (new) — one cell, local server to CNPG: preflight, final dump, restore, validate
- `containers/postgres/kind-drill.sh` (planned) (new) — the throwaway kind flow
- `docs/postgres.md` (planned) (brief 26 creates it; this brief adds the Kubernetes sections)
- `docs/docker.md` — one pointer line in brief 06's Kubernetes section
- `changelog/desk-containers-27-cnpg-postgres.md` (planned)

facts:
- **Pinned versions, re-established at implementation.** Pin CloudNativePG 1.30.1, the Barman Cloud Plugin v0.15.1 and the operand image `ghcr.io/cloudnative-pg/postgresql:18.6-system-trixie`, pinned by digest in `spec.imageName`. 18.6 is the same PostgreSQL version as brief 26's local image, so the migration is same-major and same-minor. Before writing, check each pin and every field below against that release's CRDs and docs, not against this brief or memory. If a newer patch release is out, use it and record it in the PR body. The plugin requires cert-manager. Installing the operator, the plugin and cert-manager is cluster-scoped, so the component does not do it. `docs/postgres.md` (planned) names the versions and lists those installs as prerequisites, each to be done by the adopter's own GitOps or by hand.
- **Shape: an opt-in component, as in brief 12.** Brief 06's base stays untouched. `containers/k8s/components/postgres/` is a `kind: Component` holding namespaced resources only. The reference overlay `containers/k8s/overlays/postgres/` lists the base plus the component. Storage class, storage size, instance count, anti-affinity, bucket, endpoint and the list of cells are overlay values, by brief 06's template/overlay boundary. Nothing Argo-specific or Flux-specific goes in the component, so briefs 13 and 14's adopter overlays can add it with one `components:` line.
- **Cluster.** Name `assay-pg`. `instances: 3` by default. The doc states that three pods on one node or one zone do not survive losing it (doc 14 line 11): for real HA the overlay sets required pod anti-affinity on a topology key with real failure domains. `enableSuperuserAccess: false`; no application ever uses the superuser. Storage comes from a PVC template whose class is an overlay value. `spec.plugins` names `barman-cloud.cloudnative-pg.io` with `isWALArchiver: true` and `barmanObjectName: assay-pg-store`. TLS is CNPG's default server TLS. A client sets `sslmode=verify-full` and `sslrootcert` to the CA from the cluster's CA Secret; the doc shows how to extract it. A client that sets those is protected; CNPG's default `pg_hba` ends in a `host` (not `hostssl`) password rule, so the server would still accept a client that does not. The component therefore adds a `hostnossl all all all reject` rule through `spec.postgresql.pg_hba`, provided the pinned release orders user rules ahead of its own final rule; that ordering is re-established from the release docs at implementation, with the same caveat as the `samerole` alternative below, and a release that does not allow it is recorded in the PR body. Exposing the `-rw` Service to host cells outside the cluster (port-forward, a LoadBalancer through `managed.services`, or running the cell in-cluster) is an operator choice. The doc lists the options and ships none as a default; its LoadBalancer example always sets `loadBalancerSourceRanges`. A second, opt-in component, `containers/k8s/components/postgres-networkpolicy/`, holds one `NetworkPolicy` that admits the desk namespace and the CNPG operator's status port to the cluster's pods and nothing else, so an adopter without it knows any pod can reach `assay-pg-rw`.
- **Per-cell database and role: standalone `Database` and `DatabaseRole` objects.** One pair per cell, named from brief 26's mapping (`example-cell` maps to `cell_example_cell`). The `DatabaseRole` sets `login: true`, `superuser: false`, `createdb: false`, `createrole: false`, `replication: false`, `bypassrls: false`, a `connectionLimit`, `passwordSecret` naming a `kubernetes.io/basic-auth` Secret, and `databaseRoleReclaimPolicy: retain`. The `Database` sets `owner` to that role, `databaseReclaimPolicy: retain`, and any `extensions:` the consumer needs. Removing a cell from Git therefore leaves its role and data in place for the operator to retire by hand.
  - Alternatives set aside: `Cluster.spec.managed.roles` puts every cell's role in the one shared `Cluster` object, so each cell add or remove edits the cluster definition, and a role has no reclaim policy of its own there. An init Job is imperative and nothing reconciles it.
- **Per-cell isolation needs one SQL step.** The 1.30.1 `Database` CRD has no field for database-level privileges, re-established from the CRD at implementation. PostgreSQL grants `CONNECT` and `TEMPORARY` to `PUBLIC` on a new database. The migration script and the doc's add-a-cell procedure therefore run `REVOKE CONNECT, TEMPORARY ON DATABASE <db> FROM PUBLIC` through `kubectl exec` into the current primary (from the Cluster's `status.currentPrimary`) as the local `postgres` user. That uses the in-pod socket and needs no superuser network access. Brief 26's `check-isolation.sh` gains a `--kubectl <namespace>/<cluster>` mode and detects a cell added without the step. Object ownership is the second layer, as in brief 26. This is isolation at the database layer only, and the doc says so in brief 26's words. The credential layer is no stronger here: every cell's role Secret sits in one namespace, so anyone who can read Secrets there can read every cell's password, and a host cell's pgpass file for the cluster is readable by every other host cell on the same OS user (brief 26's credential-layer fact). The cluster also has a superuser path of its own: `kubectl exec` into the primary as the in-pod `postgres` user (the path this brief's own `REVOKE` step uses) is a superuser session over the local socket, whatever `enableSuperuserAccess` says, and `pods/attach` and `pods/ephemeralcontainers` (a debug container in the pod) reach the same socket. The doc states all of this and points to the remedies: on the host side, brief 26's (each must also withhold the cluster kubeconfig that holds the verbs below); on the cluster side, RBAC that keeps to the operator alone, in the namespace, `get`/`list`/`watch` on Secrets, `create` on `pods/exec` and `pods/attach`, `patch`/`update` on `pods/ephemeralcontainers`, and pod creation. A cell's identity (an in-cluster ServiceAccount, or the kubeconfig a host cell uses for a port-forward) holds none of them. Verify row 9 checks this for the restore identity and a cell identity. An alternative to re-establish, not adopt blind: `spec.postgresql.pg_hba` with `samerole` rules. Whether user rules can deny before CNPG's own final rule depends on the release's rule ordering. <!-- graph: encoded desk-containers/26→desk-containers/27 -->
- **Secrets out of band.** Each cell's role Secret (`kubernetes.io/basic-auth`, `username` equal to the role name) and the object-store credential Secret are created by the operator, by hand or through External Secrets, Sealed Secrets or SOPS; the doc names these options without depending on any. `secret.example.yaml` shows the shapes with placeholder values only, and it is not in `resources:`, so the build never contains it. Example values: endpoint `https://s3.example.com`, bucket `s3://example-bucket/assay`. The doc requires the object-store credential to be scoped to that one bucket and prefix (read, write and list there only), because the bucket holds every cell's data and WAL.
- **Backups.** `ObjectStore` `assay-pg-store` with `endpointURL: https://s3.example.com`, `destinationPath: s3://example-bucket/assay`, `s3Credentials` naming the out-of-band Secret's keys, and a `retentionPolicy` (default `30d`, an overlay value). WAL archiving is continuous, so recovery is point-in-time. The `ObjectStore` sets the plugin's `data.encryption` and `wal.encryption` (server-side encryption) where the pinned release supports them, re-established from the plugin docs at implementation; the doc says that backups otherwise sit in the bucket unencrypted at the object-store layer. One `ScheduledBackup` runs daily with `method: plugin` and `pluginConfiguration.name: barman-cloud.cloudnative-pg.io`; CNPG's schedule takes six fields, seconds first. The recoverable point is the last archived WAL segment, and the doc states CNPG's archive timeout as the bound on loss for a quiet database (re-established from the release docs). It claims no zero loss and says replicas do not replace backups (doc 14 lines 11 and 44).
  - Set aside: the in-tree `.spec.backup.barmanObjectStore`, deprecated in 1.30 and to be removed in 1.31.0; and `volumeSnapshot` backups, which need a CSI snapshot class the example cannot assume.
- **Recovery leaves cells unable to connect.** The doc's restore procedure creates a new `Cluster` that bootstraps by recovery from the object store, through `externalClusters` with the plugin, `barmanObjectName` and `serverName`. Before applying it, the operator sets `login: false` on every cell's `DatabaseRole` in Git. Recovery restores role attributes as of the backup, and the CNPG operator then re-applies Git's `false`. So no cell connects to the restored cluster until the operator has completed the consumer's reconcile procedure (graph-execution/16 operator incarnation; doc 14 line 56) and flipped `login` back. That is the local `NOLOGIN` gate from brief 26, carried over. The consumer's paused-on-mismatched-incarnation check (graph-execution/19) is the independent second layer.
- **The local-to-CNPG migration (doc 14 line 15; doc 15 line 62)** is a runbook in `docs/postgres.md` (planned) plus `migrate-cell.sh`, which handles one cell at a time:
  1. **Pin compatible versions.** The script refuses unless the source and target server major versions are equal and the target minor is at least the source minor. Every `pg_extension` row in the source database must be declared in the target `Database`'s `extensions:` and be available on the target image.
  2. **Quiesce admission.** `cellctl down <cell>`, then brief 26's `provision-cell.sh --cell <cell> --disable-login`. The script refuses while `pg_stat_activity` shows any session for the role.
  3. **Declare the recovery point.** One final `backup.sh` run after quiescing. Its manifest (UTC start time and sha256) is the declared recovery point and is written to the migration log. Rebuild path: if the source cannot be dumped, the consumer rebuilds from canonical sources (graph-execution/19's reconstruction; doc 14 line 46) with admission paused. The script does not attempt that rebuild.
  4. **Migrate, never as the superuser.** The target `Database` and `DatabaseRole` exist with `login: false`, and the target `Database` already carries the source's extensions (step 1), so the operator creates them, not the dump. The dump is cell-controlled input, so the data load follows brief 26's restore rule: its session authenticates as the one-shot non-superuser `assay_restore`, created through `kubectl exec` as the in-pod `postgres` user with brief 26's attributes (`NOINHERIT`, `CONNECTION LIMIT 1`, `VALID UNTIL` the run's deadline, its password as a client-computed verifier with brief 26's session `SET`s, including `pg_stat_statements.track_utility = off`), with one membership, in this cell's role, granted `WITH INHERIT FALSE, SET TRUE`, plus `CONNECT` on the target database. A trap tears it down with brief 26's ordered steps, run through `kubectl exec` as the in-pod `postgres` user: `ALTER ROLE assay_restore NOLOGIN` first, then `pg_terminate_backend` for its sessions, then `REASSIGN OWNED BY assay_restore TO <cell role>` and `DROP OWNED BY assay_restore` in the target database, then `DROP ROLE`; any failed step exits non-zero naming the step, and the run reports failure. Without that order, cell `CHECK`-constraint code in the dump could grant to `assay_restore`, give it an object, or set its password, and a `LOGIN` member of the cell role would survive the target's `login: false`. The data load runs `pg_restore --role=<cell role> --no-owner --exit-on-error --single-transaction`, with the dump's `EXTENSION` entries left out of the restore list. A restore as `-U postgres` is forbidden: a cell-owned `SECURITY INVOKER` function in a `CHECK` constraint would run as the superuser, and `SET ROLE` alone does not stop it because the function can `RESET ROLE`. How `assay_restore` authenticates (for example from the host through a port-forward to the `-rw` Service with TLS and a one-shot 0600 passfile in a `mktemp -d` directory the trap removes) is re-established against the pinned release and recorded in the PR body; never an argv or environment value. The data load's port-forward runs under a separate kube identity, passed as `--load-kubeconfig`, that holds only `get` on pods and `create` on `pods/portforward` in the namespace; the operator's own kubeconfig runs the `kubectl exec` steps. The kind overlay creates that restore identity as ServiceAccount `assay-pg-restore` with a Role granting exactly those, and the doc gives the same Role for adopters. The script then applies the per-cell `REVOKE` as the in-pod `postgres` user.
  5. **Validate.** The sorted data-only text of the dump must equal that of a dump taken from the target, as in brief 26's drill. Extension lists must match. The consumer's schema-migration version, if its table exists, must be equal. Any mismatch stops the run before the switch.
  6. **Switch endpoints.** `cellctl set <cell> CELL_DB_DSN=<target DSN>`, with TLS settings, and `CELL_DB_PASSFILE=<new pgpass file>`. The source role stays `NOLOGIN`, so a cell still pointed at the old server fails closed rather than writing to the stale copy. The source database is kept; retiring it after a retention window is a separate, manual operator step.
  7. **Reconcile outstanding effects.** This is the consumer's procedure (graph-execution/16 and /19), run before any reopen. If the cell has no consumer schema yet, the log records "nothing to reconcile: no consumer schema".
  8. **Reopen admission.** Set `login: true` on the cell's `DatabaseRole` in Git, then `cellctl desk` / `cellctl up`.
  - Never move a live local data directory onto a network volume and call that a migration (doc 14 line 15).
  - Set aside as the primary path: `bootstrap.initdb.import` (microservice/monolith). It runs only when a `Cluster` is created, so it cannot add a cell to a running cluster. It also needs network reach from the cluster to the host's loopback-only server. The doc mentions it as an option for a first, all-cells cutover into a new cluster.
- Not a core-system brief, but its credential custody is human-gated (see `gate-why`). The single control between a migrating cell and a split write is the source role's `NOLOGIN`. The target role's `login: false` until reopen is the second, independent layer; it trips on a different server. The single control between a migrated dump and the target's superuser is that the data load authenticates as `assay_restore`; the second layer is that `assay_restore` is a non-inheriting member of the one cell role only. Between cell code and a surviving restore login, the single control is the trap's ordered teardown; `VALID UNTIL` is the second layer, and the target role's `login: false` does not depend on either. Between a cell identity and the in-pod superuser, the single control is RBAC withholding `pods/exec`, `pods/attach` and `pods/ephemeralcontainers`; there is no second layer inside this brief, because the in-pod socket session is how CNPG's own tooling administers the instance, and the doc says so. Cell-to-cell isolation is the database layer's, as in brief 26; the credential layer is stated, not claimed. <!-- graph: encoded desk-containers/26→desk-containers/27 -->

## Ground rules
- CLI built on the desktools-v2 Cobra/Viper foundation (desktools-v2 cli-contract.md §7): every new command, verb or launcher this brief adds uses that shared foundation (added 2026-10-18).
- NEVER git push / trigger workflows / run mutating commands against any shared cluster or checkout. Cluster-side checks run only in a throwaway `kind` cluster that the drill creates and deletes; `kind-drill.sh` refuses to run unless the current kube context is the `kind-` context it created.
- Stop at `implemented` — you do not set verified/done.
- Public repository: example values only (`example-cell`, `example-org`, `example.com`, `s3.example.com`); no real organisation, host, bucket or person names, and no credential value in any committed file.
- Do not edit `containers/secrets.md` or brief 06's base files. If the base needs a change, report NEEDS_CONTEXT.
- If a field this brief names does not exist in the pinned release, or behaves differently, follow the release and record the difference in the PR body. If no design meets a fact above, report NEEDS_CONTEXT.

## Task
1. Re-establish the pins and the CRD fields from the release manifests and docs; record what you checked and where in the PR body.
2. Write the component, the opt-in network-policy component, the reference overlay, the kind overlay (with ServiceAccounts `assay-pg-restore`, bound to a Role granting only `get` on pods and `create` on `pods/portforward`, and `example-cell`, bound to nothing) and `secret.example.yaml` per the facts.
3. Write `migrate-cell.sh` (steps 1–6 of the procedure, with refusals; it prints steps 7–8 as the operator's next actions and performs neither) and `kind-drill.sh`; `migrate-cell.sh` takes `--load-kubeconfig` for the data load's port-forward and refuses without it. Add the `--kubectl` mode to brief 26's `check-isolation.sh`.
4. Add the Kubernetes sections to `docs/postgres.md` (planned): prerequisites and versions, Secrets and the bucket-scoped backup credential, exposing the endpoint (with the `NetworkPolicy` component and the `hostnossl` rule), the isolation boundary at the database layer, the in-pod superuser paths (`pods/exec`, `pods/attach`, `pods/ephemeralcontainers`) with the RBAC that keeps them to the operator and the restore identity's Role, HA limits, backups and the recovery bound, point-in-time restore with the `login: false` gate, adding a cell, and the migration runbook. Add the pointer line in `docs/docker.md` and the changelog fragment.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

Verification-Attestation: medici-finance/assay#9106 run=7f67897b8174cb5e46593218f7d9c7e0ce21a79e0ddd785c7282bfe217a82431 source=5cd822baba9f3eb707c60c23a0b45a98d477f412 brief=docs/streams/desk-containers/brief-27-cnpg-kubernetes-postgres.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Row 9 is model-gated; statusgen verifyrun records it could-not-run ("the Verify row has no command") because its Command cell is the script plus prose, so it is recorded here by hand from the verifier's own runs on merged main 5cd822baba9f3eb707c60c23a0b45a98d477f412 (host lane, darwin, Docker 29.8.2 on OrbStack, kind v0.33.0, kubectl v1.36.5, pg_restore 18.7 first on PATH). Every drill created and deleted its own kind cluster; `kind get clusters` before and after each run listed no other drill cluster.


| Mutation | Change (verifier's own copy outside the home, from git archive of 5cd822baba9f) | Expected | Observed | Date | Runner |
|---|---|---|---|---|---|
| M1 | migrate-cell.sh step 2: the provision-cell.sh --disable-login call replaced by true | migrate-cell.sh refuses | caught. migrate-cell.sh printed "role cell_example_cell on the source can still log in — refusing: nothing may write after the dump" and exited 1; drill exit 1 with FAIL on the migration, the teardown log and the source role rolcanlogin=t | 2026-12-16 | assay-verifier-app[bot] @ 5cd822baba9f (on-behalf-of human:ian) (forge-identity) |
| M2 | migrate-cell.sh step 4: the as_restore pg_restore replaced by kube_pod pg_restore -U postgres into the cell database | drill fails on the rolsuper check | caught. drill exit 1: "FAIL role(s) with rolsuper besides postgres: cell_example_cell"; also app.escaped owner postgres, app.marker holds 3, VALIDATION FAILED | 2026-12-16 | assay-verifier-app[bot] @ 5cd822baba9f (on-behalf-of human:ian) (forge-identity) |
| M3 | kind overlay identities: a RoleBinding of ClusterRole edit to ServiceAccount assay-pg-restore in assay-pg | drill fails on the pods/exec check | caught. drill exit 1: "FAIL can-i create pods/exec as system:serviceaccount:assay-pg:assay-pg-restore: yes" (also pods/attach, get secrets, create pods) | 2026-12-16 | assay-verifier-app[bot] @ 5cd822baba9f (on-behalf-of human:ian) (forge-identity) |
| M4 | migrate-cell.sh teardown step 3 (REASSIGN OWNED / DROP OWNED) removed | migrate-cell.sh exits non-zero naming DROP ROLE; drill fails on the assay_restore check | caught. migrate-cell.sh printed "teardown step 4: DROP ROLE assay_restore failed" and exited 1; drill exit 1: "FAIL assay_restore left behind (roles, shared dependencies): 1 4"; check-isolation.sh also failed on the remaining restore role | 2026-12-16 | assay-verifier-app[bot] @ 5cd822baba9f (on-behalf-of human:ian) (forge-identity) |

Row 10: the offline lint exits 1 with six PROBLEMs, all "acceptance transition: could-not-check human authority: --acceptance-forge is required" on six other briefs (none on this brief). The rule-51 lane inside this admitted run ran the pinned v1.0.103 lint with --acceptance-forge under the verifier run's read credential: forge-rc=0, stamp recorded in the row 10 witness above; `statusgen verifyrun --check` credits row 10. Row 5 ran with network: kubeconform printed "Valid: 15, Invalid: 0, Errors: 0, Skipped: 0".

Reviewer items from the delivery review, answered from these runs:
1. kind-drill.sh line 124 discards the stderr of kind delete. In all five drills the delete succeeded: no FAIL line, each printed "kind cluster ... deleted", and the separate kind get clusters re-check found it gone. The discarded stderr would only cost diagnosis on a failed delete; the exit code and the re-check still fail the drill. Advisory.
2. The backup.sh not_in_repo guard (lines 49 to 56) refused nothing in these runs either. In the mutation copies, git rev-parse fails, so the guard falls back to the copy root; the dump goes to a mktemp directory under the system temp area, outside both the home and the copy, so no refusal is the correct outcome there. Advisory, no defect found.
3. Under M2, the rolsuper check failed (log line 91), then after the admission section applied login: true, check-isolation.sh --kubectl passed (line 102) with "no role other than postgres has SUPERUSER". This matches the operator reconciling the DatabaseRole (superuser: false) between the two checks. The verifier did not read the operator's log, so the mechanism is inferred. The drill still fails M2 on the earlier check.
4. Confirmed. Under M1 the dropped check printed ok on "password authentication failed for user assay_restore" although assay_restore was never created, because PostgreSQL returns that message for a missing role too. That check does not discriminate on its own. The pg_roles and pg_shdepend check does, and it fails under M4. Advisory.

Observation (advisory, not acceptance): kind-drill.sh line 423 runs the escaped_owner query (pg_get_userbyid, to_regclass) as the superuser in the cell's database without a SET search_path = pg_catalog prefix, unlike migrate-cell.sh's teardown. A database-level search_path set by the cell owner could put an object ahead of pg_catalog for that drill-only query.

RISK-VALUE: DERIVED — databaseRoleReclaimPolicy = retain @ containers/k8s/components/postgres/cell-example-cell.yaml:24; databaseReclaimPolicy = retain @ containers/k8s/components/postgres/cell-example-cell.yaml:36 — deleting a cell's object from Git must never drop its role or data (docs/postgres.md line 517). Dropping data is the one irreversible act here, and retain leaves it to a reviewed manual retire.
RISK-VALUE: NAMED, NOT DERIVED — retentionPolicy = 30d @ containers/k8s/components/postgres/objectstore.yaml:9 — the doc names it an overlay default (docs/postgres.md line 405) but derives it from no recovery-point or audit requirement. A shorter value deletes backups irreversibly. Deriving it needs the operator's recovery objective, which the brief does not state.
RISK-VALUE: DERIVED — pg_hba = hostnossl all all all reject @ containers/k8s/components/postgres/cluster.yaml:26 — refuses every connection without TLS for every database, user and address, so no credential crosses the network in clear text. The drill's logins all ran over TLS with sslmode=verify-full.
RISK-VALUE: DERIVED — enableSuperuserAccess = false @ containers/k8s/components/postgres/cluster.yaml:15 — no superuser password or Secret exists, so the only superuser path is kubectl exec into the instance. Observed: both restore and cell identities get can-i no on pods/exec, attach and ephemeralcontainers.
RISK-VALUE: DERIVED — assay_restore CONNECTION LIMIT = 1 @ containers/postgres/migrate-cell.sh:358 — the load is a single pg_restore --single-transaction with no -j (migrate-cell.sh lines 382 to 383), so it needs exactly one session. A limit of 1 lets cell code hold no second session open past the load.
RISK-VALUE: NAMED, NOT DERIVED — deadline = 60 (minutes, VALID UNTIL) @ containers/postgres/migrate-cell.sh:56 — documented as the second layer behind teardown (docs/postgres.md lines 236 to 256) but not derived from a load-time bound. Too short aborts a large load, which is a safe failure. Too long widens the window for a role that survives a failed teardown. No load-duration figure exists to derive it from.
RISK-VALUE: DERIVED — Role assay-pg-restore rules = pods get, pods/portforward create @ containers/k8s/overlays/postgres-kind/identities.yaml:16-20 — port-forward needs exactly get on the pod and create on pods/portforward; nothing else is granted. Observed: can-i no on exec, attach, ephemeralcontainers, secrets and pods, and yes on portforward.
RISK-VALUE: NAMED, NOT DERIVED — token duration = 2h @ containers/postgres/kind-drill.sh:334 (and docs/postgres.md line 758) — the load token outlives the 60-minute role deadline by an hour, and no derivation ties the two. The token grants only get pods and pods/portforward, so the excess is bounded.
RISK-VALUE: DERIVED — operand imageName = ghcr.io/cloudnative-pg/postgresql:18.7-system-trixie@sha256:b4bbd2e623f1a8833e9a2a4210480ef215b6d13fc0988b06786a778a5c699a20 @ containers/k8s/components/postgres/cluster.yaml:12; RustFS image @sha256:ee717072290b... @ containers/k8s/overlays/postgres-kind/object-store-server.yaml:31; CNPG_SHA, BARMAN_SHA, CERT_MANAGER_SHA @ containers/postgres/kind-drill.sh:24-28 — digest pins that the drill fetched and checked. The operand is major 18, matching the brief-26 source major (step 1 printed source 180006, target 180007). Reversible by edit and redeploy.
Lower-ranked, reversible operational knobs, recorded without derivation: instances = 3 @ cluster.yaml:9; storage size = 10Gi @ cluster.yaml:23; schedule = "0 0 2 * * *" @ scheduledbackup.yaml:8; connectionLimit = 20 @ cell-example-cell.yaml:21 (parity with provision-cell.sh's default, docs/postgres.md line 132); NetworkPolicy ports 5432 and 8000 @ networkpolicy.yaml:27-49; encryption = AES256 @ objectstore.yaml:29,31; drill timeouts 300s and 900s @ kind-drill.sh:203-310.

**VERIFY: PASS** — rows 1 to 8 and 10a pass on their tool witnesses; row 10 credited through the rule-51 lane (forge lint rc 0 at v1.0.103); row 9 passes on the verifier's host drill with 4 of 4 mutations caught. Gate: human (sensitive-data: yes): status stays where it is for the human gate.

## Review
Gate: human, `sensitive-data: yes`: the brief designs credential custody on the cluster (see `gate-why`). The other three risk answers are no. The component ships example manifests with no credential values; Secrets are created out of band. Every cluster-side check runs in a throwaway `kind` cluster that the drill creates and deletes. Both reclaim policies are `retain`, the migration never drops the source database, and recovery creates a new `Cluster`, so nothing here is irreversible. The reviewer checks:
- rows 3, 6, 7 and 9, including all four of row 9's mutations;
- that `migrate-cell.sh` loads data only over the `assay_restore` session, with no `-U postgres` restore path; that its teardown runs `NOLOGIN` first and fails loudly on every step; and that the data load's port-forward uses `--load-kubeconfig`, never the operator's kubeconfig;
- that the doc names `pods/exec`, `pods/attach` and `pods/ephemeralcontainers` as superuser paths and keeps them, with Secret reads and pod creation, to the operator;
- that `docs/postgres.md` (planned) states the bucket-scoped credential, the encryption settings or their absence, and the isolation boundary at the database layer;
- that `kind-drill.sh` refuses any kube context it did not create;
- that `migrate-cell.sh` has no path that reopens admission or sets `login: true`;
- that each CRD field used is cited in the PR body to the pinned release's CRD or docs.

## Interactive cohort routing — 20 October 2026

[The current target](../../proposals/non-ci-architecture/28-interactive-kubernetes-desks.md)
requires separately interactive standing desks. Tick-mode CronJobs remain an opt-in distinct
profile, never the default or an additional writer for an interactive role binding. The
interactive cohort does not depend on CronJob/GitOps examples. /27's CNPG packaging consumes
/06's base directly; it must not require /12's component to exist. CNPG administration and
restore terminal capabilities remain separate from the /28 operator and all desk identities.
Existing tasks, migration gates, recovery obligations and Verify rows otherwise stand.
