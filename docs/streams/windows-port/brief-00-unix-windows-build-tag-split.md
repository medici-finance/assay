---
brief: assay:assay:windows-port:00
title: Build-tag split for the unix-only syscall sites in statusgen and desk-tools
why: >-
  The stream's founding premise — "the Go binaries are already portable, no source change
  needed" — was measured on 2026-08-07 and is now false. Today's main does not compile for
  windows at all: statusgen fails on a process-group kill and a Stat_t owner check, and
  internal/deskkit fails on flock, which 38 of the 39 desk-tools commands import. Until the
  source itself cross-compiles, brief 01 can add every windows target it likes to the release
  matrix and the release build will simply break. This brief makes the source build.
wave: 0
depends: []
unblocks: ["windows-port/01", "windows-port/08"]
effort: M
gate: model
gate-why: >-
  Recorded because this brief touches tools/desk/internal/deskkit/, which is on the
  security-path trigger list, and the four risk answers are nonetheless all "no" — the ruling on
  medici-finance/assay#322 set gate: model deliberately. The answers stand because nothing here
  changes what any control DOES on the platform that has it: the flock and the roster owner check
  keep their exact unix behaviour and error strings (Verify row 7 is the host test suite), the
  windows lock fails closed on contention, and the windows owner check is skipped LOUDLY rather
  than silently no-opped, with the portable group/world-writable mode check still enforced on
  both platforms. Nothing is published, no workflow is touched, and every change is a
  git-revertible source edit. If an implementer finds that compiling for windows would require
  weakening a control on unix too, that is the STOP condition in Ground rules, and the gate is
  re-derived rather than worked around.
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: [322]
schema: brief-v2
authored: 2026-09-02 by windows-port authoring session
sources:
  - "medici-finance/assay#322 (ruling ratified 2026-09-02): option (b) — author a new wave-0 brief for the source portability fix; windows-port/01 keeps its two-file scope and gains depends-on 00. The ruling names S-M effort and gate: model."
  - "medici-finance/assay#322 body: the reproduction — `GOOS=windows GOARCH=amd64 go build` failing in statusgen (gitinfo.go Setpgid/Kill, rosterconfig.go Stat_t) and in tools/desk (deskkit/claim.go Flock, deskkit/rosterconfig.go Stat_t)"
  - "freshness-checked 2026-09-02 @ origin/main c5498cf: both failures reproduce verbatim; `grep -rn --include='*.go' 'syscall\\.'` over statusgen + tools/desk returns 8 unix-only sites (5 flock, 2 Stat_t, 1 process-group kill) plus one portable signal.Notify site"
  - "docs/streams/windows-port/README.md (stream premise) and brief-01's `sources:` — both carry the stale 'no source change' claim sourced from harness-portability, measured 2026-08-07"
  - "tools/desk/go.mod @ origin/main: golang.org/x/sys v0.46.0 is already in the module graph (indirect, via go-git/go-winio), so the windows lock has a real API available without a new dependency; statusgen/go.mod requires only gopkg.in/yaml.v3 and must stay that way"
consumers:
  - "statusgen/gitinfo.go, statusgen/rosterconfig.go: fixed-here (split into _unix.go/_windows.go pairs)"
  - "tools/desk/internal/deskkit/claim.go, tools/desk/internal/deskkit/rosterconfig.go, tools/desk/internal/loopengine/lineagelock.go, tools/desk/cmd/deskpost/writeflow.go, tools/desk/cmd/deskevidence/writeflow.go, tools/desk/cmd/deskrelease/writeflow.go: fixed-here (all five flock sites move onto one shared deskkit helper; the deskkit owner check splits)"
  - "tools/desk/go.mod: fixed-here (golang.org/x/sys moves from the indirect block to the direct require block; the version and go.sum are unchanged)"
  - "docs/streams/windows-port/brief-01-release-build-matrix.md: follow-up windows-port/01 (01's Verify rows 5 and 6 become satisfiable once this lands; 01's premise sentence now points here)"
  - "docs/streams/windows-port/brief-02-portability-audit.md: out-of-scope (02 audits the delivery and glue layer — hooks, install path, config home, shell-outs — not the Go source this brief splits; nothing 02 reads changes here, so it is a wave-0 peer, not a consumer)"
version: 12
id: 381120b3-8be8-40a0-afb9-24d95d56dae0
files:
    - statusgen/procgroup_unix.go
    - statusgen/procgroup_windows.go
    - statusgen/rosterowner_unix.go
    - statusgen/rosterowner_windows.go
    - statusgen/gitinfo.go
    - statusgen/rosterconfig.go
    - tools/desk/internal/deskkit/filelock_unix.go
    - tools/desk/internal/deskkit/filelock_windows.go
    - tools/desk/internal/deskkit/rosterowner_unix.go
    - tools/desk/internal/deskkit/rosterowner_windows.go
    - tools/desk/internal/deskkit/claim.go
    - tools/desk/internal/loopengine/lineagelock.go
    - tools/desk/cmd/deskpost/writeflow.go
    - tools/desk/cmd/deskevidence/writeflow.go
    - tools/desk/cmd/deskrelease/writeflow.go
    - tools/desk/internal/deskkit/rosterconfig.go
    - tools/desk/go.mod
