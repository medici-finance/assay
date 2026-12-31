package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// evidence.go — the reads a verb decides on, issued side by side and each made once.
//
// A verb body reads its preconditions in a fixed order and refuses at the first that does not
// hold. That order is the contract: it picks which refusal a caller sees when several apply. The
// body keeps it. evidence only starts the reads early, so the body finds each answer waiting (or
// already on its way) instead of asking for it in turn. A read that failed is reported where the
// body asks for it, not when it failed.

// readRoom says when a read may be sent. Next takes the read's turn in the order asked, and the func
// it returns waits for that turn; it answers false when Stop came first.
//
// Without the audit lock the room is the host's (deskkit.HostReads): the requests a run sends beside
// its first take the places the other desk commands on this token take, and with none free it reads
// one at a time. Under the lock it is lockedRoom: every other writer on the host waits for that run,
// so it waits for nobody.
type readRoom interface {
	Next() (turn func() (done func(), ok bool))
	Stop()
}

// landingReads is how many requests the one run that holds the audit lock has open at most.
const landingReads = 12

type lockedRoom chan struct{}

func newLockedRoom() lockedRoom { return make(lockedRoom, landingReads) }

func (l lockedRoom) Next() func() (func(), bool) {
	return func() (func(), bool) {
		l <- struct{}{}
		return func() { <-l }, true
	}
}

func (l lockedRoom) Stop() {}

// evidence is a postBackend whose reads are answered from one snapshot. Every other operation,
// the writes included, goes straight to the backend it wraps.
type evidence struct {
	postBackend
	room readRoom

	mu      sync.Mutex
	reads   map[string]*evidenceRead
	stopped bool
	wg      sync.WaitGroup
}

type evidenceRead struct {
	done    chan struct{}
	val     any
	err     error
	skipped bool // the snapshot was closed before this read was sent
}

var _ postBackend = (*evidence)(nil)

func newEvidence(b postBackend, room readRoom) *evidence {
	return &evidence{postBackend: b, room: room, reads: map[string]*evidenceRead{}}
}

// begin starts a read if it has not been started. The read gets its own handle on the forge:
// a typed Forge value is not safe for simultaneous use.
func (e *evidence) begin(key string, read func(postBackend) (any, error)) *evidenceRead {
	e.mu.Lock()
	defer e.mu.Unlock()
	if r, ok := e.reads[key]; ok {
		return r
	}
	r := &evidenceRead{done: make(chan struct{})}
	if e.stopped {
		r.skipped = true
		close(r.done)
		return r
	}
	e.reads[key] = r
	turn := e.room.Next() // here, not in the goroutine: a read may wait for one begun before it
	e.wg.Go(func() {
		defer close(r.done)
		done, ok := turn()
		if ok {
			defer done()
		}
		e.mu.Lock()
		if e.stopped || !ok {
			delete(e.reads, key)
			r.skipped = true
			e.mu.Unlock()
			return
		}
		e.mu.Unlock()
		b, err := e.postBackend.fork()
		if err != nil {
			r.err = err
			return
		}
		r.val, r.err = read(b)
	})
	return r
}

// then runs next once the read named by key has answered without error, unless the snapshot was
// closed first. It is for reads that need an earlier read's answer.
func (e *evidence) then(r *evidenceRead, next func(val any)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopped {
		return
	}
	e.wg.Go(func() {
		<-r.done
		if !r.skipped && r.err == nil {
			next(r.val)
		}
	})
}

// close drops the reads that have not been sent and waits for those that have, so nothing this
// snapshot started is still running afterwards. What was read stays readable.
func (e *evidence) close() {
	e.mu.Lock()
	e.stopped = true
	e.mu.Unlock()
	e.room.Stop()
	e.wg.Wait()
}

// answered returns a read's answer, making the read now if it was not begun.
func answered[T any](e *evidence, key string, read func(postBackend) (T, error)) (T, error) {
	r := e.begin(key, func(b postBackend) (any, error) { return read(b) })
	<-r.done
	if r.skipped {
		return read(e.postBackend)
	}
	v, _ := r.val.(T)
	return v, r.err
}

