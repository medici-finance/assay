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

## The matrix

| Surface | What it can do without a per-act human | Shipped default | What an auditor checks |
|---|---|---|---|
| **Evidence auto-merge** (`.github/workflows/evidence-automerge.yml`, `tools/evidence-automerge/`) | **Merges to `main`.** A scheduled poll ([L44][ea-cron]) finds open, non-draft PRs authored by the verifier App ([L190][ea-author]) whose every changed file is under `docs/streams/` ([L249][ea-scope]), with `STATUS.md` and `docs/streams/FINDINGS.md` excluded. It requests GitHub auto-merge with merge method `MERGE` ([L358][ea-request]); for a PR already in clean state it merges with the workflow token ([L389][ea-complete]). Branch protection still applies: the required approving review (the reviewer App) and required checks must pass, and the review desk flips the PR ready. No human acts on each merge. | **Live in this repository** (the workflow is on `main`). **Not given to adopters:** `statusgen init` scaffolds only `assay-statusgen.yml` ([init.go L105][init-tmpl]). | Whether `.github/workflows/evidence-automerge.yml` exists and is enabled; the repository's "Allow auto-merge" setting; the secrets of the `board-writer` environment the job uses ([L128][ea-env]). Deleting or disabling the workflow file revokes the lane. |
| **Auto-approve lane** (`deskautolane`) | Would let the reviewer App merge PRs in operator-opted-in areas. | **Closed and inert.** (1) With the four `ASSAY_AUTOAPPROVE_*` roster keys absent ([rosterconfig.go L543–L546][al-keys]), every verb refuses at condition `config` ([lane.go L221][al-closed]). (2) Every write needs R-8's Sign-off line, which is empty ([rulings.md L36][al-r8]). (3) `merge` without `--dry-run` refuses at `merge-write` even when every condition holds; this release has no merge mutation ([lane.go L677][al-nowrite]). | The roster config for `ASSAY_AUTOAPPROVE_AREAS`, `_EJECT_LINE`, `_FPY_FLOOR`, `_DAILY_CAP` and `_SIGNOFF_THREAD` ([L556][al-thread]); the R-8 `**Sign-off:**` line in `docs/streams/issue-flow/rulings.md`; `deskautolane check`, which writes nothing. |
| **Merge-currency fix** (`deskmerge merge`) | Merges `main` **into** a PR branch. It never merges into or pushes to a default branch ([main.go L46][dm-boundary]). | **Inert.** The write is gated on R-5's Sign-off in `docs/streams/issue-flow/rulings.md` ([authority.go L27][dm-path], [L32][dm-id]). That register has no R-5 section at this commit, and the sign-off reader grants nothing when the section is missing ([signoff.go L176–L182][so-missing]). | An R-5 section and its `**Sign-off:**` line in `docs/streams/issue-flow/rulings.md`. |
| **Board regeneration push** (`STATUS.md`, board-writer) | **Pushes generated files straight to `main`**, not through a PR. This writes the board; it does not merge anyone's change. | **This repository:** the `regen` job pushes `STATUS.md` as the board-writer App ([assay-statusgen.yml L288–L289][bw-regen]). That push gets past branch protection only because an operator added the App to the ruleset bypass list. No file in this repository creates the bypass. **Adopters:** the scaffolded `regen` job pushes with the default workflow token ([init.go L638][init-push]) and gets no bypass. GitLab: `deskfleet` provisioning restricts push on `main` to the board-writer on Premium tiers ([project.go L457][bw-gitlab]). | GitHub: the default-branch ruleset's `bypass_actors` (`repohardenguard` reads it; a non-admin identity gets could-not-check for that row ([main.go L15][rh-read])). Code in this repository only reads that list. GitLab: the protected branch's `allowed_to_push`. The workflow jobs that run in the `board-writer` environment. |
| **Model-path status flip** (`statusgen --auto-flip-model`) | Flips `gate: model` briefs from `verified` to `done`, only when the reviewer App approved at the merged head, and commits the stream README rows straight to `main`. It flips a status and merges no PR; it never touches `gate: human` briefs. | **Flag off by default** ([main.go L1779][af-flag]). **This repository:** on, through the `model-autoflip` job on every push to `main` ([assay-statusgen.yml L430][af-job], [L504][af-run]). **Adopters:** the scaffolded workflow does not include it. | Search the workflows for `--auto-flip-model`. A commit message carrying `[skip-autoflip]` skips the job for that push. |
| **Board reconcile** (hourly `reconcile` job) | Rewrites the generated stream README tables and carries the change as one draft PR. It never pushes `main` and never merges. | **This repository only.** The job runs on schedule, and only in this repository ([assay-statusgen.yml L681][rc-job]). | The `reconcile` job's `if:` condition. |
| **Inter-desk message plane** (`comms:` in `topology.yaml`, `commsgw`, `commsloop`) | Under `full`, desks would act on each other's messages and start worker sessions without a person relaying each step. Under `interim`, messages are routed, and anything they would execute lands as a proposed dispatch a person fires. | **Disabled.** An absent `comms:` key means disabled ([topology.go L141][cm-zero]). The gateway refuses to start unless every `ASSAY_COMMS_*` key is set and `ASSAY_COMMS_GATEWAY_ENABLE` is `1` ([config.go L26][cm-enable], [L89][cm-load]). The session-firing dispatch mode in `commsloop` defaults off ([loop.go L71][cm-native]), and no non-test code in `commsloop` turns it on at this commit. This repository's own `topology.yaml` states `interim` ([L141][cm-topo]); no gateway is deployed for it and no `ASSAY_COMMS_*` variable is set, so the value has no effect. | The cell's `topology.yaml` `comms:` key; the `ASSAY_COMMS_*` environment of any deployed gateway; whether a gateway process is deployed at all. All three must be present for the plane to run. |
| **Ask Assay model call** (`deskd/internal/chat/httpbackend.go`) | Sends an operator's question, the bound tool descriptions, and read results to an OpenAI-compatible `chat/completions` endpoint. | **Off.** A cell's `chat:` block is optional and absent by default ([cells.go L468][ch-key]). With no backend the pane answers that none is configured ([panes.go L484][ch-off]). At this commit `deskd` builds its web server without a chat backend ([main.go L483][ch-wire]) and `NewHTTPBackend` ([L44][ch-new]) has no non-test caller. When used, it refuses a non-`https` endpoint ([L49][ch-https]). | The `deskd` config's `cells[].chat` block (`models`, `key_env`, `endpoint`; [chat.go L84][ch-keyenv]) and the environment variable `key_env` names. |

## Where the human gate still holds

For product code, the human gate holds on every path above. None of these paths merges
a change to source, CI, or configuration into a default branch:

- Evidence auto-merge only takes PRs authored by the verifier App and confined to
  `docs/streams/`. A PR from any other author, or with one file outside that directory,
  waits for a human merge.
- The auto-approve lane has no merge write in this release.
- The board-writer and model-path pushes write generated files (`STATUS.md`) and status
  rows. They never carry a contributor's change.

Release tags, App and identity creation, and permission grants are outside this matrix.
They stay human acts; see
[adopting-assay.md §"Human-gate quick reference"](adopting-assay.md#human-gate-quick-reference-never-autonomous).

[init-tmpl]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/statusgen/init.go#L105
[init-push]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/statusgen/init.go#L638
[ea-cron]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L44
[ea-env]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L128
[ea-author]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L190
[ea-scope]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L249
[ea-request]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L358
[ea-complete]: https://github.com/medici-finance/assay/blob/4bb62922718c22c3b47333043f1c4115f1de8113/.github/workflows/evidence-automerge.yml#L389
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
