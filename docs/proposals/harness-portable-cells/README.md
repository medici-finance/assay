# Harness-portable container and Kubernetes cells — design draft

**Status:** draft — design and decision draft for issue #8295 only. It changes no code,
workflow, script, manifest, image or allow-list, and it grants no implementation authority.

Issue: #8295 (follow-up to the out-of-scope note in #7918)

Sources: public Assay at `4bb62922718c22c3b47333043f1c4115f1de8113`, read on 2026-12-03.
Every `path:line` cite below is at that commit. Statements about third-party CLIs that this
draft could not check from the repository are marked **could-not-check**; they are inputs
for the measurement briefs in [Delivery](#delivery-after-approval), not facts.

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
   any non-house kind in three places: cell load (`tools/desk/cmd/cellctl/cell.go:598-600`), the
   shared configuration check (`tools/desk/cmd/cellctl/cursor.go:72-75`, used by `check`, `show`
   and `set`) and desk launch (`tools/desk/cmd/cellctl/desk.go:109-111`).
3. **No `agy` / `gemini` harness target.** `harnessgen` has `resident`, `codex` and `cursor`
   verbs only (`tools/harnessgen/main.go:51-57`). The harness-portability stream lists Gemini
   as out of scope, "the seam permits them; no artifacts are authored"
   (`docs/streams/harness-portability/README.md:151-152`).

### Corrections to the issue text, from the source

- `deskinstall --harness` accepts only `cursor` (`tools/desk/cmd/deskinstall/cli.go:124-125`).
  It does not generate `claude` or `codex` bundles. The `codex` bundle comes from `harnessgen`.
- Codex is **not** refused on native container cells. The container plan accepts `claude` and
  `codex` (`tools/desk/internal/cellcontainer/config.go:357-359`), and `cellctl new` writes
  `CODEX_MODEL_<role>` pins for a codex cell (`tools/desk/cmd/cellctl/container_native.go:319-321`).
  What part 2 lacks for Codex is a model-credential path and an end-to-end qualification
  record. **could-not-check:** this draft did not find a qualification record for Codex on a
  container cell. It did not establish where a Codex container gets its model credential
  either: the plan mounts a model-credential file for `claude` only
  (`config.go:404-409`).
- The install-status table the issue quotes is published from documentation kept outside
  this repository. This draft proposes no change to it. Under the issue's own rule that table
  moves only after qualification (part 2).

## Two container surfaces, not one

The issue's "container cell" covers two surfaces with different credential paths. A design
that changes only one leaves the other unchanged.

| Surface | Boot path | Model credential today |
|---|---|---|
| Desk images run directly (`docker run`, compose, the Kubernetes compatibility package) | `containers/entrypoint.sh` preflight | Runtime env from an operator env-file or one `envFrom` Secret (`secrets.md:116-189`) |
| Native container cell (`CELL_KIND=container` with `CELL_CONTAINER_CONFIG`) | `cellctl` container plan | `claude`: a private regular file bound read-only at `/run/secrets/model-token` (`config.go:404-409`; file checks in `CheckFiles`, `config.go:431`). `codex`: no plan-level credential mount (see above). |

The Kubernetes compatibility package is offline-reviewed. Its own README says it is a
template, not an admitted managed cell (`containers/k8s/README.md:1-27`).

## Security-control boundaries (must not weaken)

Each item below is an existing control. No option in this draft may delete, disable or
relax any of them or the CI assertion behind it. An option that would do so is listed under
[Rejected](#rejected-options) and nowhere else. `secrets.md:27-31` already states that weakening
any of the three layer controls is a human decision.

- **B1 — No secret in any image layer.** Three controls back it: the contract, the
  layer scan (`containers/scripts/layer-secret-scan.sh` with its `.test.sh` and `.mutate.sh`
  proofs) and the repository leak-sweep (`secrets.md:9-31`, `secrets.md:391-421`). A new
  credential class is runtime-only, like every existing one.
- **B2 — Fail closed, no ambient fallback.** A missing credential produces a named error and
  a non-zero exit (78). The desk never starts in a degraded mode and never resolves to a host
  or on-disk credential that the operator did not deliberately supply at runtime
  (`secrets.md:356-387`, `entrypoint.sh:9-15`, `entrypoint.sh:107-112`).
- **B3 — Presence of a value, never a value printed.** The preflight checks that a variable
  is set or a file is readable. It never echoes a value (`entrypoint.sh:21-24`).
- **B4 — Kubernetes compatibility assertions** in `containers/k8s/check.py`:
  credential-free ServiceAccount with automount off (`:241-243`); pod automount off
  (`:258-259`); only three inline env values (`:290-293`); exactly one required, role-specific
  model Secret via `envFrom` (`:294-296`); only the PEM Secret volume, "host/projected/socket/extra
  volumes forbidden" (`:297-300`); no Secret shared between roles (`:308-310`); default-deny
  ingress and egress with DNS-only egress in the base (`:320-328`). The compatibility
  profile's hostile-fixture mutations hold several of these red (`:486-505`,
  `token-automount`, `broad-mount` and `missing-network` among them).
- **B5 — Cursor isolation.** A Cursor launch strips every `ANTHROPIC_*`, `CLAUDE_CODE_*`
  and `CLAUDE_CONFIG_DIR` variable from its environment (`cursor.go:58-69`). It refuses a model
  policy and a provider, so it never borrows a Claude endpoint (`cursor.go:70-83`).
- **B6 — Role secrets and the dev-env file stay separate from model credentials.**
  `ASSAY_ROLE_SECRET_*` holding-window rules (`secrets.md:191-271`) and the `DEVENV_*`
  allow-list (`secrets.md:273-352`) are unchanged. A new model-credential name must not fall in
  either namespace and must not reach a Verify row.
- **B7 — A private, read-only credential file on the native surface.** A plan credential under
  `/run/secrets/` must be a private regular file, bound read-only (`CheckFiles`, `config.go:431`).

### A latent gap this work must not widen

The preflight is **harness-agnostic**: any one recognised credential passes it, whichever
CLI the container will run (`entrypoint.sh:69-88`). The image routes `HOME` and the XDG
directories onto the persistent `/work` volume (`containers/base/Dockerfile:274-289`). A CLI's
own on-disk login therefore survives restarts. Suppose `OPENAI_API_KEY` or `CURSOR_API_KEY`
were simply appended to the existing loop. A container for harness X could then pass the
preflight on harness Y's key and run X on whatever login X persisted under `/work`. That is the
"started on an unknown credential" failure B2 forbids (`secrets.md:372-375`). The fix is to
key the preflight on the harness. A longer list is not the fix.

## Options

### Part 1 — credential preflight

| Option | What it does | Trade-offs |
|---|---|---|
| **1A. Harness-keyed preflight, static runtime keys (recommended first)** | The entrypoint reads the selected harness: `CELL_HARNESS`, which the native plan already sets (`config.go:382`), or a new image-surface variable, defaulting to `claude` when unset. It checks only that harness's credential set: today's Anthropic set for `claude`, an OpenAI key (plus an explicit mounted-file form) for `codex`, a Cursor key for `cursor`, a Gemini key for `gemini`/`agy`. An unknown harness value refuses. `secrets.md` §1, §3 and §5 gain a per-harness table. | Closes the latent gap above as well. Keeps every boundary. Behaviour for existing `claude` images is unchanged when the variable is unset. Costs one new selector variable and a table per harness. Long-lived static keys remain the operator's rotation burden, as today. |
| **1B. 1A plus file-mounted cloud workload identity on the docker/compose surface** | Accepts AWS web-identity (`AWS_ROLE_ARN` + `AWS_WEB_IDENTITY_TOKEN_FILE`) only when the file is readable at an operator-mounted path. This mirrors the existing `ANTHROPIC_IDENTITY_TOKEN_FILE` and `GOOGLE_APPLICATION_CREDENTIALS` rule that "a bare env pointing at nothing is not a credential" (`entrypoint.sh:75-83`). | Short-lived credentials are a real improvement over static keys. On docker and compose the operator still supplies the file deliberately, so B2 holds. It does **not** extend to the Kubernetes compatibility package, where the file would arrive by a projected volume that B4 forbids. |
| **1C. A separate, opt-in Kubernetes workload-identity profile** | A new overlay with its own per-role ServiceAccount, an explicit projected-token volume with a fixed audience, and explicit egress to the identity endpoint. It is checked by a **separate** assertion set that is added, not substituted. The base compatibility profile and every B4 assertion and mutation stay byte-identical. | The only route to IRSA or EKS Pod Identity that leaves B4 intact. It turns a ServiceAccount into a credential-bearing identity and adds an egress path. Identity, auth and network policy are human-gated, so it needs its own design-decision record. With IRSA the cluster's admission webhook injects the env and the volume, which the offline render never shows. With Pod Identity the credential source is an out-of-band association plus a node-local endpoint. The new profile's checks must therefore prove what the pod receives at admission, not only what the manifest says. **could-not-check** offline: that is a live qualification row. |

### Part 2 — Cursor and Codex on container and Kubernetes cells

| Option | What it does | Trade-offs |
|---|---|---|
| **2A. Native container surface first (recommended)** | Extend the plan's harness set to `cursor`. Give `codex` and `cursor` a plan-level credential file like `claude`'s (B7 rules), and carry B5's env stripping into the container launch. Lift the cell-load, check and launch refusals for `container` only. `k8s` stays refused until 2B. Record a live end-to-end desk-loop run per harness. | Reuses the existing credential-file pattern and its checks. Smallest boundary change. Codex already passes the plan validator, so most of its gap is credential and qualification. |
| **2B. Kubernetes compatibility qualification** | After 1A, run Codex and Cursor in the compatibility package with the harness key in the role's single `envFrom` Secret. No manifest assertion changes. Lift the `k8s` refusal for Cursor only with a qualification record. | Needs live cluster runs, which an agent cannot do offline (C3). Comes after 1A, because the package boots through the same entrypoint. |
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
| D1 | Preflight shape: harness-keyed (1A) or a longer harness-agnostic list | Harness-keyed. The longer list is rejected (R1). | **Yes.** It changes the credential-acceptance control. |
| D2 | Which static credential names each non-Claude harness may use, including whether an OpenAI-compatible gateway base URL is a supported non-secret selector | One primary key per harness plus an explicit mounted-file form. Endpoint selectors are runtime-only non-secret configuration, like `ANTHROPIC_BASE_URL` today. | **Yes.** It widens the accepted credential set. |
| D3 | Cloud workload identity: none yet, 1B only, or 1B + 1C | None in the first delivery. Take 1B next if wanted. Take 1C only with its own design-decision record. | **Yes.** Identity and auth, plus network policy. |
| D4 | Harness selector on the image surface | Reuse `CELL_HARNESS`. Unset means `claude`, which preserves current behaviour. An unknown value refuses. | No. Reversible; the owner may override. |
| D5 | Where non-Claude CLIs come from in public images | Per-harness first-run install, version-pinned, never baked (licence and B1). Each CLI admitted through a risk-summary issue first. | Dependency admission, not a ruling. A release younger than 7 days needs the driver's bless. |
| D6 | Add `gemini`/`agy` to the target-harness set | Spike first (3A). Decide the column after the measurement. | **Yes.** The ruled harness set changes. |
| D7 | Stream home | Parts 1–2 route to `docs/streams/desk-containers/`, part 3 to `docs/streams/harness-portability/`. | No. |
| D8 | Layer-scan patterns for new key shapes | Add a pattern for each new credential class whose shape is not already covered. Never retire or narrow an existing pattern. | No for an addition. It strengthens B1 and is reviewed like any security change. Any narrowing is R3. |

## Rejected options

Listed so nobody proposes them again. Each one weakens a control in
[Boundaries](#security-control-boundaries-must-not-weaken), so each is a STOP, not a trade-off.

- **R1 — Append the new names to the existing any-one-of loop.** It breaks B2 through the
  persistent-login gap described above.
- **R2 — Relax the base Kubernetes compatibility assertions.** That means allowing
  ServiceAccount token automount, a projected volume, a credential-bearing ServiceAccount, or
  non-DNS egress in the base, or dropping a matching hostile-fixture mutation. It weakens B4.
  Workload identity goes through 1C or not at all.
- **R3 — Retire or narrow a layer-scan pattern to admit a new key shape.** It weakens B1.
- **R4 — Count an endpoint pointer alone as a credential.** Examples: a container-credentials
  URI variable, or a token-file variable whose file is absent. That is the ambient source B2
  forbids and contradicts `entrypoint.sh:75-77`.
- **R5 — Let a Cursor or Codex container inherit Anthropic variables or a Claude config
  directory.** It weakens B5.

## Acceptance examples (for the briefs)

These are the behaviours the implementation briefs' Verify tables should pin. The P1 and P2
rows each name one boundary case.

- P1: a `claude` container with only an OpenAI key set exits 78 and names the `claude` set.
- P1: a `codex` container with an OpenAI key passes. With no key, but a persisted CLI login
  under `/work`, it exits 78.
- P1: an empty variable, or a file variable naming an absent file, exits 78. An unknown
  harness value exits 78.
- P1: preflight output never contains a credential value (B3). The check plants a sentinel
  value and greps the output for it.
- P1: `layer-secret-scan` goes red on a planted fake key of each newly covered shape (D8).
- P2: a native Cursor container's environment has no `ANTHROPIC_*` or `CLAUDE_CODE_*` name
  (B5). A `k8s` Cursor cell still refuses until 2B's qualification record exists.
- B4 unchanged: `containers/k8s/check.py` passes on the base with every existing
  hostile-fixture mutation still rejected. The diff touches none of its assertions.

Live end-to-end rows (Codex and Cursor desk loops on a container, on a cluster, and the
1C admission proof) need non-production services. Briefs name each one as `service:<name>`.
None of them is hermetic CI.

## Delivery after approval

This draft authors no briefs. After the owner approves it, the `draft → approved` flip rides
the PR that lands the ruling (`spec/lifecycle-v1.md` §8.4). Briefs are then authored with
`author-brief` and cite this file in `sources:`. Proposed decomposition:

1. Harness-keyed preflight and contract tables (1A, D1, D2, D4), plus D8 layer-scan patterns.
2. Native container credential path and the Cursor plan (2A). Codex and Cursor live
   qualification records.
3. Kubernetes compatibility qualification for Codex and Cursor (2B).
4. `gemini`/`agy` capability ground-truth spike (3A). A harness column follows only after D6.
5. Only if D3 selects them: the 1B file-mounted workload-identity brief, and separately the
   1C profile.

Briefs 1, 2 and 5 change identity and auth controls, so they are **risk-gated**. Under
`spec/lifecycle-v1.md` §4.4 each one needs an approved design-decision record, `DR-<slug>`
(`decision-v1`), with a dated `human:<name>` `decided-by` stamp, before it leaves `todo`. No
such record exists for this work. This draft neither creates one nor asserts one. Brief 3
inherits brief 1's record. Brief 4 is a measurement spike and changes no control.
