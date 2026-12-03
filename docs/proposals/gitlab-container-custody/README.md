# GitLab role-credential custody in the desk containers — design draft

Issue: #8294

Status: **draft for owner review; no implementation authority.** This document changes no
code, image, manifest, script or normative contract. `containers/entrypoint.sh`,
`containers/secrets.md`, `containers/desk-run.sh`, `containers/k8s/**` and
`containers/base/Dockerfile` are untouched by the change that adds it. It proposes a
design, names the controls it must not weaken and the guard changes its recommended option
needs (B9: narrowing the `initContainers` refusal, and replacing the PEM-shaped env, volume,
mount and shared-Secret rules with an exact GitLab shape), and lists the decisions that need
the owner before any implementation brief can start.

Every citation below was read at public Assay commit
`7e38536815113179c656d63bacc1a1cfe31f403a` (main, 2026-12-03). Line numbers refer to that
commit. Behaviour that was not exercised (for example how a given cluster's kubelet lays out
a Secret volume) is marked **unverified** and becomes a Verify row in a later brief, never an
assumption here.

## 1. Problem

The GitLab profile authenticates each role with a seatless service-account personal access
token held in a per-role custody file, `gitlab-<role>.token`, and rotates it on every mint
(`docs/adopting-assay-gitlab.md` §5, lines 1256–1297; `docs/streams/forge-gitlab/spec.md` §5).
The published desk images and their Kubernetes manifests only know the GitHub App PEM. An
adopter on self-managed GitLab cannot boot them without replacing the entrypoint and the
manifests.

Observed at the pinned commit:

1. **The entrypoint requires a PEM unconditionally and exits 78 without one.**
   `containers/entrypoint.sh` defaults `ASSAY_APP_PEM_FILE` to `/run/secrets/assay/app.pem`
   (line 34), fails when that file is absent or unreadable (lines 47–61), and exits `78`
   (`EX_CONFIG`) when any preflight item is missing (lines 107–112). There is no forge
   selection. A GitLab pod has no PEM, so it can never pass.
