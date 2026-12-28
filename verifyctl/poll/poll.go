// Package poll finds the work: it compares each repository's main, its delivered briefs
// and their checks with the runs that exist, and creates the runs that are missing.
//
// It keeps nothing in memory that matters. A run's name is the hash of its inputs, so a
// poller that is killed at any point, or that sees the cluster late, can only repeat a
// creation that the API server refuses.
package poll

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/check"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/record"
)

// Poller creates the runs that are missing.
type Poller struct {
	Client    client.Client // must read live; nil plans from the records alone
	Namespace string
	Forge     *Forge
	Repos     []string
	Images    map[string]string // runner image name: reference pinned by digest
	Records   func() ([]record.Statement, error)
	MaxOpen   int           // runs that may be unfinished at once
	Every     time.Duration // between two polls
	Sweep     time.Duration // how long a check without a PASS waits for its next try
	Repeat    time.Duration // how old the PASS of a proven check may get; 0 leaves it alone
	Pause     time.Duration // how long a run lost to the infrastructure keeps its place
	Now       func() time.Time
}

// CheckReport is what the records prove about one check today.
type CheckReport struct {
	Check  string       `json:"check"`
	State  credit.State `json:"state"`
	Reason string       `json:"reason"`
}

// BriefReport is what they prove about a brief, every row of its Verify table counted.
type BriefReport struct {
	State  credit.State `json:"state"`
	Reason string       `json:"reason"`
}

// Report says what one poll saw in one repository. When Error is set the poller could
// not look, and every other field means nothing.
type Report struct {
	Repo        string                 `json:"repo"`
	Error       string                 `json:"couldNotLook,omitempty"`
	Main        string                 `json:"main,omitempty"`
	Undelivered int                    `json:"undelivered"` // briefs with checks and no delivery file
	Briefs      map[string]BriefReport `json:"briefs,omitempty"`
	Checks      []CheckReport          `json:"checks,omitempty"`
	Refused     map[string]string      `json:"refused,omitempty"` // file, brief or check: why nothing is run for it
	Wanted      int                    `json:"wanted"`
	Runs        []string               `json:"runs,omitempty"` // created now, or to be created when there is no cluster
}

// Poll looks at every repository once and creates what is missing, up to the limit. The
// error is not nil when any part of the source could not be read.
func (p *Poller) Poll(ctx context.Context) ([]*Report, error) {
	reports, wants, room, err := p.look(ctx)
	if reports == nil {
		return nil, fmt.Errorf("could not look: %w", err)
	}
	for _, w := range wants {
		if room <= 0 || ctx.Err() != nil {
			break
		}
		if p.Client != nil {
			if e := p.Client.Create(ctx, w.object); e != nil && !apierrors.IsAlreadyExists(e) {
				return list(reports), errors.Join(err, fmt.Errorf("create %s: %w", w.object.Name, e))
			}
		}
		report := reports[w.snap.repo]
		report.Runs = append(report.Runs, fmt.Sprintf("%s %s %s@%s attempt %d", w.object.Name, w.item.check.ID, w.purpose, w.commit, w.attempt))
		room--
	}
	return list(reports), errors.Join(err, ctx.Err())
}

func list(m map[string]*Report) []*Report {
	var out []*Report
	for _, k := range slices.Sorted(maps.Keys(m)) {
		out = append(out, m[k])
	}
	return out
}

func (r *Report) refuse(what string, err error) {
	if r.Refused == nil {
		r.Refused = map[string]string{}
	}
	r.Refused[what] = err.Error()
}

