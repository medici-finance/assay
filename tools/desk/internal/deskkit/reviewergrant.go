package deskkit

import (
	"strings"
	"time"
)

// reviewergrant.go is the rule for whose review takes a change out of its draft: the reviewer's App has
// approved the code at this head, has asked for no changes there, and its security review passes there.
// deskflip decides by it.

// reviewBy reports whether by wrote r. Where by has an id, the id has to match as well as the login.
func reviewBy(r Review, by Account) bool {
	return SameActor(r.Author.Login, by.Login) && (by.ID == 0 || r.Author.ID == by.ID)
}

// SecurityVerdict is what a reviewer's security reviews come to.
type SecurityVerdict int

// The three verdicts. That nobody has spoken is not the same as a failed review.
const (
	SecurityNone SecurityVerdict = iota
	SecurityPass
	SecurityFail
)

// SecurityReduction is a verdict and the commit of the review that decided it, which is set only with a
// verdict. Last is the commit of the newest security review of all, whether it counted or not.
type SecurityReduction struct {
	Verdict   SecurityVerdict
	Commit    string
	Last      string
	LastFound bool
}

// ReduceSecurityVerdict walks the reviewer's security reviews, oldest first. A failed one stands
// whatever commit it names and whatever state it is in: a new head doesn't mend what it found. A pass
// counts only at head and only in a state that stands, and then it also clears an earlier fail.
// The verdict and its commit move together, so a refusal can't name another review than the one that
// decided (#988).
func ReduceSecurityVerdict(reviews []Review, reviewer Account, head string) SecurityReduction {
	var out SecurityReduction
	for _, r := range reviews {
		if !reviewBy(r, reviewer) {
			continue
		}
		switch {
		case HasSecurityReviewFail(r.Body):
			out.Verdict, out.Commit = SecurityFail, r.CommitID
		case HasSecurityReviewPass(r.Body):
			if head != "" && r.CommitID == head && SecurityPassStateStands(r.State) {
				out.Verdict, out.Commit = SecurityPass, r.CommitID
			}
		default:
			continue
		}
		out.Last, out.LastFound = r.CommitID, true
	}
	return out
}

// ReduceCodeVerdict is the reviewer's verdict on the code at head. Changes requested at head block,
// whatever came after them, unless cleared answers nil for that review; its error is returned. A nil
// cleared clears nothing. A security review never counts as one of the code.
func ReduceCodeVerdict(reviews []Review, reviewer Account, head string, cleared func(i int) error) (AppVerdict, error) {
	var lane []AppReview
	for i, r := range reviews {
		if !reviewBy(r, reviewer) {
			continue
		}
		if r.CommitID == head && r.State == "CHANGES_REQUESTED" {
			if cleared == nil {
				return AppVerdictChangesRequested, nil
			}
			if err := cleared(i); err != nil {
				return AppVerdictChangesRequested, err
			}
		}
		if !HasSecurityReviewPass(r.Body) && !HasSecurityReviewFail(r.Body) {
			lane = append(lane, AppReview{AuthorLogin: r.Author.Login, State: r.State, CommitID: r.CommitID, SubmittedAt: r.SubmittedAt})
		}
	}
	return ReduceAppVerdict(reviewer.Login, lane, head), nil
}

// WithoutStaleGrants leaves out the reviewer's grants at head that are older than the commit itself:
// GitHub can move an older review to a newer head (reanchor.go). It takes away nothing else, so what is
// decided afterwards can only be stricter. committed is read only when there is a grant at head; its
// error means that no grant can be shown to be about head. stale hears of every one left out.
func WithoutStaleGrants(reviews []Review, reviewer Account, head string, committed func() (time.Time, error), stale func(Review, time.Time)) ([]Review, error) {
	var (
		at  time.Time
		out []Review
	)
	for _, r := range reviews {
		grant := head != "" && r.CommitID == head && reviewBy(r, reviewer) && !HasSecurityReviewFail(r.Body) &&
			(r.State == "APPROVED" || HasSecurityReviewPass(r.Body))
		if grant && at.IsZero() {
			var err error
			if at, err = committed(); err != nil {
				return nil, err
			}
		}
		if grant && ReviewPredatesHead(r.SubmittedAt, at) {
			if stale != nil {
				stale(r, at)
			}
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// ReviewerGrants says what is still missing from the reviewer at head, or "" when nothing is. It has none
// of the exceptions that deskflip makes for changes requested only about the text or a check.
func ReviewerGrants(reviews []Review, reviewer Account, head string, committed func() (time.Time, error)) (string, error) {
	if strings.TrimSpace(reviewer.Login) == "" || strings.TrimSpace(head) == "" {
		return "", Unverifiable("the reviewer or the head is not known", nil)
	}
	reviews, err := WithoutStaleGrants(reviews, reviewer, head, committed, nil)
	if err != nil {
		return "", err
	}
	if ReduceSecurityVerdict(reviews, reviewer, head).Verdict != SecurityPass {
		return "its security review", nil
	}
	if v, err := ReduceCodeVerdict(reviews, reviewer, head, nil); err != nil || v != AppVerdictApproved {
		return "its review", err
	}
	return "", nil
}
