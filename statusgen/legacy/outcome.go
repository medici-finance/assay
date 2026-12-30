package legacy

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
)

// outcome is one verify-outcome record. Its note is prose and is not read.
type outcome struct {
	TS          time.Time `json:"ts"`
	Finished    time.Time `json:"finished"`
	Started     string    `json:"started"`
	Outcome     string    `json:"outcome"`
	SHA         string    `json:"sha"`
	SourceSHA   string    `json:"source_sha"`
	Attestation string    `json:"attestation"`
	Verifier    string    `json:"verifier"`
	Model       string    `json:"verifier_model"`
	Tier        string    `json:"verifier_tier"`
	Tool        string    `json:"tool_version"`
	BlockerKind string    `json:"blocker_kind"`
	BlockerRef  string    `json:"blocker_ref"`
	Rows        []struct {
		Row    any    `json:"row"`
		Result string `json:"result"`
	} `json:"row_results"`
	src string
}

var outcomeWords = map[string]fact.Result{
	"verified": fact.Pass, "pass": fact.Pass, "verify-fail": fact.Fail, "fail": fact.Fail, "blocked": fact.Held,
	"verify-partial-held": fact.Held, "verified-partial-held": fact.Held,
}

func readOutcomes(raw []Outcome) (out []outcome, prob []string) {
	seen := map[string]bool{}
	for _, r := range raw {
		o := outcome{src: r.Src}
		err := json.Unmarshal(r.Raw, &o)
		if err == nil && o.TS.IsZero() {
			err = errors.New("it states no time (ts)")
		}
		if err != nil {
			prob = append(prob, fmt.Sprintf("outcome-unreadable: %s: %v", r.Src, err))
			continue
		}
		if key := o.TS.String() + o.Outcome + o.SHA; !seen[key] {
			seen[key] = true
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, func(a, b outcome) int { return a.at().Compare(b.at()) })
	return out, prob
}

func (o outcome) at() time.Time {
	if !o.Finished.IsZero() {
		return o.Finished.UTC()
	}
	return o.TS.UTC()
}

// started is when the run began, where the record says so and it can be.
func (o outcome) started() time.Time {
	at, err := time.Parse(time.RFC3339, o.Started)
	if at = at.UTC().Truncate(time.Second); err != nil || at.After(o.at()) {
		return time.Time{}
	}
	return at
}

// source is the commit the checks ran on; sha alone may be the commit that landed the record.
func (o outcome) source() string {
	return strings.ToLower(cmp.Or(o.SourceSHA, field(o.Attestation, "source"), o.SHA))
}

// fits reports whether an Evidence run and an outcome record can be one run: the same run
// id, or the same commit and runner within a day. The score prefers the closer reading.
func (o outcome) fits(r *entry) (score int, ok bool) {
	if id := field(o.Attestation, "run"); id != "" && len(r.ids) > 0 {
		return 1000, slices.Contains(r.ids, id)
	}
	if !r.dated || r.who.commit == "" || !agree(r.who.commit, o.source()) && !agree(r.who.commit, o.SHA) {
		return 0, false
	}
	if o.Verifier != "" && r.who.by.Login != "" && !strings.EqualFold(o.Verifier, r.who.by.Login) {
		return 0, false
	}
	if d := o.at().Sub(r.at); d <= -24*time.Hour || d >= 48*time.Hour {
		return 0, false
	}
	if r.verdict == outcomeWords[o.Outcome] {
		score = 5
	}
	said := map[string]fact.Result{}
	for _, x := range o.Rows {
		said[fmt.Sprint(x.Row)] = words[x.Result]
	}
	for _, x := range r.rows {
		if v, ok := said[x.ID]; ok && v == x.Result {
			score++
		} else if ok {
			score--
		}
	}
	return score, true
}

func sameDate(a, b time.Time) bool {
	return a.Truncate(24 * time.Hour).Equal(b.Truncate(24 * time.Hour))
}

// couldBe reports whether nothing that the run and the record both state sets them apart.
func (o outcome) couldBe(r *entry) bool {
	tested := strings.ToLower(cmp.Or(o.SourceSHA, field(o.Attestation, "source")))
	v := outcomeWords[o.Outcome]
	return v != fact.Unknown && r.dated && sameDate(r.at, o.at()) &&
		(len(r.ids) == 0 || field(o.Attestation, "run") == "") &&
		(r.who.commit == "" || tested == "" || agree(r.who.commit, tested)) &&
		(o.Verifier == "" || r.who.by == (fact.Actor{}) || strings.EqualFold(o.Verifier, r.who.by.Login)) &&
		(v == r.verdict || r.verdict == fact.Unknown || r.verdict == fact.Pass && v == fact.Held)
}

func (o outcome) event(id fact.ID) fact.Event {
	e := fact.Event{V: 1, Kind: fact.KRun, Brief: id, At: o.at(), Commit: o.source(), Basis: fact.Imported, Src: o.src}
	if o.Verifier != "" {
		e.By = parseStamp(o.Verifier).by
	}
	e.Run = &fact.Run{Verdict: outcomeWords[o.Outcome], Tool: o.Tool, Model: o.Model, Tier: o.Tier, Blocker: o.blocker(), Started: o.started()}
	for _, r := range o.Rows {
		e.Run.Checks = append(e.Run.Checks, fact.CheckResult{ID: fmt.Sprint(r.Row), Result: words[r.Result]})
	}
	return e
}

// blocker is there whenever the record is a refusal, named or not.
func (o outcome) blocker() *fact.Blocker {
	if v := outcomeWords[o.Outcome]; o.BlockerKind == "" && v != fact.Fail && v != fact.Held {
		return nil
	}
	return &fact.Blocker{Kind: o.BlockerKind, Ref: o.BlockerRef}
}

// merge adds to an Evidence run what only its outcome record knows. Where the two
// disagree the answer further from a pass stands. The rows in only are the record's word alone.
func (o outcome) merge(e *fact.Event) (only, prob []string) {
	e.At, e.DateOnly, e.Basis, e.Mate = o.at(), false, fact.Imported, o.src
	if src := o.source(); agree(e.Commit, src) {
		e.Commit = src
	}
	r := e.Run
	r.Tool, r.Model, r.Tier, r.Blocker = cmp.Or(r.Tool, o.Tool), cmp.Or(o.Model, r.Model), cmp.Or(o.Tier, r.Tier), o.blocker()
	r.Started = o.started()
	v := outcomeWords[o.Outcome]
	if r.Verdict != v && r.Verdict != fact.Unknown && v != fact.Unknown {
		if r.Verdict == fact.Pass && v == fact.Held {
			v = fact.Pass // a pass that waits for something: the blocker says what
		} else {
			prob = append(prob, fmt.Sprintf("%s: the Evidence says %s, the outcome record says %s", clash(r.Verdict, v), r.Verdict, v))
		}
	}
	r.Verdict = worse(r.Verdict, v)
	for _, x := range o.Rows {
		id, res := fmt.Sprint(x.Row), words[x.Result]
		i := slices.IndexFunc(r.Checks, func(c fact.CheckResult) bool { return c.ID == id })
		if i < 0 {
			r.Checks, only = append(r.Checks, fact.CheckResult{ID: id, Result: res}), append(only, id)
			continue
		}
		if c := &r.Checks[i]; c.Result != res && c.Result != fact.Unknown {
			prob = append(prob, fmt.Sprintf("%s: row %s is %s in Evidence and %s in the outcome record", clash(c.Result, res), id, c.Result, res))
			c.Result = worse(c.Result, res)
		} else {
			if c.Result == fact.Unknown && c.Hash == "" {
				only = append(only, id)
			}
			c.Result = res
		}
	}
	return only, prob
}

// clash names a disagreement: over whether it passed, or only over why it did not.
func clash(a, b fact.Result) string {
	if a == fact.Pass || b == fact.Pass {
		return "outcome-disagrees"
	}
	return "outcome-reason-differs"
}

// worse picks the known answer further from a pass.
func worse(a, b fact.Result) fact.Result {
	rank := [...]int{fact.Unknown: 0, fact.Pass: 1, fact.Held: 2, fact.Fail: 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}
