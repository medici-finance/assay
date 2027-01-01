package gate

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskcore/trust"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var (
	ada      = fact.Actor{Login: "ada-login", UID: 1, Kind: "human"}
	mallory  = fact.Actor{Login: "mallory-login", UID: 6, Kind: "human"}
	builder  = fact.Actor{Login: "builder[bot]", UID: 10, Kind: "app"}
	verifier = fact.Actor{Login: "verifier[bot]", UID: 11, Kind: "app"}
	reviewer = fact.Actor{Login: "reviewer[bot]", UID: 12, Kind: "app"}
	writer   = fact.Actor{Login: "writer[bot]", UID: 13, Kind: "app"}
	t0       = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
)

const repo = "acme/app"

func hash(n int) string { return fmt.Sprintf("%040x", n) }

// world builds one repository: a linear main line, one stream, a forge.
type world struct {
	*tree.Tree
	n int
}

func newWorld() *world {
	s := &tree.Stream{Name: "x", Path: "docs/streams/x", Native: true}
	w := &world{Tree: &tree.Tree{Repo: repo, Now: t0.Add(1000 * time.Hour), Streams: []*tree.Stream{s}, ByID: map[fact.ID]*tree.Brief{},
		Git:    &tree.Git{ByHash: map[string]*tree.Commit{}, Delivered: map[fact.ID][]*tree.Commit{}, Touched: map[string]*tree.Commit{}, Records: map[tree.Written]*tree.Commit{}},
		Forge:  &tree.Forge{PRs: map[int]*tree.PR{}, Issues: map[int]*tree.Issue{}, Commits: map[string]*tree.Signed{}, Missing: map[string]string{}},
		Config: &tree.Config{Strong: trust.Models{"best-1"}, Humans: map[string]fact.Actor{"ada": ada}, Bots: map[string]fact.Actor{"implementer": builder, "verifier": verifier, "reviewer": reviewer}}}}
	w.AroundBy(asNow)
	w.ErasedBy(func(*tree.Brief) ([]tree.Erased, error) { return nil, nil })
	w.RemadeBy(w.made)
	w.SinceBy(func(*tree.Brief, *tree.Commit) (tree.Since, error) { return tree.Since{Revision: 1}, nil }) // it still stands
	w.push(ada)
	return w
}

// made: git makes the same of every merge.
func (w *world) made(sha string) (sides, own []string, err error) {
	if c := w.Git.ByHash[sha]; c != nil && len(c.Parents) == 2 {
		return c.Parents, nil, nil
	}
	return nil, nil, errors.New("it is no merge")
}

// asNow: the landing touched no check, and nobody did since.
func asNow(b *tree.Brief, _ *tree.Commit) (before, after []fact.Check, err error) {
	return b.Checks, b.Checks, nil
}

func (w *world) at(n int) time.Time { return t0.Add(time.Duration(n) * time.Hour) }

// push lands one commit on main.
func (w *world) push(by fact.Actor, touch ...string) *tree.Commit {
	w.n++
	c := &tree.Commit{Hash: hash(w.n), At: w.at(w.n), Author: by, Files: touch}
	if w.Git.Head != "" {
		c.Parents = []string{w.Git.Head}
	}
	return w.put(c)
}

func (w *world) put(c *tree.Commit) *tree.Commit {
	w.Git.Head, w.Git.ByHash[c.Hash] = c.Hash, c
	if w.Forge != nil && w.Forge.Commits != nil {
		w.Forge.Commits[c.Hash] = signedBy(c.Author)
		w.Forge.Commits[c.Hash].SHA = c.Hash
		if w.Base != nil {
			w.Forge.Commits[c.Hash].Changes.Add(tree.Change{Number: 900, Opener: c.Author})
		}
	}
	w.Git.Commits = append([]*tree.Commit{c}, w.Git.Commits...)
	for _, f := range c.Files {
		w.Git.Touched[f] = c
		if r := written(f); strings.Contains(f, "/records/") {
			c.Wrote = append(c.Wrote, r)
			if w.Git.Records[r] == nil {
				w.Git.Records[r] = c
			}
		}
	}
	return c
}

// written is the one content that a record of this name has here.
func written(src string) tree.Written {
	return tree.Written{Path: src, Blob: "blob of " + path.Base(src)}
}

// signedBy is a commit that the forge made for an account, on no pull request.
func signedBy(a fact.Actor) *tree.Signed {
	return &tree.Signed{Verified: true, Author: a, Committer: fact.Actor{Login: "web-flow", UID: webFlow, Kind: "human"}, Changes: tree.Read[tree.Change]()}
}

