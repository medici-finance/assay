package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/tools/desk/internal/deskkit"
	"github.com/medici-finance/assay/tools/desk/internal/issueflow"
)

// The board needs three reads of single issues: the trust query of an untrusted author, the comments of
// a decision-owed or addressed issue, and the label history of un-briefed work. Which issues need which
// is known from the listing, and for an untrusted author from the first, so they are asked for together
// where the forge can do that. The rows are still judged one by one in the order of the listing. An issue
// that a shared answer does not hold is read by itself when its turn comes, so what could not be read
// fails or marks the board as it did when every issue was read by itself. When the forge says to wait,
// nothing more is read and the board is could-not-check. Nothing is kept for another repository or run.

// slowReadAhead is how long a shared read may take before the next one asks for half as many issues. The
// forge gives up on a query after about ten seconds.
const slowReadAhead = 8 * time.Second

// minReadAhead is the smallest that slow answers make a shared read.
const minReadAhead = 10

// readAhead is one kind of read for the issues that will need it, in the order in which they will.
type readAhead[T any] struct {
	numbers []int
	size    int
	read    func([]int) (map[int]*T, bool, error)
	got     map[int]*T
	dropped func(int) // hears how many will not be asked for, when not nil
	wait    error     // the forge's word to wait
	now     func() time.Time
}

func newReadAhead[T any](size int, read func([]int) (map[int]*T, bool, error)) *readAhead[T] {
	return &readAhead[T]{size: size, read: read, now: time.Now}
}

// take gives the answer for n, or nil when n must be read by itself. An error means that nothing must be
// read, because the forge said to wait. It asks for the next issues only
// when the first of them is wanted, so a board that fails early asks for no more.
func (a *readAhead[T]) take(n int) (*T, error) {
	if a == nil {
		return nil, nil
	}
	if at := slices.Index(a.numbers, n); at >= 0 {
		end := min(at+a.size, len(a.numbers))
		group := a.numbers[at:end]
		a.numbers = a.numbers[end:]
		start := a.now()
		var goOn bool
		if a.got, goOn, a.wait = a.read(group); !goOn {
			if a.dropped != nil {
				a.dropped(len(a.numbers))
			}
			a.numbers = nil
		}
		if a.now().Sub(start) > slowReadAhead {
			a.size = max(a.size/2, minReadAhead)
		}
	}
	v := a.got[n]
	delete(a.got, n)
	if a.wait != nil {
		return nil, a.wait
	}
	return v, nil
}

// issueFacts is what the listing and the local placeholder say about one open issue.
type issueFacts struct {
	names          []string
	ph             placeholderRow
	hasPh          bool
	decisionOwed   bool
	addrRole       string
	addressed      bool
	addressUnknown bool
	helpWanted     bool
}

func factsOf(repo string, iss ghIssue, byKey map[string]placeholderRow) issueFacts {
	f := issueFacts{names: labelNames(iss.Labels)}
	f.ph, f.hasPh = byKey[repo+"#"+strconv.Itoa(iss.Number)]
	f.decisionOwed = hasDecisionLabel(f.names)
	role, state := deskkit.AddressedToOf(f.names)
	f.addrRole, f.addressed, f.addressUnknown = role, state == deskkit.RaisedByStamped, state == deskkit.RaisedByIndeterminate
	for _, n := range f.names {
		if strings.EqualFold(strings.TrimSpace(n), "help wanted") {
			f.helpWanted = true
		}
	}
	return f
}

// selected reports whether the projection shows this issue at all.
func (f issueFacts) selected(p issueflow.Projection, toFilter string) bool {
	return p == issueflow.Full || issueflow.Select(p, issueflow.Candidate{
		HasPlaceholder: f.hasPh, Excluded: hasExcludedLabel(f.names),
		DecisionOwed: f.decisionOwed, Addressed: f.addressed, Role: f.addrRole,
		AddressUnknown: f.addressUnknown, HelpWanted: f.helpWanted,
	}, toFilter)
}

