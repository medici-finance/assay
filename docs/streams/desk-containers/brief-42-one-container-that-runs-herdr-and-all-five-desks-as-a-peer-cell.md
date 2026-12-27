---
brief: assay:assay:desk-containers:42
title: One container that runs herdr and all five desks as a peer cell
why: >-
  Today the five desks run only on the laptop that hosts them, each started by hand into a
  terminal multiplexer. One image that boots a whole peer cell (its own Apps, all five roles,
  a herdr cockpit to attach to) lets the same desk set run on any Linux host with a persistent
  volume, and is the first step from "a laptop runs the desks" to "a cell runs anywhere".
wave: 3
depends: ["desk-containers/41", "desk-containers/03"]
unblocks: ["desk-containers/43"]
effort: L
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  The container holds three to five GitHub App private keys at once and must place them where
  the peer cell's custody check accepts them. Where those keys live inside the container (memory
  only, the persistent volume, or the read-only mount itself) is a key-custody choice the human
  makes; see Human decision.
decision-trigger: creation
issues: []
schema: brief-v2
version: 1
outcome: none
authored: 2026-12-05 by statusgen newbrief
sources:
  - 'desk-containers: One container that runs herdr and all five desks as a peer cell'
  - freshness-checked 2026-12-05 @ acf60c2b82 (origin/main)
  - 'driver request 2026-12-05: one container running herdr and all five desks, App keys passed in, no human keys; new Apps per container, model logins kept on the volume, Claude and Codex harnesses, built on desk-base'
exec-tier: strong
exec-tier-why: >-
  Yes to (a) the change spans an image, an entrypoint, the runtime credential contract and the
  release job, and a gap between them reads as success, and (b) key placement is checked by a
  separate program (cellctl check) whose custody rows the entrypoint must satisfy without
  weakening them.
consumers:
  - "containers/secrets.md: follow-up desk-containers/42 (a multi-key layout beside the single app.pem contract)"
  - "tools/release/images.py: follow-up desk-containers/42 (the new image in NAMES, the build order and the layer-secret scan loop)"
  - "containers/README.md: follow-up desk-containers/42 (the new image and how to run and attach to it)"