checks:
  - id: "1"
    class: host
    run: for f in statusgen/runner/group statusgen/tree/config tools/desk/internal/deskkit/filelock tools/desk/internal/deskkit/rosterowner; do test -f "${f}_unix.go" && test -f "${f}_windows.go" || { echo "MISSING pair $f"; exit 1; }; done; grep -q '^func ownGroup(' statusgen/runner/group_unix.go && grep -q '^func ownGroup(' statusgen/runner/group_windows.go && grep -q '^func ownFile(' statusgen/tree/config_unix.go && grep -q '^func ownFile(' statusgen/tree/config_windows.go || { echo "a pair no longer holds what it is for"; exit 1; }; echo OK
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: contains, value: OK}
    text: 'Every planned pair exists:'
  - id: "2"
    class: host
    run: 'n=0; for f in $(find statusgen tools/desk -name ''*_unix.go'' -o -name ''*_unix_test.go''); do for a in amd64 arm64; do I=$(cd "$(dirname "$f")" && CGO_ENABLED=1 GOOS=windows GOARCH=$a go list -e -f ''{{join .IgnoredGoFiles " "}}'' .) || { echo "COULD-NOT-CHECK go list for $f ($a)"; exit 2; }; case " $I " in *" $(basename "$f") "*) ;; *) echo "COMPILED ON windows/$a: $f"; exit 1;; esac; done; n=$((n+1)); done; test "$n" -gt 0 || { echo "VACUOUS: no _unix files found"; exit 1; }; echo "OK $n"'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '\AOK [1-9][0-9]*\n?\z'}
      - {kind: exit, op: unknown, value: "2"}
    text: |-
      — **Every `_unix.go` and `_unix_test.go` file is left out of the windows build** (the suffix alone does nothing — see `facts:`). Re-baselined 2026-10-06 (issue #2297): the row used to accept only the two literal spellings `//go:build unix` and `//go:build !windows` in a file's first five lines, so it reddened on `tools/desk/internal/cellcache/platform_unix.go` (added by #2234), whose `//go:build darwin \|\| linux` is a valid constraint that excludes windows. The row now asks the Go toolchain instead of matching a spelling: for every `_unix` file under statusgen and tools/desk it runs `go list` on the file's own package with `GOOS=windows` on BOTH arches rows 3 and 4 build (amd64 and arm64), and requires the file's name in that package's ignored-files list — the files the windows build leaves out because of their build constraints, test files included. Any constraint that keeps the file out of the windows build passes; a missing constraint, or one that still admits windows on either arch, fails. `CGO_ENABLED=1` is pinned because a cross-compile defaults cgo off, which would also drop an UNCONSTRAINED cgo file from the windows build and let it pass. `-e` keeps a package listable when every one of its files is excluded on windows; the row passes a file only on a POSITIVE listing, so a package load error can never pass it. The test-file form was added 2026-09-30 (issue #1454) because row 8 then excluded `_unix` test files by name too, and this row was what proved such a file was left out of the windows build. Since 2026-10-08 (issue #2297) row 8 asks `go list` itself and no longer depends on this row.
      n = the number of `_unix` files checked (32 at `11228951d`) — . Exit 1 printing `COMPILED ON windows/<arch>: <file>` for the first file the windows build includes; exit 1 printing `VACUOUS` when no `_unix` file is found (n = 0 never passes); exit 2 printing `COULD-NOT-CHECK` when `go list` itself fails, which is never a pass
  - id: "3"
    class: host
    run: cd statusgen && GOOS=windows GOARCH=amd64 go build -o /tmp/wp00-sg-amd64.exe . && GOOS=windows GOARCH=arm64 go build -o /tmp/wp00-sg-arm64.exe . && file /tmp/wp00-sg-amd64.exe /tmp/wp00-sg-arm64.exe
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^/tmp/wp00-sg-amd64\.exe: .*PE32.*MS Windows'}
      - {kind: stdout, op: regex, value: '(?m)^/tmp/wp00-sg-arm64\.exe: .*PE32.*MS Windows'}
    text: |-
      **Dereferencing — statusgen cross-compiles for both windows arches** (01's row 5, verbatim):
      each `file` line contains `PE32` and `MS Windows`
  - id: "4"
    class: host
    run: cd tools/desk && GOOS=windows GOARCH=amd64 go build -o /tmp/wp00-dt-amd64.exe ./cmd/deskpost && GOOS=windows GOARCH=arm64 go build -o /tmp/wp00-dt-arm64.exe ./cmd/deskpost && file /tmp/wp00-dt-amd64.exe /tmp/wp00-dt-arm64.exe
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^/tmp/wp00-dt-amd64\.exe: .*PE32.*MS Windows'}
      - {kind: stdout, op: regex, value: '(?m)^/tmp/wp00-dt-arm64\.exe: .*PE32.*MS Windows'}
    text: |-
      **Dereferencing — a representative desk verb cross-compiles for both windows arches** (01's row 6, verbatim + arm64):
      each `file` line contains `PE32` and `MS Windows`
  - id: "5"
    class: host
    run: cd tools/desk && GOOS=windows GOARCH=amd64 go build ./...; r=$?; echo "$r"; test "$r" -eq 0
    expect:
      - {kind: stdout, op: ==, value: "0"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **The WHOLE desk suite builds, not just one verb** (deskkit is imported by 38 of the 39 commands, so one verb is not proof): [command] — re-authored 2026-10-11 (issue #2297): the row used to end in the echo of the build status and so exited 0 whatever the build did, and the witness reads only the exit status for it; it now ends by testing the status it prints.
      Exit 1 when the build fails
  - id: "6"
    class: host
    run: cd statusgen && GOOS=windows GOARCH=amd64 go vet ./...; s=$?; echo "sg=$s"; cd ../tools/desk && GOOS=windows GOARCH=amd64 go vet ./...; d=$?; echo "dt=$d"; test "$s" -eq 0 && test "$d" -eq 0
    expect:
      - {kind: stdout, op: contains, value: sg=0}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **windows vet is clean in both modules.** Re-authored 2026-10-09 (issue #2297): the row used to open with a prose code span holding only the environment assignment for the target OS, which the witness runner executed on its own as a bare variable assignment, recording a pass on exit status without ever running go vet. It now leads with its command. Its exit status carries the verdict: each module's vet status is kept and the row ends by testing both, so it exits 1 when vet reports a problem in either module. Before that, the row ended in the echo of the second status and exited 0 whatever vet reported, and the witness reads only the exit status for this row.
      and `dt=0`, . Exit 1 when vet reports a problem in either module
  - id: "7"
    class: host
    run: 'GC=$(go env GOCACHE) && GM=$(go env GOMODCACHE) && GE=$(go env GOENV) && H=$(mktemp -d) && ( export HOME="$H" GOCACHE="$GC" GOMODCACHE="$GM" GOENV="$GE"; for s in tools/desk/internal/deskkit/claim.go tools/desk/internal/loopengine/lineagelock.go tools/desk/internal/deskkit/lockholder.go; do grep -qF ''TryLockExclusive('' "$s" && ! grep -qF ''syscall.Flock'' "$s" || { echo "NOT MOVED $s"; exit 1; }; done; for s in tools/desk/cmd/deskpost/writeflow.go tools/desk/cmd/deskevidence/writeflow.go tools/desk/cmd/deskrelease/writeflow.go; do grep -qF ''deskkit.AcquireAuditLock('' "$s" && ! grep -qF ''syscall.Flock'' "$s" || { echo "NOT MOVED $s"; exit 1; }; done; grep -qF ''runner.EndWhole(cmd, c.In)'' statusgen/cli/load.go && grep -qF ''ownFile(filepath.Dir(p)), ownFile(p)'' statusgen/tree/config.go && grep -qF ''checkFileOwner('' tools/desk/internal/deskkit/rosterconfig.go || { echo "NOT WIRED"; exit 1; }; echo "wired=OK"; cd statusgen; O=$(mktemp); s=0; for t in TestHeadsOfARemote TestHeadsWithoutARemote TestHeadsOutOfTime TestARosterOthersMayWrite; do go test -count=1 -v -run "^${t}\$" ./cli ./tree >> "$O" 2>&1 || s=1; done; echo "sg=$s"; [ "$s" -eq 0 ] || grep -e ''^--- FAIL'' -e ''^FAIL'' "$O"; sc=$(grep -c -e ''^--- PASS: '' "$O"); echo "sg-pass-lines=$sc"; cd ../tools/desk; P=$(mktemp); d=0; for t in TestAcquireConcurrentExactlyOneWinner TestAcquireContendedLockIsUnverifiableNotFree TestAcquireNeverAssumesFree_Source TestConfigHomePermissionsEnforced TestReplayLineageLockExcludesLiveSibling TestAuditLockIsHeldAcrossTheRemoteCall TestContendedLockTimesOutUnverifiable TestRehearsingAReleaseCannotLockOutTheRealOne; do go test -count=1 -v -run "^${t}\$" ./internal/deskkit/ ./internal/loopengine/ ./cmd/deskevidence/ ./cmd/deskrelease/ >> "$P" 2>&1 || d=1; done; echo "dt=$d"; [ "$d" -eq 0 ] || grep -e ''^--- FAIL'' -e ''^FAIL'' "$P"; dc=$(grep -c -e ''^--- PASS: '' "$P"); echo "dt-pass-lines=$dc"; test "$s" -eq 0 && test "$d" -eq 0 && test "$sc" -eq 4 && test "$dc" -eq 8 )'
    expect:
      - {kind: stdout, op: contains, value: wired=OK}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — **The unix suites still pass, and the call sites really moved onto the helpers.** Re-authored 2026-11-01 (issue #5014): the row used to run statusgen's whole root package (`go test ./...`) from the verifier's home, and two families of tests that have nothing to do with this split failed there: eleven autonomy gate-share tests that read the forge through `gh` and report `gh-failed` (issue #5014), and two skew tests that need `SG_OLD_BIN`, which only CI supplies (issue #4459). The tools/desk leg swept five whole packages, which also exposed the row to unrelated flakes (#2707). The row is now hermetic and discriminating. A `wired` leg first greps the claim, lineage and shared audit-lock owner for `TryLockExclusive(`, and the three audit callers for `deskkit.AcquireAuditLock(`, with no direct `syscall.Flock` in any of those paths, the deskkit roster file for `checkFileOwner(`, `statusgen/tree/config.go` for the `ownFile(` calls on the roster and its folder, and `statusgen/cli/load.go` for `runner.EndWhole(`, which ends the process group; it exits 1 on the pre-delivery base, where none of that exists. Then it runs ONLY the tests that exercise the split code on a unix host, selected by exact name, in throwaway-HOME subshells (the tools/desk suites write an audit log under the home directory, #1618; unix-like hosts only, as USERPROFILE is what a native Windows Go process reads): statusgen `TestHeadsOfARemote`, `TestHeadsWithoutARemote`, `TestHeadsOutOfTime` (the process-group kill: a read of the open branches that gets no answer in time says so, and its transport stops) and `TestARosterOthersMayWrite` (the mode check, on the file and its folder), which took the place of four tests that went with the old statusgen on 2026-12-25; deskkit `TestAcquireConcurrentExactlyOneWinner`, `TestAcquireContendedLockIsUnverifiableNotFree`, `TestAcquireNeverAssumesFree_Source` and `TestConfigHomePermissionsEnforced`; loopengine `TestReplayLineageLockExcludesLiveSibling`; deskevidence `TestAuditLockIsHeldAcrossTheRemoteCall` and `TestContendedLockTimesOutUnverifiable`; deskrelease `TestRehearsingAReleaseCannotLockOutTheRealOne`. Each name gets its own `go test -run` (a loop over the names, no RE2 alternation: a pipe cannot be written unambiguously inside a table cell, rule `rE2-literal-pipe`), and a failure of any one marks the leg red. The count of top-level `--- PASS:` lines per leg (4 and 8) makes a renamed, skipped or unbuilt test fail the row instead of passing an empty selection. The old `TestRegistryCoversCmdBinaries` / `TestReStampRecovery` count is dropped: it only proved the #555 skip was gone and is unrelated to this split. Every selected test is offline and uses only local git repositories and temp directories. Earlier re-baselines of this row: 2026-10-06, 2026-10-08 and 2026-10-09 (issue #2297).
      `sg=0`, `sg-pass-lines=4`, `dt=0`, `dt-pass-lines=8`, . Exit 1 printing `NOT MOVED <file>` or `NOT WIRED` when a call site is not on the helper (the pre-delivery base), or when either leg fails or a pass-line count differs
  - id: "8"
    class: host
    run: '(d=$(mktemp -d) || exit 2; trap ''rm -rf -- "$d"'' 0; go build -o "$d/check" tests/windows-port/unixsyscalls.go || { echo ''COULD-NOT-CHECK: build the syscall checker''; exit 2; }; "$d/check")'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: and `OK <count>` with a positive count. Exit 1 and `COMPILED ON windows/<arch>` for a real use in a Windows build or `VACUOUS` if no Unix-only uses are found. Exit 2 and `COULD-NOT-CHECK` when the source, toolchain or build selection cannot be read.
  - id: "9"
    class: host
    run: n=$(grep -rn --include='*.go' -E 'syscall\.(Flock|Kill|Stat_t|SysProcAttr\{Setpgid)' statusgen tools/desk | grep -c '_unix\.go:'); echo "$n"; test "$n" -ge 4
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: '>=', value: "4"}
    text: |-
      **Positive control for row 8** — the same grep WITHOUT the exclusion still finds the unix implementations, so row 8's clean result is a real absence and not a broken pattern: [command] Re-authored 2026-11-01 (issue #5014): the command ended in a bare `grep -c`, which exits 0 on any count from 1 up, so the Expect's `>= 4` was never tested (a base with one or two matches would have passed). It now keeps the count and ends by testing it.
      `>= 4` printed, (flock lock + unlock, the kill, the two `Stat_t` checks; 26 at `1bfcf9a4d`). Exit 1 below 4 (0 at the pre-delivery base).
  - id: "10"
    class: host
    run: (for w in GetNamedSecurityInfo evaluateRosterACL S-1-1-0; do grep -qF "$w" tools/desk/internal/deskkit/rosterowner_windows.go || { echo "MISSING $w"; exit 1; }; done) && echo wired=OK && (cd tools/desk && GOWORK=off go test ./internal/deskkit -run '^(TestEvaluateRosterACL)$' -count=1 -v) && (cd statusgen && GOWORK=off go test ./tree -run '^(TestWhoMayWriteAFileOnWindows)$' -count=1 -v)
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: wired=OK}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestEvaluateRosterACL \('}
      - {kind: stdout, op: regex, value: '(?m)^ *--- PASS: TestWhoMayWriteAFileOnWindows \('}
    text: exit 0, `wired=OK` and both PASS lines — both Windows paths read the owner and the access list of the file and refuse when others may write it (everybody or one other account), when there is no list, when the owner is unknown or another, and when an entry or an answer can't be read
  - id: "11"
    class: host
    run: f=statusgen/runner/group_windows.go; grep -q '^//.*process group' $f && grep -q '^//.*grandchild' $f && grep -q '^//.*stay behind' $f; r=$?; echo "$r"; test "$r" -eq 0
    expect:
      - {kind: stdout, op: ==, value: "0"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **The windows process-group caveat is written down where it is lost**: [command] — re-authored 2026-10-11 (issue #2297): the row used to end in the echo of the grep status and so exited 0 whether or not the caveat was there; it now ends by testing the status it prints. Re-pointed 2027-01-01 to the file that holds the Windows half since statusgen was rewritten: the comment there has to say that the process group does not end, and that a grandchild can stay behind. One of three words was enough before; now all three parts are asked for.
      Exit 1 when a part of the caveat is missing
  - id: "12"
    class: host
    run: grep -qF 'ErrLockBusy' tools/desk/internal/deskkit/filelock_windows.go; r=$?; echo "$r"; test "$r" -eq 0
    expect:
      - {kind: stdout, op: ==, value: "0"}
      - {kind: exit, op: ==, value: "0"}
    text: |-
      **The windows lock fails closed** — it can report busy, so a contended claim is refused rather than granted: [command] — re-authored 2026-10-11 (issue #2297): the row used to end in the echo of the grep status and so exited 0 whether or not the busy error was there; it now ends by testing the status it prints.
      Exit 1 when the busy error is missing
  - id: "13"
    class: host
    run: M=ca92fda79eb28afa72129578196fcf640c56053e && git merge-base --is-ancestor "$M" HEAD && BASE=$(git merge-base "$M^1" "$M^2") && ! git diff --quiet "$BASE" "$M^2" && git diff --quiet "$BASE" "$M^2" -- tools/desk/cmd/deskwt/prune.go
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: |-
      — `prune.go` **was left alone** (portable already; a needless split here is churn) — judged against the IMPLEMENTING diff itself, pinned at both ends to PR #373's merge commit `M`: its branch head `M^2` against `merge-base M^1 M^2` (= `310ef7087`, the branch's own base), so the row means the same thing on merged main as it did on the implementer's branch. Re-authored 2026-10-09 (issue #2297): the row used to open with prose code spans (a file name, then commit labels), so the witness runner took a prose span as the command and recorded could-not-run without executing anything; it now leads with its command. Re-authored 2026-11-01 (issue #5014): the row compared two fixed commits, so it gave the same answer on the pre-delivery base as on the delivered tree and could not tell delivery from no delivery. It now first requires `M` to be an ancestor of the checked-out `HEAD`, so it exits 1 on the base (the delivering merge is not in that tree's history) and passes only on a tree that contains the delivery. A shallow clone that cannot resolve `M` still fails at the git call, which is could-not-check, never a pass.
      the implementing diff is non-empty (the `!` leg: the pinned range is the real change, not a vacuous one) and `tools/desk/cmd/deskwt/prune.go` is not in it. Exit 1 if the implementation touched `prune.go`, or if `M` is not an ancestor of `HEAD` (a tree without the delivery); a checkout that cannot resolve `M` (a shallow clone) fails at `git merge-base` with a missing-object error, which is could-not-check, never a pass. _Re-written 2026-09-24 per #1651: the former `BASE=$(git merge-base origin/main HEAD)` resolves to `HEAD` itself on any merged checkout, so its diff was empty and it printed `0` whether or not the property held._
  - id: "14"
    class: host
    run: M=ca92fda79eb28afa72129578196fcf640c56053e && git merge-base --is-ancestor "$M" HEAD && BASE=$(git merge-base "$M^1" "$M^2") && ! git diff --quiet "$BASE" "$M^2" -- tools/desk/go.mod && git diff --quiet "$BASE" "$M^2" -- tools/desk/go.sum statusgen/go.mod statusgen/go.sum
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: ""}
      - {kind: exit, op: unknown, value: "128"}
    text: |-
      **No new dependency and no statusgen-module change** (same pinned range as row 13): [command] Re-authored 2026-11-01 (issue #5014): the row compared two fixed commits, so it gave the same answer on the pre-delivery base as on the delivered tree and could not tell delivery from no delivery. It now first requires `M` to be an ancestor of the checked-out `HEAD`, so it exits 1 on the base (the delivering merge is not in that tree's history) and passes only on a tree that contains the delivery. A shallow clone that cannot resolve `M` still fails at the git call, which is could-not-check, never a pass.
      `tools/desk/go.sum` and the whole statusgen module graph are untouched by the implementing diff. The `!` leg is the positive control: the same range DOES show `tools/desk/go.mod` changing (x/sys moving from the indirect to the direct block, row 14a), so a zero here is a real absence in the right range. Exit 1 if any of the three files changed, or if `M` is not an ancestor of `HEAD` (a tree without the delivery). _Re-written 2026-09-24 per #1651 — same vacuous-`BASE` defect as row 13._
  - id: 14a
    class: host
    run: M=ca92fda79eb28afa72129578196fcf640c56053e; git merge-base --is-ancestor "$M" HEAD || exit $?; BASE=$(git merge-base "$M^1" "$M^2"); b=$(git show "${BASE}:tools/desk/go.mod" | grep -c 'golang.org/x/sys v0.46.0 // indirect'); c=$(git show "$M^2:tools/desk/go.mod" | grep -c 'golang.org/x/sys v0.46.0'); echo "$c"; test -n "$BASE" && test "$b" -eq 1 && test "$c" -eq 1
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: "1"}
      - {kind: exit, op: unknown, value: "128"}
    text: |-
      **x/sys is still at the version it was already on** — the direct/indirect move is not a bump (same pinned range as row 13): [command] — re-authored 2026-10-11 (issue #2297): the bare count exited 0 on any count of one or more, so the witness passed a count the Expect rules out; the row now tests the count it prints. Re-baselined 2026-10-19 (issue #2297): the row used to count the version line in the working tree's `tools/desk/go.mod`, so it reddened (prints `0`) once #2707 moved `golang.org/x/sys` to v0.47.0 on purpose, long after and outside this brief's implementing change. The property is about the implementing diff, so the row now reads `tools/desk/go.mod` at both ends of the pinned range rows 13 and 14 use: the branch's own base must carry exactly one `golang.org/x/sys v0.46.0 // indirect` line (the version it was already on) and the implementing head exactly one `golang.org/x/sys v0.46.0` line (same version after the move). The printed count is the head's, as before. `${BASE}` is braced so a zsh runner does not read `:t` as a path modifier. Re-authored 2026-11-01 (issue #5014): the row compared two fixed commits, so it gave the same answer on the pre-delivery base as on the delivered tree and could not tell delivery from no delivery. It now first requires `M` to be an ancestor of the checked-out `HEAD`, so it exits 1 on the base (the delivering merge is not in that tree's history) and passes only on a tree that contains the delivery. A shallow clone that cannot resolve `M` still fails at the git call, which is could-not-check, never a pass.
      Exit 1 when the count is not exactly 1, when the base does not carry the v0.46.0 indirect line, when `M` is not an ancestor of `HEAD` (a tree without the delivery), or when `M` cannot be resolved (a shallow clone fails at `git merge-base`, could-not-check, never a pass)
  - id: "15"
    class: host
    run: 'M=ca92fda79eb28afa72129578196fcf640c56053e && git merge-base --is-ancestor "$M" HEAD && BASE=$(git merge-base "$M^1" "$M^2") && C=$(git diff --name-only "$BASE" "$M^2") && test -n "$C" && P=$(awk ''/^---$/{n++;next} n==1&&/^consumers:/{f=1;next} f&&/^[^ ]/{f=0} f&&/: fixed-here/'' docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md | sed -e ''s/^ *- "//'' -e ''s/: fixed-here.*//'' | tr '','' ''\n'' | tr -d '' '') && test "$(printf ''%s\n'' "$P" | grep -c .)" -eq 9 && (for p in $(printf ''%s\n'' "$P"); do printf ''%s\n'' "$C" | grep -qxF "$p" || { echo "NOT IN DIFF $p"; exit 1; }; done) && ! printf ''%s\n'' "$C" | grep -qxF docs/streams/windows-port/brief-02-portability-audit.md && grep -qE ''^depends:.*"windows-port/00"'' docs/streams/windows-port/brief-01-release-build-matrix.md'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: ==, value: ""}
      - {kind: exit, op: unknown, value: "128"}
    text: |-
      — **Consumers routing corroborated by the implementing diff** (same pinned range as row 13) — each `fixed-here` path in this brief's `consumers:` frontmatter is in the diff, the `out-of-scope` brief-02 is not, and the `follow-up` target brief-01 exists and depends on this brief. Re-authored 2026-10-09 (issue #2297): the row used to open with prose code spans (a routing word, a frontmatter key), so the witness runner took a prose span as the command and recorded could-not-run without executing anything; it now leads with its command. Re-authored 2026-11-01 (issue #5014): the row compared two fixed commits, so it gave the same answer on the pre-delivery base as on the delivered tree and could not tell delivery from no delivery. It now first requires `M` to be an ancestor of the checked-out `HEAD`, so it exits 1 on the base (the delivering merge is not in that tree's history) and passes only on a tree that contains the delivery. A shallow clone that cannot resolve `M` still fails at the git call, which is could-not-check, never a pass.
      all 9 `fixed-here` paths are in the implementing diff, `brief-02-portability-audit.md` (out-of-scope) is not, and brief-01's frontmatter `depends:` line names `windows-port/00` (anchored at line start, so brief-01's body prose quoting that key does not count). Exit 1 when `M` is not an ancestor of `HEAD` (a tree without the delivery), on the first `fixed-here` path missing from the diff (printing `NOT IN DIFF <path>`), on a frontmatter parse that yields other than 9 paths (so a broken extraction cannot pass by checking nothing), on a changed brief-02, or on a brief-01 that no longer depends on this brief. _Re-written 2026-09-24 per #1651: `statusgen --consumers` cannot corroborate this brief from its own implementing diff, even run at PR #373's head against its own base — the brief file is not in that diff (it was authored earlier, in `638c79494`), so without `--brief` the tool reports "no brief files in the diff … nothing to corroborate" and exits 0 on ANY tree, and with `--brief windows-port/00` it refuses COULD-NOT-CHECK (exit 2). The row now applies the tool's own per-routing checks (`corroborateBrief`, `statusgen/consumers.go`) directly to the pinned range._
  - id: Q2
    class: model
    target: 'Does the Windows lock work on native Windows? What settles it: one process holds the lock, a second one gets ErrLockBusy, and gets the lock after the release, recorded with the Windows version. The code reads right, but no run exists.'
---

# Brief 00 — Build-tag split for the unix-only syscall sites in statusgen and desk-tools

## Context

files:
- **create** `statusgen/procgroup_unix.go` (planned) + `statusgen/procgroup_windows.go` (planned) — the process-group kill helper `gitinfo.go` calls.
- **create** `statusgen/rosterowner_unix.go` (planned) + `statusgen/rosterowner_windows.go` (planned) — the file-owner check `rosterconfig.go` calls.
- **amend** `statusgen/gitinfo.go` — replace the inline `SysProcAttr`/`Kill` block with the helper call; drop the now-unused `syscall` import.
- **amend** `statusgen/rosterconfig.go` — replace the inline `*syscall.Stat_t` block with the helper call; drop the now-unused `syscall` import.
- **create** `tools/desk/internal/deskkit/filelock_unix.go` (planned) + `tools/desk/internal/deskkit/filelock_windows.go` (planned) — ONE exported advisory-lock helper for the whole module.
- **create** `tools/desk/internal/deskkit/rosterowner_unix.go` (planned) +
  `tools/desk/internal/deskkit/rosterowner_windows.go` (planned) — the deskkit owner check.
- **amend** `tools/desk/internal/deskkit/claim.go`, `tools/desk/internal/loopengine/lineagelock.go`, `tools/desk/cmd/deskpost/writeflow.go`, `tools/desk/cmd/deskevidence/writeflow.go`, `tools/desk/cmd/deskrelease/writeflow.go` — the five flock call sites move onto the deskkit helper; each site's retry loop, deadline, and error text stay byte-identical apart from the locking line and the busy-comparison.
- **amend** `tools/desk/internal/deskkit/rosterconfig.go` — owner check moves to the helper.
- **amend** `tools/desk/go.mod` — `golang.org/x/sys` moves out of the `// indirect` block (`go mod tidy` does this; the version does not change and `go.sum` is untouched).

facts:
- **eight-unix-only-sites-not-four**: `grep -rn --include='*.go' 'syscall\.' statusgen tools/desk`
  (2026-09-02 @ `c5498cf`, tests excluded) returns EIGHT blocking sites, not the four named in
  the reproduction on #322. The extra four are flock copies —
  `tools/desk/internal/loopengine/lineagelock.go` lines 63 and 78, `tools/desk/cmd/deskpost/writeflow.go` lines 117, 121 and 135,
  `tools/desk/cmd/deskevidence/writeflow.go` lines 52, 56 and 71, `tools/desk/cmd/deskrelease/writeflow.go` lines 115, 119 and 133. They are
  invisible in #322's transcript because the `tools/desk/internal/deskkit` package fails FIRST and every one of those
  packages imports it, so the compiler never type-checks them. Confirmed by
  `GOOS=windows go vet ./internal/loopengine/` and `GOOS=windows go vet ./cmd/deskpost/` (run from `tools/desk`), which each report only the
  deskkit errors.
- **prune.go-is-portable-do-not-touch**: `tools/desk/cmd/deskwt/prune.go:188` uses
  `signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)`. It appears on #322's affected-files
  list but does NOT block: `syscall.SIGINT` and `syscall.SIGTERM` are defined on windows
  (`GOOS=windows go doc syscall.SIGINT`). It needs no split and MUST NOT get one.
- **_unix.go-is-not-a-recognised-goos-suffix**: Go's implicit filename constraint recognises
  `_windows.go` but NOT `_unix.go` — `unix` is a valid `//go:build` TERM (Go 1.19+) and nothing
  more. Every `_unix.go` file created here therefore carries an EXPLICIT `//go:build unix` line;
  without it the file compiles on windows too and the split silently does nothing.
- **x/sys-is-already-in-the-desk-module-graph**: `tools/desk/go.mod` carries
  `golang.org/x/sys v0.46.0 // indirect` and `go.sum` has its entries, so
  `golang.org/x/sys/windows` (`LockFileEx`, `UnlockFileEx`, `LOCKFILE_EXCLUSIVE_LOCK`,
  `LOCKFILE_FAIL_IMMEDIATELY`, `ERROR_LOCK_VIOLATION` — all verified present at that version)
  is importable with no new dependency and no version bump. The ruling's documented-single-writer
  fallback is therefore NOT taken. `statusgen/go.mod` by contrast requires only
  `gopkg.in/yaml.v3`; its two splits need no import beyond the standard library and MUST NOT
  add one.
- **degradation-must-be-loud**: every windows variant here loses something a unix variant
  provides. The rule for all three is the same — the loss is stated in the code, at the place
  that loses it, in words an operator reads: a doc comment for the kill caveat, a printed
  `NOTICE:` line for the skipped owner check. A windows variant that silently returns `nil` where
  the unix one enforced something is the failure mode this brief exists to prevent.

## Ground rules
- NEVER git push / trigger workflows / run a release / run mutating infra commands. Commit only
  per the task instructions.
- Stop at `implemented` — you do not set verified/done.
- **Behaviour on unix MUST NOT change.** This is a compile-target split, not a redesign. Every
  unix code path keeps its current semantics, its current error strings, and its current retry
  timings; `go test ./...` on the host proves it. If a refactor would be tidier but changes a
  unix behaviour, do not do it here.
- **Never weaken a control to make windows compile.** The roster owner check exists so a file
  another account can write cannot name the accounts these tools trust. On windows it is SKIPPED
  and SAID OUT LOUD; it is never quietly turned into a no-op, and the group/world-writable mode
  check that precedes it stays on both platforms. If making the build pass would require
  removing a security check on unix too, STOP and escalate.
- **The lock must fail closed on windows.** A windows lock helper that cannot acquire returns the
  busy sentinel; one that errors for any other reason returns that error. It NEVER returns `nil`
  on failure — a silently-unlocked claim path is a double-dispatch, which is the exact fault
  `claim.go`'s comments say the lock exists to close.
- Do NOT touch `.github/workflows/**` — the release matrix is brief 01's two-file scope and needs
  a workflow-scoped credential this brief does not use.
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task

1. **statusgen process-group kill.** Extract `gitinfo.go`'s two lines
   (`cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}` and the `cmd.Cancel` closure calling
   `syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)`) into a helper — e.g.
   `killWholeProcessGroup(cmd *exec.Cmd)` — called from `listRemoteBranches` where the inline
   block is today.
   - `procgroup_unix.go` (`//go:build unix`): today's behaviour, verbatim, including the comment
     explaining WHY the group kill exists (orphaned `git-remote-<scheme>` helpers piling up).
   - `procgroup_windows.go` (`//go:build windows`): leaves `cmd.Cancel` at the exec default, which
     kills only the direct child. Its doc comment states the caveat plainly — on windows a hung
     remote-helper GRANDCHILD can outlive the timeout, and `cmd.WaitDelay` (unchanged, and set by
     the shared caller, not by either variant) is what still makes the deadline real for the
     caller. Name the windows job-object approach as the follow-up that would close it.
2. **statusgen owner check.** Extract `rosterconfig.go`'s `fi.Sys().(*syscall.Stat_t)` block into
   a helper — e.g. `checkFileOwner(path string, fi os.FileInfo) error`.
   - `rosterowner_unix.go` (`//go:build unix`): today's behaviour and today's two error strings,
     verbatim.
   - `rosterowner_windows.go` (`//go:build windows`): returns `nil`, and FIRST prints one
     `NOTICE:` line to stderr naming the path and saying the owner check is skipped because
     windows has no uid to compare (ownership there is an ACL question needing a different check),
     so the roster's trust rests on the group/world-writable mode check alone. Print it once per
     path, not once per call, if the call is hot.
   - The `mode&0o022` group/world-writable check ABOVE the extraction is portable Go and stays in
     `rosterconfig.go`, on both platforms.
3. **One shared file lock for the desk module.** Create the pair in `internal/deskkit` exporting
   two functions and one sentinel — e.g. `TryLockExclusive(f *os.File) error`,
   `UnlockFile(f *os.File) error`, and `ErrLockBusy`.
   - `filelock_unix.go` (`//go:build unix`): `syscall.Flock(int(f.Fd()), LOCK_EX|LOCK_NB)`,
     mapping `syscall.EWOULDBLOCK` to `ErrLockBusy`; `UnlockFile` is `LOCK_UN`.
   - `filelock_windows.go` (`//go:build windows`): `windows.LockFileEx(windows.Handle(f.Fd()),
     LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))`,
     mapping `windows.ERROR_LOCK_VIOLATION` to `ErrLockBusy`; `UnlockFile` is `UnlockFileEx` over
     the same one-byte range. Lock the same byte range both ways — a lock and an unlock over
     different ranges is a leak.
4. **Move all five flock sites onto it**: `tools/desk/internal/deskkit/claim.go`,
   `tools/desk/internal/loopengine/lineagelock.go`, and the three `tools/desk/cmd/*/writeflow.go` copies. At each site
   the only edits are the `syscall.Flock` call → `deskkit.TryLockExclusive`, and the
   `lerr != syscall.EWOULDBLOCK` comparison → `!errors.Is(lerr, deskkit.ErrLockBusy)`. The
   deadline, the 50ms sleep, the stale-lock message, and every `Unverifiable(...)` string stay
   exactly as they are.
5. **deskkit owner check**: same treatment as step 2, in
   `tools/desk/internal/deskkit/rosterowner_{unix,windows}.go`, preserving deskkit's own error
   strings (they differ slightly from statusgen's — do not converge them here).
6. **Leave `tools/desk/cmd/deskwt/prune.go` alone** — verified portable (see `facts:`). Do not add a split
   for it, and do not "tidy" its `syscall` import away.
7. Run `go mod tidy` in `tools/desk` so `golang.org/x/sys` sits in the direct require block.
   Confirm the version is still `v0.46.0` and `go.sum` is unchanged; if either moves, report
   NEEDS_CONTEXT rather than landing a dependency bump inside a portability split.

## Verify (executable — no prose-only DoD items)

Rows 3 and 4 are `windows-port/01`'s Verify rows 5 and 6, moved here verbatim: they are the
dereferencing proof that the split actually produces windows executables, and 01 keeps its own
copies as its dereferencing check.

**Production-only observations (not Verify rows).** Three behaviours of this brief can only be observed on a native Windows host, and no row claims them: a contended `LockFileEx` run (the windows lock reporting `ErrLockBusy` while another process holds the byte range), the windows owner/ACL read against a real DACL, and the windows process-group caveat (a hung remote-helper grandchild outliving the timeout). The cross-compile and vet rows prove only that the source builds and vets for windows; the ACL, caveat and busy-error rows read the windows source and run the platform-neutral ACL evaluator test. Nothing built for windows is executed by any row. These three are could-not-check on every non-Windows runner, never a pass, and no row's verdict depends on them (the open question is #4131).


## Evidence
### Non-implementer verifier run — VERIFY: HELD (deliverable sound; row 7 blocked on the pre-existing deskkit red #555, row 8 a too-broad grep catching an unrelated comment) — 2026-09-06 opus-4.8[1m]-verifier (verify-desk dispatch), merged main `5d20ff9`
Runner ≠ implementer. Isolated worktree off origin/main. Offline (`KUBECONFIG=/dev/null`). `gate: model`, all risk `no`. Impl commit `9109b41`.


`RISK-VALUE: DERIVED — windows lock byte-range (offsetLow=0, nBytesLow=1, offsetHigh=0) @ tools/desk/internal/deskkit/filelock_windows.go:29 (LockFileEx) + :43 (UnlockFileEx) — lock and unlock cover the IDENTICAL 1-byte range at offset 0 (standard whole-file advisory lock); equal ranges are the sole correctness requirement (a mismatch = lock leak → double-dispatch) and they match. Companion fail-closed flags LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY @ :28 mirror syscall.LOCK_EX|LOCK_NB @ filelock_unix.go:26 — contention refuses (ErrLockBusy), proven by row 12. The 0o022 mode mask, the 60s lock deadlines, and x/sys v0.46.0 are preserved byte-identical (rank last).`
**VERIFY: HELD — deliverable sound, blocked on two EXTERNAL row-failures.** Rows 1-6, 9-15 PASS: the source cross-compiles for both windows arches in both modules, GOOS=windows vet clean, unix lock/owner/procgroup behaviour preserved byte-for-byte, all three windows degradations loud, the windows lock fails closed. Row 7 fails only on the pre-existing #555 deskkit whole-module red (same blocker as desk-tools/09) — could-not-check for this brief. Row 8 fails only because its grep is too broad and catches a comment in a _windows.go file from unrelated commit 763d46c (no real leak) — a row re-baseline. Held at `implemented` for consistency with dt09; flips once #555 is fixed (row 7) and row 8's grep is tightened. Not a change-failure (no defect in the brief) — no bug, no CFR row; the two items are a #555 dependency + a row re-baseline.

<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

### Non-implementer verifier re-run — VERIFY: FAIL (stale Verify-row anchors, not a regression in this brief's own diff) — sonnet-5-verifier (verify-desk dispatch), @ merged main `ee79ed43e920d933e2dabd00d9b5c485ebf30f0b`, 2026-09-18

Runner ≠ implementer. Own detached temp worktree off origin/main (HEAD already at origin/main). Offline envelope observed (`KUBECONFIG=/dev/null`). No PR opened, no push, no status flip attempted. Brief's implementation commit `9109b4176` (PR #373).


Scope traceability: all 15 rows map 1:1 to Verify rows; rows 13-15's vacuous-on-post-merge shape is expected, not a defect.

RISK-VALUE: DERIVED — windows advisory-lock byte range (offsetLow=0, nBytesLow=1, offsetHigh=0) @ tools/desk/internal/deskkit/filelock_windows.go:29,43 — lock and unlock cover the identical range; a mismatch is the sole correctness failure mode named in this brief's own ground rules. Confirmed matching this pass. Fail-closed selection and error mapping mirror the unix side exactly, proven live by rows 7/12.
RISK-VALUE: N/A — enumeration over the rest of the diff found no other literal the diff itself introduces; unix signal semantics moved verbatim, the 0o022 mask predates this diff.

VERIFY: FAIL — held at implemented. 13/15 rows checked-clean. Rows 8 and 10 are both stale Verify-row anchors from later, unrelated commits (763d46ca8; a0152b54b/c30ea03e7) that superseded implementation details the rows literally check for — the underlying security intent is met or exceeded on current main (no real syscall leak; the windows owner-check is now full ACL enforcement, stronger than the original design). Not a regression in this brief's own diff, which passes cleanly against its own tree. Recommend re-baselining row 8's grep (exclude comment lines / already-excluded files) and either re-baselining row 10 to assert the ACL enforcement or retiring it as permanently superseded — a driver/coordinator call, not this verifier's. Not filed as a new issue this pass: this session's deskfile budget on medici-finance/assay is fully exhausted for the next ~21h (3 regular + 1 audited override already used today); recording here so it's visible for the next verify pass or another session to file.

### Non-implementer verifier run — VERIFY: BLOCKED — 13/16 pass, 3 could-not-check, 0 fail — 2026-09-23 claude-opus-4-8-verifier

Runner not the implementer. Own detached temp worktree cut off origin/main at the merged head
(HEAD == origin/main == 438dd26a3e95). Offline envelope observed (KUBECONFIG=/dev/null). No PR
opened, no push, no status flip. gate: model; all four risk answers `no`. Rows 8 and 10 run in
their 2026-09-22 re-baselined form (issue #1454). This brief's Verify table has no `check:ci`-classed
rows. Rows 13-15 (pinned-base diff + consumers routing) corroborate nothing on the fully merged tree
(BASE == HEAD, empty diff) and are could-not-check. Fresh classification pass; rows re-run from
scratch, not carried forward.


RISK-VALUE: DERIVED — windows advisory-lock byte range (reserved=0, nBytesLow=1, nBytesHigh=0, Overlapped offset=0) @ tools/desk/internal/deskkit/filelock_windows.go:29 (LockFileEx) and :43 (UnlockFileEx) — lock and unlock cover the IDENTICAL 1-byte range at offset 0 (the standard whole-file advisory lock). Equal lock/unlock ranges are the sole correctness requirement this brief's own ground rules name (a mismatch is a lock leak → double-dispatch); they match. The fail-closed selector LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY @ :28 mirrors syscall.LOCK_EX|syscall.LOCK_NB @ filelock_unix.go:26, and ERROR_LOCK_VIOLATION → ErrLockBusy @ :34-35 mirrors EWOULDBLOCK → ErrLockBusy @ filelock_unix.go:30-31, so contention refuses rather than silently granting — proven live by row 12.

RISK-VALUE: N/A — enumeration over the rest of this brief's own diff found no further introduced literal: the unix flock/kill/owner constants (LOCK_EX, LOCK_NB, LOCK_UN, SIGKILL, the 0o022 group/world-writable mode mask) moved verbatim from the pre-split sites and predate this diff, the 50ms retry sleep and 60s lock deadlines are preserved byte-identical (reversible operational knobs, rank last), and x/sys stays at v0.46.0 (row 14a). The World SID literal S-1-1-0 that row 10 now checks is not introduced by this brief's diff — it entered on later unrelated commits (#640/#641, #667) that superseded the original loud-skip stub with ACL enforcement; it is exercised and correct per row 10, but outside this brief's enumeration scope.

Rows 8 and 10 (re-baselined 2026-09-22) now pass; row 7 ran with the #555 `-skip` in place (`sg=0`, `dt=0`). Rows 13-15 are could-not-check on the merged tree (nothing to corroborate); no defect found in the deliverable.

### Verification — 2026-09-25 (assay-verifier-app[bot] @ 893cd6114b03 (claude-opus-5-5[1m]) (on-behalf-of human:ian))

Re-verify of this brief after the 2026-09-24 re-write of rows 13-15 (#1651, which moved them
onto PR #373's merge commit instead of a self-referential merge-base). Runner is not the
implementer; own detached worktree cut off origin/main at merged main
893cd6114b0382a1f71e6ef763c6601a5e19d270 (HEAD == origin/main). Offline envelope observed
(KUBECONFIG=/dev/null). gate: model; all four risk answers `no`. This brief has no
check:ci-classed rows and no row reads a sibling checkout.

**Execution witness.** statusgen built from this tree (`GOWORK=off go build`), then
`statusgen verifyrun --brief` run from the repo root. Its table is landed verbatim below;
exit 2. verifyrun lifts the FIRST backtick span of each Command cell, and seven of this
table's Command cells open with bold prose that itself contains a backticked token, so
verifyrun executed that token instead of the command: rows 2, 7, 8, 10, 13, 15 recorded
could-not-run (exit 127), and row 6 executed only `GOOS=windows` (exit 0, empty output),
so the row 6 witness pass is vacuous and is not counted. That is a check-definition defect
in the Verify table (commands not machine-extractable), not a finding about the deliverable.


**Direct runs of the seven mis-extracted rows** — the real command (the longest code span
in the cell), each in `bash -o pipefail -c` at the repo root on the same tree:


Combined: 14 of 16 rows meet their Expect on direct execution (1, 3, 4, 5, 9, 11, 12, 14,
14a by witness; 2, 6, 10, 13, 15 by direct run). Row 7 FAIL (dt=1, loopengine TestDrain under
host load, class #612) and row 8 FAIL (rc=0, stale anchor catching a build-constrained
_unix_test.go file). Neither failure is in this brief's diff; the deliverable itself (the
pairs, constraints, windows cross-compile, windows vet, fail-closed lock, ACL-enforced owner
check, pinned-range rows 13-15) checks clean.

Suggested amendments (for the desk to route): (a) move every leading backticked token out of
rows 2, 6, 7, 8, 10, 13, 15's Command cells (put the prose after the command, or de-backtick
it) so verifyrun lifts the real command; (b) row 8's exclusion should also drop
`_(unix|windows)_test.go` files (or any file whose line 1 is a //go:build unix constraint);
(c) row 7's loopengine leg stays red under load until #612 is fixed.

RISK-VALUE: DERIVED — TryLockExclusive / UnlockFile byte range (reserved=0, nBytesLow=1, nBytesHigh=0, offset 0 via a zero Overlapped) @ tools/desk/internal/deskkit/filelock_windows.go:29 (LockFileEx) and :43 (UnlockFileEx) — lock and unlock cover the IDENTICAL one-byte range at offset 0, the standard whole-file advisory lock; equal ranges are the only correctness requirement the brief's ground rules name (a mismatch leaks the lock and invites double-dispatch), and they match.

RISK-VALUE: DERIVED — lock flags = LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28, busy mapping ERROR_LOCK_VIOLATION → ErrLockBusy @ :34-35 — the exact windows analogue of LOCK_EX|LOCK_NB and EWOULDBLOCK → ErrLockBusy @ tools/desk/internal/deskkit/filelock_unix.go:26 and :30; non-blocking plus a busy sentinel, with every other error returned raw, is what makes a contended claim refuse rather than grant (fail closed, row 12).

RISK-VALUE: N/A — enumeration over the rest of the implementing diff (pinned range of PR #373) found no further INTRODUCED literal: the group/world-writable mask 0o022 (statusgen/rosterowner_unix.go:24, tools/desk/internal/deskkit/rosterowner_unix.go:23), Setpgid and SIGKILL (statusgen/procgroup_unix.go:21, :23), cmd.WaitDelay = time.Second (statusgen/gitinfo.go:115) and the 50ms retry sleeps (claim.go:185 and the three writeflow.go copies) moved verbatim from pre-split sites and are reversible operational knobs; golang.org/x/sys v0.46.0 (tools/desk/go.mod:14) is unchanged (row 14a); the World SID S-1-1-0 row 10 checks entered on later commits (#640/#641, #667), outside this diff.

**VERIFY: FAIL** — 9/16 rows pass by execution witness (row 6's witness pass is vacuous and not counted); 14/16 meet Expect on direct execution; rows 7 and 8 fail (environment load flake #612; stale row-8 anchor), and rows 2, 6, 7, 8, 10, 13, 15 are check-definition defects for the witness. No defect found in the deliverable. Status stays implemented; no flip.
### Non-implementer verifier run — VERIFY: FAIL — 15/16 rows by direct run, row 8 (stale anchor, #1454); rows 13-15 now self-proving (#1651 fixed by #1656) — 2026-09-30 claude-opus-5-5-verifier

Runner is not the implementer. Isolated worktree at merged main `43420f7ecd743f5c930dc479f54f5ef5ca7b82ed` (HEAD == the forge's `commits/main`). Offline, rows run directly in `bash -o pipefail`. No row is check:ci and none needs native Windows. `statusgen verifyrun --dry-run` (main-source build): exit 2, 9 pass, 7 could-not-run (rows 2, 6, 7, 8, 10, 13, 15 — the witness runs a prose code span, #1805), so no witnessed PASS is possible yet. Status stays `implemented`.


RISK-VALUE: DERIVED — LockFileEx / UnlockFileEx range = (0, 1, 0, zero Overlapped) @ tools/desk/internal/deskkit/filelock_windows.go:29 and :43 — argument order checked against the x/sys v0.46.0 signatures; lock and unlock cover the same one-byte range, so the lock cannot leak.
RISK-VALUE: DERIVED — flags = LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28, ERROR_LOCK_VIOLATION → ErrLockBusy @ :34-35 — mirrors LOCK_EX|LOCK_NB and EWOULDBLOCK → ErrLockBusy @ filelock_unix.go:26/:30; busy is refused, other errors return raw, so the lock fails closed.

Findings: (F1) #1651 is resolved by #1656 (a0b3c5218): the pinned range is the real 20-file implementing diff and every planted-defect variant fails. (F2, the FAIL) row 8's anchor predates `_unix_test.go` files; the use is build-constrained, so this is a stale row, not a surviving syscall — routed to #1454. (F3) seven rows still witness as could-not-run until #1805 is fixed for this brief. (F4) row 7 flakes under load on #612. (F5) the 0o022 mode check is unix-only on main; Windows enforces owner SID + DACL instead (#640/#641, #667), which row 10 asserts.
### Verification — 2026-10-01 (assay-verifier-app[bot] @ b7ca79ab798d (claude-opus-5-5[1m]) (on-behalf-of human:ian)) — VERIFY: PASS, 16/16

**What moved since the last run (2026-09-30, VERIFY: FAIL on row 8 only):** row 8 and row 2 were re-authored by #1880 (aaec59245, an ancestor of this tree). Row 8's exclusion now also drops the `_unix_test.go` / `_windows_test.go` forms. Row 2 now also requires an explicit build constraint on every `_unix_test.go` file, so the wider exclusion cannot hide an unconstrained file. The build-constrained cellctl policy-hang unix test file that reddened row 8 on 09-25 and 09-30 is now excluded, and row 2 proves it carries `//go:build unix`. No change to the deliverable code since the last run.

Runner is not the implementer. Detached worktree cut from refs/remotes/origin/main at merged main b7ca79ab798de5f2faa5861818e72fdb38616386, not shallow. Offline envelope (KUBECONFIG=/dev/null). go1.27.1 darwin/arm64 host. gate: model, all four risk answers `no`. No row is check:ci and no row needs native Windows. `statusgen verifyrun` was not used this pass. Its prose-span extraction defect (#1805) still makes rows 2, 6, 7, 8, 10, 13 and 15 could-not-run under the witness, so every row below was run directly, verbatim.


**Block R7: row 7's exact command, run from the repo root:**

```
cd statusgen && go test ./...; echo "sg=$?"; cd ../tools/desk && go test ./internal/deskkit/... ./internal/loopengine/... ./cmd/deskpost/... ./cmd/deskevidence/... ./cmd/deskrelease/... -skip '^(TestRegistryCoversCmdBinaries|TestReStampRecovery)'; echo "dt=$?"
```

**Block R7v: the verbose re-run behind row 7's skip audit:**

```
cd statusgen && go test -count=1 -v ./...; echo "sg=$?"; cd ../tools/desk && go test -count=1 -v ./internal/deskkit/... ./internal/loopengine/... ./cmd/deskpost/... ./cmd/deskevidence/... ./cmd/deskrelease/... -skip '^(TestRegistryCoversCmdBinaries|TestReStampRecovery)'; echo "dt=$?"
```

Result: `sg=0`, `dt=0`. statusgen shows 3101 PASS, 0 FAIL, 2 SKIP. The tools/desk packages show 4321 PASS, 0 FAIL, 19 SKIP.

**Scope traceability.** Every row above discharges the Verify row of the same number. The extra checks map to rows too:

- The `-v` skip audit and the check of the two tests row 7 skips both belong to row 7.
- The `-v` subtest count belongs to row 10.
- The unfiltered grep belongs to rows 8 and 9.

No verified work maps to no row.

**Findings, for the desk to route:**

- **F1: row 7's TEMPORARY skip has expired.** Row 7 says its `-skip` is removed once `internal/deskkit` is green again. Both tests it names now pass on this tree when run on their own:

  ```
  cd tools/desk && go test -count=1 -v ./internal/deskkit/ -run '^(TestRegistryCoversCmdBinaries|TestReStampRecovery)'
  ```

  Result: TestRegistryCoversCmdBinaries PASS, the one TestReStampRecovery-prefixed test PASS, package `ok`. The skip can now be dropped from row 7. Left in place, it is the "skip with no expiry" the row itself warns against.
- **F2: rows 13-15 are still self-proving.** They resolved the pinned PR #373 range, and BASE matched the stated 310ef7087.
- **F3: #1805 is still open for this brief.** Seven Command cells open with a prose code span, so `statusgen verifyrun` could not produce a witnessed PASS for them. This pass used direct runs only.
- **F4: the mode check has moved since the brief was written.** The group/world-writable 0o022 mode check now lives in the unix owner-check files, where the brief said it would stay in rosterconfig.go. Windows enforces the owner SID and DACL instead, which row 10 asserts. This carries over unchanged from the prior run's F5.
- **F5: no row shows the lock failing closed on real Windows.** Row 12 shows only that the busy sentinel is referenced, and no row exercises LockFileEx under contention on a Windows host. That is outside this brief's Verify table and is noted for the Windows CI leg (brief 04 / 14).

rows_passed=16 rows_total=16

RISK-VALUE: DERIVED — LockFileEx / UnlockFileEx range (reserved, nBytesLow, nBytesHigh) = 0, 1, 0 with a zero Overlapped (offset 0) @ tools/desk/internal/deskkit/filelock_windows.go:29 (lock) and :43 (unlock). Lock and unlock cover the identical one-byte range at offset 0, the standard advisory whole-file lock idiom. Equal ranges are the only correctness requirement the brief names, because a mismatch leaks the lock and reopens double-dispatch. Reversible by source edit.

RISK-VALUE: DERIVED — lock flags = windows.LOCKFILE_EXCLUSIVE_LOCK or windows.LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28, and busy mapping windows.ERROR_LOCK_VIOLATION to ErrLockBusy @ :34-35. This is the exact Windows analogue of syscall.LOCK_EX or syscall.LOCK_NB with EWOULDBLOCK mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_unix.go:26 and :30. Non-blocking plus a busy sentinel, with every other error returned raw and nil only on success, is what makes a contended claim refuse rather than grant (fail closed).

RISK-VALUE: N/A — the rest of the implementing diff (pinned range 310ef7087..ca92fda79^2) introduces no further literal. Enumerated and ranked below, all moved verbatim from pre-split sites or unchanged:

- mode mask 0o022 @ statusgen/rosterowner_unix.go:24 and tools/desk/internal/deskkit/rosterowner_unix.go:23
- Setpgid true and SIGKILL @ statusgen/procgroup_unix.go:21 and :23
- cmd.WaitDelay = time.Second @ statusgen/gitinfo.go:115
- 50 * time.Millisecond retry sleeps @ tools/desk/internal/deskkit/claim.go:185, tools/desk/cmd/deskpost/writeflow.go:134, tools/desk/cmd/deskevidence/writeflow.go:66 and tools/desk/cmd/deskrelease/writeflow.go:128. These are reversible operational knobs.
- golang.org/x/sys v0.46.0 @ tools/desk/go.mod:14, unchanged (row 14a)

The World SID S-1-1-0 that row 10 checks entered later (#640/#641, #667), outside this diff. Nothing is irreversible here: every change is a git-revertible source edit.

**VERIFY: PASS** — 16/16 rows meet Expect on direct execution against merged main b7ca79ab798d. No row is could-not-check for this brief's scope. gate: model. Status stays `implemented` in this batch: the only execution witness table for this brief (2026-09-25, at 893cd6114b03) predates the #1880 row changes and records rows 2, 7, 8, 10, 13 and 15 as could-not-run, and `statusgen verifyrun` was not used this pass. The `verified` close waits for a witnessed re-run on a Linux host (could-not-run rows disclosed under #1805).
2026-10-06 non-implementer re-verification on merged main 11228951d0a8 (rev-parse and the commits API agree; not shallow; go1.27.1 darwin/arm64, KUBECONFIG=/dev/null). Delivering PR #373 (merge ca92fda79eb2) is an ancestor. Since the last PASS at b7ca79ab798d only unrelated edits touched this brief's files; #2234 added a new `_unix` file that row 2 rejects. — VERIFY: FAIL, 15/16 (check-definition, #2297).


Advisory: go.mod now makes go-winio, cobra, viper, cast and pflag direct requires (#2147, #2141), outside this brief's pinned range; row 14a still holds.

RISK-VALUE: DERIVED — LockFileEx range (reserved, nBytesLow, nBytesHigh) = 0, 1, 0 at offset 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, UnlockFileEx = 0, 1, 0 @ :43 — lock and unlock cover the same one-byte range, the standard advisory whole-file lock; matching ranges are the only correctness requirement the brief names.
RISK-VALUE: DERIVED — flags = LOCKFILE_EXCLUSIVE_LOCK\|LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28, ERROR_LOCK_VIOLATION→ErrLockBusy @ :34-35 — exact analogue of LOCK_EX\|LOCK_NB with EWOULDBLOCK→ErrLockBusy @ filelock_unix.go:26/:30; non-blocking, busy sentinel on contention, other errors passed through, nil only on success (fails closed).
RISK-VALUE: DERIVED — owner binding `int(st.Uid) != os.Getuid()` @ statusgen/rosterowner_unix.go:40 and tools/desk/internal/deskkit/rosterowner_unix.go:39 — byte-identical move from the pre-split rosterconfig.go at 310ef7087, unix behaviour unchanged as the brief requires. All other values (Setpgid/SIGKILL, WaitDelay 1s, 50ms retry sleeps, x/sys v0.46.0) are reversible verbatim moves.

**VERIFY: FAIL** — check-definition: row 2's build-constraint regex rejects the valid `//go:build darwin || linux` on a file #2234 added later; not a regression in this brief's deliverable. Re-baseline tracked on #2297 (same class as #1454). Status stays implemented.
### 2026-10-07 desk dispatch — VERIFY: FAIL (windows-port/00 @ fe2217521989, 14/16 rows)

Non-implementer verifier re-run on merged main fe2217521989c9925a83e57c083fc11028990824 (includes #2307, merge a641efac9). Every row was run by hand at the repo toplevel; the witness dry-run (statusgen verifyrun v1.0.32) was also taken and agrees on rows 1-5, 7, 9, 11, 12, 14, 14a, but it extracted only a prose span for rows 6, 10, 13 and 15 (could-not-run, prose-led-command) and scored row 8 on exit status alone, so the hand runs below are the record.


#2297 (row 2 build-constraint regex) is resolved by #2307: row 2 now asks go list and passes (OK 32, both arches), and row 7 runs with the old exclusion removed and finds both formerly excluded tests (pass-lines=2). The two reds on this pass are both new since #2307 and both are in the check, not in the brief's deliverable: row 7 is a non-hermetic statusgen test from #2304 that reads DESK_LOOP, and row 8 is a stale exclusion anchor tripped by the GOOS-suffixed files from #2312.

Risk enumeration (trigger: the diff touches the deskkit security-path; risk metadata all no, not irreversible). Literals in the split: windows lock range offset 0 / length 1 (LockFileEx and UnlockFileEx args 0, 1, 0) at tools/desk/internal/deskkit/filelock_windows.go lines 29 and 43; group/world-writable mask 0o022 at statusgen/rosterowner_unix.go:24 and tools/desk/internal/deskkit/rosterowner_unix.go:23; World SID S-1-1-0 at statusgen/rosterowner_windows.go:62 and tools/desk/internal/deskkit/rosterowner_windows.go:81; WaitDelay one second at statusgen/gitinfo.go:115 (pre-existing, unchanged); golang.org/x/sys v0.46.0 at tools/desk/go.mod:19. All are git-revertible source edits; the top-ranked is the lock range, since a mismatch there would silently un-serialise the claim path (double dispatch). The mask 0o022 is exactly group-write 0o020 plus other-write 0o002, and S-1-1-0 is the well-known Everyone SID.

RISK-VALUE: DERIVED — windows lock range (offset, length) = (0, 1) @ tools/desk/internal/deskkit/filelock_windows.go:29 (unlock :43) — every locker of a lock file takes the same single byte at offset 0 exclusively with fail-immediately, so any two contenders collide on that byte and the second gets ERROR_LOCK_VIOLATION mapped to ErrLockBusy (fail closed); unlock names the identical range, so no lock leaks; Windows byte-range locks may extend past end of file, so a zero-length lock file still locks.

Filed: rows 7 and 8 are recorded on #2297 (check-definition; the original row 2 subject is resolved by #2307). The brief does not advance.

**VERIFY: FAIL**

### Non-implementer verifier run — 2026-10-08 assay-verifier-app[bot] @ aff2ef11c744 (claude-opus-5-5) (on-behalf-of human:ian)

Second verify pass of 2026-10-08, taken after #2392 merged. Subject: main aff2ef11c744e27bfd328ee4fc874139859dd152, confirmed equal to the forge's main by an independent API read; the delivering merge ca92fda79eb2 (#373) is an ancestor and the repository is not shallow. All sixteen rows were run by hand from the repository root (go1.27.1 darwin/arm64, no network or cluster contact), each command extracted mechanically from the Verify table. The desk re-ran rows 1, 2, 8, 9, 11, 12, 13, 14, 14a and 15 itself at the same sha: exit 0 each, with the same output. **No execution witness was written in this run**; the first bullet under the table says why, and the hand runs below are the record.


- **Why there is no witness.** Two separate reasons, either of which is enough.
  - Four rows do not lead with their command, read from the row text at the subject sha, and the witness runner treats them in two different ways. Rows 10, 13 and 15 open with a prose code span (NOTICE, prune.go and fixed-here). The runner flags each as prose-led and records could-not-run without executing anything, and lint prints a prose-led-command notice for exactly these three. Row 6 opens with GOOS=windows, and the runner does not flag it. A bare variable assignment is a valid shell command, so the runner executes it, gets exit 0 with empty output and records a pass on exit status alone; go vet never runs. That is the vacuous pass the 2026-09-25 witness row for row 6 above already records. The desk confirmed both behaviours with the same tool version on scratch copies of the table outside the worktree, one holding row 6 only and one holding rows 10, 13 and 15 only. The 2026-10-07 block above says the runner marked row 6 could-not-run along with the other three; for row 6 that does not match what the runner does, and this bullet supersedes it on that point. Rows 7, 8 and 9 now lead with their command. Until the four rows are re-authored command-first, a witness for this table leaves rows 10, 13 and 15 could-not-run and passes row 6 without executing its check, so it would not be a valid witness for every row. Recorded on #2297.
  - Rows 7 and 10 run go test over tools/desk packages, and those suites write an audit log under the runner's home directory. The hand runs pointed HOME at a throwaway directory, which held 14 audit lines afterwards. A witness run executes rows against the operator's real home, so those lines would have landed in the live log (#1618).
- **Rows 7 and 8 across #2392**, compared against the table before that change. Rows 2 and 9 changed in prose only; no other row changed.
  - Row 7: the command and the Expect are byte-identical before and after; three sentences of prose were appended. The fix is in statusgen test code: the package's test main now clears DESK_LOOP, and a new test re-runs the test binary with the variable set to pin that. No test was skipped, removed or loosened. This run had DESK_LOOP set to a verify loop, the exact condition of the 2026-10-07 red, and the row passed.
  - Row 8: re-authored, command and Expect both. Before, a grep that excused a hit by file name and always exited 0, with the verdict only in a printed rc line. After, the same grep followed by a go list question per file: is this file ignored on windows, on both amd64 and arm64. The exit status now carries the verdict, and an empty grep prints VACUOUS and exits 1 where it used to be the passing output. It is narrower in one respect: a file that carries a correct build constraint but not a platform-split name is now accepted, where the earlier row flagged it. That matches the row's own promise, which is about what the windows build compiles. No assertion was dropped, and row 9 is still the separate positive control.
  - Both rows were checked under mutation on a scratch copy outside the worktree. Row 8 exits 1 naming the file when the unix build constraint is removed from a split file, when an unconstrained file with a syscall use is added, when a real syscall use is put in a _windows.go file, and when a constraint excludes only one windows arch; it exits 0 when the added file is constrained to linux, and exits 1 printing VACUOUS on a tree with no Go files. For row 7 there were two mutations. With TryLockExclusive in tools/desk/internal/deskkit/filelock_unix.go made to return nil unconditionally, go test ./internal/deskkit/ -run 'Lock|Claim|Acquire' goes from ok to FAIL on four tests: TestAcquireContendedLockIsUnverifiableNotFree, TestAcquireStaleReclaimDoesNotDoubleGrant, TestBeaconStoreLockTimeoutDoesNotRunCallback and TestBeaconStoreKilledWriterLeavesCommittedJSONAndReleasesLock. The desk re-ran that mutation and got the same four; a fifth test outside the selector, TestBeaconStoreConcurrentProcessesPreserveFields, also goes from ok to FAIL under it. With checkFileOwner in statusgen made to return nil, go test . -run 'Roster|Owner|Perm' goes from ok to FAIL on TestConfigHomePermissionsEnforced. Both packages are in the row's package lists. These mutations were run on the covering tests, not on the whole row.
- **What this host does not observe.** Nothing built for windows is executed in this run. Rows 3 to 6 cross-compile and vet. Row 10 greps the two rosterowner_windows.go files and runs the portable ACL evaluator's table test; the code that reads the owner and the ACL from Windows is never called. Row 11 greps procgroup_windows.go for the written caveat; the process-group kill is never called. Like the windows lock named under RISK-VALUE below, these have no runtime observation here. A run on a Windows host is the missing observation for all three.

RISK-VALUE scope: all four risk answers are no and the item is not irreversible; the enumeration was done because the implementing diff touches tools/desk/internal/deskkit. It covered every added non-comment line of the Go files and tools/desk/go.mod in the implementing range (merge-base 310ef7087121 to the second parent of ca92fda79eb2, 20 files). The unix lock flags, the owner-uid comparison and the process-group kill are verbatim moves; the x/sys version is unchanged (row 14a). Line numbers are at the subject sha.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = (0, 1, 0) at offset 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock (0, 1, 0) @ tools/desk/internal/deskkit/filelock_windows.go:43 — checked against the pinned x/sys v0.46.0 signatures: reserved must be 0, the range is one byte at offset 0, and lock and unlock name the identical range. Every locker of a lock file contends for the same byte, so the second is refused. This is the value the brief's Task specifies.

RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28, and ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 — the analogue of LOCK_EX with LOCK_NB and EWOULDBLOCK mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_unix.go:26 and :30: exclusive, non-blocking, a busy sentinel on contention, every other error passed through, nil only when the lock was taken.

RISK-VALUE: NAMED, NOT DERIVED — runtime effect of both values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — the two derivations above are from the API contract and the source. No Verify row executes the windows lock, and this host cannot. A contended-lock test run on Windows is the missing observation.

**VERIFY: BLOCKED (no execution witness)** — 16 of 16 rows meet Expect by hand and no defect was found in the deliverable, but no valid witness can be written for this table yet (first bullet), so this run is recorded as a hold and not as a pass. The marker is deliberately not a pass marker. The board's verdict readers act on the last pass or fail marker, and a hand result with no witness should neither move this row out of the rework segment nor answer the 2026-10-07 fail marker above for a later close. Rows 7 and 8, the two rows that failed on 2026-10-07, both meet Expect in the table above.

**The board row is not changed by this run and stays `implemented`.** A verified row needs a witness for every Verify row, and this table cannot take a valid one yet (first bullet). Row 8 was also re-authored by the change that turned it green (second bullet), so the status change is left to a maintainer. Review notes recorded internally; maintainer follow-up required (#2392).
### Non-implementer verifier run — 2026-10-14 claude-opus-5-5 verifier at 946fd67330e5 (14/16 green; row 7 red on a flaky deskkit test from #2707, row 14a stale x/sys anchor after #2707; deliverable itself sound)

Verification-Attestation: medici-finance/assay#2936 run=ee6b566cc3a3389000ada8c185bf382e951f77ebdd35b9d019c24d5e9866445f source=946fd67330e5bbc6acc0fe3e0bbe9521d7786caa brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=strong

Fresh non-implementer pass on darwin/arm64 (go1.27.2, git 2.56.0), detached at merged main 946fd67330e5, admitted by the verifier pre-work check (rc 0). Rows ran as written; rows 3-4 wrote their .exe outputs to run scratch instead of /tmp. Every split this brief owns holds. Both reds trace to #2707 (merged 2026-10-14, after the last pass, outside this brief's diff): it bumped golang.org/x/sys to v0.47.0 (row 14a's anchor is now stale), and it added a second GO row to the reviewed tarball map, which the deskkit base-image pin test picks by ranging over a Go map, so the test is order-dependent (4/20 isolated runs fail). A second row-7 red, Test Skill Repo List Scanner Fails On A Positive Control, was environment only: it matches "verify-desk" against the absolute temp path, and this runner's scratch path contains that word.


No row needs a native Windows host to execute; native-Windows runtime behaviour of the lock and ACL paths is could-not-check on this darwin host beyond the cross-compiles, vet, and the platform-neutral ACL evaluator test.

RISK-VALUE: DERIVED — LockFileEx range (offsetLow, offsetHigh, lenLow, lenHigh) = 0, 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29 and the unlock @ :43 — an advisory lock needs one agreed byte range that every locker uses; all five sites go through this one helper, and lock and unlock name the same range, so nothing leaks.
RISK-VALUE: DERIVED — lock flags = LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — the Win32 equivalent of LOCK_EX|LOCK_NB @ filelock_unix.go:26; the callers' 50 ms retry loop needs a non-blocking exclusive try.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION → ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (EWOULDBLOCK @ filelock_unix.go:30) — the documented contention error of a fail-immediately lock; any other error returns raw, never nil (fails closed).
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit :39) — the sshd StrictModes owner rule, moved byte-for-byte (all four error literals match the pre-split block).
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 + Kill(-pid, SIGKILL) @ :23 — a negative pid signals the whole group the child leads, which reaches orphaned remote helpers; verbatim move.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit :81) — the Windows well-known Everyone SID, so a nil DACL is treated as world-writable and refused.

Filed: row 7 → #2942 (deskkit test defects); row 14a → #2297 (re-baseline tracker).

**VERIFY: FAIL** — rows 7 and 14a (16 rows: 14 pass, 2 fail); both reds come from #2707 after the last pass, neither is a regression in this brief's deliverable

### Non-implementer verifier run — 2026-10-15 claude-opus-5-5 verifier at bbf8e3516245 (re-woken after #2942 closed; 15/16 by hand, row 14a stale x/sys anchor; witness also red on row 7 from the admitted-row git environment, #2715)

Fresh non-implementer pass on darwin/arm64 (go1.27.2, git 2.56.0), detached at merged main bbf8e3516245, admitted by the verifier pre-work check (rc 0). This run was started because #2942 closed: #2958 (merged 2026-10-15) made the base-image pin test pick its version deterministically and made the skill-repo scanner control match on the fixture-relative path. Every row was run by hand first, commands extracted mechanically from the Verify table, then the execution witness below was written by the statusgen verifyrun tool at the same sha. Rows 3 and 4 wrote their .exe files to the fixed temp names the row gives, outside the worktree.

Verification-Attestation: medici-finance/assay#3030 run=96582cded605f11348a8076dc6db19889799a959d1b49c4c23b0ae525f41d33c source=bbf8e351624538c2a03159cd5a58116fb97fc293 brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=any

Hand runs (each row's command as written, run with bash from the repository root):


- **Does the #2942 closure clear row 7?** For the defects #2942 named, yes: the base-image pin test and the scanner positive control both pass, and row 7 is green by hand. The execution witness above still records row 7 as fail, and a second verifyrun pass in dry-run mode at the same sha failed it again, so the red is reproducible inside the tool. The cause is the open #2715. The witness runs each admitted row with extra git settings (GIT_NO_REPLACE_OBJECTS=1, GIT_ATTR_NOSYSTEM=1, GIT_CONFIG_NOSYSTEM=1, GIT_TERMINAL_PROMPT=0, an empty GIT_ASKPASS and two pinned grep settings). Running row 7's tools/desk leg by hand with exactly those additions exits 1 on two deskkit tests that plant a git replacement in a fixture repository: TestAttestSourceClosure/replace-ref and TestVerifierTreeIgnoresReplacements. These are the tests #2715 names. Without the additions the same leg passes. The failure is in the test fixtures' inheritance of the witness environment, not in this brief's deliverable.
- **Row 14a** is the stale anchor already recorded on #2297: the row pins the x/sys version the implementing change found, and #2707 has since moved it to v0.47.0 on purpose. Nothing new is filed for either red, because both are covered by open issues.
- **What this host does not observe.** Nothing built for windows is executed here. Rows 3 to 6 cross-compile and vet; row 10 runs the platform-neutral ACL evaluator test and greps the windows variants; rows 11 and 12 grep source. The windows lock, the windows owner/ACL read and the windows process-group behaviour are not observed at runtime on this darwin host. A run on a Windows host is the missing observation.

RISK-VALUE scope: all four risk answers are no and the item is not irreversible; the enumeration was done because the implementing diff touches tools/desk/internal/deskkit. It covered the added non-comment lines of the Go files and the desk go.mod in the pinned implementing range (merge-base of the #373 merge's parents to its second parent, 20 files, 331 insertions). Line numbers are at bbf8e3516245.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:43 — an advisory lock needs one agreed byte range that every locker uses; reserved must be 0 under the x/sys signature, and lock and unlock name the identical one-byte range at offset 0, so the second locker is refused and nothing leaks.
RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — the windows analogue of LOCK_EX with LOCK_NB @ tools/desk/internal/deskkit/filelock_unix.go:26; the callers' 50 ms retry loop needs a non-blocking exclusive try.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (EWOULDBLOCK @ tools/desk/internal/deskkit/filelock_unix.go:30) — the documented contention error of a fail-immediately lock; any other error is returned as is and nil only on success, so the lock fails closed.
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:39) — the file must be owned by the account running the tool, the same rule ssh applies to its own config; a verbatim move of the pre-split check.
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 with Kill(-pid, SIGKILL) @ statusgen/procgroup_unix.go:23 — a negative pid signals the whole group the child leads, which reaches orphaned remote helpers; a verbatim move.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_windows.go:81) — the Windows well-known Everyone SID, so a nil DACL is modelled as world-writable and refused.
RISK-VALUE: NAMED, NOT DERIVED — runtime effect of the windows lock values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — derived above from the API contract and the source only; no Verify row executes the windows lock and this darwin host cannot, so a contended-lock run on Windows is the missing observation.

**VERIFY: FAIL** — row 14a fails as written (stale x/sys anchor, #2297); row 7 passes by hand but its execution witness is red under the admitted-row git environment (#2715); the other 14 rows pass by hand and in the witness. Neither red is a defect in this brief's deliverable.

### Non-implementer verifier run — 2026-10-18 claude-opus-5-5 verifier at a724e99dcd89 (15/16 by hand; row 14a stale x/sys anchor, unchanged since the 2026-10-15 run)

Fresh non-implementer pass on darwin/arm64 (go1.27.2, git 2.56.0), detached at merged main a724e99dcd89, admitted by the verifier pre-work check (rc 0). Every row's command was extracted mechanically from the Verify table (first code span of the Command cell, escaped pipes restored) and run with bash from the repository root. Rows 3 and 4 wrote their .exe files to the fixed temp names the row gives, outside the worktree. Since the 2026-10-15 run at bbf8e3516245, the only commits touching the brief or the split files are an Evidence batch and two unrelated changes; the split files' locking, owner and kill lines are unchanged.

Verification-Attestation: medici-finance/assay#3412 run=369fee537ac81d67dee10c4089bfd56d1b998483f0522aed38b9c67c0acfd088 source=a724e99dcd89a00f22de274f92ef0ca54fa918da brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=any


- **Row 14a** is still the stale anchor recorded on medici-finance/assay#2297 (open): the row pins the x/sys version the implementing change found, and a later change moved it to v0.47.0 on purpose. The Verify row needs a re-baseline (for example, pinning the version against the implementing range as rows 13 and 14 do). The deliverable is not at fault.
- **Row 7** is green this run with no extra git environment. No execution witness was produced in this pass, so the witness-only red recorded on 2026-10-15 (medici-finance/assay#2715) was not re-observed either way.
- **What this host does not observe.** Nothing built for windows is executed here. Rows 3 to 6 cross-compile and vet; row 10 runs the platform-neutral ACL evaluator test and greps the windows variants; rows 11 and 12 grep source. The windows lock, the windows owner/ACL read and the windows process-group behaviour are not observed at runtime on this darwin host. A run on a Windows host is the missing observation.

RISK-VALUE scope: all four risk answers are no and the item is not irreversible; the enumeration was done because the implementing diff touches tools/desk/internal/deskkit. It covered the added non-comment lines of the Go files and the desk go.mod in the pinned implementing range (merge-base of the #373 merge's parents to its second parent, 20 files). Line numbers were re-read at a724e99dcd89.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:43 — an advisory lock needs one agreed byte range that every locker uses; reserved must be 0 under the x/sys signature, and lock and unlock name the identical one-byte range at offset 0, so a second locker is refused and nothing leaks.
RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — the windows analogue of LOCK_EX with LOCK_NB @ tools/desk/internal/deskkit/filelock_unix.go:26; the callers' 50 ms retry loop needs a non-blocking exclusive try.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (EWOULDBLOCK @ tools/desk/internal/deskkit/filelock_unix.go:30) — the documented contention error of a fail-immediately lock; any other error is returned as is and nil only on success, so the lock fails closed.
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:39) — the file must be owned by the account running the tool, the same rule ssh applies to its own config; a verbatim move of the pre-split check.
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 with Kill(-pid, SIGKILL) @ statusgen/procgroup_unix.go:23 — a negative pid signals the whole group the child leads, which reaches orphaned remote helpers; a verbatim move.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_windows.go:81) — the Windows well-known Everyone SID, so a nil DACL is modelled as world-writable and refused.
RISK-VALUE: NAMED, NOT DERIVED — runtime effect of the windows lock values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — derived above from the API contract and the source only; no Verify row executes the windows lock and this darwin host cannot, so a contended-lock run on Windows is the missing observation.

**VERIFY: FAIL** — row 14a fails as written (stale x/sys anchor, medici-finance/assay#2297); the other 15 rows pass by hand. The red is in the check, not in this brief's deliverable.

### Non-implementer verifier run — 2026-10-19 assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian) at 8bc28e8edf84 — 16/16 by hand, execution witness 16/16

A new non-implementer pass on darwin/arm64 (go1.27.2, git 2.56.0). The home was detached at merged main 8bc28e8edf8406a285833033dfee8725fa4ccb76, which was also the live origin main tip when checked with ls-remote. The verifier pre-work check admitted the run (rc 0) and admitted it again after the witness was written. Each row's command was taken mechanically from the Verify table at this commit: the first code span of the Command cell, with escaped pipes restored. Each was run with bash from the repository root, with GOFLAGS set to -count=1 and a raised go test timeout, and KUBECONFIG set to /dev/null. Rows 3 and 4 wrote their .exe files to the fixed temp names the rows give, outside the worktree. This is the first pass since medici-finance/assay#3462 (merge ef0d0725b) re-baselined row 14a to read the desk go.mod at both ends of the pinned implementing range.

Verification-Attestation: medici-finance/assay#3471 run=ffe1f0a4767a6123d4494f22dedad4eabc43c0db04e7f90fbea1b289e36524cd source=8bc28e8edf8406a285833033dfee8725fa4ccb76 brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=strong


- **Execution witness.** statusgen verifyrun, run non-dry with a 40m per-row limit and the same GOFLAGS, exited 0 after 1222s. It recorded all 16 rows as pass exit=0 and appended its own witness table to this Evidence section.
- **Row 7 timing.** The first by-hand attempt ran with a go test timeout of 540s, below Go's 600s default. The statusgen root package hit that limit (panic: test timed out after 9m0s, while TestBoardPushPreflightStops was running), so that leg failed. That limit was a setting of this run, not part of the row. On the re-run with a 20m timeout the package passed in 695.9s, and the witness also passed. 695.9s is more than Go's 600s default, so a run of row 7 without a raised timeout would time out on this host. The host was heavily loaded during the run (load average about 17 to 25), so the figure is probably inflated and is not a measurement for CI.
- **Row 14a** passes as re-baselined by medici-finance/assay#3462. The working tree's desk go.mod now reads v0.47.0, a later deliberate change, and the row no longer reads that file.
- **What this host does not observe.** Nothing built for windows is executed here. Rows 3 to 6 cross-compile and vet, row 10 runs the platform-neutral ACL evaluator test and greps the windows variants, and rows 11 and 12 grep source. The windows lock, the windows owner/ACL read and the windows process-group behaviour are not observed at runtime on this darwin host. A run on a Windows host is the missing observation.

RISK-VALUE scope: all four risk answers are no and the item is not irreversible. The enumeration was done because the implementing diff touches tools/desk/internal/deskkit, a security-path trigger. It covered the added and changed non-comment lines of the Go files and the desk go.mod in the pinned implementing range: merge-base 310ef7087 of the #373 merge's parents, to its second parent, 20 files. It also covered the values the Task section names, and the world SID that Verify row 10 asserts, which a later change added. Line numbers were re-read at 8bc28e8edf84. The claim-lock wait (60s @ tools/desk/internal/deskkit/claim.go:56) and the 50ms retry sleep (@ tools/desk/internal/deskkit/claim.go:185) are unchanged operational knobs and are ranked last. cmd.WaitDelay = time.Second @ statusgen/gitinfo.go:118 is unchanged and is also ranked last.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock range 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:43 — LockFileEx requires dwReserved = 0. The zeroed Overlapped sets offset 0. The lock and the unlock name the identical one-byte region, as UnlockFileEx requires, so no lock leaks. Every locker goes through this one helper, so they all contend on the same byte. Every call site locks a dedicated lock file (.claims.lock, audit.lock, the lineage lock), so the mandatory byte-range lock never blocks reads of a data file.
RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — these are the exclusive and non-blocking equivalents of LOCK_EX with LOCK_NB @ tools/desk/internal/deskkit/filelock_unix.go:26. Each caller's bounded retry loop needs a try that returns at once.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (unix: EWOULDBLOCK @ tools/desk/internal/deskkit/filelock_unix.go:30) — ERROR_LOCK_VIOLATION is the documented contention error of a fail-immediately LockFileEx. Every other error is returned unchanged, and nil is returned only on success, so the lock fails closed.
RISK-VALUE: DERIVED — roster mode mask = 0o022 @ statusgen/rosterowner_unix.go:24 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:23) — 0o020 is group-write and 0o002 is other-write. The mask refuses exactly the bits that let another account rewrite the trust list, which is the sshd StrictModes rule. Owner read and write are not in the mask.
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:39) — the roster must be owned by the account running the tool. This is a verbatim move of the check that existed before the split.
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 with Kill(-pid, SIGKILL) @ statusgen/procgroup_unix.go:23 — the child leads its own group, and a negative pid signals that whole group, which reaches orphaned remote helpers. This is a verbatim move.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_windows.go:81) — S-1-1-0 is the Windows well-known Everyone SID. A nil DACL grants everyone full access, so modelling it as a write-granting World ACE makes the evaluator refuse it.
RISK-VALUE: NAMED, NOT DERIVED — runtime effect of the windows lock values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — the derivation above uses only the API contract and the source. No Verify row executes the windows lock, and this darwin host cannot, so a contended-lock run on Windows is the missing observation.

**VERIFY: PASS** — 16/16 rows pass by hand at 8bc28e8edf84, and the execution witness shows 16/16 pass exit=0. Row 7 needed a go test timeout above Go's 600s default on this loaded host.

Verification-Attestation: medici-finance/assay#3471 run=ffe1f0a4767a6123d4494f22dedad4eabc43c0db04e7f90fbea1b289e36524cd source=8bc28e8edf8406a285833033dfee8725fa4ccb76 brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=strong

Verification-Attestation: medici-finance/assay#3471 run=ffe1f0a4767a6123d4494f22dedad4eabc43c0db04e7f90fbea1b289e36524cd source=8bc28e8edf8406a285833033dfee8725fa4ccb76 brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=strong



### Non-implementer verifier run — 2026-10-21 claude-opus-5-5 verifier at 48532629922d (16/16, network-off container)

A fresh non-implementer pass, admitted by the verifier pre-work check (rc 0), with the home detached at merged main 48532629922d99cb26077c8baa2ea901af811110. Each row's command was taken mechanically from the Verify table at this commit (first code span of the Command cell, escaped pipes restored) and run with bash from the repository root inside the local assay-verify:go1.27-py container (go1.27.2 linux/arm64, git 2.47.3) with the network disabled, GOPROXY=off, GOTOOLCHAIN=local, GOFLAGS=-timeout=40m and KUBECONFIG=/dev/null. The worktree, its git directory and the Go module cache were mounted read-only; the build cache was a fresh private directory. Rows 3 and 4 wrote their .exe files to the temp names the rows give, inside the container.

Verification-Attestation: medici-finance/assay#3953 run=41537d273a6e3a8240bbd259f485876f449cf1fa6691265108da9e44338bed4d source=48532629922d99cb26077c8baa2ea901af811110 brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=any


- **Row 2 and row 8 counts** moved from 50 and 30 at 8bc28e8edf84 to 58 and 31 here; both rows pass on any count above zero, and every file counted was confirmed left out of the windows build on both arches.
- **Row 7 timing.** The statusgen root package passed in 403.770s, under Go's 600s default; the raised timeout in GOFLAGS was not reached. The host was loaded (load average about 22 to 37).
- **What this host does not observe.** Nothing built for windows is executed here. Rows 3 to 6 cross-compile and vet, row 10 runs the platform-neutral ACL evaluator test and greps the windows variants, and rows 11 and 12 grep source. The windows lock, the windows owner/ACL read and the windows process-group behaviour are could-not-check: native Windows host needed. No Verify row requires that execution.
- **Split files unchanged** since the 2026-10-19 pass: no commit in 8bc28e8edf84..48532629922d touches the four split pairs, gitinfo.go, rosterconfig.go or claim.go.

RISK-VALUE scope: all four risk answers are no and the item is not irreversible; the enumeration runs because the implementing diff touches tools/desk/internal/deskkit, a security-path trigger. It covered the added and changed non-comment lines of the Go files and the desk go.mod in the pinned implementing range (merge-base 310ef7087 of the #373 merge parents, to its second parent), the values the Task section names, and the world SID row 10 asserts. Line numbers re-read at 48532629922d. The claim-lock wait claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, the retry sleep 50 * time.Millisecond @ tools/desk/internal/deskkit/claim.go:185 and cmd.WaitDelay = time.Second @ statusgen/gitinfo.go:118 are unchanged reversible operational knobs, ranked last.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock range 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:43 — LockFileEx requires dwReserved = 0; the zeroed Overlapped sets offset 0; lock and unlock name the identical one-byte region as UnlockFileEx requires, so no lock leaks, and every locker goes through this one helper on a dedicated lock file, so all contend on the same byte without blocking data-file reads.
RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — the exclusive, non-blocking equivalents of LOCK_EX with LOCK_NB @ tools/desk/internal/deskkit/filelock_unix.go:26; each caller's bounded retry loop needs a try that returns at once.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (unix: EWOULDBLOCK @ tools/desk/internal/deskkit/filelock_unix.go:30) — ERROR_LOCK_VIOLATION is the documented contention error of a fail-immediately LockFileEx; every other error is returned unchanged and nil only on success, so the lock fails closed.
RISK-VALUE: DERIVED — roster mode mask = 0o022 @ statusgen/rosterowner_unix.go:24 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:23) — 0o020 is group-write and 0o002 other-write: exactly the bits that let another account rewrite the trust list (the sshd StrictModes rule); owner bits are not masked.
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:39) — the roster must be owned by the account running the tool; a verbatim move of the pre-split check.
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 with Kill(-pid, SIGKILL) @ statusgen/procgroup_unix.go:23 — the child leads its own group and a negative pid signals the whole group, reaching orphaned remote helpers; a verbatim move.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_windows.go:81) — S-1-1-0 is the Windows well-known Everyone SID; a nil DACL grants everyone full access, so modelling it as a write-granting World ACE makes the evaluator refuse it.
RISK-VALUE: NAMED, NOT DERIVED — runtime effect of the windows lock values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — derived above from the API contract and source only; no Verify row executes the windows lock and this darwin host cannot, so a contended-lock run on native Windows is the missing observation.

**VERIFY: PASS** — 16/16 rows pass at 48532629922d, run network-off in the local verify container; 0 fail, 0 could-not-check.

### Non-implementer verifier run — 2026-10-22 claude-opus-5-5 verifier at 05dc9fbc88f2 (16/16, execution witness from a clean tree)

A fresh non-implementer pass. The home was detached at merged main 05dc9fbc88f2b1b23cd78bebc8634c564327eca4, which was also the live origin main tip when read through the forge API. The verifier pre-work check admitted the run (rc 0) before any row ran. The table below is the statusgen verifyrun v1.0.54 execution witness, written by the tool in write mode from the admitted home on a clean tree (darwin/arm64, go1.27.2, git 2.56.0), with a 40m per-row limit, GOFLAGS carrying -timeout=40m so the statusgen root package is not cut at Go's 600s default, and KUBECONFIG=/dev/null. verifyrun exited 0 after 667s and recorded every row as pass exit=0. Its table, stamps and attestation line are left exactly as the tool wrote them.

- **Sandbox.** This Verify table has no check:ci-classed rows, so no row is re-executed network-off and the container-netns sandbox mode has nothing to stand behind here. Every row ran as a legacy row in the admitted home. No row reaches the network or a sibling checkout.
- **Split files unchanged** since the 2026-10-21 pass: no commit in 48532629922d..05dc9fbc88f2 touches the four split pairs, gitinfo.go, rosterconfig.go, rosteracl.go or claim.go.
- **What this host does not observe.** Nothing built for windows is executed here. Rows 3 to 6 cross-compile and vet, row 10 runs the platform-neutral ACL evaluator test and greps the windows variants, and rows 11 and 12 grep source. The windows lock, the windows owner/ACL read and the windows process-group behaviour are could-not-check: native Windows host needed. No Verify row requires that execution.

Verification-Attestation: medici-finance/assay#4061 run=fe1fa813ba827fe67511dcee50d84f213531ffebf5eb5dc0845d39ae7283a81e source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=any

RISK-VALUE scope: all four risk answers are no and the item is not irreversible; the enumeration runs because the implementing diff touches tools/desk/internal/deskkit, a security-path trigger. It covered the added and changed non-comment lines of the Go files and the desk go.mod in the pinned implementing range (merge-base 310ef7087 of the #373 merge parents, to its second parent), the values the Task section names, and the world SID row 10 asserts. Line numbers re-read at 05dc9fbc88f2. The claim-lock wait claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, the retry sleep 50 * time.Millisecond @ tools/desk/internal/deskkit/claim.go:185 and cmd.WaitDelay = time.Second @ statusgen/gitinfo.go:118 are unchanged reversible operational knobs, ranked last.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock range 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:43 — LockFileEx requires dwReserved = 0; the zeroed Overlapped sets offset 0; lock and unlock name the identical one-byte region as UnlockFileEx requires, so no lock leaks, and every locker goes through this one helper on a dedicated lock file, so all contend on the same byte.
RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — the exclusive, non-blocking equivalents of LOCK_EX with LOCK_NB @ tools/desk/internal/deskkit/filelock_unix.go:26; each caller's bounded retry loop needs a try that returns at once.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (unix: EWOULDBLOCK @ tools/desk/internal/deskkit/filelock_unix.go:30) — ERROR_LOCK_VIOLATION is the documented contention error of a fail-immediately LockFileEx; every other error is returned unchanged and nil only on success, so the lock fails closed.
RISK-VALUE: DERIVED — roster mode mask = 0o022 @ statusgen/rosterowner_unix.go:24 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:23) — 0o020 is group-write and 0o002 other-write: exactly the bits that let another account rewrite the trust list (the sshd StrictModes rule); owner bits are not masked.
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:39) — the roster must be owned by the account running the tool; a verbatim move of the pre-split check.
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 with Kill(-pid, SIGKILL) @ statusgen/procgroup_unix.go:23 — the child leads its own group and a negative pid signals the whole group, reaching orphaned remote helpers; a verbatim move.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_windows.go:81) — S-1-1-0 is the Windows well-known Everyone SID; a nil DACL grants everyone full access, so modelling it as a write-granting World ACE makes the evaluator refuse it.
RISK-VALUE: NAMED, NOT DERIVED — runtime effect of the windows lock values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — derived above from the API contract and source only; no Verify row executes the windows lock and this darwin host cannot, so a contended-lock run on native Windows is the missing observation. Question filed: #4131.

**VERIFY: PASS** — 16/16 rows pass at 05dc9fbc88f2 by the statusgen verifyrun execution witness; 0 fail, 0 could-not-check.
### Non-implementer verifier run — 2026-10-30 claude-opus-5-5 verifier at 5fdae0d07b58 (15/16; row 7 red in the statusgen root package on two test families outside this brief's files)
A fresh non-implementer pass. The home was detached at merged main 5fdae0d07b58aba9042b112258727ac33862bd93. The verifier pre-work check admitted the run (rc 0) before any row ran. The table below is the statusgen verifyrun v1.0.67 execution witness, written by the tool in write mode from the admitted home (darwin/arm64, go1.27.2, git 2.56.0), with a 40m per-row limit, GOFLAGS carrying -timeout=40m, GOPROXY=off, KUBECONFIG=/dev/null and no forge token variable in the environment. verifyrun exited 1 after 1096s: rows 1 to 6, 8 to 15 and 14a pass exit=0, and row 7 fails exit=1. Its table, stamps and attestation line are left exactly as the tool wrote them.

- **Sandbox.** This Verify table has no check:ci-classed rows, so no row is re-executed network-off and the container-netns sandbox mode has nothing to stand behind here. Every row ran as a legacy row in the admitted home. No row reaches the network or a sibling checkout.
- **Split files since the 2026-10-22 pass** (05dc9fbc88f2..5fdae0d07b58): no commit touches the filelock pair, the two rosterowner pairs, procgroup_unix.go or claim.go. procgroup_windows.go changed in comments only and still states the grandchild caveat (row 11 passes). gitinfo.go and both rosterconfig.go copies were refactored; the killWholeProcessGroup and checkFileOwner call sites remain.
- **What this host does not observe.** Nothing built for windows is executed here. Rows 3 to 6 cross-compile and vet, row 10 runs the platform-neutral ACL evaluator test and greps the windows variants, and rows 11 and 12 grep source. The windows lock, the windows owner/ACL read and the windows process-group behaviour are could-not-check: native Windows host needed. No Verify row requires that execution.

Verification-Attestation: medici-finance/assay#5005 run=71a2c046ebfcad65c903a5acd52fa594abb9af787f94b581158f6476148660f5 source=5fdae0d07b58aba9042b112258727ac33862bd93 brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=strong

- **Row 7** (2026-10-30): the row's command exactly as written in the Verify table, re-run by hand from the home root under bash with the witness environment — expected sg=0, dt=0, pass-lines=2, exit 0; observed sg=1, dt=0, pass-lines=2, exit 1. The tools/desk leg passes and every statusgen subpackage passes. The statusgen root package fails on 13 top-level tests in two families, none of them in a file this brief added or changed: (a) eleven autonomy gate-share tests (TestAutonomyGatesWindowedRollups, TestAutonomyGatesIncompleteReadIsUnmeasured, TestAutonomyGatesFullListingIsUnmeasured, TestAutonomyGatesEmptyWindow, TestAutonomyGatesEmptyRollup, TestAutonomyGatesDeadline, TestGateRollupsBatched, TestGateReadFitsDeadline, TestGateRollupOverflowIsPaged, TestGateRollupOverflowStopsAtGate, TestGateRollupOverflowIncompleteIsUnmeasured) all report cause "gh-failed"; (b) TestWitnessSkewOldReader and TestWitnessV1Unchanged fail with "SG_OLD_BIN is unset".
- **Cause of family (a)** (supplemental probe; discharges no row). Commit 5e2cc2848 (2026-10-29, "no stored forge login inside an admitted verifyrun") makes every statusgen gh launch refuse to start when no forge token variable is set and the working repository holds the verifier attestation file, or the environment carries the admitted-row git pins. These tests put a fake gh first on PATH, and the guard refuses that launch too, so inside an admitted verifier home the fake never runs. The test binary clears DESK_LOOP for every test but not these two signals. Probe: the same eleven tests at 5fdae0d07b58, from a source extraction with no git directory and the same environment, pass 11 of 11; from the admitted home they fail with cause "gh-failed". This is the same class as #2715 (tests that fail under the admitted-row environment), not a defect in this brief's deliverable.
- **Cause of family (b).** Since f6187f7e5 (2026-10-28) the two skew tests fail, by design, when SG_OLD_BIN is unset, and row 7's environment does not provide a previous-release statusgen binary. The skew-guard wiring is the open decision #4459.

RISK-VALUE scope: all four risk answers are no and the item is not irreversible; the enumeration runs because the implementing diff touches tools/desk/internal/deskkit, a security-path trigger. It covered the added and changed non-comment lines of the Go files and the desk go.mod in the pinned implementing range (merge-base 310ef7087 of the #373 merge parents, to its second parent), the values the Task section names, and the world SID row 10 asserts. Line numbers re-read at 5fdae0d07b58; none moved since the 2026-10-22 pass. The claim-lock wait claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, the retry sleep 50 * time.Millisecond @ tools/desk/internal/deskkit/claim.go:185 and cmd.WaitDelay = time.Second @ statusgen/gitinfo.go:118 are unchanged reversible operational knobs, ranked last.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock range 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:43 — LockFileEx requires dwReserved = 0; the zeroed Overlapped sets offset 0; lock and unlock name the identical one-byte region as UnlockFileEx requires, so no lock leaks, and every locker goes through this one helper on a dedicated lock file, so all contend on the same byte.
RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — the exclusive, non-blocking equivalents of LOCK_EX with LOCK_NB @ tools/desk/internal/deskkit/filelock_unix.go:26; each caller's bounded retry loop needs a try that returns at once.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (unix: EWOULDBLOCK @ tools/desk/internal/deskkit/filelock_unix.go:30) — ERROR_LOCK_VIOLATION is the documented contention error of a fail-immediately LockFileEx; every other error is returned unchanged and nil only on success, so the lock fails closed.
RISK-VALUE: DERIVED — roster mode mask = 0o022 @ statusgen/rosterowner_unix.go:24 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:23) — 0o020 is group-write and 0o002 other-write: exactly the bits that let another account rewrite the trust list (the sshd StrictModes rule); owner bits are not masked.
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != uid with uid := os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:39) — the roster must be owned by the account running the tool; a verbatim move of the pre-split check.
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 with Kill(-pid, SIGKILL) @ statusgen/procgroup_unix.go:23 — the child leads its own group and a negative pid signals the whole group, reaching orphaned remote helpers; a verbatim move.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_windows.go:81) — S-1-1-0 is the Windows well-known Everyone SID; a nil DACL grants everyone full access, so modelling it as a write-granting World ACE makes the evaluator refuse it.
RISK-VALUE: NAMED, NOT DERIVED — runtime effect of the windows lock values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — derived above from the API contract and source only; no Verify row executes the windows lock and this darwin host cannot, so a contended-lock run on native Windows is the missing observation. Question open: #4131.

**VERIFY: FAIL** — row 7 exits 1 at 5fdae0d07b58 by the statusgen verifyrun execution witness and by hand (16 rows: 15 pass, 1 fail). Both red test families sit in the statusgen root package and come from changes after the last pass meeting the verifier environment (#2715 class; #4459), not from this brief's deliverable. Status stays implemented.

### Non-implementer verifier run — 2026-10-30 claude-opus-5-5 verifier at 011f14965ef2 (15/16; row 7 red on the same two test families as the 5fdae0d07b58 pass)
A fresh non-implementer pass. The home was detached at merged main 011f14965ef2cf173ee6be4ec3d4f319bb55ccae. The verifier pre-work check admitted the run (rc 0) before any row ran and again after the rows. The table below is the statusgen verifyrun v1.0.67 execution witness, written by the tool in write mode from the admitted home (darwin/arm64, go1.27.2), with a 40m per-row limit, GOFLAGS carrying -timeout=40m, GOPROXY=off, KUBECONFIG=/dev/null and no forge token variable in the environment. verifyrun exited 1 after 696s: rows 1 to 6, 8 to 15 and 14a pass exit=0, and row 7 fails exit=1. Its table, stamps and attestation line are left exactly as the tool wrote them.

- **Sandbox.** This Verify table has no check:ci-classed rows, so every row ran as a legacy row in the admitted home and the container bracket has nothing to stand behind here.
- **Split files since the 5fdae0d07b58 pass.** Of the brief's split and call-site files, only the two rosterconfig.go copies changed. The statusgen copy's diff adds an internal visibility token and a spaced-name login-map notice and does not touch its owner check; both copies still delegate to checkFileOwner (statusgen/rosterconfig.go:849, tools/desk/internal/deskkit/rosterconfig.go:1218).
- **What this host does not observe.** Nothing built for windows is executed here. Rows 3 to 6 cross-compile and vet, row 10 runs the platform-neutral ACL evaluator test and greps the windows variants, and rows 11 and 12 grep source. The windows lock, the windows owner/ACL read and the windows process-group behaviour are could-not-check: native Windows host needed. No Verify row requires that execution.

Verification-Attestation: medici-finance/assay#5072 run=73fe2c4937d44561ae8b0b1f9a48b6fb2b80e0c1717f6251f28081a10cb9ece6 source=011f14965ef2cf173ee6be4ec3d4f319bb55ccae brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=any

- **Row 7** (2026-10-30): the row's command exactly as written in the Verify table, re-run by hand from the home root under bash with the witness environment — expected sg=0, dt=0, pass-lines=2, exit 0; observed sg=1, dt=0, pass-lines=2, exit 1. The tools/desk leg passes and the failures are all in the statusgen root package: 13 top-level tests in two families, none of them in a file this brief added or changed. (a) Eleven autonomy gate-share tests (TestAutonomyGatesWindowedRollups, TestAutonomyGatesIncompleteReadIsUnmeasured, TestAutonomyGatesFullListingIsUnmeasured, TestAutonomyGatesEmptyWindow, TestAutonomyGatesEmptyRollup, TestAutonomyGatesDeadline, TestGateRollupsBatched, TestGateReadFitsDeadline, TestGateRollupOverflowIsPaged, TestGateRollupOverflowStopsAtGate, TestGateRollupOverflowIncompleteIsUnmeasured) report cause "gh-failed". (b) TestWitnessSkewOldReader and TestWitnessV1Unchanged fail with "SG_OLD_BIN is unset".
- **Family (a), supplemental probe; discharges no row.** The same eleven tests at 011f14965ef2, from a tracked-source extraction with no git directory, outside the home and with the same environment, pass 11 of 11; from the admitted home they fail. That matches the guard cause recorded on the open bug #5014, which stays the tracker for this family; no new issue is filed. Its fix is in the test fixture, and the guard itself is a deliberate control.
- **Family (b).** The two skew tests name their missing input in their own failure line, a previous-release statusgen binary. The CI workflow supplies SG_OLD_BIN; row 7's environment does not. The open decision is #4459.

RISK-VALUE scope: all four risk answers are no and the item is not irreversible; the enumeration runs because the implementing diff touches tools/desk/internal/deskkit, a security-path trigger. It covered the added non-comment lines of the Go files and go.mod in the pinned implementing range (merge-base 310ef7087 of the #373 merge parents, to its second parent), the values the Task section names, and the world SID row 10 asserts. Line numbers re-read at 011f14965ef2. The claim-lock wait claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, the retry sleep 50 * time.Millisecond @ tools/desk/internal/deskkit/claim.go:185 and cmd.WaitDelay = time.Second @ statusgen/gitinfo.go:118 are reversible operational knobs, ranked last.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock range 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:43 — LockFileEx requires dwReserved = 0; the zeroed Overlapped sets offset 0; lock and unlock name the identical one-byte region as UnlockFileEx requires, so no lock leaks.
RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — the exclusive, non-blocking equivalents of LOCK_EX with LOCK_NB @ tools/desk/internal/deskkit/filelock_unix.go:26; each caller's bounded retry loop needs a try that returns at once.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (unix: EWOULDBLOCK @ tools/desk/internal/deskkit/filelock_unix.go:30) — ERROR_LOCK_VIOLATION is the documented contention error of a fail-immediately LockFileEx; every other error is returned unchanged and nil only on success, so the lock fails closed.
RISK-VALUE: DERIVED — roster mode mask = 0o022 @ statusgen/rosterowner_unix.go:24 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:23) — 0o020 is group-write and 0o002 other-write: exactly the bits that let another account rewrite the trust list; owner bits are not masked.
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != uid with uid := os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:39) — the roster must be owned by the account running the tool.
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 with Kill(-pid, SIGKILL) @ statusgen/procgroup_unix.go:23 — the child leads its own group and a negative pid signals the whole group, reaching orphaned remote helpers.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_windows.go:81) — S-1-1-0 is the Windows well-known Everyone SID; a nil DACL grants everyone full access, so modelling it as a write-granting World ACE makes the evaluator refuse it.
RISK-VALUE: NAMED, NOT DERIVED — runtime effect of the windows lock values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — derived above from the API contract and source only; no Verify row executes the windows lock and this darwin host cannot, so a contended-lock run on native Windows is the missing observation. Question open: #4131.

**VERIFY: FAIL** — row 7 exits 1 at 011f14965ef2 by the statusgen verifyrun execution witness and by hand (16 rows: 15 pass, 1 fail). Both red test families sit in the statusgen root package, outside this brief's files (open: #5014, #4459). Status stays implemented.

### Non-implementer verifier re-witness — 2026-11-02 claude-opus-5-5 verifier at 2c6c21336a60 (16/16, batch re-witness at the pinned main commit)
A fresh non-implementer pass, dispatched as part of the one-time batch re-witness at a single pinned main commit:
https://github.com/medici-finance/assay/issues/2026#issuecomment-6563527111
The home was detached at merged main 2c6c21336a606e64df057294f21177f16db7b9f8, the batch pin. The verifier pre-work check admitted the run (rc 0) before any row ran and again after the rows. The two tables below are the statusgen verifyrun v1.0.69 execution witness, written by the tool in write mode from the admitted home (darwin/arm64, go1.27.2, git 2.56.0) with GOPROXY=off, KUBECONFIG=/dev/null and the default 10m per-row limit, in two disjoint row selections (rows 1 to 6, then rows 7 to 15 with 14a). Both runs exited 0 and every row passed exit=0. Their tables, stamps and attestation lines are left exactly as the tool wrote them. statusgen verifyrun --check reports 16 pass, 0 fail, 0 could-not-run of 16 Verify rows.

- **Sandbox.** This Verify table has no check:ci-classed rows, so every row ran as a legacy row in the admitted home and the container bracket has nothing to stand behind here. No row reaches the network or a sibling checkout.
- **Row 7.** The row is the hermetic form re-authored on 2026-11-01 (#5014): it runs only the twelve named tests and checks the pass-line counts (4 and 8) itself, so its exit 0 carries the Expect. The statusgen autonomy gate-share and skew test families that reddened the two 2026-10-30 runs are no longer selected by it.
- **Split files since the 011f14965ef2 pass.** Of the brief's split and call-site files only the deskevidence writeflow copy changed: it adds a capability-admission check inside the existing audit window and does not touch the lock. Its TryLockExclusive call and ErrLockBusy comparison are unchanged (tools/desk/cmd/deskevidence/writeflow.go:53 and :57).
- **What this host does not observe.** Nothing built for windows is executed here. Rows 3 to 6 cross-compile and vet, row 10 runs the platform-neutral ACL evaluator test and greps the windows variants, and rows 11 and 12 grep source. The windows lock, the windows owner/ACL read and the windows process-group behaviour are could-not-check: native Windows host needed. No Verify row requires that execution.

Verification-Attestation: medici-finance/assay#5287 run=e36de97fba50f5f3de08318ba7382d0e81ec41c8bbda43137e4c4ac00b72a8ae source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=strong

Verification-Attestation: medici-finance/assay#5287 run=e36de97fba50f5f3de08318ba7382d0e81ec41c8bbda43137e4c4ac00b72a8ae source=2c6c21336a606e64df057294f21177f16db7b9f8 brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=strong

RISK-VALUE scope: all four risk answers are no and the item is not irreversible; the enumeration runs because the implementing diff touches tools/desk/internal/deskkit, a security-path trigger. It covered the added non-comment lines of the Go files and go.mod in the pinned implementing range (merge-base 310ef7087 of the #373 merge parents, to its second parent), the values the Task section names, and the world SID row 10 asserts. Line numbers re-read at 2c6c21336a60; none moved since the 011f14965ef2 pass. The claim-lock wait claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, the retry sleep 50 * time.Millisecond @ tools/desk/internal/deskkit/claim.go:185 and cmd.WaitDelay = time.Second @ statusgen/gitinfo.go:118 are reversible operational knobs, ranked last.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock range 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:43 — LockFileEx requires dwReserved = 0; the zeroed Overlapped sets offset 0; lock and unlock name the identical one-byte region as UnlockFileEx requires, so no lock leaks.
RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — the exclusive, non-blocking equivalents of LOCK_EX with LOCK_NB @ tools/desk/internal/deskkit/filelock_unix.go:26; each caller's bounded retry loop needs a try that returns at once.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (unix: EWOULDBLOCK @ tools/desk/internal/deskkit/filelock_unix.go:30) — ERROR_LOCK_VIOLATION is the documented contention error of a fail-immediately LockFileEx; every other error is returned unchanged and nil only on success, so the lock fails closed.
RISK-VALUE: DERIVED — roster mode mask = 0o022 @ statusgen/rosterowner_unix.go:24 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:23) — 0o020 is group-write and 0o002 other-write: exactly the bits that let another account rewrite the trust list; owner bits are not masked.
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != uid with uid := os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:39) — the roster must be owned by the account running the tool.
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 with Kill(-pid, SIGKILL) @ statusgen/procgroup_unix.go:23 — the child leads its own group and a negative pid signals the whole group, reaching orphaned remote helpers.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_windows.go:81) — S-1-1-0 is the Windows well-known Everyone SID; a nil DACL grants everyone full access, so modelling it as a write-granting World ACE makes the evaluator refuse it.
RISK-VALUE: NAMED, NOT DERIVED — runtime effect of the windows lock values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — derived above from the API contract and source only; no Verify row executes the windows lock and this darwin host cannot, so a contended-lock run on native Windows is the missing observation. Question open: #4131.

**VERIFY: PASS** — 16 of 16 rows pass at 2c6c21336a60 by the statusgen verifyrun execution witness; 0 fail, 0 could-not-run.

### Non-implementer verifier run — 2026-11-25 claude-opus-5-5 verifier at 77ff0f2222a2 (14/16; rows 7 and 8 red on stale check definitions, the split itself unchanged)
A fresh non-implementer pass. The home was detached at merged main 77ff0f2222a28df926c38ad30fea4a368173712e. The verifier pre-work check admitted the run (rc 0, binding medici-finance/assay#7731) before any row ran. The table below is the statusgen verifyrun v1.0.94 execution witness, written by the tool in write mode from the admitted home (darwin/arm64, go1.27.4, git 2.56.1) in the declared verifier Git environment, with GOPROXY=off, KUBECONFIG=/dev/null and the default 10m per-row limit, in one run over all 16 rows (2026-11-25T06:47:14Z to 06:48:09Z). The run exited 1: 14 rows pass, rows 7 and 8 fail with exit=1. Its table, stamps and attestation line are left exactly as the tool wrote them.

- **Sandbox.** This Verify table has no check:ci-classed rows, so every row ran as a legacy row in the admitted home and the container bracket has nothing to stand behind here. No row reaches the network or a sibling checkout.
- **Row 7 (fail, check-definition, open issue medici-finance/assay#6443).** The wired leg prints NOT MOVED for the deskpost writeflow copy and exits 1 before either test leg runs. Commit 8ee3b6a333 (2026-11-11) and the later deskevidence lock commits replaced the inline audit-lock loop in all three writeflow copies with one call to deskkit.AcquireAuditLock (tools/desk/internal/deskkit/auditlock.go:50), which reaches TryLockExclusive through tools/desk/internal/deskkit/lockholder.go:221. The row's literal TryLockExclusive anchor in those three files no longer matches. Supplemental probe, no acceptance credit: each of the three writeflow files calls deskkit.AcquireAuditLock and carries no syscall.Flock, and the row's two test legs run alone under a throwaway HOME give sg=0, sg-pass-lines=4, dt=0, dt-pass-lines=8.
- **Row 8 (fail, check-definition, medici-finance/assay#7763).** The witness go-list leg stops at statusgen/userns_test.go; the supplemental probe below finds tools/desk/internal/deskkit/userns_test.go in the same state. Both compile on windows/amd64 and windows/arm64, and each holds the pattern only inside a Go string literal, the test fixture "func f(st *syscall.Stat_t) bool { return st.Uid == 0 }" (statusgen/userns_test.go:156, tools/desk/internal/deskkit/userns_test.go:142). The files were created in 50ddd78c26 and the fixture line came in with 385f19b236 (2026-11-17), outside this brief's change. They are scanner test inputs, not syscall use; the row's comment-line filter does not cover string literals. Supplemental probe, no acceptance credit: every other file with a pattern hit is in the windows ignored-files list on both arches. The row needs a reviewed check-definition amendment, tracked on medici-finance/assay#7763.
- **Split files since the 2c6c21336a60 pass.** The four split pairs and the deskkit and loopengine lock call sites are byte-unchanged (empty diff over both procgroup, rosterowner and filelock pairs). The three writeflow copies, both rosterconfig files and tools/desk/go.mod changed (no row reads go.mod at HEAD: rows 14 and 14a pin the #373 range); both rosterconfig files still call checkFileOwner (statusgen/rosterconfig.go:859, tools/desk/internal/deskkit/rosterconfig.go:1254).
- **What this host does not observe.** Nothing built for windows is executed here. Rows 3 to 6 cross-compile and vet, row 10 runs the platform-neutral ACL evaluator test and greps the windows variants, and rows 11 and 12 grep source. The windows lock, the windows owner/ACL read and the windows process-group behaviour are could-not-check: native Windows host needed (medici-finance/assay#4131). No Verify row requires that execution.

Verification-Attestation: medici-finance/assay#7731 run=2782f3ecc479a6fc8d6f36cfab5e4413df980432192d42757e2eef486f96b757 source=77ff0f2222a28df926c38ad30fea4a368173712e brief=docs/streams/windows-port/brief-00-unix-windows-build-tag-split.md model=claude-opus-5-5 tier=strong

RISK-VALUE scope: all four risk answers are no and the item is not irreversible; the enumeration runs because the implementing diff touches tools/desk/internal/deskkit, a security-path trigger. It covered the added non-comment lines of the Go files and go.mod in the pinned implementing range (merge-base 310ef7087 of the #373 merge parents, to its second parent), the values the Task section names, and the world SID row 10 asserts. Line numbers re-read at 77ff0f2222a2; the split files are unchanged since the 2c6c21336a60 pass. The claim-lock wait claimLockWait = 60 * time.Second @ tools/desk/internal/deskkit/claim.go:56, the retry sleep 50 * time.Millisecond @ tools/desk/internal/deskkit/claim.go:185, cmd.WaitDelay = time.Second @ statusgen/gitinfo.go:118 and the audit-lock wait AuditLockWait = 60 * time.Second @ tools/desk/internal/deskkit/auditlock.go:27 (added after this brief, now the writeflow copies' wait) are reversible operational knobs, ranked last.

RISK-VALUE: DERIVED — windows lock range (reserved, bytesLow, bytesHigh) = 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:29, unlock range 0, 1, 0 @ tools/desk/internal/deskkit/filelock_windows.go:43 — LockFileEx requires dwReserved = 0; the zeroed Overlapped sets offset 0; lock and unlock name the identical one-byte region as UnlockFileEx requires, so no lock leaks.
RISK-VALUE: DERIVED — windows lock flags = LOCKFILE_EXCLUSIVE_LOCK with LOCKFILE_FAIL_IMMEDIATELY @ tools/desk/internal/deskkit/filelock_windows.go:28 — the exclusive, non-blocking equivalents of LOCK_EX with LOCK_NB @ tools/desk/internal/deskkit/filelock_unix.go:26; each caller's bounded retry loop needs a try that returns at once.
RISK-VALUE: DERIVED — busy binding = ERROR_LOCK_VIOLATION mapped to ErrLockBusy @ tools/desk/internal/deskkit/filelock_windows.go:34 (unix: EWOULDBLOCK @ tools/desk/internal/deskkit/filelock_unix.go:30) — ERROR_LOCK_VIOLATION is the documented contention error of a fail-immediately LockFileEx; every other error is returned unchanged and nil only on success, so the lock fails closed.
RISK-VALUE: DERIVED — roster mode mask = 0o022 @ statusgen/rosterowner_unix.go:24 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:23) — 0o020 is group-write and 0o002 other-write: exactly the bits that let another account rewrite the trust list; owner bits are not masked.
RISK-VALUE: DERIVED — owner binding = int(st.Uid) != uid with uid := os.Getuid() @ statusgen/rosterowner_unix.go:40 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_unix.go:39) — the roster must be owned by the account running the tool.
RISK-VALUE: DERIVED — process-group kill = Setpgid: true @ statusgen/procgroup_unix.go:21 with Kill(-pid, SIGKILL) @ statusgen/procgroup_unix.go:23 — the child leads its own group and a negative pid signals the whole group, reaching orphaned remote helpers.
RISK-VALUE: DERIVED — world SID = "S-1-1-0" @ statusgen/rosterowner_windows.go:62 (deskkit copy @ tools/desk/internal/deskkit/rosterowner_windows.go:81) — S-1-1-0 is the Windows well-known Everyone SID; a nil DACL grants everyone full access, so modelling it as a write-granting World ACE makes the evaluator refuse it.
RISK-VALUE: NAMED, NOT DERIVED — runtime effect of the windows lock values on a Windows host @ tools/desk/internal/deskkit/filelock_windows.go:28 — derived above from the API contract and source only; no Verify row executes the windows lock and this darwin host cannot, so a contended-lock run on native Windows is the missing observation. Question open: medici-finance/assay#4131.

**VERIFY: FAIL** — check-definition: 16 rows at 77ff0f2222a2 by the statusgen verifyrun execution witness, 14 pass, 2 fail, 0 could-not-run. Row 7's TryLockExclusive anchor is stale after the audit-lock helper refactor (medici-finance/assay#6443); row 8's grep catches a syscall.Stat_t string literal in two scanner test fixtures added 2026-11-17 (medici-finance/assay#7763). Neither is a regression in this brief's split. The stream index row is not edited and still reads verified; this outright fail holds the brief's coverage.



## Review
Gate: **model** (from frontmatter). All four risk answers are `no` — this is a compile-target
split of existing logic in git-revertible source; it publishes nothing, touches no workflow, and
changes no unix behaviour.

The review is not "does it compile" — rows 3 to 7 already prove that. The reviewer answers three
questions the build cannot:

1. **Is every windows degradation loud?** Read all three windows variants. Each one loses
   something (a group kill, an owner check, a flock). The reviewer confirms the loss is stated at
   the site — a doc comment for the kill, a printed `NOTICE:` for the owner check — and that no
   variant silently returns success where the unix one enforced a control. A quiet `return nil` in
   `rosterowner_windows.go` passes every executable row in this table and is exactly what this
   brief must not ship.
2. **Does the windows lock fail CLOSED?** `claim.go`'s own comments say the lock is what stops
   double-dispatch. The reviewer confirms the windows helper returns the busy sentinel on
   contention and a real error otherwise — never `nil` — and that lock and unlock cover the same
   byte range.
3. **Did unix behaviour move?** Diff the five flock call sites and the two owner checks against
   `origin/main`: the retry deadline, the 50ms sleep, and every operator-facing error string
   should be unchanged. `go test ./...` passing is necessary, not sufficient — the reviewer reads
   the strings.
