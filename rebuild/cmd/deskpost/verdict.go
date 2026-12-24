package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/change"
	"github.com/medici-finance/assay/rebuild/internal/forge"
	"github.com/medici-finance/assay/rebuild/internal/kit"
)

// The lanes of review. A body with both lanes' verdict lines speaks for neither.
const (
	correctness = "correctness"
	securityLn  = "security"
	ambiguous   = "(ambiguous)"
)

type mark int

const (
	noMark mark = iota
	passed
	failedMark
)

func (m mark) String() string {
	return [...]string{"neither pass nor fail (no readable 'Security-Review:' line)", "'Security-Review: pass'", "'Security-Review: fail'"}[m]
}

// shape is how a verdict is given on the command line and how the forge records it.
type shape struct {
	verb, flag, event, state, kind string
	mark                           mark
}

// A security pass is a comment, so that the board does not show an approval over open correctness findings.
var shapes = []shape{
	{"review", "approve", "APPROVE", "APPROVED", correctness, noMark},
	{"review", "request-changes", "REQUEST_CHANGES", "CHANGES_REQUESTED", correctness, noMark},
	{"security-review", "pass", "COMMENT", "COMMENTED", securityLn, passed},
	{"security-review", "fail", "REQUEST_CHANGES", "CHANGES_REQUESTED", securityLn, failedMark},
}

var (
	heading     = regexp.MustCompile(`(?m)^##[ \t]+\S`)
	verdictLine = regexp.MustCompile(`(?mi)^[ \t]*(Verdict|Security-Review):[ \t]*(approve|request-changes|pass|fail)[ \t]*$`)
)

// laneOfVerdict is the lane of the body's own verdict lines, which must all be of one.
func laneOfVerdict(body string) (string, error) {
	lane := ""
	for _, m := range verdictLine.FindAllStringSubmatch(body, -1) {
		l := securityLn
		if strings.EqualFold(m[1], "Verdict") {
			l = correctness
		}
		if lane != "" && l != lane {
			return "", kit.Refused("refused: review body carries BOTH a 'Verdict:' line and a 'Security-Review:' line — " +
				"a review posts exactly ONE verdict kind, and the two are separate required " +
				"artifacts on a risk-classed PR. Post them as two reviews; to reference the other " +
				"lane's line in prose, quote it (prefix with '> ') so it is not read as this " +
				"body's verdict")
		}
		lane = l
	}
	if lane == "" {
		return "", kit.Refused("refused: review body carries no verdict line, so its verdict KIND cannot be " +
			"determined — it must carry 'Verdict: approve|request-changes' or " +
			"'Security-Review: pass|fail' (see tools/desk/README.md verdict-format)")
	}
	return lane, nil
}

func markOf(body string) mark {
	switch {
	case forge.SecurityFailed(body):
		return failedMark
	case forge.SecurityPassed(body):
		return passed
	}
	return noMark
}

func laneOf(body string) string {
	switch {
	case markOf(body) == noMark:
		return correctness
	case forge.HasVerdict(body):
		return ambiguous
	}
	return securityLn
}

func byReviewer(r forge.Review) bool {
	login, ok := kit.RoleAppLogin(reviewer)
	return ok && r.Author.Login != "" && r.Author.Login == login
}

func reviewerName() string { return kit.RoleAppLoginOrEmpty(reviewer) }

// grant is what a review says of security: a pass counts only in a review of that lane alone that does not reject.
func grant(r forge.Review) mark {
	m := markOf(r.Body)
	if m == passed && (laneOf(r.Body) == ambiguous || r.State != "APPROVED" && r.State != "COMMENTED") {
		return noMark
	}
	return m
}

// securityStanding is the reviewer's last word: a fail stands at any head, a pass only at this one.
func securityStanding(reviews []forge.Review, head string) (last mark) {
	for _, r := range reviews {
		if m := grant(r); byReviewer(r) && (m == failedMark || m == passed && head != "" && r.CommitID == head) {
			last = m
		}
	}
	return last
}

// latestVerdict is the reviewer's last correctness verdict and the commit it is at. An approval after a rejection of
// the same commit leaves the rejection standing, and reapproved says so.
func latestVerdict(reviews []forge.Review) (state, head string, reapproved bool) {
	blocked := false
	for _, r := range reviews {
		rejects := r.State == "CHANGES_REQUESTED"
		if lane := laneOf(r.Body); !byReviewer(r) || !rejects && r.State != "APPROVED" || lane == securityLn || lane == ambiguous && !rejects {
			continue
		}
		blocked = blocked && r.CommitID == head
		state, head, reapproved = r.State, r.CommitID, blocked && !rejects
		if blocked = blocked || rejects; blocked {
			state = "CHANGES_REQUESTED"
		}
	}
	return state, head, reapproved
}

