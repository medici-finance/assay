package main

const usage = `scanloop — the intake desk's drain consumer of the deterministic drain engine.

USAGE:
  scanloop plan --root <repo> [--scan-target <owner/name>] [--inbound <file|->] [--state-dir <dir>]
                [--monitor <path>] [--coalesce-window 20m]
                [--scan-pr <N> --scan-branch <b> --scan-pr-created <ts> --scan-pr-state draft|ready]
                [--now <RFC3339>]
  scanloop run  --root <repo> [--worktree-base <abs dir>] [--offline --inbound <file|->]
                [--dry-run] [everything 'plan' takes]
  scanloop land --item <owner/repo#N> --exit <exit> --artifact <ref> --tier any|strong
                [--opened <RFC3339>] [--detail rejected|watching] [--kind <reason>]
                [--dispatch-ref <ref>] [--handoff <intake-handoff-v1 JSON> --handoff-reader <version>]
                (--exit bug|placeholder is refused without --handoff and --handoff-reader)
  scanloop --version

'plan' is READ-ONLY. It prints the inbound queue — surface, item, lane, age, claim state — the
monitor's arming coverage, the trust gate's three-state tally, the coalesce decision, and the
surfaces this drain does not read. It spawns nothing and writes nothing, and it deliberately does
NOT run the poller: a poll ADVANCES the per-repo baselines and would consume the events it reports.
Pass the standing window's captured poll with --inbound.

'run' is the drain. It arms the poller if it is not armed (arming and draining are the same act:
the seeding pass reports no inbound rather than replaying the backlog), applies the trust gate
BEFORE anything is queued, executes the dispatch lanes and records exactly ONE tracked exit per
item. --offline takes the pass's events from --inbound and opens no network read at all.

Every exit 'run' lands also appends one intake-exit-v1 record (decided_by: mechanical) to
<state dir>/intake-exits.jsonl, after the audit 'land' line. --dry-run writes neither. A record that
is refused or cannot be written never costs an audit line or another batch member's exit: the pass
lands and audits every member, then exits 5 or 6 naming each record not written.

'land' records a JUDGMENT exit: run it after routing a parked item, with the 'record it:' command
the EMITTED report prints. It refuses (exit 5), before anything is written, an exit outside the five
(unrouted included), an artifact that is not a typed ref (<stream>/<NN>, owner/repo#N, #N, F-<slug>,
scan-pr:owner/repo), a tier other than any or strong, a --kind outside the classifier's reasons, a
--dispatch-ref or --opened that does not parse, and a $DESK_LOOP the session did not declare or that
is not a canonical desk loop name. The record file holds one exit per inbound EVENT (item, compared
without regard to case, plus --opened): a DIFFERENT exit for the same event is refused and the first
stands; the same exit again is a no-op (exit 0). It writes the audit 'land' line, then the record
(decided_by: judgment). Schema: spec/intake-exit-v1.md.

--dry-run prints every lane step without running it, and it does not advance the poller's per-repo
baselines. A live dry-run polls a THROWAWAY COPY of the state dir, so the preview starts from the
real baselines and reports the real delta, and the copy is removed when the pass ends. If the copy
cannot be made (an unreadable entry, a symlinked baseline, no temp dir), the pass is refused with
exit 5 before anything is polled. It never falls back to the real dir. With --offline --inbound
there is no poll at all, so there is nothing to copy.

  the five tracked exits   placeholder · bug · finding · needs-decision · rejected-watching
                           An item that lands with none of them, or with two, is a refusal.
  the trust gate           Inbound not authored by a configured trusted identity is ignored unless
                           the blessing authority has commented on it. Quarantined items stay
                           VISIBLE and counted; they are never routed.
  the coalesce window      An open scan PR younger than the window absorbs the batch; at or past it
                           the PR stays sealed at a stable head and a fresh one is cut. An age that
                           cannot be read never coalesces.
  the open scan PR         'run' READS it from the scan target: the youngest open draft scan PR by
                           this App, whichever session opened it. --scan-pr names it instead and
                           skips the read; --offline reads nothing, so only --scan-pr coalesces. An
                           open-PR list that cannot be read refuses the scan dispatch (exit 6) rather
                           than cutting a possible duplicate. 'plan' does not read the forge.
  the flip boundary        A scan PR that has been flipped ready-for-human (--scan-pr-state ready) is
                           push-quiet: a post-flip push re-signals the review loop, so a new batch
                           opens the NEXT scan PR regardless of the window. A draft/ready state that
                           cannot be read never coalesces either.
  body regeneration        The scan PR's title and body are REGENERATED — re-derived from the
                           branch's own diff — on EVERY push, never carried over, never hand-edited.
  the judgment half        Which exit an item takes, and the ownership routing test, are EMITTED for
                           a model tier. This drain never computes them.
  one scan per pass        The scan is WHOLE-SCOPE: one run derives the delta for every issue in the
                           scan scope. Every mechanical item a pass admits therefore shares ONE scan
                           dispatch against one branch and one PR — and each inbound item still
                           leaves by its own tracked exit.
  the scan target          The ONE repo the delta is committed to and the PR opened against, resolved
                           from --scan-target or the --root checkout's origin. An issue on a repo in
                           the READ scope but outside the write boundary is ordinary work: its
                           placeholder lands here under a repo-stemmed name.
  blind never exits 0      A degraded repo, a suppressed burst, an unarmed poller, or a trust read
                           that could not be taken all make the pass unverifiable.
  the poller               'run' arms the deskmonitor verb ('deskmonitor inbound') from PATH. A
                           missing verb is unverifiable, never an empty queue. --monitor <path.sh>
                           or ASSAY_INBOUND_MONITOR arms the bash oracle inbound-monitor.sh instead
                           (parity mode), through a bash resolved from PATH.
  the replay bound         INTAKE_REPLAY_CAP, when a positive integer, sets how many RETAINED events per
                           repo one pass presents; otherwise INBOUND_MONITOR_BURST_CAP, then 25. A
                           value above the burst bound enlarges the judged batch per pass without
                           changing what the poller admits for a fresh delta.

Stop flags are honoured on every cycle boundary, precedence DISABLED > STOP > STOP.intake-desk.

Exit: 0 ok · 3 disabled · 5 refused · 6 unverifiable · 7 author==runner.`

