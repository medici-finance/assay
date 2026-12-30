---
brief: assay:assay:desk-containers:35
title: Cell dev-env file contract — one coordinator-owned file per cell, names declared by Verify rows
why: >-
  Every desk window today loads its own .env file. The copies drift, the same dev credential
  sits in five places, and a .env file written by the implementer side can change what a Verify
  row sees with nothing recording it. This brief writes the contract that replaces them: one
  dev-env file per cell, written only by the coordinator role, outside every worktree, from which
  a Verify row receives only the variable names it declares.
wave: 1
depends: []
unblocks: [desk-containers/36, desk-containers/37, desk-containers/38]
handoffs:
  - consumer: desk-containers/36
    needs: "The declared-names Env grammar (service:<name>:<NAME>) that the verifier's admission parses to decide which names a row may receive"
    contract: 1
effort: M
gate: human
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
gate-why: >-
  This defines a new custody path for credentials into every role window of a cell and a new
  input to verification. The human confirms the file rules (coordinator role as sole writer,
  other roles read only, outside every worktree, dev-only values), the deny-by-default
  allow-list of declarable names, how a surface proves that only the coordinator can write,
  and that a Verify row's attestation records names and a digest, never values.
decision-trigger: creation
issues: [6615]
decision-issue: 6615
ruling: "https://github.com/medici-finance/assay/issues/6615#issuecomment-7606293197"
design: DR-desk-containers-35
delivery:
  - {in: "assay#7093", covers: partial, note: "the settled part only: the declared-names Env form and its deny-by-default lint, the section 4.5 file contract with the surface rule left open, and the CELL_DEV_ENV_FILE key documented as reserved; the surface option, DR-desk-containers-35 and Verify row 7 remain owed on the decision issue"}