design-fit:
  owner: containers/ (it owns the desk images, their entrypoints and the runtime credential contract); cellctl (it owns the peer cell, its check and its cockpit)
  contract: containers/secrets.md (extended with a multi-key section; the single-key section is unchanged)
  retires: []
  weight: images +1, verbs +0, flags +0, config keys +0, mount points +1 (a key directory beside app.pem)
  why-add: No existing image runs more than one desk; each per-desk image takes one key and one role (Context). The new image composes existing pieces (desk-base, cellctl peer kind, cellctl's herdr cockpit) and adds no desk verb.
files:
    - containers/cell/Dockerfile
    - containers/cell/entrypoint.sh
    - containers/cell/entrypoint.test.sh
    - containers/cell/entrypoint.mutate.sh
    - containers/cell/cell-run.sh
    - containers/cell/cell-run.test.sh
    - containers/secrets.md
    - containers/README.md
    - tools/release/images.py
    - tools/release/images_test.py
    - changelog/feat-desk-containers-42-cell-container.md
checks:
  - id: "1"
    class: host
    env: tree
    run: sh containers/cell/entrypoint.test.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: every case prints PASS, among them a missing `apps.env`, a role with no key, and a key that is not a regular file, each refusing non-zero with the expected path named; keys placed at 0600 under both names inside the cell; nothing key-shaped under `/work`; no sentinel in any output. On an empty volume, `init` clones every root before `cellctl new` (the stub records the order) and writes no key; a normal boot with no cell refuses naming `cell-run.sh --init`.
  - id: "2"
    class: host
    env: tree
    run: sh containers/cell/entrypoint.mutate.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: for each mutation (missing-key refusal removed, key mode loosened) the suite reports FAIL, so the guard is shown to bite.
  - id: "3"
    class: host
    env: tree
    run: sh containers/cell/cell-run.test.sh
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`--dry-run` shows the read-only key mount, the tmpfs and the named volume; `--init --dry-run` shows the same volume and key mount and no tmpfs; missing or empty key-dir and env-file inputs refuse; no sentinel in any output.'
  - id: "4"
    class: host
    tags: [dereference]
    env: tree
    run: python3 -m unittest discover -s tools/release -p 'images_test.py'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: including a named test asserting `desk-cell` is in `NAMES` after every desk and in the layer-secret scan loop.
  - id: "5"
    class: host
    env: tree
    run: grep -n -F '/run/secrets/assay/keys/' containers/secrets.md && grep -n -F '/run/secrets/assay/app.pem' containers/secrets.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^[0-9]+:.*/run/secrets/assay/keys/'}
      - {kind: stdout, op: regex, value: '(?m)^[0-9]+:.*/run/secrets/assay/app\.pem'}
    text: 'Both match: the multi-key section is added and the single-key contract is still there.'
    unmatched:
      - 'That the new part describes the key folder, apps.env and the in-memory mount, and that the old part is unchanged: the reviewer reads it.'
  - id: "6"
    class: host
    tags: [flow]
    env: host
    run: |-
      want=$(sed -n 's/^ARG HERDR_VERSION=v\{0,1\}//p' containers/cell/Dockerfile | head -n 1)
      test -n "$want" || { echo 'containers/cell/Dockerfile pins no HERDR_VERSION'; exit 1; }
      docker build -f containers/cell/Dockerfile -t desk-cell:verify . && sh containers/scripts/layer-secret-scan.sh desk-cell:verify || exit 1
      out=$(docker run --rm --entrypoint herdr desk-cell:verify --version) || exit 1
      printf '%s\n' "$out"
      got=$(printf '%s\n' "$out" | grep -o -E '[0-9]+(\.[0-9]+)+[0-9A-Za-z.+-]*' | head -n 1)
      test "$got" = "$want" && echo 'herdr is the pinned version'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'clean: no key-shaped material found in image ''desk-cell:verify'''}
      - {kind: lines, op: contains, value: herdr is the pinned version}
    needs: [containers]
    text: the scan reports no key-shaped content in any layer; herdr prints the pinned version.
  - id: "7"
    class: host
    tags: [flow]
    env: host
    run: docker run --rm desk-cell:verify; test $? -ne 0
    expect:
      - {kind: exit, op: ==, value: "0"}
    needs: [containers]
    text: '(the container itself exits non-zero): with no key mount it refuses before creating a cell, and its message names `/run/secrets/assay/keys/`.'
  - id: "8"
    class: human
    env: host
    target: On an empty volume, driver runs `containers/cell/cell-run.sh --init` (planned) and then `containers/cell/cell-run.sh` (planned) for a scratch cell with that cell's own Apps, then attaches to herdr in the container
    text: |-
      What to look at: On an empty volume, run `containers/cell/cell-run.sh --init` and then `containers/cell/cell-run.sh` for a scratch cell with its own Apps, and attach to herdr in the container. Pass, all of it: five role tabs are open; `cellctl check` on that cell shows no MISS; every App that minted a token is one of that cell's own.
      Five role tabs are open; `cellctl check` on that cell shows no MISS; the Apps that minted are the cell's own, never another cell's App.
  - id: "9"
    class: host
    env: tree
    run: test -f containers/cell/cell-run.sh && statusgen --root . --consumers --brief desk-containers/42 --delivery "$ASSAY_DELIVERY_SHA" --base "$ASSAY_DELIVERY_BASE_SHA"
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, '}
      - {kind: exit, op: unknown, value: "2"}
    text: 'Pre-merge, on the implementation branch: exit 0.'
    unmatched:
      - The entries that the report leaves unchecked stay with the reviewer; the report proves only that the delivery touches the named paths.
---

# Brief 42 — One container that runs herdr and all five desks as a peer cell

## Context
files: containers/cell/Dockerfile (new), containers/cell/entrypoint.sh (new), containers/cell/entrypoint.test.sh (new), containers/cell/entrypoint.mutate.sh (new), containers/cell/cell-run.sh (new), containers/cell/cell-run.test.sh (new), containers/secrets.md, containers/README.md, tools/release/images.py, tools/release/images_test.py, changelog/feat-desk-containers-42-cell-container.md (new)
facts:
- Each image under `containers/<desk>/` today runs ONE desk: it is `FROM` desk-base, takes one App key at
  `/run/secrets/assay/app.pem` and runs `containers/entrypoint.sh`, a fail-closed credential preflight
  (`containers/secrets.md` §2 and §4.1). Nothing runs the five roles together.
- desk-base (`containers/base/Dockerfile`) is Debian bookworm-slim with pinned git, Go, gh, Node and
  python3, the desk-tools suite (cellctl included) copied from the pinned desk-tools image, the plugin
  at `/opt/assay/plugin`, `HOME=/work`, `XDG_DATA_HOME=/work/.local/share`, `VOLUME /work` and
  `USER desk` (uid 999). The agent CLI is not baked in (licence); `install-agent-cli` installs it into
  `/work/.npm-global` at first run and takes the package as `AGENT_CLI_PACKAGE`.