const (
	keyReviews    = "reviews"
	keyEvents     = "label-events"
	keyLabels     = "labels"
	keyFiles      = "files"
	keyClaim      = "claim"
	keyVisibility = "visibility"
	keyComments   = "comments"
	keyHold       = "merge-hold"
	keyRequired   = "merge-requirements"
)

func keyPull(pr int) string                               { return fmt.Sprintf("pull:%d", pr) }
func keyIssueTyped(n int, kind deskkit.TargetKind) string { return fmt.Sprintf("issue:%d:%s", n, kind) }
func keyCommitAuthor(sha string) string                   { return "commit-author:" + sha }
func keyCommitDate(sha string) string                     { return "commit-date:" + sha }
func keyStatus(sha string) string                         { return "status:" + sha }
func keyRuns(sha string) string                           { return "check-runs:" + sha }
func keySuites(sha string) string                         { return "check-suites:" + sha }

func readPull(pr int) func(postBackend) (*prInfo, error) {
	return func(b postBackend) (*prInfo, error) { return b.getPR(pr) }
}

func readIssueTyped(n int, kind deskkit.TargetKind) func(postBackend) (*issueInfo, error) {
	return func(b postBackend) (*issueInfo, error) { return b.getIssueTyped(n, kind) }
}

func readReviews(pr int) func(postBackend) ([]reviewInfo, error) {
	return func(b postBackend) ([]reviewInfo, error) { return b.listReviews(pr) }
}

func readEvents(pr int) func(postBackend) ([]deskkit.LabelEvent, error) {
	return func(b postBackend) ([]deskkit.LabelEvent, error) { return b.listLabelEvents(pr) }
}

func readLabels(pr int) func(postBackend) ([]string, error) {
	return func(b postBackend) ([]string, error) { return b.listLabels(pr) }
}

func readFiles(pr int) func(postBackend) ([]prFile, error) {
	return func(b postBackend) ([]prFile, error) { return b.listFiles(pr) }
}

func readClaim(repo string, pr int) func(postBackend) (deskkit.ClaimLiveness, error) {
	return func(b postBackend) (deskkit.ClaimLiveness, error) { return b.claimLiveness(repo, pr), nil }
}

func readVisibility(owner, name string) func(postBackend) (string, error) {
	return func(b postBackend) (string, error) { return b.RepoVisibility(owner, name) }
}

func readComments(pr int) func(postBackend) ([]deskkit.Comment, error) {
	return func(b postBackend) ([]deskkit.Comment, error) { return b.listChangeComments(pr) }
}

func readCommitDate(sha string) func(postBackend) (string, error) {
	return func(b postBackend) (string, error) { return b.headCommittedAt(sha) }
}

func readCommitAuthor(sha string) func(postBackend) (string, error) {
	return func(b postBackend) (string, error) { return b.headCommitAuthor(sha) }
}

func readStatus(sha string) func(postBackend) (*combinedStatus, error) {
	return func(b postBackend) (*combinedStatus, error) { return b.combinedStatusAt(sha) }
}

func readRuns(sha string) func(postBackend) (*checkRunsResp, error) {
	return func(b postBackend) (*checkRunsResp, error) { return b.checkRunsAt(sha) }
}

func readSuites(sha string) func(postBackend) (*deskkit.CheckSuitesAtHead, error) {
	return func(b postBackend) (*deskkit.CheckSuitesAtHead, error) { return b.checkSuitesAt(sha) }
}

// lastReadSlack is how much later than the reviews the change may answer before the reviews are
// read once more.
const lastReadSlack = 100 * time.Millisecond