schema: brief-v2
version: 4
authored: 2026-11-16 by assay-worker-app (issue #6615)
sources:
  - "Issue #6615: cell dev environment, one dev-env file per cell, admitted to Verify rows by declared name."
  - "The driver's ruling and amendment on #6615 (cited in `## Human decision`)."
  - "docs/streams/decisions/DR-desk-containers-34.md: the role-secret custody record this contract sits beside."
  - "docs/streams/decisions/DR-desk-containers-35.md: the design-decision record for this brief."
  - "freshness-checked 2026-11-16 @ 0d369ac33 (origin/main): statusgen/rowclass.go, statusgen/verifieradmission.go, containers/secrets.md §4.4, docs/brief-rules.md rule 45, spec/brief-v1.md, docs/cellctl.md, tools/desk/cmd/cellctl/envkeys.go."
exec-tier: strong
exec-tier-why: >-
  A custody contract and a grammar change to the Verify table that admission, the launcher and
  three role skills all build against; an ambiguity here becomes a credential leak downstream.
domain: complicated
outcome: none
consumers:
  - "containers/secrets.md: follow-up desk-containers/35 (new §4.5 cell dev-env file; inventory row)"
  - "docs/brief-rules.md, spec/brief-v1.md, docs/brief-template.md: follow-up desk-containers/35 (Env grammar gains declared names)"
  - "statusgen/rowclass.go: follow-up desk-containers/35 (lint accepts and checks the declared-names form)"
  - "docs/cellctl.md: follow-up desk-containers/35 (the CELL_DEV_ENV_FILE key, documented; launcher behaviour lands in desk-containers/37)"
files:
    - containers/secrets.md
    - docs/brief-rules.md
    - spec/brief-v1.md
    - docs/brief-template.md
    - docs/cellctl.md
    - statusgen/rowclass.go
    - statusgen/rowenv_test.go
    - changelog/cell-dev-env-contract.md
checks:
  - id: "1"
    class: host
    tags: [dereference]
    env: tree
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; R="$HOME/.config/assay/roster.env"; mkdir -p "$HOME/.config/assay" && chmod 700 "$HOME/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:1\nASSAY_TRUSTED_LOGINS=ada:1\nASSAY_ALLOWED_REPOS=example-org/example-repo:ci:public\n'' > "$R" && chmod 600 "$R" && git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/example-org/example-repo.git && "$d/statusgen" init --root "$d/r" > "$d/init" 2>&1 || exit 1; f=$(ls "$d"/r/docs/streams/*/brief-01-*.md) && sed ''/^checks:/,$d'' "$f" > "$d/top" && sed -n ''/^authored:/,$p'' "$f" > "$d/end" || exit 1; t() { { cat "$d/top"; printf ''checks:\n  - {id: "1", class: %s, env: "%s", run: "true", expect: [{kind: exit, op: "==", value: "0"}]}\n'' "${2:-host}" "$1"; cat "$d/end"; } > "$f"; "$d/statusgen" lint check-schema --root "$d/r" > "$d/o" 2>&1; echo "$1 rc=$?"; grep "check-schema" "$d/o"; }; t service:pg-local:DEVENV_PGHOST,DEVENV_PGPORT; t service:pg-local:DEVENV_PGHOST,devenv-port; t service:pg-local:devenv-host,DEVENV_PGPORT; t service:pg-local:DEVENV_PGUSER,DEVENV_PGUSER; t host:windows:DEVENV_PGDATA; t cluster:devnet:DEVENV_PGPASS cluster; exit 0'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'service:pg-local:DEVENV_PGHOST,DEVENV_PGPORT rc=0'}
      - {kind: lines, op: contains, value: 'service:pg-local:DEVENV_PGHOST,devenv-port rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "devenv-port": .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:devenv-host,DEVENV_PGPORT rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "devenv-host": .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:DEVENV_PGUSER,DEVENV_PGUSER rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .*DEVENV_PGUSER.*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'host:windows:DEVENV_PGDATA rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "DEVENV_PGDATA": .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'cluster:devnet:DEVENV_PGPASS rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .*\[check-schema\]$'}
    text: Named PASS; `service:pg-local:DEVENV_PGHOST,DEVENV_PGPORT` resolves to the service and two names; a malformed name, a duplicate name and names on a non-`service` kind are each a PROBLEM.
  - id: "2"
    class: host
    env: tree
    run: grep -F '### 4.5 Cell dev-env file' containers/secrets.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: ==, value: "1"}
      - {kind: lines, op: contains, value: '### 4.5 Cell dev-env file'}
    text: One match.
  - id: "3"
    class: host
    env: tree
    run: grep -F 'CELL_DEV_ENV_FILE' docs/cellctl.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: '>=', value: "1"}
    text: At least one match.
  - id: "4"
    class: host
    env: tree
    run: grep -F 'service:<name>:<NAME>' docs/brief-rules.md
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: '>=', value: "1"}
    text: At least one match.
  - id: "5"
    class: host
    tags: [flow]
    env: host
    run: statusgen --root . --lint --acceptance-forge
    expect:
      - {kind: stdout, op: contains, value: 'LINT: PASS'}
      - {kind: exit, op: ==, value: "0"}
    needs: [forge]
    text: 'exit 0; output contains "LINT: PASS"; the lint reads the grammar in the documents and the briefs together. Reads the forge, so it runs on a host with forge read access.'
  - id: "6"
    class: host
    env: tree
    run: git merge-base --is-ancestor 82134ac4750e98630f6c75cef505f910e3099b09 HEAD && statusgen --root . --consumers --brief desk-containers/35 --delivery 82134ac4750e98630f6c75cef505f910e3099b09 --base ae32b8d3e1e321221527ee4ff7ab8bd6376c3886
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^summary: [1-9][0-9]* corroborated, 0 disproved, [0-9]+ unchecked, 0 brief\(s\) claiming nothing$'}
      - {kind: exit, op: unknown, value: "2"}
    text: 'Pre-merge, on the implementation branch: exit 0.'
  - id: "7"
    class: human
    env: tree
    target: 'Human review: section 4.5 of the runtime credential contract against this brief''s Human decision'
    text: |-
      What to look at: Read section 4.5 of `containers/secrets.md` beside the brief's Human decision. Pass: every ruled rule and the chosen surface option appear, and no rule loosens section 4.4.
      The ruled rules and the chosen surface option each appear, and no rule loosens §4.4.
  - id: "8"
    class: host
    env: tree
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; R="$HOME/.config/assay/roster.env"; mkdir -p "$HOME/.config/assay" && chmod 700 "$HOME/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:1\nASSAY_TRUSTED_LOGINS=ada:1\nASSAY_ALLOWED_REPOS=example-org/example-repo:ci:public\n'' > "$R" && chmod 600 "$R" && git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/example-org/example-repo.git && "$d/statusgen" init --root "$d/r" > "$d/init" 2>&1 || exit 1; f=$(ls "$d"/r/docs/streams/*/brief-01-*.md) && sed ''/^checks:/,$d'' "$f" > "$d/top" && sed -n ''/^authored:/,$p'' "$f" > "$d/end" || exit 1; t() { { cat "$d/top"; printf ''checks:\n  - {id: "1", class: %s, env: "%s", run: "true", expect: [{kind: exit, op: "==", value: "0"}]}\n'' "${2:-host}" "$1"; cat "$d/end"; } > "$f"; "$d/statusgen" lint check-schema --root "$d/r" > "$d/o" 2>&1; echo "$1 rc=$?"; grep "check-schema" "$d/o"; }; for n in DEVENV_PGHOST PATH HOME XDG_CONFIG_HOME; do t "service:pg-local:$n"; done; exit 0'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'service:pg-local:DEVENV_PGHOST rc=0'}
      - {kind: lines, op: contains, value: 'service:pg-local:PATH rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "PATH": it is of the path-and-home class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:HOME rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "HOME": it is of the path-and-home class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:XDG_CONFIG_HOME rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "XDG_CONFIG_HOME": it is of the path-and-home class, .*\[check-schema\]$'}
    text: Named PASS; declaring `PATH`, `HOME` or `XDG_CONFIG_HOME` is a PROBLEM naming the path class.
  - id: "9"
    class: host
    env: tree
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; R="$HOME/.config/assay/roster.env"; mkdir -p "$HOME/.config/assay" && chmod 700 "$HOME/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:1\nASSAY_TRUSTED_LOGINS=ada:1\nASSAY_ALLOWED_REPOS=example-org/example-repo:ci:public\n'' > "$R" && chmod 600 "$R" && git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/example-org/example-repo.git && "$d/statusgen" init --root "$d/r" > "$d/init" 2>&1 || exit 1; f=$(ls "$d"/r/docs/streams/*/brief-01-*.md) && sed ''/^checks:/,$d'' "$f" > "$d/top" && sed -n ''/^authored:/,$p'' "$f" > "$d/end" || exit 1; t() { { cat "$d/top"; printf ''checks:\n  - {id: "1", class: %s, env: "%s", run: "true", expect: [{kind: exit, op: "==", value: "0"}]}\n'' "${2:-host}" "$1"; cat "$d/end"; } > "$f"; "$d/statusgen" lint check-schema --root "$d/r" > "$d/o" 2>&1; echo "$1 rc=$?"; grep "check-schema" "$d/o"; }; for n in DEVENV_PGHOST LD_PRELOAD LD_LIBRARY_PATH DYLD_INSERT_LIBRARIES; do t "service:pg-local:$n"; done; exit 0'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'service:pg-local:DEVENV_PGHOST rc=0'}
      - {kind: lines, op: contains, value: 'service:pg-local:LD_PRELOAD rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "LD_PRELOAD": it is of the dynamic-loader class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:LD_LIBRARY_PATH rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "LD_LIBRARY_PATH": it is of the dynamic-loader class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:DYLD_INSERT_LIBRARIES rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "DYLD_INSERT_LIBRARIES": it is of the dynamic-loader class, .*\[check-schema\]$'}
    text: Named PASS; declaring `LD_PRELOAD`, `LD_LIBRARY_PATH` or `DYLD_INSERT_LIBRARIES` is a PROBLEM naming the loader class.
  - id: "10"
    class: host
    env: tree
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; R="$HOME/.config/assay/roster.env"; mkdir -p "$HOME/.config/assay" && chmod 700 "$HOME/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:1\nASSAY_TRUSTED_LOGINS=ada:1\nASSAY_ALLOWED_REPOS=example-org/example-repo:ci:public\n'' > "$R" && chmod 600 "$R" && git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/example-org/example-repo.git && "$d/statusgen" init --root "$d/r" > "$d/init" 2>&1 || exit 1; f=$(ls "$d"/r/docs/streams/*/brief-01-*.md) && sed ''/^checks:/,$d'' "$f" > "$d/top" && sed -n ''/^authored:/,$p'' "$f" > "$d/end" || exit 1; t() { { cat "$d/top"; printf ''checks:\n  - {id: "1", class: %s, env: "%s", run: "true", expect: [{kind: exit, op: "==", value: "0"}]}\n'' "${2:-host}" "$1"; cat "$d/end"; } > "$f"; "$d/statusgen" lint check-schema --root "$d/r" > "$d/o" 2>&1; echo "$1 rc=$?"; grep "check-schema" "$d/o"; }; for n in DEVENV_PGHOST NODE_OPTIONS PYTHONPATH; do t "service:pg-local:$n"; done; exit 0'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'service:pg-local:DEVENV_PGHOST rc=0'}
      - {kind: lines, op: contains, value: 'service:pg-local:NODE_OPTIONS rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "NODE_OPTIONS": it is of the interpreter-options class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:PYTHONPATH rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "PYTHONPATH": it is of the interpreter-options class, .*\[check-schema\]$'}
    text: Named PASS; declaring `NODE_OPTIONS` or `PYTHONPATH` is a PROBLEM naming the interpreter class.
  - id: "11"
    class: host
    env: tree
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; R="$HOME/.config/assay/roster.env"; mkdir -p "$HOME/.config/assay" && chmod 700 "$HOME/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:1\nASSAY_TRUSTED_LOGINS=ada:1\nASSAY_ALLOWED_REPOS=example-org/example-repo:ci:public\n'' > "$R" && chmod 600 "$R" && git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/example-org/example-repo.git && "$d/statusgen" init --root "$d/r" > "$d/init" 2>&1 || exit 1; f=$(ls "$d"/r/docs/streams/*/brief-01-*.md) && sed ''/^checks:/,$d'' "$f" > "$d/top" && sed -n ''/^authored:/,$p'' "$f" > "$d/end" || exit 1; t() { { cat "$d/top"; printf ''checks:\n  - {id: "1", class: %s, env: "%s", run: "true", expect: [{kind: exit, op: "==", value: "0"}]}\n'' "${2:-host}" "$1"; cat "$d/end"; } > "$f"; "$d/statusgen" lint check-schema --root "$d/r" > "$d/o" 2>&1; echo "$1 rc=$?"; grep "check-schema" "$d/o"; }; for n in DEVENV_PGHOST GH_CONFIG_DIR GH_TOKEN GIT_DIR GIT_SSH_COMMAND BASH_ENV; do t "service:pg-local:$n"; done; exit 0'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'service:pg-local:DEVENV_PGHOST rc=0'}
      - {kind: lines, op: contains, value: 'service:pg-local:GH_CONFIG_DIR rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "GH_CONFIG_DIR": it is of the tool-configuration class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:GH_TOKEN rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "GH_TOKEN": it is of the tool-configuration class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:GIT_DIR rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "GIT_DIR": it is of the tool-configuration class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:GIT_SSH_COMMAND rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "GIT_SSH_COMMAND": it is of the tool-configuration class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:BASH_ENV rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "BASH_ENV": it is of the tool-configuration class, .*\[check-schema\]$'}
    text: Named PASS; declaring `GH_CONFIG_DIR`, `GH_TOKEN`, a `GIT_*` name or `BASH_ENV` is a PROBLEM naming the tool-configuration class.
  - id: "12"
    class: host
    env: tree
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; R="$HOME/.config/assay/roster.env"; mkdir -p "$HOME/.config/assay" && chmod 700 "$HOME/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:1\nASSAY_TRUSTED_LOGINS=ada:1\nASSAY_ALLOWED_REPOS=example-org/example-repo:ci:public\n'' > "$R" && chmod 600 "$R" && git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/example-org/example-repo.git && "$d/statusgen" init --root "$d/r" > "$d/init" 2>&1 || exit 1; f=$(ls "$d"/r/docs/streams/*/brief-01-*.md) && sed ''/^checks:/,$d'' "$f" > "$d/top" && sed -n ''/^authored:/,$p'' "$f" > "$d/end" || exit 1; t() { { cat "$d/top"; printf ''checks:\n  - {id: "1", class: %s, env: "%s", run: "true", expect: [{kind: exit, op: "==", value: "0"}]}\n'' "${2:-host}" "$1"; cat "$d/end"; } > "$f"; "$d/statusgen" lint check-schema --root "$d/r" > "$d/o" 2>&1; echo "$1 rc=$?"; grep "check-schema" "$d/o"; }; for n in DEVENV_PGHOST SSH_AUTH_SOCK; do t "service:pg-local:$n"; done; exit 0'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'service:pg-local:DEVENV_PGHOST rc=0'}
      - {kind: lines, op: contains, value: 'service:pg-local:SSH_AUTH_SOCK rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "SSH_AUTH_SOCK": it is of the agent-socket class, .*\[check-schema\]$'}
    text: Named PASS; declaring `SSH_AUTH_SOCK` is a PROBLEM naming the agent-socket class.
  - id: "13"
    class: host
    env: tree
    run: 'd=$(mktemp -d) && trap ''rm -rf "$d"'' 0 && (cd statusgen && GOWORK=off go build -o "$d/statusgen" .) || exit 1; export HOME="$d/h"; R="$HOME/.config/assay/roster.env"; mkdir -p "$HOME/.config/assay" && chmod 700 "$HOME/.config/assay" && printf ''ASSAY_BLESS_LOGIN=ada:1\nASSAY_TRUSTED_LOGINS=ada:1\nASSAY_ALLOWED_REPOS=example-org/example-repo:ci:public\n'' > "$R" && chmod 600 "$R" && git init -q -b main "$d/r" && git -C "$d/r" remote add origin https://github.com/example-org/example-repo.git && "$d/statusgen" init --root "$d/r" > "$d/init" 2>&1 || exit 1; f=$(ls "$d"/r/docs/streams/*/brief-01-*.md) && sed ''/^checks:/,$d'' "$f" > "$d/top" && sed -n ''/^authored:/,$p'' "$f" > "$d/end" || exit 1; t() { { cat "$d/top"; printf ''checks:\n  - {id: "1", class: %s, env: "%s", run: "true", expect: [{kind: exit, op: "==", value: "0"}]}\n'' "${2:-host}" "$1"; cat "$d/end"; } > "$f"; "$d/statusgen" lint check-schema --root "$d/r" > "$d/o" 2>&1; echo "$1 rc=$?"; grep "check-schema" "$d/o"; }; for n in DEVENV_PGHOST ASSAY_ROLE_SECRET_PG_FILE ASSAY_CELL_DEV_ENV_FILE ASSAY_OTHER PGHOST; do t "service:pg-local:$n"; done; exit 0'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: lines, op: contains, value: 'service:pg-local:DEVENV_PGHOST rc=0'}
      - {kind: lines, op: contains, value: 'service:pg-local:ASSAY_ROLE_SECRET_PG_FILE rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "ASSAY_ROLE_SECRET_PG_FILE": it is of the Assay class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:ASSAY_CELL_DEV_ENV_FILE rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "ASSAY_CELL_DEV_ENV_FILE": it is of the Assay class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:ASSAY_OTHER rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "ASSAY_OTHER": it is of the Assay class, .*\[check-schema\]$'}
      - {kind: lines, op: contains, value: 'service:pg-local:PGHOST rc=1'}
      - {kind: stdout, op: regex, value: '(?m)^PROBLEM: .* asks for "PGHOST": no check is given any but .*\[check-schema\]$'}
    text: Named PASS; declaring an `ASSAY_ROLE_SECRET_*` name, `ASSAY_CELL_DEV_ENV_FILE` or any other `ASSAY_*` name is a PROBLEM naming the Assay class; a name outside every class and outside `DEVENV_` is still a PROBLEM (deny by default).
