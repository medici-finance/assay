package main

import (
	"fmt"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// toolName is the fixed audit/rate-limit key for this binary. Using a constant (rather
// than os.Args[0]) keeps AllowWrite's per-tool counting and every audit line aligned to
// the same key regardless of how the binary was invoked.
const toolName = "deskpost"

// postOpts are the cross-verb modifiers every mutating verb accepts. Both are OFF by
// default: the tool's behaviour with no flags is byte-identical to before.
//
//   - dryRun  — run every check, stop immediately before the one mutating call, exit 0,
//     audit `dryrun` (#355). It is a REHEARSAL, never a waiver: no check is
//     skipped, softened, or reordered, and there is no flag that posts an unvalidated
//     body. The verb is the same code path up to the write.
//   - wait    — how long a rate-limit refusal (exit 4) may be waited out in-tool instead
//     of being handed to the caller, who has historically handed it to a raw `gh`
//     command with no --head pin (#197). Zero = the old behaviour: refuse
//     immediately.
type postOpts struct {
	dryRun bool
	wait   time.Duration
	// explain prints a scan-explain line (rule id + line number, never the span) when a
	// secret-scan refusal carries a ScanFinding. Off by default, so default output is
	// byte-identical to before --explain existed.
	explain bool
}

// writeResult is what a verb's plan returns: the outcome to audit and the exit status.
// err is nil for ok/noop and a *deskkit.DeskError otherwise (its code drives the exit).
type writeResult struct {
	verb    string // discriminated verb for idempotency + audit ("review:security:approve", "comment:<digest>", "ready")
	repo    string
	pr      int
	head    string // "" until known (early refusals)
	bodyDig string // review/comment only
	result  string // deskkit.Result* value
	detail  string
	err     error
	// code is the exit code finishAudit gave the attempt; land sets it.
	code int
	// after is work the outcome does not depend on (the advisory labels). It runs once the row
	// is written and the audit lock is free, so no other writer waits for it.
	after func()
}

// --- writeResult constructors ---

func refused(verb, repo string, pr int, head, detail string) writeResult {
	return writeResult{verb: verb, repo: repo, pr: pr, head: head, result: deskkit.ResultRefused, detail: detail, err: deskkit.Refused("refused: " + detail)}
}

func unverifiable(verb, repo string, pr int, head, detail string, cause error) writeResult {
	return writeResult{verb: verb, repo: repo, pr: pr, head: head, result: deskkit.ResultUnverifiable, detail: detail, err: deskkit.Unverifiable(detail, cause)}
}

// unverifiableNoWrite is unverifiable's PRE-WRITE sibling (#448): the check
// ran and could not positively verify a precondition — same exit code (6), same fail-
// closed refusal — but no outward write was ever attempted, because the failure is a
// local determination made from data already read (a CI rollup that is pending, or an
// empty rollup on a CI-required repo, or a diff whose read came back short). Audited as
// deskkit.ResultUnwritten so it does not charge the outward-write budget the way
// deskkit.ResultUnverifiable does. Contrast unverifiable, reserved for a write that WAS
// sent with an outcome that could not be confirmed.
func unverifiableNoWrite(verb, repo string, pr int, head, detail string, cause error) writeResult {
	return writeResult{verb: verb, repo: repo, pr: pr, head: head, result: deskkit.ResultUnwritten, detail: detail, err: deskkit.Unverifiable(detail, cause)}
}

func noop(verb, repo string, pr int, head, detail string) writeResult {
	return writeResult{verb: verb, repo: repo, pr: pr, head: head, result: deskkit.ResultNoop, detail: detail}
}

// dryRun is the --dry-run terminus: every check passed and the verb STOPPED immediately
// before its one mutating call. Exit 0, audited `dryrun` — a class NEITHER meter counts
// (deskkit/ratelimit.go: chargesBudget and breakerIgnores both exclude it), so rehearsing
// a body costs nothing. Distinct from noop, which means "the write was already done".
//
// #355: today the only way to discover that a body will be refused is to
// spend a charged attempt, one offender at a time — the reported ratchet was 49 → 37 → 33
// chars across three charged attempts on ONE body. That pressure is what produced the
// issue's worst outcome: a reviewer obfuscated the PR's own head SHA to get past the
// scanner. Free rehearsal removes the pressure without touching a single check.
func dryRun(verb, repo string, pr int, head, detail string) writeResult {
	return writeResult{verb: verb, repo: repo, pr: pr, head: head, result: deskkit.ResultDryRun, detail: detail}
}

func done(verb, repo string, pr int, head, bodyDig, detail string) writeResult {
	return writeResult{verb: verb, repo: repo, pr: pr, head: head, bodyDig: bodyDig, result: deskkit.ResultOK, detail: detail}
}

// deskDir delegates to the exported canonical resolver deskkit.StateDir() — the state
// directory (~/.config/assay) where the outward-write flock file is placed. Tests redirect
// it (and deskkit's audit log) by setting $HOME.
func deskDir() (string, error) {
	return deskkit.StateDir()
}

// auditLock is the flock held across LoadEntries→last reads→remote write→audit-append,
// so two parallel desk sessions cannot double-post or double-count. A lock held >60s is
// treated as stale → Unverifiable (exit 6).
type auditLock struct{ l *deskkit.AuditLock }

// lockWait is how long acquireAuditLock waits for a contended lock before refusing. A package
// var only so a test can shorten it; production is 60s and has no flag or env override.
var lockWait = deskkit.AuditLockWait

// lockQueued, when a test sets it, is told that the lock was busy and this run now waits for it.
// Production leaves it nil.
var lockQueued func()

// acquireAuditLock also reports whether the lock was busy at first: another process then held it
// while this one was on its way here.
func acquireAuditLock() (l *auditLock, queued bool, err error) {
	dir, err := deskDir()
	if err != nil {
		return nil, false, deskkit.Unverifiable("cannot resolve desk-tools dir (HOME missing?)", err)
	}
	// The one choke point for the audit lock: it records the holder's pid and start beside the lock,
	// and a lock still busy after the wait names the lock file, that holder and the clearing action.
	if held, ok := deskkit.TryAcquireAuditLock(dir); ok {
		return &auditLock{l: held}, false, nil
	}
	if lockQueued != nil {
		lockQueued()
	}
	held, err := deskkit.AcquireAuditLock(dir, lockWait)
	if err != nil {
		return nil, true, err
	}
	return &auditLock{l: held}, true, nil
}

func (l *auditLock) release() { l.l.Release() }

// runOutward is the single orchestration path for every mutating verb (review/comment/
// ready). Guard() has already run in main. One attempt is:
//
//	no lock:   prepare — the body's checks on reads issued side by side; nothing is written
//	audit lock: LoadEntries → AllowWrite → body(checks + last reads + remote write) → audit append
//
// WHY THE LOCK IS NOT HELD WHILE PREPARING. It used to cover every forge call, so commands on one
// host ran one behind the other and, past about eleven at once, gave up on the lock with exit 6.
// Nothing preparation reads is protected by the lock: it guards the ledger, the budget and the
// order of this host's writes. So the slow reads happen first, and the part that needs the lock
// stays one critical section: the ledger read, the budget and duplicate checks, the last reads,
// the remote write and the audit append.
//
// WHAT KEEPS THAT SAFE. The body runs again under the lock, on the ledger as it stands there, so
// a duplicate another session posted meanwhile is seen. A run that had to queue for the lock, or
// that finds a new ledger row for its target, trusts nothing it read before, whether it was about
// to write or to refuse: it makes every forge read again under the lock and decides on those, and
// it reads a GitLab token from its file again (attempt.refresh).
// Every run, queued or not, then makes its last reads under the lock, after all its other reads
// have answered: a change that moved while those were on their way is seen.
//
// THE GATE COMES BEFORE THE WRITE. `repo` and `pr` are the budget SCOPE, and they are passed in
// rather than read back out of the body's result on purpose (#439 review). Both are known from
// argv before any network call. An earlier draft ran the body BEFORE the gate to harvest the
// scope from its result, and the body is the closure that performs the outward write: with the
// budget spent, that ordering POSTED the comment and then refused, and because
// ResultRateLimited does not charge the budget (deskkit chargesBudget), the write that landed was
// invisible to the meter that exists to count it. Preparation does run before the gate that
// counts, and it can: it stops at the first write (attempt.preparing). It is skipped when the
// gate already refuses, so a run out of budget makes no request at all.
//
// Every exit path writes exactly one audit line — including refusals, which is what lets the
// gates see a loop at all — and a budget refusal is reported ahead of anything preparation found,
// as it always was.
//
// WHICH gate a refusal feeds changed in #209 and the distinction is
// load-bearing: a refusal is audited `refused`, which does NOT charge the outward-write
// budget (nothing reached GitHub, so there was no remote amplification to cap) and DOES
// count toward the non-progress circuit breaker (BreakerTrip consecutive → open for
// BreakerCooldown). So the requirement that "a refusal loop must be stopped" still holds — the breaker
// stops it, sooner than the old shared counter did — but a refusal loop no longer
// exhausts the hourly budget and strands every other writer of this tool.
func runOutward(args []string, opts postOpts, repo string, pr int, verb writeVerb) int {
	deadline := timeNow().Add(opts.wait)
	for attempt := 1; ; attempt++ {
		code, err := attemptOutward(args, opts, repo, pr, verb)
		if opts.wait <= 0 || !deskkit.IsRateLimited(err) {
			return code
		}
		// --wait (#197): the budget refusal degrades to WAITING rather than
		// to the documented raw-`gh` fallback, which has no --head flag and so attaches a
		// verdict to whatever the head happens to be when it runs. Under a saturated
		// limiter that fallback is the COMMON path, so the head pin — the whole reason a
		// verdict is verifiable — is off more often than on.
		//
		// Looping here is safe by construction rather than by luck: a `ratelimited` audit
		// line neither charges the budget (deskkit chargesBudget) nor feeds the
		// non-progress breaker (breakerIgnores), so waiting cannot extend its own wait.
		// That is the #209 livelock, and it is closed in the limiter, not
		// here.
		ra := deskkit.RetryAfterOf(err)
		if ra <= 0 {
			// A rate-limit refusal with no retry-after cannot be waited out — waiting
			// would be a guess. Surface it as the plain exit 4 it is.
			return code
		}
		if timeNow().Add(ra).After(deadline) {
			fmt.Fprintf(stderr, "deskpost: rate-limited; the budget frees in %s, which is past the "+
				"--wait budget of %s — not waiting. Re-run with a longer --wait rather than "+
				"falling back to a raw `gh pr review` (it has no --head pin).\n", ra, opts.wait)
			return code
		}
		fmt.Fprintf(stderr, "deskpost: rate-limited (attempt %d); --wait is set, sleeping %s for the "+
			"budget to free rather than dropping to an unpinned fallback\n", attempt, ra)
		sleepFor(ra + time.Second) // +1s so the rolling window has certainly moved
	}
}

// sleepFor / timeNow are the clock seams a --wait test replaces, so the retry loop can be
// exercised end to end without a test that actually sleeps for an hour. They are the ONLY
// clock this file reads, and the limiter is driven from the same one (AllowWriteAt below)
// — a test whose fake sleep advanced the loop's clock but not the limiter's would prove
// the loop retries and prove nothing about whether the retry can ever succeed.
var (
	sleepFor = time.Sleep
	timeNow  = time.Now
)

// attemptOutward is ONE pass of the flow above and returns the exit code plus the error that
// produced it (nil for ok/noop/dryrun), so runOutward can decide whether a retry is warranted.
// Every pass prepares afresh and logs in afresh: a --wait sleep can outlast both. The lock is
// released BEFORE any --wait sleep: holding it across an hour-long wait would block every other
// desk writer on this machine, converting one session's exhausted budget into a global stall.
func attemptOutward(args []string, opts postOpts, repo string, pr int, verb writeVerb) (int, error) {
	forgetReviewerToken()
	at := newAttempt(verb)
	defer at.close()
	ran, seen := prepare(at, opts, repo, pr)

	wr := land(args, opts, repo, pr, at, ran, seen)
	if wr.after != nil {
		wr.after()
	}
	return wr.code, wr.err
}

// prepare runs the body without the audit lock. ran is false when it did not: the ledger could
// not be read or its gate refuses. The lock's own read then says so, or, if that has changed by
// then, the body does all its reading under the lock.
func prepare(at *attempt, opts postOpts, repo string, pr int) (ran preparation, seen int) {
	// Every duplicate check of every verb is about this target; the gate is about this tool.
	onTarget, ofTool := deskkit.OnPR(repo, pr), deskkit.OfTool(toolName)
	at.ledger.Want = func(l *deskkit.LedgerLine) bool { return onTarget(l) || ofTool(l) }
	entries, err := at.ledger.Load()
	if err != nil || at.ledger.AllowWriteAt(toolName, repo, pr, timeNow()) != nil {
		return notPrepared, 0
	}
	return at.check(entries, opts), rowsFor(entries, repo, pr)
}

// preparation is what the pass without the lock established.
type preparation int

const (
	notPrepared  preparation = iota // nothing was read
	preparedStop                    // the body stopped before its last reads: a refusal or a no-op
	rehearsed                       // a --dry-run ran to its end; nothing more is read
	preparedGo                      // every check passed so far; the last reads and the write follow
)

// rowsFor counts the ledger's rows for one target, whoever wrote them.
func rowsFor(entries []deskkit.Entry, repo string, pr int) int {
	n := 0
	for i := range entries {
		if entries[i].Repo == repo && entries[i].PR != nil && *entries[i].PR == pr {
			n++
		}
	}
	return n
}

// land is the critical section: it holds the audit lock from the ledger read to the audit append.
func land(args []string, opts postOpts, repo string, pr int, at *attempt, ran preparation, seen int) writeResult {
	lock, queued, err := acquireAuditLock()
	if err == nil {
		defer lock.release()
		at.locked = true
	}
	wr := landLocked(opts, repo, pr, at, ran, seen, queued, err)
	wr.code = finishAudit(args, wr)
	return wr
}

func landLocked(opts postOpts, repo string, pr int, at *attempt, ran preparation, seen int, queued bool, lockErr error) writeResult {
	// Both early-exit lines below carry repo/pr for ATTRIBUTION (#439, third
	// review, finding 2): every repo-scoped tier matches on `e.repo == repo`, so an audit
	// line written with an empty repo is invisible to every tier's own bookkeeping. Both
	// fields are parameters of this function; omitting them was free before the scoping
	// landed and would leave these lines untraceable to the target they failed against.
	//
	// Both failures are also pre-AllowWrite: no lock means no critical section was ever
	// entered, and an unreadable audit file means the gate was never even consulted, let
	// alone a write attempted. Audited as ResultUnwritten, not ResultUnverifiable
	// (#448) — charging the write budget for a call that could not even
	// START is the same mischarge ready.go's CI-read failures made, one layer up.
	if lockErr != nil {
		// A lock-wait refusal is contention, not a loop: it is audited ResultContended so the
		// circuit breaker does not count it (#6227). Any other lock failure stays unwritten.
		return writeResult{verb: toolName, repo: repo, pr: pr, result: deskkit.LockStepResult(lockErr, deskkit.ResultUnwritten), detail: lockErr.Error(), err: lockErr}
	}

	// Every row written by now, of which only those prepare did not see are parsed.
	entries, lerr := at.ledger.Load()
	if lerr != nil {
		// Corrupt/unreadable audit file — exit 6. (The audit append below targets the
		// same file; if it is truly unreadable the append warning surfaces too.)
		return writeResult{verb: toolName, repo: repo, pr: pr, result: deskkit.ResultUnwritten, detail: lerr.Error(), err: lerr}
	}

	// The budget is checked on a --dry-run too: a rehearsal makes no remote WRITE but it
	// does make remote READS, and deskrelease sets the precedent that a dry run is still
	// SUBJECT to both meters while feeding neither (#214). What it must never do is COST
	// a charged attempt — that is the property #355 needs, and it comes from the audited
	// result being `dryrun`, below.
	//
	// The refusal carries the scope it was gated on, so the audit line records WHICH PR's
	// budget refused rather than an empty target.
	if aerr := at.ledger.AllowWriteAt(toolName, repo, pr, timeNow()); aerr != nil {
		return writeResult{
			verb: toolName, repo: repo, pr: pr,
			result: resultForErr(aerr), detail: aerr.Error(), err: aerr,
		}
	}

	if ran == notPrepared || at.outdated(ran, queued, rowsFor(entries, repo, pr) != seen) {
		// This holds for a refusal as much as for a go-ahead: the approval that was missing may be
		// what the run ahead of this one posted.
		at.refresh()
		ran = at.check(entries, opts)
	}
	switch ran {
	case preparedStop:
		// The same answer again, from what was already read, with its messages. The body still
		// may not write.
		at.preparing = true
		wr := at.verb.body(entries, opts, at)
		at.preparing = false
		if wr.result != resultPrepared {
			return wr
		}
		at.readLast(false)
	case preparedGo:
		at.readLast(false)
	}
	return at.verb.body(entries, opts, at)
}

// finishAudit writes the audit line and returns the process exit code. The token/key/
// body MATERIAL never reaches this record — only the discriminated verb, a bodyDigest,
// SHAs, and counts.
func finishAudit(args []string, wr writeResult) int {
	prPtr := wr.pr
	var headPtr *string
	if wr.head != "" {
		h := wr.head
		headPtr = &h
	}
	e := deskkit.Entry{
		Tool:       toolName,
		Verb:       wr.verb,
		ArgsDigest: deskkit.ArgsDigest(args),
		BodyDigest: wr.bodyDig,
		Repo:       wr.repo,
		PR:         &prPtr,
		HeadSHA:    headPtr,
		Result:     wr.result,
		Detail:     wr.detail,
	}
	// finishAudit is the terminal row of every mutating deskpost verb (review/comment/ready):
	// a ResultOK row is a write the forge confirmed and renews a fresh HEARTBEAT lease (#6510).
	if err := deskkit.LogOutwardAct(e); err != nil {
		fmt.Fprintf(stderr, "deskpost: WARNING: could not write audit line: %v\n", err)
	}

	// Output goes through the package stdout/stderr vars (helpers.go), which production
	// binds to the process streams and tests capture. Writing to os.Stderr directly here
	// meant the ONE line a caller actually reads — the refusal detail — was the one line
	// no test could assert on, which is how a refusal message can drift from what it needs
	// to say without anything going red.
	if wr.err != nil {
		fmt.Fprintln(stderr, "deskpost: "+wr.detail)
		return deskkit.ExitCodeOf(wr.err)
	}
	if wr.detail != "" {
		fmt.Fprintln(stdout, "deskpost: "+wr.detail)
	}
	return deskkit.ExitOK
}

func resultForErr(err error) string {
	switch {
	case err == nil:
		return deskkit.ResultOK
	case deskkit.IsRateLimited(err):
		return deskkit.ResultRateLimited
	case deskkit.IsRefused(err):
		return deskkit.ResultRefused
	case deskkit.IsDisabled(err):
		return deskkit.ResultDisabled
	default:
		return deskkit.ResultUnverifiable
	}
}
