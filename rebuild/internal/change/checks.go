package change

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/rebuild/internal/forge"
)

// Check is a check run, or a commit status when IsStatus.
type Check struct {
	forge.CheckRun
	State, CreatedAt string
	IsStatus         bool
}

type CheckColour int

const (
	CheckGreen CheckColour = iota
	CheckPending
	CheckRed
)

// LatestChecks gives the latest run under each name at a head; those without a name are all given.
func LatestChecks(at *forge.ChecksAtHead) (out []Check) {
	var all []Check
	for _, s := range at.Statuses {
		all = append(all, Check{CheckRun: forge.CheckRun{Name: s.Context}, State: s.State, CreatedAt: s.CreatedAt, IsStatus: true})
	}
	for _, r := range at.CheckRuns {
		all = append(all, Check{CheckRun: r})
	}
	return Latest(all, func(a, b Check) bool { return true })
}

// Latest keeps the latest of the checks that have the same name and that same also holds to be one.
func Latest(all []Check, same func(a, b Check) bool) (out []Check) {
	for _, c := range all {
		i := slices.IndexFunc(out, func(o Check) bool { return o.Name != "" && o.Name == c.Name && same(o, c) })
		if i < 0 {
			out = append(out, c)
		} else if c.Recency() > out[i].Recency() {
			out[i] = c
		}
	}
	return out
}

func (c Check) Label() string {
	if c.Name == "" {
		return "(unnamed check)"
	}
	return c.Name
}

// Recency orders the runs of one check by their text; the forge writes every time the same way.
func (c Check) Recency() string {
	for _, t := range []string{c.CompletedAt, c.StartedAt, c.CreatedAt} {
		if t != "" {
			return t
		}
	}
	return ""
}

func GreenConclusion(s string) bool {
	return slices.Contains([]string{"success", "neutral", "skipped"}, norm(s))
}

// Judge says what one check shows, and why.
func (c Check) Judge() (CheckColour, string) {
	switch state := norm(c.State); {
	case c.Conclusion != "" && GreenConclusion(c.Conclusion):
		return CheckGreen, norm(c.Conclusion)
	case c.Conclusion != "":
		return CheckRed, norm(c.Conclusion)
	case c.State != "" && state == "success":
		return CheckGreen, "state " + state
	case c.State != "" && (state == "pending" || state == "expected"):
		return CheckPending, "state " + state
	case c.State != "":
		return CheckRed, "state " + state
	case norm(c.Status) == "completed":
		return CheckPending, "completed with no conclusion"
	case norm(c.Status) == "":
		return CheckPending, "no status reported"
	}
	return CheckPending, "status " + norm(c.Status)
}

// PendingSuites describes the check suites that hold a merge: not concluded, of an app that has reported runs.
func PendingSuites(suites []forge.CheckSuite) (held []string) {
	or := func(v, none string) string {
		if strings.TrimSpace(v) == "" {
			return none
		}
		return v
	}
	for _, s := range suites {
		concluded := norm(s.Status) == "completed" && strings.TrimSpace(s.Conclusion) != ""
		if concluded || strings.TrimSpace(s.App) == "" ||
			!slices.ContainsFunc(suites, func(o forge.CheckSuite) bool { return o.App == s.App && o.RunCount > 0 }) {
			continue
		}
		held = append(held, fmt.Sprintf("%s suite %s %s, %d run(s), created %s", s.App, or(s.ID, "(none)"),
			or(strings.TrimSpace(s.Status), "no status"), s.RunCount, or(s.CreatedAt, "(none)")))
	}
	slices.Sort(held)
	return held
}

// CommitTime reads a commit's date; one that cannot be read is zero.
func CommitTime(date string) time.Time {
	t, _ := readTime(date)
	return t
}

// Predates reports a review given before the head commit existed, which the forge has moved to that head, or one
// whose time cannot be read.
func Predates(review forge.Review, head time.Time) bool {
	at, err := readTime(review.SubmittedAt)
	return err != nil || head.IsZero() || at.Before(head)
}