---

# Brief 35 — Cell dev-env file contract

## Context

files: `containers/secrets.md`, `docs/brief-rules.md`, `spec/brief-v1.md`,
`docs/brief-template.md`, `docs/cellctl.md`, `statusgen/rowclass.go`,
`statusgen/rowenv_test.go`, `changelog/cell-dev-env-contract.md` (planned).

facts (freshness-checked 2026-11-16 @ 0d369ac33):

- A Verify row says where it runs in the optional `Env` column: `tree`, `host[:<name>]`,
  `service:<name>`, `cluster:<name>` (`docs/brief-rules.md` rule 45). `statusgen/rowclass.go`
  resolves the cell (`resolveRowEnv`, `rowEnvService = "service"`) and lints it
  (`rowEnvProblem`). The grammar names a service; it has no way to name the variables a row
  needs.
- An admitted verifier run builds the row environment with `admittedRowEnv`
  (`statusgen/verifieradmission.go`). It strips shell-startup variables, four forge token
  variables and inherited `GIT_*`, and passes everything else through, including any
  `ASSAY_ROLE_SECRET_*` path variable a holding window carries. So a row today sees whatever
  any `.env` file the window loaded put into the environment, and nothing records which names
  it read.
- Project role secrets have their own channel (`containers/secrets.md` §4.4,
  DR-desk-containers-34): a per-project, per-role, per-service owner-only file whose path
  reaches only worker and verifier windows. Reviewer, intake and coordinator never hold one.
  Its receipts record path and times, never a value or a hash of one. DR-desk-containers-34's
  write-path rule also binds here: no non-holding identity may write anything a holding window
  executes or reads as configuration, the holder's PATH and home included. The coordinator is a
  non-holding role, and worker and verifier windows are holders.
