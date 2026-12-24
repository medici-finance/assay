package reviewflow

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// HeadUnresolved stands for the head of a row the pull request list did not name.
const HeadUnresolved = "UNRESOLVED"

// MaxBoardAge is how old a sweep may be before it says nothing about now.
const MaxBoardAge = 7 * time.Minute

// InputError is an input that cannot support a plan. Kind is schema, partial or stale.
type InputError struct {
	Kind   string
	Detail string
	Cause  error
}

func (e *InputError) Error() string {
	s := e.Kind + ": " + e.Detail
	if e.Cause != nil {
		s += ": " + e.Cause.Error()
	}
	return s
}

func (e *InputError) Unwrap() error { return e.Cause }

func invalid(detail string, cause error) error {
	return &InputError{Kind: "schema", Detail: detail, Cause: cause}
}

type BoardScope struct {
	Repos  []string `json:"repos"`
	Count  int      `json:"count"`
	Source string   `json:"source"`
}

type PRPopulation struct {
	Complete       bool     `json:"complete"`
	Cap            int      `json:"cap"`
	TruncatedRepos []string `json:"truncatedRepos,omitempty"`
}

type ActionRow struct {
	Repo        string `json:"repo"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Action      string `json:"action"`
	Draft       bool   `json:"draft"`
	RiskClassed bool   `json:"riskClassed"`
	Score       int    `json:"score"`
	OwningBrief string `json:"owningBrief"`
	Note        string `json:"note"`
}

type ActionsReport struct {
	AsOf         string        `json:"asOf"`
	Stale        bool          `json:"stale"`
	StaleState   string        `json:"staleState,omitempty"`
	StaleDetail  string        `json:"staleDetail,omitempty"`
	Scope        *BoardScope   `json:"scope,omitempty"`
	PRPopulation *PRPopulation `json:"prPopulation,omitempty"`
	Rows         []ActionRow   `json:"rows"`
}

type PRRow struct {
	Repo    string `json:"repo"`
	Number  int    `json:"number"`
	HeadSHA string `json:"headSHA"`
}

type PRsReport struct {
	Rows []PRRow `json:"prs"`
}

type Board struct {
	AsOf   time.Time
	Rows   []Row
	Scope  *BoardScope
	Popn   *PRPopulation
	Stale  bool
	Detail string
}

type Row struct {
	Provider    string
	Host        string
	Repo        string
	Number      int
	Title       string
	Action      string
	Head        string
	RiskClassed bool
	Score       int
	Rule        Rule
}

func (r Row) ID() string { return fmt.Sprintf("%s#%d", r.Repo, r.Number) }

// ReadBoard joins the board's actions with the heads its pull request list names.
func ReadBoard(actions, prs []byte) (*Board, error) {
	if len(strings.TrimSpace(string(actions))) == 0 {
		return nil, invalid("reviewloop: `deskboard actions` produced no output — BLIND, not idle "+
			"(a rate-limited or refused sweep is empty for the same reason a quiet board is)", nil)
	}
	var report ActionsReport
	if err := json.Unmarshal(actions, &report); err != nil {
		return nil, invalid("reviewloop: cannot decode `deskboard actions` JSON — BLIND, not idle", err)
	}
	if strings.TrimSpace(report.AsOf) == "" {
		return nil, invalid("reviewloop: `deskboard actions` payload carries no asOf timestamp — the sweep's own liveness "+
			"heartbeat is missing, so its freshness cannot be checked; BLIND, not idle", nil)
	}
	asOf, err := time.Parse(time.RFC3339, report.AsOf)
	if err != nil {
		return nil, invalid("reviewloop: cannot parse the board's asOf timestamp "+report.AsOf, err)
	}
	heads := map[string]string{}
	if len(strings.TrimSpace(string(prs))) > 0 {
		var list PRsReport
		if err := json.Unmarshal(prs, &list); err != nil {
			return nil, invalid("reviewloop: cannot decode `deskboard prs` JSON — the head-SHA half of the join is BLIND", err)
		}
		for _, p := range list.Rows {
			if strings.TrimSpace(p.HeadSHA) != "" {
				heads[Row{Repo: p.Repo, Number: p.Number}.ID()] = p.HeadSHA
			}
		}
	}
	b := &Board{AsOf: asOf, Scope: report.Scope, Popn: report.PRPopulation, Stale: report.Stale,
		Detail: strings.TrimSpace(report.StaleState + " " + report.StaleDetail)}
	for _, a := range report.Rows {
		rule, err := LookupAction(a.Action)
		if err != nil {
			return nil, err
		}
		r := Row{Repo: a.Repo, Number: a.Number, Title: a.Title, Action: a.Action, RiskClassed: a.RiskClassed, Score: a.Score, Rule: rule}
		r.Head = cmp.Or(heads[r.ID()], HeadUnresolved)
		b.Rows = append(b.Rows, r)
	}
	slices.SortStableFunc(b.Rows, func(x, y Row) int {
		return cmp.Or(cmp.Compare(y.Score, x.Score), strings.Compare(x.ID(), y.ID()))
	})
	return b, nil
}

func (b *Board) Depths() map[Disposition]int {
	out := map[Disposition]int{}
	for _, r := range b.Rows {
		out[r.Rule.Disposition]++
	}
	return out
}

func Short(sha string) string {
	if sha == HeadUnresolved || len(sha) <= 12 {
		return sha
	}
	return sha[:12]
}

type Key struct {
	Provider string
	Host     string
	Repo     string
	PR       int
	Head     string
	Verb     string
}

func (k Key) String() string {
	prefix := ""
	if k.Provider != "" || k.Host != "" {
		prefix = k.Provider + "://" + k.Host + "/"
	}
	return fmt.Sprintf("%s%s#%d@%s:%s", prefix, k.Repo, k.PR, Short(k.Head), k.Verb)
}

// PlannedVerb is one outward verb, however many rows asked for it.
type PlannedVerb struct {
	Key          Key
	Row          Row
	Observations int
	Suppressed   bool
	Why          string
}

// Verbs lists the outward verbs the rows ask for, one for each key; the last row to ask is kept.
func (b *Board) Verbs() []PlannedVerb {
	var out []PlannedVerb
	at := map[Key]int{}
	for _, r := range b.Rows {
		if r.Rule.Verb == "" {
			continue
		}
		k := Key{Provider: r.Provider, Host: r.Host, Repo: r.Repo, PR: r.Number, Head: r.Head, Verb: r.Rule.Verb}
		if i, ok := at[k]; ok {
			out[i].Observations++
			out[i].Row = r
			continue
		}
		at[k] = len(out)
		v := PlannedVerb{Key: k, Row: r, Observations: 1}
		if k.Head == HeadUnresolved {
			v.Suppressed = true
			v.Why = "head SHA unresolved — `deskboard actions` carries no head and the `prs` join found no row, " +
				"so the (repo,pr,head,verb) idempotency key cannot be formed; COULD-NOT-CHECK, the verb is not emitted"
		}
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(x, y PlannedVerb) int { return strings.Compare(x.Key.String(), y.Key.String()) })
	return out
}

type IdleState int

const (
	IdleCouldNotCheck IdleState = iota
	IdleNo
	IdleYes
)

type IdleVerdict struct {
	State        IdleState
	NeedsReview  int
	ReReview     int
	BlindReasons []string
}

func (v IdleVerdict) String() string {
	switch v.State {
	case IdleYes:
		return "IDLE — fresh board, complete population, 0 NEEDS-REVIEW, 0 RE-REVIEW"
	case IdleNo:
		return fmt.Sprintf("NOT-IDLE — %d NEEDS-REVIEW, %d RE-REVIEW", v.NeedsReview, v.ReReview)
	}
	return "COULD-NOT-CHECK — " + strings.Join(v.BlindReasons, "; ")
}

// Idle says whether the desk may rest. A board that is old, unscoped or cut short never says yes.
func (b *Board) Idle(now time.Time) IdleVerdict {
	v := b.counts()
	blind := func(format string, args ...any) {
		v.BlindReasons = append(v.BlindReasons, fmt.Sprintf(format, args...))
	}
	if b.Stale {
		blind("deskboard reported the sweep STALE: %s", b.Detail)
	}
	if age := now.Sub(b.AsOf); age > MaxBoardAge {
		blind("the board is %s old (> %s cadence) — the sweep heartbeat has lapsed", age.Truncate(time.Second), MaxBoardAge)
	}
	if b.Scope == nil {
		blind("the board stated no scope — it covered no repo set, which is not an empty repo set")
	} else if b.Scope.Count == 0 {
		blind("the board's scope is EMPTY (0 repos) — an unconfigured roster sweeps nothing and reports nothing")
	}
	if b.Popn == nil {
		blind("the board stated no PR population — this verb read no PR list, which is never 'complete'")
	} else if !b.Popn.Complete {
		blind("the open-PR population is TRUNCATED at the %d cap (%s) — every count is a floor, not a total",
			b.Popn.Cap, strings.Join(b.Popn.TruncatedRepos, ", "))
	}
	if len(v.BlindReasons) > 0 {
		v.State = IdleCouldNotCheck
	}
	return v
}

func (b *Board) counts() (v IdleVerdict) {
	for _, r := range b.Rows {
		switch r.Action {
		case "NEEDS-REVIEW":
			v.NeedsReview++
		case "RE-REVIEW":
			v.ReReview++
		}
	}
	if v.State = IdleYes; v.NeedsReview+v.ReReview > 0 {
		v.State = IdleNo
	}
	return v
}
