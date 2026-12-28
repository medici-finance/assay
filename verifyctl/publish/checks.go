package publish

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/record"
	"github.com/medici-finance/assay/verifyctl/token"
)

const (
	externalID = "verifyctl/v1" // tells our Check Run from another holder of the same App
	maxLines   = 300            // keeps the summary under GitHub's 65,535 characters
	perCycle   = 50             // commits looked at in one pass, so that reads stay bounded too
)

// Result is the part of a published record that a Check Run depends on.
type Result struct {
	digest       string
	repo, commit string // where it is shown
	inputs       string // the same for deliberate reruns at the same inputs
	pair         string // the same for a check's runs before and after one change
	outcome      credit.Outcome
	wantFail     bool // the run used the code from before the change
	needsBase    bool // a PASS here means nothing until the run before the change FAILs
	attempt, try int32
	rank         int
}

// NewResult reads a verified statement. A run at the delivery base is shown on the
// delivery's own commit: that is the change it says something about.
func NewResult(digest string, st record.Statement) (Result, error) {
	p := st.Predicate
	if len(st.Subject) < 2 || !strings.HasPrefix(st.Subject[1].Name, "git:") || !slices.Contains(credit.Outcomes, p.Outcome) || !slices.Contains(credit.Purposes, p.Purpose) {
		return Result{}, fmt.Errorf("record %s names no source, or an unknown outcome or purpose", digest)
	}
	r := Result{digest: digest, repo: strings.TrimPrefix(st.Subject[1].Name, "git:"), commit: p.SubjectCommit, outcome: p.Outcome, attempt: p.Attempt, try: p.Try}
	r.wantFail = p.Purpose.AtBase() || p.Purpose == credit.Author && p.Discriminates == "base"
	r.needsBase = p.Purpose == credit.PremergeHead && p.Discriminates == "base"
	if p.Purpose.AtBase() || p.Purpose == credit.Author {
		r.commit = p.DeliveryHead
	}
	if r.commit == "" {
		return Result{}, fmt.Errorf("record %s names no commit", digest)
	}
	r.pair = strings.Join([]string{p.CheckID, p.SpecDigest, p.DeliveryBase, p.DeliveryHead}, "\n")
	r.inputs = r.pair + "\n" + string(p.Purpose)
	for _, s := range st.Subject[1:] {
		r.inputs += "\n" + s.Name + "@" + s.Digest["gitCommit"]
	}
	switch p.Purpose {
	case credit.Postmerge, credit.PostmergeBase:
		r.rank = 1
	case credit.Drift:
		r.rank = 2
	case credit.BackfillBase, credit.BackfillMain:
		r.rank = 3
	}
	return r, nil
}

func (r Result) wanted() bool {
	if r.wantFail {
		return r.outcome == credit.Fail
	}
	return r.outcome == credit.Pass
}

// worst orders outcomes for the title; the first is the most serious.
var worst = []credit.Outcome{credit.Fail, credit.NonDiscriminating, credit.Spec, credit.Unstable, credit.Dispute, credit.Input, credit.Infra, credit.Pass}

func (r Result) severity() int {
	if r.wanted() {
		return len(worst)
	}
	return slices.Index(worst, r.outcome)
}

// supersedes picks one of two runs at the same inputs: one that gave an answer over one
// that did not, then the worse answer, so that rerunning until it passes changes nothing.
func (r Result) supersedes(o Result) bool {
	if a, b := r.outcome.Completed(), o.outcome.Completed(); a != b {
		return a
	} else if a && r.severity() != o.severity() {
		return r.severity() < o.severity()
	}
	return cmp.Or(cmp.Compare(r.attempt, o.attempt), cmp.Compare(r.try, o.try), cmp.Compare(r.digest, o.digest)) > 0
}