- The cell database pointer (`CELL_DB_DSN`, `CELL_DB_PASSFILE`) is composed into every role
  window today (`docs/postgres.md`). Brief 37 recommends keeping it on its own channel as cell
  infrastructure rather than a Verify-row credential, and puts its reach to the driver.

## Read first

- `containers/secrets.md` §4.4 and §5, `docs/streams/decisions/DR-desk-containers-34.md`.
- `docs/brief-rules.md` rule 45 and `statusgen/rowclass.go` from `resolveRowEnv` to
  `verifyRowClassProblems`.
- The doc comment on `admittedRowEnv` in `statusgen/verifieradmission.go`, including its
  "Out of scope" paragraph.

## Human decision

Each desk window loads its own `.env` file today. This decides the contract for one shared
file per cell.

Ruled already: one file per cell; the verifier admits into a Verify row only the names that
row declares and records the names plus the file's sha256, never values; admitted values are
redacted from captured output; per-desk `.env` files retire.
Ruled 2026-11-16, by the driver in their own login:
https://github.com/medici-finance/assay/issues/6615#issuecomment-6921966886

Amended: the coordinator role owns and maintains the file and is the only role that may write
it; implementer, reviewer and verifier roles read it only; the verifier refuses a file any
other role can write; every change to the file records the sha256 and the names added or
removed, never values.
Amended 2026-11-16, by the driver in their own login:
https://github.com/medici-finance/assay/issues/6615#issuecomment-6922038844

Still open, and the one question this brief puts to the driver: **how a cell proves that only
the coordinator role can write the file, and how the file stays clear of role-secret
holders.** On a cell where every role window runs as one OS user, file mode cannot tell the
coordinator from the worker; DR-desk-containers-34 found the same for role secrets.

Every option must also meet one accepted line of DR-desk-containers-34
(`docs/streams/decisions/DR-desk-containers-34.md`, the fourth `accepted:` entry). Two clauses
of it bind here:
- **Write path:** "no non-holding identity may write anything a holding window executes or
  reads as configuration (… the holder's PATH and home, or a writable mount shared with a
  holding container)". The coordinator is a non-holder; worker and verifier windows can be
  holders.
- **Unable, not unaware:** "A non-holding role must be unable to open the file, not only unaware
  of its path". Removing the `ASSAY_ROLE_SECRET_*` variables from a row makes it unaware of a
  role secret's path; it does not make the row unable to open the file.

The allow-list (Task 3) keeps every declarable name out of what a shell, loader, interpreter or
tool reads on its own. It does not by itself meet either clause, so the options below are
judged against both.

Options:
1. **Keep the file away from every holder, and prove the writer per surface; a cell that
   cannot do both binds no file (recommended).** The dev-env file reaches only windows that can
   open no role secret, and a row that declares names is admitted only in such a window:
   - container cell: the file is mounted read-write only into the coordinator container, and
     read-only only into containers that mount no role secret. A worker or verifier container
     with a role secret mounted gets no dev-env mount and no path, so the coordinator's
     writable mount is never shared with a holding container. A cell that needs both kinds of
     row runs them in separate containers.
   - host cell: the file is owned by the coordinator role's OS identity, and no other role
     identity can write it or its directory (mode, owner, access-control list). Role secrets
     bind on the container surface only today; a host window that can open a role-secret file
     gets no dev-env path, under the same rule.
     Withholding the path keeps such a window unaware of the file, not unable to open it. That
     is harmless while no host surface binds a role secret. When one is built,
     `DR-desk-containers-35` must also make the file unreadable to every holder identity by
     mode or access-control list, as the container surface does by giving a holder no mount.
   - the launcher records, per window, the coordinator identity, the dev-env mount mode and the
     role-secret files the window can reach, where the verifier can read it and no role
     identity can write it, the coordinator's included: the launcher writes it as an identity
     that is none of the role identities. The verifier trusts the record only through an anchor
     the record does not supply (Interface contract): it sits at a fixed path in a launcher
     anchor directory, and both its owner and the anchor's owner must be the launcher identity
     pinned at install with the anchor path, never the identity that happens to own the
     anchor. Brief 36
     admits a row that declares names only when that record says the window binds no role
     secret and an open of every role-secret path the record lists fails from the row's
     environment; a missing, unreadable or unanchored record refuses.
   - a cell whose role windows share one OS user binds no dev-env file; rows that declare names
     stay could-not-check.
   This meets both clauses: no holding window reads the file, so nothing the coordinator writes
   reaches a holder, and a row that receives dev-env values cannot open a role secret.
2. **Mount the file read-only into every reading role, holders included (conflicts with
   DR-desk-containers-34).** The coordinator container mounts the file read-write and the
   worker, reviewer and verifier containers mount it read-only, whether or not they hold a role
   secret; a row that declares names has its role-secret variables removed. That is a writable
   mount shared with a holding container, which the write-path clause forbids, and the row can
   still open the role secret by its literal path, which the unable-not-unaware clause
   forbids. Choosing it needs `DR-desk-containers-35` to amend DR-desk-containers-34 by name for
   the dev-env file; this brief cannot.
