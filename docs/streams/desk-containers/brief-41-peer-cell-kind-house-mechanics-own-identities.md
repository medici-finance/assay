---
brief: assay:assay:desk-containers:41
title: A peer cell kind — house mechanics under the cell's own roster and App identities
why: >-
  An operator who runs a second cell on the same host, with its own repo set and its own GitHub
  Apps, has no kind that fits. `house` runs every role with cadence and per-session roots but
  reads the operator's roster and Apps through a symlink. `scrubbed` has the cell's own config
  home but runs one role. `k8s` with `DESKD=0` has its own config home and every role, but no
  cadence and no status, and its desks inherit the launching shell's identity variables
  (#5877). This brief adds one kind that runs the house code path in everything except where
  credentials come from: the roster, `apps.env`, the App keys and the token cache come from the
  cell's own `home/.config/assay`, and a desk verb that cannot prove it is reading that
  directory refuses instead of falling back to the operator's.
wave: 1
depends: []
unblocks: ["desk-containers/42"]
effort: L
gate: human
design: DR-desk-containers-41
gate-why: >-
  This changes credential custody. A desk window in the new kind must mint only as the cell's
  own Apps, never the operator's, and a desk verb must refuse rather than fall back. The human
  accepts two things before dispatch: (1) the shape, a new kind `peer` rather than a setting on
  `house`; and (2) the boundary, which prevents accidental use of the operator's credentials
  only. The window still runs as the operator's OS user, so it is not isolation from a hostile
  process (that is desk-containers/40). The human also confirms that the fail-closed rule is
  the one the implementation enforces.
risk: {regulatory: no, customer: no, irreversible: no, sensitive-data: yes}
decision-trigger: creation
decision-issue: 5877
ruling: "https://github.com/medici-finance/assay/issues/5877#issuecomment-7382159805"
issues: [5877]
schema: brief-v2
version: 2
authored: 2026-12-03 by assay-desk-app (driver request in session)
sources:
  - "Driver request in session: a cell that runs like a house cell but acts under its own GitHub identities, because scrubbed and k8s cells do not work for this."
  - "Issue #5877: `cellctl check` does not yet test whether the launching shell exports another cell's identity variables (cited by docs/cellctl.md as the open gap for k8s cells)."
  - "freshness-checked 2026-12-03 @ 61cafde24b (origin/main): tools/desk/cmd/cellctl/{cell.go,new.go,check.go,desk.go,launch.go,shims.go,homeresolve.go,codex_environment.go,helper_custody.go,env.go,envkeys.go,up.go,up_converge.go,down_settle.go,cadence.go,status.go,sessionroots.go,set.go,reset.go,reconcile.go,comms.go,comms_init.go,git.go,rolesecret.go,oracle_parity_test.go}."
  - "freshness-checked 2026-12-03 @ 61cafde24b (origin/main): tools/desk/internal/deskkit/{cellctlshim.go,confighome.go,appconfig.go,credentialprovider.go,rosterconfig.go,rolesecret.go}; tools/desk/cmd/deskboot/binarypin.go; tools/desk/cmd/deskwt/{deskwt.go,branchcollision.go}; tools/desk/cmd/deskdispatch/worktree.go; tools/desk/cmd/desktoken/main.go."
  - "freshness-checked 2026-12-03 @ 61cafde24b (origin/main): docs/cellctl.md (kind table lines 75-114, the launch-environment section lines 129-174, kind change lines 1546-1550), tools/cellctl/testdata/cellctl-shell-oracle.sh (KIND_VALUES line 1040, load_cell kind case lines 306-340)."
exec-tier: strong
exec-tier-why: >-
  Yes to (a) the fail-closed rule spans two programs (cellctl composes the window, deskkit
  resolves credentials) and a gap between them reads as success, (b) 26 kind gates across 15
  files must each be classed as launch mechanics or credential custody, and (c) a check that
  reads only the shell it runs in can pass while the composed window still carries the
  operator's identity.
domain: complicated
outcome: none
consumers:
  - "tools/desk/cmd/cellctl/: follow-up desk-containers/41 (the new kind, its scaffold, check rows, window environment and kind change)"
  - "tools/desk/internal/deskkit/: follow-up desk-containers/41 (the cell identity marker and its refusal)"
  - "tools/desk/cmd/writeguard/: follow-up desk-containers/41 (the marker check and its deny on refusal)"
  - "tools/cellctl/testdata/cellctl-shell-oracle.sh: follow-up desk-containers/41 (kind list and load_cell case)"
  - "docs/cellctl.md: follow-up desk-containers/41 (kind table row, scaffold, check rows, kind change)"
files:
    - tools/desk/cmd/cellctl/cell.go
    - tools/desk/cmd/cellctl/new.go
    - tools/desk/cmd/cellctl/check.go
    - tools/desk/cmd/cellctl/desk.go
    - tools/desk/cmd/cellctl/launch.go
    - tools/desk/cmd/cellctl/shims.go
    - tools/desk/cmd/cellctl/codex_environment.go
    - tools/desk/cmd/cellctl/homeresolve.go
    - tools/desk/cmd/cellctl/env.go
    - tools/desk/cmd/cellctl/envkeys.go
    - tools/desk/cmd/cellctl/set.go
    - tools/desk/cmd/cellctl/up.go
    - tools/desk/cmd/cellctl/up_converge.go
    - tools/desk/cmd/cellctl/down_settle.go
    - tools/desk/cmd/cellctl/cadence.go
    - tools/desk/cmd/cellctl/status.go
    - tools/desk/cmd/cellctl/sessionroots.go
    - tools/desk/cmd/cellctl/reset.go
    - tools/desk/cmd/cellctl/reconcile.go
    - tools/desk/cmd/cellctl/comms.go
    - tools/desk/cmd/cellctl/comms_init.go
    - tools/desk/cmd/cellctl/cursor.go
    - tools/desk/cmd/cellctl/rolesecret.go
    - tools/desk/cmd/cellctl/policy_enforce.go
    - tools/desk/cmd/cellctl/helper_custody.go
    - tools/desk/cmd/cellctl/deskd.go
    - tools/desk/cmd/writeguard/main.go
    - tools/desk/cmd/writeguard/cellidentity_test.go
    - tools/desk/internal/deskkit/cellctlshim.go
    - tools/desk/internal/deskkit/confighome.go
    - tools/desk/internal/deskkit/rosterconfig.go
    - tools/desk/internal/deskkit/cellidentity.go
    - tools/desk/internal/deskkit/cellidentity_test.go
    - tools/desk/cmd/cellctl/ownidentity_test.go
    - tools/desk/cmd/cellctl/ownidentity_flow_test.go
    - tools/cellctl/testdata/cellctl-shell-oracle.sh
    - tools/desk/cmd/cellctl/help/concepts.txt
    - docs/cellctl.md
    - changelog/cellctl-peer-kind.md
checks:
  - id: "1"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityScaffold$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestOwnIdentityScaffold '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityScaffold \('}
    text: Named PASS (planned). `new --kind peer` writes `CELL_KIND=peer`, `CELL_ROOTS`, five roles and `DESKD=0`. The config home, gh config and `.gitconfig` are real files or directories with the stated modes, none of them a link and none `os.SameFile` with the operator fixture's. The roster lists only the roots' repos, and an existing target directory is refused.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: `new --kind peer` writes the stated keys, roots, five roles and `DESKD=0`; config home, gh config and `.gitconfig` are real files or folders with the stated modes, none a link and none the operator''s; the roster lists only the repositories of the roots; an existing target folder is refused.'
  - id: "2"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityCheckRows$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestOwnIdentityCheckRows[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityCheckRows \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/complete_fixture_passes_every_row \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/config_home_linked_to_the_operator''s \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/operator_config_home_is_an_alias_of_the_cell''s \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/key_link_escaping_the_cell \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/key_at_0644 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/missing_roster\.env \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/missing_apps\.env \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/gh_config_linked_to_the_operator''s \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/\.gitconfig_is_a_link \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/\.gitconfig_sets_a_helper \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/CELLCTL_DESKWT=0 \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityCheckRows/composed_window_identity_and_git_injection \('}
    text: 'Named PASS (planned). Each case MISSes with its own row: the config home linked to the operator''s; a real config home that is a bind-style alias (`os.SameFile`) of the operator''s; a key link escaping the cell directory; a key at 0644; a missing `roster.env` or `apps.env`; a gh config linked to the operator''s; a `.gitconfig` that is a link, or that sets a non-empty credential helper; a composed window whose effective git config (`git config --list --show-origin`, outside any repository) names a file outside the cell, given a launching shell that exports `GIT_CONFIG_COUNT`, `GIT_CONFIG_KEY_0` and `GIT_CONFIG_VALUE_0` setting a helper (the row reads the effective config, not only the file); a composed window holding `REVIEWER_APP_ID`, `WORKER_PEM`, `GH_TOKEN` or a foreign `ASSAY_CONFIG_HOME` (the row text names the variable and never its value); `CELLCTL_DESKWT=0`. A complete fixture passes every row.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: each case misses with its own row; the composed window reads the effective git config, given a launching shell that injects a helper, and is refused while it holds an App ID, a key path, GH_TOKEN or a foreign config home, with the variable named and its value not.'
  - id: "3"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityWindowEnvironment$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestOwnIdentityWindowEnvironment[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityWindowEnvironment \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityWindowEnvironment/claude_arm \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityWindowEnvironment/codex_arm \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityWindowEnvironment/peer_shim_never_reads_the_operator_gh_login \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityWindowEnvironment/house_window_unchanged \('}
    text: 'Named PASS (planned). For both the claude and codex arms, a launching shell that exports every identity name from Task 3 yields a window with none of them. In that window, `ASSAY_CONFIG_HOME`, `GH_CONFIG_DIR` and `ASSAY_CELL_IDENTITY_HOME` name the cell''s paths, `CELLCTL_GH_AMBIENT` is unset, the generated shim does not read the operator''s gh login, and the harness keep-list variables survive. The keep-list is exactly `CLAUDE_CODE_OAUTH_TOKEN` and `ANTHROPIC_AUTH_TOKEN`; the test fails if any entry begins `GH_`, `GITHUB_` or `GITLAB_`, or ends in `_APP`, `_APP_ID`, `_PEM` or `_INSTALL_ID`. Every git, ssh and netrc name from Task 4''s strip list, exported in the launching shell, is absent or carries the cell''s value: `GIT_CONFIG_GLOBAL` is `home/.gitconfig`, `GIT_CONFIG_NOSYSTEM` is `1`, `NETRC` is `/dev/null`, `GIT_SSH_COMMAND` is the pinned command, the cell''s `git` wrapper is first on `PATH`, and `XDG_CONFIG_HOME` is not set by the composition. A house cell''s window is unchanged byte for byte.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: no exported identity name of Task 3 reaches either window; the three config paths name the cell; `CELLCTL_GH_AMBIENT` is unset; the keep-list is exactly the two named variables and refuses the listed name forms; every git, ssh and netrc name of Task 4 is absent or has the value of the cell; the `git` wrapper of the cell is first on PATH.'
  - id: "4"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./internal/deskkit/ -run ''^TestCellIdentityHomeFailsClosed$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestCellIdentityHomeFailsClosed[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestCellIdentityHomeFailsClosed \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCellIdentityHomeFailsClosed/marker_unset:_resolution_is_identical_to_today \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCellIdentityHomeFailsClosed/marker_set,_matching_paths_resolve_to_the_cell \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCellIdentityHomeFailsClosed/marker_that_is_a_link_to_the_cell''s_config_home_passes \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCellIdentityHomeFailsClosed/refuses:_the_operator''s_HOME \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCellIdentityHomeFailsClosed/refuses:_a_foreign_ASSAY_CONFIG_HOME \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCellIdentityHomeFailsClosed/refuses:_a_config_home_linked_to_a_path_other_than_the_marker''s \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCellIdentityHomeFailsClosed/refuses:_a_marker_linked_to_the_operator''s_config_home \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestCellIdentityHomeFailsClosed/refuses:_a_marker_linked_outside_the_cell_directory \('}
    text: 'Named PASS (planned). With the marker set: the operator''s `HOME` refuses (`exit 5`, text begins `refused: cell identity home`) before any file is read; a foreign `ASSAY_CONFIG_HOME` refuses; a config home linked to a path other than the marker''s refuses; matching paths resolve. A marker whose value is itself a link to the cell''s config home passes, and a marker that links to the operator''s config home, or to any path outside the cell directory, refuses even when `$HOME/.config/assay` resolves to the same place. The function returns an error and never exits. With the marker unset, resolution is identical to today. Every exported roster, `apps.env`, key and token-cache resolver is covered by a case.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the refusal comes before any file is read, with exit 5 and the stated text; the function returns an error and never exits; every exported roster, `apps.env`, key and token-cache resolver has a case.'
  - id: "5"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityHouseParity$'' > "$o" 2>&1 && grep -F -- ''--- PASS: TestOwnIdentityHouseParity '' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityHouseParity \('}
    text: Named PASS (planned). For each mechanics site from Task 1 (`up` opens all roles, `cadence`, `status`, `down`, `reset`, `reconcile`, `desk` leases, per-session verify roots), a peer cell takes the house branch, and each custody site takes its own branch. The dry-run line prints `kind=peer` and `identity=cell`.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: for each mechanics site of Task 1 a peer cell takes the house branch, and each custody site takes its own; the dry-run line prints `kind=peer` and `identity=cell`.'
  - id: "6"
    class: host
    tags: [flow]
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityResolvesToCellApp$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestOwnIdentityResolvesToCellApp[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityResolvesToCellApp \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityResolvesToCellApp/a_mint_in_the_window_runs_as_the_cell \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityResolvesToCellApp/the_same_mint_outside_the_window_runs_as_the_operator \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityResolvesToCellApp/restore_returns_custody_to_the_operator \('}
    text: Named PASS (planned). Restated as an in-process test by the ruling at `medici-finance/assay#5877 (issuecomment-7398408679)`; no test-only seam is added to `deskkit.GitHubAPIBase`. A peer cell is scaffolded beside a fixture operator whose config home differs from the cell's. `enterDeskCustody` is entered, and a fake role-token minter records the `HOME`, `ASSAY_CONFIG_HOME` and identity marker each mint ran under, as row 14 does. A mint made in the window ran under the cell's own custody, never the operator's. The same mint outside the window ran under the operator's custody, so the fixture can tell the two apart, and after the restore a mint runs under the operator's custody again.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the fake minter records the HOME, config home and identity marker of each mint, on a peer cell beside an operator fixture with another config home; `deskkit.GitHubAPIBase` gets no test-only seam, which the reviewer reads in the diff.'
  - id: "7"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestShellOracleParity$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestShellOracleParity[ /]'' "$o" && grep -n -F ''KIND_VALUES="k8s house container scrubbed peer"'' tools/cellctl/testdata/cellctl-shell-oracle.sh)'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestShellOracleParity \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestShellOracleParity/matrix \('}
      - {kind: stdout, op: regex, value: '(?m)^[0-9]+:.*KIND_VALUES="k8s house container scrubbed peer"'}
    text: Named PASS, and the oracle line exists (both after this change). The oracle and the binary agree on `--kind peer` loading and on `set --kind peer` with and without `CELL_ROOTS`.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the oracle and the binary agree on loading `--kind peer`, and on `set --kind peer` with and without `CELL_ROOTS`; the case `matrix` holds these cells.'
  - id: "8"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityKindChange$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestOwnIdentityKindChange[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityKindChange \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityKindChange/from_k8s_with_passing_custody \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityKindChange/from_scrubbed_with_passing_custody \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityKindChange/from_k8s_as_its_scaffold_leaves_it \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityKindChange/from_house \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityKindChange/from_peer_to_house \('}
    text: Named PASS (planned). The change from k8s and from scrubbed succeeds when the cell passes every custody row. A k8s cell as the k8s scaffold leaves it, with a `.gitconfig` link to the operator fixture's and a `<role>-app.pem` link into the operator fixture's config home, refuses `set --kind peer`; the refusal names both rows and nothing is written. The change from house, and from peer back to house, is refused with no write and no backup.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the refusal of the k8s cell names both rows; every refused change writes nothing and leaves no backup.'
  - id: "9"
    class: host
    env: tree
    run: grep -nH -F 'CELL_KIND=peer' docs/cellctl.md && grep -nH -F 'ASSAY_CELL_IDENTITY_HOME' docs/cellctl.md && grep -nH -E 'CELL_KIND=.*scrubbed.*peer' tools/desk/cmd/cellctl/help/concepts.txt
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^docs/cellctl\.md:[0-9]+:.*CELL_KIND=peer'}
      - {kind: stdout, op: regex, value: '(?m)^docs/cellctl\.md:[0-9]+:.*ASSAY_CELL_IDENTITY_HOME'}
      - {kind: stdout, op: regex, value: '(?m)^tools/desk/cmd/cellctl/help/concepts\.txt:[0-9]+:.*CELL_KIND=.*scrubbed.*peer'}
    text: 'Each grep matches: the kind''s documentation, the marker''s documentation, and the help text''s kind line naming both `scrubbed` and `peer`. None matches on base, where that help line reads `k8s`, `house` and `container` only.'
  - id: "10"
    class: host
    tags: [flow]
    env: tree
    run: '{ command -v ssh && command -v ssh-add; } > /dev/null || { echo "could-not-check: no ssh or ssh-add on this machine"; exit 3; }; (o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityRawGitNoOperatorCredential$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestOwnIdentityRawGitNoOperatorCredential[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityRawGitNoOperatorCredential \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityRawGitNoOperatorCredential/credential_fill \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityRawGitNoOperatorCredential/effective_config \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityRawGitNoOperatorCredential/ssh_agent_and_identity \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityRawGitNoOperatorCredential/netrc \('}
      - {kind: exit, op: unknown, value: "3"}
    text: 'Named PASS (planned). The launching shell holds a fixture operator `HOME` whose `.gitconfig` and `XDG_CONFIG_HOME/git/config` name a fixture credential helper (a script that prints a password and leaves a marker file when run), a fixture `.netrc` with a login and password for the test server''s host, a `GIT_CONFIG_COUNT` injection of the same helper, `GIT_CONFIG_SYSTEM` naming a system-level fixture with the same helper, and `SSH_AUTH_SOCK` naming a fixture agent socket. In the composed peer window, run from a directory outside any repository: `git credential fill` for an https host returns no password and the helper''s marker file is never created; the same holds with `GIT_CONFIG_SYSTEM` re-added after composition, which proves `GIT_CONFIG_NOSYSTEM=1` covers the system file; `git config --list --show-origin` names only the cell''s `.gitconfig`; `ssh-add -l` exits 2 (no agent); and `ssh -G example.invalid` under the window''s `GIT_SSH_COMMAND` prints `identityagent none` and no identity file other than `/dev/null`. For netrc, which `git credential fill` never reads: the window''s `PATH` git runs `git ls-remote` against an `httptest` server that answers 401 with a Basic challenge and records every request, and no recorded request carries an `Authorization` header. A control run of the same fetch under the operator fixture''s `HOME` with no composition must send that header, so the assertion is shown able to fail.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: `git credential fill` returns no password and the marker file of the helper is never made, also with `GIT_CONFIG_SYSTEM` added again; the config list names only the file of the cell; `ssh-add -l` exits 2 and `ssh -G` prints no agent and no identity file; no recorded request carries an Authorization header; the control run under the operator''s HOME does send it.'
  - id: "11"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/writeguard/ -run ''^TestWriteguardFailsClosedOnCellIdentityRefusal$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestWriteguardFailsClosedOnCellIdentityRefusal[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestWriteguardFailsClosedOnCellIdentityRefusal \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestWriteguardFailsClosedOnCellIdentityRefusal/allow:_a_passing_peer_cell_under_the_operator''s_HOME \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestWriteguardFailsClosedOnCellIdentityRefusal/deny:_marker_linked_outside_the_cell,_activation_passes \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestWriteguardFailsClosedOnCellIdentityRefusal/deny:_marker_linked_outside_the_cell,_activation_fails \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestWriteguardFailsClosedOnCellIdentityRefusal/deny:_ASSAY_CONFIG_HOME_not_the_marker,_activation_passes \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestWriteguardFailsClosedOnCellIdentityRefusal/deny:_ASSAY_CONFIG_HOME_not_the_marker,_activation_fails \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestWriteguardFailsClosedOnCellIdentityRefusal/marker_unset:_decisions_are_today''s \('}
    text: 'Named PASS (planned). Every case asserts the exit code and the output together. Allow: a passing peer cell (marker, `ASSAY_CONFIG_HOME` and the cell''s config home agree) under the operator fixture''s `HOME`; an ordinary write inside the role worktree exits exactly 0 with no deny envelope, and the callout is read from the cell''s roster, not the operator fixture''s. Deny: with the check failing (marker linked outside the cell, or `ASSAY_CONFIG_HOME` not equal to it), the same write exits exactly 0 and prints a JSON deny whose reason begins `refused: cell identity home`. The deny case also runs with the activation check made to fail. A deny printed on `exit 6`, an `exit 6` with no envelope, any other non-zero exit, and exit 0 with no decision each fail the row. With the marker unset, decisions are identical to today.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: every case asserts the exit code together with the output: exactly 0 with no deny envelope, or exactly 0 with a JSON deny whose reason begins `refused: cell identity home`; the callout is read from the roster of the cell; a deny printed on exit 6, an exit 6 without envelope, any other exit and exit 0 without a decision each fail.'
  - id: "12"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityUpRefusesBrokenCustody$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestOwnIdentityUpRefusesBrokenCustody[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityUpRefusesBrokenCustody \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityUpRefusesBrokenCustody/role_key_linked_into_the_operator_config_home \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityUpRefusesBrokenCustody/\.gitconfig_linked_to_the_operator''s \('}
    text: Named PASS (planned). A scaffolded peer cell that passes `check` is then given a planted link (a role key linked into the operator fixture's config home, then separately a `.gitconfig` linked to the operator fixture's). For each, `cellctl up` and `cellctl desk` refuse before any window opens, name the failing custody row, and launch nothing (no `[dry-run]` or `[launch]` line is printed). Restoring the real file lets both start.
    unmatched:
      - 'Only inside the test, which its PASS line does not show: for each planted link, `cellctl up` and `cellctl desk` refuse before any window opens, name the custody row and print no `[dry-run]` or `[launch]` line; with the real file back, both start.'
  - id: "13"
    class: host
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityModelPolicyHook$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestOwnIdentityModelPolicyHook[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityModelPolicyHook \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityModelPolicyHook/peer/own_config_home \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityModelPolicyHook/peer/another_cell''s_config_home \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityModelPolicyHook/peer/a_marker_linking_outside_its_cell \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityModelPolicyHook/house \('}
    text: 'Named PASS (planned). A peer cell with a model policy runs the hook as the launch installs it (the `policyHookCommand` line through `bash -c`) under the operator fixture''s `HOME`. An in-policy `PreModelSwitch` event exits 0 when the marker names the cell''s config home. The same event exits exactly 2, with stderr beginning `model-policy: refused: cell identity home`, when the marker names another cell''s config home or links outside the cell. A house cell''s hook decisions are unchanged.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: the hook runs as the launch installs it, through `bash -c`, under the operator fixture''s HOME; the event inside the policy exits 0; a refusal exits exactly 2 and its stderr begins `model-policy: refused: cell identity home`.'
  - id: "14"
    class: host
    tags: [flow]
    env: tree
    run: '(o=$(mktemp) && trap ''rm -f "$o"'' 0 && go -C tools/desk test -count=1 -v ./cmd/cellctl/ -run ''^TestOwnIdentityDeskdCustody$'' > "$o" 2>&1 && grep -E -- ''^ *--- PASS: TestOwnIdentityDeskdCustody[ /]'' "$o")'
    expect:
      - {kind: exit, op: ==, value: "0"}
      - {kind: stdout, op: regex, value: '(?m)^--- PASS: TestOwnIdentityDeskdCustody \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityDeskdCustody/passing_peer_cell_mints_as_the_cell \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityDeskdCustody/config_home_linked_into_the_operator''s_refuses_and_restores \('}
      - {kind: stdout, op: regex, value: '(?m)^ +--- PASS: TestOwnIdentityDeskdCustody/house_custody_unchanged \('}
    text: 'Named PASS (planned). For a peer cell, `enterDeskCustody` sets `ASSAY_CELL_IDENTITY_HOME` to the cell''s config home with `HOME` and `ASSAY_CONFIG_HOME`, and runs the check before it returns. With the cell''s config home replaced by a link into the operator fixture''s config home, `cellctl deskd` (`CELL_ATTENDED=1`, a fixture `bin/deskd`) refuses before `deskdMintGitHub` reads anything: the `httptest` forge receives no request, the fixture deskd never runs, and the process environment is restored. A passing peer cell mints as the cell''s App. A house cell''s custody is unchanged.'
    unmatched:
      - 'Only inside the test, which its PASS line does not show: `enterDeskCustody` sets the marker with HOME and the config home and checks before it returns; on the broken cell the forge gets no request, the fixture deskd never runs and the environment is restored.'
---

# Brief 41 — A peer cell kind: house mechanics under the cell's own identities

## Context

files: `tools/desk/cmd/cellctl/{cell.go,new.go,check.go,desk.go,launch.go,shims.go,codex_environment.go,homeresolve.go,env.go,envkeys.go,set.go,up.go,up_converge.go,down_settle.go,cadence.go,status.go,sessionroots.go,reset.go,reconcile.go,comms.go,comms_init.go,cursor.go,rolesecret.go,policy_enforce.go,helper_custody.go,deskd.go}`,
`tools/desk/cmd/writeguard/main.go`, `tools/desk/cmd/writeguard/cellidentity_test.go` (planned),
`tools/desk/internal/deskkit/{cellctlshim.go,confighome.go,rosterconfig.go}`,
`tools/desk/internal/deskkit/cellidentity.go` (planned),
`tools/desk/internal/deskkit/cellidentity_test.go` (planned),
`tools/desk/cmd/cellctl/ownidentity_test.go` (planned),
`tools/desk/cmd/cellctl/ownidentity_flow_test.go` (planned),
`tools/cellctl/testdata/cellctl-shell-oracle.sh`, `tools/desk/cmd/cellctl/help/concepts.txt`,
`docs/cellctl.md`, `changelog/cellctl-peer-kind.md` (planned).

facts (freshness-checked 2026-12-03 @ 61cafde24b):

- **Kinds.** `kindValues` is `k8s`, `house`, `container`, `scrubbed` (`cell.go:29`); an absent
  `CELL_KIND` is `k8s` (`cell.go:506`). The cell's config home is always `home/.config/assay` (cell paths in this brief are relative to the cell directory)
  (`cell.go`, `c.Config`). The kind decides what that path is.
- **House.** `newHouse` links `home/.config/assay` to the operator's config home
  (`new.go:364`, `new.go:385`) and links the gh config and `.gitconfig` the same way.
  `checkHouse` requires the link: the row `config home linked to the operator's` passes only
  when the config home is the operator's (`check.go:464-466`). A house cell with a real config
  home fails its own check.
- **Scrubbed.** `newScrubbed` (`new.go:495`) makes a real config home at mode 0700 and a
  one-repo roster. `checkScrubbed` requires a real directory, regular 0600 key files that are not
  links, and a harness login under the cell home (`check.go:553-560`). `up` on a scrubbed cell
  refuses unless the cell is stopped and then boots only `Roles[0]` (`up.go:296-309`).
- **k8s with `DESKD=0`.** docs/cellctl.md recommends it for a second cell (line 84) and gives a
  hand-written recipe (lines 95-114). `cellctl cadence` dies `cadence is only defined for house
  cells` (`cadence.go:296`), and the `desk`/`up` cadence path dies `cadence currently requires a
  house cell` (`cadence.go:37`). `cellctl status` on a k8s cell that is not kube-selected dies
  `status is only defined for a scrubbed cell (kind=k8s)` (`status.go:54`). Per-session verify
  roots are house-only (`sessionroots.go:41`).
- **House gates.** 26 `c.Kind == "house"` / `!= "house"` / `case "house"` sites across 15 files in
  `tools/desk/cmd/cellctl/` (non-test): `up.go` 4, `desk.go` 4, `check.go` 3, `cadence.go` 2,
  `cell.go` 2, `up_converge.go` 2, and one each in `comms.go`, `comms_init.go`,
  `down_settle.go`, `new.go`, `reconcile.go`, `reset.go`, `sessionroots.go`, `set.go`,
  `status.go`. `cursor.go` and `rolesecret.go` test the kind in other forms.
- **How a desk verb finds credentials.** The roster is read only from `$HOME/.config/assay/roster.env`;
  exporting roster variables has no effect (`rosterconfig.go:1203`). `apps.env`, the App keys
  and the token cache are searched in `$ASSAY_CONFIG_HOME` first, then `$HOME/.config/assay`, and
  the token cache is written to the first (`confighome.go:39-45`). These environment variables win
  over the files: `<ROLE>_APP`, `<PREFIX>_APP_ID`, `<PREFIX>_INSTALL_ID` and
  `<PREFIX>_INSTALL_ID_<OWNER>`, `<PREFIX>_PEM`, `<PREFIX>_TOKEN`, the fixed-name
  `REVIEWER_*`/`VERIFIER_PEM`, and `GH_TOKEN`/`GH_ENTERPRISE_TOKEN`/`GITHUB_TOKEN` (docs/cellctl.md
  lines 129-157).
- **What a house window carries today.** The claude-arm window starts from the launching
  shell's whole environment (`launch.go:244`). `unsetRoleSecretEnv` strips only
  `ASSAY_ROLE_SECRET_*` (`deskkit/rolesecret.go:57`). The cell shim swaps `HOME` to the cell home
  for desk verbs on `PATH` and hands the operator's own gh login to `gh` children as
  `CELLCTL_GH_AMBIENT` (`deskkit/cellctlshim.go:27-44`). It leaves `ASSAY_CONFIG_HOME` and every
  identity variable above in place. A desk verb run by absolute path skips the shim and reads the
  operator's `HOME`. The codex arm sets `ASSAY_CONFIG_HOME` to the cell's config home
  (`codex_environment.go:49`) but points `GH_CONFIG_DIR` at the operator's gh config
  (`codex_environment.go:51`).
- **Helpers before the harness.** `deskHelperEnv` already scopes `HOME`, `USERPROFILE` and
  `ASSAY_CONFIG_HOME` to the cell for `deskwt role-init` and `deskd` custody
  (`helper_custody.go:12-25`).
- **Worktrees.** With `CELLCTL_DESKWT=1` (the default, `envkeys.go:92`) and `deskwt` on `PATH`,
  every kind creates the role worktree through `deskwt role-init` under a sanctioned prefix
  and links `<cell>/worktrees/<role>` to it (`launch.go:186-191`). Otherwise the launcher
  falls back to `git worktree add` under `<cell>/worktrees/` (`launch.go:193-196`), which is
  outside the prefixes that `deskdispatch` and `deskwt` accept
  (`deskdispatch/worktree.go:110-114`, `deskwt/deskwt.go:136-138`). A branch already checked
  out in another worktree is refused by `deskwt` (`deskwt/branchcollision.go:203-207`).
- **Kind change.** docs/cellctl.md line 79 says a kind change means a new cell directory. But
  `cellctl set --kind` exists and refuses only when the target kind's precondition is missing
  (docs/cellctl.md lines 1546-1550; `TestKindChangeNeedsPrecondition`).
- **Oracle.** `tools/cellctl/testdata/cellctl-shell-oracle.sh` models kinds: `KIND_VALUES`
  (line 1040), the `load_cell` kind case (lines 306-340), and `set` validation (line 1018).
  `TestShellOracleParity` (`oracle_parity_test.go:17`) runs it. `help/concepts.txt` and the
  oracle's header comment (line 205) still list `k8s|house|container` and omit `scrubbed`.
- `grep -rn -E 'func TestOwnIdentity|CELL_IDENTITY_HOME' tools/desk` exits 1.

single-point-of-failure: the deskkit marker check (Task 4), which decides whether a desk verb
may read the config home it resolved. The layers behind it: the window environment is built
without the operator's identity variables (Task 4), so a verb that got past the check still
finds no operator value to read; `cellctl check`, `up` and `desk` refuse a cell whose config
home is or reaches the operator's (Task 3); and the cell's roster lists only the cell's repos,
so a mint for a repo outside it is refused by the roster gate that exists today.

design-fit:
  owner: cellctl (it owns cell kinds, scaffolds, checks and window environments); deskkit (it owns config-home resolution)
  contract: none (it extends the kind enum, the cell check and the window environment)
  retires: [the hand-written k8s `DESKD=0` recipe as the recommended second-cell path]
  weight: verbs +0, flags +0, kind values +1, config keys +0, window env keys +1 (the cell identity marker), refusal predicates +config-home-is-operator/marker-mismatch/identity-env-in-window/key-escapes-cell
  why-add: No existing kind gives every role, cadence and its own identities at once (Context). The house path already exists; the change is where it reads credentials.

## Read first

- docs/cellctl.md: "Choosing a cell kind" and "Launch from a shell that does not point
  elsewhere" (lines 75-174), the house and scrubbed scaffold sections, and the `set --kind`
  rules (lines 1546-1550).
- `tools/desk/cmd/cellctl/check.go`: `checkHouse` and `checkScrubbed`. The new kind's rows
  reuse scrubbed's custody rows and house's mechanics rows.
- `tools/desk/internal/deskkit/confighome.go` and `rosterconfig.go`: the two resolution
  planes the marker check has to cover.

## Human decision

A second cell on the same host needs every desk, cadence and status, the way a house cell runs,
while its desks act as the cell's own GitHub Apps. House cells read the operator's
credentials by design, and the other kinds each lack part of the house mechanics (Context).

The human's answer accepts two things, and dispatch needs both:

- **The shape.** A new kind (option 1, recommended) or a setting on `house` (option 2), below.
- **The boundary.** Peer prevents accidental use of the operator's credentials, and nothing
  more. Desk verbs, writeguard, the model-policy hook and deskd fail closed, and the window's
  git, ssh and gh read the cell's configuration. But the window runs as the operator's OS user:
  a process that bypasses the window's environment (git by absolute path reading the
  operator's `.netrc`, a direct keychain read) is not stopped. Isolation from a hostile process
  is desk-containers/40's per-role OS identity, not this brief. Accepting option 1 or 2 accepts
  this boundary; a human who needs hostile-process isolation answers option 3 and waits for 40.

What is not decided: is this a new kind, or a setting on `house`?

Options:
1. **A new kind, `peer` (recommended).** `CELL_KIND=peer` runs the house code path through one
   predicate. Scaffold, check, window environment and kind change are its own. A cellctl
   binary older than this change refuses the cell (`not a known kind`) and never launches it as
   a house cell under the operator's credentials. docs/cellctl.md gets one kind-table row.
   Cost: the 26 house gates go through one predicate, and the kind enum, oracle and help grow
   by one value.
2. **A setting on `house`, `CELL_IDENTITY=cell`.** Fewer changed lines. But a binary older than
   this change ignores or warns on the key, launches the cell as a plain house cell, and its
   desks then inherit the launching shell's identity variables. The kind table no longer says
   on its own whose credentials a cell reads.
3. **Hold.** Keep the hand-written k8s `DESKD=0` recipe and close #5877 for k8s cells only.
   The second cell still has no cadence or status.

Default if no answer: none — blocks until answered

Nothing in this brief is built under option 3, and a credential path is not opened by
silence. If option 2 is chosen, replace `CELL_KIND=peer` with `CELL_KIND=house` plus
`CELL_IDENTITY=cell` throughout. The test names are written to fit either option and do not
change.

**Ruled 2026-12-03: option 1, a new kind `peer`, with the boundary above accepted**
(#5877, the comment linked in this brief's `ruling:` field).

## Ground rules

- Authoring this brief implements nothing. Implementation is a draft PR on its own branch.
- No test touches a real credential, App, forge or the operator's own config home. Fixtures
  use a temporary operator home and a temporary cell, synthetic keys made with
  `crypto/rsa`, and an `httptest` forge reached through `GITHUB_API_URL` (verify row 6 uses a
  fake role-token minter instead, per the ruling on row 6).
- House, scrubbed, k8s and container behaviour do not change. Every existing `TestNewHouse*`,
  `TestHouseCheck*`, `TestScrubbed*`, `TestCadence*` and `TestKindChange*` test passes
  unchanged.
- Never weaken a custody control: `unsetRoleSecretEnv`, the scrubbed allowlist (`env.go`),
  the shim's rule that desk verbs never see `CELLCTL_GH_AMBIENT` as `GH_TOKEN`, and the roster
  gate stay as they are. If a step needs one loosened, stop and report it.
- Stop at implemented; a non-implementer verifies.

## Task

1. **The kind and its predicate.** Add `peer` to `kindValues` (`cell.go`), the oracle's
   `KIND_VALUES` and `load_cell` case, the `CELL_KIND` key help (`envkeys.go`), and
   `help/concepts.txt`, whose `CELL_KIND` line (line 74) gains both `scrubbed`, missing today, and
   `peer`. `peer` needs `CELL_ROOTS`, as `house` does (`loadCell`, `set.go`). Its `DESKD`
   defaults to `0`, as `house` does. `DESKD=1` turns on `deskd` under the existing `deskd`
   rules, with custody from `enterDeskCustody`, which for a peer cell also runs the marker
   check (Task 4). Add `func (c *Cell) houseMechanics() bool` (true for `house` and
   `peer`). Sort every house-kind site listed in Context into one of two classes, and
   list them in the PR body:
   - **Mechanics** (`up`, `down`, `desk`, `cadence`, `status`, `reset`, `reconcile`, comms,
     cursor, per-session verify roots, the session stamp, role leases): switch the site to the
     predicate.
   - **Custody** (`newHouse`, `checkHouse`, the house labels credential in `new.go`, `ghConfigRow`):
     leave the site house-only, and give `peer` its own arm in Tasks 2 and 3.

   A site that fits neither class stops the work and is reported.
2. **Scaffold: `cellctl new --kind peer`.** Write `cell.env` (`CELL_KIND=peer`, `CELL_ROOTS`,
   all five roles in `ROLES`, `DESKD=0`) and make these real directories at mode 0700, none of
   them a link: `home`, `home/.config`, `home/.config/assay` and `home/.config/gh`. Write a
   mode-0600 `roster.env` skeleton listing only the `CELL_ROOTS` repos, and a real
   `home/.gitconfig` (a regular file, not a link) whose `[credential]` section sets `helper =`
   to the empty value, which resets git's helper list. Never read, copy or link the operator's config
   home, gh config or gitconfig. The README lists the hand steps: fill `apps.env`, and put each
   role's key in under both names (`<slug>.pem` and `<role>-app.pem`) as regular 0600 files or
   as links that resolve inside the cell directory. The harness login stays the operator's, as
   in house. Refuse a target directory that already exists.
3. **Check: `cellctl check` on a peer cell.** Reuse house's mechanics rows (roots, desk verbs,
   cockpit, run directory, deskd n/a when `DESKD=0`). Add these custody rows, each a MISS with
   its own text:
   - The config home is a real directory, not a link, at mode 0700. Its resolved path is not
     `os.SameFile` with the operator's config home (`realConfigHome`) and is not inside it.
   - `roster.env` is present, mode 0600, and parses (`deskroster repos --scope scan`).
   - `apps.env` is present. For every role in `ROLES`, each key name the desk verbs read
     resolves, after `EvalSymlinks`, to a regular 0600 file inside the cell directory.
   - `home/.config/gh` is a real directory that is not the operator's. `home/.gitconfig` is a
     regular file, not a link, and sets the empty `credential.helper`. The composed window's
     effective git config, read outside any repository (`git config --list --show-origin` run
     with the composed environment), lists no file outside the cell and no non-empty
     `credential.helper`. Checking the file alone is not enough: the row reads what the window's
     git reads.
   - The window environment, composed by the same function the launch uses (Task 4) from the
     shell `check` runs in, holds none of `ASSAY_CONFIG_HOME` (other than the cell's),
     `CELLCTL_OPERATOR_CONFIG_HOME`, `CELLCTL_GH_AMBIENT`, `GH_TOKEN`, `GH_ENTERPRISE_TOKEN`,
     `GITHUB_TOKEN`, or any name matching `_(APP|APP_ID|PEM|TOKEN|INSTALL_ID(_[A-Z0-9_]+)?)$`
     other than the two keep-list names in Task 4. It also holds no inherited git, ssh or netrc
     variable from Task 4's list; the values Task 4 sets are the cell's. The row prints names
     only, never values. Shell variables that the composition strips are listed as stripped, not
     missed.
   - `CELLCTL_DESKWT` is not `0`, and `deskwt` is on the window's `PATH`, so role worktrees
     land under a sanctioned prefix.

   The custody rows are not only an on-demand report. Today `check` runs only from the `check`
   command (`cobra.go:582-590`). For a peer cell, `cellctl up` and `cellctl desk` run the same
   custody rows, from the same function, before they open any window, and refuse on any MISS.
   The refusal names the failing rows, and no window opens. A key or `.gitconfig` that someone
   swaps for a link after the scaffold is therefore caught at the next start, not only when an
   operator thinks to run `check`.
4. **Window environment and the fail-closed marker.** For a peer cell, both the claude and codex
   arms compose the window from the launching shell with every name in Task 3's list removed.
   Then they set `ASSAY_CONFIG_HOME=home/.config/assay` and
   `GH_CONFIG_DIR=home/.config/gh`, plus a new marker,
   `ASSAY_CELL_IDENTITY_HOME=home/.config/assay`. The shim template for a peer cell does
   not read the operator's gh login, so `CELLCTL_GH_AMBIENT` is never set. A `gh` child that has
   no role credential fails instead of acting as the operator.

   **The harness-login keep-list** has exactly two names, the only harness sign-in variables
   that match the strip pattern: `CLAUDE_CODE_OAUTH_TOKEN` and `ANTHROPIC_AUTH_TOKEN`. They pass
   through. The provider path already sets `ANTHROPIC_AUTH_TOKEN` itself after composition
   (`launch.go:354-360`). Harness keys that do not match the pattern, such as
   `ANTHROPIC_API_KEY`, `OPENAI_API_KEY` and `CODEX_API_KEY`, are not identity names here and
   are left as they are today. The keep-list never names a forge or App variable. No entry
   begins with `GH_`, `GITHUB_` or `GITLAB_`, and none ends in `_APP`, `_APP_ID`, `_PEM` or
   `_INSTALL_ID`. Adding a name to the list is a reviewed change.

   **Git, ssh and netrc.** The claude window runs under the operator's `HOME` so that the
   harness login works. The window environment is built from `os.Environ` (`launch.go:244`),
   and the shim swaps `HOME` only for desk verbs (`cellctlshim.go:32`). A raw `git` in the
   window would therefore read the operator's global and system git config, credential helpers,
   `.netrc` and ssh agent. On a stock macOS host, the system git config alone supplies the
   keychain credential helper, even with `HOME` and `XDG_CONFIG_HOME` pointed at an empty
   directory. So the composition also does the following.
   - It strips `SSH_AUTH_SOCK`, `SSH_AGENT_PID`, every name beginning `GIT_CONFIG` (`_GLOBAL`,
     `_SYSTEM`, `_NOSYSTEM`, `_COUNT`, `_KEY_<n>`, `_VALUE_<n>`, `_PARAMETERS`),
     `GIT_ASKPASS`, `SSH_ASKPASS`, `GIT_SSH`, `GIT_SSH_COMMAND`, `GIT_PROXY_COMMAND` and
     `NETRC`. `deskgit/exec.go:20-36` names these as execution and config-injection vectors.
   - It sets `GIT_CONFIG_GLOBAL=home/.gitconfig`, `GIT_CONFIG_NOSYSTEM=1`,
     `GIT_TERMINAL_PROMPT=0`, `NETRC=/dev/null`, and `GIT_SSH_COMMAND` to an ssh invocation
     that uses no agent and no default key, for example `ssh -F /dev/null -o IdentityAgent=none
     -o IdentitiesOnly=yes -o IdentityFile=/dev/null -o BatchMode=yes`. The implementer picks
     the exact flags, and the Verify row proves them. `deskwt/rolefetch.go:83-89` is the
     precedent for the git part. `GIT_CONFIG_GLOBAL` replaces both `~/.gitconfig` and
     `$XDG_CONFIG_HOME/git/config`. Repository and worktree config are still read, so a
     credential helper that `deskwt role-init` writes for the role keeps working.
   - It puts a `git` wrapper, written into the cell directory, first on the window's `PATH`.
     The wrapper runs the real git with `HOME` and `XDG_CONFIG_HOME` set to the cell home, so
     the `$HOME/.netrc` that git's HTTP layer can read comes from the cell.
   - It does not set `XDG_CONFIG_HOME` for the whole window. The cursor harness reads its config
     there (`cursorbundle/attribution.go:15-16`), and so does the writeguard shared-root sentinel
     (`writeguard/main.go:228-236`). The credential readers that would otherwise follow
     `XDG_CONFIG_HOME` are pinned directly: gh by `GH_CONFIG_DIR`, which wins over it
     (`homeresolve.go:281-287`), and git by `GIT_CONFIG_GLOBAL`.

   **What this boundary is.** The window still runs as the operator's OS user. Peer stops
   accidental use of the operator's credentials, and every desk verb fails closed. It is not
   isolation from a hostile process: a process that calls git by absolute path, reads the
   operator's files directly or talks to the keychain is out of reach here. That isolation
   comes from a per-role OS identity, which is desk-containers/40's scope. The PR body and
   docs/cellctl.md say so in those words.

   **The marker check.** In deskkit, add two functions. Both return an error and never exit.
   - `CheckCellIdentityHomeAt(configHome string) error` is the core. When the marker is unset
     it returns nil. When it is set, the marker's value must end in `home/.config/assay`; the
     directory above that `home` is the cell directory. The function resolves the marker, the
     cell directory and `configHome` with `filepath.EvalSymlinks`, then compares the resolved
     paths. It refuses unless the resolved `configHome` equals the resolved marker and the
     resolved marker lies inside the resolved cell directory. A marker that is itself a link
     to the cell's config home therefore passes, and one that links anywhere else refuses.
   - `CheckCellIdentityHome() error` is the verb form. It calls the core for
     `$HOME/.config/assay` and again for the head of the config search path, and refuses if
     either call refuses. Every resolver of the roster, `apps.env`, App keys and the token
     cache calls it before it reads anything. A verb turns the error into `deskkit.Refused`
     (exit 5, `exitcodes.go:51` and `:183`).

   A verb run by absolute path, which skips the shim and reads the operator's `HOME`, refuses.
   It does not mint as the operator. When the marker is unset, behaviour is unchanged.

   **Writeguard must not fail open.** The writeguard hook reads the roster (its callout path,
   `writeguard/main.go:20-22` and `:160-162`, and the config echo at `:72`). It runs under the
   harness's operator `HOME`, not through the shim. Its error path allows the call
   (`main.go:77-81`), and so does any exit other than a deny: the activation check returns
   exit 6 (`main.go:73-74`, `exitcodes.go:55`), which does not block. The hook blocks only with
   a JSON deny on exit 0, because `go run` does not pass exit 2 through (`main.go:43-47`). So a
   marker refusal inside writeguard would switch the guard off in every peer window. When the
   marker is set, writeguard calls `CheckCellIdentityHomeAt` with `ASSAY_CONFIG_HOME`, first,
   before the config echo and the activation check. On a pass it reads the roster from the
   resolved marker directory, not from `$HOME`. On a refusal it returns a deny decision on
   exit 0 for every call it evaluates, with a reason that begins `refused: cell identity
   home`. It never reaches the exit-6 activation path or the fail-open error path in that case.

   **The model-policy hook.** A cell with a model policy installs `cellctl model-policy hook`
   as a `PreModelSwitch` and `PreToolUse` hook (`policy_enforce.go:104-125`). It also runs under
   the harness's operator `HOME`. It reads the cell's `cell.env` and policy files, not the
   roster or any credential, and it already fails closed: every non-zero result is rewritten to
   the blocking exit 2 (`policy_enforce.go:44`, `:146-161`, `cobra.go:148-153`), and the
   installed command line ends `|| exit 2` (`policy_enforce.go:101-109`). For a peer cell the
   hook adds one step after it loads the cell: it calls `CheckCellIdentityHomeAt` with the
   loaded cell's `home/.config/assay`, and a refusal goes through `hookFail`, so it blocks with
   exit 2. A window whose marker names another cell's config home therefore cannot switch model
   or start an agent under this cell's policy.

   **deskd custody.** `enterDeskCustody` (`helper_custody.go:29-64`) sets `HOME` and
   `ASSAY_CONFIG_HOME` to the cell's paths in-process, then reloads the roster cache, before
   `deskdMintGitHub` reads the roster (`deskd.go:43`, `:90`). For a peer cell it must also set
   `ASSAY_CELL_IDENTITY_HOME` to the cell's config home with the others, then call
   `CheckCellIdentityHome()` after the reload and before it returns. On a refusal it restores
   the saved environment and dies, so no resolver runs and nothing is minted. The `deskd` child
   inherits the marker through `os.Environ()` (`deskd.go:63`, `:70`).
5. **Parity with house.** `up` opens every role in `ROLES`. `down`, `cadence`, `status`,
   `reset`, `reconcile` and `desk` behave as on a house cell. The verify-desk window gets
   per-session verify roots. `cellctl status` prints per-role cadence status. The
   `[dry-run]`/`[launch]` lines print `kind=peer` and `identity=cell (home/.config/assay)`.
6. **Kind change.** `cellctl set <cell> --kind peer` is allowed from `k8s` (any `DESKD`) and from
   `scrubbed` only when the cell already passes every custody row in Task 3 as it stands on
   disk. That means: the config home is a real directory holding `roster.env` and `apps.env`;
   no key, and no other entry in the config home, resolves into the operator's config home;
   `home/.gitconfig` is a regular file with the empty `credential.helper`, not a link; and
   `CELL_ROOTS` is in `cell.env` or given in the same call. The k8s scaffold does not meet
   this by default. It links the operator's `.gitconfig` into the cell (`new.go:150`), and its
   README tells the operator to add one `<role>-app.pem` link per role into the real config
   home (`new.go:246-247`). So a k8s cell refuses until those links are replaced by the cell's
   own files. The refusal runs the same custody function as `check`, names each failing row,
   and writes nothing. A scrubbed cell keeps its `ROLES` line; widening it is a separate `set`.
   From `house` the change is refused: its config home is
   the operator's, and converting it would mean copying the operator's credentials. The refusal
   says to scaffold a new peer cell. Changing from `peer` to `house` is also refused, so a
   cell's own keys are never replaced by a link. Nothing is written on a refusal. docs/cellctl.md
   line 79 changes from "changing it later means building a new cell directory" to name these
   two allowed changes. The doc's k8s `DESKD=0` row stops being the second-cell recommendation
   and points to `peer`.
7. **Docs and changelog.** docs/cellctl.md gets a `peer` row in the kind table, a scaffold
   section, the check rows, the window-environment rule and the marker, and the kind-change
   rule. Add a changelog fragment.

## Interface contract

- `CELL_KIND=peer` and the marker `ASSAY_CELL_IDENTITY_HOME`. No new flag and no new cell key
  (option 1). Under option 2 there is one cell key, `CELL_IDENTITY=cell|operator`, with
  `operator` as the default, and no new kind.
- `CheckCellIdentityHomeAt(configHome string) error` is the only code that compares a resolved
  config home with the marker. `CheckCellIdentityHome() error` is its verb form, applied to
  `$HOME/.config/assay` and the head of the config search path. Neither exits.
- Callers of `CheckCellIdentityHome()`: every roster, `apps.env`, App key and token-cache
  resolver in deskkit, and `enterDeskCustody` for a peer cell. Callers of
  `CheckCellIdentityHomeAt`: writeguard, with `ASSAY_CONFIG_HOME`, turning a refusal into a
  deny on exit 0; and the cellctl model-policy hook, with the loaded cell's config home,
  turning a refusal into exit 2. A new resolver or hook that reads cell state under the
  operator's `HOME` and calls neither is a review finding.
- The refusal text begins `refused: cell identity home` and names both paths. It never prints
  a value from the config home.

## Definition of Done

Every Verify row passes. A peer cell scaffolded on a host that also has a house cell starts all
five roles with `cellctl up`. Its desks mint as the cell's own Apps, and a desk verb run by
absolute path refuses. Raw git (credential helper or netrc) and an ssh probe in the window get
no operator credential. When the marker check fails, writeguard denies on exit 0, the
model-policy hook blocks with exit 2, and deskd mints nothing. `cellctl check` names any
identity variable the window would otherwise have inherited, and `up` and `desk` refuse a cell
that fails a custody row. The house, scrubbed, k8s and container tests pass unchanged.
docs/cellctl.md describes the kind, its check, its boundary and the kind change.

## Verify

All tests below are implementation deliverables (planned), not results claimed by this
authoring PR. Named tests must execute; zero matches or a skip fails independent
verification. The brief declares `sensitive-data: yes`, so every row is risk-bearing and
must fail on the implementation's base: rows 1 to 6, 8 and 10 to 14 name tests this change
adds, row 7 also greps an oracle line this change adds, and row 9 greps documentation and a
help line this change adds.


## Pre-mortem

- **A harness login rides an identity-shaped name.** Some harness sign-ins use a variable ending
  in `_TOKEN`. A blanket strip would sign the window out, and a blanket keep would let an App
  token through. The keep-list names exact variables, row 3 pins them, and the check row prints
  what was kept.
- **A verb run outside the window.** A process started with `env -i` loses the marker as well as
  the cell's `HOME`, and would then read the operator's config home. That is a deliberate scrub,
  and it is outside this brief. The roster gate still limits it to the operator's own repos.
- **The operator's git, ssh and netrc credentials.** The window keeps the operator's `HOME`
  for the harness login, so writing the cell's own `.gitconfig` is not enough on its own: git
  would still read the operator's global and system config, and ssh the operator's agent.
  Task 4 pins `GIT_CONFIG_GLOBAL` to the cell's file, sets `GIT_CONFIG_NOSYSTEM=1`, empties
  the credential helper list, strips the agent socket and the git and ssh override variables,
  and fronts git with a wrapper that uses the cell's `HOME`. Row 10 proves a raw
  `git credential fill` and an ssh probe in the composed window get no operator credential.
  What remains is a process that deliberately bypasses the window's environment, for example
  git by absolute path reading the operator's `.netrc`, or a direct keychain read. That is the
  same-OS-user limit stated in Task 4. Peer prevents accidental use, and every desk verb fails
  closed; hostile-process isolation is desk-containers/40's per-role OS identity. Desk pushes
  go through the role's minted credential as they do now.
- **A k8s cell carries links into the operator's config.** The k8s scaffold links the
  operator's `.gitconfig` and asks for key links into the real config home. Task 6 refuses the
  kind change until those are the cell's own files, and Task 3 makes `up` and `desk` re-run
  the custody rows at every start, so a link planted later stops the cell (rows 8 and 12).
- **The marker check switches writeguard off.** Writeguard runs under the operator's `HOME`
  and fails open on error. Task 4 has it read the cell's roster through the marker and deny on
  a refusal, and row 11 fails if the hook allows the call or exits without a decision.
- **The design-approval gate wants a design record.** If dispatch refuses a sensitive-data brief
  that has no approved design record, the human's answer to the decision above is recorded as
  `DR-desk-containers-41` before dispatch, and this brief gains `design: DR-desk-containers-41`.
- **deskd mints in-process, outside any window.** `cellctl deskd` runs from the operator's own
  shell, so no window composition protects it. Task 4 makes the marker check mandatory in
  `enterDeskCustody` for a peer cell, before `deskdMintGitHub` reads the roster, and row 14
  fails if deskd mints after a refusal.

## Evidence

Tree-Digest: sha256:bf8895b2f3ff282dc39bb2e63efc87d7607205f9231aee5934a3fe91a5944e61
Container-Image: sha256:06f160b2470ab383e8844c3ab6e4a3851e4970ed0d13319b74d1f351f1f2cc7e
Module-Cache: sha256:7f8fa9800956b328a3851321def73d53e5ec63663bf2209818288608b6dc2ed6
Verification-Attestation: medici-finance/assay#8387 run=3ff3bd4f246e6f8b14d77823bf7cc23d66e53e9baacceed568dc5e1151ebd25f source=4cb868b12420cb6d18dee2db664968848cb15439 brief=docs/streams/desk-containers/brief-41-peer-cell-kind-house-mechanics-own-identities.md model=claude-opus-5-5 tier=strong
Admission-Bracket: run=3ff3bd4f246e6f8b14d77823bf7cc23d66e53e9baacceed568dc5e1151ebd25f source=4cb868b12420cb6d18dee2db664968848cb15439 tree=sha256:bf8895b2f3ff282dc39bb2e63efc87d7607205f9231aee5934a3fe91a5944e61 witness=sha256:258657f4d82efdf7a75a69105b81b1939a71217490c22add8679892a1dc9f852 opened=2026-12-04T12:29:27Z closed=2026-12-04T12:38:53Z before=receipt after=check-verifier

### Non-implementer verifier run, 2026-12-04, merged main at 4cb868b12420

The witness block above is the closed container-netns admission bracket with the fail-first audit, kept byte for byte. `statusgen verifyrun --bracket-digest` on the witness file reported `verdict=match` (bracket line 21, header line 1, `span-lines=tree-digest:1,container-image:1,attestation:1`).

- **Delivery.** PR #8284, merge commit 6297f4e66eaa5ba0c8c82f7542cceee4a5eb6dc7. Its first parent e01f4b0d22099bea3a52b555a25c11c167b10d2c is the fail-first base. Commit 482bfd38e1 later restated row 6's Expect cell; the row 6 command is unchanged.
- **Environment.** Image verify-runner (digest above) with statusgen v1.0.97 and go1.27.4 linux/arm64 inside it, under `--network none --read-only` with all capabilities dropped, on a darwin-arm64 host. The module cache came from the open step and was mounted read-only with GOPROXY=off and GOTOOLCHAIN=local. The history pack from `--open-bracket --history-out` was mounted read-only for the base checkouts. KUBECONFIG=/dev/null. All 14 rows were selected with `--rows 1,2,3,4,5,6,7,8,9,10,11,12,13,14`.
- **Fail-first.** The brief declares `sensitive-data: yes`, so every row is risk-bearing. Every row is red at base e01f4b0d2209 (rc=1) and exits 0 at head 4cb868b12420, with `delivering=6297f4e66eaa` recorded in each Base cell. No row is non-discriminating.
- **Rows 1 to 3, 5 to 10 and 12 to 14** passed with exit 0. Each command's own grep checks for its named `--- PASS:` line, so a run that matched zero tests would have failed.
- **Rows 4 and 11** exited 0 at head, so each named test printed its `--- PASS:` line. The witness still marks them fail, because of how statusgen reads the Expect cell. It takes the required process exit from the first unquoted "exit N" in the cell. Row 4's Expect says "refuses (exit 5, ...)", which describes the refusal the test checks, and the parser read it as a required exit of 5. Row 11's Expect says "A deny printed on exit 6 ...", and the parser read a required exit of 6. Neither number is the exit of the row's command. The repair belongs in the brief's definition: quote those mentions as code spans (`exit 5` in row 4, both `exit 6` mentions in row 11), which the exit parse skips. The verifier did not change any command or Expect cell.
- **Attempt 1** was an earlier bracket on the same admission without fail-first (opened 2026-12-04T12:25:23Z, closed 2026-12-04T12:27:09Z, witness sha256:531fe214e4368ab24fba45c42ed0c991cb125a720c852f9c68a2914828b84f52, digest `verdict=match`). It gave the same row results: 12 pass, and rows 4 and 11 marked fail on the same Expect parse. This witness supersedes it.

The supplemental observations below get no acceptance credit and discharge no Verify row. They are the same 14 named tests run in the same container image, network off, after attempt 1 closed, with output kept so that each subtest and any SKIP line could be read.


**Risk-bearing values.** The brief's risk metadata has `sensitive-data: yes`, and it is not irreversible. Enumeration covered the non-test files of the delivery diff e01f4b0d2209..6297f4e66eaa that hold the custody rule: tools/desk/cmd/cellctl/peer.go, tools/desk/internal/deskkit/cellidentity.go, tools/desk/cmd/writeguard/cellidentity.go and the peer branch of tools/desk/cmd/cellctl/policy_enforce.go.

- **Enumerated.**
  - identity strip pattern = `_(APP|APP_ID|PEM|TOKEN|INSTALL_ID(_[A-Z0-9_]+)?)$` @ tools/desk/cmd/cellctl/peer.go:38
  - harness-login keep-list = {CLAUDE_CODE_OAUTH_TOKEN, ANTHROPIC_AUTH_TOKEN} @ tools/desk/cmd/cellctl/peer.go:35
  - identity names stripped by name = ASSAY_CONFIG_HOME, the operator-context key, CELLCTL_GH_AMBIENT, GH_TOKEN, GH_ENTERPRISE_TOKEN, GITHUB_TOKEN @ tools/desk/cmd/cellctl/peer.go:43-46
  - git, ssh and netrc names stripped = SSH_AUTH_SOCK, SSH_AGENT_PID, GIT_ASKPASS, SSH_ASKPASS, GIT_SSH, GIT_SSH_COMMAND, GIT_PROXY_COMMAND, NETRC, plus every GIT_CONFIG* name (peer.go:85) @ tools/desk/cmd/cellctl/peer.go:52-55
  - window git ssh command = "ssh -F /dev/null -o IdentityAgent=none -o IdentitiesOnly=yes -o IdentityFile=/dev/null -o BatchMode=yes" @ tools/desk/cmd/cellctl/peer.go:58
  - window values GIT_CONFIG_NOSYSTEM=1, GIT_TERMINAL_PROMPT=0, NETRC=/dev/null @ tools/desk/cmd/cellctl/peer.go:115-117
  - marker suffix = home/.config/assay @ tools/desk/internal/deskkit/cellidentity.go:33, checked at :79, with containment after EvalSymlinks at :86-104 and pathInside at :157-163
  - marker name = ASSAY_CELL_IDENTITY_HOME @ tools/desk/internal/deskkit/cellidentity.go:30, and refusal prefix = "refused: cell identity home" @ :36
  - config home mode 0700 @ tools/desk/cmd/cellctl/peer.go:233; roster.env, apps.env and role keys mode 0600 @ :262, :267, :270
  - refusal exits: desk verbs through RefusedWithCause (ExitRefused = 5, defined before this change) @ tools/desk/internal/deskkit/cellidentity.go:151; writeguard deny envelope on exit 0 @ tools/desk/cmd/writeguard/cellidentity.go:22 via main.go:67; model-policy hookFail (blocking hook status) @ tools/desk/cmd/cellctl/policy_enforce.go:196-198
- **Ranked.** Every entry can be undone by an edit and a release.
  - The strip pattern and keep-list rank first. A name the pattern misses, or a keep-list entry that names a forge credential, carries an operator credential into a peer window, which is the leak the brief exists to stop.
  - The marker suffix and containment check rank next. If they are loose, a desk verb reads the operator's config home while it believes it reads the cell's.
  - The git ssh command and git window values rank third. If one is wrong, raw git in the window can reach the operator's agent, keys, netrc or system config.
  - The file modes, the marker name, the refusal text and the exit codes rank last. They are labels or follow existing kinds (scrubbed uses the same 0700/0600 modes).
- **Derived.**
  - RISK-VALUE: DERIVED — identity strip pattern = `_(APP|APP_ID|PEM|TOKEN|INSTALL_ID(_[A-Z0-9_]+)?)$` @ tools/desk/cmd/cellctl/peer.go:38 — the brief's Context lists the variables that win over the config files: `<ROLE>_APP`, `<PREFIX>_APP_ID`, `<PREFIX>_INSTALL_ID`, `<PREFIX>_INSTALL_ID_<OWNER>`, `<PREFIX>_PEM`, `<PREFIX>_TOKEN`, the fixed `REVIEWER_*`/`VERIFIER_PEM` names and the GH_/GITHUB_ token names. The pattern's alternatives map one to one onto those suffixes, and the optional `_[A-Z0-9_]+` tail covers the per-owner install ids. The three GH/GITHUB names are also stripped by name at peer.go:43-46. All 8 fixed REVIEWER_/VERIFIER_ names that deskkit reads matched the pattern in a grep check. Task 4 of the brief states the same pattern.
  - RISK-VALUE: DERIVED — harness-login keep-list = {CLAUDE_CODE_OAUTH_TOKEN, ANTHROPIC_AUTH_TOKEN} @ tools/desk/cmd/cellctl/peer.go:35 — Task 4 of the brief names exactly these two as the only harness sign-in variables that match the strip pattern. Neither begins with GH_, GITHUB_ or GITLAB_, and neither ends in _APP, _APP_ID, _PEM or _INSTALL_ID, which is the brief's rule for the list. Row 3 (TestOwnIdentityWindowEnvironment) pins the list's shape.
  - RISK-VALUE: DERIVED — marker suffix = home/.config/assay @ tools/desk/internal/deskkit/cellidentity.go:33 — the brief's Context says a cell's config home is always home/.config/assay relative to the cell directory, and Task 5 requires the marker to end in that path. The check also resolves the marker, the cell directory and the config home with EvalSymlinks, and refuses unless the marker resolves inside the cell directory and the config home resolves to the marker (:86-104). That is the brief's rule that a marker linking to the operator's config home refuses even when the paths would agree. Probe S4's subtests cover both refusals.
  - RISK-VALUE: DERIVED — window git ssh command = "ssh -F /dev/null -o IdentityAgent=none -o IdentitiesOnly=yes -o IdentityFile=/dev/null -o BatchMode=yes" @ tools/desk/cmd/cellctl/peer.go:58 — Task 4 asks for an ssh invocation that uses no agent and no default key. `-F /dev/null` drops the user ssh config, `IdentityAgent=none` drops the agent, `IdentitiesOnly=yes` with `IdentityFile=/dev/null` offers no default key, and `BatchMode=yes` prevents a prompt. This matches the brief's own example. Row 10 (TestOwnIdentityRawGitNoOperatorCredential) checks the ssh agent and identity case.

**Attempts.** The verifier is claude-opus-5-5 (strong tier), admitted under Verification-Attestation medici-finance/assay#8387.

- **Attempt 1** (container bracket without fail-first, started 2026-12-04T12:25:11Z, finished 2026-12-04T12:27:09Z, rows_run 14): discarded (superseded). Attempt 2 reran every row with the fail-first audit.
- **Attempt 2** (the container bracket above with fail-first, started 2026-12-04T12:29:16Z, finished 2026-12-04T12:38:53Z, rows_run 14): uncredited (credit-unchecked). `statusgen verifyrun --bracket-digest --witness <file> --credit --source 4cb868b12420cb6d18dee2db664968848cb15439` printed `verdict=match` and then `credit=could-not-check: --credit needs a --witness file inside a git work tree`, because the witness file sits outside the verifier home.

Probes S4, S11 and S-all are supplemental observations. They are not acceptance attempts and carry no credit.

rows_passed=12 rows_total=14

**VERIFY: BLOCKED** — 12 of 14 rows pass at 4cb868b12420 in the network-off container bracket, and all 14 are red at base e01f4b0d2209. No acceptance obligation was observed to fail. Rows 4 and 11 exited 0 and their named tests passed, but the witness marks them fail because the Expect cells carry unquoted "exit 5" and "exit 6" text, which statusgen reads as the required exit. This is a definition defect, and it needs a reviewed Expect-cell repair (quote those mentions as code spans) and a fresh verifier run.