// withoutMoved drops the grants that the forge moved onto this head from an older one: they are older than its commit.
func (a *act) withoutMoved(reviews []forge.Review) ([]forge.Review, error) {
	grants := func(r forge.Review) bool {
		return a.head != "" && r.CommitID == a.head && byReviewer(r) && markOf(r.Body) != failedMark && (r.State == "APPROVED" || grant(r) == passed)
	}
	if !slices.ContainsFunc(reviews, grants) {
		return reviews, nil
	}
	commit, err := a.forge.GetCommit(a.target, a.head)
	if err != nil {
		return nil, fmt.Errorf("an App grant is pinned at head %s, but the head commit's committer date could "+
			"not be read (%w) — whether that review postdates the head commit cannot be established, and a "+
			"forge can re-anchor an older review onto a newer head (#3093)", short(a.head), err)
	}
	if commit == nil {
		commit = &forge.RepoCommit{}
	}
	at := change.CommitTime(commit.CommittedDate)
	if at.IsZero() {
		return nil, kit.Unverifiable(fmt.Sprintf("an App grant is pinned at head %s, but the head commit "+
			"reports no readable committer date (%q) — whether that review postdates the head commit cannot be "+
			"established (#3093)", short(a.head), commit.CommittedDate), errors.New("head commit date unreadable"))
	}
	return slices.DeleteFunc(slices.Clone(reviews), func(r forge.Review) bool {
		moved := grants(r) && change.Predates(r, at)
		if moved {
			fmt.Fprintf(os.Stderr, "deskpost: NOTE: ignoring the App's %s review reported at head %s — it was "+
				"submitted %s, BEFORE the head commit's committer date %s, so the forge re-anchored it from an "+
				"older head and it verifies nothing at this one (#3093)\n",
				r.State, short(a.head), r.SubmittedAt, at.UTC().Format(time.RFC3339))
		}
		return moved
	}), nil
}

func comparable(body string) string {
	return strings.TrimSpace(change.WithoutOnBehalfOf(strings.ReplaceAll(body, "\r\n", "\n")))
}

// findRecorded looks for this very verdict among the reviews: at is its last index, or -1. why says which review it is,
// or which reviews come close.
func (a *act) findRecorded(reviews []forge.Review) (at int, why string) {
	at = -1
	unreadable, distinct := 0, 0
	var firstDistinct int64
	first := ""
	for i, r := range reviews {
		if !byReviewer(r) || r.CommitID != a.wantHead || r.State != a.shape.state {
			continue
		}
		lane, err := laneOfVerdict(r.Body)
		switch {
		case err != nil:
			unreadable++
		case lane != a.shape.kind:
		case comparable(r.Body) == comparable(string(a.body)):
			if at = i; first == "" {
				first = fmt.Sprintf("same verdict kind (%s) with an IDENTICAL body already recorded at this head (review id %d by %s)",
					lane, r.ID, r.Author.Login)
			}
		default:
			if distinct++; distinct == 1 {
				firstDistinct = r.ID
			}
		}
	}
	if at >= 0 {
		return at, first
	}
	var parts []string
	if distinct > 0 {
		parts = append(parts, fmt.Sprintf("%d %s %s review(s) by %s at head %s carry a DIFFERENT body (e.g. review id %d). This body "+
			"is being POSTED as a distinct review — a second lane's findings must not be swallowed by "+
			"an earlier lane's same-shaped verdict (#518). If this was meant as a retry, "+
			"the body changed between attempts; check the thread for a duplicate.",
			distinct, a.shape.kind, a.shape.state, reviewerName(), short(a.wantHead), firstDistinct))
	}
	if unreadable > 0 {
		parts = append(parts, fmt.Sprintf("%d review(s) by %s at head %s carry NO READABLE verdict kind. This %s verdict is being "+
			"POSTED anyway — an unreadable body must not suppress a different verdict, and a "+
			"dropped retraction is worse than a duplicate (#238, #239). If it turns "+
			"out to be a duplicate it cannot be retracted; check the thread.",
			unreadable, reviewerName(), short(a.wantHead), a.shape.kind))
	}
	return at, strings.Join(parts, " ALSO: ")
}