// unread are the surfaces plan admits to not reading.
const unread = `
INBOUND SURFACES THIS DRAIN DOES NOT READ (7) — stated every run, never inferred from silence:
  - pull requests and their reviews
      => this drain's inbound surface is ISSUES and their comments. A PR arriving on a watched repo is another loop's queue, and this one neither sees nor counts it
  - the intake register's raw entries (ideas filed as text, not as issues)
      => the register lane is worked by hand today; its untriaged count and its age threshold are reported by the board tool, not by this drain, so an aged register entry is invisible here
  - items suppressed by the poller's burst cap
      => a mass update collapses to one burst line with no per-item keys, so those items cannot be queued this pass. The pass reports itself BLIND rather than reporting the remainder as the whole
  - repos whose poll DEGRADED this cycle
      => their baselines were retained, so nothing is lost — but this pass cannot speak for them, and says so instead of returning a partial queue as the queue
  - the quarantined lane's contents
      => items from untrusted authors with no standing blessing are listed and counted and never routed. That is the trust gate working, not a gap — but it does mean the queue length is not the inbound length
  - the register write itself (the finding and rejected/watching exits)
      => those two exits are recorded in this drain's ledger but produced by the model tier's own register edit, not by a lane here. The ledger proves the item left; it does not prove the register file was written
  - cross-machine dispatch state
      => the claims dir this drain consults is machine-local. It serialises dispatchers sharing a machine and says nothing about a desk running elsewhere`
