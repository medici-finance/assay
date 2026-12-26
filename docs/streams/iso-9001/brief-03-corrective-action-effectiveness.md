---
brief: assay:assay:iso-9001:03
title: A finding closes on a fired control — the corrective-action effectiveness record
why: >-
  A findings entry records that a corrective action was taken. `resolved: yes` means the work
  landed; it does not mean the failure mode can no longer occur, and nothing in the schema
  carries the difference. The register already holds the nature of the nonconformity and the
  action; it does not hold the result. The corpus already applies the right rule to its own
  audits — a finding closes only when its check goes green, never on a fix commit — and
  already demands, of any brief that adds a check, a mutation row proving the check goes RED.
  This brief generalises that shape to the register, so that closing a finding requires naming
  the command that re-establishes the failure mode is gone, the date it was run, and who ran
  it.
wave: 1
depends: ["iso-9001/01"]
unblocks: ["iso-9001/06", "iso-9001/09"]
effort: M
exec-tier: strong
exec-tier-why: >-
  A schema addition plus a severity policy over an inherited corpus. The transition scoping is
  the judgement — a rule that fires retroactively on every landed finding manufactures
  false positives and is the fastest route to an exemption file.
gate: model
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}
issues: []
schema: brief-v2
authored: 2026-08-25 (authored for the iso-9001 board)
sources:
  - "`statusgen/registerentries.go` — the findings entry schema today: `id`, `date`, `title`, `affects`, `ack`, `resolved`, the `parked-until` / `parked-by` / `parked-reason` triple, and the optional `class` / `control` pair. No effectiveness field, no date, no runner."
  - "`statusgen/findingcontrol.go` — the nearest existing thing: a recurring-class finding must name a landed control before the class counts closed. It is a NOTICE, it is scoped to recurring-class findings only, and it checks that a control LANDED rather than that it FIRES. Its header states its own escalation posture: advisory this phase, a hard error is a later, separate decision."
  - "`docs/brief-rules.md` rule 16 — a brief that adds a CHECK must include a mutation-test Verify row: revert the fix or break the guarded thing, run the check, confirm it goes RED. Where a corrective action is 'add a control', effectiveness is already demonstrated; this brief generalises the shape rather than inventing one."
  - "`docs/mistake-proofing.md` §3 D1 (a control must be shown to fire) and §3 D4 (warnings do not compose — land advisory, census, then flip fatal on a named condition; do not add a permanent NOTICE)."
  - "The parked triple as the in-tree precedent for a group of keys that are all required together, with a named human as the authority: `parked-until` + `parked-by` + `parked-reason`, 'a park is a snooze, not a mute'."
  - "depends iso-9001/01: the per-control evidence row shape — the control, the injected error, the verdict, the date, the tool version — is defined there. This brief reuses it for a finding's effectiveness record rather than inventing a second shape for the same idea."
  - "The standard-side reading: the corrective-action clause asks the organisation to evaluate the need to eliminate the cause, determine whether similar nonconformities exist or could occur elsewhere, review the EFFECTIVENESS of the action taken, and retain records of the nature of the nonconformity, the actions taken and THE RESULTS. The most-written finding against it is a correction recorded as a corrective action, followed by a record closed on the day the action was implemented with no later effectiveness check."
  - "freshness-checked 2026-08-25 @ 6871a3b (origin/main) — `git grep -n effectiveness -- statusgen/registerentries.go statusgen/findingcontrol.go` returns nothing; the field does not exist."
