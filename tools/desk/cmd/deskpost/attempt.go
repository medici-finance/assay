package main

import (
	"io"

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
//   - latest() — the reads that must be the last thing before the write. Never carried over from
//     preparation into a run that writes.

// writeVerb is what a verb body tells the write flow about itself.
type writeVerb struct {
	owner, name string
	number      int
	head        string // the head the caller named, "" when it named none
	// evidence starts the reads the body decides on. head is "" when it is not known yet;
	// landing is true under the audit lock, where the last reads are part of the same batch.
	evidence func(e *evidence, head string, landing bool)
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

	raw     postBackend
	rawErr  error
	opened  bool
	ev, fin *evidence
	record  deskkit.WorkerRecordReader
}

func newAttempt(v writeVerb) *attempt {
	return &attempt{verb: v, record: onceWorkerRecord()}
}

// resultPrepared is the body saying "every check I can make without the lock passed". It never
// reaches the ledger.
const resultPrepared = "prepared"

func prepared() writeResult { return writeResult{result: resultPrepared} }

// forge opens the backend on first use, starts the verb's reads, and returns the evidence view.
// Opening it logs in, so a body calls it only after the checks that need no network.
func (a *attempt) forge() (*evidence, error) {
	if a.opened {
		return a.ev, a.rawErr
	}
	a.opened = true
	if a.raw, a.rawErr = newPostBackend(a.verb.owner, a.verb.name); a.rawErr != nil {
		return nil, a.rawErr
	}
	a.ev = newEvidence(a.raw, prepareReads)
	a.verb.evidence(a.ev, a.verb.head, false)
	return a.ev, nil
}

// latest is the view for the last reads before the write. While preparing it is the evidence:
// that pass only decides whether going on is worth it.
func (a *attempt) latest() *evidence {
	if a.preparing {
		return a.ev
	}
	if a.fin == nil {
		a.fin = newEvidence(a.raw, landingReads)
	}
	return a.fin
}

// readLast starts the last reads. The caller holds the audit lock, or is rehearsing.
func (a *attempt) readLast(rehearsing bool) {
	if a.raw == nil {
		return
	}
	if a.verb.lastReads == nil || (rehearsing && !a.verb.rehearseLast) {
		a.fin = a.ev
		return
	}
	a.fin = newEvidence(a.raw, landingReads)
	a.verb.lastReads(a.fin)
}

// refresh drops everything read before the lock and reads it again under it, in one batch with
// the last reads: another process wrote while this one was preparing or queuing, so what was read
// before may no longer hold. head is the head preparation saw. If the change has a new head, the
// body decides on that one, and its last reads are then made after its checks, on their own.
func (a *attempt) refresh() {
	if a.raw == nil {
		return
	}
	head := a.verb.head
	if head == "" && a.verb.lastReads != nil {
		if info, err := a.ev.getPR(a.verb.number); err == nil && info != nil {
			head = info.Head.SHA
		}
	}
	a.record = onceWorkerRecord()
	a.ev = newEvidence(a.raw, landingReads)
	a.verb.evidence(a.ev, head, true)
	a.fin = a.ev
	if head == "" || a.verb.lastReads == nil {
		return
	}
	if info, err := a.ev.getPR(a.verb.number); err != nil || info.Head.SHA != head {
		a.fin = nil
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