- A peer cell (`CELL_KIND=peer`, desk-containers/41) runs house mechanics, meaning every role and
  cadence, under the cell's own roster and Apps. `cellctl new <cell> --kind peer --repo <checkout>
  --roots 'org/repo=/path'` writes the cell. The hand steps left are `apps.env`, each role key under
  both names (`<slug>.pem` and `<role>-app.pem`) "as regular 0600 files or links that resolve inside
  the cell", and the roster's trust lines (docs/cellctl.md, peer section). `cellctl check` MISSes any
  key that resolves outside the cell, so a key read straight from `/run/secrets` fails it.
- The cells root defaults to `${XDG_DATA_HOME}/assay/cells` (docs/cellctl.md line 64), which in
  desk-base is on the `/work` volume. In a peer cell the harness login stays the operator's
  (docs/cellctl.md line 479). In the container the operator's home is `HOME=/work`, so the Claude
  and Codex logins are on the volume too, and one login survives restarts.
- `cellctl up --cockpit herdr` opens each role window as a herdr tab (`herdr tab create`,
  `herdr pane run`); `auto` falls back to tmux (docs/cellctl.md, cockpit section). herdr v0.9.5
  ships Linux binaries (x86_64 and aarch64, Apache-2.0), and `herdr --help` lists
  `herdr server  Run as headless server`.
- `tools/release/images.py` builds `NAMES = ("desk-tools", "assay-harness", "desk-base", *DESKS,
  "deskd", "verify-runner")` and runs `containers/scripts/layer-secret-scan.sh` on
  `("desk-base", *DESKS, "deskd")`. A new image is in neither list.
- The keys are NEW GitHub Apps created for this cell, never the house's Apps and never a human key.
  Creating those Apps is the driver's act and is outside this brief.

**Critical-path head.** `herdr --help` (v0.9.5, read on the authoring host 2026-12-05) says
"`herdr server  Run as headless server`". That shows a headless mode exists. It does not establish
that the server starts as uid 999 in bookworm-slim with no attached TTY, nor that cellctl's herdr
cockpit can open tabs against it there. Herdr in the container is unproven, so it is the real head:
Task step 1 settles it before anything else is built, and tmux, which the cockpit already
supports, is the stated fallback.

## Human decision

**What is decided:** where the three to five App private keys live inside the running container,
given that `cellctl check` accepts a key only as a 0600 file or a link resolving inside the cell.

- **A — memory only (recommended).** The keys are mounted read-only at `/run/secrets/assay/keys/`.
  The run recipe adds a tmpfs at the cell's `home/.config/assay` (uid 999, mode 0700). Each boot,
  the entrypoint writes `roster.env` and `apps.env` there and copies each key in at 0600.
  Consequence: no key ever touches the persistent volume, and stopping the container drops them.
  The App token cache is lost on restart and re-minted, which costs one mint per role per boot.
- **B — copied onto the volume.** Same mount; the entrypoint copies keys into the cell on `/work`
  at 0600 once. Consequence: simplest and survives restarts, but the keys sit on the volume and
  travel with every snapshot or backup of it, and removing the mount does not remove them.
- **C — widen the custody check.** cellctl accepts a key that resolves under a declared read-only
  secrets root. Consequence: no copy at all, but it loosens a custody row added in
  desk-containers/41, and the key's mode and owner then come from the host's file, which is often
  not 0600 or not uid 999.

Recommendation: **A**. It keeps 41's custody rows unchanged and keeps key material off durable
storage. The Task below is written for A; under B, step 3 copies onto the volume instead, and C is
a separate brief against cellctl, which this one would then depend on.

**Ruling (2026-12-05): A.** Given by the driver on https://github.com/medici-finance/assay/pull/8551#issuecomment-7443257735
The tmpfs is mounted only once the cell exists. `cellctl new` refuses a cell directory that
already exists and a `--roots` path that does not (`tools/desk/cmd/cellctl/peer.go`, the checks
in `new`), so the first boot is a separate one-shot run (Task 3) that mounts no tmpfs: it clones
the roots, then runs `cellctl new`. Every later boot mounts the tmpfs, owned by uid 999 at mode
0700, over the config home that run created. That hides the key-free roster template `cellctl new`
wrote there, and the entrypoint writes `roster.env` and `apps.env` again and copies the keys in.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task instructions.
- Stop at `implemented` — you do not set verified/done (a different, non-implementing identity does).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.
- No key-shaped value is committed. Test fixtures generate sentinel values at run time, as
  `containers/desk-run.test.sh` does.

## Task
1. **Spike (head).** In a throwaway container from desk-base, install the pinned herdr Linux
   binary, start `herdr server` as uid 999 with no TTY, then run a dry `cellctl up` against a
   scratch peer cell with `--cockpit herdr`, and attach with `docker exec -it <c> herdr`. Record
   the result in the PR body. If herdr does not run headless there, use `--cockpit tmux` for the
   rest of the brief and file the herdr gap as an issue; do not stop the brief.
2. **Image.** Add `containers/cell/Dockerfile` `FROM` desk-base. It adds herdr at a pinned
   version with a sha256 check per architecture, and nothing key-shaped. The agent CLIs stay
   first-run installs (`install-agent-cli` for Claude and again with `AGENT_CLI_PACKAGE` set for
   Codex). The image's entrypoint is `containers/cell/entrypoint.sh` (planned).
3. **Entrypoint.** `containers/cell/entrypoint.sh` (planned) reads the cell name, roots and
   driver login from the environment and reads `/run/secrets/assay/keys/apps.env` and one
   `<slug>.pem` per App it names, refusing a role with no key. It fails closed with a message
   naming the expected path for each missing input, and never prints a key or a value from
   `apps.env`. It has two modes:
   - **First boot (`init`, run once by `cell-run.sh --init`, no tmpfs).** It refuses when the
     cell directory already exists. It clones each root onto the volume with a token used for
     that one command only (never stored in the checkout's config or remote URL), then runs
     `cellctl new --kind peer` against those clones, and exits. It writes no key and no
     `apps.env` anywhere.
   - **Every other boot.** It refuses when the cell directory does not exist, naming
     `cell-run.sh --init`. It places `roster.env`, `apps.env` and every key under both names in
     the cell's config home, which the tmpfs now covers per the Human decision. It runs the
     first-run CLI installs, then `cellctl check <cell>`, and exits non-zero on any MISS other
     than a missing model login. It starts the herdr server, runs `cellctl up <cell> --cockpit
     herdr`, and stays in the foreground.
   A missing model login is reported with the exact `docker exec -it <c> ...` command to log in
   once.
4. **Run script.** `containers/cell/cell-run.sh` (planned) composes the `docker run` line (named volume on
   `/work`, read-only key mount, the tmpfs from the Human decision, the model env-file), following
   `containers/desk-run.sh`: it passes paths only and never reads a key. `--init` composes the
   one-shot first boot: the same volume and key mount, no tmpfs. Its `--dry-run` prints the
   command.
5. **Tests.**
   - `containers/cell/entrypoint.test.sh` (planned) runs offline against stub `cellctl`, `herdr`, `git` and
     `docker` binaries. It covers each refusal, key placement at 0600 under both names inside the
     cell, no key written under `/work` (option A), and no sentinel in any output. On an empty
     volume, `init` clones every root before it runs `cellctl new` and writes no key; a normal boot
     with no cell refuses and names `cell-run.sh --init`; `init` with a cell present refuses.
   - `containers/cell/entrypoint.mutate.sh` (planned) breaks the missing-key refusal and the placement mode,
     and proves the suite goes red for each.
   - `containers/cell/cell-run.test.sh` (planned) mirrors `desk-run.test.sh`.
6. **Contract and release.**
   - Add a multi-key section to `containers/secrets.md` (key directory, `apps.env`, the tmpfs);
     the single-key section stays as it is.
   - Add `desk-cell` to `NAMES` after the desks and to the layer-secret scan loop in
     `tools/release/images.py`, with `images_test.py` asserting both.
   - Document running and attaching in `containers/README.md`, and add a changelog entry.

## Verify (executable — no prose-only DoD items)

All tests below are implementation deliverables (planned), not results claimed by this authoring
PR. The brief declares `sensitive-data: yes`, so every risk-bearing row must fail on the
implementation's base.


### Pre-mortem map

| If this goes wrong | Row that catches it |
|---|---|
| Herdr will not run headless | Task 1 records it; row 8 still passes under tmux |
| A key is baked into a layer | row 6 |
| A key lands on the volume | row 1 |
| A missing key is ignored | rows 1, 2, 7 |
| First boot fails on an empty volume | rows 1, 3, 8 |
| The image is never published | row 4 |
| The cell runs under a house App | row 8 |

## Evidence
<!-- appended at implementation time by a NON-implementer: one row per Verify item
     (command, exit code, output line(s) or hash, date, runner). -->

## Review
Gate: human (from frontmatter — a risk answer is yes). Human gate is MANDATORY. Reviewer records verdict + date in the stream README table.
