package main

const usage = `verifyloop — verify-desk reference consumer of the drain engine.

USAGE:
  verifyloop plan    [--root <repo>] [--sha <targetSHA>] [--runner <id>] [--no-forge]
                     [--json] [--base-queue]
  verifyloop verdict --root <repo> [--dry-run] [--window 5m] [--runner <id>] [--pem <path>]
                     [--unsigned-out <file>]
  verifyloop --dry-run [--root <repo>]        # shorthand for 'verdict --dry-run'
  verifyloop --version

'plan' prints the deterministic scheduler output: the Awaiting queue, each item's tier, and
the exact dispatch instruction (or the human-route note). It spawns nothing and writes nothing.
The item keys it prints (<stream>/<NN>) resolve to their file, frontmatter and board row with
'statusgen brief <key>'.

'plan' is MULTI-ROOT when DESK_ROOTS is set and no --root is given: it iterates every
configured stream root (the same <owner>/<repo>=<path> map deskboard reads), runs the envelope
preflight PER ROOT (a red or unreadable sibling is reported and skipped, never a whole-pass
abort; the exit is then 6 because the plan is not the whole queue), and names the root on every
item (<owner>/<repo>:<stream>/<NN>, plus root=<path> on the DISPATCH header). An explicit --root
narrows to that one root; with DESK_ROOTS unset the plan is the single --root read (default .).

'plan' is built as ONE plan value and rendered from it. --json prints that value as a single
JSON document on stdout and nothing else (the text lines, and any note about what the plan could
not cover, never reach stdout in that mode; gaps go to stderr). The document names every root with
an explicit state (healthy, skipped on a red preflight, unreadable), every item with its kind,
disposition, tier, reason and authority (flip, evidence-only or none), the counts, and whether the
plan is complete. A skipped or unreadable root is a named gap and exit 6, never a zero; under
--base-queue a healthy root whose canonical queue is partial or unsupported is likewise a named
gap and exit 6 (complete=false never exits 0).

'plan --base-queue' composes statusgen's CANONICAL queue classification (the queueClass fields on
'statusgen --gate-scores' rows, read with STATUSGEN_BIN or statusgen on PATH) under verifyloop's own
overlays. PRECEDENCE: the overlays decide first (could-not-check, blocked-until, human gate or
risk, stuck-flip, wake receipt, in-repair, online lane) and a held item stays held; the canonical
class is applied last and can only DEMOTE an item the overlays would dispatch. A DISPATCH item must
be judgment-dispatch, else it is held as queue-held (runnable-offline, continuation, human-action,
paused, parked) with the class, owner and next act on its line; an unreadable class, a row the
canonical queue does not have, or a statusgen that predates the contract is could-not-check, never
dispatch. A DISPATCH-FOR-EVIDENCE item stays Evidence-only: human-action and judgment-dispatch keep
it, the other classes demote it, and it never gains flip authority. Without --base-queue the plan
is exactly the overlay plan.

Under --base-queue, the JSON also includes candidateObservation for the pure
internal/verifyflow.PlanCandidates API. It binds the observed rows, overlays, exact subject
revisions (--sha or the item's source snapshot, else in multi-root mode its root's merged-main
snapshot) and root/source coverage. Policy owner/revision, time cutoff and capacity
are explicit planner inputs, never read from ambient state. An explicit --root is a scoped
observation, not proof that all roots are idle. Evidence-repair discovery remains unknown
until the repair-discovery owner supplies that lane; empty Awaiting alone never establishes desk idle.

LANDING CAPACITY is not a plan input and the plan never sizes a pool. Each DISPATCH item still
has to land its Evidence through deskevidence's own write budget (two writes per item: the row
and the outcome record). Before widening verify-desk on a deep plan, read
'deskroster capacity --role verify-desk --repo <owner/name> --depth <dispatch count>': it reads
that enforced meter (never a copied cap), reserves the in-flight items, and says COULD-NOT-CHECK
rather than spare capacity when the meter is unreadable.

'plan' FAILS SAFE on risk: any brief with gate:human OR any risk answer yes (irreversible
first) is bucketed under awaiting-human / ROUTE-HUMAN, never DISPATCH. A model MAY gather
Evidence for such a brief — its member line says 'Evidence-only (never flip-eligible)' — but
never flips it; the human's merge of the checkpoint PR is the flip. When such a brief's Evidence
is still EMPTY (and nothing else withholds an offline run) it is emitted as a second dispatchable
class, DISPATCH-FOR-EVIDENCE, after the DISPATCH set: Evidence rows + the outcome sidecar row
only, flip never. A human-gated brief whose Evidence is already gathered stays awaiting-human,
except that a complete explicit-recheck-with-reason receipt for this repository whose verifier
names the bound verifier App, while it is the brief's latest outcome record, dispatches it again
for Evidence only (the reason reads '<gate or risk>; recheck: <reason>'). No other receipt,
verifier or wake moves it, and it never gains flip authority (docs/verify-wake.md).

'plan' HOLDS a verify-fail/blocked brief until its blocker moves (docs/verify-wake.md): a
complete receipt whose declared inputs are unchanged and whose blocker issue reads open is a
WAIT line naming the ref and the next actor, never a DISPATCH. Changed inputs, a closed blocker
or a newer explicit-recheck receipt wake it; an unreadable input or blocker read is
could-not-check, never "unchanged" or "closed". The blocker is read through the forge as the
verifier App, only in a repository inside the configured set (one outside it is could-not-check,
never read), and each repository is named on stderr before its first read. A bare #N resolves
in the record's repo, else the root's origin repository. Current-source Evidence in an open,
trusted verifier PR appears as awaiting-merge #N. Its exact attestation and existing wake
contract govern freshness; pending Evidence grants no lifecycle authority. --no-forge reads
neither blockers nor pending Evidence, so the queue is could-not-check. The last line is
'verify-desk plan: wait=<n> dispatchable=<n> could-not-check=<n>'.

'verdict' is the DETERMINISTIC runner: it runs each brief's check/check:ci Verify rows locally
(exit code = verdict), batches results over the flush window into ONE signed verdict-v1
payload, and prints the would-be verifier-App issue body. --dry-run composes + signs + prints
without filing (the CI-testable surface). A missing verifier PEM is a loud envelope error and
nothing is signed. Filing the issue is the autonomous cutover — gate: human, BLOCKED-ON-HUMAN.

'verdict --unsigned-out <file>' is the keyless half of a split run, for rows that execute in a
fence (a sealed container) that holds no key: it runs the same rows, composes ONE canonical
verdict-v1 payload over all of them, writes it to <file> (which must not exist) UNSIGNED and
prints one line carrying its sha256 and nothing else to bind to. This mode resolves, opens and
reads no key: not --pem (refused with this flag, as are --dry-run and --window), not
VERIFIER_PEM, not any config-home verifier-app.pem. It never prints a fenced verdict body. Any
non-zero exit leaves no file of its own and prints no digest; an empty queue writes no file.
The signature happens afterwards on the key-holding host, under this host contract:
  H1  Before starting the fence, the host writes its own dispatch record outside the fence:
      repo, head sha and dispatch time (whole seconds, RFC3339, no fraction). It runs the
      composer with explicit --repo and --sha from that record.
  H2  It signs only after the composer exited 0 with exactly one sha256=<64 lowercase hex>
      value on stdout, and only once the fence has fully exited with no row process left
      alive; it adds that fence exit time (whole seconds) to its dispatch record. Any other
      exit, no sha256= value or more than one means do not sign, whatever file is present.
  H3  It signs with deskverdict sign --payload <file> --expect-sha256 <digest from H2>
      --expect-repo <repo> --expect-head <sha> --not-before <dispatch time>
      --not-after <fence exit time>, every value but the digest taken from its own dispatch
      record and never from anything the fence printed or wrote; it passes all five flags and
      stops on any non-zero exit.
  H4  It takes the signed body from sign's stdout, never from a .out file in a directory the
      fence could write.
  H5  It signs only a payload in a directory owned by the signing user that the composing uid
      cannot write (every directory above it equally out of reach), and the composing uid is
      not the signing user. After the fence has fully exited it moves the payload entry there
      by rename, never by copy; if the rename fails it does not sign. On unix the signer checks
      the immediate parent; on other platforms this contract is the only control.
  H6  The fence's composer needs a roster and no key. Like every desk binary it runs the
      activation check before it dispatches any subcommand, so in a checkout with no usable
      roster it exits 6 ('could-not-check: assay/desk-tools inactive — assay.roster.trust
      unset or malformed'), writes no payload and prints no digest, which H2 reads as do not
      sign. The roster is read from $HOME/.config/assay/roster.env only (ASSAY_CONFIG_HOME does
      not move it): the host gives the composing uid a HOME of its own inside the fence whose
      .config/assay directory holds a copy of the roster and nothing else (ASSAY_BLESS_LOGIN and
      ASSAY_TRUSTED_LOGINS suffice), the file mode 0600, the file and its directory both owned
      by that uid and neither writable by group or other. That directory is also a place the verifier key is looked
      up, so the host never mounts its own config home, never lets verifier-app.pem exist in
      this HOME or in ASSAY_CONFIG_HOME, and leaves VERIFIER_PEM unset in the fence. On an
      activation exit 6 it fixes the fence's HOME; it does not mount the host's config home.
      Running the composer from outside any checkout skips the check, but this contract does
      not rely on that.
Within the dispatched scope a hostile row can still invent results. The binding is checked only
when the host signs: the host refuses a payload whose digest, repo, head or ts does not match its
own record. It does not limit what the entries claim, and nothing after signing checks head or ts
again (statusgen's transcriber checks only the repo), so a forged entry in a signed payload is
consumed for any brief it names in that repo.

Exit: 0 ok · 3 disabled · 5 refused · 6 unverifiable · 7 author==runner.`
