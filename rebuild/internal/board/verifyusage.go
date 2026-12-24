package board

const verifyRunUsage = `statusgen verifyrun — execution witness for a brief's Verify rows

Usage:
  statusgen verifyrun --brief <path> [--dry-run] [--timeout <dur>] [--root <dir>] [--sandbox <mode>]
  statusgen verifyrun --brief <path> --fail-first [--base <rev>] [--delivering-commit <rev>] [--dry-run]
  statusgen verifyrun --brief <path> --rows <id>[,<id>...] [any run flags above or below]
  statusgen verifyrun --brief <path> --register-commit <40 hex> [any run flags above]
  statusgen verifyrun --check <path>
  statusgen verifyrun --open-bracket --root <home> --brief <path> --out <receipt>
  statusgen verifyrun --sandbox=container-netns --brief <path> --admission-receipt <receipt>
                      --container-image-digest sha256:<64 hex> --witness <file>
  statusgen verifyrun --close-bracket --root <home> --brief <path> --admission-receipt <receipt>
                      --witness <file>
  statusgen verifyrun --bracket-digest --witness <file> [--credit --source <40 hex> [--ci-workflow-token]]

Runs each Verify row's Command in a fresh subshell at the repo root and appends
one witness row per Verify row to the brief's ` + "`## Evidence`" + ` section:

  | # | Command | Result | Output | Date | Runner |
  | 1 | ` + "`go test ./...`" + ` | pass exit=0 | sha256:6f1a0b3c9d22 | 2026-08-13 | human:alex @ b988d175ab12 |

Flags:
  --brief <path>    brief file whose Verify table to run (or pass the path positionally,
                    after every flag: anything left after the brief is a usage
                    error and no row runs).
                    With --root, a relative path resolves against --root, never
                    the working directory; the bracket's steps resolve a
                    cross-repository tracking brief the same way. A
                    cross-repository host run reads the tracking brief its
                    admission names. With no --root, a verifier-admitted run
                    reads the brief its admission checked. A verifier-admitted
                    run refuses a spelling that does not open that brief
  --check           audit an existing witness table; runs nothing. It always audits
                    the whole Verify table (the last witness per row wins),
                    whatever --rows earlier runs used
  --dry-run         run the rows and print the witness table, but do not write it back
  --rows <ids>      run and record ONLY the named Verify rows: a comma-separated
                    list of IDs as the brief's # column carries them, spaces
                    around an ID ignored. They run in table order; the witness
                    table holds only them, under the standard (or fail-first)
                    header, so each keys by its # ID; every other row is
                    printed "row <id>: not selected" and is never run or
                    written. Refused as a usage error, running no row and
                    writing nothing (--dry-run too): an ID the table does not
                    carry (with --acceptance-record, one outside the protected
                    run set), an empty list or element, an ID named twice, an
                    ID two Verify rows share, a table with no # column, and
                    --rows with --check, --open-bracket, --close-bracket or
                    --bracket-digest. It composes with --dry-run, --fail-first
                    (the base run uses the same rows), --in-container (passed
                    to the inner run), --acceptance-record and
                    --sandbox=container-netns, whose receipt, image, witness,
                    tree and admission checks are unchanged
  --timeout <dur>   per-row wall-clock limit (default 10m); a row that times out is could-not-run
  --base-log <dir>  with --fail-first row execution only: retain base combined
                    stdout/stderr in a NEW private directory outside the admitted
                    and baseline-history homes. The absolute path must have no
                    traversal or symlink components. Files are exclusively
                    created 0600; Base cells bind full output digests and generated
                    filenames. Primary bytes are never printed. Skipped/no-run
                    rows have no log. A retention failure refuses the run.
  --root <dir>      repo root the commands run in (default: the git toplevel of the cwd);
                    a directory below its repository's toplevel is refused. A
                    cross-repository verifier run executes its rows only in the
                    admitted deliverable home (the default); any other --root,
                    and --in-container, is refused before a row runs
  --ci              CI context: EXPLICITLY-classed check (env-bound) rows are
                    SKIPPED (runner-executed, not selected here); legacy rows and
                    check:ci rows are unaffected. check:ci rows always run network-off.
  --acceptance-forge  explicitly permit fresh human-approval reads on the host.
  --source-acceptance  with --open-bracket and --acceptance-record, transport the exact
                    descriptor and table digest in the receipt. The planned Verify section
                    must equal the admitted source byte for byte. The network-off container
                    uses that source and the receipt. Close still needs the host record.
  --acceptance-record <file>  coordinate-only protected-table descriptor; same-repository
                    host execution or a closed container-netns transition bracket. One
                    Verification-Table line is a protected record: original
                    rows must equal their delivered definitions and run as
                    delivered; every delivered row the original table lacks
                    (derived from git at the coordinates, never from the file)
                    is witnessed author-added with no acceptance credit. That
                    line plus one legacy or an ordered chain of Acceptance-Transition
                    lines is a transition,
                    which needs --acceptance-forge on the host and executes the
                    canonical original-plus-approved obligation plan. A transition
                    may end with Evidence-Repair: commit=<sha> approval=<url> lines:
                    the driver's unedited comment sanctions an editorial
                    repair (Date/Runner split, added principal) that touched no
                    Verify row and no other cell; the byte-prefix check then
                    starts from the Evidence at that commit. Open and
                    close use the same record; the container executes the receipt's
                    exact planned table, requires --root and refuses
                    --acceptance-forge. It runs --fail-first for the complete
                    comparison of an approved transition (see --module-cache and
                    docs/protected-paths.md); cross-repository admission refuses it.
  --sandbox <mode>  the network-off sandbox (default unshare). unshare wraps each
                    check:ci row in ` + "`unshare --net --map-root-user`" + `.
                    container-netns is an EXPLICIT opt-in for a runner already
                    inside a container started with --network none, where the
                    engine's default seccomp profile denies that unshare: the
                    wrapper is skipped and the run first checks that loopback is
                    the only interface up — any other interface up refuses the
                    run (every row could-not-run). Each sandboxed row's Result
                    records sandbox=<mode>. Refused with --ci, under
                    GITHUB_ACTIONS=true, and with --in-container.
                    container-netns needs --admission-receipt and
                    --container-image-digest (whatever DESK_LOOP says), never
                    runs admission itself, and writes its witness to --witness.
  --open-bracket    host step before a container run: derive the Runner cell
                    on the host (runner, source, tree token, on-behalf-of;
                    could-not-attribute when there is no runner), run
                    deskdispatch --check-verifier, digest the home's tree, and
                    write the receipt (check JSON, tree, opened, runner,
                    runner_source, runner_tree, on_behalf_of) to --out, which
                    must name a new file outside the home.
  --history-out <file>  with --open-bracket, export complete admitted HEAD history
                    to a new Git object pack outside the home. Mount it read-only in
                    the container; no host config, hooks or credentials travel.
  --module-cache <dir>  with --open-bracket, run go mod download for each Go
                    module root the home lists in
                    images/verify-runner/go-module-roots.txt, bound to its
                    go.sum and the checksum database, into this new empty
                    directory outside the home (never the host's own module
                    cache), and record its digest in the receipt. Required
                    when the home lists module roots. A failed download is
                    could-not-check with no receipt; the image's baked cache
                    is never a fall-back. The step prints the container flags
                    the run needs: --network none, --read-only, the cache
                    mounted read-only at /go/pkg/mod, GOPROXY=off and
                    GOTOOLCHAIN=local. The container run checks the mount,
                    the environment and the digest before any row, and its
                    witness records Module-Cache: <digest> (#4683). With
                    --fail-first (and optional --base or
                    --delivering-commit, resolved as the container run
                    resolves them) the step also downloads the base commit's
                    module requirements into the same cache, from that
                    commit's go.mod and go.sum files, and records the base in
                    the receipt; a container --fail-first run refuses any
                    other base before a row runs (#8409). With
                    --acceptance-record the open step takes --fail-first only
                    for an approved transition, with --base and
                    --delivering-commit naming its delivery's first parent and
                    delivery as full commit ids; the container run then
                    compares the approved table at both and needs
                    --history-pack and --base-log (#9487).
  --roster-copy <file>  with --open-bracket, read the host roster through the
                    owner-checked loader and write only the keys statusgen
                    reads (trusted identities, repository set, product keys;
                    never a credential or any other key) to this new 0600 file
                    outside the home, and record its digest in the receipt.
                    The step prints the container flag that mounts the copy
                    read-only at /run/assay-roster/roster.env. Before any row
                    the container run checks the mount, the digest and that
                    the copy loads, then gives each row's fresh HOME the copy
                    as its config-home roster, so rows that run statusgen
                    --lint load it (#6904).
  --git-history <dir>  with --open-bracket on a linked worktree home, build a
                    new git directory outside the home from the admitted
                    source and the flip-corpus tags only (the objects
                    reachable from them, HEAD and origin/main at the source,
                    each tag under refs/tags/corpus/flipcorpus/ and no other
                    ref, an index of the source's tree; no host config,
                    hooks, remotes or credentials), and record its digest in
                    the receipt (#9263). The step prints the container flag that
                    mounts it read-only at the gitdir the home's .git file
                    names. Before any row the container run checks that
                    path, the read-only mount and the digest, so head rows
                    that read git history run in the container (#6998).
                    The open step also prints --user <uid>:<gid> on a
                    non-root POSIX host, so rows run as the host user. It always
                    prints --init, so the container's PID 1 reaps the processes
                    a row orphans.
  --history-pack <file>  with container-netns --fail-first, import that pack
                    into private scratch for baseline checkouts. Its source must
                    equal the admitted source. Head rows still run on --root.
                    A version 2 (cross-repository) receipt's brief stays in the
                    tracking tree it binds. See docs/container-baseline-history.md.
  --admission-receipt <file>  the --open-bracket receipt, read-only and outside the
                    home. The container run refuses before any row unless its
                    --root digests to the receipt's tree, the receipt admits
                    this brief and it names a runner, and refuses after the
                    rows if they changed that tree. Its rows' Runner cell is
                    the receipt's, never derived in the container. A version-2
                    (cross-repository) receipt also needs --root naming the
                    deliverable home and --brief naming the tracking brief
                    outside it, holding the bytes the receipt's BriefSHA256
                    names; its attestation line names both repositories. The
                    open step binds both trees on the host (the home clean at
                    the source, the tracking checkout clean at the tracking
                    source), records the tracking tree's digest and prints a
                    read-only mount for each; the container refuses unless
                    both are mounted read-only and the tracking tree the brief
                    sits in digests to the receipt's, and the close step binds
                    both again.
  --container-image-digest sha256:<64 hex>  the image the rows run in, named by
                    the host; recorded as Container-Image on the witness.
  --witness <file>  container-netns: a NEW file outside the home the witness
                    (table, Tree-Digest, Container-Image, attestation) is written
                    to. --close-bracket and --bracket-digest: that file.
  --kubernetes-observation <sha256:digest>
                    host close only: bind the observed Kubernetes execution to the witness.
  --close-bracket   host step after a container run: re-run the check, recompute
                    the home's tree digest, and append one Admission-Bracket line
                    to --witness only when the check re-admits the run the
                    witness names, the digest equals both the receipt's tree
                    and the witness's Tree-Digest, and the Runner cell it
                    re-derives on the host equals the receipt's and every row's
                    Runner cell exactly. It reads the run and tree
                    only from the span that ends at the append position and
                    refuses a span with more than one Tree-Digest,
                    Container-Image or attestation line. witness= is the digest
                    --bracket-digest checks: the span from the nearest witness
                    header above the line to the line before it.
  --bracket-digest  read-only, with --witness <file> only: print one line per
                    Admission-Bracket line, in file order:
                    bracket=L<n> header=L<n> witness=sha256:<64 hex>
                    recorded=<the bracket's witness=> verdict=<v>
                    span-lines=tree-digest:<n>,container-image:<n>,attestation:<n>
                    (none with no header), then ,tracking-tree-digest:<n>
                    when the span holds a version-2 attestation or a
                    Tracking-Tree-Digest line. A bracket's
                    span runs from the nearest witness table header above it to
                    the line before it; trailing whitespace is stripped, blank
                    lines dropped, lines joined with LF, and each Runner cell
                    (an escaped \| is never a cell delimiter) has the landing's
                    exact principal stamp removed (the parenthesised
                    on-behalf-of form naming a human subject, case-sensitive),
                    its whitespace runs collapsed and is trimmed, so the
                    landing stamp never changes it. A digest match is still a
                    mismatch unless the span holds exactly one Tree-Digest,
                    Container-Image and attestation line (both digests
                    sha256:<64 hex>), the bracket line is the close step's
                    form, its tree= equals that span's Tree-Digest, its run=
                    and source= equal that span's attestation and its opened=
                    is strictly before closed=; a version-2 span also holds
                    exactly one Tracking-Tree-Digest line (sha256:<64 hex>)
                    and a version-1 span none (the reason goes to stderr).
                    verdict is match, mismatch, no-table (no header above) or
                    shared (another bracket has the same
                    header; neither credits the rows). Exit 0 only when every
                    verdict is match and no sandbox=container-netns row lies
                    outside every bracket's span (those rows are named on
                    stderr); a file with no bracket is could-not-check.
                    A raw sha256sum of the landed bytes will not match.
                    verdict=match shows only that the bracket is consistent
                    with its span, not who wrote it: the digest is keyless,
                    computed from the file's own bytes. It is not credit on
                    its own: a row is credited only when the bracket line and
                    every span line were landed by the verifier's landing
                    step (per-line author-mail, pinned id), the span's whole
                    attestation line matches the verifier's attestation
                    record for that run (the dispatcher-authored record, all
                    five fields), and that attestation
                    names the brief that contains it and the source under
                    verification (rule 45). Without --credit this verb checks
                    none of those; --credit checks them.
  --credit          with --bracket-digest and --source: end each bracket's line
                    with credit=credited, credit=not-credited or
                    credit=could-not-check, the reason on stderr. credited
                    needs verdict=match and (a) every line from the header
                    through the bracket blamed, on HEAD, to the roster's bound
                    verifier by the commit author email's pinned numeric id
                    (a roster human or an uncommitted line is not-credited; a
                    login-only verifier entry or a shallow clone is
                    could-not-check), (b) the span's attestation line equal
                    to the line rendered from its record, read with deskread
                    (issue, trust, label-events): a closed, never-edited
                    issue in the brief's own repository, written by the
                    dispatcher, not the verifier, carrying the dispatcher's
                    model stamp; a version-2 (cross-repository) line also
                    needs its source-repo= in the configured repository set
                    (ASSAY_ALLOWED_REPOS), else it is not-credited, and
                    (c) the attestation's brief= equal to the --witness
                    file's repository path and its source= equal to
                    --source. A failed read is could-not-check. Exit 0 only
                    when every bracket is credited, 1 when any is not
                    (including any verdict other than match), else 2.
                    Commit authors are author-asserted, not authorization;
                    the record is the forge-attributed anchor.
  --source          the 40-hex source commit --credit binds the attestation to.
  --ci-workflow-token
                    with --credit: use deskread's explicit same-repository
                    CI workflow-token transport for attestation reads.
                    Requires a CI job and DESKREAD_CI_WORKFLOW_TOKEN.
  --in-container    run the rows inside the PINNED harness container instead of on
                    the host — the supported execution-witness runner on Windows,
                    where a native pipefail bash is unreliable (#1418). Reads the
                    image (digest-pinned, never latest) from the harness block of
                    plugins/assay/paired-versions.yaml and REFUSES fail-closed on an
                    unpinned/placeholder digest. Bind-mounts the checkout at /work,
                    maps --user to the host uid:gid (POSIX) so Evidence lands
                    host-owned, and passes ONLY --env-file through for credentials.
  --rule51          rule-51 lane (docs/brief-rules.md rule 51): for a row whose command
                    is exactly a repo-wide ` + "`statusgen [--root .] --lint`" + ` (or
                    ` + "`cd statusgen && go run . --root .. --lint`" + `; no --diff-base,
                    no other flag or shell text) and whose Expect is a clean exit,
                    when the offline run records it fail, an admitted host run also
                    runs this binary as ` + "`--root . --lint --acceptance-forge`" + ` under
                    the run's verifier read credential. The row's witness keeps its
                    authored command and offline result and gains a stamp in its
                    Result cell: ` + "`rule51=<state> forge-rc=<n> forge-out=sha256:<12>`" + `
                    ` + "`pin=<version> cred=verifier-run-read cred-digest=sha256:<12>`" + `
                    ` + "`stamp=sha256:<64>`" + `. --check and the closure gate credit the row
                    only when that stamp binds to the witness, the forge run exited 0
                    with LINT: PASS, the pin is a release tag and the tree is clean.
                    The pinned forge lint, like every admitted host row, receives the
                    validated statusgen keys from the host roster in its fresh HOME.
                    Missing or invalid configuration records could-not-run. A hand
                    citation is never credited. Not with --check, --in-container,
                    --sandbox container-netns or the bracket steps
  --fail-first      fail-first audit (verify-integrity/03): BEFORE the head run, check
                    the base out into a temporary worktree and run each
                    RISK-BEARING row there (brief-wide risk yes, or a
                    risk-bearing|live|mutating|end-to-end row tag). The witness
                    table gains a Base column, ` + "`base=<sha> red|green|absent|unproven · head=<sha>`" + `;
                    a risk-bearing row green at base and passing at head is
                    non-discriminating and folds the exit code to 1. The lint
                    refuses a new closure whose risk-bearing row has no such
                    current witness, is non-discriminating, or names a base that
                    is neither the merge-base nor the parent of the delivering
                    commit the witness records. Refused with --check and
                    --in-container.
  --base <rev>      the base for --fail-first (default: the exact merge-base of
                    HEAD and origin/main); it must name that merge-base, or,
                    beside --delivering-commit, that commit's parent. On a
                    cross-repository (version 2 receipt) run the base must be
                    the deliverable merge-base exactly, and the run is refused
                    before any row when it cannot be resolved or is HEAD itself
                    (post-merge, and always in the container). With no
                    resolvable merge-base any --base is refused
  --delivering-commit <rev>  with --fail-first, after the change has merged
                    (the merge-base then already holds it): the commit that
                    delivered the change, HEAD or an ancestor of HEAD. Its
                    first parent is the base, and the Base cell records
                    ` + "`· delivering=<sha>`" + `; the lint checks both again (#2721).
                    Both passes receive ASSAY_DELIVERY_SHA and
                    ASSAY_DELIVERY_BASE_SHA (its first parent) as full IDs.
                    Conflicting inherited values refuse the run before execution.
                    Refused on a cross-repository run, which does not bind it
  --register-commit <40 hex>  the trunk commit whose DECISIONS register a
                    ` + "`holds rule <DR-id>/<rule-id>`" + ` row is resolved against
                    (default: the tip of refs/remotes/origin/main). It must be on
                    that branch. Such a row's Command cell is the reference itself
                    and never runs: verifyrun runs only the rule's check, a Go test
                    ` + "`<pkg/path>:<TestName>`" + `, as ` + "`go test -json -count=1 -run ^<TestName>$`" + `
                    in the package's module, with no shell. A rule that cannot be
                    resolved, is lint-red, superseded, on a supersedes cycle or
                    edited in place on trunk is refused (could-not-run, nothing
                    ran); a ` + "`judged: prose`" + ` rule is could-not-run, needing the
                    verifier's judgement. The Result cell records register=,
                    rule=, check= or judged=prose, and statement=sha256:<12>.
                    Not with --check, --in-container, --sandbox container-netns or
                    the bracket steps; a container or cross-repository run records
                    every such row could-not-run
  --input-root <dir> admitted run only: the one directory a row's declared path
                    inputs (Env ` + "`host:<name>:ASSAY_INPUT_<NAME>=dir|map`" + `) must
                    resolve inside. It must exist, must not be the filesystem
                    root and must not be or contain a home directory (HOME or the
                    account's user-database home). Without it every declared path
                    input is refused and its row is could-not-run. Both forms of
                    the root read as <input-root> in row output and the origin
                    record. A root below a home directory is accepted (choose
                    one that holds nothing sensitive); a home a root or value
                    holds below it only through another mount (a bind mount)
                    is not found; and each value is checked when its row is
                    admitted, not again when the row reads it. Outside an
                    admitted run the flag is noted and
                    checks nothing (statusgen/50)
  --env-file <path> role env-file forwarded to the container as --env-file (the
                    PATH only; its contents are never read or logged). Defaults to
                    the ASSAY_VERIFY_ENV_FILE environment variable. Omit for offline.

Result is three-state. could-not-run (command not found, unsubstituted
placeholder, timeout, or a verdict that could not be derived) is NEVER pass: a
check that could not look does not report green.

Exit codes:
  0  every Verify row has a witness that matches the row and passed
  1  at least one row failed
  2  at least one row could not run, has no witness, or carries a witness whose
     command no longer matches the Verify row (also: usage errors)

Runner attribution is DERIVED from the executing identity — GITHUB_ACTOR under
GitHub Actions, otherwise the repo's git identity. There is deliberately no flag
for it: a witness you can caption is a witness you can forge. When no identity
can be derived, verifyrun refuses to write a witness at all (exit 2). A
container-netns run takes the runner the host derived at --open-bracket from
its receipt, and --close-bracket re-derives it on the host.
`
