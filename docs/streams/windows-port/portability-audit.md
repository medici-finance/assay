---
brief: windows-port/02
title: Portability audit — the shell-assuming / unix-only surfaces, triaged
status: implemented
---

# Portability audit — enumerate + triage the shell-assuming surfaces

This is the map `windows-port/03` (install path), `windows-port/04` (Windows CI leg), and
`windows-port/05` (adoption-doc delta) all read. It covers the **delivery + glue layer**
only: `statusgen` and everything under `tools/**` are plain Go argv CLIs, already measured
as harness-agnostic (`docs/streams/harness-portability/README.md`, 2026-08-07) and proven to
cross-compile for Windows (`windows-port/01`) — this audit does not re-measure the binaries.

Every row below was checked against the live tree at the commit this file is added on
(`origin/main` merged in), not carried forward from an earlier survey without re-verifying.
Two of the starting facts handed to this brief needed a correction on dereference — noted
inline where they occur.

Disposition vocabulary (fixed, four tokens): **`works`** (runs on native Windows as-is) ·
**`needs-port`** (must change to run on Windows) · **`documented-workaround`** (cannot be made
native cheaply; ship a stated manual step) · **`out-of-scope`** (not part of the Windows
claim).

## Triage table

| Surface | File(s) | Assumes | Disposition | Owner | Note |
|---|---|---|---|---|---|
| SessionStart hooks | `plugins/assay/hooks/inject-resident-rules.sh`, `inject-board-state.sh`, wired via `plugins/assay/hooks/hooks.json` (`"command": "bash \"${CLAUDE_PLUGIN_ROOT}/hooks/…\""`) | `#!/bin/bash` interpreter, `jq` on PATH; both invoked as `bash "…"` from `hooks.json` | `documented-workaround` | follow-up windows-port/05 (adoption doc names the workaround) | Windows Claude Code ships no `bash`/`jq` by default. `hooks.json`'s `bash "…"` command string is the load-bearing SessionStart mechanism (delivers the resident operating rules) and is itself POSIX-only — rewriting it to a portable invocation is a plugin-host-level change, not a per-hook fix, so the cheap near-term answer is a documented prerequisite (Git-Bash/WSL provides `bash`+`jq`) rather than a port. Revisit if the plugin host ever supports a per-OS hook command. |
| Push-guard shim | `tools/desk/hooks/pre-push` (installed by `make desk-hook-install` into `.githooks/pre-push`, activated via `core.hooksPath`) | Was `#!/bin/sh`; `exec /opt/desk-tools/bin/deskpushguard "$@"` — a hardcoded POSIX absolute path | `works` | windows-port/12 (closed) | Closed by `deskpushguard hook-install` (`tools/desk/cmd/deskpushguard/hookinstall.go`): the sh shim now resolves the guard binary via `command -v deskpushguard` (PATH, no baked-in install path) instead of the old `/opt` literal, and on a windows target it ALSO writes a `pre-push.cmd` pair calling `deskpushguard.exe` from PATH — the `.cmd`/`.ps1` equivalent this row used to call for. `make desk-hook-install` and `scripts/build-windows.ps1`'s `Target-DeskHookInstall` both call the new subcommand (falling back to the old verbatim-copy behaviour only when `deskpushguard` has not been built yet). `deskpushguard` itself was already compiled Go and portable per `windows-port/01`; only the shim needed the fix. |
| Install path | `Makefile` `desk-install` target (`SHELL := /bin/sh`, `su "$build_user" -c …`, `install -o root -g 0 -m 0755 … /opt/desk-tools/bin`); `INSTALL_DIR := /opt/desk-tools/bin` | POSIX `make`, `/bin/sh`, `su`, POSIX file ownership (`-o root -g 0`), a root-owned `/opt` tree | `needs-port` | windows-port/03 | `sudo make desk-install` has no Windows analogue: no `sudo`/`su`, no `/opt`, and POSIX file-mode/ownership bits don't map to Windows ACLs. This is the surface windows-port/03's PowerShell-vs-Go-installer fork exists to replace; this audit records *why* it needs replacing, not which fork wins. windows-port/12 closed the two SIBLING needs-port rows this audit found baked into the same `/opt/desk-tools/bin` assumption (the push-guard shim, `deskrelease`'s desktoken path) without touching this row — `scripts/build-windows.ps1` already ships the PowerShell fork of the install target itself, which this row still tracks. |
| `deskrelease`'s desktoken path | `tools/desk/cmd/deskrelease/github.go` — was `const deskTokenPath = "/opt/desk-tools/bin/desktoken"` | Same hardcoded `/opt/desk-tools/bin` absolute path as the install target, baked into a second binary as a Go string constant (not just the shim/Makefile) | `works` | windows-port/12 (closed) | Closed by `resolveDeskTokenPath` (`tools/desk/cmd/deskrelease/github.go`): resolves the co-located `desktoken`/`desktoken.exe` binary next to the running `deskrelease` binary (`os.Executable()`'s own directory — every install path this repo ships installs the two together), falling back to a PATH lookup only when no co-located binary is found. No hardcoded absolute literal, unix or otherwise, and no widening of the original "a substituted binary would have to already control the install directory" property the hardcoded path was defending. |
| Config home | `tools/desk/internal/deskkit/rosterconfig.go:253` — `const configHomeFile = "~/.config/assay/roster.env"`; `appconfig.go:34`'s `expandHome` (only expands a leading `~/`, via `os.UserHomeDir()`) | `~/`-relative config path; no `%APPDATA%` branch in the main config-home resolver | `works` | n/a (recommendation below feeds windows-port/03 and /05) | `os.UserHomeDir()` returns `%USERPROFILE%` on Windows, so `~/.config/assay` resolves to `C:\Users\<u>\.config\assay` — it runs, it is just not the Windows-idiomatic `%APPDATA%\assay` location. Runs as-is; see the config-home recommendation below for whether to leave it or branch. |
| Config-home XDG branches | `tools/desk/cmd/writeguard/main.go:218` (`sentinelPath`) | `$XDG_CONFIG_HOME`, falling back to `~/.config/assay/…` | `works` | n/a | **Correction to the brief's starting fact, updated after desk-tools/18**: the brief states "one XDG branch exists only in publicbless.go". When this audit was first run against the live tree there were **two** XDG-aware call sites — `tools/desk/cmd/writeguard/main.go` and the sentinel file publicbless.go — both falling back to the same `~/.config/assay` path `expandHome` uses. desk-tools/18 has since retired the per-repo sentinel (publicbless.go deleted), so `tools/desk/cmd/writeguard/main.go` is now the **sole** XDG-aware call site. It has no `%APPDATA%` branch. Functionally `works` (same reasoning as the config-home row); windows-port/03/05 should treat XDG-awareness as already-present at that one site rather than absent. |
| Desk verbs that shell out (git/gh) | ~94 non-test `exec.Command("git"\|"gh", …)` call sites across `tools/desk/**` and `statusgen/**` (19 in `tools/desk` alone were sampled directly) | `git`/`gh` on PATH, invoked via argv arrays (no shell interpolation) | `works` | n/a | Both `git.exe` and `gh.exe` ship as native Windows binaries and every sampled site passes an argv slice to `exec.Command`, not a shell string — no `/bin/sh -c` wrapping, no `/`-rooted path baked into the git invocation itself. A separate, already-tracked migration (`tools/desk/scripts/count-git-exec.sh`, "desktools-go-git migration") is independently driving direct `exec.Command("git", …)` sites toward a shared `internal/gitexec` seam; that migration is orthogonal to Windows portability (it is about spawn-site consolidation, not OS assumptions) and needs no coordination here. |
| Desk verbs that shell out (`sh`/`bash`) | `tools/desk/cmd/verifyloop/verdictrun.go:42` (`shellExec`, `exec.Command("sh", "-c", command)` — runs every Verify-row command); `statusgen/mergecheck.go:316` (`execOverTree`, `exec.Command("sh", "-c", cmdline)`); `tools/desk/cmd/muhar/main.go:215` (`exec.Command("sh", "-c", s.Test)`, operator-supplied test command); `tools/desk/cmd/scanloop/monitor.go:311` (`exec.Command("/bin/bash", …)`, hardcoded interpreter path running `inbound-monitor.sh`) | A `sh`/`bash` interpreter on PATH (or, for scanloop, literally at `/bin/bash`) | `needs-port` | windows-port/04 (the CI-leg brief is the one that runs Verify rows and the inbound-monitor lane on the Windows runner) | This is the sharpest edge in the "desk verbs that shell out" class: `verifyloop`'s `shellExec` is how EVERY Verify-row command in every brief on this stream (including this brief's own table) actually executes — if `windows-port/04`'s Windows CI leg exercises `verifyloop`, `sh` must be present on the runner (GitHub's `windows-latest` ships Git-for-Windows' `sh.exe` on PATH, so this may already be `works` in practice on that specific runner — 04 should verify PATH-presence directly rather than assume; if it must be exercised outside a Git-for-Windows-provisioned shell, it is a real `needs-port` to `os/exec` + a native shell resolver). `tools/desk/cmd/scanloop/monitor.go`'s hardcoded `/bin/bash` is a harder case: no PATH lookup at all, so it fails even on a runner that has `bash.exe` at a different location, unless windows-port/04 changes it to look up `bash` on PATH or the underlying `inbound-monitor.sh` gets a Go rewrite. |
| Path separators | `filepath.Separator` used correctly at 13 non-test call sites (`tools/desk/cmd/writeguard/guard.go`, `tools/desk/cmd/deskwt/deskwt.go`, `tools/desk/cmd/scanloop/adapter.go`, `tools/desk/cmd/scanloop/lane.go`, `tools/desk/internal/deskkit/migrate.go`, `tools/desk/internal/acp/policy.go`, `statusgen/fixturecorpus.go`, `statusgen/registerrefs.go`, `statusgen/linkcheck.go`, `tools/skillbench/main.go`); ~56 non-test sites build strings with a literal `"/" +` | Mostly `filepath.Join`/`filepath.Separator` for real filesystem paths | `works` | n/a | Sampled a representative set of the ~56 literal-`"/"` sites: every one sampled builds a semantic identifier (a `"owner/repo"` slug, a `"stream/NN"` brief id, a dispatch-ref namespace) rather than a filesystem path — those are correctly `/`-joined regardless of OS, since they are not paths. No hardcoded-`/`-as-path-separator site was found in non-test Go code; actual filesystem paths consistently go through `filepath.Join`/`os.UserHomeDir`. |
| `/tmp` | Shell scripts: `tools/create-fleet-gitlab.sh`, `tools/changelog/{aggregate_test,check_test,check,testdata/filename-only-check}.sh`, `plugins/assay/scripts/inbound-monitor.sh` all default `${TMPDIR:-/tmp}`; Go: `tools/desk/cmd/scanloop/plan.go:83` falls back to a literal `"/tmp"` when `$TMPDIR` is unset | `$TMPDIR` env var or a literal `/tmp` | `works` (Go site) / `documented-workaround` (shell sites, inherits their script's disposition) | windows-port/04 for the Go site's Windows behavior; n/a beyond the SessionStart-hooks row for the shell sites | The Go fallback (`tools/desk/cmd/scanloop/plan.go`) is reachable on Windows (Go sets `%TMP%`/`%TEMP%` into the process environment but not into `$TMPDIR`, so the `/tmp` literal fallback would fire) — low-risk (`filepath.Join(tmp, "assay-inbound-monitor")` still produces a syntactically valid, if non-idiomatic, path under `C:\`), but `os.TempDir()` is the idiomatic fix if `scanloop` is ever exercised natively on Windows (feeds windows-port/04's inbound-monitor-lane decision). The shell-script sites are downstream of whichever shell already gates them above — no separate disposition. |
| Container entrypoint | `containers/entrypoint.sh` (`#!/bin/sh`, shared boot for all five desk images) | A Linux container runtime | `out-of-scope` | out-of-scope (stream README: "a Windows container image" is explicitly out of scope) | Confirmed `#!/bin/sh`, POSIX-only, and deliberately so — the desk images are Linux images regardless of the host OS a human or CI runner uses. |
| Review-desk PR poller (**added by windows-port/11**, missed by this audit's first pass) | `plugins/assay/scripts/pr-monitor.sh` (374 lines, `#!/usr/bin/env bash`; shells `gh pr list`, `jq`, `awk`, `sort -n`, `mktemp`, `sleep`) | A `bash` interpreter plus `gh`, `jq` and POSIX text tools on PATH | `needs-port` | windows-port/11 | The review desk's queue monitor — the PR-side twin of `inbound-monitor.sh`, armed the same way (see the harness-Monitor row). It was absent from this table, so no brief owned its Windows story. Ported by windows-port/11 as `deskmonitor pr`; the script stays in the plugin tree as the parity oracle until windows-port/14 retires it. |
| Tick-summary emitter (**added by windows-port/11**) | `plugins/assay/scripts/tick-summary.sh` (184 lines; `grep -E`, `sed`, `tr`, `tail`) — the one executable form of the tick grammar (`plugins/assay/references/tick-contract.md`) that every desk role in tick mode validates its summary line with | A `bash` interpreter plus POSIX text tools | `needs-port` | windows-port/11 | Absent from this table. Ported by windows-port/11 as `desktick` (`regexp` / `validate` / `check`); `desktick regexp` prints the same published ERE the script prints, and a test pins the two strings equal while the script is kept. The command was later deleted because nothing called it; the Go grammar and that test are now `tools/desk/internal/tick`, which `cellctl` cadence uses, and a native caller is still needed before the script can go. |
| harness Monitor invocation path (**added by windows-port/11**) | The review desk arms `pr-monitor.sh` DIRECTLY behind the harness Monitor tool on the adopter's own machine (`plugins/assay/skills/pr-review-desk/SKILL.md` names the script by path), and the intake desk's inbound watcher reached `inbound-monitor.sh` through `scanloop`, which ran it with a hard-coded `/bin/bash` (`tools/desk/cmd/scanloop/monitor.go`) | The harness can execute a `.sh` file: a `bash` on the adopter's box | `needs-port` | windows-port/11 (the verbs and scanloop's arming) · windows-port/12 (the skill prose names the verb first) | The row this audit's `sh`/`bash` class only half-covered: it named scanloop's `/bin/bash` literal but not the harness path, which runs the same scripts with no desk binary in between. windows-port/11 makes scanloop arm `deskmonitor inbound` (a verb on PATH), keeps `--monitor <path.sh>` / `ASSAY_INBOUND_MONITOR` as an explicit parity mode that resolves `bash` from PATH, and leaves the skill prose to windows-port/12. |
| `jq` prerequisite (**added by windows-port/11**) | `plugins/assay/scripts/inbound-monitor.sh`, `pr-monitor.sh` (both refuse to start without `jq`); the SessionStart hooks (row above) | `jq` on PATH | `needs-port` | windows-port/11 (the pollers) · the SessionStart-hooks row keeps its own `documented-workaround` | No bootstrap, installer or release asset installs `jq` on any platform, and a native-Windows box has none. The pollers' `jq` use is JSON-to-lines rendering, replaced in-process by `encoding/json` in `deskmonitor`; the hooks' use is unchanged by this brief. |
| `.test.sh` suites | `containers/scripts/layer-secret-scan.test.sh`, `plugins/assay/scripts/inbound-monitor.test.sh`, `plugins/assay/scripts/assay-inbox.test.sh` | POSIX shell test harnesses for POSIX shell scripts under test | `out-of-scope` | out-of-scope | Test harnesses for shell scripts that are themselves `documented-workaround` (SessionStart hooks) or otherwise out-of-scope (container). Porting the tests without porting what they test is not a real deliverable. |

## Recommendations

**Must port for the end state** (feeds `windows-port/03`'s install path and whatever
`windows-port/04`'s CI smoke touches):

- ~~The push-guard shim (`tools/desk/hooks/pre-push`)~~ — **closed by windows-port/12**:
  `deskpushguard hook-install` now writes a PATH-resolving sh shim plus a `pre-push.cmd` pair
  on Windows; see the triage row above.
- The install path itself (`make desk-install`'s `SHELL := /bin/sh` + `su` + `/opt` target) —
  the whole reason windows-port/03 exists.
- ~~`deskrelease`'s `deskTokenPath` constant~~ — **closed by windows-port/12**: resolves the
  co-located desktoken binary next to the running deskrelease binary, falling back to a PATH
  lookup; see the triage row above.
- `verifyloop`'s `shellExec` (`sh -c`) if windows-port/04's Windows CI leg is meant to run
  actual Verify-row commands on that runner rather than only `statusgen --lint` — check
  PATH-presence of `sh` on `windows-latest` first (Git-for-Windows ships one) before assuming
  a code change is required.
- ~~`scanloop`'s hardcoded `/bin/bash` invocation~~ — **closed by windows-port/11**: scanloop arms
  the `deskmonitor inbound` verb from PATH; the script is reachable only through the explicit
  parity mode (`--monitor` / `ASSAY_INBOUND_MONITOR`), which resolves `bash` from PATH. The same
  brief ports `pr-monitor.sh` and `tick-summary.sh` (`deskmonitor pr`, `desktick`) and removes the
  pollers' `jq` prerequisite — the four rows it added above. `desktick` has since been deleted: nothing called it.

**Get a documented workaround** (no cheap native port; state the manual step and move on):

- The SessionStart hooks (`bash "…"` + `jq`) — the most likely candidate named in this
  brief's own facts, confirmed correct: the fix is a stated prerequisite (install Git-Bash,
  or run inside WSL for local dev only — never presented as the Windows claim itself), not a
  hook rewrite, because the load-bearing `hooks.json` command string is itself the POSIX-only
  edge and rewriting the plugin-host's hook-invocation mechanism is out of this stream's
  bound scope.

**Out of scope** (not part of the Windows claim, confirmed against the stream README):

- The container entrypoint and its Linux images (`containers/entrypoint.sh`).
- The `.test.sh` suites for shell scripts that are themselves out-of-scope or
  documented-workaround.

**Works as-is, no action needed:**

- The desk verbs' git/gh shell-outs (argv-based, no shell interpolation).
- `filepath.Separator`/`filepath.Join` usage for real filesystem paths.
- The config-home resolver's core behavior (`~/.config/assay` resolves via
  `os.UserHomeDir()` on Windows too) and the existing XDG branch (one, as of desk-tools/18 —
  see the Config-home XDG branches row above).

## Config-home recommendation

Two options, decided here so `windows-port/03` and `/05` don't each re-litigate it:

- **Keep `~/.config/assay`** (i.e., `%USERPROFILE%\.config\assay` on Windows), unchanged.
  **Recommended.** Consequence: zero code change, one config-home path across all three
  platforms (documented once in the adoption doc), at the cost of not matching native Windows
  convention (`%APPDATA%`) — but `%USERPROFILE%\.config\` is also what Git-for-Windows, many
  Node/Python CLIs, and WSL-adjacent tooling already use on Windows, so it will not read as
  foreign to the audience most likely to be running a CLI-first Windows install of this
  toolkit.
- **Add a `%APPDATA%` branch** (mirroring the existing `XDG_CONFIG_HOME` branch — one, as of
  desk-tools/18 — with a Windows-only `os.Getenv("APPDATA")` check ahead of the `~/.config`
  fallback in `expandHome`/`ConfigHomePath` and the remaining XDG call site). Consequence: matches native
  Windows convention, but adds a second config-home location that windows-port/05's adopter
  doc, every future support/debug instruction, and any human manually inspecting
  `~/.config/assay` on a Windows box must all know to check — a real ongoing cost, not a
  one-time one, for a config path a user only ever touches by following the adoption doc in
  the first place.

Recommendation: **keep `~/.config/assay`** — the win from matching `%APPDATA%` is small
(nothing here is a GUI app that Windows Explorer surfaces to an end user) and the ongoing
two-location cost is real. `windows-port/03` and `/05` should treat this as decided rather
than reopen it, unless the human gate in `windows-port/03` explicitly overrides it.
