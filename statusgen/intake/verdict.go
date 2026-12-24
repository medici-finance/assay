package intake

import (
	"bytes"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/medici-finance/assay/deskcore/verdict"
	"github.com/medici-finance/assay/statusgen/fact"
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

type payload struct {
	Schema  string  `json:"schema"`
	Repo    string  `json:"repo"`
	TS      string  `json:"ts"`
	Head    string  `json:"head"`
	Entries []entry `json:"entries"`
}

type entry struct {
	Brief    string `json:"brief"`
	Row      int    `json:"row"`
	Result   string `json:"result"`
	Evidence string `json:"evidence"`
}

const (
	verdictFlood = 20
	evidenceMax  = 2048
	redFor       = 6 * time.Hour // how long a new failure of the main branch stops the lane
	clockSkew    = 10 * time.Minute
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
	for _, n := range slices.Sorted(maps.Keys(v.Home.Issues)) {
		i := v.Home.Issues[n]
		at := ref{c.HomeRepo, n}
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
	if f == nil {
		return "could-not-check: the open issues were not read"
	}
	for _, k := range []string{"all", "issues"} {
		if why := f.Missing[k]; why != "" {
			return "could-not-check: the open issues could not be read: " + why
		}
	}
	for _, n := range slices.Sorted(maps.Keys(f.Issues)) {
		i := f.Issues[n]
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(i.Title)), "ci-failure:") && !strings.EqualFold(i.State, "closed") && (i.Created.IsZero() || now.Sub(i.Created) < redFor) {
			return fmt.Sprintf("issue #%d reports a failure of the main branch less than %s ago", n, redFor)
		}
	}
	return ""
}

func publicKey(v Verdicts) (*rsa.PublicKey, error) {
	if v.KeyMissing != "" {
		return nil, errors.New(v.KeyMissing)
	}
	raw := bytes.TrimSpace(v.Key)
	if !bytes.HasPrefix(raw, []byte("-----BEGIN")) {
		dec, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(string(raw)), ""))
		if err != nil {
			return nil, errors.New("it is neither PEM nor base64 of PEM")
		}
		raw = dec
	}
	return verdict.ParseRSAPublicKeyPEM(raw)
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
	if !is(l.by, i.Author) {
		return nil, fmt.Errorf("clause-1 (author): %q (id %d) is not the verifier app: a login alone can be imitated", i.Author.Login, i.Author.UID)
	}
	if l.pub == nil {
		return nil, errors.New("clause-2 (signature): could-not-check: there is no verifier key")
	}
	if s, why := verdict.VerifyBodyForRole(i.Body, l.pub, verdict.VerdictRoleVerifier); s != verdict.VerdictVerified {
		return nil, fmt.Errorf("clause-2 (signature): %s", why)
	}
	if !i.BodyEdited.IsZero() {
		return nil, errors.New("clause-2 (timeline): the body was edited after it was written")
	}
	if !i.History {
		return nil, errors.New("clause-2 (timeline): could-not-check: whether the body was edited is unknown")
	}
	raw, _, err := verdict.ParseBody(i.Body)
	var pl payload
	if err == nil {
		err = json.Unmarshal(raw, &pl)
	}
	at, terr := time.Parse(time.RFC3339, pl.TS)
	switch {
	case err != nil:
		return nil, fmt.Errorf("clause-2 (payload): %v", err)
	case pl.Schema != "verdict-v1":
		return nil, fmt.Errorf("clause-2 (schema): %q is not verdict-v1", pl.Schema)
	case pl.Repo != l.t.Config.HomeRepo:
		return nil, fmt.Errorf("clause-2 (repo): it is about %q, not about this repository", pl.Repo)
	case terr != nil || at.After(l.t.Now.Add(clockSkew)):
		return nil, fmt.Errorf("clause-2 (payload): its time %q is not a time that has passed", pl.TS)
	case len(pl.Head) != 40 && len(pl.Head) != 64 || strings.Trim(pl.Head, "0123456789abcdef") != "":
		return nil, fmt.Errorf("clause-2 (payload): its head %q is not a full commit id", pl.Head)
	case len(pl.Entries) == 0:
		return nil, errors.New("clause-2 (payload): it has no entries")
	}
	byBrief := map[string]*fact.Event{}
	var out []*fact.Event
	var again []Rerun
	for _, e := range pl.Entries {
		b, check, err := l.entry(e, pl.Head)
		if err != nil {
			return nil, err
		}
		ev := byBrief[e.Brief]
		if ev == nil {
			ev = &fact.Event{V: 1, Kind: fact.KRun, Brief: b.ID, At: at.UTC().Truncate(time.Second), By: l.by, Commit: pl.Head, Basis: fact.Recorded,
				Run: &fact.Run{Verdict: fact.Pass, Tool: fmt.Sprintf("signed verdict %s", ref{pl.Repo, i.Number})}}
			byBrief[e.Brief], out = ev, append(out, ev)
		}
		if slices.ContainsFunc(ev.Run.Checks, func(r fact.CheckResult) bool { return r.ID == check.ID }) {
			return nil, fmt.Errorf("clause-6 (row): it answers row %d of %s twice", e.Row, b.ID)
		}
		if check.Class == "ci" {
			switch l.again(b.ID, pl.Head, check) {
			case fact.Pass:
			case fact.Fail:
				return nil, fmt.Errorf("clause-6 (check:ci): row %d of %s did not pass when it was run again", e.Row, b.ID)
			case fact.Held:
				return nil, fmt.Errorf("clause-6 (check:ci): could-not-check: row %d of %s could not be run again", e.Row, b.ID)
			default:
				again = append(again, Rerun{Brief: b.ID, Commit: pl.Head, Checks: []string{check.ID}})
			}
		}
		ev.Run.Checks = append(ev.Run.Checks, fact.CheckResult{ID: check.ID, Hash: check.Hash(), Result: fact.Pass})
		ev.Note = strings.TrimSpace(ev.Note + "\n" + check.ID + ": " + strings.TrimSpace(e.Evidence))
	}
	if again != nil {
		l.owed.Runs = append(l.owed.Runs, again...)
		return nil, errOwed
	}
	evs := make([]fact.Event, len(out))
	for k, e := range out {
		evs[k] = *e
	}
	return evs, nil
}