2. **The manifests and their guard pin the PEM shape.** `containers/k8s/base/worker-desk.yaml`
   mounts a Secret read-only at `/run/secrets/assay` with `defaultMode: 0440` (lines 66–79)
   and runs as `999:999` with `fsGroup: 999` (lines 28–33). `containers/k8s/check.py`
   requires exactly that inline env (`ASSAY_DESK`, `ASSAY_APP_PEM_FILE`, `GODEBUG`; lines
   290–293), exactly one volume, a Secret volume named `app-pem` (lines 298–300), whose Secret
   is non-optional with mode `0440` and the single `app.pem` item (lines 301–304), and exactly
   the `work` and read-only `app-pem` mounts (lines 305–307). Its shared-Secret check builds
   each role's set from the model and PEM Secret names only (lines 308–310). It also refuses
   any pod that sets `initContainers` (lines 260–262, "host namespaces and additional
   containers forbidden"), which the seed step of Option A needs (section 3). Any GitLab
   variant fails the guard today.
3. **Rotate-on-mint writes back; a Secret mount cannot take the write.** A rotation in
   `tools/desk/internal/credential/gitlab.go`:
   - opens a lock file **beside the custody path** with `O_CREATE` before contacting the
     forge (`acquireGitLabRotateLock`, lines 268–277), and refuses to rotate if it cannot;
   - after the forge has already invalidated the old value, writes the successor to a temp
     file **in the custody target's own directory** and renames it into place
     (`writeVerifyGitLabToken`, lines 435–466);
   - reports `LOCKOUT` when that write fails after a successful rotation (lines 196–204):
     the old value is dead and the new one exists nowhere.

   Custody must also be a regular file (or a same-directory link to one) of mode exactly
   `0600` (`tools/desk/internal/deskkit/custodyowner_unix.go`, lines 23–27; gitlab.go
   lines 131–152). A Kubernetes Secret volume is read-only, and the manifests mount it
   `0440`. It therefore cannot hold GitLab custody. It is also **unverified** whether the
   kubelet's per-key symlink layout would pass the same-directory link rule; the design
   below does not rely on it.
4. **The base image ships `gh` and no `glab`.** `containers/base/Dockerfile` installs a
   pinned `gh` (lines 189–204; header line 12). Nothing under `containers/` mentions `glab`.
   The desk tools reach GitLab through `desktoken --forge gitlab` and the forge seam, not
   `glab` (`docs/adopting-assay-gitlab.md` lines 17–28). The only `glab` consumer is the
   human-run fleet renewal script (§2g there), which runs outside a desk.
5. **Where custody would land by default.** The image sets `HOME=/work` and
   `XDG_CONFIG_HOME=/work/.config` (Dockerfile lines 280–289). The default config home is
   `~/.config/assay` (`tools/desk/internal/deskkit/confighome.go` line 42), overridable by
   `ASSAY_CONFIG_HOME` (line 39). In a pod this resolves onto the role's own `work` PVC
   (`volumeClaimTemplates`, worker-desk.yaml lines 80–87), which is writable by `999`.

## 2. Security-control boundaries (must not weaken)

The Status column says, row by row, what the cited code enforces today. **Enforced** means
the cited lines implement the control at the pinned commit. **Target** means the control is
not implemented on the cited paths today; the implementation brief must add it as a new
control, with a test and a Verify row, rather than rely on it. A design option that weakens
an enforced control is rejected (section 4), not traded off, with one named set of
exceptions, all in B9, which is Enforced. The recommended Option A needs two guard changes:
(1) the `initContainers` refusal narrows to one fixed seed init container; (2) a GitLab pod is
checked against its own exact env, volume, mount and shared-Secret shape (section 7, item 3)
in place of the PEM-shaped rules at check.py 290–293 and 298–310. These two are the only
changes to enforced controls in this design. Neither is taken here: D1 and D2 (section 6)
decide them, and no implementation brief may make them without that ruling. `containers/secrets.md` lines 28–31 already make weakening any
of its controls a human decision.

| # | Control | Cited code | Status | What the GitLab design must preserve |
|---|---|---|---|---|
| B1 | **Fail-closed preflight, exit 78.** A missing credential is a named error and a non-zero exit, with no degraded or anonymous mode. | entrypoint.sh 43–112; secrets.md §5 | Enforced | A GitLab pod with no usable custody for its role exits `78` with the expected path named. An unset or unknown forge selector never relaxes a check. The GitHub path stays byte-for-byte the same in behaviour. |
| B2 | **No ambient credential.** Nothing falls back to a host profile, a stored CLI login or an environment token the operator did not deliberately supply. | secrets.md §5 lines 360–375; entrypoint.sh 63–105 | Target | The role credential comes only from the role's custody file. `GITLAB_TOKEN`, `GITLAB_PRIVATE_TOKEN`, `GH_TOKEN` or a `glab`/`gh` stored login never satisfies the preflight or a mint. |
| B3 | **Credential never printed, never in env or argv.** | entrypoint.sh 21–24; adopting-assay-gitlab.md line 1266; gitlab.go (path-only output) | Target | The preflight checks presence and shape and prints paths only. The token never enters an env var, a manifest, a command line or a log line. |
| B4 | **No secret in any image layer.** | secrets.md §6; `containers/scripts/layer-secret-scan.sh` | Enforced | Unchanged. Adding `glab` (if ever chosen) changes no credential handling. |
| B5 | **Custody file shape.** Regular file or same-directory link, mode exactly `0600`, owned by the desk user, no other role's file reachable through a link. | custodyowner_unix.go 23–27; gitlab.go 131–152, 236–250 | Target (ownership); enforced (mode, link rule) | The mode and link checks are unchanged; the container layout must satisfy them rather than the check being relaxed. Ownership by the desk user is **not** checked today: `custodyowner_unix.go` 23–27 tests the permission bits only (`perm != 0o600`). The implementation brief adds an owner check as a new control, with a test and a Verify row. |
| B6 | **Rotate-on-mint atomicity.** One valid credential per role at any moment. Rotations are serialised by a per-role lock taken before the forge call. The successor is written temp-file → fsync → rename → dir-fsync and read back through the custody path. A post-rotation self-check must return 200. | gitlab.go 166–229, 432–470; spec.md §5 | Enforced | Unchanged. The custody directory must be writable by the desk user so that both the lock and the rename succeed. A read-only target must fail **before** the forge call (it does today, through the lock open), never after. |
| B7 | **Role separation.** Each role holds only its own credential. The manifests forbid a Secret shared between roles. | check.py 308–310 | Enforced | One custody location per role, on that role's own volume. No volume holding custody is mounted into another role's pod. For a GitLab pod the shared-Secret set is the model and seed Secret names (B9, change 2), so no seed Secret is shared between roles. |
| B8 | **No guessed API host.** Rotation refuses before contact when `GITLAB_API_BASE` is unset. | desktoken/gitlab.go 26–41; credential/gitlab.go 179–187 | Enforced | Unchanged. The preflight requires it for a GitLab pod. It is a non-secret value and may be inline manifest env. |
| B9 | **Pod isolation already enforced by the guard**: non-root `999:999`, no privilege escalation, dropped capabilities, no service-account token automount, no host or projected volumes. | worker-desk.yaml 22–35, 55–58; check.py 258–262, 282–286, 290–293, 298–310 | Enforced | **Must change under Option A, in exactly two ways, both part of the D1/D2 ruling (section 6).** (1) check.py 260–262 refuses any pod that sets `initContainers`. Option A's seed step needs one, so that refusal narrows to exactly one init container with a fixed image, command, mounts and securityContext. (2) A GitLab pod has no PEM, so it is checked against its own exact shape (section 7, item 3) in place of the PEM-shaped rules: the inline-env allow-list (290–293), the single `app-pem` volume (298–300), the PEM Secret's item and mode (301–304), the `work` and `app-pem` mounts (305–307) and the shared-Secret set (308–310). That shape still admits no host, projected, socket or extra volume and no extra mount or inline env. A pod that is not a GitLab pod keeps today's rules unchanged. Every other init container, and every guard rule outside these two changes, stays as it is today. Under A′ change (1) is not needed, but change (2) is, with the seed volume mounted read-only in the main container. In every option the pod gains no Kubernetes API credential (this rules out a self-writing Secret; see option C). |

## 3. Design options

### Option A — writable per-role custody on the role's own PVC, seeded once (recommended)

The role's custody file lives at the default config-home path on its own `work` PVC
(`/work/.config/assay/gitlab-<role>.token`, `0600`, owner `999`). The directory is `0700`
and owned by `999`. The provider checks the `0600` mode but not the owner today (B5); the
owner check is a new control the implementation adds. Rotation then works unchanged: the lock and the temp file land in a
directory only the desk user can write, and the successor persists across pod restarts
because the PVC is retained (`persistentVolumeClaimRetentionPolicy: Retain`,
worker-desk.yaml lines 10–12).

The first value has to get onto the PVC once. Proposed: a **seed-if-absent** step, run by
an init container that mounts the role's seed Secret read-only plus the `work` PVC, and
copies the seed into custody (`0600`) **only when no custody file exists**. The main
container never mounts the seed Secret, so the running desk cannot see the seed path. After
the first rotation the seed value is dead at the forge. The guard refuses every init
container today (check.py 260–262) and admits only the PEM Secret's env, volume and mounts
(290–293, 298–310), so choosing A means both B9 guard changes (D1/D2).

- **Restart:** custody already exists, so the seed step does nothing and the live value is
  kept. It never overwrites live custody with the (dead) seed. Doing that would be the
  "stale credential on restart" failure in the issue. It is a named acceptance case for the
  implementation.
- **PVC lost or recreated:** the seed is dead, so the role is locked out. Recovery is the
  existing owner-run re-issue (`docs/adopting-assay-gitlab.md` §5, "Recovery", lines
  1277–1287), followed by replacing the seed Secret and recreating the custody file. The
  design adds no automatic recovery: an automatic path would need a credential that can
  mint for the role, which the pod must not hold.
- **Trade-offs.** No new infrastructure and no new code path in the credential provider:
  it reuses the `desktoken` layout exactly. The credential is at rest on the PVC, so volume
  snapshots and backups capture a live value until the next rotation or expiry. The 7-day
  expiry backstop (spec §5) bounds that window, and the decision on whether to require
  encrypted, non-backed-up storage is D5. The role's agent can read its own credential, as
  it can read the PEM today. That is not a change in exposure.
- **Group bits from `fsGroup` (unverified).** The pods set `fsGroup: 999` with
  `fsGroupChangePolicy: OnRootMismatch` (worker-desk.yaml lines 28–33). Kubelet ownership
  management on a volume can add group read/write bits to its files. A custody file left at
  `0660`, for example after a volume restore, would fail the exact-`0600` check (B5) and lock
  the role out. This was not exercised and becomes a Verify row (section 7, item 4).

### Option A′ — the same, seeded by the entrypoint instead of an init container

The same layout, but `entrypoint.sh` performs seed-if-absent from a read-only seed mount in
the main container. It is simpler (no init container, so the `initContainers` refusal stays
as it is; the B9 env, volume, mount and shared-Secret change still applies), but the
boot script becomes a credential **writer**, and the dead seed stays mounted beside the
running agent for the life of the pod. It is acceptable on the boundaries above. It is not
recommended because it widens what the entrypoint does from "check presence" to "write
custody".

### Option B — external secret-store contract

`desktoken` gains a store adapter (for example a secret manager or Vault KV) and reads
current and writes successor values through it. The pod holds no custody file.

- **For:** survives PVC loss, gives a central audit trail, and keeps no value on a node disk.
- **Against:** the pod needs a credential to write the store. That is a second, longer-lived
  credential in the pod (B2/B9 pressure), and the store's blast radius spans every role
  unless policy is per-role. Atomicity now spans two systems (forge rotate, then store write).
  A store-write failure after a rotation is the same LOCKOUT, now with a network hop. It needs
  new provider code, a new dependency admission, and a parallel custody path to keep at
  parity with the file path. **Deferred**, not rejected: it is a reasonable later
  extension once Option A is in, behind its own decision.

### Option C — pod writes the rotated value back into its Kubernetes Secret

Rejected under B9: the pod would need a service-account token with `update` on Secrets.
That is a cluster credential the guard forbids today (`automountServiceAccountToken: false`).
It also grants write access to a Secret other pods may read.

## 4. Rejected options (each weakens a control or defeats a target)

Listed so that no implementation brief reaches for them. Each is a **STOP**, not a trade-off.
Some rows cite a control that is Target rather than Enforced (section 2). Those options are
rejected because they would build the opposite of the target into the design, not because
they weaken something the code enforces today.

| Option | Why rejected |
|---|---|
| Supply the role PAT as an env var (`envFrom` a Secret holding `GITLAB_TOKEN`) and let the preflight accept it | Defeats the B2 and B3 targets (both Target, not enforced today: section 2) by making an environment token the designed credential source, against adopting-assay-gitlab.md line 1266. Every child process inherits it, and rotate-on-mint has nowhere to persist the successor. |
| Skip or relax the PEM check whenever the PEM is absent, or default the forge to GitLab when no PEM is mounted | Converts a missing credential into a different forge selection. The preflight would then pass on an absent credential (B1). Forge selection must be explicit. |
| Mount the Secret read-write, or relax `defaultMode`/`0600` to let a rotation write into it | secrets.md §2 lines 66–67 forbid a writable mount. It also does not work: Secret volumes are projected read-only. Relaxing the `0600` check weakens B5. |
| Disable rotate-on-mint in containers (mint with `--no-rotate` everywhere and have an outside actor rotate and push a fresh Secret) | Removes the "captured token dies at the next mint" property (spec §5, B6). The custody guarantee becomes an operator schedule. |
| `emptyDir` custody seeded from the Secret at every start | After the first rotation, every restart re-seeds a dead value. That is a lockout on every restart, or, if seeding is skipped, a rotation with no persistence. |
| One custody volume shared by several roles | Breaks role separation (B7) and lets one role's link reach another's file. The provider refuses foreign links, but the layout must not invite them. |
| Preflight that rotates (contacts the forge) at boot | Spends a rotation on every start and adds a network dependency to the fail-closed check. The preflight is a read-only custody check, the same shape as `desktoken --no-rotate`. |

## 5. Proposed preflight shape (for the implementation brief, not implemented here)

- `ASSAY_FORGE` selects the forge, with values `github` or `gitlab`. **Unset means `github`**,
  so every existing deployment behaves exactly as today. Any other value exits `78` and names
  the variable.
- For `github`: today's PEM and model checks, unchanged.
- For `gitlab`: no PEM is required. The preflight requires:
  - `GITLAB_API_BASE` is set (B8). **Target behaviour, not current:** the base must use the
    `https` scheme. At the pinned commit the provider checks only that the base is set, so
    refusing a non-`https` base is a new control (section 7, item 5). Once it exists, the
    preflight relies on the provider's check rather than re-implementing it;
  - the role's custody passes the provider's own read-only check. The implementation calls
    the shipped `desktoken --no-rotate <role> --forge gitlab` (no network contact, no
    rotation, prints the path only) rather than re-implementing B5 in shell. Its non-zero exit
    maps to `78`, and its stdout (a path) is the only thing echoed;
  - the custody **directory** is writable by the desk user, so that a later rotation fails
    before contacting the forge, never after.
  - The model-credential checks are unchanged.
- If a pod sets `ASSAY_FORGE=gitlab` **and** has a PEM mounted, it refuses (D6). One forge's
  credential per pod.
- The banner prints the forge, the custody path and "present". It never prints a value.
- Mapping `ASSAY_DESK` (`worker-desk`, …) to the credential role (`worker`, …) must reuse the
  tools' existing desk-to-role binding, not a second table in shell (D7).

## 6. Open decisions for the owner

All of these concern credential custody, identity and a security preflight. These are inside
the human-gated set, so **every item below needs a human ruling** before an implementation
brief may start. None is decided by this draft. Each has a recommended default.

| # | Decision | Options | Recommended default |
|---|---|---|---|
| D1 | Custody location | A (PVC, init-container seed) · A′ (PVC, entrypoint seed) · B (external store) | **A**. B stays a later, separately ruled extension. Choosing A also rules on both B9 guard changes: narrowing the `initContainers` refusal (check.py 260–262) to the one seed container shaped in D2, and checking a GitLab pod against the exact env, volume, mount and shared-Secret shape in section 7 item 3 in place of the PEM-shaped rules (check.py 290–293, 298–310). A′ leaves the `initContainers` refusal unchanged but needs the same replacement. |
| D2 | Seed lifecycle | seed-if-absent only · operator places the first file by hand (no seed Secret at all) | **Seed-if-absent**, init container only, seed never mounted in the main container. Never overwrite existing custody. The ruling fixes the one init container the guard will then accept (its image, command, mounts and securityContext) and the seed Secret volume's name, item, mode and mount path. |
| D3 | Forge selector default | unset → `github` · unset → exit 78 (explicit everywhere) | **Unset → `github`**, so existing manifests and `desk-run.sh` users see no change. An unknown value exits 78. |
| D4 | `glab` in the base image | add a pinned `glab` · leave it out | **Leave it out.** No desk path needs it; renewal is a human-run, owner-PAT operation outside the desk. |
| D5 | At-rest requirements for the custody PVC | document only · require an encrypted StorageClass and exclusion from backups in the GitLab overlay | **Document and make it a `check.py` NOTICE**, not a hard refusal, because the StorageClass is cluster-specific. Open to a stricter ruling. |
| D6 | Mixed credentials in one pod | refuse · allow both | **Refuse** (one forge's credential per pod). |
| D7 | Desk-to-role mapping source | reuse the tools' existing binding · a new table in the entrypoint | **Reuse the existing binding.** The implementation brief names the exact entrypoint after checking it is importable from the image. |
| D8 | Who owns PVC-loss recovery | the existing owner re-issue runbook · new tooling | **The existing runbook** (adopting-assay-gitlab.md §5), with a container-specific note in `docs/docker.md`. |

### Design-approval gate

Briefs implementing this design would be **risk-gated** (credentials and a security control),
so the design-approval gate in `spec/lifecycle-v1.md` §4.4 binds their `todo → in-progress`
transition. That gate needs an **approved design-decision record** (`DR-<slug>`, schema
`decision-v1`, kept under `docs/streams/decisions/`) whose `decided-by` is a dated
`human:<name>` stamp. A model sign-off cannot stand in for it. This draft does not author
that record or assert any ruling. The expected next step is that the owner rules on D1–D8,
and the record is written from that ruling.

## 7. How implementation briefs follow

The briefs below are written only after the record above is approved. Each cites it with
`design:`. The likely decomposition, for `author-brief` to refine:

1. **Contract.** A `containers/secrets.md` revision: add the GitLab custody class to the §1
   inventory, a GitLab arm in §5, and a per-surface recipe. This is normative and
   human-reviewed per its own lines 22 and 28–31.
2. **Preflight.** A forge-aware `containers/entrypoint.sh` (section 5 shape), with tests:
   an exit-`78` case for every missing item on each forge, the unset-forge path unchanged,
   and a mutation proof that dropping any check turns a test red. `desk-run.sh` gains the
   matching docker/compose surface.
3. **Kubernetes.** A GitLab component or overlay (init-container seed, no `app-pem` volume,
   `ASSAY_FORGE`/`GITLAB_API_BASE` inline env). `check.py`'s `--base` mode admits only the
   local base (lines 155–167), so the overlay needs its own render admission, as the
   compatibility component has (lines 370–383). Under Option A the guard changes in exactly
   the two B9 ways and no others. A pod is a GitLab pod when its main container's inline env
   carries `ASSAY_FORGE=gitlab`; every other pod is checked by today's rules, unchanged. A
   GitLab pod must have exactly this shape:
   - **Inline env** (replaces lines 290–293): exactly `ASSAY_DESK=<role>`,
     `ASSAY_FORGE=gitlab`, `GITLAB_API_BASE=<non-empty>` and `GODEBUG=multipathtcp=0`. No
     `ASSAY_APP_PEM_FILE` and no other entry.
   - **Volumes** (replaces lines 298–300): exactly one, a Secret volume for the role's seed,
     with the name D2 fixes. No `app-pem` volume (D6), and no host, projected, socket or
     other extra volume.
   - **Seed Secret** (replaces lines 301–304): `secretName` set, not optional, one item, and
     the item and `defaultMode` D2 fixes.
   - **Main-container mounts** (replace lines 305–307): exactly `work` at `/work`. The seed
     volume is never mounted in the main container.
   - **Init container** (narrows lines 260–262): exactly one, whose image, command,
     securityContext and mounts (the seed volume read-only and `work`) equal the values D2
     fixes. A second init container, any other init container and any
     `ephemeralContainers` are still refused.
   - **Shared-Secret set** (replaces lines 308–310): the model Secret and the seed Secret.
     Neither may appear in another role's set.

   The model Secret rule (lines 294–297) and every other rule in `structured()` (lines
   213–328) stay as they are today. Under A′ the init-container rule is not narrowed, and the
   main container mounts `work` and the seed volume read-only at the path D2 fixes. Fixtures,
   each of which the guard must refuse: a GitLab pod with an init container that differs from
   the accepted one in image, command, mounts or securityContext; one with two init
   containers; a GitHub pod with any init container; a GitLab pod that mounts the seed in the
   main container; one with an extra inline env entry, or a token in env; one that keeps
   `ASSAY_APP_PEM_FILE` or an `app-pem` volume; one with an extra volume or an extra mount;
   one whose seed Secret is optional or carries an extra item; and one whose seed Secret is
   shared with another role, or equals its own model Secret. The unchanged base must still
   pass.
4. **Rotation under the container user.** Tests as `999:999` on a non-root filesystem:
   - rotate succeeds and persists;
   - a restart keeps the live value, and the seed never overwrites it;
   - a read-only custody directory refuses **before** any forge contact;
   - a lost PVC reports the lockout with the recovery path named;
   - custody stays exactly `0600` across a pod restart and a volume re-attach under
     `fsGroup: 999` (Option A, **unverified** today; see "Group bits from `fsGroup`").

   Each check that needs a GitLab instance names a **non-production** instance in the
   Verify table's `Env` column (`service:<name>`). These checks are never hermetic CI.
5. **API base scheme.** The credential provider refuses a non-`https` `GITLAB_API_BASE`
   before first contact, the same way B8 refuses an unset one, with a test that such a base
   is refused before any forge contact and a Verify row. If a loopback exception for a local
   test stub is kept, the brief names it exactly. This is a new control: §5 states the
   `https` requirement as target behaviour. The same brief also closes a B2/B3 target: the
   in-container dispatch path's handling of the GitLab credential in a child process's
   environment is brought to the B3 shape, with a test and a Verify row.
6. **Docs.** `docs/docker.md` and `docs/adopting-assay-gitlab.md` describe the container
   and Kubernetes setup. The public site's GitLab page is built from the site's own source
   repository and changes there, not in this repository.

Out of scope for all of them: any change to the GitHub PEM path's behaviour, and any
relaxation in section 4.