// look reads the runs and records before the repositories, so that no run can be at a
// newer main than the one it is compared with. The runs come before the records, because a
// run names its record only once that is stored.
func (p *Poller) look(ctx context.Context) (map[string]*Report, []want, int, error) {
	now := p.Now()
	objs := &v1alpha1.VerifyRunList{}
	if p.Client != nil {
		if err := p.Client.List(ctx, objs, client.InNamespace(p.Namespace)); err != nil {
			return nil, nil, 0, fmt.Errorf("the runs: %w", err)
		}
	}
	statements, err := p.Records()
	if err != nil {
		return nil, nil, 0, fmt.Errorf("the records: %w", err)
	}
	if err := complete(objs.Items, statements); err != nil {
		return nil, nil, 0, fmt.Errorf("the records: %w", err)
	}
	recs := map[string][]credit.Record{} // by subject repository
	for _, s := range statements {
		r, err := s.Credit()
		if err != nil {
			return nil, nil, 0, fmt.Errorf("the records: %w", err)
		}
		if o, ok := fromRecord(s); ok {
			recs[o.repo()] = append(recs[o.repo()], r)
		}
	}
	runs, open, err := p.runs(objs.Items, statements, now)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("the runs: %w", err)
	}

	reports := map[string]*Report{}
	resolve := newResolver(p.Forge)
	var wants []want
	var errs []error
	for _, repo := range p.Repos {
		report := &Report{Repo: repo}
		reports[repo] = report
		snap, err := p.Forge.look(ctx, repo)
		if err != nil {
			report.Error = err.Error()
			errs = append(errs, fmt.Errorf("could not look at %s: %w", repo, err))
			continue
		}
		report.Main = snap.tip
		briefs := snap.briefs(report)
		blocked := map[string]string{} // check: why a run it needs cannot be made
		stop := func(id, what string, err error) {
			report.refuse(id+what, err)
			blocked[id] = err.Error()
			if errors.Is(err, errLook) {
				errs = append(errs, fmt.Errorf("%s: %s: %w", repo, id, err))
			}
		}
		for _, b := range briefs {
			for _, it := range b.items {
				if it.refused != nil {
					continue
				}
				id := it.check.ID
				needed, err := decide(ctx, snap, it, runs[repo+" "+id], now, p.Sweep, p.Repeat)
				if err != nil {
					stop(id, "", fmt.Errorf("%w: %w", errLook, err))
					continue
				}
				report.Wanted += len(needed)
				for _, w := range needed {
					if w.object, err = p.build(ctx, resolve, w); err != nil {
						stop(id, " "+string(w.purpose), err)
						continue
					}
					wants = append(wants, w)
				}
			}
		}
		states(ctx, snap, briefs, blocked, recs[repo], p.Repeat > 0, report)
	}
	slices.SortStableFunc(wants, inOrder)
	return reports, wants, p.MaxOpen - open, errors.Join(errs...)
}

// complete refuses a store without a record that a run names. What is missing may be the
// FAIL that takes a credit away.
func complete(objs []v1alpha1.VerifyRun, statements []record.Statement) error {
	stored := map[string]bool{}
	for _, s := range statements {
		stored[s.Digest] = true
	}
	var errs []error
	for _, o := range objs {
		if d := o.Status.RecordDigest; d != "" && !stored[d] {
			errs = append(errs, fmt.Errorf("run %s names record %s, which is not in the store", o.Name, d))
		}
	}
	return errors.Join(errs...)
}

// runs merges the cluster's runs with the records of runs that are no longer there, and
// counts those that take up room. The keys are the subject repository and the check.
func (p *Poller) runs(objs []v1alpha1.VerifyRun, statements []record.Statement, now time.Time) (map[string][]run, int, error) {
	byName := map[string]run{}
	for _, st := range statements {
		r, ok := fromRecord(st)
		if !ok {
			return nil, 0, fmt.Errorf("the record of %s names no source commit", st.Predicate.Run.Name)
		}
		// A run held on a missing input leaves a record, and another one when it ends.
		if have, seen := byName[r.name]; !seen || !have.completed() {
			byName[r.name] = r
		}
	}
	open := 0
	for _, o := range objs {
		if len(o.Spec.Sources) == 0 {
			continue
		}
		r := fromCluster(o)
		byName[r.name] = r
		// During an outage every run ends INFRA within minutes. Those runs keep their
		// place for a while, or the poller would burn the whole backlog.
		held := meta.FindStatusCondition(o.Status.Conditions, v1alpha1.ConditionHeld)
		if r.open || r.outcome == credit.Infra && held != nil && now.Sub(held.LastTransitionTime.Time) < p.Pause {
			open++
		}
	}
	out := map[string][]run{}
	for _, r := range byName {
		key := r.repo() + " " + r.checkID
		out[key] = append(out[key], r)
	}
	return out, open, nil
}

// build makes the object for one wanted run, with every source at an exact commit.
func (p *Poller) build(ctx context.Context, resolve *resolver, w want) (*v1alpha1.VerifyRun, error) {
	o := &v1alpha1.VerifyRun{}
	o.Namespace = p.Namespace
	if w.again != nil {
		o.Spec = *w.again.DeepCopy()
	} else {
		image, ok := p.Images[w.item.check.Image]
		if !ok {
			return nil, fmt.Errorf("no digest is configured for image %q", w.item.check.Image)
		}
		sources, err := resolve.sources(ctx, w.snap, w.item.check, w.commit)
		if err != nil {
			return nil, err
		}
		o.Spec = v1alpha1.VerifyRunSpec{SpecDigest: w.item.digest, Image: image, Sources: sources, Delivery: w.item.delivery, Purpose: w.purpose}
	}
	o.Spec.Check, o.Spec.Attempt = w.item.check, w.attempt
	var err error
	if o.Name, err = check.Name(o.Spec); err != nil {
		return nil, err
	}
	return o, check.Validate(o.Name, o.Spec)
}

