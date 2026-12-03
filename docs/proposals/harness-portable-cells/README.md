# Harness-portable container and Kubernetes cells — design draft

**Status:** draft — design and decision draft for issue #8295 only. It changes no code,
workflow, script, manifest, image or allow-list, and it grants no implementation authority.

Issue: #8295 (follow-up to the out-of-scope note in #7918)

Sources: public Assay at `7e38536815113179c656d63bacc1a1cfe31f403a`, read on 2026-12-03.
Every `path:line` cite below is at that commit. None of the cited files differ from the
draft's first pin, `4bb62922718c22c3b47333043f1c4115f1de8113`. Statements about third-party
CLIs that this draft could not check from the repository are marked **could-not-check**; they
are inputs for the measurement briefs in [Delivery](#delivery-after-approval), not facts.

## Problem

Teams that run a harness other than Claude Code cannot use container or Kubernetes cells
today. The issue names three separate blocks. The intake triage on the issue splits them the
same way and rates part 1 as the security-bearing one.

1. **Model-credential preflight is Anthropic-centric.** The shared image entrypoint accepts
   only the Anthropic set, the Bedrock bearer value, two mounted-file forms and static AWS keys
   paired with `CLAUDE_CODE_USE_BEDROCK` (`containers/entrypoint.sh:63-105`). The normative
   contract enumerates the same set (`containers/secrets.md:73-112`). A Cursor, Codex or Gemini
   key, or a short-lived cloud workload identity, fails the preflight.
2. **Cursor is refused outside house cells.** `cellctl` refuses `CELL_HARNESS=cursor` for
   every non-house kind: `k8s`, `container` and `scrubbed` (`tools/desk/cmd/cellctl/cell.go:29`).
   The refusal sits at cell load (`tools/desk/cmd/cellctl/cell.go:598-600`), in the shared
   configuration check `cursorConfigurationError` (`tools/desk/cmd/cellctl/cursor.go:72-75`) and
   at desk launch (`tools/desk/cmd/cellctl/desk.go:109-111`). The shared check has four callers:
   `check` (`check.go:71`), `show` (`show.go:99`), `set` (`set.go:232`) and `up` (`up.go:375`).
3. **No `agy` / `gemini` harness target.** `harnessgen` has `resident`, `codex` and `cursor`
   verbs only (`tools/harnessgen/main.go:51-57`). The harness-portability stream lists Gemini
   as out of scope, "the seam permits them; no artifacts are authored"
   (`docs/streams/harness-portability/README.md:151-152`).

### Corrections to the issue text, from the source

- `deskinstall --harness` accepts only `cursor` (`tools/desk/cmd/deskinstall/cli.go:124-125`).
  It does not generate `claude` or `codex` bundles. The `codex` bundle comes from `harnessgen`.
- Codex is **not** refused on native container cells, and it has a documented credential
  path there. The container plan accepts `claude` and `codex`
  (`tools/desk/internal/cellcontainer/config.go:357-359`), and `cellctl new` writes
  `CODEX_MODEL_<role>` pins for a codex cell (`tools/desk/cmd/cellctl/container_native.go:319-321`).
  The plan mounts a model-credential file for `claude` only (`config.go:404-409`). For the
  native image, "image building, workspace provisioning and model login remain explicit
  provisioning operations" (`docs/cellctl.md:2194-2199`), and each role's persistent state is
  its work volume at `/work` (`config.go:381`). On the other cell kinds the Codex credential is
  a persisted `codex login` under `CODEX_HOME`: `cellctl new` prints that provisioning step
  (`tools/desk/cmd/cellctl/new.go:570`) and `cellctl check` verifies it
  (`tools/desk/cmd/cellctl/check.go:553-554` for `scrubbed`, `check.go:598-602` otherwise).
  So on `cellctl` cells, the native container kind included, a provisioned Codex login is the
  repository's documented credential model. The image surface is different: nothing under
  `containers/` documents a Codex login there (see B2 and D2). What part 2
  lacks for Codex on a native container is an end-to-end qualification record.
  **could-not-check:** this draft found no such record. On a `container` cell the host-side
  `cellctl check` hands over to the image's own check (`check.go:90-121`); whether that check
  verifies the provisioned login is not visible from this repository.
- The install-status table the issue quotes is published from documentation kept outside
  this repository. This draft proposes no change to it. Under the issue's own rule that table
  moves only after qualification (part 2).

## Two container surfaces, not one

The issue's "container cell" covers two surfaces with different boot paths and credential
models. A design that changes only one leaves the other unchanged.

| Surface | Boot path | Model credential today |
|---|---|---|
| Desk images run directly (`docker run`, compose, the Kubernetes compatibility package) | `containers/entrypoint.sh` preflight | Runtime env from an operator env-file or one `envFrom` Secret (`secrets.md:116-189`) |
| Native container cell (`CELL_KIND=container` with `CELL_CONTAINER_CONFIG`) | `cellctl` container plan. The image implements the `paused` and `handoff` actions and consumes `CELL_HARNESS` (`docs/cellctl.md:2194-2199`); it does not run `containers/entrypoint.sh` | `claude`: a private regular file bound read-only at `/run/secrets/model-token` (`config.go:404-409`; file checks in `CheckFiles`, `config.go:431`). `codex`: a login set up as an explicit provisioning operation (`docs/cellctl.md:2194-2199`); no plan-level credential mount. |

The Kubernetes compatibility package is offline-reviewed. Its own README says it is a
template, not an admitted managed cell (`containers/k8s/README.md:1-27`).

**Which surface each part binds.** Option 1A and its P1 acceptance rows bind the image
surface only: `docker run`, compose and the compatibility package, the three that boot
through `entrypoint.sh`. They do not reach native container cells. The native surface keeps
its own model, a plan-mounted file for `claude` and a provisioned login for `codex`; any
change there is part 2 (2A).

## Security-control boundaries (must not weaken)

Each item below is an existing control. No option in this draft may delete, disable or
relax any of them or the CI assertion behind it. An option that would do so is listed under
[Rejected](#rejected-options). The one other place it may appear is as the non-default
alternative of an open decision that needs a human ruling (D2's login form); it is never a
recommended default. `secrets.md:27-31` already states that weakening
any of the three layer controls is a human decision.

- **B1 — No secret in any image layer.** Three controls back it: the contract, the
  layer scan (`containers/scripts/layer-secret-scan.sh` with its `.test.sh` and `.mutate.sh`
  proofs) and the repository leak-sweep (`secrets.md:9-31`, `secrets.md:391-421`). A new
  credential class is runtime-only, like every existing one.
- **B2 — Fail closed, no ambient fallback.** A missing credential produces a named error and
  a non-zero exit (78). The desk never starts in a degraded mode and never resolves to a host
  or on-disk credential that the operator did not deliberately supply at runtime. The
  credential chain must "terminate at the **runtime-injected** credential and nowhere else"
  (`secrets.md:366-367`), and `$HOME`/config resolves to no host-mounted profile directory the
  operator did not "deliberately supply as a runtime secret" (`secrets.md:369-371`). The boot
  check accepts a value in the runtime environment or an explicitly mounted, operator-supplied
  file (`secrets.md:381-383`) (`secrets.md:356-387`, `entrypoint.sh:9-15`,
  `entrypoint.sh:107-112`). On the image surface, where `HOME` is the persistent `/work` volume
  (`containers/base/Dockerfile:274-289`), a CLI login left on that volume is not the
  runtime-injected credential, so the chain may not terminate there (`secrets.md:366-367`).
- **B3 — Presence of a value, never a value printed.** The preflight checks that a variable
  is set or a file is readable. It never echoes a value (`entrypoint.sh:21-24`).
- **B4 — Kubernetes compatibility assertions** in `containers/k8s/check.py`, in
  `structured()` (`:213`): credential-free ServiceAccount with automount off (`:241-243`); pod
  automount off (`:258-259`); only three inline env values (`:290-293`); exactly one
  role-specific model Secret via `envFrom` (`:294-295`), required and unprefixed (`:297`); only
  the PEM Secret volume, "host/projected/socket/extra volumes forbidden" (`:298-300`); no Secret
  shared between roles (`:308-310`); default-deny ingress and egress with DNS-only egress in the
  base (`:320-328`). The base's committed hostile set, `containers/k8s/testdata/mutations.py`
  (run from `check.py:582-586`), holds these red, among them `agent-sa-token`,
  `projected-sa-token`, `host-path` and `open-egress`. The compatibility profile's own
  mutations (`check.py:493-509`) do the same for that profile, among them `token-automount`,
  `broad-mount` and `missing-network`.
- **B5 — Cursor isolation.** A Cursor launch strips every `ANTHROPIC_*`, `CLAUDE_CODE_*`
  and `CLAUDE_CONFIG_DIR` variable from its environment (`cursor.go:58-69`, applied at
  `launch.go:340`; this is the only place the stripping is implemented). It refuses a model
  policy and a provider, so it never borrows a Claude endpoint (`cursor.go:70-83`). B5 covers
  Cursor launches by `cellctl` only. **Codex has no such isolation today:** its process
  environment "is left as inherited" (`tools/desk/cmd/cellctl/launch.go:298-300`), and its
  command environment forwards `CLAUDE_CONFIG_DIR` on purpose
  (`tools/desk/cmd/cellctl/codex_environment.go:52-54` and `:71`). The image surface has none
  either: `entrypoint.sh:63-105` checks that a credential is present and strips nothing.
  Extending isolation to Codex and to the image surface would be a new boundary, not an
  existing one, and is put to the owner as D10.
- **B6 — Role secrets and the dev-env file stay separate from model credentials.**
  `ASSAY_ROLE_SECRET_*` holding-window rules (`secrets.md:191-271`) and the `DEVENV_*`
  allow-list (`secrets.md:273-352`) are unchanged. A new model-credential name must not fall in
  either namespace and must not reach a Verify row.
- **B7 — A private, read-only credential file on the native surface.** A plan credential under
  `/run/secrets/` must be a private regular file, bound read-only (`CheckFiles`, `config.go:431`).

### A latent gap this work must not widen

The image preflight is **harness-agnostic**: any one recognised credential passes it,
whichever CLI the container will run (`entrypoint.sh:69-88`). Today that is harmless, because
the recognised set and the default CLI are both Claude's (`containers/base/Dockerfile:255-272`).

The image routes `HOME` and the XDG directories onto the persistent `/work` volume
(`containers/base/Dockerfile:274-289`), so a CLI's own login survives restarts. A provisioned
`codex login` is the documented provisioning path on `cellctl` cells and native container
cells (see the corrections above). It is not documented or accepted on the image surface:
nothing under `containers/` mentions Codex, and B2's contract excludes an on-disk profile that
was not supplied as a runtime secret (`secrets.md:366-371`). Admitting a provisioned login
there relaxes B2, so it is D2's human call. It is not part of closing this gap.

The gap is the pairing. Suppose `OPENAI_API_KEY` or `CURSOR_API_KEY` were simply appended to
the existing loop. A container for harness X could then pass the preflight on harness Y's key.
The pass would then say nothing about the credential X will use. If X has no accepted
credential of its own, the container starts anyway and fails later, without the named
preflight error. That is the "missing credential ⇒ named error ⇒ non-zero exit" contract B2
requires (`secrets.md:385-387`) and the "started on an unknown credential" failure it forbids
(`secrets.md:372-375`). The fix is to key the preflight on the harness, and to list each
harness's accepted forms, a provisioned login included where D2 admits it. A longer shared
list is not the fix.

## Options

### Part 1 — credential preflight (image surface)

| Option | What it does | Trade-offs |
|---|---|---|
| **1A. Harness-keyed preflight, static runtime keys (recommended first)** | The entrypoint reads `CELL_HARNESS` (D4). No new selector variable is added. Unset means `claude`. It checks only that harness's credential set: today's Anthropic set for `claude`; for `codex`, an OpenAI key or an explicit mounted-file form; a Cursor key for `cursor`. A provisioned `codex login` under `CODEX_HOME` (whose presence `codex login status` would report) is added to the `codex` set only if D2 admits it. Until D2 is ruled, the login form is not accepted, and a `codex` container whose only credential is a persisted login exits 78. A value outside the harness vocabulary refuses. That vocabulary has one owner, `cellctl`'s `harnessValues` (`tools/desk/cmd/cellctl/cell.go:31`). The entrypoint keys its table by those values and adds no list of its own, and the brief pins the two together with a parity check. `gemini`/`agy` enter only after D6 adds them there. `secrets.md` §1, §3 and §5 gain a per-harness table. 1A does not reach native container cells, which do not boot through `entrypoint.sh`. The native plan's own closed set (`config.go:254`, `config.go:286`, `config.go:357`) is unchanged by 1A. | Closes the latent gap above as well. Keeps every boundary as long as the login form stays out; admitting it relaxes B2 and is D2's human call. Behaviour for existing `claude` images is unchanged when the variable is unset. No new variable or vocabulary, only a table per harness. Long-lived static keys remain the operator's rotation burden, as today. 1A checks presence only and strips nothing, so a `cursor` or `codex` container whose env also carries `ANTHROPIC_*` names still hands them to its CLI; whether the image surface enforces isolation is D10. |
| **1B. 1A plus file-mounted cloud workload identity on the docker/compose surface** | Accepts AWS web-identity (`AWS_ROLE_ARN` + `AWS_WEB_IDENTITY_TOKEN_FILE`) only when the file is readable at an operator-mounted path. This mirrors the existing `ANTHROPIC_IDENTITY_TOKEN_FILE` and `GOOGLE_APPLICATION_CREDENTIALS` rule that "a bare env pointing at nothing is not a credential" (`entrypoint.sh:75-83`). | Short-lived credentials are a real improvement over static keys. On docker and compose the operator still supplies the file deliberately, so B2 holds. It does **not** extend to the Kubernetes compatibility package, where the file would arrive by a projected volume that B4 forbids. |
| **1C. A separate, opt-in Kubernetes workload-identity profile** | A new overlay with its own per-role ServiceAccount, an explicit projected-token volume with a fixed audience, and explicit egress to the identity endpoint. It is checked by a **separate** assertion set that is added, not substituted. The base compatibility profile, every B4 assertion in `check.py` and every case in `containers/k8s/testdata/mutations.py` stay byte-identical. | The only route to IRSA or EKS Pod Identity that leaves B4 intact. It turns a ServiceAccount into a credential-bearing identity and adds an egress path, exactly what the base set's `agent-sa-token`, `projected-sa-token` and `open-egress` cases reject. Identity, auth and network policy are human-gated, so it needs its own design-decision record. With IRSA the cluster's admission webhook injects the env and the volume, which the offline render never shows. With Pod Identity the credential source is an out-of-band association plus a node-local endpoint. The new profile's checks must therefore prove what the pod receives at admission, not only what the manifest says. **could-not-check** offline: that is a live qualification row. |

### Part 2 — Cursor and Codex on container and Kubernetes cells

The Cursor refusal is one gate over four kind-and-profile combinations. `k8s` is the default
kind (`docs/cellctl.md:1838`) and the recommended kind for a local second cell beside the
house cell (`docs/cellctl.md:84-85`). It "keeps its existing local launch path unless the cell
explicitly sets `CELL_KUBERNETES_CONFIG`" (`docs/cellctl.md:2609-2610`). Only `k8s` with
`CELL_KUBERNETES_CONFIG` is a Kubernetes compatibility cell (`docs/cellctl.md:725-726`;
`kubeSelected`, `tools/desk/cmd/cellctl/kube_compat.go:23-25`). Cluster qualification therefore
says nothing about the local `k8s` path.

| Kind and profile | Cursor today | After 2A | After 2B |
|---|---|---|---|
| `container` (native) | refused | admitted, with its qualification record | unchanged |
| `k8s` with `CELL_KUBERNETES_CONFIG` (compatibility) | refused | refused | admitted for this profile only, with its qualification record |
| `k8s` without `CELL_KUBERNETES_CONFIG` (local default, second cell) | refused | refused | refused |
| `scrubbed` | refused | refused | refused |

Local `k8s` and `scrubbed` cells are **out of scope** for this draft and stay refused (D9).
Every lift is keyed on the kind and profile above, never on "not house", so a lift for one
row cannot admit another.

| Option | What it does | Trade-offs |
|---|---|---|
| **2A. Native container surface first (recommended)** | Extend the plan's harness set to `cursor`. Give `cursor` a plan-level credential file like `claude`'s (B7 rules), and carry B5's env stripping into the container launch. `codex` keeps its provisioned login (D2 decides whether a plan-level file is offered as well). Lift the cell-load, shared-check (all four callers) and launch refusals for `CELL_KIND=container` only. Record a live end-to-end desk-loop run per harness. | Reuses the existing credential-file pattern and its checks. Smallest boundary change. Codex already passes the plan validator and has a provisioning path, so its gap is qualification. |
| **2B. Kubernetes compatibility qualification** | After 1A, run Codex and Cursor in the compatibility package with the harness key in the role's single `envFrom` Secret. No manifest assertion changes. Lift the Cursor refusal for `k8s` cells with `CELL_KUBERNETES_CONFIG` only, with a qualification record. The local `k8s` path and `scrubbed` stay refused. | Needs live cluster runs, which an agent cannot do offline (C3). Comes after 1A, because the package boots through the same entrypoint. B5 does not reach this surface: an `envFrom` Secret that also carries `ANTHROPIC_*` or `CLAUDE_CODE_*` names hands them to the Cursor or Codex CLI unless D10 adds isolation. |
| **2C. Both surfaces in one change** | — | Couples a reviewable code change to live qualification on two surfaces. Not recommended. |

The first-run installer currently defaults to the Claude Code package and installs whatever
`AGENT_CLI_PACKAGE` names (`containers/base/Dockerfile:255-272`). Each additional CLI is a new
third-party install inside the image. It needs the repository's dependency admission (a
risk-summary issue per CLI and version) before any brief installs it. Whether each CLI installs
through npm at all is **could-not-check** here.

### Part 3 — `agy` / `gemini` harness targets

| Option | What it does | Trade-offs |
|---|---|---|
| **3A. Capability ground truth first (recommended)** | A measurement spike in the shape of harness-portability brief 01. It records which instruction files, skill directories and hook or monitor capabilities each CLI actually reads, at a pinned version. | Every fact about these CLIs is could-not-check in this draft: context-file names, the skill directory layout and headless behaviour. A generator built on assumed facts is the drift the harness-portability stream exists to prevent. |
| **3B. Generator target directly** | A `harnessgen gemini` / `agy` verb that maps resident rules and skills onto the files the issue names. | Faster. Assumes unmeasured behaviour, and changes the ruled target-harness set without a ruling. |

## Open decisions

Each decision has a recommended default. "Human ruling" means the call falls in the
human-gated set (identity and auth, weakening or adding a security boundary, the ruled
harness set). A model or desk does not settle it. Nothing in this draft asserts that any
ruling exists.

| # | Decision | Recommended default | Human ruling? |
|---|---|---|---|
| D1 | Preflight shape on the image surface: harness-keyed (1A) or a longer harness-agnostic list | Harness-keyed. The longer list is rejected (R1). | **Yes.** It changes the credential-acceptance control. |
| D2 | Which credential forms each non-Claude harness may use: static key names, a mounted-file form, a provisioned CLI login, and whether an OpenAI-compatible gateway base URL is a supported non-secret selector | One primary key per harness plus an explicit mounted-file form, and **no** provisioned `codex login` on the image surface, which keeps B2. Why the login stays out: on the image surface it would sit on the `/work` volume (`containers/base/Dockerfile:274-289`; a per-role work PVC in the compatibility package, `containers/k8s/check.py:311-312`), which the agent itself can read and write. And `codex login status`, as the repository uses it, shows only that some login exists, not which account is logged in (`check.go:702-705`); a saved login can pass it and still fail to refresh (`check.go:596-597`). That is close to the "started on an unknown credential" failure `secrets.md:372-375` forbids. The alternative the ruling may choose is to admit the login form there; that relaxes B2 (`secrets.md:366-371`). The login is the documented form on the `house`, `k8s` and `scrubbed` kinds (`new.go:570`, `check.go:553-554`, `check.go:598-602`) and a provisioning operation on native `container` cells, where its check is could-not-check (`docs/cellctl.md:2194-2199`, `check.go:90-121`). Until this decision is ruled, the image surface does not accept the login form. Endpoint selectors, an OpenAI-compatible base URL included, are non-secret, but a selector decides which host receives the key. The brief must therefore require that a selector come only from the operator's runtime environment (env-file, compose env or the role's `envFrom` Secret), never from agent-writable state such as a config file on `/work`, and pin a row for it. Whether `ANTHROPIC_BASE_URL` can be set from agent-writable state today is could-not-check here; the same row should cover it. | **Yes.** It widens the accepted credential set on the image surface. Admitting the login form, the non-default alternative, would relax B2. Open; no ruling recorded. |
| D3 | Cloud workload identity: none yet, 1B only, or 1B + 1C | None in the first delivery. Take 1B next if wanted. Take 1C only with its own design-decision record. | **Yes.** Identity and auth, plus network policy. |
| D4 | Harness selector on the image surface | Reuse `CELL_HARNESS` and `cellctl`'s `harnessValues` vocabulary. No new variable and no image-side list. Unset means `claude`, which preserves current behaviour. A value outside the vocabulary refuses. | No. Reversible; the owner may override. |
| D5 | Where non-Claude CLIs come from in public images | Per-harness first-run install, version-pinned, never baked (licence and B1). Each CLI admitted through a risk-summary issue first. | Dependency admission, not a ruling. A release younger than 7 days needs the driver's bless. |
| D6 | Add `gemini`/`agy` to the target-harness set | Spike first (3A). Decide the column after the measurement. | **Yes.** The ruled harness set changes. |
| D7 | Stream home | Parts 1–2 route to `docs/streams/desk-containers/`, part 3 to `docs/streams/harness-portability/`. | No. |
| D8 | Layer-scan patterns for new key shapes | Add a pattern for each new credential class whose shape is not already covered. Never retire or narrow an existing pattern. | No for an addition. It strengthens B1 and is reviewed like any security change. Any narrowing is R3. |
| D9 | Cursor on local `k8s` cells (no `CELL_KUBERNETES_CONFIG`) and `scrubbed` cells | Out of scope here; both stay refused. A separate proposal if a team needs them. | No to keep them refused. Admitting either needs its own design. |
| D10 | Environment isolation for Codex and on the image surface. Today only a `cellctl` Cursor launch strips `ANTHROPIC_*`, `CLAUDE_CODE_*` and `CLAUDE_CONFIG_DIR` (B5). A `cellctl` Codex launch inherits them (`launch.go:298-300`, `codex_environment.go:52-54` and `:71`), and the image surface strips nothing (`entrypoint.sh:63-105`) | Add a new isolation boundary for the surfaces 1A and 2B open: on the image surface, a `cursor` or `codex` container whose environment also carries an `ANTHROPIC_*` or `CLAUDE_CODE_*` name or `CLAUDE_CONFIG_DIR` either exits 78 naming the variable or has the name removed before the CLI starts. The brief picks one behaviour and pins it. For the `cellctl` Codex launch, the ruling also says whether the process env is stripped the same way, and whether the deliberate `CLAUDE_CONFIG_DIR` forward to Codex command subprocesses stays (it exists so that rechecks can reach Claude routes, `codex_environment.go:52-53`). This is a recommendation only. It is not adopted here, and until it is ruled no brief may treat it as an existing control. The acceptance rows marked D10 apply only if it is adopted. | **Yes.** It adds a security boundary and changes what Codex launches receive. Open; no ruling recorded. |

## Rejected options

Listed so nobody proposes them again. Each one weakens a control in
[Boundaries](#security-control-boundaries-must-not-weaken), so each is a STOP, not a trade-off.

- **R1 — Append the new names to the existing any-one-of loop.** One harness's key would then
  admit another harness's container, so the preflight no longer proves that the running CLI
  has a credential. It breaks B2 through the pairing gap described above.
- **R2 — Relax the base Kubernetes compatibility assertions.** That means allowing
  ServiceAccount token automount, a projected volume, a credential-bearing ServiceAccount, or
  non-DNS egress in the base, or dropping a matching hostile case from
  `containers/k8s/testdata/mutations.py` or the compatibility mutations. It weakens B4.
  Workload identity goes through 1C or not at all.
- **R3 — Retire or narrow a layer-scan pattern to admit a new key shape.** It weakens B1.
- **R4 — Count an endpoint pointer alone as a credential.** Examples: a container-credentials
  URI variable, or a token-file variable whose file is absent. That is the ambient source B2
  forbids and contradicts `entrypoint.sh:75-77`.
- **R5 — Let a `cellctl` Cursor launch, or the native Cursor container that 2A adds,
  inherit Anthropic variables or a Claude config directory.** It weakens B5, which
  `cursor.go:58-69` implements. R5 covers Cursor only. Codex has no such isolation today
  (`launch.go:298-300`, `codex_environment.go:52-54` and `:71`), and neither does the image
  surface (`entrypoint.sh:63-105`), so a Codex launch or an image-surface container that
  inherits these names is current behaviour, not a weakening of an existing control. Whether
  to add that isolation is D10.
- **R6 — Lift the Cursor refusal on "not house" or on any `k8s` cell.** A compatibility
  qualification record would then admit Cursor on local `k8s` cells too, which it never
  tested. Each lift is keyed on the kind and profile it qualified.

## Acceptance examples (for the briefs)

These are the behaviours the implementation briefs' Verify tables should pin. The P1 rows run
on the image surface (`entrypoint.sh`); the P2 rows run on `cellctl`. Each set names one
boundary case. Rows marked D10 apply only if the owner adopts D10; until then they describe
a proposed boundary, not an existing one.

- P1: a `claude` container with only an OpenAI key set exits 78 and names the `claude` set.
- P1: a `codex` container with an OpenAI key passes. A `codex` container whose only credential
  is a provisioned `codex login` under `CODEX_HOME` exits 78 and names the `codex` set while D2
  is unruled or rules the login form out. It passes only if D2 admits that form. A
  `codex` container with neither, but an Anthropic key, exits 78 and names the `codex` set.
- P1: an empty variable, or a file variable naming an absent file, exits 78. A `CELL_HARNESS`
  value outside `harnessValues` exits 78.
- P1: the entrypoint's harness table and `harnessValues` hold the same values (parity check).
- P1: preflight output never contains a credential value (B3). The check plants a sentinel
  value and greps the output for it.
- P1: `layer-secret-scan` goes red on a planted fake key of each newly covered shape (D8).
- P1: an endpoint selector (an OpenAI-compatible base URL, and `ANTHROPIC_BASE_URL`) takes
  effect only from the runtime environment. One planted in agent-writable state on `/work`
  does not change the host the CLI sends its key to (D2).
- P1, D10 (1A): a `cursor` or `codex` container on `docker run` or compose whose environment
  also carries an `ANTHROPIC_*` or `CLAUDE_CODE_*` name or `CLAUDE_CONFIG_DIR` exits 78 and
  names the variable, or, under the behaviour the brief picked, the CLI starts with none of
  those names in its environment.
- P1, D10 (2B): in the compatibility package, a Cursor or Codex pod whose role Secret also
  carries such a name gets the same outcome, and the running CLI's environment carries no
  `ANTHROPIC_*`, `CLAUDE_CODE_*` or `CLAUDE_CONFIG_DIR` name.
- P2: a native Cursor container's environment has no `ANTHROPIC_*` or `CLAUDE_CODE_*` name
  (B5).
- P2, D10: if the ruling extends stripping to the `cellctl` Codex launch, a Codex process
  environment carries no `ANTHROPIC_*` or `CLAUDE_CODE_*` name, and `CLAUDE_CONFIG_DIR` reaches
  only what the ruling allows.
- P2: a Cursor cell of kind `k8s` without `CELL_KUBERNETES_CONFIG`, or of kind `scrubbed`,
  still refuses at cell load, at each of the four shared-check callers and at desk launch
  after 2A and 2B. A `k8s` Cursor cell with `CELL_KUBERNETES_CONFIG` refuses until 2B's
  qualification record exists.
- B4 unchanged: `containers/k8s/check.py` passes on the base, with every case in
  `containers/k8s/testdata/mutations.py` and every compatibility mutation still rejected. The
  diff touches neither its assertions nor that file.

Live end-to-end rows (Codex and Cursor desk loops on a container, on a cluster, and the
1C admission proof) need non-production services. Briefs name each one as `service:<name>`.
None of them is hermetic CI.

## Delivery after approval

This draft authors no briefs. After the owner approves it, the `draft → approved` flip rides
the PR that lands the ruling (`spec/lifecycle-v1.md` §8.4). Briefs are then authored with
`author-brief` and cite this file in `sources:`. Proposed decomposition:

1. Harness-keyed image preflight and contract tables (1A, D1, D2, D4), plus D8 layer-scan
   patterns, and the image-surface isolation rows only if D10 adopts them.
2. Native container credential path and the Cursor plan (2A). Codex and Cursor live
   qualification records.
3. Kubernetes compatibility qualification for Codex and Cursor (2B), with the D10 (2B) row
   if D10 is adopted.
4. `gemini`/`agy` capability ground-truth spike (3A). A harness column follows only after D6.
5. Only if D3 selects them: the 1B file-mounted workload-identity brief, and separately the
   1C profile.

Briefs 1, 2 and 5 change identity and auth controls, so they are **risk-gated**. Under
`spec/lifecycle-v1.md` §4.4 each one needs an approved design-decision record, `DR-<slug>`
(`decision-v1`), with a dated `human:<name>` `decided-by` stamp, before it leaves `todo`. No
such record exists for this work. This draft neither creates one nor asserts one. Brief 3
inherits brief 1's record. Brief 4 is a measurement spike and changes no control.
