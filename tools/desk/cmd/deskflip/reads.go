package main

import (
	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
)

// reads is the flip's forge reads (deskkit.ReadAhead). The flip judges its conditions in
// flipConditions' order and asks for each read when its condition's turn comes. What changes is
// only when the request is sent:
//
//	the change                                         1 request
//	reviews, rollup, head commit, the worker's record  the conditions that refuse most often
//	required checks, suites, label events, files,      once the rollup refuses nothing
//	  comments
//	the change again, then its reviews again           after every read above has finished
//
// The first three lines are one wait each (the worker's record takes a second, for its histories, and
// a line that needs more requests than there is room for takes longer). The requests in flight stay
// within what deskkit.ReadAhead allows this host. On a backend that is read one request at a time
// the requests and their order are what they were.
type reads struct{ *deskkit.ReadAhead }

func newReads(fg deskkit.Forge) reads { return reads{deskkit.NewReadAhead(fg)} }

// waitForUnusedReads makes a refusal wait for the reads it no longer needs. Tests set it, so that
// a request does not reach the next test's fake forge; the command itself exits at once.
var waitForUnusedReads = false

func (r reads) stop() {
	r.Stop()
	if waitForUnusedReads {
		r.Wait()
	}
}

// readLast reads the change again, once every read asked for before has been answered: nothing the
// flip is decided on is newer than this look and the reviews read after it.
func readLast(ahead reads, o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo) (string, string, []labelInfo, error) {
	ahead.Wait()
	return readHead(o, fg, fr)
}

// recordAhead returns the reader of the worker's attestation record, asking for the one the
// description names now. A record the re-read description names instead is read when it is asked for.
func recordAhead(ahead reads, fg deskkit.Forge, fr deskkit.ForgeRepo, body string) deskkit.WorkerRecordReader {
	read := func(repo deskkit.ForgeRepo, n int) (deskkit.WorkerReceipt, error) {
		return readWorkerRecordFn(fg, repo, n)
	}
	ref, found, err := deskkit.ParseWorkerAttestationLine(body)
	if err != nil || !found || ref.Repo != fr.Slug() {
		return onceWorkerRecord(read) // the condition says so without reading the record
	}
	named := deskkit.Ahead(ahead.ReadAhead, func() (deskkit.WorkerReceipt, error) { return read(fr, ref.Issue) })
	return onceWorkerRecord(func(repo deskkit.ForgeRepo, n int) (deskkit.WorkerReceipt, error) {
		if repo == fr && n == ref.Issue {
			return named()
		}
		return read(repo, n)
	})
}

// restReads is the second round's reads.
type restReads struct {
	required func() ([]string, error)
	suites   func() (*deskkit.CheckSuitesAtHead, error)
	events   func() ([]deskkit.LabelEvent, error)
	files    func() ([]fileInfo, error)
	comments func() ([]deskkit.Comment, error)
}

func readRest(ahead reads, o flipOpts, fg deskkit.Forge, fr deskkit.ForgeRepo, pr prInfo, head string, alreadyReady bool) restReads {
	r := restReads{
		required: deskkit.Ahead(ahead.ReadAhead, func() ([]string, error) { return readRequiredChecks(o, fg, fr, pr.BaseRef, head) }),
		suites:   deskkit.Ahead(ahead.ReadAhead, func() (*deskkit.CheckSuitesAtHead, error) { return fg.CheckSuitesAtHead(fr, head) }),
		events:   deskkit.Ahead(ahead.ReadAhead, func() ([]deskkit.LabelEvent, error) { return readLabelEvents(o, fg, fr) }),
		files:    deskkit.Ahead(ahead.ReadAhead, func() ([]fileInfo, error) { return readChangedFiles(o, fg, fr) }),
	}
	if !alreadyReady { // not-reverted guards a ready mutation; a change out of draft has none
		r.comments = deskkit.Ahead(ahead.ReadAhead, func() ([]deskkit.Comment, error) {
			return fg.ListCommentsTyped(fr, o.pr, deskkit.TargetChange)
		})
	}
	return r
}
