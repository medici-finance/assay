package intake

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/verdict"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/gate"
	"github.com/medici-finance/assay/statusgen/tree"
)

// Verdicts is one run of the lane that records what the verifier signed. Shared and SignOff are as
// for a scan.
type Verdicts struct {
	Home       *tree.Forge // the open issues of the home repository
	Shared     bool
	SignOff    *SignOff
	Key        []byte // the verifier's public key: PEM, or base64 of it
	KeyMissing string
	Trees      map[string]*tree.Tree // the tree at each commit a verdict names
	Runs       []fact.Event          // what the ci checks answered when run again at that commit
}

// Owed is what the caller must read or run before the rest can be decided.
type Owed struct {
	Issues Want
	Trees  []string // commits
	Runs   []Rerun
}

// Rerun asks for ci checks to be run again without a network.
type Rerun struct {
	Brief  fact.ID
	Commit string
	Checks []string
}

const (
	verdictFlood = 20
	redFor       = 6 * time.Hour // how long a new failure of the main branch stops the lane
)

// Transcribe plans the run records that signed verdicts have earned. A record only says what was
// checked: whether it moves the brief on, package gate decides from the tree with the record in it.
func Transcribe(t *tree.Tree, v Verdicts) (tree.Plan, Owed) {
	p, c, owed := tree.Plan{}, t.Config, Owed{Issues: Want{}}
	if !configured(c) {
		return p.Fail(Refused, "statusgen --transcribe-verdict REFUSED: the trust roster is not configured, so no verifier is trusted."), owed
	}
	if v.Shared {
		return p.Fail(Refused, "statusgen --transcribe-verdict REFUSED: the root is the repository's main checkout, which others share: run it in a linked worktree (git worktree add)."), owed
	}
	raw, err := t.Read(rulings)
	if err != nil {
		raw = nil
	}
	on, why := Armed(c, "R-6", SignOffURL(string(raw), "R-6"), v.SignOff)
	if !on {
		p.Say("transcribe-verdict: INERT — %s", why)
		return p, owed
	}
	p.Say("transcribe-verdict: %s", why)
	verifier := c.Bots["verifier"]
	if verifier.UID == 0 {
		return p.Fail(Refused, "statusgen --transcribe-verdict REFUSED: ASSAY_TRUSTED_BOT_SLUGS names no verifier=<app>:<id>, so no verdict can be trusted."), owed
	}
	if c.HomeRepo == "" {
		p.Say("transcribe-verdict: no home repository is configured, so there is nothing to read")
		return p, owed
	}
	if why := red(v.Home, t.Now); why != "" {
		p.Say("transcribe-verdict: HELD — %s: nothing lands until the main branch is well again", why)
		return p, owed
	}
	key, err := publicKey(v)
	if err != nil {
		p.Say("transcribe-verdict: could-not-check — there is no usable verifier key: %v", err)
	}

	l := &lane{Verdicts: v, t: t, by: verifier, pub: key, owed: &owed}
	seen, unread := 0, 0
	var refused, landed []string
	issues, _ := v.Home.ListIssues() // red held the run if the list is not whole
	for _, i := range issues {
		n, at := i.Number, ref{c.HomeRepo, i.Number}
		if strings.EqualFold(i.State, "closed") {
			continue
		}
		if !i.History && i.Body == "" {
			if is(verifier, i.Author) || i.Author.UID == 0 {
				unread++
				owed.Issues[c.HomeRepo] = append(owed.Issues[c.HomeRepo], n)
			}
			continue
		}
		if _, err := verdict.ExtractFencedPayload(i.Body); err != nil {
			continue
		}
		seen++
		evs, err := l.verdict(i)
		switch {
		case errors.Is(err, errOwed):
		case err != nil:
			refused = append(refused, fmt.Sprintf("transcribe-verdict: REFUSE %s — %v", at, err))
		default:
			landed = append(landed, fmt.Sprintf("transcribe-verdict: CONSUME %s", at))
			for _, e := range evs {
				for _, r := range e.Run.Checks {
					landed = append(landed, fmt.Sprintf("transcribe-verdict: EVIDENCE %s row %s, signed in %s", e.Brief, r.ID, at))
				}
				if t.Paths[recordPath(e)] == tree.Absent {
					p.Events = append(p.Events, e)
				}
			}
		}
	}
	if seen > verdictFlood {
		p.Events, p.Exit = nil, Flood
		p.Say("transcribe-verdict: FLOOD — %d open verdicts are more than %d in one run: nothing was written.", seen, verdictFlood)
		return p, Owed{}
	}
	if unread > 0 {
		p.Say("transcribe-verdict: NOTICE — could-not-check: %d issues by the verifier were not read", unread)
	}
	p.Lines = append(append(p.Lines, refused...), landed...)
	if len(p.Events) == 0 {
		p.Say("transcribe-verdict: no changes — nothing to record")
	}
	return p, owed
}

// Recorded confirms after the write that every planned record is on the board as it was planned.
func Recorded(after *tree.Tree, p tree.Plan) error {
	for _, e := range p.Events {
		b := after.ByID[e.Brief]
		if b == nil || !slices.ContainsFunc(b.Events, func(x fact.Event) bool { return x.FileName() == e.FileName() }) {
			return fmt.Errorf("%s: the record %s is not on the board after the write", e.Brief, e.FileName())
		}
	}
	return nil
}