func testCheck(id string) fact.Check {
	return fact.Check{ID: id, Class: "ci", Run: "test " + id, Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
}

func (w *world) brief(num string, f func(*tree.Brief)) *tree.Brief {
	s := w.Streams[0]
	b := &tree.Brief{ID: fact.ID("x/" + num), UUID: "uuid-" + num, Gate: "model", RiskSet: true, Stream: s, InTable: true,
		Path: "docs/streams/x/brief-" + num + ".md", Checks: []fact.Check{testCheck("1")}, Authored: t0.AddDate(0, -6, 0)}
	if f != nil {
		f(b)
	}
	s.Briefs = append(s.Briefs, b)
	w.ByID[b.ID] = b
	w.fold()
	return b
}

func (w *world) fold() {
	for _, b := range w.Streams[0].Briefs {
		b.State = fact.Reduce(b.Checks, b.Events)
	}
}

// add records an event and lands it under the given committer.
func (w *world) add(b *tree.Brief, e fact.Event, committer fact.Actor) *fact.Event {
	e.V, e.Brief = 1, b.ID
	e.Src = fmt.Sprintf("docs/streams/x/records/%s/%d-%s.json", b.ID.Num(), w.n+1, e.Kind)
	e.Blob = written(e.Src).Blob
	if e.Basis == "" {
		e.Basis = fact.Recorded
	}
	if e.Kind == fact.KRun && e.By.App() && e.By.For == "" {
		e.By.For = "ada"
	}
	if e.At.IsZero() {
		e.At = w.at(w.n)
	}
	w.push(committer, e.Src)
	b.Events = append(b.Events, e)
	w.fold()
	return &b.Events[len(b.Events)-1]
}

// deliver merges a pull request by author and records it.
func (w *world) deliver(b *tree.Brief, author fact.Actor) *tree.Commit {
	c := w.merge(b, author)
	w.add(b, fact.Event{Kind: fact.KDelivery, By: writer, Delivery: &fact.Delivery{Repo: repo, PR: c.PR, Merge: c.Hash, Author: author}}, writer)
	return c
}

func (w *world) merge(b *tree.Brief, author fact.Actor) *tree.Commit {
	c := w.push(author)
	c.PR, c.Code, c.Briefs = 100+w.n, true, []fact.ID{b.ID}
	w.Git.Delivered[b.ID] = append(w.Git.Delivered[b.ID], c)
	w.Forge.PRs[c.PR] = &tree.PR{Number: c.PR, Comments: tree.Read[tree.Comment](), State: "closed", Merge: c.Hash, HeadSHA: "head" + c.Hash, Author: author, MergedAt: c.At,
		Briefs: []fact.ID{b.ID}, BodyRead: true, Reviews: tree.Read[tree.Review]()}
	w.squashed(c, author)
	return c
}

// squashed: the forge knows the commit as the squash of a pull request, and what it was made from.
func (w *world) squashed(c *tree.Commit, opener fact.Actor, parts ...fact.Actor) {
	if w.Forge == nil || w.Forge.Commits == nil {
		return
	}
	s := w.Forge.Commits[c.Hash]
	s.Changes = tree.Read(tree.Change{Number: c.PR, Merge: c.Hash, Opener: opener})
	s.Parts = tree.Read[tree.Signed]()
	if len(parts) == 0 {
		parts = []fact.Actor{opener}
	}
	for i, by := range parts {
		p := *signedBy(by)
		p.SHA = c.Hash + " part " + strconv.Itoa(i)
		s.Parts.Add(p)
		p.Changes = tree.Read(tree.Change{Number: c.PR, Merge: c.Hash, Opener: opener})
		w.Forge.Commits[p.SHA] = &p
	}
}

func (w *world) review(b *tree.Brief, by fact.Actor) {
	for _, e := range b.Events {
		if e.Kind == fact.KDelivery {
			pr := w.Forge.PRs[e.Delivery.PR]
			pr.Reviews.Add(tree.Review{Author: by, State: "APPROVED", Commit: pr.HeadSHA, At: pr.MergedAt.Add(-time.Minute)})
		}
	}
}

func (w *world) result(b *tree.Brief, r fact.Result, commit string) fact.Event {
	run := &fact.Run{Verdict: r, Tier: "strong", Model: "Best-1"}
	if d := DeliveredBy(w.Tree, b.ID); d != nil && len(d.Parents) > 0 {
		run.BaseCommit = d.Parents[0]
	}
	for _, c := range b.Checks {
		run.Checks = append(run.Checks, fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: r, Base: fact.Fail, Output: "sha256:0"})
	}
	return fact.Event{Kind: fact.KRun, By: verifier, Commit: commit, Run: run}
}

func (w *world) pass(b *tree.Brief) { w.add(b, w.result(b, fact.Pass, w.Git.Head), verifier) }

func (w *world) state(b *tree.Brief, to fact.Status) {
	w.add(b, fact.Event{Kind: fact.KState, By: writer, State: &fact.StateChange{To: to}}, writer)
}