// lastChangeAndReviews starts the two reads both verdict and flip make last, right before their
// write. Side by side they are both one request old at the write; one after the other, the change
// was two. The reviews were always asked for once the change had answered, so if the change took
// longer they are read again: a verdict submitted in that time is seen.
func lastChangeAndReviews(e *evidence, pr int) {
	change := start(e, keyPull(pr), readPull(pr))
	start(e, keyReviews, func(b postBackend) ([]reviewInfo, error) {
		reviews, err := b.listReviews(pr)
		answered := time.Now()
		<-change.done
		if err == nil && time.Since(answered) > lastReadSlack {
			return b.listReviews(pr)
		}
		return reviews, err
	})
}

// start is begin for a typed read.
func start[T any](e *evidence, key string, read func(postBackend) (T, error)) *evidenceRead {
	return e.begin(key, func(b postBackend) (any, error) { return read(b) })
}

// --- the postBackend reads, answered from the snapshot ---

func (e *evidence) getPR(pr int) (*prInfo, error) { return answered(e, keyPull(pr), readPull(pr)) }

func (e *evidence) getIssue(n int) (*issueInfo, error) {
	return answered(e, fmt.Sprintf("issue:%d", n), func(b postBackend) (*issueInfo, error) { return b.getIssue(n) })
}

func (e *evidence) getIssueTyped(n int, kind deskkit.TargetKind) (*issueInfo, error) {
	return answered(e, keyIssueTyped(n, kind), readIssueTyped(n, kind))
}

func (e *evidence) listReviews(pr int) ([]reviewInfo, error) {
	return answered(e, keyReviews, readReviews(pr))
}

func (e *evidence) listFiles(pr int) ([]prFile, error) { return answered(e, keyFiles, readFiles(pr)) }

func (e *evidence) listLabelEvents(pr int) ([]deskkit.LabelEvent, error) {
	return answered(e, keyEvents, readEvents(pr))
}

func (e *evidence) listLabels(pr int) ([]string, error) {
	return answered(e, keyLabels, readLabels(pr))
}

func (e *evidence) claimLiveness(repo string, pr int) deskkit.ClaimLiveness {
	c, err := answered(e, keyClaim, readClaim(repo, pr))
	if err != nil {
		return deskkit.ClaimLivenessUnknown
	}
	return c
}

func (e *evidence) RepoVisibility(owner, name string) (string, error) {
	return answered(e, keyVisibility, readVisibility(owner, name))
}

func (e *evidence) headCommitAuthor(sha string) (string, error) {
	return answered(e, keyCommitAuthor(sha), readCommitAuthor(sha))
}

func (e *evidence) headCommittedAt(sha string) (string, error) {
	return answered(e, keyCommitDate(sha), readCommitDate(sha))
}

func (e *evidence) prTrustPayload(n int) (*deskkit.TrustPayload, error) {
	return answered(e, "pr-trust", func(b postBackend) (*deskkit.TrustPayload, error) { return b.prTrustPayload(n) })
}

func (e *evidence) issueTrustPayload(n int) (*deskkit.TrustPayload, error) {
	return answered(e, "issue-trust", func(b postBackend) (*deskkit.TrustPayload, error) { return b.issueTrustPayload(n) })
}

func (e *evidence) combinedStatusAt(sha string) (*combinedStatus, error) {
	return answered(e, keyStatus(sha), readStatus(sha))
}

func (e *evidence) checkRunsAt(sha string) (*checkRunsResp, error) {
	return answered(e, keyRuns(sha), readRuns(sha))
}

func (e *evidence) checkSuitesAt(sha string) (*deskkit.CheckSuitesAtHead, error) {
	return answered(e, keySuites(sha), readSuites(sha))
}

func (e *evidence) listChangeComments(pr int) ([]deskkit.Comment, error) {
	return answered(e, keyComments, readComments(pr))
}

func (e *evidence) readMergeHold(pr int) (*deskkit.MergeHold, error) {
	return answered(e, keyHold, func(b postBackend) (*deskkit.MergeHold, error) { return b.readMergeHold(pr) })
}

func (e *evidence) mergeRequirements(pr int) (*deskkit.MergeRequirements, error) {
	return answered(e, keyRequired, func(b postBackend) (*deskkit.MergeRequirements, error) { return b.mergeRequirements(pr) })
}