// checkRun is the part of GitHub's Check Run object that we set.
type checkRun struct {
	Name       string `json:"name,omitempty"`
	HeadSHA    string `json:"head_sha,omitempty"`
	ExternalID string `json:"external_id,omitempty"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	Output     struct {
		Title   string `json:"title"`
		Summary string `json:"summary"`
	} `json:"output"`
}

func (c checkRun) sum() string {
	h := sha256.Sum256(fmt.Appendf(nil, "%q", []string{c.Status, c.Conclusion, c.Output.Title, c.Output.Summary}))
	return hex.EncodeToString(h[:])
}

type board struct {
	repo, commit string
	rank         int
	results      []Result
}

// boards groups results by the commit they are shown on, most urgent first.
func boards(results []Result) []*board {
	by := map[string]*board{}
	latest := map[string]Result{}
	for _, r := range results {
		k := r.repo + "@" + r.commit + "\n" + r.inputs
		if o, ok := latest[k]; !ok || r.supersedes(o) {
			latest[k] = r
		}
	}
	for _, r := range latest {
		k := r.repo + "@" + r.commit
		if by[k] == nil {
			by[k] = &board{repo: r.repo, commit: r.commit, rank: r.rank}
		}
		by[k].rank = min(by[k].rank, r.rank)
		by[k].results = append(by[k].results, r)
	}
	var all []*board
	for _, b := range by {
		slices.SortFunc(b.results, func(x, y Result) int {
			return cmp.Or(cmp.Compare(x.severity(), y.severity()), cmp.Compare(x.inputs, y.inputs))
		})
		all = append(all, b)
	}
	slices.SortFunc(all, func(x, y *board) int {
		return cmp.Or(cmp.Compare(x.rank, y.rank), cmp.Compare(x.repo, y.repo), cmp.Compare(x.commit, y.commit))
	})
	return all
}

// render writes the Check Run's content. The repository may be public, so nothing from a
// run goes in but its outcome class and a link to its record. A run that was held is
// never shown as passed, nor as neutral, which a required status would accept.
func (b *board) render(recordsURL string) checkRun {
	var c checkRun
	c.Status = "completed"
	baseFailed := map[string]bool{}
	for _, r := range b.results {
		if r.wantFail && r.wanted() {
			baseFailed[r.pair] = true
		}
	}
	passed, waiting := false, false
	for _, r := range b.results {
		if !r.wantFail && r.wanted() {
			passed = true
			waiting = waiting || r.needsBase && !baseFailed[r.pair]
		}
	}
	switch first := b.results[0]; { // the most serious one
	case !first.wanted():
		c.Conclusion, c.Output.Title = "action_required", string(first.outcome)
		if slices.Contains([]credit.Outcome{credit.Fail, credit.NonDiscriminating, credit.Spec, credit.Pass}, first.outcome) {
			c.Conclusion = "failure"
		}
	case waiting || !passed:
		c.Status, c.Output.Title = "in_progress", "Not finished"
	default:
		c.Conclusion, c.Output.Title = "success", string(credit.Pass)
	}

	var after, before []string
	for i, r := range b.results {
		if i == maxLines {
			break
		}
		line := fmt.Sprintf("- %s: [record](%s/%s)", r.outcome, recordsURL, record.RepoPath(r.digest))
		if r.wantFail {
			before = append(before, line)
		} else {
			after = append(after, line)
		}
	}
	s := "The checks that have finished for this commit, each with its signed record. This does not say that every check was run."
	if len(after) > 0 {
		s += "\n\nWith the change:\n" + strings.Join(after, "\n")
	}
	if len(before) > 0 {
		s += "\n\nWithout the change, where FAIL is the wanted outcome:\n" + strings.Join(before, "\n")
	}
	if n := len(b.results) - maxLines; n > 0 {
		s += fmt.Sprintf("\n\n%d more are not listed.", n)
	}
	c.Output.Summary = s
	return c
}

// Checks keeps one Check Run per commit up to date.
type Checks struct {
	API        *token.Client
	Token      func(ctx context.Context, repo string) (token.Token, error)
	Forget     func(repo string) // drops a cached token that GitHub no longer accepts
	AppID      int64
	Name       string
	RecordsURL string   // web address of the records branch
	Repos      []string // the only repositories to post to
	Budget     *Budget
	File       string // what was posted, and where to try again later
	Now        func() time.Time
}

// posted is what we know about one commit's Check Run, or about one repository. Losing
// it costs a lookup, never a second Check Run.
type posted struct {
	ID    int64  `json:"id,omitempty"`
	Sum   string `json:"sum,omitempty"`
	Fails int    `json:"fails,omitempty"`
	Next  int64  `json:"next,omitempty"` // unix time before which it is left alone
}

func (p *posted) failed(now time.Time) {
	p.Fails++
	p.Next = now.Add(min(time.Minute<<min(p.Fails-1, 10), 6*time.Hour)).Unix()
}

// Post brings every commit's Check Run up to date as far as the budget allows. What is
// left over is done by a later call.
func (c *Checks) Post(ctx context.Context, results []Result) error {
	state := map[string]*posted{}
	if err := readJSON(c.File, &state); err != nil {
		return err
	}
	get := func(k string) *posted {
		if state[k] == nil {
			state[k] = &posted{}
		}
		return state[k]
	}
	var errs []error
	stopped := map[string]bool{}
	done := 0
	for _, b := range boards(results) {
		if !slices.ContainsFunc(c.Repos, func(r string) bool { return strings.EqualFold(r, b.repo) }) || stopped[b.repo] {
			continue
		}
		want := b.render(c.RecordsURL)
		repo, st, now := get(b.repo), get(b.repo+"@"+b.commit), c.Now()
		if st.Sum == want.sum() || now.Unix() < st.Next || now.Unix() < repo.Next {
			continue
		}
		if done++; done > perCycle {
			break
		}
		err := c.post(ctx, b, want, st)
		limited, _ := errors.AsType[*token.Error](err)
		switch status := token.Status(err); {
		case err == nil:
			st.Fails, st.Next, repo.Fails, repo.Next = 0, 0, 0, 0
		case errors.Is(err, ErrBudget):
			stopped[b.repo] = true
			errs = append(errs, err)
		case limited != nil && !limited.RetryAt.IsZero():
			return errors.Join(append(errs, err, c.Budget.Hold(limited.RetryAt), writeJSON(c.File, state))...)
		case status == http.StatusUnprocessableEntity || status == http.StatusNotFound && st.ID != 0:
			// This commit or this Check Run is the problem. A Check Run that is gone is looked up again.
			st.ID = 0
			st.failed(now)
			errs = append(errs, err)
		default:
			if status == http.StatusUnauthorized {
				c.Forget(b.repo)
			}
			repo.failed(now)
			stopped[b.repo] = true
			errs = append(errs, err)
		}
		if err := writeJSON(c.File, state); err != nil {
			return errors.Join(append(errs, err)...)
		}
	}
	return errors.Join(errs...)
}

// post updates the commit's Check Run, or creates it after making sure there is none:
// an earlier create may have worked although we never saw the answer.
func (c *Checks) post(ctx context.Context, b *board, want checkRun, st *posted) error {
	t, err := c.Token(ctx, b.repo)
	if err != nil {
		return err
	}
	runs := "/repos/" + b.repo + "/check-runs"
	if st.ID == 0 {
		id, have, err := c.find(ctx, b, t)
		if err != nil {
			return err
		}
		if st.ID = id; id != 0 && have.sum() == want.sum() {
			st.Sum = want.sum()
			return nil
		}
	}
	if err := c.Budget.Take(b.repo); err != nil {
		return err
	}
	var got struct {
		ID int64 `json:"id"`
	}
	if st.ID != 0 {
		err = c.API.Do(ctx, http.MethodPatch, fmt.Sprintf("%s/%d", runs, st.ID), t.Value, want, &got)
	} else {
		want.Name, want.HeadSHA, want.ExternalID = c.Name, b.commit, externalID
		err = c.API.Do(ctx, http.MethodPost, runs, t.Value, want, &got)
	}
	if err != nil {
		return err
	}
	st.ID, st.Sum = got.ID, want.sum()
	return nil
}

// find returns our oldest Check Run on the commit, or 0. If there is ever more than one,
// always taking the oldest keeps us on the same one.
func (c *Checks) find(ctx context.Context, b *board, t token.Token) (id int64, have checkRun, err error) {
	q := url.Values{"check_name": {c.Name}, "filter": {"all"}, "per_page": {"100"}}
	for page := 1; ; page++ {
		q.Set("page", fmt.Sprint(page))
		var got struct {
			Total int `json:"total_count"`
			Runs  []struct {
				checkRun
				ID  int64 `json:"id"`
				App struct {
					ID int64 `json:"id"`
				} `json:"app"`
			} `json:"check_runs"`
		}
		if err := c.API.Do(ctx, http.MethodGet, "/repos/"+b.repo+"/commits/"+b.commit+"/check-runs?"+q.Encode(), t.Value, nil, &got); err != nil {
			return 0, checkRun{}, err
		}
		for _, r := range got.Runs {
			if r.App.ID == c.AppID && r.Name == c.Name && r.ExternalID == externalID && (id == 0 || r.ID < id) {
				id, have = r.ID, r.checkRun
			}
		}
		if len(got.Runs) == 0 || page*100 >= got.Total {
			return id, have, nil
		}
	}
}
