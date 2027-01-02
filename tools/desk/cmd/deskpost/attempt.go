package main

import (
	"io"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// attempt.go — what one attempt of a mutating verb has read, and when.
//
// A verb body runs more than once per attempt (writeflow.go, attemptOutward): first without the
// audit lock, to do the slow reads and find most refusals, then again under the lock on the
// ledger as it is there. It is the same body both times, so no check exists in one pass and not
// in the other. It asks attempt for two views of the forge:
//
//   - forge()  — the evidence. Read before the lock; kept only if nobody else held the lock in
//     between, otherwise read again under it (refresh).
//   - latest() — the reads that must be the last thing before the write. They start only when
//     every read of the evidence has answered, and are never carried over from preparation into a
//     run that writes.

// writeVerb is what a verb body tells the write flow about itself.
type writeVerb struct {
	owner, name string
	number      int
	head        string // the head the caller named, "" when it named none
	// evidence starts the reads the body decides on. head is "" when it is not known yet.
	evidence func(e *evidence, head string)
	// lastReads starts the reads that must be fresh under the lock. nil means the verb has none
	// of its own: with nobody queued ahead, its evidence is already the newest there is.
	lastReads func(e *evidence)
	// rehearseLast makes a --dry-run do the last reads too. A verb that sets it reports on them.
	rehearseLast bool
	body         func(entries []deskkit.Entry, opts postOpts, at *attempt) writeResult
}

func (v writeVerb) with(body func(entries []deskkit.Entry, opts postOpts, at *attempt) writeResult) writeVerb {
	v.body = body
	return v
}

type attempt struct {
	verb writeVerb
	// preparing is true while the body runs without the audit lock and must stop, with
	// prepared(), at its first write or last read.
	preparing bool
	// checking is true while check runs the body: nothing that pass finds is reported yet.
	checking bool
	// locked is true once this run holds the audit lock.
	locked   bool
	outbound *deskkit.OutboundDecision
	// ledger reads the audit ledger, first without the lock and then under it.
	ledger deskkit.LedgerReader

	raw     postBackend
	rawErr  error
	opened  bool
	ev, fin *evidence
	checked time.Time // when check ended
	record  deskkit.WorkerRecordReader
}

func newAttempt(v writeVerb) *attempt {
	return &attempt{verb: v, record: onceWorkerRecord()}
}

// resultPrepared is the body saying "every check I can make without the lock passed". It never
// reaches the ledger.
const resultPrepared = "prepared"

func prepared() writeResult { return writeResult{result: resultPrepared} }

// outboundCheck is the outbound-write check of the text the caller gave. It is decided once per
// attempt, and the deployment's own callout asked once, because its refusal writes an audit row
// that the circuit breaker counts. The row and the messages are written by the pass that reports
// the outcome, so a run that never got past the lock or the budget leaves neither. The write
// itself checks the text again as it goes out (deskkit.OutboundChecked, ghClient.outboundCheck).
func (a *attempt) outboundCheck(w deskkit.OutboundWrite) error {
	if a.outbound == nil {
		a.outbound = deskkit.DecideOutbound(w)
	}
	if a.checking {
		return a.outbound.Err()
	}
	return a.outbound.Report()
}

// forge opens the backend on first use, starts the verb's reads, and returns the evidence view.
// Opening it logs in, so a body calls it only after the checks that need no network.
func (a *attempt) forge() (*evidence, error) {
	if a.opened {
		return a.ev, a.rawErr
	}
	if err := a.open(); err != nil {
		return nil, err
	}
	a.ev = newEvidence(a.raw, a.room())
	a.verb.evidence(a.ev, a.verb.head)
	return a.ev, nil
}

// open logs in. After a failure there is neither a backend nor anything read through one, and
// forge returns the error.
func (a *attempt) open() error {
	a.opened, a.ev = true, nil
	a.raw, a.rawErr = newPostBackend(a.verb.owner, a.verb.name)
	return a.rawErr
}

// room is what the reads started now may take of the forge's limit.
func (a *attempt) room() readRoom {
	if a.locked {
		return newLockedRoom()
	}
	return deskkit.NewHostReads()
}

// latest is the view for the last reads before the write. While preparing it is the evidence:
// that pass only decides whether going on is worth it.
func (a *attempt) latest() *evidence {
	if a.preparing || a.fin == nil {
		return a.ev
	}
	return a.fin
}

// check runs the body as far as it goes without a write or a last read, silently, and says where
// it stopped. It returns once every read it started has answered, so the last reads that follow
// are the last.
func (a *attempt) check(entries []deskkit.Entry, opts postOpts) preparation {
	ran := preparedStop
	a.checking = true
	defer func() { a.checking = false }()
	quietly(func() {
		a.preparing = true
		wr := a.verb.body(entries, opts, a)
		a.preparing = false
		if a.ev != nil {
			a.ev.close()
		}
		if wr.result != resultPrepared {
			return
		}
		ran = preparedGo
		if opts.dryRun {
			// A rehearsal writes nothing, so no write waits on its last reads: it makes them
			// here, and holds the lock only for the budget check and its audit row.
			a.readLast(true)
			a.verb.body(entries, opts, a)
			a.latest().close()
			ran = rehearsed
		}
	})
	a.checked = time.Now()
	return ran
}

// rehearsalAge is how old a rehearsal's answer may be when it is reported. Read one after
// another, its first answers were about this old by the time it ended. A package var only so a
// test can shorten it.
var rehearsalAge = 5 * time.Second

// outdated reports whether what the pass without the lock found must be read again. queued says
// that the run waited for the lock, newRow that the ledger has a row for the target that was not
// there before. A rehearsal that waited only a moment keeps its answer: nothing is written on it,
// and reading again would hold up the runs that do write.
func (a *attempt) outdated(ran preparation, queued, newRow bool) bool {
	if ran == rehearsed {
		return newRow || time.Since(a.checked) > rehearsalAge
	}
	return newRow || queued
}

// readLast starts the last reads. Every other read has answered by now (check). The caller holds
// the audit lock, or is rehearsing.
func (a *attempt) readLast(rehearsing bool) {
	if a.raw == nil || a.verb.lastReads == nil || (rehearsing && !a.verb.rehearseLast) {
		a.fin = nil
		return
	}
	a.fin = newEvidence(a.raw, a.room())
	a.verb.lastReads(a.fin)
}

// refresh drops everything read before the lock and starts reading it again under it: another
// process wrote while this one was preparing or queuing, so what was read before may no longer
// hold. The change most likely still has the head preparation saw, so the reads that name a
// commit start on that one at once; if it has moved, everything is read once more on the new one.
//
// The credential is one of those reads. A GitLab token is dead once the role's next one is made,
// so it is read from its file again; if that fails the run stops, as one that first logs in under
// the lock does. On GitHub the attempt's token is kept (reviewerToken): a newer login does not end
// it, so a login that is down by now does not stop the run.
func (a *attempt) refresh() {
	seen := ""
	if a.ev != nil && a.verb.head == "" && a.verb.lastReads != nil {
		if info, err := a.ev.getPR(a.verb.number); err == nil && info != nil {
			seen = info.Head.SHA
		}
	}
	a.close()
	a.fin, a.record = nil, onceWorkerRecord()
	if a.raw == nil {
		// Not opened yet, or the login failed: the body opens it when it gets there.
		a.opened, a.rawErr = false, nil
		return
	}
	if a.open() != nil {
		return
	}
	a.ev = newEvidence(a.raw, a.room())
	if seen == "" {
		a.verb.evidence(a.ev, a.verb.head)
		return
	}
	a.verb.evidence(a.ev, seen)
	if info, err := a.ev.getPR(a.verb.number); err == nil && info.Head.SHA != seen {
		// The files were asked for beside the change, so they may be the old head's.
		a.ev.close()
		a.ev = newEvidence(a.raw, a.room())
		a.verb.evidence(a.ev, "")
	}
}

// close stops the reads still running.
func (a *attempt) close() {
	for _, e := range []*evidence{a.ev, a.fin} {
		if e != nil {
			e.close()
		}
	}
}

// quietly runs a pass whose messages nobody should see: the pass under the lock prints them.
func quietly(pass func()) {
	saved := stderr
	stderr = io.Discard
	defer func() { stderr = saved }()
	pass()
}
