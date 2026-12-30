package poll

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/record"
)

func (it item) converted() bool { return it.check.ConvertedFrom != "" }

// run is what is known of one VerifyRun, from the cluster or, once that object is gone,
// from its record.
type run struct {
	name    string
	spec    v1alpha1.VerifyRunSpec // Check may be empty
	checkID string
	outcome credit.Outcome
	open    bool // it will still give an answer by itself
	retries bool // held on a missing input: the controller tries again by itself
	created time.Time
	pos     int
}

func (r run) commit() string  { return r.spec.Sources[0].Commit }
func (r run) repo() string    { return r.spec.Sources[0].Repo }
func (r run) completed() bool { return !r.open && r.outcome.Completed() }

func fromCluster(o v1alpha1.VerifyRun) run {
	return run{name: o.Name, spec: o.Spec, checkID: o.Spec.Check.ID, outcome: o.Status.Outcome, created: o.CreationTimestamp.Time,
		open:    o.Status.Phase != v1alpha1.PhaseDone && o.Status.Phase != v1alpha1.PhaseHeld,
		retries: o.Status.Phase == v1alpha1.PhaseHeld && o.Status.NotBefore != nil}
}

func fromRecord(st record.Statement) (run, bool) {
	p := st.Predicate
	r := run{name: p.Run.Name, checkID: p.CheckID, outcome: p.Outcome,
		spec: v1alpha1.VerifyRunSpec{SpecDigest: p.SpecDigest, Image: p.Image, Purpose: p.Purpose, Attempt: p.Attempt,
			Delivery: v1alpha1.Delivery{Base: p.DeliveryBase, Head: p.DeliveryHead}}}
	r.created, _ = time.Parse(time.RFC3339, p.StartedAt)
	for _, s := range st.Subject {
		if repo, ok := strings.CutPrefix(s.Name, "git:"); ok {
			r.spec.Sources = append(r.spec.Sources, v1alpha1.ResolvedSource{Repo: repo, Commit: s.Digest["gitCommit"]})
		}
	}
	return r, len(r.spec.Sources) > 0
}

// want is a run that should exist. With again set it repeats exactly those inputs.
type want struct {
	item    item
	purpose credit.Purpose
	commit  string
	attempt int32
	again   *v1alpha1.VerifyRunSpec
	snap    *snapshot
	object  *v1alpha1.VerifyRun
}

// inOrder is the order of priority: after a merge, then drift, then backfill; within one
// of these, runs that settle a contradiction first; then by check, main before base.
func inOrder(a, b want) int {
	first := func(yes bool) int {
		if yes {
			return 0
		}
		return 1
	}
	return cmp.Or(cmp.Compare(a.purpose.Rank(), b.purpose.Rank()), first(a.again != nil)-first(b.again != nil),
		cmp.Compare(a.item.check.ID, b.item.check.ID), first(!a.purpose.AtBase())-first(!b.purpose.AtBase()))
}

// decide returns the runs a check needs now. It has no memory: the answer follows from
// main, the check, and the runs that exist.
func decide(ctx context.Context, s *snapshot, it item, runs []run, now time.Time, sweep, repeat time.Duration) ([]want, error) {
	runs = slices.DeleteFunc(slices.Clone(runs), func(r run) bool { return r.spec.SpecDigest != it.digest })
	var wants []want
	if w := baseSide(it, runs, now, sweep); w != nil {
		wants = append(wants, *w)
	}
	w, err := mainSide(ctx, s, it, runs, now, sweep, repeat)
	if err != nil {
		return nil, err
	}
	if w != nil {
		wants = append(wants, *w)
	}
	for i := range wants {
		wants[i].item, wants[i].snap = it, s
	}
	return wants, nil
}

// nextAttempt keeps a deliberate repeat apart from the runs that have the same inputs.
func nextAttempt(runs []run, d v1alpha1.Delivery, p credit.Purpose, commit string) (n int32) {
	for _, r := range runs {
		if r.spec.Delivery == d && r.spec.Purpose == p && r.commit() == commit {
			n = max(n, r.spec.Attempt+1)
		}
	}
	return n
}

// baseSide asks for the one run at the delivery base, unless there is an answer.
func baseSide(it item, runs []run, now time.Time, sweep time.Duration) *want {
	base := it.delivery.Base
	if it.check.Discriminates != "base" || base == "" {
		return nil
	}
	purpose := credit.PostmergeBase
	if it.converted() {
		purpose = credit.BackfillBase
	}
	for _, r := range runs {
		p := r.spec.Purpose
		if !p.AtBase() || it.converted() != (p == credit.BackfillBase) || r.spec.Delivery.Base != base {
			continue
		}
		mine := r.spec.Delivery.Head == it.delivery.Head
		switch {
		case r.completed() && (mine || r.outcome != credit.Fail):
			return nil // an answer: a FAIL for this delivery, or one that blocks every head
		case mine && (r.open || r.retries):
			return nil
		case p != purpose || !mine || r.completed():
		case r.outcome == credit.Spec || now.Sub(r.created) < sweep:
			return nil
		}
	}
	return &want{purpose: purpose, commit: base, attempt: nextAttempt(runs, it.delivery, purpose, base)}
}