// inInbox reports whether the issue is in the --to view, which every issue is when there is none.
func (f issueFacts) inInbox(toFilter string) bool {
	return toFilter == "" || f.addressed && addresseeMatches(f.addrRole, toFilter)
}

// classifyInput is the classifier's input before any comment or label history is read.
func (f issueFacts) classifyInput() issueClassifyInput {
	return issueClassifyInput{
		open:            true,
		hasPlaceholder:  f.hasPh,
		placeholderDone: f.hasPh && f.ph.Status == "done",
		excludedLabel:   hasExcludedLabel(f.names),
		blocked:         f.hasPh && f.ph.Blocked == "awaiting-issue-response",
		decisionOwed:    f.decisionOwed,
		addressed:       f.addressed,
		addressUnknown:  f.addressUnknown,
	}
}

// planReads lists the reads that the open issues of this repository will need, in the order of the
// listing. An untrusted author's comments and label history are listed only once a shared trust answer
// has blessed the issue: nothing more is read of a quarantined one. A listing that names an issue twice
// keeps its separate reads.
func (r *issueReader) planReads(issues []ghIssue, byKey map[string]placeholderRow, projection issueflow.Projection, toFilter string) error {
	full, ok := r.forge.(deskkit.Forge)
	if !ok || !deskkit.CanBatchItems(full) {
		return nil
	}
	events := newReadAhead(deskkit.IssueCommentBatchSize, func(ns []int) (map[int]*deskkit.TrustPayload, bool, error) {
		return deskkit.ReadAheadIssueComments(r.forge, r.repo, ns)
	})
	carried := map[int][]string{} // the labels that the listing gives, which a history must lead to
	r.why = map[int]string{}
	histories := newReadAhead(deskkit.BatchSize(deskkit.ItemLabelMarks), func(ns []int) (map[int]*deskkit.LabelHistory, bool, error) {
		return deskkit.ReadAheadIssueLabels(full, r.repo, ns, carried)
	})
	histories.dropped = func(n int) { deskkit.NoteLabelsAlone(deskkit.LabelsNotAnswered, n) }
	trust := newReadAhead(deskkit.ItemBatchSize, func(ns []int) (map[int]*deskkit.TrustPayload, bool, error) {
		return deskkit.ReadAheadIssueTrust(full, r.repo, ns)
	})

	seen := map[int]bool{}
	var chosen []ghIssue
	for _, candidate := range issues {
		if seen[candidate.Number] {
			r.whyAll = "the list names an issue twice, so nothing was asked for together"
			return nil
		}
		seen[candidate.Number] = true
		if !factsOf(r.repo.Slug(), candidate, byKey).selected(projection, toFilter) {
			continue
		}
		chosen = append(chosen, candidate)
		if !deskkit.TrustedAuthor(candidate.Author.Login) {
			trust.numbers = append(trust.numbers, candidate.Number)
		}
	}
	r.trust = map[int]*deskkit.TrustPayload{}
	for _, candidate := range chosen {
		if !deskkit.TrustedAuthor(candidate.Author.Login) {
			payload, err := trust.take(candidate.Number)
			if err != nil {
				return r.eventsUnread(candidate.Number, err)
			}
			if payload == nil {
				r.why[candidate.Number] = "no shared answer said whether the issue is admitted"
				continue
			}
			r.trust[candidate.Number] = payload
			if blessed, err := r.fetchIssueBlessed(candidate.Number); err != nil || !blessed {
				continue
			}
		}
		facts := factsOf(r.repo.Slug(), candidate, byKey)
		switch {
		case !facts.inInbox(toFilter):
		case facts.decisionOwed || facts.addressed:
			events.numbers = append(events.numbers, candidate.Number)
		case classifyIssue(facts.classifyInput()) == actCreatePlaceholder:
			histories.numbers = append(histories.numbers, candidate.Number)
			for _, l := range candidate.Labels {
				carried[candidate.Number] = append(carried[candidate.Number], l.Name)
			}
		}
	}
	r.events, r.histories = events, histories
	return nil
}
