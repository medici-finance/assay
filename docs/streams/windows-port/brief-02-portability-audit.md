---
brief: assay:assay:windows-port:02
title: Portability audit — enumerate + triage the shell-assuming surfaces
why: >-
  The Go tools already run on Windows; the glue around them does not, and until someone
  enumerates exactly which surfaces assume a POSIX shell, a `~/.config` home, or a `/`-path,
  every downstream brief guesses. This audit is the map the install path (03), the CI leg (04),
  and the adoption doc (05) all read: it says, per surface, works / needs-port /
  documented-workaround / out-of-scope — so no one ports a surface that was already portable,
  and no one ships one that silently breaks.
wave: 0
depends: []
unblocks: ["windows-port/03", "windows-port/04", "windows-port/05", "windows-port/08"]
effort: M
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-09-01 by windows-port authoring session
sources:
  - "Ian's direction (2026-09-01): a brief that enumerates and triages the shell-assuming surfaces — hooks, guard scripts, desk verbs that shell out, path separators, ~/.config vs %APPDATA%"
  - "survey (2026-09-01 @ origin/main): 11 .sh files; hooks are #!/bin/bash + jq invoked as bash \"…\"; guards are COMPILED Go (portable) but pre-push is a #!/bin/sh shim execing /opt/desk-tools/bin/deskpushguard; ~64 exec.Command git/gh sites; config-home hardcoded ~/.config/assay in rosterconfig.go:253; expandHome (appconfig.go:34) handles only ~/ with no %APPDATA%/XDG branch; XDG branch exists only in publicbless.go"
  - "harness-portability/README.md: the sibling stream that measured statusgen/tools/** as harness-agnostic argv CLIs — this audit does NOT re-measure the binaries, it audits the delivery/glue layer around them"
  - "freshness-checked 2026-09-01 @ origin/main: no per-OS portability triage doc exists under docs/streams/windows-port or elsewhere"
consumers:
  - "docs/streams/windows-port/portability-audit.md: fixed-here (the new triage table is the deliverable)"
  - "docs/streams/windows-port/brief-03-install-path.md: follow-up windows-port/03 (the install fork weighs whether a shell installer even runs, from this triage)"
  - "docs/streams/windows-port/brief-04-windows-ci-leg.md: follow-up windows-port/04 (the desk-verb smoke picks a verb this triage classes as windows-runnable)"
  - "docs/adopting-assay.md: follow-up windows-port/05 (the adopter doc lifts the documented-workaround rows verbatim)"
version: 1
id: 0c9a65ac-9746-43f5-b181-e201e2069476
files:
    - docs/streams/windows-port/portability-audit.md