// mainSide asks for a run on main when there is no answer yet, when the answer is in
// doubt, and when a file the check depends on changed. A check whose last answer is not the PASS
// it needs is also tried once per sweep, and a proven one once per repeat, if that is set.
func mainSide(ctx context.Context, s *snapshot, it item, all []run, now time.Time, sweep, repeat time.Duration) (*want, error) {
	var runs []run
	passed := false
	fresh := credit.Postmerge
	if it.converted() {
		fresh = credit.BackfillMain
	}
	for _, r := range all {
		if !r.spec.Purpose.OnMain() || r.spec.Delivery != it.delivery {
			continue
		}
		pos, ok := s.history.Position(r.commit())
		if !ok {
			if s.where(ctx, r.commit()) == ahead {
				return nil, nil // the forge showed us an older main than before; wait for it
			}
			continue // that commit is not on main, so this run says nothing about main
		}
		if r.open {
			return nil, nil
		}
		r.pos = pos
		runs = append(runs, r)
		passed = passed || r.outcome == credit.Pass && r.spec.Purpose == fresh
	}
	purpose := fresh
	if passed {
		purpose = credit.Drift
	}
	today := &want{purpose: purpose, commit: s.tip, attempt: nextAttempt(all, it.delivery, purpose, s.tip)}
	if len(runs) == 0 {
		return today, nil
	}
	slices.SortFunc(runs, func(a, b run) int {
		return cmp.Or(a.pos-b.pos, a.created.Compare(b.created), cmp.Compare(a.spec.Attempt, b.spec.Attempt), cmp.Compare(a.name, b.name))
	})
	last := runs[len(runs)-1]
	touched, _, err := s.touched(ctx, it.check, last.commit(), s.tip)
	if err != nil {
		return nil, err
	}
	due := now.Sub(last.created) >= sweep
	if !last.completed() && (last.outcome == credit.Spec || !touched && !due) {
		return nil, nil // it gave no answer; try again later, or with a corrected spec
	}
	v := verdicts(runs)
	if len(v) == 0 {
		return today, nil
	}
	answer := v[len(v)-1]
	if answer.same < credit.StableRuns {
		doubt, err := inDoubt(ctx, s, it.check, v)
		if err != nil {
			return nil, err
		}
		if doubt {
			spec := answer.run.spec
			return &want{purpose: spec.Purpose, commit: answer.commit, again: &spec,
				attempt: nextAttempt(all, it.delivery, spec.Purpose, answer.commit)}, nil
		}
	}
	if passed && answer.outcome == credit.Pass {
		due = repeat > 0 && now.Sub(last.created) >= repeat
	}
	if touched || due && last.commit() != s.tip && answer.outcome != credit.Unstable || !last.completed() {
		return today, nil
	}
	return nil, nil
}

// atCommit sums up the completed runs at one commit of main.
type atCommit struct {
	commit  string
	outcome credit.Outcome // PASS, FAIL or UNSTABLE
	same    int            // runs with the inputs of the last one
	run     run            // the last one
}

func verdicts(runs []run) (out []atCommit) {
	for i, r := range runs {
		if !r.completed() {
			continue
		}
		o := credit.Fail
		if r.outcome == credit.Pass || r.outcome == credit.Unstable {
			o = r.outcome
		}
		same := 0
		for _, q := range runs[:i+1] {
			if q.completed() && q.spec.SameInputs(r.spec) {
				same++
			}
		}
		if n := len(out); n > 0 && out[n-1].commit == r.commit() {
			if out[n-1].outcome != o {
				o = credit.Unstable
			}
			out[n-1] = atCommit{r.commit(), o, same, r}
			continue
		}
		out = append(out, atCommit{r.commit(), o, same, r})
	}
	return out
}

// inDoubt reports whether the last answer contradicts what the check said before, so
// that it has to be repeated at the same inputs: a FAIL straight after a PASS, a PASS
// after a FAIL that nothing the check depends on explains, and any PASS of a check known
// to be unstable.
func inDoubt(ctx context.Context, s *snapshot, c v1alpha1.Check, v []atCommit) (bool, error) {
	unstable := false
	for _, x := range v[:len(v)-1] {
		switch {
		case x.outcome == credit.Unstable:
			unstable = true
		case x.outcome == credit.Pass && x.same >= credit.StableRuns:
			unstable = false
		}
	}
	last := v[len(v)-1]
	if last.outcome == credit.Pass && unstable {
		return true, nil
	}
	if len(v) < 2 || last.outcome == credit.Unstable {
		return false, nil
	}
	before := v[len(v)-2]
	if last.outcome == credit.Fail {
		return before.outcome == credit.Pass, nil
	}
	if before.outcome != credit.Fail {
		return false, nil
	}
	touched, known, err := s.touched(ctx, c, before.commit, last.commit)
	return known && !touched, err
}

// touched reports whether a path the check depends on differs between two commits.
// known is false for a check that names no trigger: then only a changed pin shows.
func (s *snapshot) touched(ctx context.Context, c v1alpha1.Check, from, to string) (yes, known bool, err error) {
	known = len(c.Triggers) > 0
	globs := slices.Clone(c.Triggers)
	for _, src := range c.Sources {
		if file, ok := strings.CutPrefix(src.At, "pin:"); ok {
			globs = append(globs, file)
		}
	}
	if len(globs) == 0 {
		return false, false, nil
	}
	paths, err := s.paths(ctx, from, to)
	if err != nil {
		return false, false, err
	}
	for _, g := range globs {
		if slices.ContainsFunc(paths, glob(g).MatchString) {
			return true, known, nil
		}
	}
	return false, known, nil
}

var globToken = regexp.MustCompile(`\*\*/|\*\*|\*|\?|[^*?]+`)

// glob compiles a trigger: * and ? stay inside one path element, ** does not.
func glob(pattern string) *regexp.Regexp {
	return regexp.MustCompile("^" + globToken.ReplaceAllStringFunc(pattern, func(t string) string {
		switch t {
		case "**/":
			return "(?:.*/)?"
		case "**":
			return ".*"
		case "*":
			return "[^/]*"
		case "?":
			return "[^/]"
		}
		return regexp.QuoteMeta(t)
	}) + "$")
}