version: 1
id: 4001327b-51c1-4468-8ea9-3c471ce5f177
files:
    - statusgen/registerentries.go
    - statusgen/findingcontrol.go
    - docs/registers.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    run: 'git grep -nF ''field{key: "effectiveness", when: proven'' -- statusgen/rules/registers.go'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '**DEREFERENCE, inverts**: the register''s field `effectiveness` exists; there was no such field at authoring (2026-08-25 @ `6871a3b`)'
  - id: "2"
    class: host
    tags: [dereference]
    run: 'git grep -nF ''field{key: "resolved", kind: flag, must: true}'' -- statusgen/rules/registers.go'
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '**DEREFERENCE**: the field the obligation is keyed on exists under its name, and every finding must have it'
  - id: "3"
    class: host
    tags: [dereference]
    run: git grep -nF 'with(m, "class", "recurring")' -- statusgen/rules/registers.go
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '**DEREFERENCE**: the class `recurring` is real: the rule for recurring findings reads it'
  - id: "4"
    class: host
    run: git grep -n 'effectiveness' -- docs/registers.md
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the schema page documents the new keys; a lint that fails a pull request citing a rule needs the rule written down
  - id: "5"
    class: host
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      s="$d/r/docs/streams"; mkdir -p "$d/h/.config/assay" "$s/dp/records/01" "$s/findings" && : > "$s/dp/records/01/import.jsonl" || exit 1
      (umask 077; echo '# nobody is trusted' > "$d/h/.config/assay/roster.env")
      echo '# Spec' > "$d/r/docs/spec.md"; echo old > "$d/r/STATUS.md"
      printf '%s\n' 'schema: graph-repos-v1' 'cell: acme' 'repos:' '  app: {cell: acme, repo: acme/app}' > "$s/graph-repos.yaml"
      printf '%s\n' --- 'stream: dp' 'title: Made up' 'serves: app' 'status: active' 'priority: P1' 'repo: acme/app' 'board: generated' --- '# Made up' '' '<!-- statusgen:briefs:begin -->' '<!-- statusgen:briefs:end -->' > "$s/dp/README.md"
      brief() { printf '%s\n' --- 'schema: brief-v2' "brief: acme:app:dp:$1" "title: Part $1" 'authored: 2026-12-01' 'wave: 1' 'effort: S' 'gate: model' 'risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}' 'risk-why: nothing here can hurt' 'exec-tier: any' 'value: med' 'issues: []' 'depends: []' 'unblocks: []' 'outcome: none' 'sources: ["docs/spec.md"]' 'checks:' '  - {id: c1, class: ci, run: "test -f src/a.txt", expect: [{kind: exit, value: "0"}]}' > "$s/dp/brief-$1-x.md"; f="$s/dp/brief-$1-x.md"; shift; printf '%s\n' "$@" --- '# Made up' >> "$f"; }
      brief 01
      git init -q -b main "$d/r" && git -C "$d/r" config remote.origin.url https://github.com/acme/app.git && git -C "$d/r" config "url.$d/r.insteadOf" https://github.com/acme/app.git && git -C "$d/r" add -A && git -C "$d/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm start || exit 1
      lint() { env HOME="$d/h" "$d/sg" --root "$d/r" --lint --all --base HEAD > "$d/out" 2>&1; rc=$?; echo "$1: rc=$rc PROBLEM=[$(said PROBLEM)] NOTICE=[$(said NOTICE)]"; }
      said() { grep "^$1: .*F-under-test" "$d/out" | sed -E 's/^[A-Z]+: [^ ]+ \(([a-z-]+)\): .*\[([a-z-]+)\]$/\2(\1)/' | sort | paste -sd' ' -; }
      try() { name=$1; { printf '%s\n' --- 'id: F-under-test' "date: \"$2\"" 'title: Under test' 'affects: [dp/01]' "resolved: $3"; shift 3; [ $# -eq 0 ] || printf '%s\n' "$@"; printf '%s\n' --- '' body; } > "$s/findings/F-under-test.md"; lint "$name"; }
      C='effectiveness: "go test ./x"'; D='effectiveness-date: "2026-10-09"'; B='effectiveness-by: "human:ada"'
      lint clean
      try none 2026-10-08 false
      try all 2026-10-08 true "$C" "$D" "$B"
      try command 2026-10-08 true "$C"
      try date 2026-10-08 true "$D"
      try by 2026-10-08 true "$B"
      try no-by 2026-10-08 true "$C" "$D"
      try bad-date 2026-10-08 true "$C" 'effectiveness-date: yesterday' "$B"
      try blank-date 2026-10-08 true "$C" 'effectiveness-date: "  "' "$B"
      try open 2026-10-08 false "$C"
      try old 2025-01-01 true "$C"
      exit 0
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'clean: rc=0 PROBLEM=[] NOTICE=[]'}
      - {kind: stdout, op: regex, value: '(?m)^none: rc=0 PROBLEM=\[\] '}
      - {kind: lines, op: contains, value: 'all: rc=0 PROBLEM=[] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'command: rc=1 PROBLEM=[register-schema(effectiveness-by) register-schema(effectiveness-date)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'date: rc=1 PROBLEM=[register-schema(effectiveness) register-schema(effectiveness-by)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'by: rc=1 PROBLEM=[register-schema(effectiveness) register-schema(effectiveness-date)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'no-by: rc=1 PROBLEM=[register-schema(effectiveness-by)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'bad-date: rc=1 PROBLEM=[register-schema(effectiveness-date)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'blank-date: rc=1 PROBLEM=[register-schema(effectiveness-date)] NOTICE=[]'}
      - {kind: stdout, op: regex, value: '(?m)^open: rc=1 PROBLEM=\[register-schema\(effectiveness-by\) register-schema\(effectiveness-date\)\] '}
      - {kind: lines, op: contains, value: 'old: rc=1 PROBLEM=[register-schema(effectiveness-by) register-schema(effectiveness-date)] NOTICE=[]'}
    text: one or two of the three keys present is a hard error naming the missing ones; all three, or none, is silent. A date that is none, a blank value, an open finding and an old one are no way out
  - id: "6"
    class: host
    tags: [mutation]
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      s="$d/r/docs/streams"; mkdir -p "$d/h/.config/assay" "$s/dp/records/01" "$s/findings" && : > "$s/dp/records/01/import.jsonl" || exit 1
      (umask 077; echo '# nobody is trusted' > "$d/h/.config/assay/roster.env")
      echo '# Spec' > "$d/r/docs/spec.md"; echo old > "$d/r/STATUS.md"
      printf '%s\n' 'schema: graph-repos-v1' 'cell: acme' 'repos:' '  app: {cell: acme, repo: acme/app}' > "$s/graph-repos.yaml"
      printf '%s\n' --- 'stream: dp' 'title: Made up' 'serves: app' 'status: active' 'priority: P1' 'repo: acme/app' 'board: generated' --- '# Made up' '' '<!-- statusgen:briefs:begin -->' '<!-- statusgen:briefs:end -->' > "$s/dp/README.md"
      brief() { printf '%s\n' --- 'schema: brief-v2' "brief: acme:app:dp:$1" "title: Part $1" 'authored: 2026-12-01' 'wave: 1' 'effort: S' 'gate: model' 'risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}' 'risk-why: nothing here can hurt' 'exec-tier: any' 'value: med' 'issues: []' 'depends: []' 'unblocks: []' 'outcome: none' 'sources: ["docs/spec.md"]' 'checks:' '  - {id: c1, class: ci, run: "test -f src/a.txt", expect: [{kind: exit, value: "0"}]}' > "$s/dp/brief-$1-x.md"; f="$s/dp/brief-$1-x.md"; shift; printf '%s\n' "$@" --- '# Made up' >> "$f"; }
      brief 01
      git init -q -b main "$d/r" && git -C "$d/r" config remote.origin.url https://github.com/acme/app.git && git -C "$d/r" config "url.$d/r.insteadOf" https://github.com/acme/app.git && git -C "$d/r" add -A && git -C "$d/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm start || exit 1
      lint() { env HOME="$d/h" "$d/sg" --root "$d/r" --lint --all --base HEAD > "$d/out" 2>&1; rc=$?; echo "$1: rc=$rc PROBLEM=[$(said PROBLEM)] NOTICE=[$(said NOTICE)]"; }
      said() { grep "^$1: .*F-under-test" "$d/out" | sed -E 's/^[A-Z]+: [^ ]+ \(([a-z-]+)\): .*\[([a-z-]+)\]$/\2(\1)/' | sort | paste -sd' ' -; }
      try() { name=$1; { printf '%s\n' --- 'id: F-under-test' "date: \"$2\"" 'title: Under test' 'affects: [dp/01]' "resolved: $3"; shift 3; [ $# -eq 0 ] || printf '%s\n' "$@"; printf '%s\n' --- '' body; } > "$s/findings/F-under-test.md"; lint "$name"; }
      C='effectiveness: "go test ./x"'; D='effectiveness-date: "2026-10-09"'; B='effectiveness-by: "human:ada"'
      lint clean
      try bare 2026-10-08 true
      try full 2026-10-08 true "$C" "$D" "$B"
      try open 2026-10-08 false
      try part 2026-10-08 true "$C"
      exit 0
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'clean: rc=0 PROBLEM=[] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'bare: rc=1 PROBLEM=[finding-unproven(effectiveness)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'full: rc=0 PROBLEM=[] NOTICE=[]'}
      - {kind: stdout, op: regex, value: '(?m)^open: rc=0 PROBLEM=\[\] '}
      - {kind: lines, op: contains, value: 'part: rc=1 PROBLEM=[register-schema(effectiveness-by) register-schema(effectiveness-date)] NOTICE=[]'}
    text: '**mutation row (rule 16), positive control**: a finding resolved after the boundary with no record is a PROBLEM; the same finding with the record is silent; an open one owes nothing yet; a partial one is reported once, by its missing keys. Disarm the obligation and this check goes RED'
  - id: "7"
    class: host
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      s="$d/r/docs/streams"; mkdir -p "$d/h/.config/assay" "$s/dp/records/01" "$s/findings" && : > "$s/dp/records/01/import.jsonl" || exit 1
      (umask 077; echo '# nobody is trusted' > "$d/h/.config/assay/roster.env")
      echo '# Spec' > "$d/r/docs/spec.md"; echo old > "$d/r/STATUS.md"
      printf '%s\n' 'schema: graph-repos-v1' 'cell: acme' 'repos:' '  app: {cell: acme, repo: acme/app}' > "$s/graph-repos.yaml"
      printf '%s\n' --- 'stream: dp' 'title: Made up' 'serves: app' 'status: active' 'priority: P1' 'repo: acme/app' 'board: generated' --- '# Made up' '' '<!-- statusgen:briefs:begin -->' '<!-- statusgen:briefs:end -->' > "$s/dp/README.md"
      brief() { printf '%s\n' --- 'schema: brief-v2' "brief: acme:app:dp:$1" "title: Part $1" 'authored: 2026-12-01' 'wave: 1' 'effort: S' 'gate: model' 'risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}' 'risk-why: nothing here can hurt' 'exec-tier: any' 'value: med' 'issues: []' 'depends: []' 'unblocks: []' 'outcome: none' 'sources: ["docs/spec.md"]' 'checks:' '  - {id: c1, class: ci, run: "test -f src/a.txt", expect: [{kind: exit, value: "0"}]}' > "$s/dp/brief-$1-x.md"; f="$s/dp/brief-$1-x.md"; shift; printf '%s\n' "$@" --- '# Made up' >> "$f"; }
      brief 01
      git init -q -b main "$d/r" && git -C "$d/r" config remote.origin.url https://github.com/acme/app.git && git -C "$d/r" config "url.$d/r.insteadOf" https://github.com/acme/app.git && git -C "$d/r" add -A && git -C "$d/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm start || exit 1
      lint() { env HOME="$d/h" "$d/sg" --root "$d/r" --lint --all --base HEAD > "$d/out" 2>&1; rc=$?; echo "$1: rc=$rc PROBLEM=[$(said PROBLEM)] NOTICE=[$(said NOTICE)]"; }
      said() { grep "^$1: .*F-under-test" "$d/out" | sed -E 's/^[A-Z]+: [^ ]+ \(([a-z-]+)\): .*\[([a-z-]+)\]$/\2(\1)/' | sort | paste -sd' ' -; }
      try() { name=$1; { printf '%s\n' --- 'id: F-under-test' "date: \"$2\"" 'title: Under test' 'affects: [dp/01]' "resolved: $3"; shift 3; [ $# -eq 0 ] || printf '%s\n' "$@"; printf '%s\n' --- '' body; } > "$s/findings/F-under-test.md"; lint "$name"; }
      C='effectiveness: "go test ./x"'; D='effectiveness-date: "2026-10-09"'; B='effectiveness-by: "human:ada"'
      lint clean
      try old 2026-10-07 true
      try old-recurring 2026-10-07 true 'class: recurring' 'control: tools/check'
      try boundary 2026-10-08 true
      exit 0
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'clean: rc=0 PROBLEM=[] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'old: rc=0 PROBLEM=[] NOTICE=[finding-unproven-old(effectiveness)]'}
      - {kind: lines, op: contains, value: 'old-recurring: rc=0 PROBLEM=[] NOTICE=[finding-unproven-old(effectiveness)]'}
      - {kind: lines, op: contains, value: 'boundary: rc=1 PROBLEM=[finding-unproven(effectiveness)] NOTICE=[]'}
    text: 'the promotion is transition-scoped: a finding dated before the boundary produces a NOTICE and never a PROBLEM, a recurring one too; the boundary day itself is a PROBLEM'
  - id: "8"
    class: host
    tags: [neighbour]
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      s="$d/r/docs/streams"; mkdir -p "$d/h/.config/assay" "$s/dp/records/01" "$s/findings" && : > "$s/dp/records/01/import.jsonl" || exit 1
      (umask 077; echo '# nobody is trusted' > "$d/h/.config/assay/roster.env")
      echo '# Spec' > "$d/r/docs/spec.md"; echo old > "$d/r/STATUS.md"
      printf '%s\n' 'schema: graph-repos-v1' 'cell: acme' 'repos:' '  app: {cell: acme, repo: acme/app}' > "$s/graph-repos.yaml"
      printf '%s\n' --- 'stream: dp' 'title: Made up' 'serves: app' 'status: active' 'priority: P1' 'repo: acme/app' 'board: generated' --- '# Made up' '' '<!-- statusgen:briefs:begin -->' '<!-- statusgen:briefs:end -->' > "$s/dp/README.md"
      brief() { printf '%s\n' --- 'schema: brief-v2' "brief: acme:app:dp:$1" "title: Part $1" 'authored: 2026-12-01' 'wave: 1' 'effort: S' 'gate: model' 'risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}' 'risk-why: nothing here can hurt' 'exec-tier: any' 'value: med' 'issues: []' 'depends: []' 'unblocks: []' 'outcome: none' 'sources: ["docs/spec.md"]' 'checks:' '  - {id: c1, class: ci, run: "test -f src/a.txt", expect: [{kind: exit, value: "0"}]}' > "$s/dp/brief-$1-x.md"; f="$s/dp/brief-$1-x.md"; shift; printf '%s\n' "$@" --- '# Made up' >> "$f"; }
      brief 01
      git init -q -b main "$d/r" && git -C "$d/r" config remote.origin.url https://github.com/acme/app.git && git -C "$d/r" config "url.$d/r.insteadOf" https://github.com/acme/app.git && git -C "$d/r" add -A && git -C "$d/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm start || exit 1
      lint() { env HOME="$d/h" "$d/sg" --root "$d/r" --lint --all --base HEAD > "$d/out" 2>&1; rc=$?; echo "$1: rc=$rc PROBLEM=[$(said PROBLEM)] NOTICE=[$(said NOTICE)]"; }
      said() { grep "^$1: .*F-under-test" "$d/out" | sed -E 's/^[A-Z]+: [^ ]+ \(([a-z-]+)\): .*\[([a-z-]+)\]$/\2(\1)/' | sort | paste -sd' ' -; }
      try() { name=$1; { printf '%s\n' --- 'id: F-under-test' "date: \"$2\"" 'title: Under test' 'affects: [dp/01]' "resolved: $3"; shift 3; [ $# -eq 0 ] || printf '%s\n' "$@"; printf '%s\n' --- '' body; } > "$s/findings/F-under-test.md"; lint "$name"; }
      C='effectiveness: "go test ./x"'; D='effectiveness-date: "2026-10-09"'; B='effectiveness-by: "human:ada"'
      lint clean
      t=$(date -u +%F)
      try open-none "$t" false
      try open-one-off "$t" false 'class: one-off'
      try open-recurring "$t" false 'class: recurring'
      try resolved-none 2026-10-08 true 'control: tools/check'
      try resolved-one-off 2026-10-08 true 'class: one-off' 'control: tools/check'
      exit 0
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'clean: rc=0 PROBLEM=[] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'open-none: rc=0 PROBLEM=[] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'open-one-off: rc=0 PROBLEM=[] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'open-recurring: rc=0 PROBLEM=[] NOTICE=[finding-recurring(control)]'}
      - {kind: lines, op: contains, value: 'resolved-none: rc=1 PROBLEM=[finding-unproven(effectiveness)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'resolved-one-off: rc=1 PROBLEM=[finding-unproven(effectiveness)] NOTICE=[]'}
    text: '**neighbour row (rule 17)**: a finding with no `class:` or `class: one-off` draws nothing from the rule for recurring findings; resolved without a record it owes the same as any other finding. A recurring one beside them shows that the rule is awake'
  - id: "9"
    class: host
    run: cd statusgen && go test ./... -count=1
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: the full lint suite passes
  - id: "10"
    class: host
    run: git grep -cE -e 'presence' -e 'adequacy' -- statusgen/findingcontrol.go statusgen/registerentries.go statusgen/effectiveness.go
    expect:
      - {kind: exit, op: ==, value: "0"}
    waits: The message no longer says that only the presence of the proof is checked, not its quality.
    text: a non-zero count — the presence-not-adequacy boundary is stated in the source the failure message is built from
  - id: "11"
    class: host
    run: cd statusgen && go run . --root .. --lint
    expect:
      - {kind: exit, op: ==, value: "0"}
    text: '`LINT: PASS` — no `PROBLEM:` line tagged `effectiveness-partial`, `effectiveness-missing` or `finding-control-unfired`, so the inherited register is not made fatal. **Census**: every line carrying either closure tag is a `NOTICE:` on a finding dated before 2026-10-08; at implementation (2026-10-08) there is exactly one — `NOTICE: [effectiveness-missing]` for `F-path-claim-tree` (resolved, dated 2026-09-02, no record). This row shows the tree is not made fatal; it does NOT show the closure rules fire (row 12 does)'
  - id: "12"
    class: host
    tags: [mutation, flow]
    run: |-
      d=$(mktemp -d) || exit 1; trap 'rm -rf "$d"' 0
      (cd statusgen && GOWORK=off go build -o "$d/sg" .) || exit 1
      s="$d/r/docs/streams"; mkdir -p "$d/h/.config/assay" "$s/dp/records/01" "$s/findings" && : > "$s/dp/records/01/import.jsonl" || exit 1
      (umask 077; echo '# nobody is trusted' > "$d/h/.config/assay/roster.env")
      echo '# Spec' > "$d/r/docs/spec.md"; echo old > "$d/r/STATUS.md"
      printf '%s\n' 'schema: graph-repos-v1' 'cell: acme' 'repos:' '  app: {cell: acme, repo: acme/app}' > "$s/graph-repos.yaml"
      printf '%s\n' --- 'stream: dp' 'title: Made up' 'serves: app' 'status: active' 'priority: P1' 'repo: acme/app' 'board: generated' --- '# Made up' '' '<!-- statusgen:briefs:begin -->' '<!-- statusgen:briefs:end -->' > "$s/dp/README.md"
      brief() { printf '%s\n' --- 'schema: brief-v2' "brief: acme:app:dp:$1" "title: Part $1" 'authored: 2026-12-01' 'wave: 1' 'effort: S' 'gate: model' 'risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: no}' 'risk-why: nothing here can hurt' 'exec-tier: any' 'value: med' 'issues: []' 'depends: []' 'unblocks: []' 'outcome: none' 'sources: ["docs/spec.md"]' 'checks:' '  - {id: c1, class: ci, run: "test -f src/a.txt", expect: [{kind: exit, value: "0"}]}' > "$s/dp/brief-$1-x.md"; f="$s/dp/brief-$1-x.md"; shift; printf '%s\n' "$@" --- '# Made up' >> "$f"; }
      brief 01
      git init -q -b main "$d/r" && git -C "$d/r" config remote.origin.url https://github.com/acme/app.git && git -C "$d/r" config "url.$d/r.insteadOf" https://github.com/acme/app.git && git -C "$d/r" add -A && git -C "$d/r" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -qm start || exit 1
      lint() { env HOME="$d/h" "$d/sg" --root "$d/r" --lint --all --base HEAD > "$d/out" 2>&1; rc=$?; echo "$1: rc=$rc PROBLEM=[$(said PROBLEM)] NOTICE=[$(said NOTICE)]"; }
      said() { grep "^$1: .*F-under-test" "$d/out" | sed -E 's/^[A-Z]+: [^ ]+ \(([a-z-]+)\): .*\[([a-z-]+)\]$/\2(\1)/' | sort | paste -sd' ' -; }
      try() { name=$1; { printf '%s\n' --- 'id: F-under-test' "date: \"$2\"" 'title: Under test' 'affects: [dp/01]' "resolved: $3"; shift 3; [ $# -eq 0 ] || printf '%s\n' "$@"; printf '%s\n' --- '' body; } > "$s/findings/F-under-test.md"; lint "$name"; }
      C='effectiveness: "go test ./x"'; D='effectiveness-date: "2026-10-09"'; B='effectiveness-by: "human:ada"'
      lint clean
      try new 2026-10-08 true
      try old 2026-10-07 true
      try recurring 2026-10-08 true 'class: recurring' 'control: tools/check'
      try part 2026-10-08 true "$C"
      try full 2026-10-08 true "$C" "$D" "$B"
      exit 0
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'clean: rc=0 PROBLEM=[] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'new: rc=1 PROBLEM=[finding-unproven(effectiveness)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'old: rc=0 PROBLEM=[] NOTICE=[finding-unproven-old(effectiveness)]'}
      - {kind: lines, op: contains, value: 'recurring: rc=1 PROBLEM=[finding-unproven(effectiveness)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'part: rc=1 PROBLEM=[register-schema(effectiveness-by) register-schema(effectiveness-date)] NOTICE=[]'}
      - {kind: lines, op: contains, value: 'full: rc=0 PROBLEM=[] NOTICE=[]'}
    text: '**mutation row (rule 16) at the enforcement point**: drives `--lint` over a made-up repository. A finding resolved after the boundary with no record exits non-zero with one PROBLEM; the same finding dated before it leaves the exit at 0 with a NOTICE; a recurring finding with a control that is there exits non-zero with one PROBLEM; a partial record exits non-zero and names the missing keys; a complete one passes. Take the rules out of the lint and this check goes RED'
---

# Brief 03 — the effectiveness record

## Context

single-point-of-failure: after this brief, the lint's presence obligation is the control
standing between a finding closed on a fix commit and a clean register. It is deliberately a
thin one — it proves an effectiveness record EXISTS and was attributed and dated, not that
the named command actually re-establishes anything. The independent second layer is
unchanged and must stay: the reviewer question "does this command genuinely fail if the
failure mode returned?" is asked at a different time, by a different actor, on different
evidence. This brief adds a floor; the failure message must say so.

files:
- `statusgen/registerentries.go` (implementation home) — the findings entry schema.
- `statusgen/findingcontrol.go` — the severity path for a recurring-class finding, which this brief extends from "a control landed" to "a control was shown to fire".
- `docs/registers.md` — the schema documentation for the new keys.

facts:
- **Three keys, required together, or none.** Mirror the parked triple exactly:
  `effectiveness:` (the command, verbatim, that re-establishes the failure mode is gone),
  `effectiveness-date:` and `effectiveness-by:` (a `human:<name>` or a runner identity, in the
  same shape the Verified cell already uses). One or two of the three present is a hard
  error, the same way a half-filled park is: a partial record is worse than no record because
  it reads as one.
- **The severity must be transition-scoped by the finding's own `date:`.** A finding dated on
  or after the field's introduction and carrying `resolved: yes` owes the triple as a
  PROBLEM; an earlier finding owes it as a NOTICE. The inherited corpus is not made fatal by
  this change. Encode the boundary date as a named constant with a comment, not an inline
  literal, so a reviewer can find and argue with it.
- **`findingcontrol` escalates in the same change, and only for the class it already covers.**
  Once the triple exists, a `class: recurring` finding with `resolved: yes` and a landed
  `control:` but no effectiveness record is the exact gap that check was written to surface —
  promote it there from NOTICE to PROBLEM, under the same date scoping. Leave one-off
  findings alone: `findingcontrol`'s own header says an absent `class:` reads as one-off and
  must never be flagged, and widening that here would be a second decision hiding inside this
  one.
- **Do not add a `cause:` field in this brief.** Root-cause capture is a real gap and it is a
  different obligation with a different failure mode (a cause stated as a restatement of the
  symptom passes any presence check). Presence of a `cause:` string proves nothing, so a lint
  obligation on it would be proofing judgement, which D7 forbids. Name it as out of scope in
  the coverage note.
- **This check must survive the firing audit.** `--lint-audit` flags a rule that has never
  fired as a retirement candidate. This rule needs its own positive control — which is the
  rule applied to itself, and is the point.
- **Rule-tag every emitted message.** New PROBLEM/NOTICE lines carry a stable `[rule-tag]`
  bracket token, the convention `statusgen/lintaudit.go` already extracts; an untagged line
  falls into the unattributed bucket and is invisible to the firing audit.

## Ground rules
- NEVER git push / trigger workflows. Feature branch + draft PR only.
- Stop at `implemented` — you do not set verified/done.
- NEVER commit `STATUS.md` on this branch (generated, single-writer = main CI).
- If anything is unclear or contradicts repo state: report NEEDS_CONTEXT, don't guess.

## Task

1. **Add the three optional keys to the findings entry struct** in
   `statusgen/registerentries.go`, beside the parked triple, with a comment stating what each
   is for and that the three are required together.
2. **Enforce the all-or-nothing rule**: one or two of the three present is a hard error naming
   which are missing. Reuse the parked triple's existing message shape rather than inventing a
   second dialect.
3. **Add the closure obligation**, transition-scoped by the finding's `date:` against a named
   constant: `resolved: yes` on or after the boundary without the triple is a PROBLEM; before
   it, a NOTICE. Carry a rule-tag.
4. **Promote the `findingcontrol` path for recurring-class findings** from NOTICE to PROBLEM,
   under the same date scoping, when the effectiveness record is absent. Do not change the
   behaviour for `class:` absent or `class: one-off`.
5. **Write the failure message to be actionable and honest.** It names the finding ID, states
   which of the three keys are missing, states that the check verifies the record's PRESENCE
   and attribution and not whether the named command re-establishes anything, and points at
   rule 16's mutation row as the worked example of what a good one looks like.
6. **Document the keys in `docs/registers.md`** in the shared-conventions section, in the same
   register as the parked triple, with one sentence of reason each. Record the coverage
   boundary beside them (D6): root cause is deliberately not a field, and a present
   effectiveness command is not a demonstration that it fires.
7. **Positive control on this check — the rule applied to itself.** Tests that inject a
   `resolved: yes` finding after the boundary with no triple and assert a PROBLEM; the same
   finding with the triple asserting silence; a finding dated before the boundary asserting a
   NOTICE and not a PROBLEM; and a partial triple asserting the all-or-nothing error.

## Verify (executable — no prose-only DoD items)

## Evidence
<!-- appended at implementation time: one row per Verify item —
     (command, exit code, output line(s) or hash, date, runner).
     "verified" status in the stream README requires this section filled
     by someone who did NOT implement. -->

### Non-implementer verifier run — 2026-10-08 assay-verifier-app[bot] @ aff2ef11c744 (claude-opus-5-5) (on-behalf-of human:ian)

First verify pass on merged main. Subject: main aff2ef11c744, confirmed equal to the forge's main by an independent API read at run time. The implementing commit is 62c570391240 (#2374); the six commits between it and the subject touch none of the implementation files, the test file or docs/registers.md. All twelve rows were run by hand (go1.27.1 darwin/arm64, no network or cluster contact), then again by statusgen v1.0.32 verifyrun. The desk re-ran rows 10 and 11 itself at the same sha: exit 0 each, and `statusgen verifyrun --check` on the brief reads 12 pass, 0 fail, 0 could-not-run/missing.


- **The Verify table was edited by the implementing change.** #2374 is the only commit that changes this brief's Verify table: the Verify section is byte-identical at the authoring commit, after #736, after #2072 and at the parent of #2374 (four equal SHA-256 hashes of the section), and differs only after #2374. Two earlier commits touch the brief outside that table, #736 (frontmatter schema migration) and #2072 (one `unblocks` entry). The diff #2374 makes to the brief is one hunk covering the Verify table alone. What moved, compared row by row against the table before that commit:
  - Rows 1, 2, 3, 4 and 9: a Class cell was added; command and Expect are byte-identical.
  - Rows 5, 6, 7 and 8: tightened. The earlier form ran an unanchored `-run` selector across `./...` and exited 0 when no test matched; the present form anchors the test name and requires its `--- PASS:` line. Row 9 still runs `./...`.
  - Row 10: one path was added to the searched set, so a match in the added file alone would now satisfy it. Not load-bearing here: the earlier command, run by hand at the subject sha, also exits 0, with one match in each of its two files.
  - Row 11: the command is unchanged; the Expect was relaxed from zero firings of the new rule on this repo's register to exit 0, `LINT: PASS`, no PROBLEM, and exactly one advisory NOTICE (`F-path-claim-tree`). The earlier wording would not hold at the subject sha, because the rule does fire once as a NOTICE. The exit-code half is the same before and after.
  - Row 12: added, a mutation row at the lint entry point.
  - No row was dropped (11 before, 12 after) and no exit code is neutralised.
- **The same run, read the way docs/protected-paths.md reads an implementer-edited table.** That rule sends the status transition to a human, reads existing rows with their pre-change text and reports a row the change added as `author-added`, never `pass`. It is keyed to the `wrote-to-the-test` label, which #2374 does not carry, so it does not bind this brief by its letter; the reading is given so the decision can be made from this record. Rows 1, 2, 3, 4 and 9: unchanged, pass. Rows 5, 6, 7, 8 and 10: the pre-change commands exit 0 at the subject sha (rows 5 to 8 re-run by the desk on a scratch copy outside the worktree, each printing `ok github.com/medici-finance/assay/statusgen`; row 10 as stated above). Row 11: the pre-change Expect is not met, because the rule fires once as a NOTICE. Row 12: `author-added`. The 12 of 12 below is therefore a statement about the table as merged.
- **Rows 6 and 12 claim a RED under mutation that their commands cannot show.** Both claims were checked on scratch copies of the statusgen directory, outside the worktree, and both hold as stated in the table above.

RISK-VALUE scope: all four risk answers are no. Enumeration covered the non-test Go diff of 62c570391240 (seven files under statusgen) and the brief's Deliverables. One bound was found, the boundary date; the other literals are a date layout string and three rule tags, which are identifiers, not bounds.

RISK-VALUE: DERIVED — effectivenessBoundary = "2026-10-08" @ statusgen/effectiveness.go:42 — the brief fixes the boundary as the date the field is introduced, and the field was introduced by 62c570391240, committed 2026-10-08 (the same calendar date in the committer's zone and in UTC). The comparison at statusgen/effectiveness.go:128 is inclusive, matching the brief's "on or after".

VERIFY: PASS — 12 of 12 rows meet Expect by hand and hold a pass witness; no defect was found in the deliverable.

**The board row is not changed by this run and stays `implemented`.** Because the implementing change edited the table this run executes (first two bullets above), the status change is left to a maintainer, and #2404 is the open item that owns that decision. Review notes recorded internally; maintainer follow-up required (#2374).

The table below is the statusgen verifyrun witness for this run, verbatim (exit 0).


### Non-implementer verifier run — 2026-10-11 assay-verifier-app[bot] @ 7808e0f17daa (claude-opus-5-5) (on-behalf-of human:ian)

Re-verify on merged main. Subject: main 7808e0f17daa (the dispatcher's attested source; the home is a detached worktree of it). The implementing commit is still 62c570391240 (#2374); between the prior subject aff2ef11c744 and this one, the only change to an implementation file of this brief is seven added lines in statusgen/registerentries.go for the intake triage stamp (desk-supervision/33), outside the findings entry. Admission: `deskdispatch --check-verifier` exit 0 before any row. All twelve rows were run by hand as written (go1.27.1 darwin/arm64, git 2.56.0, KUBECONFIG=/dev/null, no cluster contact); every Go row (5 to 9, 11, 12) was then rerun as a diagnostic with GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1. Then statusgen v1.0.39 verifyrun wrote the witness below. No row carries a check:ci class, so the network sandbox did not apply to any row.


- **The witness records row 9 as fail; the hand runs do not, and the cause is the witness's own row environment.** An admitted verifyrun runs rows under admittedRowEnv (statusgen/verifieradmission.go), which adds GIT_NO_REPLACE_OBJECTS=1 and GIT_CONFIG_COUNT=2 (grep.patternType=default, grep.extendedRegexp=false), among others. Two statusgen tests read the inherited environment: TestVflipReplaceObject (from #2095) fails when GIT_NO_REPLACE_OBJECTS=1 is inherited ("positive control: the replacement must be in effect for a plain read"), and TestAdmittedRowsPinGrep/control (from #2324) fails when the grep pins are inherited ("plant did not land: grep.patternType=fixed did not change the match"). Reproduced by hand at this sha: row 9's command under the admitted variables exits 1 with exactly those two FAILs; each variable alone fails exactly its one test; the same two tests pass with neither set. Neither test belongs to this brief. Only TestVflipReplaceObject is new since the prior subject; TestAdmittedRowsPinGrep and the grep pins in admittedRowEnv already existed at aff2ef11c744. The earlier run carries no Verification-Attestation line, and admittedRowEnv applies only to an admitted run (statusgen/verifyrun.go), so its rows most likely ran without these variables, which would explain why row 9 passed then. This is a test-hermeticity defect in the statusgen suite, surfaced by the witness; it is no defect in this brief's deliverable. Until it is fixed, `statusgen verifyrun --check` on this brief reads 11 pass, 1 fail.
- **Mutation claims of rows 6 and 12 re-checked.** Both hold, on scratch copies of statusgen and forgeread outside the home (row 12's partial-record subtest stays green under that mutation; the test still goes RED as the row states).
- **The implementer-edited Verify table** (prior run's first two notes) is unchanged at this sha, and the decision on it still sits with the human owner named there.

RISK-VALUE scope: all four risk answers are no. Enumeration covered the non-test Go diff of 62c570391240 (seven files under statusgen), the one later change to those files (intake triage fields, not this brief's), and the brief's Deliverables. One bound was found, the boundary date; the other literals are the date layout string "2006-01-02" at statusgen/effectiveness.go:55 and the three rule tags at statusgen/effectiveness.go:47 to 49, which are identifiers, not bounds.

RISK-VALUE: DERIVED — effectivenessBoundary = "2026-10-08" @ statusgen/effectiveness.go:42 — the brief fixes the boundary as the date the field is introduced; the field was introduced by 62c570391240, committed 2026-10-08 10:08:24 -0500 (2026-10-08 in UTC too). The comparison in effectivenessOwed (statusgen/effectiveness.go:128) is !opened.Before(boundary), inclusive, matching the brief's "on or after".

**VERIFY: PASS** — 12 of 12 rows meet Expect by hand at 7808e0f17daa, as written and under the diagnostic git config; the verifyrun witness disagrees on row 9 only, for the environment cause in the first note, which lies outside this brief's deliverable.

The table below is the statusgen verifyrun witness for this run, verbatim (exit 1, row 9 fail as explained above); the Verification-Attestation line under it is this run's admission binding.

Verification-Attestation: medici-finance/assay#2607 run=c581b9060e1d87e0d0fa1a9657ccc6c86b68e68a5f58d20e8905819817f13638 source=7808e0f17daae18a2b38891c1d2d18147fba9459 brief=docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md model=claude-opus-5-5 tier=any

### Non-implementer verifier run — 2026-10-15 assay-verifier-app[bot] @ bbf8e3516245 (claude-opus-5-5)

Input-changed re-verify on merged main. Subject: main bbf8e3516245 (the dispatcher's attested source; the home is a detached worktree of it). The implementing commit is still 62c570391240 (#2374). Between the prior subject 7808e0f17daa and this one, statusgen/effectiveness.go, statusgen/effectiveness_test.go, statusgen/findingcontrol.go, statusgen/registerentries.go and docs/registers.md are unchanged; statusgen/main.go changed (35 lines added, 9 removed, for the verify-integrity fail-first audit and a claim-decay fix), and the two closure-rule calls in run() that row 12 guards are intact. Admission: `deskdispatch --check-verifier` exit 0 before any row. The statusgen v1.0.42 verifyrun witness ran first, on the clean tree; then all twelve rows were run by hand as written (go1.27.2 darwin/arm64, git 2.56.0, KUBECONFIG=/dev/null, no cluster contact). No row carries a check:ci class, so the network sandbox did not apply to any row.


- **The witness records row 9 as fail; the hand run does not. The cause is the same environment defect as on 2026-10-11, tracked as #2715.** An admitted verifyrun runs rows under admittedRowEnv (statusgen/verifieradmission.go:67), which adds GIT_NO_REPLACE_OBJECTS=1 and the GIT_CONFIG_COUNT grep pins. TestVflipReplaceObject and TestAdmittedRowsPinGrep/control read the inherited environment and fail under it. Neither test belongs to this brief, and this is no defect in its deliverable. Until #2715 is fixed, `statusgen verifyrun --check` on this brief reads 11 pass, 1 fail.
- **The implementer-edited Verify table** noted on the first run is unchanged at this sha.

RISK-VALUE scope: all four risk answers are no. Enumeration covered the non-test Go diff of 62c570391240 (seven files under statusgen), the later changes to those files up to bbf8e3516245 (intake triage fields in registerentries.go, fail-first and claim-decay changes in main.go, none of them in this brief's scope), and the brief's Deliverables. One bound was found, the boundary date. The other literals are the date layout "2006-01-02" at statusgen/effectiveness.go:55 and the three rule tags at statusgen/effectiveness.go:47 to 49. These are identifiers, not bounds.

RISK-VALUE: DERIVED — effectivenessBoundary = "2026-10-08" @ statusgen/effectiveness.go:42 — the brief fixes the boundary as the date the field is introduced; the field was introduced by 62c570391240, committed 2026-10-08 10:08:24 -0500 (2026-10-08 in UTC too). The comparison in effectivenessOwed (statusgen/effectiveness.go:128) is !opened.Before(boundary), which is inclusive and matches the brief's "on or after".

**VERIFY: PASS** — 12 of 12 rows meet Expect by hand at bbf8e3516245; the verifyrun witness disagrees on row 9 only, because of the admitted-environment test defect tracked in #2715, which lies outside this brief's deliverable.

The table below is the statusgen verifyrun witness for this run, verbatim (exit 1, row 9 fail as explained above); the Verification-Attestation line under it is this run's admission binding.

Verification-Attestation: medici-finance/assay#3042 run=488f29a1e360489b926e7f826a61d124c5921315fd918adb5ff460641e014b9b source=bbf8e351624538c2a03159cd5a58116fb97fc293 brief=docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md model=claude-opus-5-5 tier=any


Non-implementer verifier run, 2026-10-19, assay-verifier-app[bot] (claude-opus-5-5) (on-behalf-of human:ian): input-changed re-verify on merged main. Subject: main 810a5edf064b (the dispatcher's attested source; the home is a detached worktree of it). The table directly above is the statusgen verifyrun witness for this run: exit 0, 12 pass and 0 fail. It ran on a local docker container, image assay-verify:go1.27 (id sha256:955fd6c46c93, built FROM golang:1.27.2-trixie, git 2.47), with `--network none`, sandbox=container-netns and the engine's default seccomp profile, under the driver's 2026-10-19 interim-runner and substance-over-environment rulings (recorded on the private house tracker). Admission: `deskdispatch --check-verifier` exit 0 before the witness ran and exit 0 after it, both bound to the attestation below. All twelve rows were also run by hand on the host (go1.27.2 darwin/arm64, git 2.56.0, KUBECONFIG=/dev/null, no cluster contact). Rows 1 to 8 and 10 to 12 met Expect there too. Row 12's mutation was re-checked on a scratch clone at this sha, outside the home: with the effP and fcP appends in run() redirected to the notices, `--- FAIL: TestEffClosureLintEntryPoint` (subtests post-boundary resolved and recurring with landed control), exit 1.

The prior Evidence verdict was PASS on 2026-10-15 at bbf8e3516245. Between that commit and this one, statusgen/effectiveness.go, statusgen/effectiveness_test.go, statusgen/findingcontrol.go, statusgen/registerentries.go and docs/registers.md are unchanged. statusgen/main.go changed (+176/-108, from eleven unrelated features and fixes); the two closure-rule calls in run() are untouched. Separately, commit 1afd2485c (#3279) isolated the Git-fixture tests from the admitted row controls. That fix is why row 9 now passes in the witness, after failing in the 2026-10-11 and 2026-10-15 witnesses for the cause tracked in #2715.

- **Row 9 by hand on the host: environment only (host timing), not a deliverable defect.** Both as-written runs of `cd statusgen && go test ./... -count=1` on darwin exited 1 at Go's default 10m package timeout (`panic: test timed out after 10m0s`; FAIL github.com/medici-finance/assay/statusgen 600.2s), each stopped inside a different unrelated test, with no `--- FAIL` line. The sub-packages contexthandoff, evaluation, productintent and streamview passed. A diagnostic run, `go test . -count=1 -timeout 40m`, exited 0 with `ok github.com/medici-finance/assay/statusgen 422.495s`, and the container witness ran the row as written and passed (exit 0). The row's assertion is about the suite passing, not about the environment, so it counts as PASS. The darwin host is shared with other sessions, and the package's run time there is close to the 10m default.

RISK-VALUE scope: all four risk answers are no. Enumeration covered the non-test Go diff of 62c570391240, the changes since bbf8e3516245 to the files that deliver this brief (only statusgen/main.go, none of them in this brief's scope or touching its calls), and the brief's Deliverables. One bound was found, the boundary date. The date layout "2006-01-02" and the three rule tags in statusgen/effectiveness.go are identifiers, not bounds.

RISK-VALUE: DERIVED — effectivenessBoundary = "2026-10-08" @ statusgen/effectiveness.go:42 — the brief fixes the boundary as the date the field is introduced. 62c570391240 introduced the field and was committed 2026-10-08 10:08:24 -0500 (also 2026-10-08 in UTC). effectivenessOwed compares with !opened.Before(boundary), which is inclusive and matches the brief's "on or after".

**VERIFY: PASS** — 12 of 12 rows pass with 0 fail in the container witness at 810a5edf064b; the only by-hand difference is row 9 hitting the default 10m test timeout on the loaded darwin host, which passes there with a longer timeout and is no defect in this brief's deliverable.

Verification-Attestation: medici-finance/assay#3531 run=28c8346b6911d9f33226f49136ffec69b432ca99081523717c734c7e0c0a675d source=810a5edf064b0d7e76a49c0d8b74b1d3f2dbd442 brief=docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md model=claude-opus-5-5 tier=strong

### Non-implementer verifier run — 2026-10-21 assay-verifier-app[bot] @ 836aa874936c (claude-opus-5-5)

Input-changed re-verify on merged main. Subject: main 836aa874936c (the dispatcher's attested source; the home is a detached worktree of it). The implementing commit is still 62c570391240 (#2374). Between the prior subject 810a5edf064b and this one, statusgen/effectiveness.go, statusgen/effectiveness_test.go, statusgen/findingcontrol.go, statusgen/registerentries.go and docs/registers.md are unchanged; statusgen/main.go (+63/-8) and statusgen/load.go (+3) changed for unrelated features, and the two closure-rule calls in run() that row 12 guards (the effP and fcP appends to problems) are intact. Admission: `deskdispatch --check-verifier` exit 0 before any row. All twelve rows were run as written on the host (go1.27.2 darwin/arm64, git 2.56.0, KUBECONFIG=/dev/null, no cluster contact); row 9 was also run as written in a local docker container (image assay-verify:go1.27, go1.27.2 linux/arm64, git 2.47.3, `--network none`, host module cache mounted read-only with GOPROXY=off) on a fresh clone at this sha in a fresh mktemp -d dir outside the home.


- **Row 9 on the host is an environment result (host timing), not a deliverable defect.** The as-written host run hit Go's default 10m package timeout on a darwin host shared with other sessions (load average about 29), with no test failure recorded; the same command, as written, passed in the offline container at this sha, and the supplemental 45m host probe passed. The row's obligation is that the suite passes, and the container run shows it does. The same host-timeout shape was recorded on 2026-10-19.
- **Row 12's partial-record subtest stays green under the run() mutation.** The partial-triple error reaches the lint by a path other than the two closure-rule appends, so this mutation does not disarm it; row 5 covers that rule directly. Same observation as the three prior runs.

RISK-VALUE scope: all four risk answers are no. Enumeration covered the non-test Go diff of 62c570391240, the changes since 810a5edf064b to the files that deliver this brief (statusgen/main.go and statusgen/load.go, none in this brief's scope or touching its calls), and the brief's Deliverables. One bound was found, the boundary date. The date layout "2006-01-02" and the three rule tags (effectiveness-partial, effectiveness-missing, finding-control-unfired) in statusgen/effectiveness.go are identifiers, not bounds.

RISK-VALUE: DERIVED — effectivenessBoundary = "2026-10-08" @ statusgen/effectiveness.go:42 — the brief fixes the boundary as the date the field is introduced; 62c570391240 introduced the field and was committed 2026-10-08 10:08:24 -0500 (also 2026-10-08 in UTC). effectivenessOwed compares with !opened.Before(boundary) at statusgen/effectiveness.go:128, which is inclusive and matches the brief's "on or after".

**VERIFY: PASS** — 12 of 12 rows meet Expect at 836aa874936c; row 9 passes as written in the offline container, and its host run only hit the default 10m test timeout on the loaded darwin host, which is no defect in this brief's deliverable.

Verification-Attestation: medici-finance/assay#3920 run=26e4d03ad813386cff89b62e291f8f50c5846def5961624efd979433b0ba6570 source=836aa874936cfdb5dc292e634f7fe57212df1057 brief=docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md model=claude-opus-5-5 tier=strong

### Non-implementer verifier run — 2026-10-22 assay-verifier-app[bot] @ 05dc9fbc88f2 (claude-opus-5-5)

Input-changed re-verify on merged main. Subject: main 05dc9fbc88f2 (the dispatcher's attested source, equal to the forge's main by an API read at run time; the home is a detached worktree of it). The implementing commit is still 62c570391240 (#2374). Between the prior subject 836aa874936c and this one, statusgen/effectiveness.go, statusgen/effectiveness_test.go, statusgen/findingcontrol.go, statusgen/registerentries.go, statusgen/load.go and docs/registers.md are unchanged; statusgen/main.go changed (+9/-1, a new context subcommand intercept and its name in the known-subcommands list), and the two closure-rule calls in run() that row 12 guards (the effP and fcP appends to problems) are intact. Admission: `deskdispatch --check-verifier` exit 0 before any row. Instruments: go1.27.2 darwin/arm64, git 2.56.0, KUBECONFIG=/dev/null, no cluster contact.

The acceptance evidence is the statusgen verifyrun witness below, written by the tool in write mode on the clean home (installed statusgen v1.0.54; exit 0; 12 of 12 rows pass exit=0, row 9 included). No row carries a check:ci class, so the network-off sandbox (and the container-netns mode) did not apply to any row; the witness ran every row on the host as written.

- **Mutation claims of rows 6 and 12 re-checked** on a scratch clone at this sha outside the home. With the fatal case in effectivenessRoute (statusgen/effectiveness.go:137) appending to the notices, `go test . -count=1 -run '^TestEffectivenessMissingOnResolvedIsAProblem$' -v` exits 1 on `--- FAIL: TestEffectivenessMissingOnResolvedIsAProblem`. With both closure-rule appends in run() (statusgen/main.go:715 and :718) sent to the notices, `go test . -count=1 -run '^TestEffClosureLintEntryPoint$' -v` exits 1 on `--- FAIL: TestEffClosureLintEntryPoint`, the post-boundary and recurring subtests failing; the partial-record subtest stays green under that mutation, as on the earlier runs (row 5 covers that rule directly).
- **Row 9 passed inside the witness this time.** The admitted-environment test defect tracked in #2715 (still open) did not show at this sha; no row result here depends on it.

RISK-VALUE scope: all four risk answers are no. Enumeration covered the non-test Go diff of 62c570391240, the changes since 836aa874936c to the files that deliver this brief (statusgen/main.go only, outside this brief's scope and not touching its calls), and the brief's Deliverables. One bound was found, the boundary date. The date layout "2006-01-02" (statusgen/effectiveness.go:55 and :102) and the three rule tags at statusgen/effectiveness.go:47 to 49 are identifiers, not bounds.

RISK-VALUE: DERIVED — effectivenessBoundary = "2026-10-08" @ statusgen/effectiveness.go:42 — the brief fixes the boundary as the date the field is introduced; 62c570391240 introduced the field and was committed 2026-10-08 10:08:24 -0500 (also 2026-10-08 in UTC). effectivenessOwed compares with !opened.Before(boundary) at statusgen/effectiveness.go:128, which is inclusive and matches the brief's "on or after".

**VERIFY: PASS** — 12 of 12 rows pass in the statusgen verifyrun witness at 05dc9fbc88f2 (exit 0), with mutation rows 6 and 12 re-checked RED under their stated mutations.

The table below is the statusgen verifyrun witness for this run, verbatim (exit 0); the Verification-Attestation line under it is this run's admission binding.

Verification-Attestation: medici-finance/assay#4053 run=ea78e0f9952f79f1603b73517c293feaf267350245b8cbe3e68132c276eb1427 source=05dc9fbc88f2b1b23cd78bebc8634c564327eca4 brief=docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md model=claude-opus-5-5 tier=strong
### Non-implementer verifier run — 2026-10-30 assay-verifier-app[bot] @ 9d1e3f5375dc (claude-opus-5-5)

Input-changed re-verify on merged main. Subject: main 9d1e3f5375dc (the dispatcher's attested source; the home is a detached worktree of it). The implementing commit is still 62c570391240 (#2374). Between the prior subject 05dc9fbc88f2 and this one, statusgen/effectiveness.go, statusgen/effectiveness_test.go, statusgen/findingcontrol.go and docs/registers.md are unchanged. statusgen/registerentries.go changed (+4: Path, Handoff and HandoffOpened fields on the intake entry, not the findings struct), statusgen/load.go changed (+4: a reserved register name), and statusgen/main.go changed (+151/-50, none of it in this brief's scope); the two closure-rule calls in run() that row 12 guards (the effP and fcP appends to problems, now at statusgen/main.go:747 and :750) are intact. Admission: `deskdispatch --check-verifier` exit 0 before any row. Instruments: installed statusgen v1.0.66, darwin/arm64, KUBECONFIG=/dev/null, no cluster contact, no forge token in the witness environment.

The acceptance evidence is the statusgen verifyrun witness below, written by the tool in write mode on the clean home (exit 1). Rows 1 to 8, 10 and 12 pass exit=0. Rows 9 and 11 exit 1. No row carries a check:ci class, so the network-off sandbox did not apply; the witness ran every row on the host as written. The hand re-runs below were made in the same home and environment to read the two failures.

- **Row 11** (2026-10-30): `cd statusgen && go run . --root .. --lint` — expected exit 0, `LINT: PASS`, no `PROBLEM:` line carrying effectiveness-partial, effectiveness-missing or finding-control-unfired, and the census of one advisory `NOTICE: [effectiveness-missing]` for F-path-claim-tree; observed exit 1, `LINT: FAIL 1 problem(s)`. The one PROBLEM line is `desktools-v2/65: protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required`, a could-not-check of a different brief's acceptance authority that this offline invocation cannot resolve (tracked open in #4823). Zero PROBLEM lines carry any of the three closure tags. Exactly one line carries one of them, `NOTICE: [effectiveness-missing]` for F-path-claim-tree, marked advisory as dated before 2026-10-08, matching the census. So this row's own obligation (the inherited register is not made fatal) holds; the exit code does not, for a cause outside this brief.
- **Row 9** (2026-10-30): `cd statusgen && go test ./... -count=1` — expected exit 0, the full suite passes; observed exit 1. Two packages fail. The statusgen package stopped at Go's default 10m package timeout (`panic: test timed out after 10m0s`, `FAIL github.com/medici-finance/assay/statusgen 600.412s`, running the unrelated TestProtectedClosureRows) on a darwin host shared with other sessions (load average about 20 to 28). The statusgen/internal/gitlaunch package failed 7 tests, each with a could-not-check: standard imports (os/exec) did not resolve because the session environment sets GOFLAGS=-trimpath, under which that importer needs GOROOT. Every other sub-package is ok.
- **Supplemental probes (no row credit).** (a) Row 11 with the forge read the CI lint uses, `go run . --root .. --lint --acceptance-forge`, under a read-only verifier token: exit 0, `LINT: PASS`, zero PROBLEM lines, the same single advisory NOTICE. (b) The gitlaunch package with GOFLAGS cleared: ok 6.960s; with GOROOT set: ok 10.015s. (c) The full suite with GOROOT set and `-timeout 45m`: exit 1, only TestWitnessSkewOldReader and TestWitnessV1Unchanged fail, each reporting that SG_OLD_BIN is unset; every other package is ok, gitlaunch included. Those two tests fail by design when SG_OLD_BIN is unset (CI supplies the pinned baseline reader, per the ruling recorded on #4459). (d) With SG_OLD_BIN pointed at the v1.0.52 baseline reader built from its tag in scratch, both tests pass (ok 3.709s). No supplemental result discharges a row.
- **Mutation claims of rows 6 and 12 re-checked** on a scratch clone at this sha outside the home, restored after. With the fatal case in effectivenessRoute (statusgen/effectiveness.go:137) appending to the notices, `go test . -count=1 -run '^TestEffectivenessMissingOnResolvedIsAProblem$' -v` exits 1 on `--- FAIL: TestEffectivenessMissingOnResolvedIsAProblem`. With both closure-rule appends in run() (statusgen/main.go:747 and :750) sent to the notices, `go test . -count=1 -run '^TestEffClosureLintEntryPoint$' -v` exits 1 on `--- FAIL: TestEffClosureLintEntryPoint`, the post-boundary and recurring subtests failing; the partial-record subtest stays green under that mutation, as on the earlier runs (row 5 covers that rule directly).

RISK-VALUE scope: all four risk answers are no. Enumeration covered the non-test Go diff of 62c570391240, the changes since 05dc9fbc88f2 to the files that deliver this brief (statusgen/registerentries.go, statusgen/load.go and statusgen/main.go, none touching this brief's rules or calls), and the brief's Deliverables. One bound was found, the boundary date. The date layout "2006-01-02" (statusgen/effectiveness.go:55 and :102) and the three rule tags at statusgen/effectiveness.go:47 to 49 are identifiers, not bounds.

RISK-VALUE: DERIVED — effectivenessBoundary = "2026-10-08" @ statusgen/effectiveness.go:42 — the brief fixes the boundary as the date the field is introduced; 62c570391240 introduced the field and was committed 2026-10-08 10:08:24 -0500 (also 2026-10-08 in UTC). effectivenessOwed compares with !opened.Before(boundary) at statusgen/effectiveness.go:128, which is inclusive and matches the brief's "on or after".

**VERIFY: BLOCKED** — 10 of 12 rows pass in the statusgen verifyrun witness at 9d1e3f5375dc; rows 9 and 11 could not run to a clean result in this environment. Row 11 exits 1 only on the offline could-not-check of the desktools-v2/65 acceptance authority (#4823), with this brief's census met. Row 9 exits 1 on the loaded host's 10m package timeout, the session's GOFLAGS=-trimpath without GOROOT for gitlaunch, and SG_OLD_BIN unset for the two skew tests. No obligation of this brief was observed failing.

The table below is the statusgen verifyrun witness for this run, verbatim (exit 1); the Verification-Attestation line under it is this run's admission binding.

Verification-Attestation: medici-finance/assay#4937 run=cc8425e4b09444dec9c2538fc659e8ea4b2f17583422dc39c03c82a1e104dc77 source=9d1e3f5375dc6d81a3cb7f00d5cd6ce2a5232bb1 brief=docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md model=claude-opus-5-5 tier=strong

### Non-implementer verifier run — 2026-11-20 assay-verifier-app[bot] @ 7e998a46dd7f (claude-opus-5-5)

Input-changed re-verify on merged main, driver-ruled re-cut. Subject: main 7e998a46dd7f, the dispatcher's attested source; the home is a detached worktree of it. The implementing commit is still 62c570391240 (#2374). Admission: `deskdispatch --check-verifier` exited 0 before any row ran, binding run 65c15e8d971a, source 7e998a46dd7f, model claude-opus-5-5, tier strong (#7288), statusgen v1.0.90. Between the prior subject 9d1e3f5375dc and this one, no file this brief delivers changed except statusgen/main.go and statusgen/load.go (refactors: register names moved to briefdoc, milestone plans attached, a no-history hydration mode). Neither touches this brief's rules or their calls; the two closure calls stay at statusgen/main.go:750 and :753.

Fail-first and acceptance transition: the brief answers no to all four risk questions. No row carries a risk-bearing, live, mutating or end-to-end tag (rows 1 to 3 are +dereference, row 8 +neighbour, rows 6 and 12 +mutation, row 12 +flow), so no row owes a fail-first run. `deskpathguard rederive` reported 12 rows, 0 author-added, base 7e998a46dd7f. Every row is from-base, so no acceptance transition is open and no Verification-Table record is owed.

The acceptance evidence is the statusgen verifyrun witness below. The tool wrote it in write mode on the clean home, in one admitted host-lane run with `--rule51` (exit 1, 2026-11-20T17:54:19Z to 18:04:35Z). Rows 1 to 8, 10 and 12 pass exit=0. Rows 9 and 11 exit 1.

- **Row 9 — fail** (2026-11-20): `cd statusgen && go test ./... -count=1` — Expect "exit 0 — the full lint suite passes"; observed exit 1 in the witness. The obligation failed: the full statusgen suite does not pass at 7e998a46dd7f. The witness keeps only an output hash, so the failing output was read from a re-run of the same command, by hand, in the same home and session environment. It gives the same exit 1. That output shows three failures:
  - `panic: test timed out after 10m0s` in the statusgen package (FAIL 600.465s, running TestHumanStampCaseA_GainVerifiedFires).
  - Before the timeout, 11 TestAutonomyGates/TestGate* tests ran to completion and failed with cause "gh-failed".
  - In statusgen/internal/gitlaunch, 7 tests ran to completion and failed.
  - Every other sub-package is ok.

  The causes are environmental:
  - medici-finance/assay#5014: the stored-login guard refuses the tests' fake forge CLI in a home that holds the verifier attestation.
  - medici-finance/assay#7297: Go's default 10m package timeout on a loaded darwin host. The whole admitted run took 10m16s.
  - medici-finance/assay#7298: gitlaunch run under GOFLAGS=-trimpath with no GOROOT.

  None of the failing tests touches this brief's files. The causes do not change the result: the row's property was observed and it does not hold.
- **Row 11 — deferred** (2026-11-20): `cd statusgen && go run . --root .. --lint` — Expect exit 0 and `LINT: PASS`; observed exit 1. The tool put the row in the rule-51 lane and stamped it rule51=fail forge-rc=5, with no credit (medici-finance/assay#7292). Under the standing classification (ruling A on medici-finance/assay#4823) the row is recorded deferred and does not count toward the pass tally. A hand re-run of the command, which gets no credit, gives exit 1 and `LINT: FAIL 3 problem(s)`. Its three PROBLEM lines name only other briefs: desk-tools/37, desktools-v2/65 and forge-neutral/54. Each reads "protected table: acceptance transition: could-not-check human authority: --acceptance-forge is required". No PROBLEM line carries effectiveness-partial, effectiveness-missing or finding-control-unfired. Exactly one closure-tag line appears, the advisory `NOTICE: [effectiveness-missing]` for F-path-claim-tree.

RISK-VALUE scope: all four risk answers are no. Enumeration covered three sources: the non-test Go diff of 62c570391240, the changes since 9d1e3f5375dc to the files that deliver this brief, and the brief's Deliverables. Only statusgen/main.go and statusgen/load.go changed, and neither touches this brief's rules or calls. statusgen/effectiveness.go, statusgen/findingcontrol.go, statusgen/registerentries.go and docs/registers.md are unchanged. One bound was found, the boundary date. The date layout "2006-01-02" (statusgen/effectiveness.go:55 and :102) and the three rule tags at statusgen/effectiveness.go:47 to 49 are identifiers, not bounds.

RISK-VALUE: DERIVED — effectivenessBoundary = "2026-10-08" @ statusgen/effectiveness.go:42 — the brief fixes the boundary as the date the field is introduced; 62c570391240 introduced the field and was committed 2026-10-08 10:08:24 -0500 (also 2026-10-08 in UTC). effectivenessOwed compares with !opened.Before(boundary) at statusgen/effectiveness.go:128, which is inclusive and matches the brief's "on or after".

Checks after the final Evidence edit:

- `deskdispatch --check-verifier --root <home> --brief docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md` → exit 0 → binding Run 65c15e8d971a067f8cbf420241efcbfa2de18d080f3544add882797bb01a7210, Source 7e998a46dd7f39ed3a8f65535d6703bad453cff9, Tier strong, Issue 7288, capability verifier-attestation=checked-clean, tool v1.0.90
- `statusgen verifyrun --check docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md` → exit 1 → "docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md: 10 pass, 2 fail, 0 could-not-run/missing (of 12 Verify rows); 0 author-added with no acceptance credit"; it reports row 9 as "the witness records a failure" and row 11 as "its rule-51 stamp is not credited: the --acceptance-forge run is fail (rc 5), not clean"

**VERIFY: FAIL** — 10 of 12 rows pass in the statusgen verifyrun witness at 7e998a46dd7f. This is not a pass. Row 9 failed: the full statusgen suite does not pass at 7e998a46dd7f, for the environmental causes above (medici-finance/assay#5014, medici-finance/assay#7297, medici-finance/assay#7298), none of which touches this brief's files. Row 11 is deferred and not counted (medici-finance/assay#7292).

The table below is the statusgen verifyrun witness for this run, verbatim (exit 1); the Verification-Attestation line under it is this run's admission binding.

Verification-Attestation: medici-finance/assay#7288 run=65c15e8d971a067f8cbf420241efcbfa2de18d080f3544add882797bb01a7210 source=7e998a46dd7f39ed3a8f65535d6703bad453cff9 brief=docs/streams/iso-9001/brief-03-corrective-action-effectiveness.md model=claude-opus-5-5 tier=strong


## Review
Gate: model (from frontmatter — all four risk answers no). Reviewer records verdict + date in
the stream README table. Reviewer questions specific to this brief: (1) is the boundary date a
named constant with a comment rather than an inline literal, and is the inherited corpus
genuinely left advisory? (2) does the check carry its OWN positive control — the rule applied
to itself? (3) is the `findingcontrol` promotion confined to `class: recurring`, with a test
proving one-off behaviour is unchanged? (4) does the failure message say which half it covers
— presence and attribution, not whether the named command re-establishes anything? (5) was
`cause:` genuinely left out rather than smuggled in as an unenforced key?