3. **Accept a single-user cell with an advisory write-deny.** The file is owner-only and a
   harness rule denies non-coordinator windows a write. Works on today's desktop cells, but the
   deny is client-side and advisory, so the verifier's refusal would rest on nothing it can
   check.
4. **Hold.** No shared file. Per-desk `.env` files stay, and so does the gap the issue names.

Default if no answer: option 4 (hold). A credential channel is never opened by silence.
Briefs 36 and 37 are written against option 1 and say so; they are re-derived if the answer is
another option.

Answered: option 1. Keep the file away from every role-secret holder and prove the
coordinator-only writer per surface; a cell that cannot do both binds no file.
Answered 2026-12-10, by the driver in their own login:
https://github.com/medici-finance/assay/issues/6615#issuecomment-7599120535
Restated 2026-12-11 naming this brief and its revision, the ruling the decision gate reads:
https://github.com/medici-finance/assay/issues/6615#issuecomment-7606293197

Rule 48 requires an approved design-decision record before this brief or briefs 36 and 37
leave `todo`. `DR-desk-containers-35` is written from the ruling, the amendment and that
answer, and keeps the launcher pin in one install file. The driver approved it by name on
2026-12-10, in their own login:
https://github.com/medici-finance/assay/issues/8642#issuecomment-7599859331

## Ground rules

- Authoring and implementing this brief changes documents and one lint. No live service,
  database or real credential is touched. Fixtures use plainly fake words.
- Never weaken a custody control: the role-secret channel, owner-only checks, read-only mounts,
  the no-secret-in-a-layer scan and the leak sweep all stand. The dev-env file is a separate,
  narrower class and never carries a value that a role secret or the cell database passfile
  covers. That claim rests on checked rows, not on this sentence: the allow-list (Task 3; rows 8
  to 13) keeps every declarable name out of what a shell, loader, interpreter, tool or the
  role-secret channel reads on its own. The allow-list alone does not meet
  DR-desk-containers-34's write-path or unable-not-unaware clauses (`## Human decision`).
  Under option 1 those rest on the file never reaching a window that can open a role secret,
  checked by brief 36 row 16 and brief 37 rows 1 and 4. Removing role-secret variables from a
  row only makes it unaware of a path and is never claimed as that separation.

## Task

1. **File rules** — `containers/secrets.md` gains §4.5 "Cell dev-env file", and a row in §1's
   inventory. State, as normative text:
   - one file per cell, named by the cell's own `cell.env` key `CELL_DEV_ENV_FILE` (an
     absolute path); never `defaults.env`, never the launching shell;
   - the coordinator role is the only writer; implementer, reviewer and verifier roles read it
     only; intake neither reads nor writes it (a reversible default this brief takes: the ruling
     does not name intake, and intake runs no Verify row);
   - it lies outside every git checkout and worktree;
   - the format is `NAME=value` lines and `#` comment lines only; each name is in the Task 3
     allow-list; no shell expansion, no `export`; dev-only, throwaway values (a local database,
     a local API stub); production values, role secrets, forge tokens, App keys, model keys and
     the cell database password are never placed in it;
   - every value is at least 8 characters long; the write verb (brief 37) refuses a shorter one,
     and admission (brief 36) refuses a row whose declared value is shorter, so every admitted
     value is long enough to redact;
   - every write appends a change receipt: time, the file's new sha256, the names added and the
     names removed, never a value;
   - the write path adds one nonce comment line on every write, carrying at least 128 bits from
     the operating system's cryptographic random source, so the file digest that receipts and
     attestations record is not a guessing oracle for a value (a reversible default this brief
     takes; DR-desk-containers-34 forbids hashing a bare secret for that reason);
   - the proof that only the coordinator can write, per surface, as `## Human decision` rules,
     how the verifier learns the coordinator's identity, and the launcher record's anchor and
     the launcher identity pinned with it, and where that pin and the filesystem allow-list
     are kept, one source for the verifier and the launcher (Interface contract);
   - under option 1, the file and its path reach only windows that can open no role secret, and
     a row that declares names is admitted only in such a window; removing role-secret
     variables from a row is not that separation.
2. **Declared names** — extend the Env grammar in `docs/brief-rules.md` rule 45,
   `spec/brief-v1.md` and `docs/brief-template.md`: a `service:<name>` cell may carry the names
   the row needs, `service:<name>:<NAME>[,<NAME>…]` (for example
   `service:pg-local:DEVENV_PGHOST,DEVENV_PGPORT`). `<name>` keeps its grammar, which admits
   neither `:` nor `,`, so the form parses without ambiguity. A row that declares no names
   receives none from the file. A row passes a declared value to a tool explicitly in its own
   command (for example `PGHOST="$DEVENV_PGHOST" psql …`), where review sees it.
3. **Allow-list, deny by default** — a declarable name matches `DEVENV_[A-Z0-9_]+` and nothing
   else. No shell, dynamic loader, interpreter, forge client, git or Assay component reads a
   name in that namespace on its own, so a value the coordinator writes reaches a row only
   through a name the row's command reads explicitly. Every other name refuses, which covers by
   construction each class below; the lint and admission (brief 36 Task 1) each name these
   classes in their refusal and test one case per class:
   - path and home: `PATH`, `HOME`, `XDG_CONFIG_HOME`;
   - dynamic loader: `LD_PRELOAD`, `LD_LIBRARY_PATH`, `DYLD_*`;
   - interpreter options: `NODE_OPTIONS`, `PYTHONPATH`, `PERL5LIB`;
   - tool configuration: `GH_CONFIG_DIR`, `GIT_*`, the four forge token variables, the
     shell-startup set `admittedRowEnv` strips;
   - agent sockets: `SSH_AUTH_SOCK`;
   - Assay variables: `ASSAY_ROLE_SECRET_*`, `ASSAY_CELL_DEV_ENV_FILE` and every other
     `ASSAY_*` name.

   `statusgen/rowclass.go` accepts the Task 2 form and PROBLEMs: a malformed name; a duplicate
   name; a name outside the allow-list, naming its class where it is one of the above; and
   declared names on any kind but `service`.
4. **Key documented** — `docs/cellctl.md` §`cell.env` documents `CELL_DEV_ENV_FILE` as
   specified here and points at `containers/secrets.md` §4.5; the launcher behaviour is
   desk-containers/37's.
5. Changelog fragment.

## Interface contract