func recordPath(e fact.Event) string {
	return path.Join("docs/streams", e.Brief.Stream(), "records", e.Brief.Num(), e.FileName())
}

// red says why the main branch cannot be trusted now. Not knowing is a reason too.
func red(f *tree.Forge, now time.Time) string {
	issues, why := f.ListIssues("issues")
	if why != "" {
		return "could-not-check: the open issues were not read: " + why
	}
	for _, i := range issues {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(i.Title)), "ci-failure:") && !strings.EqualFold(i.State, "closed") && (i.Created.IsZero() || now.Sub(i.Created) < redFor) {
			return fmt.Sprintf("issue #%d reports a failure of the main branch less than %s ago", i.Number, redFor)
		}
	}
	return ""
}

func publicKey(v Verdicts) (*rsa.PublicKey, error) {
	if v.KeyMissing != "" {
		return nil, errors.New(v.KeyMissing)
	}
	return gate.PublicKey(v.Key)
}

type lane struct {
	Verdicts
	t    *tree.Tree
	by   fact.Actor
	pub  *rsa.PublicKey
	owed *Owed
}

// errOwed: not decided yet, because something was asked for.
var errOwed = errors.New("something must be read first")

// verdict turns one signed issue into run records: all of it, or nothing.
func (l *lane) verdict(i *tree.Issue) ([]fact.Event, error) {
	st, err := gate.ReadStatement(i, l.by, l.pub, l.t.Config.HomeRepo, l.t.Now)
	if err != nil {
		return nil, err
	}
	var briefs []*tree.Brief
	var again []Rerun
	for _, e := range st.Said {
		b, check, err := l.entry(e, st.Head)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(briefs, b) {
			briefs = append(briefs, b)
		}
		if check.Class == "ci" {
			switch l.again(b.ID, st.Head, check) {
			case fact.Pass:
			case fact.Fail:
				return nil, fmt.Errorf("clause-6 (check:ci): row %d of %s did not pass when it was run again", e.Row, b.ID)
			case fact.Held:
				return nil, fmt.Errorf("clause-6 (check:ci): could-not-check: row %d of %s could not be run again", e.Row, b.ID)
			default:
				again = append(again, Rerun{Brief: b.ID, Commit: st.Head, Checks: []string{check.ID}})
			}
		}
	}
	if again != nil {
		l.owed.Runs = append(l.owed.Runs, again...)
		return nil, errOwed
	}
	var evs []fact.Event
	for _, b := range briefs { // each check that is answered reads now as it did then
		evs = append(evs, *st.Run(ref{st.Repo, i.Number}.String(), l.by, b, b.Path, b.Checks))
	}
	return evs, nil
}

// entry checks one line of a verdict and finds the check it answers.
func (l *lane) entry(e gate.Said, head string) (*tree.Brief, fact.Check, error) {
	refuse := func(clause, format string, a ...any) (*tree.Brief, fact.Check, error) {
		return nil, fact.Check{}, fmt.Errorf(clause+": "+format, a...)
	}
	find := func(t *tree.Tree) *tree.Brief {
		for b := range t.Rows() {
			if b.Path == e.Brief && !b.Placeholder && !b.Archived {
				return b
			}
		}
		return nil
	}
	b := find(l.t)
	switch {
	case b == nil:
		return refuse("clause-4 (scope)", "%q is not a brief on this board", e.Brief)
	case b.Risk.Irreversible || !b.RiskSet:
		return refuse("clause-5 (irreversible)", "%s is irreversible, or does not say: a person closes it", b.ID)
	case !b.Stream.Native:
		return refuse("clause-4 (scope)", "stream %s keeps no records yet: convert it first", b.Stream.Name)
	}
	is := func(c fact.Check) bool { return c.ID == strconv.Itoa(e.Row) }
	k := slices.IndexFunc(b.Checks, is)
	if k < 0 {
		return refuse("clause-6 (row)", "%s has no check %d", b.ID, e.Row)
	}
	if b.Checks[k].Class == "ci" && e.Session.Output == "" {
		return refuse("clause-6 (check:ci)", "row %d of %s has no digest of its output (session.transcript_sha256), and without one the pass does not count", e.Row, b.ID)
	}
	// The verifier signed a row number and a commit, so what it saw is the check at that commit.
	then := l.Trees[head]
	if then == nil {
		if _, tried := l.Trees[head]; tried {
			return refuse("clause-6 (row)", "could-not-check: the commit %s could not be read", head)
		}
		if !slices.Contains(l.owed.Trees, head) {
			l.owed.Trees = append(l.owed.Trees, head)
		}
		return nil, fact.Check{}, errOwed
	}
	old := find(then)
	if old == nil || !slices.ContainsFunc(old.Checks, func(c fact.Check) bool { return is(c) && c.Hash() == b.Checks[k].Hash() }) {
		return refuse("clause-6 (row)", "check %d of %s was another one at %s, so the pass is not about it", e.Row, b.ID, head)
	}
	return b, b.Checks[k], nil
}

// again is what a check answered when the caller ran it once more; Unknown when nobody did.
func (l *lane) again(id fact.ID, commit string, c fact.Check) fact.Result {
	for _, e := range l.Runs {
		if e.Brief != id || e.Commit != commit || e.Run == nil {
			continue
		}
		for _, r := range e.Run.Checks {
			if r.ID == c.ID && r.Hash == c.Hash() {
				if r.Result == fact.Unknown {
					return fact.Held
				}
				return r.Result
			}
		}
	}
	return fact.Unknown
}