// entry checks one line of a verdict and finds the check it answers.
func (l *lane) entry(e entry, head string) (*tree.Brief, fact.Check, error) {
	refuse := func(clause, format string, a ...any) (*tree.Brief, fact.Check, error) {
		return nil, fact.Check{}, fmt.Errorf(clause+": "+format, a...)
	}
	if !strings.EqualFold(e.Result, "PASS") {
		return refuse("clause-8 (fail)", "row %d of %q is %q, and only a verdict that passes in full is recorded", e.Row, e.Brief, e.Result)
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
	switch text := e.Evidence; {
	case b == nil:
		return refuse("clause-4 (scope)", "%q is not a brief on this board", e.Brief)
	case b.Risk.Irreversible || !b.RiskSet:
		return refuse("clause-5 (irreversible)", "%s is irreversible, or does not say: a person closes it", b.ID)
	case strings.Contains(strings.ToLower(text), "human:"):
		return refuse("clause-5 (human-stamp)", "the evidence for row %d of %s names a person as the one who acted", e.Row, b.ID)
	case strings.TrimSpace(text) == "" || len(text) > evidenceMax:
		return refuse("clause-4 (scope)", "row %d of %s needs evidence of 1 to %d bytes, and has %d", e.Row, b.ID, evidenceMax, len(text))
	case heading(text):
		return refuse("clause-4 (scope)", "the evidence for row %d of %s has a heading, which would start a section", e.Row, b.ID)
	case !b.Stream.Native:
		return refuse("clause-4 (scope)", "stream %s keeps no records yet: convert it first", b.Stream.Name)
	}
	is := func(c fact.Check) bool { return c.ID == strconv.Itoa(e.Row) }
	k := slices.IndexFunc(b.Checks, is)
	if k < 0 {
		return refuse("clause-6 (row)", "%s has no check %d", b.ID, e.Row)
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

func heading(s string) bool {
	for l := range strings.Lines(s) {
		l = strings.TrimSpace(l)
		if rest := strings.TrimLeft(l, "#"); rest != l && (rest == "" || rest[0] == ' ' || rest[0] == '\t') {
			return true
		}
	}
	return false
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
