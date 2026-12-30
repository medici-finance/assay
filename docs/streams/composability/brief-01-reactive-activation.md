---
brief: assay:assay:composability:01
title: Reactive activation — a missing extension key downs one component, not the fleet
why: >-
  Twice in one month a single config key one tool rejected took every desk verb down at once,
  because the tools share one config loader that fail-closes on anything it does not like. The
  trust surface must fail closed; a repo-alias typo must not. With the manifests from brief 00
  the loader can tell which components actually inject a key and deactivate only those, with a
  report, while everything else keeps working. This is the smallest brief in the stream and the
  one that would already have prevented both outages.
wave: 1
depends: ["composability/00"]
unblocks: ["composability/05"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-08 by composability authoring session
sources:
  - "docs/streams/composability/component-model.md §6 (activation rule; trust surface stays fail-closed; extension keys per component)"
  - "arXiv 2608.25512 §3.2 (a component whose dependency is unavailable stays inactive until it appears, without erroring) and §5.3 (reconfiguring a provider reactivates only the dependents whose resolved dependency changed)"
  - "docs/adopting-assay.md (roster section) — the trust/extension split of the ASSAY_* keys; trust keys are fail-closed by design"
  - "house incidents, 2026-09 (two): one tool rejecting one roster key downed a whole desk lane; one unregistered ASSAY_* key fail-closed every verb — both cited by the stream README"
  - "composability/00 — the manifests and the trust-vs-extension inject split this brief reads"
version: 2
id: a7513cbd-6ab8-472f-8360-4b953b40e489
files:
    - tools/desk/internal/deskkit/
    - tools/desk/internal/deskkit/activation.go
    - tools/desk/component.yaml
    - docs/adopting-assay.md
checks:
  - id: "1"
    class: ci
    tags: [flow]
    run: '(out=$(mktemp) && trap ''rm -f "$out"'' 0 && go -C tools/desk test -count=1 -timeout 120s -v -run ''^TestComputeActivation_Ext'' ./internal/deskkit/ > "$out" 2>&1 && grep -q -- ''--- PASS: TestComputeActivation_ExtensionKeyInvalidDeactivatesOnlyDependents '' "$out" && grep -q -- ''--- PASS: TestComputeActivation_ExtensionKeyUnsetOrOKResolves '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'both named tests PASS: an invalid extension key deactivates only the component that requires it, and an unset or ok key resolves. Both tests are absent before delivery, so this is red there'
  - id: "2"
    class: ci
    tags: [flow]
    run: '(out=$(mktemp) && trap ''rm -f "$out"'' 0 && go -C tools/desk test -count=1 -timeout 120s -v -run ''^TestRepoAliasMalformed'' ./internal/deskkit/ > "$out" 2>&1 && grep -q -- ''--- PASS: TestRepoAliasMalformedDeactivatesOnlyItsDependents '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'the named test PASSes: a malformed repo-aliases value leaves the roster configured and is recorded as an invalid extension key. Absent before delivery, so red there'
  - id: "3"
    class: ci
    tags: [flow]
    run: '(out=$(mktemp) && trap ''rm -f "$out"'' 0 && go -C tools/desk test -count=1 -timeout 120s -v -run ''^TestVerbActivationRefusal_'' ./internal/deskkit/ > "$out" 2>&1 && grep -q -- ''--- PASS: TestVerbActivationRefusal_ExtensionKeyInvalid '' "$out" && grep -q -- ''--- PASS: TestVerbActivationRefusal_ActiveWhenExtensionKeyValid '' "$out" && grep -q -- ''--- PASS: TestVerbActivationRefusal_TrustUnsetRefuses '' "$out")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'all three named tests PASS: the refusal for an invalid required extension key is a line starting `could-not-check: <component id> inactive — assay.roster.ext.repo-aliases `, a valid value proceeds, and unset trust refuses naming `assay.roster.trust`. Absent before delivery, so red there'
  - id: "4"
    class: ci
    tags: [flow, dereference]
    run: '(T=$(mktemp -d) && trap ''rm -rf "$T"'' 0 && go -C tools/desk build -o "$T/deskreply" ./cmd/deskreply && mkdir -p "$T/h/.config/assay" "$T/t/v" && chmod 700 "$T/h/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:2001\nASSAY_TRUSTED_LOGINS=ada:2001\nASSAY_TRUSTED_BOT_SLUGS=desk=assay-desk-app:300000001\nASSAY_REPO_ALIASES=not=a=valid=shape\n'' > "$T/h/.config/assay/roster.env" && chmod 600 "$T/h/.config/assay/roster.env" && printf ''component: assay/example-verbs\nversion: 0.0.1\nprovides:\n  - assay.desk.verbs\ninject:\n  required:\n    - key: assay.roster.trust\n    - key: assay.roster.ext.repo-aliases\n  optional: []\n'' > "$T/t/v/component.yaml" && git init -q "$T/t" && cd "$T/t" && { env -i HOME="$T/h" PATH="$PATH" "$T/deskreply" > "$T/out" 2>&1; rc=$?; test "$rc" -eq 6 && grep -q ''^could-not-check: assay/example-verbs inactive'' "$T/out" && grep -q ''assay.roster.ext.repo-aliases'' "$T/out"; })'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Dereferences the same claim from the dependent side. Real built `deskreply` run with no arguments, from a synthetic tree whose one verb component requires `assay.roster.ext.repo-aliases`, under a throwaway HOME whose roster holds a valid trust surface and a malformed `ASSAY_REPO_ALIASES`: the process exits 6 (`ExitUnverifiable`, not 2: 2 is the shell usage-error code), and a line starting `could-not-check: assay/example-verbs inactive` names the key. The config digest line comes first, so the refusal is not line 1. Before delivery the same roster refused the whole configuration and exited 5, so this is red there'
  - id: "5"
    class: ci
    tags: [flow, dereference]
    run: '(T=$(mktemp -d) && trap ''rm -rf "$T"'' 0 && go -C tools/desk build -o "$T/deskreply" ./cmd/deskreply && mkdir -p "$T/h/.config/assay" "$T/t/v" && chmod 700 "$T/h/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:2001\nASSAY_TRUSTED_LOGINS=ada:2001\nASSAY_TRUSTED_BOT_SLUGS=desk=assay-desk-app:300000001\nASSAY_REPO_ALIASES=not=a=valid=shape\n'' > "$T/h/.config/assay/roster.env" && chmod 600 "$T/h/.config/assay/roster.env" && printf ''component: assay/example-other\nversion: 0.0.1\nprovides:\n  - assay.desk.verbs\ninject:\n  required:\n    - key: assay.roster.trust\n  optional: []\n'' > "$T/t/v/component.yaml" && git init -q "$T/t" && cd "$T/t" && { env -i HOME="$T/h" PATH="$PATH" "$T/deskreply" > "$T/out" 2>&1; rc=$?; test "$rc" -ne 6 && grep -q ''configured=true'' "$T/out" && ! grep -q ''inactive'' "$T/out" && ! grep -q ''REFUSED'' "$T/out"; })'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Dereferences the roster-section claim in `docs/adopting-assay.md` that only the dependent unit deactivates. Same malformed `ASSAY_REPO_ALIASES` roster, but the verb component does not require the extension key: the real `deskreply` is not refused (it reaches its own usage text and exits 5, not 6), prints no `inactive` line and no `REFUSED` line, and the config digest reports `configured=true`. Before delivery the whole configuration was refused (`REFUSED` line, `configured=false`), so this is red there'
  - id: "6"
    class: ci
    tags: [flow]
    run: '(T=$(mktemp -d) && trap ''rm -rf "$T"'' 0 && go -C tools/desk build -o "$T/deskreply" ./cmd/deskreply && mkdir -p "$T/h/.config/assay" "$T/t/v" && chmod 700 "$T/h/.config/assay" && printf ''ASSAY_REPO_ALIASES=example-org/example=short:product\n'' > "$T/h/.config/assay/roster.env" && chmod 600 "$T/h/.config/assay/roster.env" && printf ''component: assay/example-verbs\nversion: 0.0.1\nprovides:\n  - assay.desk.verbs\ninject:\n  required:\n    - key: assay.roster.trust\n    - key: assay.roster.ext.repo-aliases\n  optional: []\n'' > "$T/t/v/component.yaml" && git init -q "$T/t" && cd "$T/t" && { env -i HOME="$T/h" PATH="$PATH" "$T/deskreply" > "$T/out" 2>&1; rc=$?; test "$rc" -eq 6 && grep -q ''^could-not-check: assay/example-verbs inactive'' "$T/out" && grep -q ''assay.roster.trust'' "$T/out"; })'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Trust surface unset (no trusted logins, bot slugs or bless login) with a VALID `ASSAY_REPO_ALIASES`: the real `deskreply` exits 6 and the `could-not-check: assay/example-verbs inactive` line names `assay.roster.trust`, so the trust key still refuses and outranks the extension key. Before delivery the same roster exited 5 with no such line, so this is red there'
  - id: "7"
    class: ci
    tags: [neighbour]
    run: '(T=$(mktemp -d) && trap ''rm -rf "$T"'' 0 && go -C tools/desk build -o "$T/deskreply" ./cmd/deskreply && mkdir -p "$T/h/.config/assay" "$T/t/v" && chmod 700 "$T/h/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:2001\nASSAY_TRUSTED_LOGINS=ada:2001\nASSAY_TRUSTED_BOT_SLUGS=desk=assay-desk-app:300000001\nASSAY_REPO_ALIASES=example-org/example=short:product\n'' > "$T/h/.config/assay/roster.env" && chmod 600 "$T/h/.config/assay/roster.env" && printf ''component: assay/example-verbs\nversion: 0.0.1\nprovides:\n  - assay.desk.verbs\ninject:\n  required:\n    - key: assay.roster.trust\n    - key: assay.roster.ext.repo-aliases\n  optional: []\n'' > "$T/t/v/component.yaml" && git init -q "$T/t" && cd "$T/t" && { env -i HOME="$T/h" PATH="$PATH" "$T/deskreply" > "$T/out" 2>&1; rc=$?; test "$rc" -ne 6 && grep -q ''configured=true'' "$T/out" && ! grep -q ''inactive'' "$T/out"; })'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Positive control for rows 4 to 6: the same extension-requiring component under a fully valid roster is ACTIVE, so the real `deskreply` reaches its own usage text (exit 5, not 6) with `configured=true` and no `inactive` line. Only one component maps to the desk verbs in this tree, so one verb stands for the flow; the brief''s three-component sequence has no second desk-verb provider to run. It also passes before delivery, so it shows the refusal is not over-broad and does not prove this brief''s work'
  - id: "8"
    class: ci
    tags: [flow]
    run: '(T=$(mktemp -d) && trap ''rm -rf "$T"'' 0 && go -C tools/desk build -o "$T/deskreply" ./cmd/deskreply && mkdir -p "$T/h/.config/assay" "$T/t/v" && chmod 700 "$T/h/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:2001\nASSAY_TRUSTED_LOGINS=ada:2001\nASSAY_TRUSTED_BOT_SLUGS=desk=assay-desk-app:300000001\nASSAY_EXAMPLE_UNKNOWN_KEY=1\n'' > "$T/h/.config/assay/roster.env" && chmod 600 "$T/h/.config/assay/roster.env" && printf ''component: assay/example-other\nversion: 0.0.1\nprovides:\n  - assay.desk.verbs\ninject:\n  required:\n    - key: assay.roster.trust\n  optional: []\n'' > "$T/t/v/component.yaml" && git init -q "$T/t" && cd "$T/t" && { env -i HOME="$T/h" PATH="$PATH" "$T/deskreply" > "$T/out" 2>&1; rc=$?; test "$rc" -ne 6 && grep -q ''configured=true'' "$T/out" && grep -qF ''assay-config: NOTICE — ASSAY_EXAMPLE_UNKNOWN_KEY: unknown key in the ASSAY_ namespace'' "$T/out" && ! grep -q ''REFUSED'' "$T/out"; })'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Pins the NOTICE behaviour the owner ruled on medici-finance/assay#1261 and medici-finance/assay#5527 delivered: an unregistered `ASSAY_` roster key warns and does not refuse. Real built `deskreply` run with no arguments, from a synthetic tree whose one verb component requires only the trust surface, under a throwaway HOME whose roster holds a valid trust surface plus one unregistered key, `ASSAY_EXAMPLE_UNKNOWN_KEY`: the process is not refused (it reaches its own usage text and exits 5, not 6), prints one `assay-config: NOTICE — ASSAY_EXAMPLE_UNKNOWN_KEY: unknown key in the ASSAY_ namespace` line, prints no `REFUSED` line, and the config digest reports `configured=true`. Before medici-finance/assay#5527 the same roster refused the whole configuration (`REFUSED` line, `configured=false`), so this is red there'
  - id: "9"
    class: ci
    tags: [mutation]
    run: '(T=$(mktemp -d) && trap ''rm -rf "$T"'' 0 && F="$PWD/tools/desk/internal/deskkit/rosterconfig.go" && go -C tools/desk test -count=1 -timeout 120s -v -run ''^TestRepoAliasMalformed'' ./internal/deskkit/ > "$T/ok" 2>&1 && grep -q -- ''--- PASS: TestRepoAliasMalformedDeactivatesOnlyItsDependents '' "$T/ok" && sed ''s/cfg.Ext\[name\] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}/cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}; cfg.Problems = append(cfg.Problems, acc.reason)/'' "$F" > "$T/m.go" && ! cmp -s "$F" "$T/m.go" && printf ''{"Replace":{"%s":"%s"}}'' "$F" "$T/m.go" > "$T/ov.json" && { go -C tools/desk test -count=1 -timeout 120s -v -overlay "$T/ov.json" -run ''^TestRepoAliasMalformed'' ./internal/deskkit/ > "$T/out" 2>&1; rc=$?; test "$rc" -ne 0 && grep -q -- ''--- FAIL: TestRepoAliasMalformedDeactivatesOnlyItsDependents '' "$T/out"; })'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Mutation, applied through a build overlay so no file in the tree changes: an invalid extension key is also appended to the trust problems (the old fleet-wide abort comes back). The unmutated run first PASSes `TestRepoAliasMalformedDeactivatesOnlyItsDependents`; the overlay edit must change the file, and that test must then FAIL. Before delivery the edit finds nothing to change, so this is red there'
  - id: "10"
    class: ci
    tags: [mutation]
    run: '(T=$(mktemp -d) && trap ''rm -rf "$T"'' 0 && F="$PWD/tools/desk/internal/deskkit/rosterconfig.go" && go -C tools/desk test -count=1 -timeout 120s -v -run ''^TestExtCatalogue'' ./internal/deskkit/ > "$T/ok" 2>&1 && grep -q -- ''--- PASS: TestExtCatalogueAllowList '' "$T/ok" && sed ''s/EnvHomeRepo:[ ]*"home-repo",/EnvHomeRepo: "home-repo", EnvTrustedLogins: "trusted-logins",/'' "$F" > "$T/m.go" && ! cmp -s "$F" "$T/m.go" && printf ''{"Replace":{"%s":"%s"}}'' "$F" "$T/m.go" > "$T/ov.json" && { go -C tools/desk test -count=1 -timeout 120s -v -overlay "$T/ov.json" -run ''^TestExtCatalogue'' ./internal/deskkit/ > "$T/out" 2>&1; rc=$?; test "$rc" -ne 0 && grep -q -- ''--- FAIL: TestExtCatalogueAllowList '' "$T/out"; })'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: 'Mutation, applied through a build overlay: a trust key (`ASSAY_TRUSTED_LOGINS`) is reclassified as an extension key in the loader''s catalogue, and `TestExtCatalogueAllowList`, which PASSes unmutated first, must then FAIL, so the suite catches the downgrade of a fail-closed key. Before delivery the catalogue does not exist, so this is red there'
  - id: "11"
    class: host
    run: (T=$(mktemp -d) && trap 'rm -rf "$T"' 0 && go -C tools/desk build -o "$T/deskmanifest" ./cmd/deskmanifest && "$T/deskmanifest" lint --root "$PWD" > "$T/out" 2>&1; rc=$?; test "$rc" -eq 0)
    text: 'neighbour, exit 0: brief 00''s manifest lint is still clean over this tree. It passes before delivery as well, so it guards against a manifest regression and does not prove this brief''s work'
---

# Brief 01 — Reactive activation: a missing extension key downs one component, not the fleet

## Context

files:
- **edit** `tools/desk/internal/deskkit/` — the shared config loader (the roster-config and app-config readers): split the single fail-closed path into (a) trust-surface validation, unchanged and fail-closed, and (b) per-key extension validation whose result is recorded per key rather than thrown.
- **create** `tools/desk/internal/deskkit/activation.go` (planned) — given the parsed manifests (brief 00's parser) and the per-key validation results, compute ACTIVE / INACTIVE per component and the reason for each INACTIVE one.
- **edit** — the verb entrypoint shared by the desk commands so that a verb belonging to an INACTIVE component refuses with `could-not-check: assay/<component> inactive — <key> <reason>` before doing any work.
- **edit** `tools/desk/component.yaml` (planned) — and the role-skill manifests only if the inventory shows a verb-to-component mapping the manifests do not yet carry.
- **edit** `docs/adopting-assay.md` (roster section) — one paragraph: what an invalid extension key now does (deactivates its dependents, reported) vs. what an invalid trust key still does (refuses).

facts:
- **The trust surface does not change.** `ASSAY_BLESS_LOGIN`, `ASSAY_TRUSTED_LOGINS`,
  `ASSAY_TRUSTED_BOT_SLUGS`, `ASSAY_ALLOWED_REPOS`, `ASSAY_HUMAN_LOGIN_MAP` — unset or malformed
  → every verb that injects `assay.roster.trust` refuses, exactly as today. If greening any
  check would require weakening that, STOP and file `needs-decision`.
- **Extension keys become per-component.** `ASSAY_REPO_ALIASES`, `ASSAY_REPO_FORGES`,
  `ASSAY_RISK_CALLOUT`, `ASSAY_WRITEGUARD_CALLOUT`, `ASSAY_RELEASE_REPO`, `ASSAY_SCAN_REPOS`,
  `ASSAY_CHANNEL_DRIFT_TARGET`, `ASSAY_HOME_REPO` — each maps to `assay.roster.ext.<name>`; a
  rejected value deactivates the components whose manifest lists that key as `required` and
  no others. An unknown `ASSAY_*` name is a NOTICE, never a refusal.
- **Which verb belongs to which component comes from the manifests**, not from a table in
  code. `tools/desk/component.yaml` (planned) provides `assay.desk.verbs`; the role skills provide
  `assay.desk.role.<role>` and inject the extension keys their procedure reads. If a verb
  has no owning component the loader treats it as injecting `assay.roster.trust` only.
- **Three-state output is mandatory** (`spec/brief-v1.md` §8): the refusal is
  `could-not-check`, not a silent no-op and not a generic error.
- **A provider that arrives later activates its dependents on the next invocation** — there is
  no daemon state to refresh; every verb recomputes activation at start.

## Ground rules

- Do not `git push`, trigger workflows, or run mutating infrastructure commands unless
  explicitly instructed. The deliverable is a draft PR opened by the desk verbs.
- Stop at `implemented`. Do not set `verified` or `done`.
- If a key's classification (trust vs extension) is ambiguous in `docs/adopting-assay.md` (roster section),
  treat it as trust (fail-closed) and raise `NEEDS_CONTEXT` on the PR — never downgrade a key
  to extension to make a test pass.
- No house value in tests or fixtures; test with synthetic keys and synthetic manifests.

## Task

1. In the shared loader, separate trust-surface validation (unchanged) from extension-key
   validation. Extension validation returns a per-key result (`ok` / `invalid <why>` /
   `unset`) instead of aborting the load.
2. Implement activation over the manifests: a component is ACTIVE iff every
   `inject.required` key is provided by an ACTIVE component (transitively) and, for roster
   keys, the key's validation result is `ok` (or `unset` for `optional`).
3. At verb entry, look up the verb's owning component; if INACTIVE, print the three-state
   refusal naming the component, the key, and the reason, and exit 2.
4. Add tests: synthetic manifests A (injects `ext.x`) and B (does not); `ext.x` invalid →
   A's verb refuses with the message, B's verb runs; trust key unset → both refuse.
5. Document the behaviour change in `docs/adopting-assay.md` (roster section).

## Verify


Every row is offline and deterministic: the Go rows build and run in a throwaway directory, the end-to-end rows use a synthetic tree and a throwaway HOME, and the mutation rows edit a copy through a build overlay so the checkout is never written. No row here can only be checked in production. Rows 1 to 6, 9 and 10 fail on the parent of the delivery merge (the tests and the activation path do not exist there); rows 7 and 11 are neighbour checks that also pass there. Row 8 pins the NOTICE behaviour delivered after the brief, by medici-finance/assay#5527, so it fails on the parent of that merge rather than of the delivery merge.

## Evidence

Pending — the implementer records its run here on reaching `implemented`; an independent
runner records a second run on merged main before `verified`.
### Non-implementer verifier run — VERIFY: FAIL — 8/10 pass, rows 2 and 5 fail — 2026-09-30 claude-opus-5-5-verifier

Runner is not the implementer. Isolated worktree at merged main `b89b3957225e227e69d5b5ec7949344f580d9966` (HEAD == the forge's `commits/main`, cross-checked before and after). Implementing PR #957 (merge 743195b97). `gate: model`. Binaries built from main. **Grounding:** every desk verb is write-class and reads the roster only from the config-home roster file, so the Verify rows' env-prefixed forms reach no loader; each row was run literally and again through a roster file (synthetic HOME, synthetic keys `ada:2001`, `example-org/tracker`). Failures filed as #1843. Status stays `implemented`.


RISK-VALUE (fail-safe trigger fires: the diff touches the writeguard command's main.go, reviewer-labelled `surface:core`; all values reversible):

- RISK-VALUE: DERIVED — `extKeyNames` @ tools/desk/internal/deskkit/rosterconfig.go:864-874 — none of the brief's five trust keys is in the map; all eight listed extension keys are. A ninth, `run-credentials` (line 871), was added 2026-09-23 outside #957; it decides which credential a write runs as, so under the brief's "ambiguous → treat as trust" rule it deserves a reviewer look.
- RISK-VALUE: DERIVED — `"assay.roster.trust"` gate @ tools/desk/internal/deskkit/activation.go:191 — resolves only when `Configured()` holds, the pre-existing fail-closed definition (rows 3, 4, mutation 7b).
- RISK-VALUE: NAMED, NOT DERIVED — `ExitUnverifiable = 6` @ tools/desk/internal/deskkit/exitcodes.go:55 — the brief pins exit 2; 6 was chosen after review found 2 collides with usage errors, but the brief was never amended. Brief-owner call, carried on #1843.

Findings (filed in #1843): the doubled `assay/` prefix at activation.go:291; `DiscoverManifests` walks untracked nested clones/worktrees, and duplicate component names resolve last-wins after an unstable sort, so a nested worktree can change the parent checkout's activation; the env-prefixed Verify rows should be restated in roster-file form. Not re-checked this pass: whether the #957 security-review note (duplicate non-exclusive providers resolve by sort order) was filed.

### 2026-10-02 desk dispatch — Non-implementer verifier re-run — 2026-10-02T23:10Z (UTC)

Runner is not the implementer. Isolated detached worktree at merged main e1d99484ffd9 (equal to the forge's main head at run time). `gate: model`; risk answers all `no`. Binaries built from that tree; throwaway HOME for every row. Since the 2026-09-30 run (main b89b3957225e): #1929 names the inactive component verbatim (no more doubled prefix) and scopes manifest discovery to the checkout; #1872 moves ASSAY_RUN_CREDENTIALS to the trust surface. The brief text is unchanged, #1843 and #1261 are still open.

**Grounding.** Desk verbs are write-class: they read the roster only from the config-home roster file, never from the environment. So the env-prefixed forms in rows 1-5 never reach the loader. Each row was run literally and again in roster-file form, with a synthetic roster (login `ada:2001`, repo example-org/tracker, synthetic reviewer slug). No shipped manifest requires `assay.roster.ext.repo-aliases`: the-desk and worker-desk list it as optional only. So rows 2 and 4 ran in a scratch clone whose desk-tools manifest also requires that key.


Execution witness (statusgen v1.0.31, `verifyrun --dry-run`, throwaway HOME, no roster file): 2/10 rows proven (rows 8 and 9), exit 2.
- Rows 1, 3 and 5 exit 6, because there is no roster file, so the trust surface is unset. For row 3 the witness reads the expectation as exit 0, although the brief expects non-zero.
- Rows 2 and 4 carry unsubstituted placeholders.
- Rows 6, 7 and 10 are prose rather than commands.

Vacuity: the env-prefixed forms of rows 1, 3 and 4 do not exercise the loader for write-class verbs. Rows 9 and 10 would also pass without this brief's work (neighbour and regression rows). Row 2 can only run against a synthetic manifest.

RISK-VALUE (fail-safe trigger: the diff touches the writeguard command entrypoint; every value below is reversible by edit and redeploy):
- RISK-VALUE: NAMED, NOT DERIVED — activation refusal exit binding `ExitUnverifiable = 6` @ exitcodes.go:55 (deskkit; the constant predates #957, and #957 binds every verb's refusal to it, e.g. deskboard main.go:155-156). The brief pins exit 2. Moving to 6 avoids a clash with the usage-error code, but the brief was never amended, so the brief owner has to choose. Tracked on #1843.
- RISK-VALUE: DERIVED — `extKeyNames` @ rosterconfig.go:881-890 (deskkit) holds exactly the brief's eight extension keys and none of the five trust keys. ASSAY_RUN_CREDENTIALS is now a trust key (#1872). An allow-list test pins the catalogue (mutation 7b).
- RISK-VALUE: DERIVED — the `"assay.roster.trust"` gate @ activation.go:247 resolves only when `Configured()` @ rosterconfig.go:944-945 holds: no problems, bless login set, at least one trusted login. That is the existing fail-closed definition (rows 3 and 4, mutation 7a).

VERIFY: FAIL — 8/10 rows pass on merged main e1d99484ffd9, rows 2 and 5 fail. Row 2 refuses with exit 6, not the pinned 2, and its refusal is not the first line; that needs a brief amendment, carried on #1843. Row 5 refuses an unknown key where the brief expects a NOTICE, pending the #1261 ruling. Status stays implemented.
### 2026-10-07 desk dispatch — Non-implementer verifier re-run — VERIFY: FAIL — 8/10 pass, rows 2 and 5 fail

Runner is not the implementer. Isolated detached worktree at merged main 91f04b81ba06 (equal to the forge's main head by ls-remote at run time). `gate: model`; risk answers all `no`. Binaries built from that tree; throwaway HOME for every row. Since the 2026-10-02 run (main e1d99484ffd9) the deskkit loader, activation code, manifests and this brief are unchanged on the lines these rows exercise (ExitUnverifiable = 6, the unknown-key refusal, the refusal format, tools/desk component manifest); #1843 and #1261 are still open. The failure reproduces.

**Grounding.** Desk verbs are write-class and read the roster only from the config-home roster file, so the env-prefixed forms in rows 1-5 never reach the loader. Each row was run literally and again in roster-file form, with a synthetic roster (login `ada:2001`, repo example-org/tracker, synthetic reviewer slug). No shipped manifest requires `assay.roster.ext.repo-aliases` (the-desk and worker-desk list it as optional), so rows 2 and 4 ran in a scratch clone whose desk-tools manifest also requires that key.


Execution witness (statusgen v1.0.32, `verifyrun` non-dry, throwaway HOME with the synthetic valid roster): 5/10 rows proven (1, 3, 5, 8, 9), exit 2. Rows 2 and 4 carry unsubstituted placeholders; rows 6, 7 and 10 are prose, not commands. Rows 1, 3 and 5 pass on exit status only, in the env-prefixed form that never reaches the loader: row 3's witness pass is at exit 0 although the brief expects non-zero, and row 5's witness cannot see the missing NOTICE.

Vacuity: the env-prefixed forms of rows 1, 3, 4 and 5 do not exercise the loader for write-class verbs. Rows 9 and 10 would also pass without this brief's work. Row 2 can only run against a synthetic manifest.

RISK-VALUE (fail-safe trigger: the implementing diff touches the writeguard command entrypoint; every value below is reversible by edit and redeploy; enumeration over the deskkit loader, activation code and desk-tools manifest the brief names):
- RISK-VALUE: NAMED, NOT DERIVED — activation refusal exit binding ExitUnverifiable = 6 @ exitcodes.go:55 (deskkit; bound per verb, e.g. deskboard main.go:156). The brief pins exit 2. 6 avoids the usage-error clash, but the brief was never amended, so the brief owner has to choose. Tracked on #1843.
- RISK-VALUE: DERIVED — extKeyNames @ rosterconfig.go:881-890 (deskkit) holds exactly the brief's eight extension keys and none of the five trust keys; ASSAY_RUN_CREDENTIALS stays a trust key. TestExtCatalogueAllowList pins it (mutation 7).
- RISK-VALUE: DERIVED — the "assay.roster.trust" gate @ activation.go:247 resolves only when Configured() @ rosterconfig.go:944-945 holds: no problems, bless login set, at least one trusted login. That is the existing fail-closed definition (rows 3 and 4, mutation 7).

**VERIFY: FAIL** — 8/10 rows pass on merged main 91f04b81ba06, rows 2 and 5 fail, the same two as on 2026-10-02. Row 2 refuses with exit 6, not the pinned 2, and the refusal is not the first line (brief amendment needed, carried on #1843). Row 5 refuses an unknown key where the brief expects a NOTICE, pending the #1261 ruling. Status stays implemented.

Failure re-confirmed and attached: https://github.com/medici-finance/assay/issues/1843#issuecomment-6038031896. That comment records the NAMED, NOT DERIVED value ExitUnverifiable = 6 (tools/desk/internal/deskkit/exitcodes.go:55). Row 5 waits on the needs-decision ruling at https://github.com/medici-finance/assay/issues/1261.
### Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at c690023a864b (FAIL 7/10: rows 2 and 5 fail as on 2026-10-07, row 8 could-not-check on environment)

Verification-Attestation: medici-finance/assay#2925 run=b73e24dd1027607b6101cf2c4dcff147e0b2faf2106172214e0240c8b682504a source=c690023a864b1c1cfdd55c0a28e19d22e572048d brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong

Runner is not the implementer. Detached worktree at merged main c690023a864b, admitted by the dispatcher's verifier check before any row ran. `gate: model`; risk answers all `no`. Delivering change: #957 (merge 743195b970b6). Binaries were built from that tree into a scratch directory. Every row used a throwaway HOME holding a synthetic roster (login `ada:2001`, no real deployment values). Since the 2026-10-07 run (main 91f04b81ba06), the activation code, the extension catalogue, the unknown-key refusal and the desk-tools manifest have not changed on the lines these rows exercise. The one visible change is the config echo, which is now a single digest line by default (#2719). Because of it, the row 2 refusal is on line 2 of stderr, where it was line 18. #1843 and the needs-decision ruling #1261 are both still open.

**Grounding (derived from the brief and main before reading the diff).** The desk verbs are write-class, and write-class tools read the roster only from the config-home roster file, never from the environment. The env-prefixed forms in rows 1-5 therefore never reach the loader. Each of those rows was run literally and again in roster-file form. No shipped manifest lists `assay.roster.ext.repo-aliases` as required (the-desk and worker-desk list it as optional). Activation is also checked only for the single `assay.desk.verbs` provider, assay/desk-tools. Rows 2 and 4 therefore ran in a scratch clone whose desk-tools manifest adds that key to inject.required.


Vacuity: the env-prefixed forms of rows 1, 3, 4 and 5 do not exercise the loader for write-class verbs. Rows 9 and 10 would also pass without this brief's work. Row 2 can only run against a synthetic manifest.

RISK-VALUE. The fail-safe trigger fires because the implementing diff touches the writeguard command entrypoint. Enumeration covered the #957 diff over the deskkit loader, activation.go, the per-verb entrypoint bindings and the desk-tools manifest. It found: the refusal exit binding; the extension catalogue (9 entries); the `assay.roster.trust`, `assay.roster.ext.` and `assay.desk.verbs` key literals; the trust predicate; and the refusal format string. All of them can be reversed by an edit and a redeploy. Ranked by blast radius:
- RISK-VALUE: DERIVED — extKeyNames @ tools/desk/internal/deskkit/rosterconfig.go:953-967. It holds exactly the brief's eight extension keys plus os-user-login-map, which was added after #957. It holds none of the brief's five trust keys, and ASSAY_RUN_CREDENTIALS is absent. That is right because a trust key in this map would stop failing closed. os-user-login-map only labels a forensic audit row and authorises nothing. The docs list it with the extension surfaces (docs/adopting-assay.md:684-687), so the brief's "ambiguous means trust" rule does not apply. Test Ext Catalogue Allow List pins the map, and mutation 7 reddens it.
- RISK-VALUE: DERIVED — the `"assay.roster.trust"` gate @ tools/desk/internal/deskkit/activation.go:247 resolves only when Configured() @ tools/desk/internal/deskkit/rosterconfig.go:1022 holds: `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0`. That is the fail-closed definition that predates #957, unchanged, so the trust surface is no weaker than before. Rows 3 and 4 and mutation 7 exercise it.
- RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound per verb (for example tools/desk/cmd/deskboard/main.go:167). The repo's own exit-code derivation (exitcodes.go:15-30, pinned by its exit-code table test) reserves 2 for shell usage errors. It starts refusal classes at 3, with 6 for "could not positively verify". A could-not-check refusal is that class, so 6 is the right value. The brief's pinned 2 would collide with usage errors. Row 2 fails on the brief's text, not on the code; the fix is a brief amendment, tracked on #1843.
- RISK-VALUE: DERIVED — the `assay.roster.ext.` prefix @ activation.go:253 and `assay.desk.verbs` @ activation.go:304 match the catalogue in components/KEYS.md (lines 32-47) and the providers in components/roster and tools/desk component.yaml. The refusal format @ activation.go:353 is display text and ranks last.

Findings: (1) As written, rows 2 and 4 need a placeholder filled and a synthetic manifest, and rows 6, 7 and 10 are prose. The env-prefixed rows should be restated in roster-file form. This is the same check-definition gap already on #1843. (2) cellctl comms tests fail wherever the temp dir path is long, because the unix socket path goes over the platform limit. No issue tracks this. (3) The Test Guard Stop Flags boundary flake reproduced under full-suite load (#2776).

**VERIFY: FAIL** — check-definition, 7/10 rows pass on merged main c690023a864b. Row 2 refuses with exit 6, not the pinned 2, and the refusal is line 2, after the config digest. That needs a brief amendment, carried on #1843. Row 5 refuses an unknown key where the brief expects a NOTICE, which waits on the needs-decision ruling #1261. Row 8 is could-not-check on the host environment (socket path limit, and the #2776 flake). Status stays implemented.

### Non-implementer verifier run — 2026-10-16 claude-opus-5-5 verifier at 1948dc087370 (FAIL 8/10: rows 2 and 5 fail as on 2026-10-14; row 8 passes)

Verification-Attestation: medici-finance/assay#3141 run=d1c6b99361e505dd8e41e7f8601b59d796579f2e7a649ab49e53fd457fd91d47 source=1948dc0873705930b202f0e747047df844010d1a brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any

Runner is not the implementer. Fresh full run: every row below was run in this pass, at merged main 1948dc087370 (detached, equal to the forge's main head at dispatch). The dispatcher's verifier check admitted the run before any row and again before return. `gate: model`; risk answers all `no`. Delivering change: #957 (merge 743195b970b6). Desk binaries and statusgen were built from this tree into a scratch directory outside the checkout. Every row used a throwaway HOME. The roster in it was synthetic (login `ada:2001`, repo example-org/tracker, synthetic reviewer slug), with no real deployment values. Since the 2026-10-14 run (c690023a864b), activation.go, rosterconfig.go, exitcodes.go, the desk-tools manifest and every component manifest are byte-identical. Neither #1843 nor #1261 has a recorded ruling yet.

**Grounding (derived from the brief and main before reading the diff or earlier Evidence).** Every desk verb declares itself write-class (for example deskboard main.go:158). Write-class tools read the roster only from the config-home roster file, never from the environment (rosterconfig.go readRawConfig, write branch). So the env-prefixed forms in rows 1-5 never reach the loader. Each of those rows was run literally and again in roster-file form. No shipped manifest lists `assay.roster.ext.repo-aliases` under `inject.required`: the-desk and worker-desk carry it as optional, and no manifest requires any extension key. Row 2 and row 4 therefore ran in a scratch clone of this commit whose desk-tools manifest adds that key to `inject.required`. Rows 6 and 7 mutated their own scratch clones, which were then discarded.


Vacuity: the env-prefixed forms of rows 1, 3, 4 and 5 do not exercise the loader for write-class verbs. Rows 9 and 10 would also pass without this brief's work. Row 2 can only run against a synthetic manifest.

RISK-VALUE. The fail-safe trigger fires because #957's diff touches the writeguard command entrypoint. Enumeration covered #957's diff over the deskkit loader, activation.go, the per-verb entrypoint bindings and the desk-tools manifest, read at this commit. It found: the refusal exit binding; the extension catalogue (9 entries); the `assay.roster.trust`, `assay.roster.ext.` and `assay.desk.verbs` key literals; the Configured() predicate; and the refusal format string. All of them can be undone by an edit and a redeploy.
- RISK-VALUE: DERIVED — extKeyNames @ tools/desk/internal/deskkit/rosterconfig.go:953-967. It holds the brief's eight extension keys plus os-user-login-map, which only labels a forensic audit row and authorises nothing. It holds none of the brief's five trust keys, and ASSAY_RUN_CREDENTIALS is absent. That is right because a trust key in this map would stop failing closed: mutation 7 shows exactly that, and TestExtCatalogueAllowList catches it.
- RISK-VALUE: DERIVED — the `"assay.roster.trust"` gate @ tools/desk/internal/deskkit/activation.go:247 resolves only when Configured() @ tools/desk/internal/deskkit/rosterconfig.go:1022 holds: `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0`. That is the fail-closed definition that predates #957, so the trust surface is no weaker than before (rows 3 and 4, mutation 7).
- RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound per verb (for example tools/desk/cmd/deskboard/main.go:167). The repo's own derivation at exitcodes.go:16-35 reserves 2 for shell usage errors and starts refusal classes at 3, with 6 meaning a precondition could not be positively verified. A could-not-check refusal belongs to that class, so 6 is the right code and the brief's pinned 2 is the stale value. Amending the brief is the owner's call, carried on #1843.
- RISK-VALUE: DERIVED — the `assay.roster.ext.` prefix @ activation.go:253 and `assay.desk.verbs` @ activation.go:304 match the catalogue in components/KEYS.md and the providers declared in the components/roster and tools/desk manifests. The refusal format @ activation.go:353 is display text and ranks last.

Findings: (1) Rows 2 and 4 need a placeholder filled and a synthetic manifest, and rows 6, 7 and 10 are prose. The env-prefixed rows should be restated in roster-file form. This is the same check-definition gap already carried on #1843. (2) Some row 8 tests depend on the host. They need the checkout's origin remote to name a known forge, and the cellctl bash-quote test needs a modern bash first on PATH. A clone with a local-path origin, or macOS's stock bash 3.2, fails them for reasons outside the code under test.

**VERIFY: FAIL** — check-definition, 8/10 rows pass on merged main 1948dc087370. Row 2 refuses with exit 6, not the pinned 2, and the refusal is line 2, after the config digest. That needs a brief amendment, carried on #1843. Row 5 refuses an unknown key where the brief expects a NOTICE, which waits on the needs-decision ruling #1261. Status stays implemented.

### Non-implementer verifier run — 2026-10-16 claude-opus-5-5 verifier at f005cb98440a (FAIL 8/10: rows 2 and 5 fail as on the earlier 2026-10-16 run)

Verification-Attestation: medici-finance/assay#3181 run=e94429404812a8b83e3109a5debfb95e00e1714f9c1eb056e0d3910698c940c9 source=f005cb98440a522cdb23217d440bdca92e5165ce brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any

Runner is not the implementer. This is a fresh full run: every row below was run in this pass, at merged main f005cb98440a with the home detached at that commit. The dispatcher's verifier check admitted the run before any row and again before return. `gate: model`; risk answers all `no`. Delivering change: #957 (merge 743195b970b6). The desk binaries and statusgen were built from this tree into a scratch directory outside the checkout. Every row used a throwaway HOME holding a synthetic roster (login `ada:2001`, repo example-org/tracker, synthetic reviewer and verifier slugs), with no real deployment values. Since the earlier 2026-10-16 run at 1948dc087370, activation.go, rosterconfig.go, exitcodes.go, configecho.go, the deskboard and deskreply entrypoints, the desk-tools manifest and every component manifest are byte-identical. Neither #1843 nor the needs-decision #1261 has a recorded ruling; both are open.

**Grounding (derived from the brief and main before reading the earlier Evidence).** Every desk verb declares itself write-class (deskboard main.go:158 calls ClassForTool(false)). Write-class tools read the roster only from the config-home roster file, never from the environment (rosterconfig.go readRawConfig, write branch). So the env-prefixed forms in rows 1-5 never reach the loader. Each of those rows was run literally and again in roster-file form. No shipped manifest lists `assay.roster.ext.repo-aliases` under `inject.required`: the-desk and worker-desk carry it as optional. Activation is checked only for the single `assay.desk.verbs` provider, assay/desk-tools. Rows 2 and 4 therefore ran in a scratch clone of this commit whose desk-tools manifest adds that key to `inject.required`. Before running, the code at this commit already showed the refusal exits with ExitUnverifiable = 6, not 2, and that an unknown ASSAY_ key is still refused (rosterconfig.go:1371-1373), so rows 2 and 5 were expected to fail against the brief's text.


Vacuity: the env-prefixed forms of rows 1, 3, 4 and 5 do not exercise the loader for write-class verbs. Rows 9 and 10 would also pass without this brief's work. Row 2 can only run against a synthetic manifest.

RISK-VALUE. The fail-safe trigger fires because #957's diff touches the writeguard command entrypoint. Enumeration covered the deskkit loader, activation.go, the per-verb entrypoint bindings and the desk-tools manifest at this commit. It found: the refusal exit binding; the extension catalogue (9 entries); the `assay.roster.trust`, `assay.roster.ext.` and `assay.desk.verbs` key literals; the Configured() predicate; and the refusal format string. All of them can be undone by an edit and a redeploy.
- RISK-VALUE: DERIVED — extKeyNames @ tools/desk/internal/deskkit/rosterconfig.go:953-967. It holds the brief's eight extension keys plus os-user-login-map, which only labels a forensic audit row and authorises nothing. It holds none of the brief's five trust keys, and ASSAY_RUN_CREDENTIALS is absent. That is right because a trust key in this map stops failing closed: mutation 7 shows exactly that (exit 0, configured=true on a malformed trust roster), and TestExtCatalogueAllowList catches it.
- RISK-VALUE: DERIVED — the `"assay.roster.trust"` gate @ tools/desk/internal/deskkit/activation.go:247 resolves only when Configured() @ tools/desk/internal/deskkit/rosterconfig.go:1022 holds: `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0`. That is the fail-closed definition that predates #957, so the trust surface is no weaker than before (rows 3 and 4, mutation 7).
- RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound per verb (for example tools/desk/cmd/deskboard/main.go:167). The derivation at exitcodes.go:16-36 reserves 2 for usage errors (the bash manual's builtin-usage status) and starts refusal classes at 3, with 6 meaning a precondition could not be positively verified. A could-not-check refusal belongs to that class, so 6 is the right code and the brief's pinned 2 is the stale value. Amending the brief is the owner's call, carried on #1843.
- RISK-VALUE: DERIVED — the `assay.roster.ext.` prefix @ activation.go:253 and `assay.desk.verbs` @ activation.go:304 match the catalogue in components/KEYS.md and the providers declared in the components/roster and tools/desk manifests. The refusal format @ activation.go:353 is display text and ranks last.

Findings: (1) Rows 2 and 4 need a placeholder filled and a synthetic manifest, rows 6, 7 and 10 are prose, and the env-prefixed rows should be restated in roster-file form. This is the check-definition gap already carried on #1843. (2) The doc comment on EnvRepoAliases at rosterconfig.go:163-165 still says a malformed entry refuses the whole configuration; row 1 shows it no longer does. (3) When the invalid extension key's only dependents are not desk verbs (row 1), the default echo is a single digest line and even the full echo shows ASSAY_REPO_ALIASES as empty, so nothing in a verb's output reports that the key was rejected.

**VERIFY: FAIL** — check-definition, 8/10 rows pass on merged main f005cb98440a. Row 2 refuses with exit 6, not the pinned 2, and the refusal is line 2, after the config digest. That needs a brief amendment, carried on #1843. Row 5 refuses an unknown key where the brief expects a NOTICE, which waits on the needs-decision ruling #1261. Status stays implemented.

### Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 116a2f1494fc (FAIL 6/10: rows 2, 3, 5 and 6 fail)

Verification-Attestation: medici-finance/assay#3930 run=22ef796515af361387857e063d58c141980c7d153313a93974937160aa502db9 source=116a2f1494fca6c97209f10883861467f729216d brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any

Runner is not the implementer. Fresh full run: every row below ran in this pass at merged main 116a2f1494fc, with the home detached at that commit. The dispatcher's verifier check admitted the run before any row and again before return. `gate: model`; risk answers all `no`. Delivering change: #957. The desk binaries, deskmanifest and statusgen were built from this tree into a scratch directory outside the checkout. Every row used a throwaway HOME holding a synthetic roster (login `ada:2001`, repo example-org/tracker, synthetic reviewer and verifier slugs), never real deployment values. #1843 and the needs-decision #1261 are both still open with no recorded ruling.

**What changed since the 2026-10-16 run at f005cb98440a.** activation.go, configecho.go and the deskboard and deskreply entrypoints changed; rosterconfig.go, exitcodes.go and every component manifest did not. Two changes matter here. (a) #3248 moved deskboard to Cobra. Its startup hook, which runs the config echo and CheckVerbActivation, now runs only once a subcommand is selected (deskboard main.go:59-66, "Help and version never enter it"). So `deskboard --help` never reaches the loader or the activation check, whatever the roster holds. (b) #3754 swaps the full echo on a deskreply help screen for a help notice that prints nothing on a clean roster. So on deskreply the activation refusal is now line 1.

**Grounding.** Every desk verb is write-class, and write-class tools read the roster only from the config-home roster file, never from the environment (rosterconfig.go readRawConfig, write branch). So the env-prefixed forms in rows 1-5 never reach the loader. Each of those rows ran literally and again in roster-file form. No shipped manifest lists `assay.roster.ext.repo-aliases` under `inject.required` (the-desk and worker-desk carry it as optional), and activation reads only the single `assay.desk.verbs` provider, assay/desk-tools. So rows 2 and 4 ran in a scratch tree of this commit whose desk-tools manifest adds that key to `inject.required`. Activation also refuses only inside a git work tree, so every row ran from inside a scratch tree of this commit. deskreply --help still runs the echo and activation check before its help screen, so it is the supplemental probe below for rows 1, 3 and 5. Supplemental probes earn no row credit.


Vacuity: at this commit `deskboard --help` never reaches the loader. Rows 1, 3 and 5 as written, and the probe inside row 6, therefore test nothing about this brief's work. The env-prefixed forms of rows 1-5 do not reach the loader for write-class verbs either. Row 2 can only run against a synthetic manifest. Rows 9 and 10 would pass without this brief's work.

RISK-VALUE. The fail-safe trigger fires because #957's diff touches the writeguard command entrypoint. Enumeration covered the deskkit loader, activation.go, the per-verb entrypoint bindings and the desk-tools manifest at this commit. It found: the refusal exit binding; the extension catalogue (9 entries); the `assay.roster.trust`, `assay.roster.ext.` and `assay.desk.verbs` key literals; the Configured() predicate; and the refusal format string. All of them can be undone by an edit and a redeploy.
- RISK-VALUE: DERIVED — extKeyNames @ tools/desk/internal/deskkit/rosterconfig.go:953-967. It holds the brief's eight extension keys plus os-user-login-map, which only labels a forensic audit row and authorises nothing. It holds none of the brief's five trust keys, and ASSAY_RUN_CREDENTIALS is absent. That is right because a trust key in this map stops failing closed: mutation 7 shows exactly that (deskreply exit 0 on a malformed-trust roster), and TestExtCatalogueAllowList catches it.
- RISK-VALUE: DERIVED — the `"assay.roster.trust"` gate @ tools/desk/internal/deskkit/activation.go:253 resolves only when Configured() @ tools/desk/internal/deskkit/rosterconfig.go:1022 holds: `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0`. That is the fail-closed definition that predates #957, so the trust surface is no weaker on execution (row 4; row 3 and row 5 supplementals).
- RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound per verb (deskboard main.go:64, deskreply main.go:121). The derivation at exitcodes.go:16-36 reserves 2 for usage errors (the bash manual's builtin-usage status) and starts refusal classes at 3, with 6 meaning a precondition could not be positively verified. A could-not-check refusal belongs to that class, so 6 is the right code and the brief's pinned 2 is the stale value. Amending the brief is the owner's call, carried on #1843.
- RISK-VALUE: DERIVED — the `assay.roster.ext.` prefix @ activation.go:259 and `assay.desk.verbs` @ activation.go:310 match the catalogue in components/KEYS.md and the providers declared in the components/roster and tools/desk manifests. The refusal format @ activation.go:359 is display text and ranks last.

Findings: (1) New this run: after the #3248 Cobra migration, `deskboard --help` skips the config echo and activation check. Rows 1, 3 and 5 name that command, so they no longer exercise this brief's behaviour. Row 3 now exits 0 where it pins a refusal, and row 6's mutation goes undetected by row 1. The trust surface itself still fails closed on every executing subcommand. This is a check-definition gap: the rows should name an executing verb, or a help path that still runs activation, such as deskreply (blocker: #4009). (2) Carried on #1843: row 2 exits 6, not 2, and gives the parser's reason rather than the word `invalid`; rows 6, 7 and 10 are prose. (3) Carried on #1261: an unknown ASSAY_ key is still refused, not NOTICEd. (4) The doc comment on EnvRepoAliases at rosterconfig.go:163-165 still says a malformed entry refuses the whole configuration; rows 1 and 2 show it now deactivates only its dependents.

**VERIFY: FAIL** — check-definition, 6/10 rows pass on merged main 116a2f1494fc. Row 2 refuses with exit 6, not the pinned 2 (#1843). Row 5 shows no unknown-key NOTICE (#1261), and the loader still refuses that key. Rows 3 and 6 fail because `deskboard --help` no longer reaches the loader after #3248 (blocker: #4009). Status stays implemented.
### Non-implementer verifier run — 2026-10-27 claude-opus-5-5 verifier at b1d3c0a44a01 (FAIL: rows 2, 3, 5 and 6 fail as on 2026-10-21)

Verification-Attestation: medici-finance/assay#4636 run=82b3df22bf330cacf16c31bfba791f23bd14b4258a60d7b9d68635053ffd83ed source=b1d3c0a44a01a8fbf65f030c5e08a1e520037e07 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong

The runner did not implement this brief. This is a fresh full run: every row below ran in this pass at merged main b1d3c0a44a01, with the home detached at that commit. The dispatcher's verifier check admitted the run before the first row and again before this landing. The brief is `gate: model`, and its risk answers are all `no`. The delivering change is #957, a single-parent merge whose parent is 5485a1772dc8. The desk binaries, deskmanifest and statusgen were built from this tree into a scratch directory outside the checkout. Every hand-run row used a throwaway HOME holding a synthetic roster, never real deployment values: login `ada:2001`, repo example-org/tracker, and synthetic reviewer and verifier slugs. #1843, #4009 and the needs-decision #1261 are all still open, and none has a recorded ruling.

**What changed since the 2026-10-21 run at 116a2f1494fc.** rosterconfig.go moved: the extension catalogue is now at lines 870-884, Configured() at 938-939, and the unknown-key refusal at 1239. The behaviour these rows observe did not change. activation.go keeps its key literals at 253, 259, 310 and 359, and exitcodes.go is unchanged.

**Grounding.** This is the same as the 2026-10-21 run.
- **Rows 1-5 never reach the loader as written.** Write-class desk verbs read the roster only from the config-home roster file. So each of those rows ran literally and again in roster-file form.
- **`deskboard --help` never enters startup.** That holds since #3248, per deskboard main.go:58-66. `deskreply --help` still runs the activation check, so it is the supplemental probe for rows 1, 3 and 5. Supplemental probes earn no row credit.
- **Rows 2 and 4 needed a synthetic manifest.** No shipped manifest lists `assay.roster.ext.repo-aliases` under `inject.required`. So those rows ran in a scratch tree of this commit whose desk-tools manifest adds that key.
- **The statusgen witness below is a reading aid.** The `statusgen verifyrun --dry-run` witness for rows 1-7, 9 and 10 ran from the home, with this tree's binaries first on PATH. It records rows 2, 4, 6, 7 and 10 as could-not-run, because they hold placeholders or prose. The table below records the hand runs of those rows.


statusgen witness (`statusgen verifyrun --dry-run --rows 1,2,3,4,5,6,7,9,10`, exit 2):
- **Rows 1, 3 and 5:** pass, exit 0, sha256:bc774f29d3ee.
- **Row 9:** pass, exit 0, sha256:8d1c933e3eab.
- **Rows 2 and 4:** could-not-run, unsubstituted placeholder.
- **Row 6:** could-not-run, prose-led-command.
- **Rows 7 and 10:** could-not-run, exit 127.

The `--fail-first --base 5485a1772dc8` run reports `no risk-bearing row among the selected rows; every row is recorded not-selected at base`.

Vacuity: `deskboard --help` never reaches the loader. So rows 1, 3 and 5 as written, and the probe inside row 6, test nothing about this brief's work. Row 2 can only run against a synthetic manifest. Rows 9 and 10 would pass without this brief's work.

RISK-VALUE. The fail-safe trigger fires because #957's diff touches the writeguard command entrypoint. The enumeration covered the deskkit loader, activation.go, the per-verb entrypoint bindings and the desk-tools manifest at this commit. It found these literals:
- the refusal exit binding
- the extension catalogue (9 entries)
- the `assay.roster.trust`, `assay.roster.ext.` and `assay.desk.verbs` key literals
- the Configured() predicate
- the refusal format string

Each of them can be undone by an edit and a redeploy.

- RISK-VALUE: DERIVED — extKeyNames @ tools/desk/internal/deskkit/rosterconfig.go:870-884 holds the brief's eight extension keys plus os-user-login-map. That last key only labels a forensic audit row and authorises nothing. The map holds none of the brief's five trust keys, and ASSAY_RUN_CREDENTIALS is absent. That is correct, because a trust key in this map would stop failing closed. Mutation 7 shows exactly that: deskreply exits 0 on a malformed-trust roster.
- RISK-VALUE: DERIVED — the `"assay.roster.trust"` gate @ tools/desk/internal/deskkit/activation.go:253 resolves only when Configured() @ tools/desk/internal/deskkit/rosterconfig.go:938-939 holds: `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0`. That is the fail-closed definition that predates #957, so the trust surface is no weaker when a verb executes (row 4, and the supplementals in rows 3 and 5).
- RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound per verb (deskboard main.go:64, deskreply main.go:121). The derivation in exitcodes.go:16-36 reserves 2 for usage errors and starts the refusal classes at 3; 6 means a precondition could not be positively verified. A could-not-check refusal belongs to that class, so 6 is the right code and the brief's pinned 2 is the stale value (#1843).
- RISK-VALUE: DERIVED — the `assay.roster.ext.` prefix @ activation.go:259 and `assay.desk.verbs` @ activation.go:310 match the key catalogue and the declared providers. The refusal format @ activation.go:359 is display text and ranks last.

Findings. Nothing is new this run, and every failure is carried.
1. **Carried on #4009.** `deskboard --help` skips the loader and the activation check, so rows 1, 3, 5 and 6 do not exercise this brief's behaviour.
2. **Carried on #1843.** Row 2 exits 6, not 2, and gives the parser's reason rather than the word `invalid`. Rows 6, 7 and 10 are prose.
3. **Carried on #1261.** An unknown ASSAY_ key is still refused, not NOTICEd.
4. **Stale doc comment.** The comment on EnvRepoAliases at rosterconfig.go:160-168 still says a malformed entry refuses the whole configuration, but rows 1 and 2 show it now deactivates only its dependents.

**VERIFY: FAIL** — check-definition, on merged main b1d3c0a44a01.
- Row 2 refuses with exit 6, not the pinned 2 (#1843).
- Row 5 shows no unknown-key NOTICE, because the loader still refuses that key (#1261).
- Rows 3 and 6 fail because `deskboard --help` does not reach the loader (#4009).

Status stays implemented.
### Non-implementer verifier run — 2026-10-29 claude-opus-5-5 verifier at 499bc4184905 (FAIL: rows 2, 3, 5 and 6 fail as on 2026-10-27)

Verification-Attestation: medici-finance/assay#4859 run=ee11953b27d2f87c252861e57de415a03cebfbca5bcffce561e217624673db80 source=499bc41849052646b5682f96c6f29ac30a103c5c brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong

The runner did not implement this brief. This is a fresh full run: every row below ran in this pass at merged main 499bc4184905, with the home detached at that commit. The dispatcher's verifier check admitted the run before the first row and again after this Evidence edit. The brief is `gate: model`, and its risk answers are all `no`. The delivering change is #957, merge 743195b970b6, whose parent is 5485a1772dc8. The desk binaries, deskmanifest and statusgen were built from this tree into a scratch directory outside the checkout. Every hand-run row used a throwaway HOME holding a synthetic roster, never real deployment values: login `ada:2001`, repo example-org/tracker, and synthetic reviewer and verifier slugs. The Verify table has no Class column, so every row is a legacy `check` row and ran on the host; no row is `check:ci`, so no container bracket applies. #1843, #4009 and the needs-decision #1261 are all still open, and none has a recorded ruling.

**What changed since the 2026-10-27 run at b1d3c0a44a01.** activation.go now refuses when a `.git` entry is present but unusable, and the gitcore import moved. rosterconfig.go gained the asserted-humans key and DROPPED echo lines, which shifted line numbers: the extension catalogue is now at lines 889-903, Configured() at 957-958, and the unknown-key refusal at 1260. activation.go keeps its key literals at 254, 260, 311 and 360, and exitcodes.go is unchanged. The behaviour these rows observe did not change.

**Grounding.** This is the same as the 2026-10-27 run.
- **Rows 1-5 never reach the loader as written.** Write-class desk verbs read the roster only from the config-home roster file. So each of those rows ran literally and again in roster-file form.
- **`deskboard --help` never enters startup.** That holds since #3248, per deskboard main.go:58-66 ("Help and version never enter it"). `deskreply --help` still runs the activation check, so it is the supplemental probe for rows 1, 3 and 5. Supplemental probes earn no row credit.
- **Rows 2 and 4 needed a synthetic manifest.** No shipped manifest lists `assay.roster.ext.repo-aliases` under `inject.required`. So those rows ran in a scratch tree of this commit whose desk-tools manifest adds that key.
- **The statusgen witness below is a reading aid.** The `statusgen verifyrun --dry-run` witness for rows 1-7, 9 and 10 ran from the home, with this tree's binaries first on PATH. It records rows 2, 4, 6, 7 and 10 as could-not-run, because they hold placeholders or prose. The table below records the hand runs of those rows.


statusgen witness (`statusgen verifyrun --dry-run --rows 1,2,3,4,5,6,7,9,10`, statusgen v1.0.65, exit 2):
- **Rows 1, 3 and 5:** pass, exit 0, sha256:bc774f29d3ee.
- **Row 9:** pass, exit 0, sha256:8d1c933e3eab.
- **Rows 2 and 4:** could-not-run, unsubstituted placeholder.
- **Row 6:** could-not-run, prose-led-command.
- **Rows 7 and 10:** could-not-run, exit 127.

The `--fail-first --base 5485a1772dc84feec89286263aadd54b534dee0d` run reports `no risk-bearing row among the selected rows; every row is recorded not-selected at base`.

Vacuity: `deskboard --help` never reaches the loader. So rows 1, 3 and 5 as written, and the probe inside row 6, test nothing about this brief's work. Row 2 can only run against a synthetic manifest. Rows 9 and 10 would pass without this brief's work.

RISK-VALUE. The fail-safe trigger fires because #957's diff touches the writeguard command entrypoint. The enumeration covered the deskkit loader, activation.go, the per-verb entrypoint bindings and the desk-tools manifest at this commit. It found these literals:
- the refusal exit binding
- the extension catalogue (9 entries)
- the `assay.roster.trust`, `assay.roster.ext.` and `assay.desk.verbs` key literals
- the Configured() predicate
- the refusal format string

Each of them can be undone by an edit and a redeploy.

- RISK-VALUE: DERIVED — extKeyNames @ tools/desk/internal/deskkit/rosterconfig.go:889-903 holds the brief's eight extension keys plus os-user-login-map. That last key only labels a forensic audit row and authorises nothing. The map holds none of the brief's five trust keys, and ASSAY_RUN_CREDENTIALS is absent. That is correct, because a trust key in this map would stop failing closed. Mutation 7 shows exactly that: deskreply exits 0 on a malformed-trust roster.
- RISK-VALUE: DERIVED — the `"assay.roster.trust"` gate @ tools/desk/internal/deskkit/activation.go:254 resolves only when Configured() @ tools/desk/internal/deskkit/rosterconfig.go:957-958 holds: `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0`. That is the fail-closed definition that predates #957, so the trust surface is no weaker when a verb executes (row 4, and the supplementals in rows 3 and 5).
- RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound per verb (deskboard main.go:63-64, deskreply main.go:120-121). The derivation in exitcodes.go reserves 2 for usage errors, citing the bash manual's builtin-usage status, and starts the refusal classes at 3; 6 means a precondition could not be positively verified. A could-not-check refusal belongs to that class, so 6 is the right code and the brief's pinned 2 is the stale value (#1843).
- RISK-VALUE: DERIVED — the `assay.roster.ext.` prefix @ activation.go:260 and `assay.desk.verbs` @ activation.go:311 match the key catalogue and the declared providers. The refusal format @ activation.go:360 is display text and ranks last.

Findings. Nothing is new this run, and every failure is carried.
1. **Carried on #4009.** `deskboard --help` skips the loader and the activation check, so rows 1, 3, 5 and 6 do not exercise this brief's behaviour.
2. **Carried on #1843.** Row 2 exits 6, not 2, and gives the parser's reason rather than the word `invalid`. Rows 6, 7 and 10 are prose.
3. **Carried on #1261.** An unknown ASSAY_ key is still refused, not NOTICEd.
4. **Stale doc comment.** The comment on EnvRepoAliases at rosterconfig.go:167-176 still says a malformed entry refuses the whole configuration, but rows 1 and 2 show it now deactivates only its dependents.

**VERIFY: FAIL** — check-definition, on merged main 499bc4184905.
- Row 2 refuses with exit 6, not the pinned 2 (#1843).
- Row 5 shows no unknown-key NOTICE, because the loader still refuses that key (#1261).
- Rows 3 and 6 fail because `deskboard --help` does not reach the loader (#4009).

Status stays implemented.
### Non-implementer verifier run — 2026-10-30 claude-opus-5-5 verifier at c887e24dd952 (FAIL on the witness: rows 3 and 5 miss their Expect, row 8 fails, rows 2, 4, 6, 7 and 10 could not run)

Verification-Attestation: medici-finance/assay#5050 run=e8e0b971a1de045ed3904864e465eb003d9a9e8565773756631cc7d1006f4596 source=c887e24dd9521953b29d79414f95bc3757029719 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any

The runner did not implement this brief. **The table of record is the tool-written witness at the end of this section; the hand runs and the dry-run summary before it are supplemental and earn no acceptance credit.** This is a fresh full run at merged main c887e24dd952, with the home detached at that commit. The dispatcher's verifier check admitted the run before the first row and again after this Evidence edit. The brief is `gate: model`, and its risk answers are all `no`. The delivering change is #957, merge 743195b970b6, whose parent is 5485a1772dc8. The desk binaries and deskmanifest were built from a scratch snapshot of this commit. Rows 1-5 were cross-checked with the installed desk-tools v1.0.67, whose source is an ancestor of this commit, and gave the same exits and lines.

**What changed since the 2026-10-29 run at 499bc4184905.** rosterconfig.go gained about 80 lines, which shifted its line numbers: the extension catalogue is now at lines 923-937, Configured() at 991-992, and the unknown-key refusal at 1294. deskboard main.go changed only in a comment and pin artifact, and adopting-assay.md changed slightly. activation.go, exitcodes.go and the desk-tools manifest did not change. The behaviour these rows observe did not change either.

**Grounding.** This is the same as the 2026-10-29 run.
- **Rows 1-5 never reach the loader as written.** Write-class desk verbs read the roster only from the config-home roster file. So each of those rows ran literally and again in roster-file form.
- **`deskboard --help` never enters startup.** deskboard main.go:60-66 says "Help and version never enter it". `deskreply --help` still runs the activation check, so it is the supplemental probe for rows 1, 3 and 5. Supplemental probes earn no row credit.
- **Rows 2 and 4 needed a synthetic manifest.** No shipped manifest lists `assay.roster.ext.repo-aliases` under `inject.required`. So those rows ran in a scratch tree of this commit whose desk-tools manifest adds that key. deskmanifest lint stays clean on that tree.
- **All roster values are synthetic.** Every roster used example-org/tracker, the login ada and synthetic App slugs.

**Supplemental hand runs: no acceptance credit.** The pass and fail words in this table are hand results against each Expect cell. Where they differ from the witness, the witness governs the count and the prose after it states the difference.


Supplemental dry-run summary, no acceptance credit (`statusgen verifyrun --dry-run --rows 1,2,3,4,5,6,7,9,10`, statusgen v1.0.67, exit 2). It wrote nothing, and the witness at the end of this section replaces it:
- **Rows 1, 3 and 5:** pass, exit 0, sha256:bc774f29d3ee.
- **Row 9:** pass, exit 0, sha256:8d1c933e3eab.
- **Rows 2 and 4:** could-not-run, unsubstituted placeholder.
- **Row 6:** could-not-run, prose-led-command.
- **Rows 7 and 10:** could-not-run, exit 127.

The `--fail-first --base 5485a1772dc84feec89286263aadd54b534dee0d` run exits 2 and reports `no risk-bearing row in this table; every row is recorded not-selected at base`.

The witness's first attempt was refused with `environment changed since admission: tool`, because this run's locally built tools were first on PATH. It was rerun with the unmodified PATH and the installed tools.

`deskrebaseline` dry-runs for rows 2, 3, 5 and 6 each returned `refused:unclassified`, so no row was re-baselined.

Vacuity: `deskboard --help` never reaches the loader. So rows 1, 3 and 5 as written, and the probe inside row 6, test nothing about this brief's work. Row 2 can only run against a synthetic manifest. Rows 9 and 10 would pass without this brief's work.

RISK-VALUE. The fail-safe trigger fires because #957's diff touches the writeguard command entrypoint. The enumeration covered the deskkit loader, activation.go, the per-verb entrypoint bindings and the desk-tools manifest at this commit. It found these literals:
- the refusal exit binding
- the extension catalogue (9 entries)
- the `assay.roster.trust`, `assay.roster.ext.` and `assay.desk.verbs` key literals
- the Configured() predicate
- the refusal format string

Each of them can be undone by an edit and a redeploy.

- RISK-VALUE: DERIVED — extKeyNames @ tools/desk/internal/deskkit/rosterconfig.go:923-937 holds the brief's eight extension keys plus os-user-login-map. That last key only labels a forensic audit row and authorises nothing. The map holds no trust key, and ASSAY_RUN_CREDENTIALS is absent. That is correct, because a trust key in this map would stop failing closed. Mutation 7 shows exactly that: deskreply exits 0 on a malformed-trust roster.
- RISK-VALUE: DERIVED — the `"assay.roster.trust"` gate @ tools/desk/internal/deskkit/activation.go:254 resolves only when Configured() @ tools/desk/internal/deskkit/rosterconfig.go:991-992 holds: `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0`. That is the fail-closed definition that predates #957, so the trust surface is no weaker when a verb executes (row 4, and the supplementals in rows 3 and 5).
- RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound per verb (deskboard main.go:63-64, deskreply main.go:120-121). 2 is the usage class, and 6 means a precondition could not be positively verified. A could-not-check refusal belongs to that class, so 6 is the right code and the brief's pinned 2 is the stale value (#1843).
- RISK-VALUE: DERIVED — the `assay.roster.ext.` prefix @ activation.go:260 and `assay.desk.verbs` @ activation.go:311 match the key catalogue and the declared providers. The refusal format @ activation.go:360 is display text and ranks last.

Findings. Nothing is new in the product behaviour this run, and those failures are carried. Row 8's witness failure is stated after the witness.
1. **Carried on #4009.** `deskboard --help` skips the loader and the activation check, so rows 1, 3, 5 and 6 do not exercise this brief's behaviour.
2. **Carried on #1843.** Row 2 exits 6, not 2, and gives the parser's reason rather than the word `invalid`. Rows 6, 7 and 10 are prose.
3. **Carried on #1261.** An unknown ASSAY_ key is still refused, not NOTICEd.
4. **Stale doc comment.** The comment on EnvRepoAliases at rosterconfig.go:166-176 still says a malformed entry refuses the whole configuration, but rows 1 and 2 show it now deactivates only its dependents.

**How the witness was run.** `statusgen verifyrun --brief <this brief> --timeout 25m` ran from the home in write mode over the whole table, 23:09-23:20Z, and exited 2.
- **Binary:** the installed /opt/desk-tools/bin/statusgen was called directly, in place of the PATH shim, because the shim forces HOME to the cell home and row 8 needs a throwaway HOME. PATH was unmodified, so desk verbs called inside rows still went through the shim.
- **Timeout:** `--timeout 25m` replaced the default 10m per row.
- **Unset variables:** DESK_LOOP, DESK_SESSION, DESK_ROOTS, ASSAY_CELL, ASSAY_CELL_DIR, ASSAY_CELL_ROLE, ASSAY_COCKPIT, ASSAY_HARNESS, ASSAY_SCRATCH_ID, ASSAY_SCRATCH_ROOT, ASSAY_SCRATCH_CELL, ASSAY_TELEMETRY and ASSAY_SOURCE_REVISION.
- **HOME:** a throwaway HOME and a short TMPDIR, with the real Go caches, and a copy of the cell's roster file so the tool could attribute the runner. The roster copy was deleted afterwards.
- **Witness bytes:** the table below is as the tool wrote it, unedited.

Verification-Attestation: medici-finance/assay#5050 run=e8e0b971a1de045ed3904864e465eb003d9a9e8565773756631cc7d1006f4596 source=c887e24dd9521953b29d79414f95bc3757029719 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any

`statusgen verifyrun --check` on this table reports 4 pass, 1 fail and 5 could-not-run/missing, of 10 rows. This record counts 2 passes, because rows 3 and 5 do not meet their Expect.

**The witness credits rows 3 and 5 on exit code alone, and neither meets its Expect.**
- **Row 3** expects non-zero and a refusal. It exits 0, because help skips startup (#4009). The witness records `pass exit=0`.
- **Row 5** expects a NOTICE line naming the key. It exits 0 with no such line, and the loader still refuses the key (#1261). The witness records `pass exit=0`.
- The witness bytes are left as written. The outcome record holds both rows as fail.

**Row 8 is a witnessed fail, exit 1.** The witness keeps only an output hash, so its own failure cause cannot be read from it. A logged rerun in the home, in the same environment (23:21-23:31Z, load average falling from about 37 to 18), reports 72 `ok` packages and one failure: internal/deskkit hit go test's default 10-minute timeout. That points to machine load, not a code defect, and the clean hand run at lower load exited 0. It does not change the count: row 8 stays fail until a new witness says otherwise.

**Rows 2, 4, 6, 7 and 10 could not run under the witness**, because they hold placeholders or prose (#1843). Row 6's witness row records only `activation.go` as its command, so `--check` reports no execution witness for it. By hand, rows 4, 7 and 10 met their Expect, and rows 2 and 6 did not. None of those hand results earns credit.

**VERIFY: FAIL** — check-definition, on merged main c887e24dd952.
- Witness count for this record: rows 1 and 9 pass; rows 3, 5 and 8 fail; rows 2, 4, 6, 7 and 10 could not run.
- The Verify table is the main blocker: rows 3 and 5 pass on exit code without meeting their Expect (#4009, #1261), and five rows cannot run as written (#1843).
- Row 8 also needs a new witness at lower load.

Status stays implemented.

### Non-implementer verifier run — 2026-11-06 claude-opus-5-5 verifier at 7ded00183785 (rows 1-7, 9 and 10 in a closed container bracket; rows 8 and 11 on the host)

The runner did not implement this brief. This is a fresh pass at merged main 7ded001837854dcc54ac5a242a4a28235064770e against the reworked Verify table (11 rows), with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run 45e710574123, source 7ded00183785, model claude-opus-5-5, tier any) before any row. `deskpathguard rederive` reported 11 rows, 0 author-added, and the table carries no Verification-Table descriptor, so it is not a protected table. The brief is `gate: model` and its four risk answers are all `no`. The delivering change is #957 (merge 743195b970b6, parent 5485a1772dc8).

Envelope. Host darwin/arm64, git 2.56.0, installed statusgen and desk tools v1.0.75 through the cell shim with the normal cell HOME and GH_TOKEN unset, KUBECONFIG=/dev/null. No locally built statusgen was used. The nine check:ci rows ran in one `--network none` container on the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.75@sha256:732786a33ebf (linux/arm64, statusgen v1.0.75, Go 1.27.3, git 2.56.0), with a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user's uid, and a tmpfs /tmp. Mounts, all long-form: the home and its git directory read-only at their host paths, the bracket receipt read-only, a scratch HOME holding only a copy of the roster file read-only, and one writable output directory for the witness. GOPROXY=off; the image's baked module cache served every module; the build cache lived on the container tmpfs. Rows 8 and 11 ran on the host through `statusgen verifyrun --rows 8,11` after the bracket closed.

#### Rows 1-7, 9 and 10 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open at 15:16:15Z, container run with `--rows 1,2,3,4,5,6,7,9,10` from 15:16:29Z to 15:17:17Z (rc=0), host close at 15:17:33Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:44fe6456a87741f7d087ae8fe84c0bfce919f591090e91dac554ab7518be77ab
Container-Image: sha256:732786a33ebfa6dc1d80d396781df1f31c5331f67a8c0bd97518785f5a72b173
Verification-Attestation: medici-finance/assay#5571 run=45e710574123a35c66c68c27548d0857ddd9adbb33664c219e6f6f34b26b580f source=7ded001837854dcc54ac5a242a4a28235064770e brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any
Admission-Bracket: run=45e710574123a35c66c68c27548d0857ddd9adbb33664c219e6f6f34b26b580f source=7ded001837854dcc54ac5a242a4a28235064770e tree=sha256:44fe6456a87741f7d087ae8fe84c0bfce919f591090e91dac554ab7518be77ab witness=sha256:3385b9354a2663e444c969e3d00df0ec32d156e50da84d8b206433816ed79fc7 opened=2026-11-06T15:16:15Z closed=2026-11-06T15:17:33Z before=receipt after=check-verifier

#### Rows 8 and 11 — host execution witness

`statusgen verifyrun --root <home> --brief <brief> --rows 8,11` on the host after the bracket closed, from 15:17:40Z to 15:17:43Z, rc=1. verifyrun appended these lines itself; they are unedited.

Verification-Attestation: medici-finance/assay#5571 run=45e710574123a35c66c68c27548d0857ddd9adbb33664c219e6f6f34b26b580f source=7ded001837854dcc54ac5a242a4a28235064770e brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any

#### Reading of the witness

- Rows 1-7, 9 and 10 pass on the container witness at exit 0. Every grep in those rows names a specific `--- PASS:` or `--- FAIL:` test line, an exit code (6 on rows 4 and 6, not 6 on row 5), or a refusal line naming the key, so a pass here meets each row's Expect and not only its exit code. Rows 9 and 10 run their mutations through `go test -overlay` into a scratch directory; the home was mounted read-only, and it is unchanged after the run.
- Row 11 passes on the host at exit 0: brief 00's `deskmanifest lint` is still clean over this tree. Its Expect says it is a neighbour guard and does not prove this brief's work.
- Row 8 is not run as a check. It is `gate:human`: its Expect says it waits on an owner ruling on medici-finance/assay#1261 about what an unregistered `ASSAY_` roster key does. No ruling is recorded in this tree, and a model verifier cannot stand in for that ruling. The `fail exit=2` in the host table is not an observed failure of the obligation. Row 8's Command cell is English prose with no code span, and verifyrun v1.0.75 passed it to the shell, which exited 2 on a syntax error. That is a tool defect: a `gate:human` row should be refused or reported as not runnable, not executed.
- Fail-first: no row is selected. `failFirstRiskyIDs` (statusgen/failfirst.go:127) selects every row when any brief-wide risk answer is `yes`, otherwise rows whose Command and Expect text matches `(?i)\b(risk-bearing|live|mutating|end-to-end)\b` (statusgen/unrun.go:106). The four risk answers are `no`, and that pattern matches none of the 11 rows; the class tags `+flow`, `+dereference`, `+neighbour` and `+mutation` are not in it. No base run was owed, so none was made. The brief's own prose says rows 1 to 6, 9 and 10 are red on the parent of the delivery merge; this run did not test that claim.
- Note on Task 2's wording, not a row failure: activation treats an unset extension key as resolving even where a component lists it as required, and only an invalid value deactivates. Task 2 reads "ok (or unset for optional)". Row 1's test name, `TestComputeActivation_ExtensionKeyUnsetOrOKResolves`, pins the delivered behaviour.

RISK-VALUE enumeration. The brief changes how a malformed roster extension key is handled: from refusing the whole configuration to deactivating only its dependents. Ranked by blast radius, these are the values that, if wrong, would weaken the trust surface or hide a refusal.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map; no trust key, ASSAY_RUN_CREDENTIALS deliberately absent) @ tools/desk/internal/deskkit/rosterconfig.go:923-937 — row 10's mutation adds a trusted-logins entry and `TestExtCatalogueAllowList` must FAIL; it did, so a trust key cannot quietly become a soft extension key.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:981 — row 9's mutation restores the append and `TestRepoAliasMalformedDeactivatesOnlyItsDependents` must FAIL; it did.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:991-992 — row 5 shows `configured=true` under a malformed extension key with a valid trust surface, and row 6 shows the unset trust surface still refuses.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — row 6: the real `deskreply` exits 6 and its inactive line names `assay.roster.trust`, ahead of the valid extension key.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — rows 2 and 4 name `assay.roster.ext.repo-aliases` as the deactivating key.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr) { return deskkit.ExitUnverifiable }` @ tools/desk/cmd/deskreply/main.go:128-129 — rows 4 and 6 require exit 6 from the built binary, and row 5 requires that the exit is not 6 when the verb does not depend on the key (ExitRefused = 5 @ exitcodes.go:51).
RISK-VALUE: DERIVED — inactive-refusal format string @ tools/desk/internal/deskkit/activation.go:360 — rows 4 and 6 match its `<component> inactive` prefix at line start.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.

`statusgen verifyrun --check` over this Evidence: rc=1, `10 pass, 1 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit`. Its one fail is row 8, the prose-execution defect described above.

#### Correction — 2026-11-06 rework

Two statements in this section are wrong about row 8, and this paragraph supersedes them. The row-8 bullet under "Reading of the witness" says "No ruling is recorded in this tree", and the verdict line below gives the blocker as human-action, waiting on the owner ruling on medici-finance/assay#1261. That ruling was recorded before this run started at 15:16:15Z. The driver's own comment, https://github.com/medici-finance/assay/issues/1261#issuecomment-6671787334 (2026-11-05T23:01:38Z), picks the NOTICE option: an unknown `ASSAY_*` roster key warns and does not refuse. The issue was closed `human-decided` at 2026-11-05T23:32:38Z, naming medici-finance/assay#5527 as the tracker for the remaining work. Only the brief's own text still describes the ruling as pending: row 8's Expect at line 95 was written before the ruling.

Row 8's Expect says "A NOTICE ruling needs a new implementing brief". Row 8 therefore no longer waits on a person. It waits on implementation of the NOTICE behaviour, tracked by medici-finance/assay#5527 (an open draft at this rework), and on an amendment of row 8 to pin that behaviour. Row 8's Expect records that the delivered loader refuses the whole configuration on an unknown `ASSAY_*` key; this run did not re-test that. The row results do not change: rows 1-7 and 9-11 pass, row 8 is not credited, and the outcome stays blocked. Only the blocker class changes, to implementation cited on medici-finance/assay#5527, in place of human-action on medici-finance/assay#1261. The verify-outcome record is re-landed with that class, and the earlier record this PR added is removed. The row-8 `fail exit=2` witness line remains a verifyrun defect (a prose `gate:human` Command cell executed as shell), now linked on medici-finance/assay#5575. Status stays implemented.

**VERIFY: BLOCKED** — human-action, on merged main 7ded00183785: 10 of 11 rows pass (rows 1-7 and 9-11); row 8 is not run because it waits on the owner ruling on medici-finance/assay#1261, so status stays implemented.

### Non-implementer verifier run — 2026-11-08 claude-opus-5-5 verifier at ac53f30aad5e (re-verification under desk tools v1.0.78; rows 1-7, 9 and 10 in a closed container bracket; rows 8 and 11 on the host)

The runner did not implement this brief. This is a fresh pass at merged main ac53f30aad5e91b717cb9790efef8c4a8917e661, woken by a change to the item's inputs, with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run 7798f549cfcb, source ac53f30aad5e, model claude-opus-5-5, tier any) before any row. The brief is `gate: model`, its four risk answers are all `no`, and the Verify table is the same 11 rows as on 2026-11-06. The delivering change is #957 (merge 743195b970b6, parent 5485a1772dc8). Earlier Evidence above is left as written.

Envelope. Host darwin/arm64, installed statusgen and desk tools v1.0.78 through the cell shim with the normal cell HOME, the forge read variable unset, and KUBECONFIG=/dev/null. No locally built statusgen was used. The nine check:ci rows ran in one `--network none` container on the linux/arm64 manifest (sha256:576cb2e49407) of the pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.75@sha256:732786a33ebf (statusgen v1.0.75, Go 1.27.3, git 2.56.0), with a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user's uid, and an exec tmpfs /tmp. Mounts, all long-form: the home and its git directory read-only at their host paths, the bracket receipt read-only, a scratch HOME holding only a copy of the roster file read-only, and one writable output directory for the witness. GOPROXY=off, the build cache on the container tmpfs, and the image's baked module cache as the only module source. Rows 8 and 11 ran on the host through `statusgen verifyrun --rows 8,11` after the bracket closed.

#### Rows 1-7, 9 and 10 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open at 01:00:14Z, container run with `--rows 1,2,3,4,5,6,7,9,10` from 01:00:26Z to 01:00:30Z (rc=2), host close at 01:01:30Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:140de362d04dafa6fc5821dad725698fcc739d49aa854b2aaaf80c0e9293d19a
Container-Image: sha256:576cb2e49407447769b79a32af370a23e1c108d62842b8f1772a809d1d3b7617
Verification-Attestation: medici-finance/assay#5727 run=7798f549cfcb9135fa671c78d5ca3d146559ecf202c5ea801d102865ea03effd source=ac53f30aad5e91b717cb9790efef8c4a8917e661 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any
Admission-Bracket: run=7798f549cfcb9135fa671c78d5ca3d146559ecf202c5ea801d102865ea03effd source=ac53f30aad5e91b717cb9790efef8c4a8917e661 tree=sha256:140de362d04dafa6fc5821dad725698fcc739d49aa854b2aaaf80c0e9293d19a witness=sha256:defde26b5b4270acbb590e35a984f98abb009ac66475bf8c138de7595b37f4d4 opened=2026-11-08T01:00:14Z closed=2026-11-08T01:01:30Z before=receipt after=check-verifier

#### Rows 8 and 11 — host execution witness

`statusgen verifyrun --root <home> --brief <brief> --rows 8,11` on the host after the bracket closed. verifyrun appended these lines itself; they are unedited.

Verification-Attestation: medici-finance/assay#5727 run=7798f549cfcb9135fa671c78d5ca3d146559ecf202c5ea801d102865ea03effd source=ac53f30aad5e91b717cb9790efef8c4a8917e661 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any

#### Reading of the witness

- The container attempt stopped on module resolution, so rows 1-7, 9 and 10 produced no acceptance result at this commit. Before any row, the container verifyrun printed `image module cache does not match go.sum (github.com/Microsoft/go-winio v0.6.3 vs v0.6.2; github.com/go-logr/logr v1.4.4 vs v1.4.3; github.com/jackc/pgpassfile v1.0.0 vs none; and 10 more)`. The tools/desk go.mod and go.sum at ac53f30aad5e require modules that the v1.0.75 image does not bake, and they also differ from go.mod and go.sum at the v1.0.76, v1.0.77 and v1.0.78 tags (the requirement bump came in with a794cc9978dd). docs/release-images.md, section "Runner Go module cache", says such a tree cannot be verified offline until a release contains that bump. Rows 4-7 are recorded could-not-run with verifyrun's own reason (`image module cache predates go.sum (github.com/mattn/go-isatty v0.0.24 vs v0.0.20)`).
- Rows 1-3, 9 and 10 show `fail exit=1` in the witness, but that is not an observed failure of their obligations. Each of those rows sends all `go test` output to a temporary file, so the row's captured output is empty (sha256:e3b0c44298fc), and verifyrun's missing-module detection, which reads that captured output, did not fire. A supplemental probe in the same image, with the same mounts and the home read-only, ran row 1's `go -C tools/desk test -count=1 -timeout 120s -v -run '^TestComputeActivation_Ext' ./internal/deskkit/` alone. It exited 1 with `open /go/pkg/mod/cache/download/github.com/mattn/go-isatty/@v/v0.0.24.lock: read-only file system` and `FAIL github.com/medici-finance/assay/tools/desk/internal/deskkit [setup failed]`. No test ran. The probe earns no acceptance credit. It shows that rows 1-3, 9 and 10 stopped at the same module-resolution step as rows 4-7. They are not run at this commit, for the same reason. Recording them as `fail` rather than could-not-run is a verifyrun v1.0.75 classification defect, reported for filing.
- Row 11 passes on the host at exit 0: brief 00's `deskmanifest lint` is still clean over this tree. Its Expect says it is a neighbour guard and does not prove this brief's work.
- Row 8 is not run as a check. It is `gate:human`. The owner ruling on medici-finance/assay#1261 was recorded on 2026-11-05 and picked the NOTICE option, as the 2026-11-06 correction above records. Row 8's Expect says a NOTICE ruling needs a new implementing brief, so the earlier blocker still applies: the row waits on the NOTICE implementation tracked by medici-finance/assay#5527 and on an amendment of row 8 to pin that behaviour. This tree carries no commit that names medici-finance/assay#5527. Row 8's `fail exit=2` host line is not an observed failure. verifyrun v1.0.78 still passes the prose Command cell to the shell, which exits 2, the same defect linked on medici-finance/assay#5575.
- Fail-first: no row is selected. The four brief-wide risk answers are `no`, and no Verify row's text matches `risk-bearing`, `live`, `mutating` or `end-to-end` (a lexical scan of the 11 rows found none; the class tags `+flow`, `+dereference`, `+neighbour` and `+mutation` are not in that set). No base run was owed, so none was made.

RISK-VALUE enumeration. Since 7ded00183785, of the files that hold the delivered literals (tools/desk/internal/deskkit/rosterconfig.go, activation.go and exitcodes.go, tools/desk/cmd/deskreply/main.go, tools/desk/component.yaml, docs/adopting-assay.md), only exitcodes.go changed: six added lines declaring a `transientRead` field, with no constant. The other changes under tools/desk/internal/deskkit/ are forge-read code (forge.go, forge_github.go) and new tests; none of them touches the activation path. Every literal named on 2026-11-06 is at the same line. Rows 9 and 10 did not run at this commit, so the derivations below rest on the brief's own stated constraints and not on this run's mutation results.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map) @ tools/desk/internal/deskkit/rosterconfig.go:923-937 — the brief's facts list exactly the first eight as extension keys. The ninth carries an in-code note that it labels an audit row and grants nothing. None of the five trust keys the facts list (bless login, trusted logins, trusted bot slugs, allowed repos, human login map) is in it, so no fail-closed key is softened.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:981 — Task 1 requires extension validation to return a per-key result instead of aborting the load. An append to Problems would bring back the whole-roster abort.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:992 — the facts say an unset or malformed trust surface refuses exactly as before. This conjunction is false whenever the bless login or the trusted logins are missing, or a trust problem is recorded.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — the facts name `assay.roster.trust` as the key every verb injects, and the default for a verb with no owning component.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — the facts map each extension key to `assay.roster.ext.<name>`.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr)` @ tools/desk/cmd/deskreply/main.go:128 — the three-state refusal needs a code distinct from ExitRefused = 5 @ exitcodes.go:51, the whole-configuration refusal, and from 2, the shell usage-error code (row 4's Expect).
RISK-VALUE: DERIVED — inactive-refusal format string @ tools/desk/internal/deskkit/activation.go:360 — Task 3 and row 3's Expect pin a line naming the component, `inactive`, the key and the reason, in that order.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.

`statusgen verifyrun --check` over this Evidence: rc=2, `1 pass, 6 fail, 4 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit`. Its six fail lines are rows 1-3, 9 and 10 (the module-resolution stop recorded as fail, described above) and row 8 (the prose-execution defect). None of them is an observed failure of an acceptance obligation.

**VERIFY: BLOCKED** — implementation, on merged main ac53f30aad5e: row 8 waits on the NOTICE implementation tracked by medici-finance/assay#5527; rows 1-7, 9 and 10 are not run at this commit because the pinned v1.0.75 runner image's module cache predates tools/desk go.sum and no release yet contains that requirement bump; row 11 passes; status stays implemented.

### Non-implementer verifier run — 2026-11-10 claude-opus-5-5 verifier at 612750a12406 (desk tools v1.0.81; rows 1-7, 9 and 10 in a closed container bracket with a fresh module cache; rows 8 and 11 on the host)

The runner did not implement this brief. This is a fresh pass at merged main 612750a12406f19a96a83e6ea7687d794f772f9f, with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run d2f6c35add9e, source 612750a12406, model claude-opus-5-5, tier any) before any row. `deskpathguard rederive` reported 11 rows, 0 author-added, base 612750a12406. The brief is `gate: model`, its four risk answers are all `no`, and the Verify table is the same 11 rows as on 2026-11-08. The delivering change is #957 (merge 743195b970b6, parent 5485a1772dc8). Earlier Evidence above is left as written.

Envelope. Host darwin/arm64, git 2.56.0, installed statusgen and desk tools v1.0.81 through the cell shim with the normal cell HOME, the forge read variable unset, and KUBECONFIG=/dev/null. No locally built statusgen was used. The open step ran with `--module-cache` into a new empty directory outside the home, so the rows resolved modules from a cache bound to this tree's own go.mod and go.sum (digest sha256:7f8fa9800956), not from the image's baked cache. The nine check:ci rows ran in one `--network none` container on the linux/arm64 manifest (sha256:41ac76c853fb) of the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.81@sha256:03a2949dfe48 (taken from the v1.0.81 release asset verify-runner-image.txt, whose sha256 matched checksums.txt; statusgen v1.0.81, Go 1.27.3, git 2.56.0), with a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user's uid, and an exec tmpfs /tmp. Mounts, all long-form: the home and its git directory read-only at their host paths, the bracket receipt read-only, the module cache read-only at /go/pkg/mod, a scratch HOME holding only a copy of the roster file read-only, and one writable output directory for the witness. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, and the build cache on the container tmpfs. Rows 8 and 11 ran on the host through `statusgen verifyrun --rows 8,11` after the bracket closed.

#### Rows 1-7, 9 and 10 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open at 04:21:35Z, container run with `--rows 1,2,3,4,5,6,7,9,10` from 04:26:23Z to 04:26:59Z (rc=0), host close at 04:27:08Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6
Container-Image: sha256:41ac76c853fbb5b5feebd9b1f302de531d879080e9dafe10b086691751de6f74
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#5945 run=d2f6c35add9e651c033a5a66c20897b5cf63e29aa64f21b02d01c6f90fca9150 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any
Admission-Bracket: run=d2f6c35add9e651c033a5a66c20897b5cf63e29aa64f21b02d01c6f90fca9150 source=612750a12406f19a96a83e6ea7687d794f772f9f tree=sha256:bbf58e1999a2879bff899fd22c5d41834fbc884451654c5085000f4eedc075b6 witness=sha256:cf056f723decfa5f44b1ca32497b84f1dc5d5571792e999e4f5827a55681f667 opened=2026-11-10T04:21:35Z closed=2026-11-10T04:27:08Z before=receipt after=check-verifier

#### Rows 8 and 11 — host execution witness

`statusgen verifyrun --root <home> --brief <brief> --rows 8,11` on the host after the bracket closed. verifyrun appended these lines itself; they are unedited.

Verification-Attestation: medici-finance/assay#5945 run=d2f6c35add9e651c033a5a66c20897b5cf63e29aa64f21b02d01c6f90fca9150 source=612750a12406f19a96a83e6ea7687d794f772f9f brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=any

#### Reading of the witness

- Rows 1-7, 9 and 10 pass in the closed container bracket at 612750a12406. The fresh module cache, bound to this tree's go.mod and go.sum, removes the 2026-11-08 module-resolution stop, so this is the first run in which all nine check:ci rows executed. Rows 9 and 10 are mutation rows. Each first passes its named test unmutated, then applies its edit through a build overlay (so no file in the tree changes), checks that the overlay file differs, and requires the named test to FAIL under the mutation. Both rows exited 0, so both mutations were caught.
- One earlier container launch at this commit stopped before any row. verifyrun refused the root because `git rev-parse --show-prefix` failed inside the container. A diagnostic probe in the same image and mounts found every git step working, and three later launches with an invalid row selector all passed the root check (and stopped only on the selector, so no row ran). The refusal was transient and environmental. It produced no witness and no row result, so it is not an attempt and earns nothing. The admitted run is the one witnessed above.
- Row 11 passes on the host at exit 0: brief 00's `deskmanifest lint` is still clean over this tree. Its Expect says it is a neighbour guard and does not prove this brief's work.
- Row 8 is not run as a check. It is `gate:human`. The owner ruling on medici-finance/assay#1261 was recorded on 2026-11-05 and picked the NOTICE option. Row 8's Expect says a NOTICE ruling needs a new implementing brief, so the row waits on the NOTICE implementation, medici-finance/assay#5527, which is still an open, unmerged PR at this run, and on an amendment of row 8 to pin that behaviour. This tree carries none of that PR's changes. Row 8's `fail exit=2` host line is not an observed failure. verifyrun v1.0.81 still passes the prose Command cell to the shell, which exits 2, the same defect open on medici-finance/assay#5575.
- Fail-first: no row is selected. The four brief-wide risk answers are `no`, and no Verify row's text matches `risk-bearing`, `live`, `mutating` or `end-to-end` (the class tags `+flow`, `+dereference`, `+neighbour` and `+mutation` are not in that set). No base run was owed, so none was made.

RISK-VALUE enumeration. Since ac53f30aad5e, of the files that hold the delivered literals (tools/desk/internal/deskkit/rosterconfig.go, activation.go and exitcodes.go, tools/desk/cmd/deskreply/main.go, tools/desk/component.yaml, docs/adopting-assay.md), only docs/adopting-assay.md changed (three added lines of launcher prose, no literal). Each literal below was re-read at this commit at the line cited. Rows 9 and 10 ran and passed here, so the first and second derivations are also backed by this run's mutation results.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map) @ tools/desk/internal/deskkit/rosterconfig.go:923-937 — the brief's facts list exactly the first eight as extension keys. The ninth carries an in-code note that it labels an audit row and grants nothing. None of the five trust keys the facts list (bless login, trusted logins, trusted bot slugs, allowed repos, human login map) is in it, and row 10's mutation (moving trusted logins into this map) was caught by `TestExtCatalogueAllowList`.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:981 — Task 1 requires extension validation to return a per-key result instead of aborting the load. Row 9's mutation (adding that append) was caught by `TestRepoAliasMalformedDeactivatesOnlyItsDependents`.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:992 — the facts say an unset or malformed trust surface refuses exactly as before. This conjunction is false whenever the bless login or the trusted logins are missing, or a trust problem is recorded.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — the facts name `assay.roster.trust` as the key every verb injects, and the default for a verb with no owning component.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — the facts map each extension key to `assay.roster.ext.<name>`.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr)` @ tools/desk/cmd/deskreply/main.go:128 — the three-state refusal needs a code distinct from ExitRefused = 5 @ exitcodes.go:51, the whole-configuration refusal, and from 2, the shell usage-error code (row 4's Expect).
RISK-VALUE: DERIVED — inactive-refusal format string @ tools/desk/internal/deskkit/activation.go:360 — Task 3 and row 3's Expect pin a line naming the component, `inactive`, the key and the reason, in that order.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.

`statusgen verifyrun --check` over this Evidence: rc=1, `10 pass, 1 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit`. Its one fail line is row 8 (the prose-execution defect described above), which is not an observed failure of an acceptance obligation.

**VERIFY: BLOCKED** — implementation, on merged main 612750a12406: rows 1-7, 9 and 10 pass in a closed container bracket (digest verdict=match) and row 11 passes on the host; row 8 waits on the NOTICE implementation, medici-finance/assay#5527 (open), and on a row-8 amendment; status stays implemented.
### Non-implementer verifier run — 2026-11-11 claude-opus-5-5 verifier at 4502966e88b1 (desk tools v1.0.81; rows 1-7, 9 and 10 in a closed container bracket with a fresh module cache; rows 8 and 11 on the host)

The runner did not implement this brief. This is a fresh pass at merged main 4502966e88b19860ab06f1a2dbc1729cbcd6c766, with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run 1da75518e7f7, source 4502966e88b1, model claude-opus-5-5, tier strong, attestation record medici-finance/assay#6110) before any row. `deskpathguard rederive` reported 11 rows, 0 author-added, base 4502966e88b1. The brief is `gate: model`, its four risk answers are all `no`, and the Verify table is the same 11 rows as on 2026-11-10. The delivering change is #957. Since the 2026-11-10 run at 612750a12406, none of the files that hold the delivered code changed (tools/desk/internal/deskkit/rosterconfig.go, activation.go, exitcodes.go, tools/desk/cmd/deskreply/main.go, tools/desk/component.yaml). docs/adopting-assay.md changed by one line, outside the roster section: a `desktoken --no-rotate` spelling in the cell-issues App row. Earlier Evidence above is left as written.

Envelope. Host darwin/arm64, git 2.56.0, installed statusgen and desk tools v1.0.81 through the cell shim, KUBECONFIG=/dev/null, and a resolved TMPDIR. No locally built statusgen was used. The open step ran with `--module-cache` into a new empty directory outside the home (digest sha256:7f8fa9800956, the same as on 2026-11-10, because go.mod and go.sum are unchanged). The nine check:ci rows ran in one `--network none` container on the linux/arm64 manifest (sha256:41ac76c853fb) of the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.81@sha256:03a2949dfe48. The pin came from the v1.0.81 release asset verify-runner-image.txt, and its sha256 matched checksums.txt. The container had a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user's uid and an exec tmpfs for the container temp directory. Mounts: the home and its git directory read-only at their host paths, the bracket receipt read-only, the module cache read-only at /go/pkg/mod, a scratch HOME holding only a copy of the roster file, read-only, and one writable output directory for the witness. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, and the build cache on the container tmpfs. Rows 8 and 11 ran on the host after the bracket closed.

#### Rows 1-7, 9 and 10 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open at 14:58:33Z, container run with `--rows 1,2,3,4,5,6,7,9,10` from 14:58:58Z to 14:59:52Z (rc=0), host close at 15:00:02Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:af15fa68ada9026d6fc77712faaf956179b7b8dd243d7792b68526d116e517ad
Container-Image: sha256:41ac76c853fbb5b5feebd9b1f302de531d879080e9dafe10b086691751de6f74
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6110 run=1da75518e7f7330bf8e1cb5a072cd10eb33a3abe453db9dda6a0b65c00e96ea4 source=4502966e88b19860ab06f1a2dbc1729cbcd6c766 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=1da75518e7f7330bf8e1cb5a072cd10eb33a3abe453db9dda6a0b65c00e96ea4 source=4502966e88b19860ab06f1a2dbc1729cbcd6c766 tree=sha256:af15fa68ada9026d6fc77712faaf956179b7b8dd243d7792b68526d116e517ad witness=sha256:395d23d0bb1a31202192f76a285683cba99950a70917ab9e045d181e4e8d8b1d opened=2026-11-11T14:58:33Z closed=2026-11-11T15:00:02Z before=receipt after=check-verifier

#### Rows 8 and 11 — host execution witness

`statusgen verifyrun --root <home> --brief <brief> --rows 8,11 --dry-run` on the host after the bracket closed, from 15:00:16Z to 15:00:21Z. The lines below are its printed table, unedited. `--dry-run` was used so that the tool did not write into the home's brief. The desk lands this block.

Verification-Attestation: medici-finance/assay#6110 run=1da75518e7f7330bf8e1cb5a072cd10eb33a3abe453db9dda6a0b65c00e96ea4 source=4502966e88b19860ab06f1a2dbc1729cbcd6c766 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong

#### Reading of the witness

- Rows 1-7, 9 and 10 pass in the closed container bracket at 4502966e88b1. Rows 9 and 10 are mutation rows. Each one first passes its named test unmutated. It then applies its edit through a build overlay (so no file in the tree changes), checks that the overlay file differs, and requires the named test to FAIL under the mutation. Both rows exited 0, so both mutations were caught.
- Row 11 passes on the host at exit 0: brief 00's `deskmanifest lint` is still clean over this tree. Its Expect says it is a neighbour guard and does not prove this brief's work.
- Row 8 is `gate:human` and is not run as a check. The owner ruling on medici-finance/assay#1261 was recorded on 2026-11-05 and picked the NOTICE option. Row 8's Expect says a NOTICE ruling needs a new implementing brief. The NOTICE implementation, medici-finance/assay#5527, was still an open draft at this run (read 2026-11-11), so row 8 waits on that PR and on an amendment of row 8 to pin the new behaviour. Row 8's `fail exit=2` host line is not an observed failure. verifyrun v1.0.81 still hands the prose Command cell to the shell, which exits 2. That verifyrun defect is still tracked on medici-finance/assay#5575 (open).
- Supplemental host probe, no acceptance credit. A `deskreply` built from this tree, run under a throwaway HOME whose roster holds a valid trust surface plus one unregistered `ASSAY_` key, exited 5 with a `REFUSED ... unknown key in the ASSAY_ namespace` line and `configured=false`. The delivered loader therefore still refuses the whole configuration on an unknown key, as row 8's Expect describes.


- Fail-first: no row is selected. The four brief-wide risk answers are `no`, and no Verify row's text matches `risk-bearing`, `live`, `mutating` or `end-to-end`. The class tags `+flow`, `+dereference`, `+neighbour` and `+mutation` are not in that set. No base run was owed, so none was made.

RISK-VALUE enumeration. No file that holds the delivered literals changed between 612750a12406 and 4502966e88b1 (checked with `git diff --quiet` over the five code files named above; docs/adopting-assay.md changed by one prose line with no literal). Each literal below was re-read at this commit at the line cited. Rows 9 and 10 ran and passed here, so this run's mutation results also back the first and second derivations.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map) @ tools/desk/internal/deskkit/rosterconfig.go:923-937 — the brief's facts list exactly the first eight as extension keys. The ninth has an in-code note saying it labels an audit row and grants nothing. None of the five trust keys in the facts (bless login, trusted logins, trusted bot slugs, allowed repos, human login map) is in the map. Row 10's mutation, which moves trusted logins into this map, was caught by `TestExtCatalogueAllowList`.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:981 — Task 1 requires extension validation to return a per-key result instead of aborting the load. Row 9's mutation, which adds that append, was caught by `TestRepoAliasMalformedDeactivatesOnlyItsDependents`.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:992 — the facts say an unset or malformed trust surface refuses exactly as before. This conjunction is false whenever the bless login or the trusted logins are missing, or a trust problem is recorded.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — the facts name `assay.roster.trust` as the key every verb injects, and as the default for a verb with no owning component.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — the facts map each extension key to `assay.roster.ext.<name>`.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr)` @ tools/desk/cmd/deskreply/main.go:128 — the three-state refusal needs a code that differs from ExitRefused = 5 @ exitcodes.go:51, the whole-configuration refusal, and from 2, the shell usage-error code (row 4's Expect).
RISK-VALUE: DERIVED — inactive-refusal format string `"could-not-check: %s inactive — %s %s"` @ tools/desk/internal/deskkit/activation.go:360 — Task 3 and row 3's Expect pin a line that names the component, `inactive`, the key and the reason, in that order.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.

`statusgen verifyrun --check` over a local copy of the brief with this block appended: rc=1, `10 pass, 1 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit`. Its one fail line is row 8, from the prose-execution defect described above, and it is not an observed failure of an acceptance obligation. `--bracket-digest` over the same copy reports `verdict=match` for this block's Admission-Bracket line.

**VERIFY: BLOCKED** — implementation, on merged main 4502966e88b1: rows 1-7, 9 and 10 pass in a closed container bracket (digest verdict=match) and row 11 passes on the host; row 8 waits on the NOTICE implementation, medici-finance/assay#5527 (open draft), and on a row-8 amendment; status stays implemented.

### Non-implementer verifier run — 2026-11-15 claude-opus-5-5 verifier at d3d28ba9e1f0 (desk tools v1.0.85; rows 1-7, 9 and 10 in a closed container bracket with a fresh module cache; rows 8 and 11 on the host)

The runner did not implement this brief. This is a fresh pass at merged main d3d28ba9e1f067043edd8f8ece5362bca6020ad5, with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run 8859dbee5c9b, source d3d28ba9e1f0, model claude-opus-5-5, tier strong, attestation record medici-finance/assay#6560) before any row. `deskpathguard rederive` reported 11 rows, 0 author-added, base d3d28ba9e1f0. The brief is `gate: model`, its four risk answers are all `no`, and the Verify table is the same 11 rows as before. The delivering change is #957. Every row was re-run at this commit; no earlier witness is reused. Earlier Evidence above is left as written.

Prior runs, read from the forge and git on 2026-11-15. The newest Evidence section on main is the 2026-11-11 run at 4502966e88b1. Commit b75aebceec66 added it, and #6122 merged it (merged_at 2026-11-11T16:14:30Z). Two later Evidence PRs did not land. #6180 carried a run at 6ff6546ca39f and was closed unmerged (closed 2026-11-15T19:01:19Z, merged_at null). #6554 carried a run at a84199777dd3 under desk tools v1.0.84 and is still open, unmerged; this run replaces it. The newest outcome record on main is 01-20261108T010449Z-f3f1744dedb3.json under docs/streams/verify-outcomes/composability/. It records `blocked` (blocker_kind implementation, blocker_ref #5527) at source ac53f30aad5e. That record belongs to the 2026-11-08 run, not to the 2026-11-11 section.

Inputs changed since the last landed witness. `git diff --stat 4502966e88b1 d3d28ba9e1f0` over the declared inputs, plus deskreply's entry point: docs/adopting-assay.md (106 lines, including the roster-section paragraph, which now says an unrecognised `ASSAY_*` key is a NOTICE in the desk tools), this brief (one 64-line hunk that adds the 2026-11-11 Evidence section; the Verify table is unchanged), tools/desk/cmd/deskreply/main.go (one comment line), and 231 files under tools/desk/internal/deskkit/, among them rosterconfig.go (152 lines) and exitcodes.go (4 added lines). activation.go and tools/desk/component.yaml did not change. tools/desk/go.mod gained 2 lines.

Envelope. Host darwin/arm64, git 2.56.1, installed statusgen and desk tools v1.0.85, KUBECONFIG=/dev/null. No locally built statusgen was used. The open step ran with `--module-cache` into a new empty directory outside the home (digest sha256:7f8fa9800956). The nine check:ci rows ran in one `--network none` container on the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.85@sha256:271d9b171d01, linux/arm64, which reported statusgen v1.0.85, git 2.56.1 and go1.27.4. The container had a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user's uid and an exec tmpfs for the container temp directory. Mounts: the home and its git directory read-only at their host paths, the bracket receipt read-only, the module cache read-only at /go/pkg/mod, a scratch HOME holding only a copy of the roster file, read-only, and one writable output directory for the witness. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, and the build cache on the container tmpfs. Rows 8 and 11 ran on the host after the bracket closed. `git status --porcelain --ignored` on the home was empty after the open step, after the container run and after the host rows.

#### Rows 1-7, 9 and 10 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open from 22:09:47Z to 22:10:01Z, container run with `--rows 1,2,3,4,5,6,7,9,10` from 22:10:08Z to 22:12:07Z (rc=0), host close at 22:12:13Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:c3d45c2e9e8c04c991efe97fb6f9e0c0a5d8ff0d783a051d2b8a6ce70f230ab8
Container-Image: sha256:271d9b171d01592693dc055717f2aa22661bae2ed2e6d59d6e50ecfc0fa5943a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6560 run=8859dbee5c9b6f1cb093cd9dfac2b98749607ac948019d508b61f9901aff50ef source=d3d28ba9e1f067043edd8f8ece5362bca6020ad5 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=8859dbee5c9b6f1cb093cd9dfac2b98749607ac948019d508b61f9901aff50ef source=d3d28ba9e1f067043edd8f8ece5362bca6020ad5 tree=sha256:c3d45c2e9e8c04c991efe97fb6f9e0c0a5d8ff0d783a051d2b8a6ce70f230ab8 witness=sha256:88de9d0e31eda2ec6901b403a19bec7c91060480ce691150d18978169fd42bd2 opened=2026-11-15T22:10:01Z closed=2026-11-15T22:12:13Z before=receipt after=check-verifier

#### Rows 8 and 11 — host execution witness

`statusgen verifyrun --root <home> --brief <brief> --rows 8,11 --dry-run` on the host after the bracket closed, from 22:12:25Z to 22:12:31Z. The lines below are its printed table, unedited. `--dry-run` was used so that the tool did not write into the home's brief. The desk lands this block.

Verification-Attestation: medici-finance/assay#6560 run=8859dbee5c9b6f1cb093cd9dfac2b98749607ac948019d508b61f9901aff50ef source=d3d28ba9e1f067043edd8f8ece5362bca6020ad5 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong

#### Reading of the witness

- Rows 1-7, 9 and 10 pass in the closed container bracket at d3d28ba9e1f0. Each row's Command carries its own Expect checks (the named `--- PASS:` lines, the exit code 6 or not-6, the `could-not-check: assay/example-verbs inactive` line and the key it names, `configured=true`, and the absence of `inactive` and `REFUSED`), so exit 0 means every check in the row held. Rows 9 and 10 are mutation rows. Each one first passes its named test unmutated. It then applies its edit through a build overlay (so no file in the tree changes), checks that the overlay file differs, and requires the named test to FAIL under the mutation. Both rows exited 0, so both mutations were caught.
- Row 11 passes on the host at exit 0: brief 00's `deskmanifest lint` is still clean over this tree. Its Expect says it is a neighbour guard and does not prove this brief's work.
- Row 8 is `gate:human` and is not run as a check. A model cannot discharge it, so it stays could-not-check. medici-finance/assay#1261 is closed (2026-11-05T23:32:39Z), and the NOTICE behaviour it ruled for was merged in medici-finance/assay#5527 (merged_at 2026-11-15T16:13:20Z, merge commit e993d980835f). The supplemental probe below shows that behaviour at this commit. Row 8's Command and Expect still describe the state before the ruling: they say the delivered loader refuses the whole configuration on an unknown `ASSAY_*` key, and the tree no longer does that. The amendment row 8 needs is a driver act. It is tracked on medici-finance/assay#6557, which was open when read on 2026-11-15. Row 8's `fail exit=2` host line is not an observed failure. verifyrun v1.0.85 still hands the prose Command cell to the shell, which exits 2. The prose-row execution class is tracked on medici-finance/assay#5575 (open).
- Supplemental host probe, no acceptance credit. A `deskreply` built from this tree was run with no arguments, from a fresh git directory, under a throwaway HOME whose roster held a valid trust surface plus one unregistered `ASSAY_` key. It exited 5 at its usage text. It printed `configured=true` and an `assay-config: NOTICE — ASSAY_EXAMPLE_UNKNOWN_KEY: unknown key in the ASSAY_ namespace — NOT applied` line, and no `REFUSED` line.


- Fail-first: no row is selected. The four brief-wide risk answers are `no`, and no Verify row's text matches `risk-bearing`, `live`, `mutating` or `end-to-end`. The class tags `+flow`, `+dereference`, `+neighbour` and `+mutation` are not in that set. No base run was owed, so none was made.

RISK-VALUE enumeration. rosterconfig.go and exitcodes.go changed since 4502966e88b1, so every literal below was re-read at d3d28ba9e1f0 at the line cited. activation.go did not change. Rows 9 and 10 ran and passed here, so this run's mutation results also back the first and second derivations.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map) @ tools/desk/internal/deskkit/rosterconfig.go:936-950 — the brief's facts list exactly the first eight as extension keys. The ninth has an in-code note saying it labels an audit row and grants nothing. None of the five trust keys in the facts (bless login, trusted logins, trusted bot slugs, allowed repos, human login map) is in the map. Row 10's mutation, which moves trusted logins into this map, was caught by `TestExtCatalogueAllowList`.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:994 — Task 1 requires extension validation to return a per-key result instead of aborting the load. Row 9's mutation, which adds that append, was caught by `TestRepoAliasMalformedDeactivatesOnlyItsDependents`.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:1005 — the facts say an unset or malformed trust surface refuses exactly as before. This conjunction is false whenever the bless login or the trusted logins are missing, or a trust problem is recorded.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — the facts name `assay.roster.trust` as the key every verb injects, and as the default for a verb with no owning component.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — the facts map each extension key to `assay.roster.ext.<name>`.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr)` @ tools/desk/cmd/deskreply/main.go:128 — the three-state refusal needs a code that differs from ExitRefused = 5 @ exitcodes.go:51, the whole-configuration refusal, and from 2, the shell usage-error code (row 4's Expect).
RISK-VALUE: DERIVED — inactive-refusal format string `"could-not-check: %s inactive — %s %s"` @ tools/desk/internal/deskkit/activation.go:360 — Task 3 and row 3's Expect pin a line that names the component, `inactive`, the key and the reason, in that order.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.

`statusgen verifyrun --check` over a local copy of the brief with this block appended: rc=1, `10 pass, 1 fail, 0 could-not-run/missing (of 11 Verify rows); 0 author-added with no acceptance credit`. The one `fail` is row 8's prose-cell host line read above, not an observed failure.

**VERIFY: BLOCKED** — human-action, on merged main d3d28ba9e1f0: rows 1-7, 9 and 10 pass in a closed container bracket (digest verdict=match) and row 11 passes on the host; no row failed. Row 8 (`gate:human`) stays could-not-check until its amendment, tracked on medici-finance/assay#6557, is recorded. The status stays `implemented`.
### Non-implementer verifier run — 2026-11-16 claude-opus-5-5 verifier at b7c7b20e214d (desk tools v1.0.85; rows 1-7, 9 and 10 in a closed container bracket with a fresh module cache; rows 8 and 11 on the host)

The runner did not implement this brief. This is a fresh pass at merged main b7c7b20e214d4cf5fa423ab0a590741ddccffe35, with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run 6593d04e7fc1, source b7c7b20e214d, model claude-opus-5-5, tier strong, attestation record medici-finance/assay#6626) before any row. `deskpathguard rederive` reported 11 rows, 0 author-added, base b7c7b20e214d. The brief is `gate: model`, its four risk answers are all `no`, and the Verify table is the same 11 rows as before. Every row was re-run at this commit; no earlier witness is reused. Earlier Evidence above is left as written.

Inputs changed since the last landed witness (the 2026-11-15 run at d3d28ba9e1f0). Of the declared inputs and deskreply's entry point, only this brief (one hunk adding the 2026-11-15 Evidence section; the Verify table is unchanged) and tools/desk/go.mod (one require and one replace line for the in-repo workspace module) changed. rosterconfig.go, activation.go, exitcodes.go, tools/desk/cmd/deskreply/main.go, tools/desk/component.yaml and docs/adopting-assay.md are byte-identical to d3d28ba9e1f0. Other files under tools/desk changed (61 files), so the whole table was re-run rather than carried forward.

Envelope. Host darwin/arm64, git 2.56.1, go1.27.4, installed statusgen and desk tools v1.0.85, KUBECONFIG=/dev/null. No locally built statusgen was used. The open step ran with `--module-cache` into a new empty directory outside the home (digest sha256:7f8fa9800956). The nine check:ci rows ran in one `--network none` container on the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.85@sha256:271d9b171d01 (the house image lock's pin), linux/arm64, which reported statusgen v1.0.85, git 2.56.1 and go1.27.4. The container had a read-only root filesystem, all capabilities dropped, no-new-privileges, the host user's uid and an exec tmpfs for the container temp directory. Mounts: the home and its git directory read-only at their host paths, the bracket receipt read-only, the module cache read-only at /go/pkg/mod, a scratch HOME holding only a copy of the roster file, read-only, and one writable output directory for the witness. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly, and the build cache on the container tmpfs. Rows 8 and 11 ran on the host after the bracket closed. `git status --porcelain --ignored` on the home was empty before the open step, after the container run and after the host rows.

#### Rows 1-7, 9 and 10 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open from 16:45:34Z to 16:45:52Z (rc=0), container run with `--rows 1,2,3,4,5,6,7,9,10` from 16:46:18Z to 16:47:40Z (rc=0), host close from 16:47:47Z to 16:47:54Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`. `--credit --source b7c7b20e214d4cf5fa423ab0a590741ddccffe35` reported `credit=could-not-check` before landing, because the witness file is not yet inside a git work tree; credit is checked on the landed Evidence commit.

Tree-Digest: sha256:c269d82a105cedc28fcc6ef082a387f24a4ecb883af793c9029f6c530822d4b8
Container-Image: sha256:271d9b171d01592693dc055717f2aa22661bae2ed2e6d59d6e50ecfc0fa5943a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#6626 run=6593d04e7fc1408f21bf07e227be04467e6f66e23f333f9ccd1625bafc741056 source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=6593d04e7fc1408f21bf07e227be04467e6f66e23f333f9ccd1625bafc741056 source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 tree=sha256:c269d82a105cedc28fcc6ef082a387f24a4ecb883af793c9029f6c530822d4b8 witness=sha256:35e9fcec4b9436bdc6da2c4c2c66c768150dfec23b67a04f5c785c908e036204 opened=2026-11-16T16:45:52Z closed=2026-11-16T16:47:54Z before=receipt after=check-verifier

#### Rows 8 and 11 — host execution witness

`statusgen verifyrun --root <home> --brief <brief> --rows 8,11 --dry-run` on the host after the bracket closed, from 16:48:15Z to 16:48:22Z (rc=1, from row 8's prose cell). The lines below are its printed table, unedited. `--dry-run` was used so that the tool did not write into the home's brief. The desk lands this block.

Verification-Attestation: medici-finance/assay#6626 run=6593d04e7fc1408f21bf07e227be04467e6f66e23f333f9ccd1625bafc741056 source=b7c7b20e214d4cf5fa423ab0a590741ddccffe35 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong

#### Reading of the witness

- Rows 1-7, 9 and 10 pass in the closed container bracket at b7c7b20e214d. Each row's Command carries its own Expect checks (the named `--- PASS:` lines, the exit code 6 or not-6, the `could-not-check: assay/example-verbs inactive` line and the key it names, `configured=true`, and the absence of `inactive` and `REFUSED`), so exit 0 means every check in the row held. Rows 9 and 10 are mutation rows. Each one first passes its named test unmutated. It then applies its edit through a build overlay (so no file in the tree changes), checks that the overlay file differs, and requires the named test to FAIL under the mutation. Both rows exited 0, so both mutations were caught.
- Row 11 passes on the host at exit 0: brief 00's `deskmanifest lint` is still clean over this tree. Its Expect says it is a neighbour guard and does not prove this brief's work.
- Row 8 is `gate:human` and is not run as a check. A model cannot discharge it, so it stays could-not-check. medici-finance/assay#1261 is closed (2026-11-05T23:32:39Z), and the NOTICE behaviour it ruled for was merged in medici-finance/assay#5527 (merged_at 2026-11-15T16:13:20Z). The supplemental probe below shows that behaviour at this commit. Row 8's Command and Expect still describe the state before the ruling: they say the delivered loader refuses the whole configuration on an unknown `ASSAY_*` key, and the tree no longer does that. The amendment row 8 needs is a driver act. It is tracked on medici-finance/assay#6557, which was open, labelled needs-decision, when read on 2026-11-16. Row 8's `fail exit=2` host line is not an observed failure. verifyrun v1.0.85 still hands the prose Command cell to the shell, which exits 2. The prose-row execution class is tracked on medici-finance/assay#5575 (open).
- Supplemental host probe, no acceptance credit. A `deskreply` built from this tree was run with no arguments, from a fresh git directory, under a throwaway HOME whose roster held a valid trust surface plus one unregistered `ASSAY_` key. It exited 5 at its usage text. It printed `configured=true` and an `assay-config: NOTICE — ASSAY_EXAMPLE_UNKNOWN_KEY: unknown key in the ASSAY_ namespace — NOT applied` line, and no `REFUSED` line.


- Fail-first: no row is selected. The four brief-wide risk answers are `no`, and no Verify row's text matches `risk-bearing`, `live`, `mutating` or `end-to-end`. The class tags `+flow`, `+dereference`, `+neighbour` and `+mutation` are not in that set. No base run was owed, so none was made.

RISK-VALUE enumeration. rosterconfig.go, activation.go, exitcodes.go and deskreply's main.go are byte-identical to d3d28ba9e1f0, and every literal below was re-read at b7c7b20e214d at the line cited. Rows 9 and 10 ran and passed here, so this run's mutation results also back the first and second derivations.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map) @ tools/desk/internal/deskkit/rosterconfig.go:936-950 — the brief's facts list exactly the first eight as extension keys. The ninth has an in-code note saying it labels an audit row and grants nothing. None of the five trust keys in the facts (bless login, trusted logins, trusted bot slugs, allowed repos, human login map) is in the map. Row 10's mutation, which moves trusted logins into this map, was caught by `TestExtCatalogueAllowList`.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:994 — Task 1 requires extension validation to return a per-key result instead of aborting the load. Row 9's mutation, which adds that append, was caught by `TestRepoAliasMalformedDeactivatesOnlyItsDependents`.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:1005 — the facts say an unset or malformed trust surface refuses exactly as before. This conjunction is false whenever the bless login or the trusted logins are missing, or a trust problem is recorded.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — the facts name `assay.roster.trust` as the key every verb injects, and as the default for a verb with no owning component.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — the facts map each extension key to `assay.roster.ext.<name>`.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr)` @ tools/desk/cmd/deskreply/main.go:128 — the three-state refusal needs a code that differs from ExitRefused = 5 @ exitcodes.go:51, the whole-configuration refusal, and from 2, the shell usage-error code (row 4's Expect).
RISK-VALUE: DERIVED — inactive-refusal format string `"could-not-check: %s inactive — %s %s"` @ tools/desk/internal/deskkit/activation.go:360 — Task 3 and row 3's Expect pin a line that names the component, `inactive`, the key and the reason, in that order.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.


**VERIFY: BLOCKED** — human-action, on merged main b7c7b20e214d: rows 1-7, 9 and 10 pass in a closed container bracket (digest verdict=match) and row 11 passes on the host; no row failed. Row 8 (`gate:human`) stays could-not-check until its amendment, tracked on medici-finance/assay#6557, is recorded. The status stays `implemented`.

### Non-implementer verifier run — 2026-11-24 claude-opus-5-5 verifier at 034614a8c462 (desk tools v1.0.92; all 11 rows in one closed container bracket with a fresh module cache)

The runner did not implement this brief. This is a fresh pass at merged main 034614a8c462b094fa7ec9396c4d70f6e6595a80, with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run 84889dc3b9fc, source 034614a8c462, model claude-opus-5-5, tier strong, attestation record medici-finance/assay#7559) before any row. `deskpathguard rederive` reported 11 rows, 0 author-added, all from-base, base 034614a8c462 (rc=0). The brief is `gate: model` and its four risk answers are all `no`. Row 8 is now an executable check:ci row (the NOTICE behaviour ruled on medici-finance/assay#1261 and delivered by medici-finance/assay#5527), so every row of the table runs as a command. Every row was re-run at this commit; no earlier witness is reused. Earlier Evidence above is left as written.

Inputs changed since the 2026-11-16 witness at b7c7b20e214d: rosterconfig.go, exitcodes.go and docs/adopting-assay.md differ, so the whole table was re-run.

Envelope. Host darwin/arm64, git 2.56.1, go1.27.4, installed statusgen and desk tools v1.0.92, KUBECONFIG=/dev/null, declared verifier Git environment. No locally built statusgen was used. The open step ran with `--module-cache` into a new empty directory outside the home (digest sha256:7f8fa9800956). All 11 rows ran in one `--network none` container on the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.92@sha256:d3d958719dea, linux/arm64, which reports statusgen v1.0.92, git 2.56.1 and go1.27.4. The container had a read-only root filesystem and an exec tmpfs for its temp directory, HOME and build cache. Mounts: the home read-only, the bracket receipt read-only, the module cache read-only at /go/pkg/mod, and one writable output directory for the witness, all outside the home. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly. `git status --porcelain --ignored` on the home was empty after the bracket closed.

#### Rows 1-11 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open from 16:36:22Z to 16:36:39Z (rc=0), container run over the full table from 16:36:58Z to 16:37:52Z (rc=0, 11 pass), host close at 16:38:01Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:0d2fc44c1c8d265eb7dca088c90ea5f3c8585cc0ebd893ea66e55cd0a81eb622
Container-Image: sha256:d3d958719dea47fc611e096612c1478bcc07376b7f9783f92433ac8faeeee380
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7559 run=84889dc3b9fc58b718507da09ecfbf82cb6ef24f492800c1fe445c92587748fa source=034614a8c462b094fa7ec9396c4d70f6e6595a80 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=84889dc3b9fc58b718507da09ecfbf82cb6ef24f492800c1fe445c92587748fa source=034614a8c462b094fa7ec9396c4d70f6e6595a80 tree=sha256:0d2fc44c1c8d265eb7dca088c90ea5f3c8585cc0ebd893ea66e55cd0a81eb622 witness=sha256:f5d33dadc67f638442ef1087c335a2d426ee89a7f20605ceda5991a10e494c61 opened=2026-11-24T16:36:39Z closed=2026-11-24T16:38:01Z before=receipt after=check-verifier

#### Reading of the witness

- All 11 rows pass in the closed container bracket at 034614a8c462. Each row's Command carries its own Expect checks (the named `--- PASS:` lines, the exit code 6 or not-6, the `could-not-check: assay/example-verbs inactive` line and the key it names, `configured=true`, the NOTICE line, and the absence of `inactive` and `REFUSED`), so exit 0 means every check in the row held.
- Rows 9 and 10 are mutation rows. Each first passes its named test unmutated, then applies its edit through a build overlay (no file in the tree changes), checks that the overlay file differs, and requires the named test to FAIL under the mutation. Both exited 0, so both mutations were caught.
- Rows 7 and 11 are neighbour guards; their Expect says they do not prove this brief's work.
- The delivery is commit 743195b970b6 (medici-finance/assay#957), parent 5485a1772dc8; row 8's NOTICE behaviour came later through medici-finance/assay#5527.
- Fail-first: no row is selected. The four brief-wide risk answers are `no`, and no Verify row's text matches `risk-bearing`, `live`, `mutating` or `end-to-end`. No base run was owed, so none was made.

Supplemental host observations, no acceptance credit, made on 2026-11-24 by this verifier session on the darwin/arm64 host (no network sandbox) from a host build of this tree. They print the key lines the witness digests do not carry, and discharge no row:

- Rows 1-3 and 10, go test -v over their four test prefixes in tools/desk internal/deskkit: `--- PASS:` for TestComputeActivation_ExtensionKeyInvalidDeactivatesOnlyDependents, TestComputeActivation_ExtensionKeyUnsetOrOKResolves, TestRepoAliasMalformedDeactivatesOnlyItsDependents, TestVerbActivationRefusal_ExtensionKeyInvalid, TestVerbActivationRefusal_ActiveWhenExtensionKeyValid, TestVerbActivationRefusal_TrustUnsetRefuses and TestExtCatalogueAllowList; package ok.
- Row 4 roster and component, built `deskreply`: exit 6; `configured=true`; `could-not-check: assay/example-verbs inactive — assay.roster.ext.repo-aliases ASSAY_REPO_ALIASES: entry "not=a=valid=shape" has no ':' separating short label from product ...`.
- Row 5 and row 7 rosters: exit 5 at the usage text for both; `configured=true`; no `inactive` line and no `REFUSED` line.
- Row 6 roster (trust surface unset): exit 6; `configured=false`; `could-not-check: assay/example-verbs inactive — assay.roster.trust unset or malformed`.
- Row 8 roster (one unregistered key): exit 5 at the usage text; `configured=true`; `assay-config: NOTICE — ASSAY_EXAMPLE_UNKNOWN_KEY: unknown key in the ASSAY_ namespace — NOT applied ...`; no `REFUSED` line.

RISK-VALUE enumeration over the delivery 743195b970b6 and the brief's Deliverables, every literal re-read at 034614a8c462 at the line cited. Rows 9 and 10 ran and passed here, so this run's mutation results also back the first and second derivations.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map) @ tools/desk/internal/deskkit/rosterconfig.go:942-956 — the brief's facts list exactly the first eight as extension keys. The ninth labels a forensic audit row and authorises nothing (in-code note, and docs/adopting-assay.md lists it with the adopter-extension surfaces). None of the trust keys (bless login, trusted logins, trusted bot slugs, allowed repos, human login map, run credentials) is in the map. Row 10's mutation, which moves trusted logins into this map, was caught by `TestExtCatalogueAllowList`.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:1000 — Task 1 requires extension validation to return a per-key result instead of aborting the load. Row 9's mutation, which adds that append, was caught by `TestRepoAliasMalformedDeactivatesOnlyItsDependents`.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:1011 — the facts say an unset or malformed trust surface refuses exactly as before. This conjunction is false whenever the bless login or the trusted logins are missing, or a trust problem is recorded; row 6 observed that refusal end to end.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — the facts name `assay.roster.trust` as the key every verb injects, and as the default for a verb with no owning component.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — the facts map each extension key to `assay.roster.ext.<name>`.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr)` @ tools/desk/cmd/deskreply/main.go:128 — the three-state refusal needs a code that differs from ExitRefused = 5 @ exitcodes.go:51, the whole-configuration refusal, and from 2, the shell usage-error code (row 4's Expect).
RISK-VALUE: DERIVED — inactive-refusal format string `"could-not-check: %s inactive — %s %s"` @ tools/desk/internal/deskkit/activation.go:360 — Task 3 and row 3's Expect pin a line that names the component, `inactive`, the key and the reason, in that order.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.

**VERIFY: PASS** — 11/11 rows pass on merged main 034614a8c462 in one closed container-netns bracket (digest verdict=match); no row failed and none was left out.

### Non-implementer verifier run — 2026-11-25 claude-opus-5-5 verifier at b03d8dace34d (desk tools v1.0.94; all 11 rows in one closed container bracket with a fresh module cache)

The runner did not implement this brief. This is a fresh pass at merged main b03d8dace34d491cf14b46e9d9d96243a7a3b752, with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run add29c968833, source b03d8dace34d, model claude-opus-5-5, tier strong, attestation record medici-finance/assay#7653) before any row. `deskpathguard rederive` reported 11 rows, 0 author-added, all from-base, base b03d8dace34d (rc=0). The brief is `gate: model` and its four risk answers are all `no`. Every row was re-run at this commit; no earlier witness is reused. Earlier Evidence above is left as written.

Inputs changed since the 2026-11-24 witness at 034614a8c462: rosterconfig.go (a new trust key, ASSAY_VERIFIER_PREMERGE_REPOS, parsed into the whole-roster problems and kept out of the extension catalogue), extcatalogue_test.go (that key added to the trust keys that must never be extension keys) and docs/adopting-assay.md (one roster paragraph for that key) differ, so the whole table was re-run.

Envelope. Host darwin/arm64, git 2.56.1, go1.27.4, installed statusgen and desk tools v1.0.94, KUBECONFIG=/dev/null, declared verifier Git environment. No locally built statusgen was used. The open step ran with `--module-cache` into a new empty directory outside the home (digest sha256:7f8fa9800956). All 11 rows ran in one `--network none` container on the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.94@sha256:79e23ec185b1, linux/arm64, which reports statusgen v1.0.94, git 2.56.1 and go1.27.4. The container had a read-only root filesystem and exec tmpfs mounts for its temp directory, HOME and build cache. Mounts: the home read-only, the bracket receipt read-only, the module cache read-only at /go/pkg/mod, and one writable output directory for the witness, all outside the home. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly. `git status --porcelain --ignored` on the home was empty after the bracket closed.

#### Rows 1-11 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open from 02:10:05Z to 02:10:19Z (rc=0), container run over the full table from 02:10:41Z to 02:12:03Z (rc=0, 11 pass), host close at 02:12:13Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:007edb0104afa72e62bfc880083c700fecec91a78f95c845b3652ce5953c6cae
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7653 run=add29c968833347ed46276a5b4d2bc854f42eb88a35252d945ddc921ae780b8e source=b03d8dace34d491cf14b46e9d9d96243a7a3b752 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=add29c968833347ed46276a5b4d2bc854f42eb88a35252d945ddc921ae780b8e source=b03d8dace34d491cf14b46e9d9d96243a7a3b752 tree=sha256:007edb0104afa72e62bfc880083c700fecec91a78f95c845b3652ce5953c6cae witness=sha256:edf0c0f4cd33c8d7c2faa9dc01b6fa4bef916314c650da68dab0720ff8629912 opened=2026-11-25T02:10:19Z closed=2026-11-25T02:12:13Z before=receipt after=check-verifier

#### Reading of the witness

- All 11 rows pass in the closed container bracket at b03d8dace34d. Each row's Command carries its own Expect checks (the named `--- PASS:` lines, the exit code 6 or not-6, the `could-not-check: assay/example-verbs inactive` line and the key it names, `configured=true`, the NOTICE line, and the absence of `inactive` and `REFUSED`), so exit 0 means every check in the row held.
- Rows 9 and 10 are mutation rows. Each first passes its named test unmutated, then applies its edit through a build overlay (no file in the tree changes), checks that the overlay file differs, and requires the named test to FAIL under the mutation. Both exited 0, so both mutations were caught.
- Rows 7 and 11 are neighbour guards; their Expect says they do not prove this brief's work.
- Row 8 pins the NOTICE behaviour ruled on medici-finance/assay#1261 (closed) and delivered by medici-finance/assay#5527 (merged 2026-11-15); it ran as a command and passed.
- The delivery is commit 743195b970b6 (medici-finance/assay#957), parent 5485a1772dc8.
- Fail-first: no row is selected. The four brief-wide risk answers are `no`, and no Verify row's text matches `risk-bearing`, `live`, `mutating` or `end-to-end` as a word. No base run was owed, so none was made.

Supplemental host observations, no acceptance credit, made on 2026-11-25 by this verifier session on the darwin/arm64 host (no network sandbox) from a host build of this tree. They print the key lines the witness digests do not carry, and discharge no row:

- Rows 1-3 and 10, go test -v over their four test prefixes in tools/desk internal/deskkit: `--- PASS:` for TestComputeActivation_ExtensionKeyInvalidDeactivatesOnlyDependents, TestComputeActivation_ExtensionKeyUnsetOrOKResolves, TestRepoAliasMalformedDeactivatesOnlyItsDependents, TestVerbActivationRefusal_ExtensionKeyInvalid, TestVerbActivationRefusal_ActiveWhenExtensionKeyValid, TestVerbActivationRefusal_TrustUnsetRefuses and TestExtCatalogueAllowList; package ok.
- Row 4 roster and component, built `deskreply`: exit 6; `configured=true`; `could-not-check: assay/example-verbs inactive — assay.roster.ext.repo-aliases ASSAY_REPO_ALIASES: entry "not=a=valid=shape" has no ':' separating short label from product ...`.
- Row 5 and row 7 rosters: exit 5 at the usage text for both; `configured=true`; no `inactive` line and no `REFUSED` line.
- Row 6 roster (trust surface unset): exit 6; `configured=false`; `could-not-check: assay/example-verbs inactive — assay.roster.trust unset or malformed`.
- Row 8 roster (one unregistered key): exit 5 at the usage text; `configured=true`; `assay-config: NOTICE — ASSAY_EXAMPLE_UNKNOWN_KEY: unknown key in the ASSAY_ namespace — NOT applied ...`; no `REFUSED` line.

RISK-VALUE enumeration over the delivery 743195b970b6, the brief's Deliverables, and the changes to those same files since the 2026-11-24 run, every literal re-read at b03d8dace34d at the line cited. Rows 9 and 10 ran and passed here, so this run's mutation results also back the first and second derivations.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map) @ tools/desk/internal/deskkit/rosterconfig.go:959-974 — the brief's facts list exactly the first eight as extension keys. The ninth labels a forensic audit row and authorises nothing (in-code note, and docs/adopting-assay.md lists it with the adopter-extension surfaces). None of the trust keys (bless login, trusted logins, trusted bot slugs, allowed repos, human login map, run credentials, and the new verifier pre-merge repos key) is in the map. Row 10's mutation, which moves trusted logins into this map, was caught by `TestExtCatalogueAllowList`.
RISK-VALUE: DERIVED — EnvVerifierPremergeRepos = `"ASSAY_VERIFIER_PREMERGE_REPOS"` @ tools/desk/internal/deskkit/rosterconfig.go:494, parsed with the whole-roster `bad` sink @ tools/desk/internal/deskkit/rosterconfig.go:1818 — the facts require the trust surface to stay fail-closed, and the brief's ground rules say an ambiguous key is treated as trust. This key widens what code runs with a credential, so classing it trust (a malformed value refuses the whole roster) and absent from extKeyNames is the fail-closed side; it is listed in the test's trust keys that must never be extension keys.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:1017 — Task 1 requires extension validation to return a per-key result instead of aborting the load. Row 9's mutation, which adds that append, was caught by `TestRepoAliasMalformedDeactivatesOnlyItsDependents`.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:1028 — the facts say an unset or malformed trust surface refuses exactly as before. This conjunction is false whenever the bless login or the trusted logins are missing, or a trust problem is recorded; row 6 observed that refusal end to end.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — the facts name `assay.roster.trust` as the key every verb injects, and as the default for a verb with no owning component.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — the facts map each extension key to `assay.roster.ext.<name>`.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr)` @ tools/desk/cmd/deskreply/main.go:128 — the three-state refusal needs a code that differs from ExitRefused = 5 @ exitcodes.go:51, the whole-configuration refusal, and from 2, the shell usage-error code (row 4's Expect).
RISK-VALUE: DERIVED — inactive-refusal format string `"could-not-check: %s inactive — %s %s"` @ tools/desk/internal/deskkit/activation.go:360 — Task 3 and row 3's Expect pin a line that names the component, `inactive`, the key and the reason, in that order.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.

**VERIFY: PASS** — 11/11 rows pass on merged main b03d8dace34d in one closed container-netns bracket (digest verdict=match); no row failed and none was left out.

### Non-implementer verifier run — 2026-11-25 claude-opus-5-5 verifier at 77ff0f2222a2 (desk tools v1.0.94; all 11 rows in one closed container bracket with a fresh module cache)

The runner did not implement this brief. This is a fresh pass at merged main 77ff0f2222a28df926c38ad30fea4a368173712e, with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run 588cdc2e3bc6, source 77ff0f2222a2, model claude-opus-5-5, tier strong, attestation record medici-finance/assay#7669) before any row. `deskpathguard rederive` reported 11 rows, 0 author-added, all from-base, base 77ff0f2222a2 (rc=0). The brief is `gate: model` and its four risk answers are all `no`. Every row was re-run at this commit; no earlier witness is reused. Earlier Evidence above is left as written.

Inputs since the earlier 2026-11-25 witness at b03d8dace34d: no file under tools/desk, docs/adopting-assay.md or images/verify-runner changed. The commits between the two sources touch statusgen, tools/harnessgen, tools/harnesslint, tools/plugindrift, tools/skillslint, plugins, changelog and other streams' docs, plus this brief's own Evidence. The whole table was re-run anyway, because this is a new dispatch at a new source.

Envelope. Host darwin/arm64, git 2.56.1, go1.27.4, installed statusgen and desk tools v1.0.94, KUBECONFIG=/dev/null, declared verifier Git environment. No locally built statusgen was used. The open step ran with `--module-cache` into a new empty directory outside the home (digest sha256:7f8fa9800956). All 11 rows ran in one `--network none` container on the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.94@sha256:79e23ec185b1, linux/arm64, which reports statusgen v1.0.94, git 2.56.1 and go1.27.4. The container had a read-only root filesystem and exec tmpfs mounts for its temp directory, HOME and build cache. Mounts: the home read-only, the bracket receipt read-only, the module cache read-only at /go/pkg/mod, and one writable output directory for the witness, all outside the home. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly. `git status --porcelain --ignored` on the home was empty before the bracket closed.

#### Rows 1-11 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open from 03:36:06Z to 03:36:27Z (rc=0), container run over the full table from 03:36:54Z to 03:37:56Z (rc=0, 11 pass), host close at 03:38:09Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6
Container-Image: sha256:79e23ec185b1d5afe40cd92a25d9f7b18fd824f5678bf6c945443753ee6f509a
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#7669 run=588cdc2e3bc6978c88c63779b82a0d600247ba19fc13ddbb01e74bc1597941d1 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=588cdc2e3bc6978c88c63779b82a0d600247ba19fc13ddbb01e74bc1597941d1 source=77ff0f2222a28df926c38ad30fea4a368173712e tree=sha256:9f9dc8e41b551f84bcb466458b62ba7a4d70436974ad0e17cc8ba433bcd1ccc6 witness=sha256:698772e526daee9ce9827c632ed29e72df7583024c70f9a54cf0354a82104738 opened=2026-11-25T03:36:27Z closed=2026-11-25T03:38:09Z before=receipt after=check-verifier

#### Reading of the witness

- All 11 rows pass in the closed container bracket at 77ff0f2222a2. Each row's Command carries its own Expect checks (the named `--- PASS:` lines, the exit code 6 or not-6, the `could-not-check: assay/example-verbs inactive` line and the key it names, `configured=true`, the NOTICE line, and the absence of `inactive` and `REFUSED`), so exit 0 means every check in the row held. The Output digest sha256:e3b0c44298fc is the digest of empty output: each row sends its own output to a temp file and prints nothing.
- Rows 9 and 10 are mutation rows. Each first passes its named test unmutated, then applies its edit through a build overlay (no file in the tree changes), checks that the overlay file differs, and requires the named test to FAIL under the mutation. Both exited 0, so both mutations were caught.
- Rows 7 and 11 are neighbour guards; their Expect says they do not prove this brief's work.
- Row 8 pins the NOTICE behaviour ruled on medici-finance/assay#1261 and delivered by medici-finance/assay#5527; it ran as a command and passed.
- The delivery is commit 743195b970b6 (medici-finance/assay#957), parent 5485a1772dc8.
- Fail-first: no row is selected. The four brief-wide risk answers are `no`, and no Verify row's text matches `risk-bearing`, `live`, `mutating` or `end-to-end` as a word. No base run was owed, so none was made.
- No supplemental host run was made this pass.

RISK-VALUE enumeration over the delivery 743195b970b6, the brief's Deliverables, and the later changes to those same files, every literal re-read at 77ff0f2222a2 at the line cited. No file under tools/desk changed since the earlier 2026-11-25 run, so the lines are unchanged. Rows 9 and 10 ran and passed here, so this run's mutation results also back the first and third derivations.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map) @ tools/desk/internal/deskkit/rosterconfig.go:959-973 — the brief's facts list exactly the first eight as extension keys. The ninth labels a forensic audit row and authorises nothing (in-code note). None of the trust keys (bless login, trusted logins, trusted bot slugs, allowed repos, human login map, run credentials, verifier pre-merge repos) is in the map. Row 10's mutation, which moves trusted logins into this map, was caught by `TestExtCatalogueAllowList`.
RISK-VALUE: DERIVED — EnvVerifierPremergeRepos = `"ASSAY_VERIFIER_PREMERGE_REPOS"` @ tools/desk/internal/deskkit/rosterconfig.go:494, parsed with the whole-roster `bad` sink @ tools/desk/internal/deskkit/rosterconfig.go:1818 — the facts require the trust surface to stay fail-closed, and the ground rules say an ambiguous key is treated as trust. This key widens what code runs with a credential, so classing it trust (a malformed value refuses the whole roster) and keeping it out of extKeyNames is the fail-closed side.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:1017 — Task 1 requires extension validation to return a per-key result instead of aborting the load. Row 9's mutation, which adds that append, was caught by `TestRepoAliasMalformedDeactivatesOnlyItsDependents`.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:1028 — the facts say an unset or malformed trust surface refuses exactly as before. This conjunction is false whenever the bless login or the trusted logins are missing, or a trust problem is recorded; row 6 observed that refusal end to end.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — the facts name `assay.roster.trust` as the key every verb injects, and as the default for a verb with no owning component.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — the facts map each extension key to `assay.roster.ext.<name>`.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr)` @ tools/desk/cmd/deskreply/main.go:128 — the three-state refusal needs a code that differs from ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51, the whole-configuration refusal, and from 2, the shell usage-error code (row 4's Expect).
RISK-VALUE: DERIVED — inactive-refusal format string `"could-not-check: %s inactive — %s %s"` @ tools/desk/internal/deskkit/activation.go:360 — Task 3 and row 3's Expect pin a line that names the component, `inactive`, the key and the reason, in that order.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.

**VERIFY: PASS** — 11/11 rows pass on merged main 77ff0f2222a2 in one closed container-netns bracket (digest verdict=match); no row failed and none was left out.

### Non-implementer verifier run — 2026-12-04 claude-opus-5-5 verifier at 76a42880d740 (desk tools v1.0.98; all 11 rows in one closed container bracket with a fresh module cache and fail-first history)

The runner did not implement this brief. This is a fresh pass at merged main 76a42880d7402753e595157fde2d17fc79b3b292, with the home detached at that commit. `deskdispatch --check-verifier` admitted the run (rc=0, run d38a27120a6a, source 76a42880d740, model claude-opus-5-5, tier strong, attestation record medici-finance/assay#8419) before any row. `deskpathguard rederive` reported 11 rows, 0 author-added, all from-base, base 76a42880d740 (rc=0). The brief is `gate: model` and its four risk answers are all `no`. Every row was re-run at this commit; no earlier witness is reused. Earlier Evidence above is left as written.

Inputs since the last 2026-11-25 witness at 77ff0f2222a2: the roster loader file under tools/desk/internal/deskkit changed in one way. Reading the roster config file now first proves the cell's own config home and refuses the whole roster when that check fails, and the refusal detail is masked through the shared echo helper. Neither change touches the extension-key catalogue, the per-key result or the activation path. docs/adopting-assay.md changed outside its trust and extension wording, and the verify-runner image files changed with the v1.0.98 release. The whole table was re-run anyway, because this is a new dispatch at a new source.

Envelope. Host darwin/arm64, git 2.56.1, go1.27.4, installed statusgen and desk tools v1.0.98, KUBECONFIG=/dev/null, declared verifier Git environment. No locally built statusgen was used. The open step ran with `--module-cache` into a new empty directory outside the home (digest sha256:7f8fa9800956) and with `--history-out` into a new history pack outside the home, for the fail-first baseline. All 11 rows ran in one `--network none` container on the release-pinned runner image ghcr.io/medici-finance/verify-runner:v1.0.98@sha256:0355cf391177 (its reference matched the v1.0.98 release checksum list), linux/arm64, as the host user 501:20 that the open step printed. The container had a read-only root filesystem and exec tmpfs mounts for its temp directory, HOME and build cache. Mounts: the home read-only, the bracket receipt and history pack read-only, the module cache read-only at /go/pkg/mod, and one writable output directory for the witness, all outside the home. GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly. `git status --porcelain --ignored` on the home was empty before the bracket closed.

#### Rows 1-11 — container execution witness (closed bracket)

These are the closed witness file's bytes as the three bracket steps wrote them, unedited. Host open from 23:47:23Z to 23:55:58Z with the bracket opened at 23:47:57Z (rc=0; the history export took most of that window), container run over the full table with `--fail-first --delivering-commit 743195b970b6` from 23:56:25Z to 23:58:23Z (rc=0, 11 pass), host close at 23:58:34Z (rc=0). `statusgen verifyrun --bracket-digest` on the closed file reported `verdict=match` with `span-lines=tree-digest:1,container-image:1,attestation:1`.

Tree-Digest: sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a
Container-Image: sha256:0355cf391177868757f3fbc408ff97e6e52af8329d53b5f0e2efa6c40becd503
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8419 run=d38a27120a6a97b0b28c8400af504fac4ca37ca19c5996a73711185afd6ee133 source=76a42880d7402753e595157fde2d17fc79b3b292 brief=docs/streams/composability/brief-01-reactive-activation.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=d38a27120a6a97b0b28c8400af504fac4ca37ca19c5996a73711185afd6ee133 source=76a42880d7402753e595157fde2d17fc79b3b292 tree=sha256:887e5bb3632bfb4e748c75a116d9350f1772a9d2d26e9b72e1f6e2c638433e3a witness=sha256:7bdaa48718c5e6c7c74eedcf28f568156c92dda9c3c3235e3d2eec477ee3cfd5 opened=2026-12-04T23:47:57Z closed=2026-12-04T23:58:34Z before=receipt after=check-verifier

Ran by: non-implementer verifier on merged main

#### Reading of the witness

- All 11 rows pass in the closed container bracket at 76a42880d740. Each row's Command carries its own Expect checks (the named `--- PASS:` lines, the exit code 6 or not-6, the `could-not-check: assay/example-verbs inactive` line and the key it names, `configured=true`, the NOTICE line, and the absence of `inactive` and `REFUSED`), so exit 0 means every check in the row held. The Output digest sha256:e3b0c44298fc is the digest of empty output: each row sends its own output to a temp file and prints nothing.
- Rows 9 and 10 are mutation rows. Each first passes its named test unmutated, then applies its edit through a build overlay (no file in the tree changes), checks that the overlay file differs, and requires the named test to FAIL under the mutation. Both exited 0, so both mutations were caught.
- Rows 7 and 11 are neighbour guards; their Expect says they do not prove this brief's work.
- Row 8 pins the NOTICE behaviour ruled on medici-finance/assay#1261 and delivered by medici-finance/assay#5527; it ran as a command and passed.
- The delivery is commit 743195b970b6 (medici-finance/assay#957), a single-parent merge whose parent is 5485a1772dc8.
- Fail-first: the container run took `--fail-first --delivering-commit 743195b970b6` with the history pack. The runner printed `no risk-bearing row in this table; every row is recorded not-selected at base`, and every Base cell reads `base=- not-selected`. The four brief-wide risk answers are `no`, and no Verify row's text matches `risk-bearing`, `live`, `mutating` or `end-to-end` as a word, so no base result exists for any row: base is unproven here, not red and not green. The rows' own Expect cells state that rows 1 to 6, 9 and 10 are red before delivery; this run did not observe that.
- No supplemental host run was made this pass.

RISK-VALUE enumeration over the delivery 743195b970b6, the brief's Deliverables, and the later changes to those same files, every literal re-read at 76a42880d740 at the line cited. The one change since 77ff0f2222a2 in these files (the cell config-home refusal in the roster reader) adds a whole-roster refusal on the trust side and no new extension literal. Rows 9 and 10 ran and passed here, so this run's mutation results also back the first and third derivations.

RISK-VALUE: DERIVED — extKeyNames = 9 entries (risk-callout, writeguard-callout, repo-aliases, release-repo, scan-repos, repo-forges, channel-drift-target, home-repo, os-user-login-map) @ tools/desk/internal/deskkit/rosterconfig.go:960-974 — the brief's facts list exactly the first eight as extension keys. The ninth labels a forensic audit row and authorises nothing (in-code note). None of the trust keys (bless login, trusted logins, trusted bot slugs, allowed repos, human login map, run credentials, verifier pre-merge repos) is in the map. Row 10's mutation, which moves trusted logins into this map, was caught by `TestExtCatalogueAllowList`.
RISK-VALUE: DERIVED — EnvVerifierPremergeRepos = `"ASSAY_VERIFIER_PREMERGE_REPOS"` @ tools/desk/internal/deskkit/rosterconfig.go:495, parsed with the whole-roster `bad` sink @ tools/desk/internal/deskkit/rosterconfig.go:1831 — the facts require the trust surface to stay fail-closed, and the ground rules say an ambiguous key is treated as trust. This key widens what code runs with a credential, so classing it trust (a malformed value refuses the whole roster) and keeping it out of extKeyNames is the fail-closed side.
RISK-VALUE: DERIVED — recordExt = `cfg.Ext[name] = ExtKeyResult{Status: ExtInvalid, Reason: acc.reason}` with no append to Problems @ tools/desk/internal/deskkit/rosterconfig.go:1018 — Task 1 requires extension validation to return a per-key result instead of aborting the load. Row 9's mutation, which adds that append, was caught by `TestRepoAliasMalformedDeactivatesOnlyItsDependents`.
RISK-VALUE: DERIVED — Configured() = `len(c.Problems) == 0 && c.Bless.Login != "" && len(c.Logins) > 0` @ tools/desk/internal/deskkit/rosterconfig.go:1029 — the facts say an unset or malformed trust surface refuses exactly as before. This conjunction is false whenever the bless login or the trusted logins are missing, or a trust problem is recorded; row 6 observed that refusal end to end.
RISK-VALUE: DERIVED — trust gate key = `"assay.roster.trust"` @ tools/desk/internal/deskkit/activation.go:254 — the facts name `assay.roster.trust` as the key every verb injects, and as the default for a verb with no owning component.
RISK-VALUE: DERIVED — extension prefix = `"assay.roster.ext."` @ tools/desk/internal/deskkit/activation.go:260 — the facts map each extension key to `assay.roster.ext.<name>`.
RISK-VALUE: DERIVED — ExitUnverifiable = 6 @ tools/desk/internal/deskkit/exitcodes.go:55, bound by `if !deskkit.CheckVerbActivation(os.Stderr)` @ tools/desk/cmd/deskreply/main.go:128 — the three-state refusal needs a code that differs from ExitRefused = 5 @ tools/desk/internal/deskkit/exitcodes.go:51, the whole-configuration refusal, and from 2, the shell usage-error code (row 4's Expect).
RISK-VALUE: DERIVED — inactive-refusal format string `"could-not-check: %s inactive — %s %s"` @ tools/desk/internal/deskkit/activation.go:360 — Task 3 and row 3's Expect pin a line that names the component, `inactive`, the key and the reason, in that order.
RISK-VALUE: N/A — irreversibility — every value above is code, reversible by an edit and a redeploy; the frontmatter risk answers are all `no`.

**VERIFY: PASS** — 11/11 rows pass on merged main 76a42880d740 in one closed container-netns bracket (digest verdict=match); no row failed and none was left out.

## Review

gate: model — pending.