// say posts a comment on the brief's decision issue.
func (w *world) say(b *tree.Brief, by fact.Actor, body string) *tree.Comment {
	if b.DecisionIssue == 0 {
		b.DecisionIssue = 7
	}
	i := w.Forge.Issues[b.DecisionIssue]
	if i == nil {
		i = &tree.Issue{Number: b.DecisionIssue, Body: "<!-- decision-gate: " + string(b.ID) + " -->", Comments: tree.Read[tree.Comment]()}
		w.Forge.Issues[b.DecisionIssue] = i
	}
	w.n++
	i.Comments.Add(tree.Comment{ID: int64(1000 + w.n), Author: by, Body: body, At: w.at(w.n)})
	return last(i.Comments)
}

func (w *world) approval(b *tree.Brief, c *tree.Comment, scope string) {
	w.add(b, fact.Event{Kind: fact.KApproval, By: writer, Approval: &fact.Approval{Repo: repo, Issue: b.DecisionIssue, Comment: c.ID, Scope: scope, Verdict: fact.Pass}}, writer)
}

// clone is a deep copy whose base is the original: the start of a change.
func (w *world) branch() *world {
	base := *w.Tree
	base.Rev = w.Git.Head
	head := *w.Tree
	head.Base = &base
	g := *w.Git
	g.ByHash, g.Touched, g.Delivered, g.Records = copyMap(g.ByHash), copyMap(g.Touched), copyMap(g.Delivered), copyMap(g.Records)
	head.Git = &g
	base.Streams, base.ByID = copyBriefs(w.Streams[0])
	head.Streams, head.ByID = copyBriefs(w.Streams[0])
	out := &world{Tree: &head, n: w.n}
	out.RemadeBy(out.made)
	base.RemadeBy(out.made)
	return out
}

func copyBriefs(from *tree.Stream) ([]*tree.Stream, map[fact.ID]*tree.Brief) {
	s, byID := *from, map[fact.ID]*tree.Brief{}
	s.Briefs = nil
	for _, b := range from.Briefs {
		c := *b
		c.Stream = &s
		c.Events, c.Checks = slices.Clone(b.Events), slices.Clone(b.Checks)
		s.Briefs = append(s.Briefs, &c)
		byID[c.ID] = &c
	}
	return []*tree.Stream{&s}, byID
}

func copyMap[K comparable, V any](m map[K]V) map[K]V {
	out := map[K]V{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

func guardedBrief(b *tree.Brief) {
	b.Gate, b.Risk.Customer = "human", true
}

// nameless: the board is public, so no reason names the login of a person, which in these tests ends in
// "-login".
func nameless(rs []Reason) {
	for _, r := range rs {
		if strings.Contains(r.Detail, "-login") {
			panic(r.Code + " names a login: " + r.Detail)
		}
	}
}

func has(rs []Reason, code string) bool {
	nameless(rs)
	for _, r := range rs {
		if r.Code == code {
			return true
		}
	}
	return false
}

func codes(rs []Reason) string {
	nameless(rs)
	var s []string
	for _, r := range rs {
		s = append(s, r.Code)
	}
	return strings.Join(s, ",")
}

// refused asserts a brief may not be at a state, for the expected reason.
func refused(t *testing.T, w *world, id fact.ID, to fact.Status, code string) {
	t.Helper()
	if v := Decide(w.Tree, id, to); v.Result == fact.Pass || !has(v.Reasons, code) {
		t.Errorf("%s at %s: got %s (%s), want a refusal for %s", id, to, v.Result, codes(v.Reasons), code)
	}
}

func allowed(t *testing.T, w *world, id fact.ID, to fact.Status) {
	t.Helper()
	if v := Decide(w.Tree, id, to); v.Result != fact.Pass {
		t.Errorf("%s at %s: got %s (%s), want pass", id, to, v.Result, codes(v.Reasons))
	}
}

func stopped(t *testing.T, w *world, code string) {
	t.Helper()
	fs := Transitions(w.Tree)
	for _, f := range fs {
		if f.Rule == "gate-"+code && f.Sev == tree.Problem {
			return
		}
	}
	t.Errorf("the change was not stopped for %s: %v", code, fs)
}

func clean(t *testing.T, w *world) {
	t.Helper()
	if fs := Transitions(w.Tree); len(fs) > 0 {
		t.Errorf("an honest change was stopped: %v", fs)
	}
}

// last is the newest item, to change it where it stands.
func last[T any](l tree.List[T]) *T { items, _ := l.All(); return &items[len(items)-1] }

func first[T any](l tree.List[T]) *T { items, _ := l.All(); return &items[0] }

func fmtInt(n int64) string { return fmt.Sprint(n) }

// Refused reports whether findings stop a change.
func Refused(fs []tree.Finding) bool {
	return slices.ContainsFunc(fs, func(f tree.Finding) bool { return f.Sev == tree.Problem })
}
