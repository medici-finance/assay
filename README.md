# Assay

Assay is a methodology for running software delivery across a fleet of AI agents, with machine-checkable gates so you can tell what actually happened.

[assay.guide](https://assay.guide/) · [Video walkthroughs](https://www.youtube.com/watch?v=zlIsDjFjqT4&list=PLQ-vGHp06goU)

## Run engineering as a system

![Assay: from a single brief to engineering operations.](docs/vision/assets/01-vision.png)

**A governed operating model for agent-led engineering** — an agent-operated delivery pipeline with a human-governance layer.

Read the [Assay vision report](docs/vision/README.md) for the direction from governed delivery to cells, continuing operations, quality, assurance and bounded machine judgment. The report distinguishes current foundations from unfinished integration and future work, and includes an evidence appendix and a [designed PDF](docs/vision/assay-vision.pdf).

## Overview

When agents do the work, generating code is the easy part; knowing whether it was done correctly is not. Assay makes each unit of work a self-contained, checkable artifact, and derives the project's status board from those artifacts rather than from a human's assertion.

It has four parts:

- **Briefs.** A self-contained unit of scope and definition-of-done, with typed dependencies, a risk-derived review gate, and a Verify table that can actually be run. One brief is one reviewable piece of work. See [docs/brief-template.md](docs/brief-template.md) and [docs/brief-rules.md](docs/brief-rules.md).
- **Registers.** Append-only `FINDINGS`, `INTAKE`, and `RETRO` logs. Entry IDs are slugs, not a counter, so they carry no contiguity guarantee — there is no sequence to have a gap in. What keeps nothing going missing quietly is what statusgen actually enforces: an entry that has ever existed on main but is absent from the working tree is a lint failure (a tombstone check against history), and duplicate IDs are rejected. Entries are tombstoned rather than deleted.
- **Streams and the board.** Briefs live in streams and move through a defined lifecycle. The board, `STATUS.md`, is generated, never hand-edited.
- **Tools that enforce the above.** `statusgen` lints the tree and generates the board. A separate reviewer identity, which the author cannot post as, keeps reviews attributable to someone other than the author. A trust gate names who the tooling will obey.

The board is derived from agent-authored artifacts, checked by the linter and re-verified independently. It is not measured from ground truth, and Assay does not claim it is. The aim is not a green dashboard but a set of gates that make a passing state hard to fake and easy to catch when the artifacts and the checks disagree.

## Contents

| Path | What it is |
|------|-----------|
| [What Assay is and is not](docs/what-assay-is-and-is-not.md) | The auditor handover page: evidence, limitations and adopter responsibilities. |
| [docs/vision/](docs/vision/) | The public strategic vision, GitHub-rendered diagrams and matching PDF. |
| [docs/](docs/) | The methodology: the [adoption runbook](docs/adopting-assay.md), the brief schema ([rules](docs/brief-rules.md), [template](docs/brief-template.md)), the [lifecycle](docs/lifecycle.md), the [registers](docs/registers.md), the [evidence bundle](docs/evidence-bundle.md), and the [telemetry posture](docs/telemetry.md) (opt-in, off by default). |
| [statusgen/](statusgen/) | The generator and linter. Run `cd statusgen && go run . --root ../examples/adopter-scaffold --lint`. |
| [plugins/assay/](plugins/assay/) | The Assay plugin for Claude Code: methodology skills for adopting Assay, shaping specifications and authoring briefs (`adopt`, `author-spec`, `author-brief`). |
| [examples/adopter-scaffold/](examples/adopter-scaffold/) | A populated streams and registers tree to copy from. |
| [tools/freshness/](tools/freshness/) | Freshness checks for tracked artifacts. |
| [tools/desk/](tools/desk/) | The desk tooling, a Go submodule (`github.com/medici-finance/assay/tools/desk`). Importing one of its packages from another module? See [how to pin it](docs/consuming-the-desk-go-module.md) — a bare repo tag does not resolve. |
| [Dockerfile](Dockerfile) | Builds one combined Linux image with the desk-tools suite + `statusgen` on PATH, published to GHCR. See [docs/docker.md](docs/docker.md). |

For writing and interface design, install [Editorial](plugins/editorial/README.md) from the same marketplace. Select `editorial@assay` to load the writing skills and UI Design.

## Building and generated Cursor files

`make build-all` compiles every tracked Go module and emits every desk executable
under `tools/desk/dist/`. On Windows, use
`pwsh -File scripts/build-windows.ps1 build-all`; the target discovers the same
tracked `go.mod` files. Neither target installs tools.

This repository consumes its canonical `plugins/assay` through generated `.cursor`
skills, references, rules, and the bounded `AGENTS.md` bindings. After changing the
canonical bundle, run from `tools/desk`:

```sh
go run ./cmd/deskinstall --harness cursor --bundle ../../plugins/assay --repo ../.. --forge github
go run ./cmd/deskinstall --harness cursor --bundle ../../plugins/assay --repo ../.. --forge github --check
```

Run the relevant `tools/harnessgen` generator first when changing its canonical
inputs. CI checks the committed Cursor tree without regenerating it, and runs
harnessgen tests on a fresh Windows checkout with explicit LF attributes.
Release stamping refreshes the derived placement after canonical version stamps.
Canonical `component.yaml` declarations are excluded from runtime skill copies;
they retain one component owner in the source tree.
See [the Cursor install/upgrade contract](docs/adopting-assay.md#running-assay-on-cursor--a-second-first-class-harness).

## Container image

The desk-tools suite and `statusgen` are published together as a combined
Linux image at `ghcr.io/medici-finance/assay/desk-tools` (`linux/amd64`).
Native macOS/Windows binaries are a separate artifact. See
[docs/docker.md](docs/docker.md) for how to pull, run, and what's inside.

## Adopting Assay

The install guide is [docs/adopting-assay.md](docs/adopting-assay.md). It reads as a runbook for a coding agent to follow step by step, and covers three cases: a green-field repo, an existing suite of repos, and carving a unit out of a larger project.

Some steps are deliberately human-gated and never run autonomously: creating the reviewer GitHub App, choosing the trust-roster values, granting repo admin, and merging product code to `main`. Agents open draft PRs; a human reviews and merges. The few automated writes to `main` that are not product-code merges (for example the generated board, the verifier's Evidence landing, and optional Evidence auto-merge, whose `docs/streams/` scope is checked when it arms a merge and not on a later push) are listed with their defaults and open gaps in [docs/autonomy-control-matrix.md](docs/autonomy-control-matrix.md).

## Links

- Site and guide: [assay.guide](https://assay.guide/)
- Video walkthroughs: [YouTube playlist](https://www.youtube.com/watch?v=zlIsDjFjqT4&list=PLQ-vGHp06goU)

## License

Apache 2.0; see [LICENSE](LICENSE) and [NOTICE](NOTICE).

The licence covers the repository's documentation as well as its code. A directory that carries its own licence file is governed by that file instead. Two directories do today:

- [`plugins/editorial/skills/humanizer/`](plugins/editorial/skills/humanizer/LICENSE.txt) is under the MIT licence, with a third-party copyright.
- [`containers/k8s/schemas/`](containers/k8s/schemas/LICENSE) holds unmodified upstream Kubernetes schemas under Apache-2.0, with third-party copyright holders that the root NOTICE does not cover.

The documentation, specifications, templates and diagrams in [`docs/`](docs/), [`spec/`](spec/) and [`examples/`](examples/) are licensed under Apache-2.0 for commercial and non-commercial use alike. You may copy, adapt and include them in internal or external documentation, subject to the licence's conditions, which include keeping the licence and NOTICE attribution and marking the files you changed. No file in those directories carries a different licence header or notice. Two limits still apply:

- Short quotations of third-party sources, such as vendor documentation cited in a table, remain under their owners' terms.
- The licence grants no trademark rights (Apache-2.0, section 6).

The [assay.guide](https://assay.guide/) site publishes under its own terms. Those terms do not narrow the licence on files in this repository: material taken from this repository is available under Apache-2.0, whether or not a site page also shows it.

Before contributing, read [CONTRIBUTING.md](CONTRIBUTING.md) and [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md); report security issues per [SECURITY.md](SECURITY.md).