// states derives what the records prove, with main's history to order them.
func states(ctx context.Context, s *snapshot, briefs []*brief, blocked map[string]string, recs []credit.Record, repeats bool, report *Report) {
	off := map[string]bool{} // commits of runs on main that main does not have
	for _, r := range recs {
		if _, ok := s.history.Position(r.Commit); !ok && r.Purpose.OnMain() {
			off[r.Commit] = true
		}
	}
	var gone []string
	for commit := range off {
		if s.where(ctx, commit) == dropped {
			gone = append(gone, commit)
		}
	}
	history := s.history
	if len(gone) > 0 {
		history = credit.NewHistory(s.commits, gone)
	}
	byCheck := map[string][]credit.Record{}
	for _, r := range recs {
		if _, ok := s.history.Position(r.Commit); !ok && r.Purpose.AtBase() && r.Outcome == credit.Fail {
			continue // a FAIL at a commit that main never had says nothing about the change
		}
		byCheck[r.CheckID] = append(byCheck[r.CheckID], r)
	}
	report.Briefs = map[string]BriefReport{}
	for _, b := range briefs {
		whole := credit.Brief{Rows: b.rows, Unconverted: b.listed, Problems: b.problems}
		var records []credit.Record
		oldest, owed := "", []string{}
		for _, it := range b.items {
			c := credit.Check{ID: it.check.ID, SpecDigest: it.digest, DeliveryBase: it.delivery.Base, DeliveryHead: it.delivery.Head,
				Converted: it.converted(), GuardReason: it.check.GuardReason, Main: history, RowDigest: it.check.RowDigest, Amended: it.check.Amended != "", Differs: it.differs, Blocked: blocked[it.check.ID]}
			st, why := credit.Derive(c, byCheck[c.ID])
			for _, more := range []string{c.Blocked, refusal(it)} {
				if more != "" {
					why += "; " + more
				}
			}
			if it.refused != nil {
				st = credit.NotVerified
			}
			at, unanswered := lastPass(s.history, c, byCheck[c.ID])
			if st == credit.Verified && unanswered != "" {
				why += "; a run is owed since " + unanswered + ", where the last one gave no answer"
				owed = append(owed, it.row())
			}
			if st == credit.Verified && !repeats {
				why += "; it last passed at " + at + notRepeated
				pos, _ := s.history.Position(at)
				if old, ok := s.history.Position(oldest); !ok || pos < old {
					oldest = at
				}
			}
			report.Checks = append(report.Checks, CheckReport{Check: c.ID, State: st, Reason: why})
			whole.Checks = append(whole.Checks, c)
			records = append(records, byCheck[c.ID]...)
		}
		st, why := credit.DeriveBrief(whole, records)
		if st == credit.Verified && oldest != "" {
			why += "; every check passed at " + oldest + " or later" + notRepeated
		}
		if st == credit.Verified && len(owed) > 0 {
			why += "; owed a run that gives an answer: " + strings.Join(owed, ", ")
		}
		report.Briefs[b.id] = BriefReport{st, why}
	}
}

// notRepeated goes with a PASS that nothing makes younger.
const notRepeated = ", and age alone does not repeat it, so a later break may not show here"

// lastPass is the latest commit of main at which c passed for its delivery, and the first
// one after it where a run gave no answer.
func lastPass(h *credit.History, c credit.Check, records []credit.Record) (commit, unanswered string) {
	at := func(r credit.Record) int {
		pos, ok := h.Position(r.Commit)
		if !ok || !r.Purpose.OnMain() || r.SpecDigest != c.SpecDigest || r.DeliveryBase != c.DeliveryBase || r.DeliveryHead != c.DeliveryHead {
			return -1
		}
		return pos
	}
	last, first := -1, -1
	for _, r := range records {
		if pos := at(r); pos > last && r.Outcome == credit.Pass {
			commit, last = r.Commit, pos
		}
	}
	for _, r := range records {
		if pos := at(r); pos > last && !r.Outcome.Completed() && (first < 0 || pos < first) {
			unanswered, first = r.Commit, pos
		}
	}
	return commit, unanswered
}

func refusal(it item) string {
	if it.refused == nil {
		return ""
	}
	return it.refused.Error()
}

// Start polls until the context ends. The manager runs it only while it holds the lease.
func (p *Poller) Start(ctx context.Context) error {
	l := log.FromContext(ctx).WithName("poll")
	said := map[string]BriefReport{}
	for {
		reports, err := p.Poll(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			l.Error(err, "this poll is not complete; what is missing was not looked at, not found empty")
		}
		for _, r := range reports {
			if r.Error != "" {
				continue
			}
			count := map[credit.State]int{}
			for _, id := range slices.Sorted(maps.Keys(r.Briefs)) {
				b := r.Briefs[id]
				count[b.State]++
				if said[r.Repo+" "+id] != b {
					said[r.Repo+" "+id] = b
					l.Info("brief", "repo", r.Repo, "brief", id, "state", b.State, "reason", b.Reason)
				}
			}
			l.Info("looked", "repo", r.Repo, "main", r.Main, "briefs", count, "undelivered", r.Undelivered, "wanted", r.Wanted, "created", r.Runs, "refused", r.Refused)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(p.Every):
		}
	}
}