Brief 36 builds admission against: the key `CELL_DEV_ENV_FILE`, projected into windows as the
path variable `ASSAY_CELL_DEV_ENV_FILE` (brief 37); the file format and the 8-character floor
in Task 1; the Env form in Task 2; the allow-list in Task 3. Under option 1 the verifier learns
the coordinator role's identity, on a container cell the mount layout, and for each window the
role-secret files it can reach, only from what the launcher records from the cell's identity
map (brief 37 Task 2), never from the file, the worktree or a variable a window can set; when
that record is absent or unreadable the verifier refuses. Brief 37 builds the launcher against Task 1 and the surface rule the decision picks.

Under option 1 the record itself is trusted through an anchor, an allow-list rather than a
list of role identities to deny, because the verifier cannot learn every role identity:
- **Launcher identity.** It is pinned when the verifier is built or installed, together with
  the launcher anchor directory's fixed absolute path, and `DR-desk-containers-35` names both.
  The verifier never learns it from the record, the dev-env file, `cell.env`, the cells root,
  the worktree, a variable a window can set, or who owns the anchor at run time. The anchor
  directory's owner, read from the operating system, must equal the pinned identity; an anchor
  any other identity owns is untrusted. The identity must be none of the role identities, so it
  differs from the coordinator identity the record names and from the verifier's own; a
  launcher that is a role identity, or is not the pinned identity, writes no record.
- **Writable only by its owner.** No identity but the owner holds, by a group or other mode bit
  or by any access-control entry, a right that can write, replace, rename or remove an entry
  (brief 36 Task 4 lists the rights). Every check below that uses the term means this.
- **Anchor path.** Every component from the filesystem root down to the anchor is owned by the
  system administrator or the pinned launcher identity and writable only by its owner; a
  component that fails this, or is a symlink, makes the anchor untrusted.
- **Record location.** One record per launcher, at a fixed name in the anchor, with an entry
  per window of every cell the launcher starts. No window input selects it; the verifier
  reads the entry for its own window and probes every role-secret path the record lists.
- **Record owner and mode.** The record's owner is the pinned launcher identity, and the record
  is writable only by its owner; it is not a symlink.
- **Container cell.** The launcher binds that one record file read-only into each verifier
  container at a fixed in-container path and into no other container; the verifier checks
  that mount as it checks its own dev-env mount, in place of an owner check.
- **Pin storage, one source.** The pin (the launcher identity and the anchor path) and the
  filesystem allow-list (brief 36 Task 4) are each kept in exactly one place that no role
  identity can write. The allow-list is compiled in. The pin is either compiled in, or kept in
  one install file at a fixed absolute path that the system administrator owns and that is
  writable only by its owner, on an allow-listed filesystem kind, with every directory on its
  path owned by the system administrator, writable only by its owner, not a symlink and on an
  allow-listed filesystem kind, so neither a role identity nor the launcher identity can change
  the pin;
  `DR-desk-containers-35` names which. On a container cell an install file reaches only the
  verifier container, as a read-only file mount at a fixed in-container path, checked as the
  record mount is. Neither the pin nor the install file's path is ever read from a variable.
  The verifier and the launcher (brief 37) read the same source, built from one definition or
  opened at that one path. Two binaries built apart can still carry different compiled-in
  values; a disagreement fails closed, because each side refuses what its own pin or list
  refuses and the verifier admits only a record it accepts itself. A pin that cannot be read
  from that source, or an install file that fails these checks, refuses: the verifier admits
  no record and the launcher writes none.

## Definition of Done

Every Verify row below passes; §4.5 states each Task 1 rule, including the separation from
role-secret holders; the grammar, the allow-list, the lint and the three documents agree. The
8-character floor is stated here and tested where it is enforced: brief 36 row 2 (admission)
and brief 37 row 3 (the write verb). The separation is tested by brief 36 row 16 and brief 37
rows 1 and 4.

## Verify

All tests below are implementation deliverables, not results claimed by this authoring PR.
Named tests must execute; zero matches or a skip fails independent verification.


## Threat model / pre-mortem

- An implementer-side window rewrites the file to change what a Verify row sees: Task 1 and the
  surface rule; enforced by briefs 36 and 37; row 7.
- A row reads a value it never declared: Task 2, row 1; enforced by brief 36.
- The coordinator, a non-holding role, steers what a holding verifier or worker window executes
  or reads as configuration by declaring `PATH`, a loader or interpreter variable, a tool
  configuration name, an agent socket or an `ASSAY_*` name: the Task 3 allow-list, rows 8 to 13;
  enforced again at admission by brief 36.
- A row declares `GH_TOKEN` or a `GIT_*` name to pull a stripped value back in: outside the
  allow-list, row 11.
- A row declares `DEVENV_PGHOST`, reads a role secret by its literal path and sends it to the
  host the coordinator chose: option 1 keeps the file out of every window that can open a role
  secret; brief 36 row 16 and brief 37 rows 1 and 4. Option 2 leaves this open, which is why it
  conflicts with DR-desk-containers-34.
- A role window, or any identity the record does not name as a role, forges the launcher
  record so a holding window reads as binding none: the record anchor (Interface contract);
  enforced by brief 36 row 3 and brief 37 row 8.
- The administrator hands the anchor to a role identity, or to any identity but the pinned
  launcher identity: the anchor's owner no longer equals the identity pinned at install, so the
  verifier refuses the record (brief 36 row 3) and the launcher writes none (brief 37 row 8).
  Which identity is pinned, and the anchor path, are install-time facts that
  `DR-desk-containers-35` records; a wrong pin is review-only.
- A role identity edits the pin, or the launcher and the verifier hold copies that disagree:
  the pin storage rule (Interface contract) keeps one source that no role identity can write,
  and a disagreement fails closed; enforced by brief 36 row 3 and brief 37 row 8. Both rows
  refuse an unreadable pin source and never read a pin, its path or an extra filesystem kind
  from a variable. Where `DR-desk-containers-35` picks the install file, both also refuse one
  owned by any identity but the system administrator (planted: a role identity, the launcher
  identity and `example-operator`); one another identity can write by a group or other write
  bit, a write ACL entry, or an ACL right only to append, to change permissions or to change
  owner; one that is a symlink; one under a directory the administrator does not own, that
  another identity can write by a group or other write bit or by an ACL right only to delete,
  to add an entry, to change permissions or to change owner, that is a symlink, or that sits
  on a filesystem kind off the allow-list or mounted to ignore ownership, one such directory
  two levels up included; one itself on either of those kinds; and, on a container cell, one
  that is not a read-only file mount.
- A role identity edits the filesystem allow-list: it is compiled in, so a change to it is a
  reviewed code change; review-only, beyond the never-read variable case above.
- A digest of a one-line file lets a reader guess a short value: the nonce line and the
  8-character floor, Task 1.
- A production value or role secret lands in the dev-env file: no row; review-only, row 7 and
  the leak sweep. Mitigation is the class rule in Task 1.

## Evidence

### Verification 2026-12-11 at ddd39f06d28b

