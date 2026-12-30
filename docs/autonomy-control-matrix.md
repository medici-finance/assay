# Autonomy and human-gate control matrix

Assay's headline rule is that a human merges product code. A few automated paths in this
repository write to a default branch, request a merge, flip a lifecycle status, start
sessions, or call a model directly. This page lists each of them in one place, with its
shipped default and the setting an auditor can inspect to confirm that default still holds.

Every code reference below is a permalink at commit
[`4bb62922`](https://github.com/medici-finance/assay/tree/4bb62922718c22c3b47333043f1c4115f1de8113),
the commit this page was checked against. A later commit can move a line or change a
default. Re-read the cited file at the commit you are auditing before relying on a row.

## What "default" means here

Two different things ship from this repository, and a surface can differ between them:

- **This repository's own CI.** The workflows under `.github/workflows/` run on this
  repository. Some surfaces below are live here.
- **What an adopter receives.** `statusgen init` scaffolds one workflow file,
  `.github/workflows/assay-statusgen.yml` ([init.go L105][init-tmpl]). The desk tools
  ship as binaries whose risky verbs are gated on configuration the adopter must add.

The matrix gives both where they differ.

## The operator's answer

What may be **merged** without a person is one setting, the repository variable
`AUTOMERGE_CATEGORIES`. The shipped default is **nothing**, and so is an answer that is missing,
unknown or unreadable. [What may be merged without you?](what-merges-without-you.md) has the choices,
the definition of "low-risk", how to change the answer, and which surface follows it already.

## The matrix

| Surface | What it can do without a per-act human | Shipped default | What an auditor checks |
|---|---|---|---|
| **Evidence auto-merge** (`.github/workflows/evidence-automerge.yml`, `tools/evidence-automerge/`) | **Merges to `main`.** A scheduled poll ([L44][ea-cron]) finds open, non-draft PRs authored by the verifier App ([L190][ea-author]) whose every changed file is under `docs/streams/` ([L249][ea-scope]), with `STATUS.md` and `docs/streams/FINDINGS.md` excluded. It requests GitHub auto-merge with merge method `MERGE` ([L358][ea-request]); for a PR already in clean state it calls the merge helper with the workflow token ([L389][ea-complete]). At the pinned commit that call could merge. Now the helper first needs the roster of the Apps and the operator's answer, and gets neither there, so that call merges nothing and ends green. Branch protection still applies: the required approving review (the reviewer App) and required checks must pass at the head GitHub merges. The poll takes only a PR already marked ready, but that flip happens once and is not a per-merge gate. The auto-merge request is armed once and persists across later pushes; it is not re-gated per head. A head pushed after the request is armed can therefore merge on the reviewer App's approval at that head without a security verdict at it. The author and `docs/streams/` checks above also run only when the request is armed: an armed request is not re-gated on the paths of a later push, so the scope holds at arming, not at merge. At the pinned commit only the workflow-token path for a PR that is already clean checked both review lanes ([merge_clean.py L128–L182][ea-lanes]) and the `docs/streams/` scope at the head it merges ([L288–L301][ea-clean-scope]). This gap is open: #1625. A staged replacement (`ci/staged-workflows/evidence-automerge.yml`, not live until a maintainer promotes it) arms no request: an App without ruleset bypass merges only the exact head whose scope, review lanes and checks were read right before; of Evidence only pull requests that add [records of checks](what-merges-without-you.md#what-a-record-of-a-check-is) and do nothing else, and the same path can take the release App's version PRs. It merges only the kinds that the operator's answer names, read again right before each merge; by default none. No human acts on each merge. | **Live in this repository** (the workflow is on `main`). **Not switched on for adopters:** `statusgen init` scaffolds only `assay-statusgen.yml` ([init.go L105][init-tmpl]). An operator can copy a workflow for their own Apps, for records of checks alone ([how](what-merges-without-you.md#the-lane-in-your-repository)). | Whether `.github/workflows/evidence-automerge.yml` exists and is enabled; the repository's "Allow auto-merge" setting; the secrets of the `board-writer` environment the job uses ([L128][ea-env]). Deleting or disabling the workflow file revokes the lane. For the staged replacement and an adopter's copy: the variables `AUTOMERGE_CATEGORIES` and `ASSAY_TRUSTED_BOT_SLUGS`, and the value of the first that each round prints. |
| **Verifier Evidence landing** (`deskevidence`) | **Commits straight to `main` as the verifier App**, with no PR. A Contents-API commit lands on the remote branch as soon as the call returns ([main.go L16–L26][de-doc]). It writes Evidence rows, verify-outcome records, stream-index rows and, with `--flip-verified`, the `implemented → verified` transition together with its PASS record ([deskevidence.go L297][de-flip]). The tool refuses any target outside `docs/streams/` ([L554–L556][de-scope]) and refuses `STATUS.md` on every branch ([L419–L422][de-status]). Those refusals are advisory: they run inside the `deskevidence` binary and do not limit what the verifier App's credential can write. The control on that identity is the default-branch ruleset and the App's repository permissions (last column). | **Refused on `main`/`master` unless `VERIFIER_MAIN_OK` is exactly `1`** ([deskevidence.go L277–L283][de-main]), and only for a repository in the compiled-in desk-tools set ([L261–L263][de-repo]). The shipped verify-desk procedure names this as its one standing exception to branch + draft PR and tells the verifier to set `VERIFIER_MAIN_OK=1` ([SKILL.md L901–L911][de-skill]); the desk-tools README notes it is set routinely in that window ([README.md L5449–L5451][de-readme]). Where `main` requires a pull request, the forge refuses the App's direct commit and Evidence lands by branch and draft PR instead ([SKILL.md L952–L960][de-pr]); that PR is what the Evidence auto-merge row covers. **This repository** is that case: `main` requires a pull request and the board-writer App is the only bypass actor ([verify-gate-close.yml L13–L17][vg-bypass]). A second sink that pushes Evidence and the flip to `main`, `verifyloop`'s git sink, is inert at this commit: the default is a dry-run emitter ([durable.go L15–L20][vl-dry]) and `newGitDurable` ([L71][vl-git]) has no non-test caller. | Whether the verifier App can commit to `main`: the default-branch ruleset's pull-request requirement and its `bypass_actors`, and the verifier App's repository permissions. These are the binding control; the tool's own refusals and `VERIFIER_MAIN_OK` are advisory, client-side settings. The verify desk's environment for `VERIFIER_MAIN_OK`. Commits on `main` authored by the verifier App. |
| **Auto-approve lane** (`deskautolane`) | Would let the reviewer App merge PRs in operator-opted-in areas. | **Closed and inert.** (1) With the four `ASSAY_AUTOAPPROVE_*` roster keys absent ([rosterconfig.go L543–L546][al-keys]), every verb refuses at condition `config` ([lane.go L221][al-closed]). (2) Every write needs R-8's Sign-off line, which is empty ([rulings.md L36][al-r8]). (3) `merge` without `--dry-run` refuses at `merge-write` even when every condition holds; this release has no merge mutation ([lane.go L677][al-nowrite]). | The roster config for `ASSAY_AUTOAPPROVE_AREAS`, `_EJECT_LINE`, `_FPY_FLOOR`, `_DAILY_CAP` and `_SIGNOFF_THREAD` ([L556][al-thread]); the R-8 `**Sign-off:**` line in `docs/streams/issue-flow/rulings.md`; `deskautolane check`, which writes nothing. |
| **Merge-currency fix** (`deskmerge merge`) | Merges `main` **into** a PR branch. It never merges into or pushes to a default branch ([main.go L46][dm-boundary]). | **Inert.** The write is gated on R-5's Sign-off in `docs/streams/issue-flow/rulings.md` ([authority.go L27][dm-path], [L32][dm-id]). That register has no R-5 section at this commit, and the sign-off reader grants nothing when the section is missing ([signoff.go L176–L182][so-missing]). | An R-5 section and its `**Sign-off:**` line in `docs/streams/issue-flow/rulings.md`. |
| **Board regeneration push** (`STATUS.md`, board-writer) | **Pushes generated files straight to `main`**, not through a PR. This writes the board; it does not merge anyone's change. | **This repository:** the `regen` job pushes `STATUS.md` and the status history `docs/streams/.history.jsonl` as the board-writer App ([assay-statusgen.yml L288–L289][bw-regen], [L365–L378][bw-hist]). The scaffolded job stages `STATUS.md` and `docs/streams` ([init.go L631][init-add]). That push gets past branch protection only because an operator added the App to the ruleset bypass list. No file in this repository creates the bypass. **Adopters:** the scaffolded `regen` job pushes with the default workflow token ([init.go L638][init-push]) and gets no bypass. GitLab: `deskfleet` provisioning restricts push on `main` to the board-writer on Premium tiers ([project.go L457][bw-gitlab]). | GitHub: the default-branch ruleset's `bypass_actors` (`repohardenguard` reads it; a non-admin identity gets could-not-check for that row ([main.go L15][rh-read])). Code in this repository only reads that list. GitLab: the protected branch's `allowed_to_push`. The workflow jobs that run in the `board-writer` environment. In this repository that includes `verify-gate-close.yml` ([L65][vg-env]), which pushes a brief's `verified → done` README flip straight to `main` ([L426–L428][vg-push]). A person triggers each of those pushes: it runs only when an allowlisted user closes the brief's verify-gate issue, and a close by a bot or anyone else is reopened ([L37–L43][vg-human]). |
| **Model-path status flip** (`statusgen --auto-flip-model`) | Flips `gate: model` briefs from `verified` to `done`, only when the reviewer App approved at the merged head, and commits the stream README rows straight to `main`. It flips a status and merges no PR; it never touches `gate: human` briefs. | **Flag off by default** ([main.go L1779][af-flag]). **This repository:** on, through the `model-autoflip` job on every push to `main` ([assay-statusgen.yml L430][af-job], [L504][af-run]). **Adopters:** the scaffolded workflow does not include it. | Search the workflows for `--auto-flip-model`. A commit message carrying `[skip-autoflip]` skips the job for that push. |
| **Board reconcile** (hourly `reconcile` job) | **Pushes records and generated tables straight to `main`**, not through a PR. It writes new record files and the generated stream README tables for merged PRs that name their brief in a trailer, as one fast-forward commit by the board-writer App that has passed the full lint. It merges no one's change. | **This repository only.** The job runs on schedule, and only in this repository ([assay-statusgen.yml L681][rc-job]). Until the maintainer promotes the staged workflow (`docs/runsheets/reconcile-lane-hunk.md`) it carries the change as one draft PR. | The `reconcile` job's `if:` condition. |
| **Inter-desk message plane** (`comms:` in `topology.yaml`, `commsgw`, `commsloop`) | Under `full`, desks would act on each other's messages and start worker sessions without a person relaying each step. Under `interim`, messages are routed, and anything they would execute lands as a proposed dispatch a person fires. | **Disabled.** An absent `comms:` key means disabled ([topology.go L141][cm-zero]). The gateway refuses to start unless every `ASSAY_COMMS_*` key is set and `ASSAY_COMMS_GATEWAY_ENABLE` is `1` ([config.go L26][cm-enable], [L89][cm-load]). The session-firing dispatch mode in `commsloop` defaults off ([loop.go L71][cm-native]), and no non-test code in `commsloop` turns it on at this commit. This repository's own `topology.yaml` states `interim` ([L141][cm-topo]); no gateway is deployed for it and no `ASSAY_COMMS_*` variable is set, so the value has no effect. | The cell's `topology.yaml` `comms:` key; the `ASSAY_COMMS_*` environment of any deployed gateway; whether a gateway process is deployed at all. All three must be present for the plane to run. |
| **Agent fleet** (`fleet/`) | **Pushes product changes to `main`** as its Landing account, each as the exact commit whose checks passed. With `merge_mode=approve` a person approves each commit on the fleet's board first. The setting `merge_mode` is the operator's own answer to what may merge without a person: `install.sh` and the board ask for it, record who gave it, and let it be changed. The shipped default is `approve`; for this repository the driver allowed low-risk changes in [DR-fleet-landing](streams/decisions/DR-fleet-landing.md). With `merge_mode=auto` a low-risk change lands without a person. Low-risk means all of this: the brief has `gate: model` and four risk answers "no", and names no risk path; the change stays inside the files that the brief names and touches no protected or risk path; its checks noticed wrong results; the reviewing account approved that commit; and all checks passed on the commit that lands. Anything else waits for a person ([DESIGN.md](../fleet/DESIGN.md#what-may-land-without-a-person)). | **Not installed, and `approve`.** It runs only where somebody installs it with keys. A new database starts with `merge_mode=approve`, intake off and no model budget ([schema.sql L10][fl-mode]). The mode is read again right before each push ([effects.go L210][fl-admit]). For this repository [DR-fleet-landing](streams/decisions/DR-fleet-landing.md) allows low-risk changes to land without a person; nobody has switched that on, and everything else needs an approval on the board. | *Settings* on the board, or `merge_mode` in the `control` table of the fleet's database. Its `events` table: each landing with who approved it. Whether the Landing account is on the ruleset's bypass list, or may push to the protected branch on GitLab. |
| **Ask Assay model call** (`deskd/internal/chat/httpbackend.go`) | Sends an operator's question, the bound tool descriptions, and read results to an OpenAI-compatible `chat/completions` endpoint. | **Off.** A cell's `chat:` block is optional and absent by default ([cells.go L468][ch-key]). With no backend the pane answers that none is configured ([panes.go L484][ch-off]). At this commit `deskd` builds its web server without a chat backend ([main.go L483][ch-wire]) and `NewHTTPBackend` ([L44][ch-new]) has no non-test caller. When used, it refuses a non-`https` endpoint ([L49][ch-https]), except plain `http://` on the loopback addresses `127.0.0.1` and `[::1]` ([L66–L67][ch-loop]), where the key does not leave the host. | The `deskd` config's `cells[].chat` block (`models`, `key_env`, `endpoint`; [chat.go L84][ch-keyenv]) and the environment variable `key_env` names. |

## Where the human gate still holds

For product code, the target is that the human gate holds on every path above and that
none of these paths merges a change to source, CI, or configuration into a default
branch. That holds today except for the open gap in the first bullet, and for the agent fleet if it is
switched to `merge_mode=auto`:

- Evidence auto-merge arms its request only for a PR authored by the verifier App whose
  every changed file is under `docs/streams/`. A PR from any other author, or with one
  file outside that directory when the poll reads it, is not armed and waits for a human
  merge. Once armed, the request persists across later pushes and is not re-gated per
  head: a later head can merge without a security verdict at that head, and the paths of
  a later push are not checked again. The `docs/streams/` scope therefore holds at arming,
  not at merge. That gap is open: #1625. The staged replacement arms nothing and closes it, and
  merges only new records of checks, not everything under `docs/streams/`.
- The `deskevidence` tool refuses targets outside `docs/streams/` and refuses `STATUS.md`.
  That refusal is advisory: it is in the client binary, not a limit on the verifier App's
  credential. The control on the App is the default-branch ruleset and the App's
  repository permissions, as the Verifier Evidence landing row says.
- The auto-approve lane has no merge write in this release.
- The agent fleet lands only what a person approved, as long as it is in its default mode. Once it is installed here and
  set to `merge_mode=auto`, it is the one path that merges low-risk source changes without a person. No installation works
  on this repository today.
- The board-writer and model-path pushes write generated files (`STATUS.md`, the status
  history) and status rows. They never carry a contributor's change.

`deskinbox merge` is not in the matrix, because it merges only what the driver picks and confirms, under
his own login. It refuses sessions that show themselves as a desk, agent or workflow, but it is no
barrier against a program that runs as the driver.

Release tags, App and identity creation, and permission grants are outside this matrix.
They stay human acts; see
[adopting-assay.md §"Human-gate quick reference"](adopting-assay.md#human-gate-quick-reference-never-autonomous).

[fl-mode]: https://github.com/medici-finance/assay/blob/efecb1453adda04c97cc8dc62b9fbe602f9feab3/fleet/internal/store/schema.sql#L10
[fl-admit]: https://github.com/medici-finance/assay/blob/08764e9056fd48d9e385628d66b8891d30d84dd8/fleet/internal/control/effects.go#L231
[init-tmpl]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/statusgen/init.go#L105
[init-push]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/statusgen/init.go#L638
[ea-cron]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L44
[ea-env]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L128
[ea-author]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L190
[ea-scope]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L249
[ea-request]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L358
[ea-complete]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L389
[ea-lanes]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/evidence-automerge/merge_clean.py#L128-L182
[ea-clean-scope]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/evidence-automerge/merge_clean.py#L288-L301
[de-doc]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskevidence/main.go#L16-L26
[de-repo]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskevidence/deskevidence.go#L261-L263
[de-main]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskevidence/deskevidence.go#L277-L283
[de-flip]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskevidence/deskevidence.go#L297
[de-status]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskevidence/deskevidence.go#L419-L422
[de-scope]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskevidence/deskevidence.go#L554-L556
[de-skill]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/plugins/assay/skills/verify-desk/SKILL.md#L901-L911
[de-pr]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/plugins/assay/skills/verify-desk/SKILL.md#L952-L960
[de-readme]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/README.md#L5449-L5451
[vl-dry]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/verifyloop/durable.go#L15-L20
[vl-git]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/verifyloop/durable.go#L71
[vg-bypass]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/verify-gate-close.yml#L13-L17
[vg-human]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/verify-gate-close.yml#L37-L43
[vg-env]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/verify-gate-close.yml#L65
[vg-push]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/verify-gate-close.yml#L426-L428
[bw-hist]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/assay-statusgen.yml#L365-L378
[init-add]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/statusgen/init.go#L631
[al-keys]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/internal/deskkit/rosterconfig.go#L543-L546
[al-thread]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/internal/deskkit/rosterconfig.go#L556
[al-closed]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskautolane/lane.go#L221
[al-nowrite]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskautolane/lane.go#L677
[al-r8]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/docs/streams/issue-flow/rulings.md#L36
[dm-boundary]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskmerge/main.go#L46
[dm-path]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskmerge/authority.go#L27
[dm-id]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskmerge/authority.go#L32
[so-missing]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/internal/deskkit/signoff.go#L176-L182
[bw-regen]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/assay-statusgen.yml#L288-L289
[rh-read]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/repohardenguard/main.go#L15
[bw-gitlab]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/deskfleet/project.go#L457
[af-flag]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/statusgen/main.go#L1779
[af-job]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/assay-statusgen.yml#L430
[af-run]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/assay-statusgen.yml#L504
[rc-job]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/assay-statusgen.yml#L681
[cm-zero]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/internal/topology/topology.go#L141
[cm-topo]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/topology.yaml#L141
[cm-enable]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/commsgw/config.go#L26
[cm-load]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/commsgw/config.go#L89
[cm-native]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/tools/desk/cmd/commsloop/loop.go#L71
[ch-key]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/deskd/config/schema/cells.go#L468
[ch-keyenv]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/deskd/config/schema/chat.go#L84
[ch-off]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/deskd/web/panes.go#L484
[ch-wire]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/deskd/cmd/deskd/main.go#L483
[ch-new]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/deskd/internal/chat/httpbackend.go#L44
[ch-https]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/deskd/internal/chat/httpbackend.go#L49
[ch-loop]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/deskd/internal/chat/httpbackend.go#L66-L67