checks:
  - id: "1"
    class: host
    run: test -f docs/streams/windows-port/portability-audit.md
    expect:
      - {kind: exit, op: ==, value: "0"}
  - id: "2"
    class: host
    run: |-
      f=docs/streams/windows-port/portability-audit.md
      for t in works needs-port documented-workaround out-of-scope; do
        echo "$t $(grep -cE "^[|].*[|] \`$t\`" "$f")"
      done
      echo "rows $(grep -cE '^[|].*[|] `(works|needs-port|documented-workaround|out-of-scope)`' "$f")"
    expect:
      - {kind: exit, op: ==, value: '0'}
      - {kind: stdout, op: regex, value: '(?m)^works [1-9]'}
      - {kind: stdout, op: regex, value: '(?m)^needs-port [1-9]'}
      - {kind: stdout, op: regex, value: '(?m)^documented-workaround [1-9]'}
      - {kind: stdout, op: regex, value: '(?m)^out-of-scope [1-9]'}
      - {kind: stdout, op: regex, value: '(?m)^rows ([6-9]|[1-9][0-9]+)$'}
    text: |-
      The four disposition tokens are all used:
      at least six disposition mentions across the table (each of the six surface classes carries one)
    unmatched: ['That each of the six surface classes has a row. The command counts the rows, not the classes (reviewer).']
  - id: "3"
    class: host
    run: grep -q 'inject-resident-rules.sh' docs/streams/windows-port/portability-audit.md && head -1 plugins/assay/hooks/inject-resident-rules.sh | grep -qF '#!/bin/bash' && grep -qF 'bash \"' plugins/assay/hooks/hooks.json
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **Dereferencing — the audit's hook fact is TRUE against the tree** (not just asserted):
      the doc names the hook, and the hook really is `#!/bin/bash` invoked via a `bash \"…"` command string (the JSON source carries the quote backslash-escaped, so the fixed-string needle is `bash \"`)
  - id: "4"
    class: host
    run: grep -q 'rosterconfig' docs/streams/windows-port/portability-audit.md && grep -qF '.config/assay' tools/desk/internal/deskkit/rosterconfig.go
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **Dereferencing — the config-home fact is TRUE**:
      the doc cites the const, and the const really carries `~/.config/assay`
  - id: "5"
    class: host
    run: grep -q 'pre-push' docs/streams/windows-port/portability-audit.md && grep -qF '/opt/desk-tools/bin/deskpushguard' tools/desk/hooks/pre-push
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '**Dereferencing — the push-guard shim fact is TRUE**:'
  - id: "6"
    class: host
    run: grep -cE -e 'windows-port/0[1-5]' -e 'follow-up' docs/streams/windows-port/portability-audit.md
    expect:
      - {kind: stdout, op: '>=', value: '6'}
    text: |-
      Every triage row names an owning brief or issue:
      each disposition points somewhere it is owned
    unmatched: ['That every row names an owner. The command only counts the lines that name a brief, and some rows say `n/a` in the column for the owner (reviewer).']
  - id: "7"
    class: host
    run: grep -qiF -e 'winsock' -e 'registry hive' docs/streams/windows-port/portability-audit.md
    expect:
      - {kind: exit, op: ==, value: "1"}
    text: '**Positive control** — a fabricated surface is NOT in the audit:'
  - id: "8"
    class: host
    run: statusgen --root . --consumers windows-port/02
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **Consumers routing corroborated by the diff** (run on the implementer's branch):
      the `consumers:` claim (the audit doc is created here) is proved by the branch diff
---

# Brief 02 — Portability audit: enumerate + triage the shell-assuming surfaces

## Context

files:
- **create** `docs/streams/windows-port/portability-audit.md` (planned) — a triage table plus a short recommendation per class. This is a documentary deliverable; it changes no code.

facts:
- **The binaries are out of scope — do not re-audit them.** `statusgen` and everything under
  `tools/**` are plain Go argv CLIs (measured, `harness-portability`, 2026-08-07). They
  cross-compile and run on Windows (brief 01 proves it). This audit covers the DELIVERY + GLUE
  layer only.
- **The surfaces to triage, with their starting facts** (verify each against the live tree —
  the reviewer will):
  - **SessionStart hooks** — `plugins/assay/hooks/inject-resident-rules.sh` and
    `inject-board-state.sh`, both `#!/bin/bash`, depend on `jq`, invoked from
    `plugins/assay/hooks/hooks.json` as `bash "${CLAUDE_PLUGIN_ROOT}/hooks/…"`. Windows Claude
    Code has no `bash`/`jq` by default. **The `hooks.json` `bash "…"` command string is the hard
    edge** — it is the load-bearing SessionStart mechanism (the resident rules arrive through it).
  - **Push guard shim** — `tools/desk/hooks/pre-push`, `#!/bin/sh`, `exec
    /opt/desk-tools/bin/deskpushguard "$@"`. The GUARD is compiled Go (portable); the SHIM and
    the absolute `/opt/desk-tools/bin` path are POSIX-only. Installed via `core.hooksPath` into
    `.githooks/pre-push`.
  - **Install path** — `sudo make desk-install` → root-owned `/opt/desk-tools/bin`; a POSIX
    Makefile target. (Its replacement is brief 03; this audit records WHY it needs replacing.)
  - **Config home** — hardcoded `~/.config/assay/…` (`rosterconfig.go:253` const;
    `roster.env`, `apps.env`, `claims/`, `writeguard-shared-ok`). `expandHome`
    (`appconfig.go:34`) handles only a literal `~/` via `os.UserHomeDir()`; there is no
    `%APPDATA%` / `XDG_CONFIG_HOME` branch (one XDG branch exists only in `publicbless.go`).
    On Windows `os.UserHomeDir()` returns `%USERPROFILE%`, so `~/.config/assay` resolves to
    `C:\Users\<u>\.config\assay` — it *works*, but it is not the Windows-idiomatic `%APPDATA%`.
  - **Desk verbs that shell out** — ~64 `exec.Command("git"|"gh"|…)` sites. `git`/`gh` exist on
    Windows; the triage question is whether any site assumes a POSIX-only invocation (a `/bin/sh
    -c`, a `/`-rooted path, a `sh`-only pipeline).
  - **Path separators** — `filepath.Separator` is used in a few spots
    (`tools/desk/cmd/writeguard/guard.go`); the risk is hardcoded `"/"` string-building elsewhere.
  - **`/tmp`** — shell scripts default `${TMPDIR:-/tmp}` (e.g.
    `plugins/assay/scripts/inbound-monitor.sh`); Go code should use `os.TempDir()`.
- **The triage vocabulary is fixed at four tokens**, one per surface row:
  `works` (runs on native Windows as-is) · `needs-port` (must change to run on Windows) ·
  `documented-workaround` (cannot be made native cheaply; ship a stated manual step, e.g.
  "install Git-Bash for the SessionStart hook") · `out-of-scope` (not part of the Windows claim,
  e.g. the container entrypoint).
- **This is an audit, not a fix.** No surface is ported here; each row states the disposition and
  points at the owning brief (03 for install, 04 for CI, or a follow-up issue) where the port
  lands.

## Ground rules
- NEVER git push / trigger workflows / run mutating infra commands. Commit only per the task
  instructions.
- Stop at `implemented` — you do not set verified/done, and you port nothing here.
- Every `works` / `out-of-scope` disposition needs a one-line REASON — an unreasoned token is not
  a triage.
- If a surface's disposition is genuinely undecidable without the install-fork ruling, record it
  as `needs-port (disposition depends on the install-fork ruling)` rather than guessing.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task

1. Sweep the repo for every shell-assuming / path-assuming surface in the delivery+glue layer.
   Minimum coverage: the six classes in `facts:` (hooks, push-guard shim, install path, config
   home, shell-out verbs, path separators + `/tmp`). Pair every absence-grep with a positive
   control.
2. Build the triage table in `docs/streams/windows-port/portability-audit.md` (planned):
   `| Surface | File(s) | Assumes | Disposition | Owner | Note |`, one row per surface, the
   Disposition drawn from the four-token vocabulary.
3. Add a short **Recommendations** section: which surfaces MUST port for the end state (the
   install path + whatever the CI smoke touches), which get a documented workaround (the `bash`+`jq`
   SessionStart hooks are the likely candidate), and which are out-of-scope (the container
   entrypoint, the `.test.sh` suites).
4. State the **config-home recommendation explicitly** — keep `~/.config/assay` (works on Windows
   via `%USERPROFILE%`) vs add a `%APPDATA%` branch — with a recommendation and the one-line
   consequence of each, feeding 03/05.

## Verify (executable — no prose-only DoD items)


## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" requires a non-implementer. -->


**Note on row 3 (Verify-pattern correction, applied at re-review):** as first recorded, row 3's
third clause used the needle `grep -qF 'bash "'` (space then quote). That needle was written
against the JSON-*decoded* shell command string, not the raw JSON source bytes, so it could
never match: `hooks.json`'s on-disk bytes are `bash \"${CLAUDE_PLUGIN_ROOT}/…` — `bash`, a
space, a backslash, then a quote (the JSON escape for an embedded `"`). The needle is now
corrected to `grep -qF 'bash \"'` (space, backslash, quote), which matches the raw bytes, and
the row passes on its own terms (exit 0). Byte-confirmed via `python3` inspection of the raw
file. This was a defect in the Verify row's grep pattern, never in `portability-audit.md`'s
content — the underlying fact the row exists to prove (the hook is `#!/bin/bash`, invoked from
`hooks.json` via a `bash \"…"` command string) was independently true throughout and is what
the audit doc states. No product file (`hooks.json` included) was edited; the correction touches
only this brief's Verify/Evidence rows, keeping the deliverable a documentary one.
### Non-implementer verifier run — VERIFY: PASS — 2026-09-04 opus-4.8[1m]-verifier (verify-desk dispatch), merged main 4e500df

Runner != implementer. Offline on darwin (KUBECONFIG=/dev/null). gate: model, risk {all no}, irreversible: no. PR #323 (three documentation files, no code/config).


**VERIFY: PASS** — all 8 rows observed on merged main match Expect (incl. the positive control and the dereferencing rows 3-5 proving the audit's hook/config-home/push-guard facts hold against the live tree). No row required Windows or live infra.

**RISK-VALUE: N/A** — enumeration over PR #323 (three Markdown files, no code) found no literal constant/threshold/binding; the only fixed values are the four triage vocabulary tokens (label strings); publishing an audit doc is reversible, no constant to derive.

## Review
Gate: **model** (from frontmatter). All four risk answers are `no` — this is a documentary
triage, no code changes. The dereferencing rows (3-5) are the point of the review: the reviewer
confirms the audit's load-bearing facts hold against the live tree, so a confident-but-wrong
triage cannot pass as a well-formed one. The reviewer also checks the four-token vocabulary is
used consistently and every disposition carries a reason and an owner.