Verification-Attestation: medici-finance/assay#8648 run=df2eab1336abdc9357d692a74a26eaa768ddb6ccc8ca8fb0ef1b5cc52613fb94 source=ddd39f06d28b165dd53b8aa256a3b4d9153b3d03 brief=docs/streams/desk-containers/brief-35-cell-dev-env-file-contract.md model=claude-opus-5-5 tier=strong

Rows run by hand by the non-implementer verifier on merged main at ddd39f06d28b. Merge 2c7bfb0712cb (#7093) delivered the lint, the grammar and the first section 4.5 text in commit 82134ac4750e; merge 36e5ce92faef (#8645) delivered the follow-up documents. Host darwin arm64, go 1.27.4, git 2.56.1, installed statusgen and deskdispatch v1.0.99 (the installed statusgen carries the declared-names lint). Each row ran on the host in the declared verifier Git environment with KUBECONFIG=/dev/null. No row is class check:ci, so no container bracket applies. Row 5 read the forge with a run-scoped read-only verifier App credential. The table is unprotected: deskpathguard rederive reports 13 rows, all from-base, 0 author-added. deskdispatch --check-verifier returned exit 0 before the first row.


Supplemental observations, no acceptance credit (same host, same Git environment, outputs kept outside the home):

- S1, row 1 and rows 8 to 13 in full verbose form: `go -C statusgen test -count=1 -v . -run '^(TestEnvDeclaredNames|TestEnvNameAllowList)$'` exited 0. Every subtest PASS: TestEnvDeclaredNames malformed, empty, duplicate, on_host and on_cluster; TestEnvNameAllowList path, loader, interpreter, toolconfig, socket and assay. Output sha256 fe106c77d67e.
- S2, row 6 against the immutable delivered snapshots. `statusgen --consumers --brief desk-containers/35 --delivery 36e5ce92faefd5b83de342b7c8c24e0d7c9acd77 --base a4d8f7cf3ba004030b1914d3269953f5e4da1a51` exited 0 with 2 corroborated, 0 disproved and 2 unchecked; the unchecked routes are the grammar documents and statusgen/rowclass.go, which #8645 did not touch. `statusgen --consumers --brief desk-containers/35 --delivery 82134ac4750e98630f6c75cef505f910e3099b09 --base ae32b8d3e1e321221527ee4ff7ab8bd6376c3886` (the #7093 change) exited 0 with 4 corroborated, 0 disproved and 0 unchecked.
- S3, a probe test supplied through go test -overlay from a file outside the home, calling the package's own rowEnvProblems on a one-row table `service:pg-local:<NAME>`; exit 0. Problems per name: ASSAY_TEST_FOO 0, ASSAY_TEST_POSTGRES_DSN 0, ASSAY_TEST_DOCKER_HOST 1, ASSAY_DELIVERY_SHA 1, DEVENV_PGHOST 0. Output sha256 ff1a963ac41d. The home stayed clean, ignored files included.
- The documents still state the narrower contract: rule 45 in docs/brief-rules.md (line 1022, "and nothing else"), spec/brief-v1.md line 623, docs/brief-template.md line 166 ("DEVENV_[A-Z0-9_]+ only") and containers/secrets.md lines 303 to 314 ("every ASSAY_* name … statusgen --lint refuses each of these"). The Definition of Done requires the allow-list, the lint and the documents to agree; on merged main they do not.

Risk-bearing values, enumerated over the #7093 and #8645 changes (statusgen/rowclass.go, section 4.5 of containers/secrets.md, rule 45 and the template) and the Task 1 and Task 3 deliverables:

RISK-VALUE: NAMED, NOT DERIVED — rowEnvAllowedNameRe = ^(DEVENV_[A-Z0-9_]+|ASSAY_TEST_[A-Z0-9_]+)$ @ statusgen/rowclass.go:445 — the DEVENV_ arm, as delivered (^DEVENV_[A-Z0-9_]+$ at statusgen/rowclass.go:457 in 82134ac4750e), derives from Task 3: no shell, loader, interpreter, forge client, git or Assay component reads that namespace by itself, and the pattern is anchored at both ends. The ASSAY_TEST_ arm cannot be derived from this brief, because Task 3 refuses every other ASSAY_* name and verifyrun itself reads that namespace. It rests on the D1 amendment on #8271 for verifyrun-services/02, which this brief and its documents do not record.
RISK-VALUE: DERIVED — rowEnvVarNameRe = ^[A-Z_][A-Z0-9_]*$ @ statusgen/rowclass.go:439 — the POSIX portable variable-name shape narrowed to upper case, with no leading digit. It runs before the allow-list, which is narrower, so it only chooses the malformed message over the allow-list message.
RISK-VALUE: DERIVED — nonce of at least 128 bits @ containers/secrets.md:329 — 2^128 guesses per candidate value puts a brute-force search of the recorded sha256 beyond reach, which is the stated purpose (the digest must not become a guessing oracle for a short value).
RISK-VALUE: NAMED, NOT DERIVED — value floor of 8 characters @ containers/secrets.md:298 — the brief and DR-desk-containers-35 state the floor without deriving 8 (the redaction trade-off is not worked), and enforcement belongs to briefs 36 and 37, not this change.
Ranked last, as labels only: the class prefix sets in rowEnvNameClass at statusgen/rowclass.go:497 to 508 choose the class named in a PROBLEM's text. Refusal comes from the allow-list, so a wrong entry changes only a message.

**VERIFY: FAIL** — row 13: its Expect says any other ASSAY_* name is a PROBLEM. On merged main, declared ASSAY_TEST_* names other than ASSAY_TEST_DOCKER_* are admitted, after 59421e1bfb3c (verifyrun-services/02, #8562) widened rowEnvAllowedNameRe. The row's test passes but does not cover that case, and rule 45, the brief template, the spec and section 4.5 still state DEVENV_ only. Rows 1 to 5 and 8 to 12 pass (10 of 13). Row 6 is pre-merge only and is could-not-check on merged main; its delivery-pinned form corroborates. Row 7 is gate:human and stays with the driver. The widening was ruled for another brief on #8271, so the next actor is the driver: either amend this brief's Task 3, row 13 and the four documents to carry the ASSAY_TEST_ exception, or narrow the lint.

Verification-Attestation: medici-finance/assay#8760 run=a968906861587538cc47d330647864a3a8cf92129fe80e7ecd9e85288b0a714c source=5b46ac046508d668765a7370936934d85fde5a7c brief=docs/streams/desk-containers/brief-35-cell-dev-env-file-contract.md model=claude-opus-5-5 tier=strong

Ran by: non-implementer verifier on merged main

Verification 2026-12-13 at 5b46ac046508: the table above is the verifyrun witness for all 13 rows, run on the host lane (darwin arm64, go 1.27.4, git 2.56.1, statusgen and deskdispatch v1.0.101) in a verifier Git environment with KUBECONFIG=/dev/null. No row is check:ci, so the container-netns bracket does not apply. The table is unprotected: deskpathguard rederive reports 13 rows, all from base 5b46ac04, none author-added. Merge bb03cea331 (#8657) delivered the documents and the test that carry the ASSAY_TEST_ exception.

Row 13, judged against the rule in force (Ruling A, https://github.com/medici-finance/assay/issues/8653#issuecomment-7624728329): the Expect clause `or any other ASSAY_* name is a PROBLEM naming the Assay class` is superseded by DR-verifyrun-pg-lane, ruling https://github.com/medici-finance/assay/issues/8271#issuecomment-7398004848, whose accepted entry reads "The admitted-run scrub gains a declared exception: the names a row's own service:<name> Env tag declares are left unscrubbed on that row only. ASSAY_TEST_DOCKER_* and any undeclared ASSAY_TEST_* value stay scrubbed." The record carries no Status line and no withdrawal, and no later record supersedes that entry (DR-rules-bind-briefs supersedes only its fifth entry and D7). The ruling was corroborated through the forge with the verifier App: the comment is by the driver's mapped login, a User account, unedited since 2026-12-04T01:35:29Z, on the issue whose body carries the DR-verifyrun-pg-lane decision-gate marker, and the brief declares no exception to the rule. Observed: exit 0, `--- PASS: TestEnvNameAllowList/assay (0.00s)`. The subtest requires one Assay-class PROBLEM each for ASSAY_ROLE_SECRET_PG_FILE, ASSAY_CELL_DEV_ENV_FILE and ASSAY_DELIVERY_SHA, a deny-by-default PROBLEM for PGHOST, no PROBLEM for ASSAY_TEST_FOO and ASSAY_TEST_POSTGRES_DSN, and one PROBLEM naming the container engine for ASSAY_TEST_DOCKER_HOST. Row 13 passes against the rule. The Expected cell stays as delivered.

Row 6: exit 2 in the witness; it is could-not-check on merged main. The row is pre-merge only by its own Expect: origin/main, HEAD and the merge base are all 5b46ac04, so the run by hand reports every claim UNCHECKED with "unchanged since the merge-base". Against the delivery snapshot, `statusgen --consumers --brief desk-containers/35 --delivery bb03cea331ad643293384419c02ab8c11425091b --base 81279afdddcf503fe3c11199ced47dcc25c3635c` exited 0 with 3 corroborated (section 4.5, the grammar documents, statusgen/rowclass.go), 0 disproved and 1 unchecked (docs/cellctl.md, which that merge did not touch); output sha256 44429a162fb9. No acceptance credit.

Row 7: a gate:human judgment row. verifyrun ran its prose as a shell command and recorded exit 2 (`unexpected EOF while looking for matching`); that exit says nothing about the obligation. The review of section 4.5 against the Human decision stays with the driver on decision issue #6615. One input for that review: section 4.5, rule 45, the spec and the brief template now name the ASSAY_TEST_ exception and refuse ASSAY_TEST_DOCKER_*, which matches the lint.

Supplemental observations, no acceptance credit (same host, same Git environment, outputs kept outside the home):

- S1, row 1 and rows 8 to 13 in full verbose form: `go -C statusgen test -count=1 -v . -run '^(TestEnvDeclaredNames|TestEnvNameAllowList)$'` exited 0. Every subtest PASS: TestEnvDeclaredNames on_cluster, malformed, empty, duplicate and on_host; TestEnvNameAllowList path, loader, interpreter, toolconfig, socket and assay. Output sha256 b586608b2f82.
- S5, row 5 by hand: exit 0, last line `LINT: PASS`; 2451 output lines, 0 lines starting PROBLEM, 2389 notices. Output sha256 5a4210e49338.
- The four documents now agree with the lint: rule 45 in docs/brief-rules.md (line 1027), spec/brief-v1.md (line 623), docs/brief-template.md (line 167) and containers/secrets.md (line 305) each state DEVENV_[A-Z0-9_]+ or ASSAY_TEST_[A-Z0-9_]+, never ASSAY_TEST_DOCKER_*, and nothing else.

Risk-bearing values, enumerated over the #7093, #8645 and #8657 changes (statusgen/rowclass.go, section 4.5 of containers/secrets.md, rule 45 and the template) and the Task 1 and Task 3 deliverables:

RISK-VALUE: NAMED, NOT DERIVED — rowEnvAllowedNameRe = ^(DEVENV_[A-Z0-9_]+|ASSAY_TEST_[A-Z0-9_]+)$ @ statusgen/rowclass.go:446 — the DEVENV_ arm derives from Task 3 (no shell, loader, interpreter, forge client, git or Assay component reads that namespace by itself; anchored at both ends). The ASSAY_TEST_ arm rests on the DR-verifyrun-pg-lane D1 amendment, a ruling rather than a derivation.
RISK-VALUE: DERIVED — rowEnvDockerPrefix = "ASSAY_TEST_DOCKER_" @ statusgen/rowclass.go:451 — implements the record's "ASSAY_TEST_DOCKER_* ... stay scrubbed": such a name points a row at a container engine, so the allow check excludes it.
RISK-VALUE: DERIVED — rowEnvVarNameRe = ^[A-Z_][A-Z0-9_]*$ @ statusgen/rowclass.go:440 — the POSIX portable variable-name shape narrowed to upper case, with no leading digit. It runs before the allow-list, which is narrower, so it only chooses the malformed message over the allow-list message.
RISK-VALUE: DERIVED — nonce of at least 128 bits @ containers/secrets.md:340 — 2^128 guesses per candidate value puts a brute-force search of the recorded sha256 beyond reach, which is the stated purpose.
RISK-VALUE: NAMED, NOT DERIVED — value floor of 8 characters @ containers/secrets.md:299 — the brief and DR-desk-containers-35 state the floor without deriving 8, and enforcement belongs to briefs 36 and 37, not this change.
Ranked last, as labels only: the class prefix sets in rowEnvNameClass at statusgen/rowclass.go:495 choose the class named in a PROBLEM's text. Refusal comes from the allow-list, so a wrong entry changes only a message.

Attempts:

- Attempt 1: started 2026-12-13T19:26:56Z, finished 2026-12-13T19:32:00Z, rows_run 13, disposition uncredited, reason credit-unchecked (host lane, no bracket to credit).

**VERIFY: BLOCKED** — rows 1 to 5 and 8 to 13 pass (11 of 13), row 13 against DR-verifyrun-pg-lane, which supersedes its `any other ASSAY_*` clause under Ruling A. No obligation fails. Row 6 is pre-merge only and is could-not-check on merged main; its delivery-pinned form corroborates. Row 7 is gate:human and stays with the driver on #6615.
