package gate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/forge"
	"github.com/medici-finance/assay/statusgen/tree"
)

// recorded is a forge that answers in the words of the read verb, and only what it is asked.
type recorded struct {
	lists  map[string]string            // kind → the answer for the repository
	items  map[string]map[string]string // kind and flag → number → the fields of its answer
	down   string                       // the one kind that fails
	git    *tree.Git
	main   *tree.Git         // what of it has landed
	held   map[string]string // commit → the number of its pull request, which gives no merge
	mute   bool              // it says nothing of signatures, as the read of GitLab does not
	opener fact.Actor        // of every pull request that holds a commit; unset: the commit's author
}

func (r recorded) run(_ context.Context, _ string, args ...string) ([]byte, error) {
	kind := args[0]
	if kind == r.down {
		return nil, fmt.Errorf("refused")
	}
	if kind == "commit" {
		var out []string
		for i := 3; i+1 < len(args); i += 2 {
			by, held := builder, ""                     // a commit on main itself is on no pull request
			if c := r.git.ByHash[args[i+1]]; c == nil { // a part of a squash
				held = `{"number":901,"mergeCommitSha":"another","author":` + account(by) + `}`
			} else if by = c.Author; r.main.ByHash[c.Hash] == nil {
				held = `{"number":900,"mergeCommitSha":"","author":` + account(by) + `}`
			} else if in := r.main.Landing[c]; in != nil && in != c {
				held = `{"number":` + strconv.Itoa(in.PR) + `,"mergeCommitSha":"` + in.Hash + `","author":` + account(by) + `}`
			} else if k := strconv.Itoa(c.PR); r.items["change--change"][k] != "" {
				held = `{"number":` + k + `,"mergeCommitSha":"` + c.Hash + `","author":` + account(by) + `}`
			}
			word := `true,"committer":{"login":"web-flow","id":19864447,"type":"User"}`
			if r.mute {
				word = `null,"committer":null`
			}
			if n := r.held[args[i+1]]; n != "" {
				held = `{"number":` + n + `,"author":` + account(by) + `}`
			}
			if r.opener.Kind != "" {
				held = strings.Replace(held, account(by), account(r.opener), 1)
			}
			out = append(out, fmt.Sprintf(`{"repo":"acme/app","sha":%q,"verified":%s,"author":%s,"changes":[%s]}`, args[i+1], word, account(by), held))
		}
		return []byte(`{"schema":1,"commits":[` + strings.Join(out, ",") + `]}`), nil
	}
	if l, ok := r.lists[kind]; ok {
		return []byte(`{"schema":1,"repos":[{"repo":"acme/app",` + l + `}]}`), nil
	}
	var items, partial []string
	for i := 1; i+1 < len(args); i += 2 {
		n := strings.TrimPrefix(args[i+1], repo+"#")
		if a, ok := r.items[kind+args[i]][n]; ok {
			items = append(items, `{"repo":"acme/app","number":`+n+`,`+a+`}`)
		} else {
			partial = append(partial, `{"repo":"acme/app","number":`+n+`,"reason":"no such thing"}`)
		}
	}
	return []byte(`{"schema":1,"items":[` + strings.Join(items, ",") + `],"partial":[` + strings.Join(partial, ",") + `]}`), nil
}

func (w *world) ask(r recorded) {
	need := forge.NeedOf(w.Tree, New(w.Tree).Hinges)
	r.git, r.main = w.Git, w.Landed()
	need.Run = r.run
	w.Forge = forge.Load(context.Background(), need)
}

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

func account(a fact.Actor) string {
	return fmt.Sprintf(`{"login":%q,"id":%d,"type":%q}`, a.Login, a.UID, map[string]string{"human": "User", "app": "Bot"}[a.Kind])
}

func comment(id int, a fact.Actor, at time.Time, body string) string {
	when := at.Format(time.RFC3339)
	return fmt.Sprintf(`{"authorLogin":%q,"authorId":%d,"authorType":%q,"createdAt":%q,"updatedAt":%q,"databaseId":%d,"body":%s}`,
		a.Login, a.UID, map[string]string{"human": "User", "app": "Bot"}[a.Kind], when, when, id, quote(body))
}

// issue adds an issue with one comment.
func (r recorded) issue(n int, body, comments string) {
	k := strconv.Itoa(n)
	r.items["issue--issue"][k] = `"issue":{"state":"open","body":` + quote(body) + `}`
	r.items["comments--issue"][k] = `"comments":[` + comments + `]`
}

// add puts one more comment on a pull request.
func (r recorded) add(pr string, id int, by fact.Actor, w *world, body string) {
	said := strings.TrimSuffix(strings.TrimPrefix(r.items["comments--change"][pr], `"comments":[`), "]")
	if said != "" {
		said += ","
	}
	r.items["comments--change"][pr] = `"comments":[` + said + comment(id, by, w.at(900+id), body) + `]`
}

// merged adds a pull request that the reviewer approved, and lists it with the merged ones.
func (r recorded) merged(c *tree.Commit, body string) string {
	k, head, at := strconv.Itoa(c.PR), "head"+strconv.Itoa(c.PR), c.At.Format(time.RFC3339)
	change := fmt.Sprintf(`"state":"closed","headSha":%q,"mergeCommitSha":%q,"mergedAt":%q,"body":%s,"author":%s`, head, c.Hash, at, quote(body), account(builder))
	r.items["change--change"][k] = `"change":{` + change + `}`
	r.items["comments--change"][k] = `"comments":[]`
	r.items["change-trust--change"][k] = `"trust":{"bodyHistoryKnown":true}`
	r.items["reviews--change"][k] = fmt.Sprintf(`"reviews":[{"authorLogin":%q,"authorId":%d,"state":"APPROVED","commitId":%q,"submittedAt":%q}]`,
		reviewer.Login, reviewer.UID, head, c.At.Add(-time.Minute).Format(time.RFC3339))
	r.items["change-commits--change"][k] = `"changeCommits":{"complete":true,"commits":[{"sha":"part of ` + k + `","verified":false,"author":` + account(builder) + `}]}`
	return `{"number":` + k + `,` + change + `}`
}

func newRecorded() recorded {
	r := recorded{lists: map[string]string{"changes": `"incomplete":true,"changes":[]`, "issue-list": `"incomplete":false,"issues":[]`}, items: map[string]map[string]string{}}
	for _, k := range []string{"issue--issue", "comments--issue", "issue-states--issue", "label-events--issue", "trust--issue", "change--change", "comments--change", "reviews--change", "change-trust--change", "change-commits--change"} {
		r.items[k] = map[string]string{}
	}
	return r
}

// What each kind of actor needs from the forge is asked for by the normal read and enough for a
// yes; when the read of it fails, the answer is neither yes nor no.
func TestTheNormalReadIsEnough(t *testing.T) {
	const marker = "<!-- decision-gate: x/1 -->"
	link := "https://github.com/acme/app/issues/7#issuecomment-70"
	closed := func(w *world, r recorded, card *tree.Issue) *world {
		w.close(card, ada)
		r.merged(w.Git.ByHash[w.ByID["x/01"].State.Delivery.Delivery.Merge], "")
		said := w.Forge.Issues[7]
		r.issue(7, said.Body, comment(70, ada, first(said.Comments).At, first(said.Comments).Body))
		open, shut := card.Created.Format(time.RFC3339), first(card.States).At.Format(time.RFC3339)
		k := strconv.Itoa(card.Number)
		r.lists["issue-list"] = fmt.Sprintf(`"incomplete":false,"issues":[{"number":%s,"state":"closed","title":"verify-gate: x/01 — Do it","createdAt":%q,"closedAt":%q}]`, k, open, shut)
		r.items["issue--issue"][k] = `"issue":{"state":"closed","body":` + quote(card.Body) + `,"author":` + account(writer) + `}`
		r.items["comments--issue"][k] = `"comments":[]`
		r.items["issue-states--issue"][k] = `"issueStates":{"complete":true,"closingChanges":[],"events":[{"kind":"closed","actor":` + account(ada) + `,"createdAt":"` + shut + `","reason":"completed","via":"hand"}]}`
		r.items["label-events--issue"][k] = `"labelEvents":{"complete":true,"events":[]}`
		r.items["trust--issue"][k] = `"trust":{"bodyHistoryKnown":true}`
		return w
	}
	for name, c := range map[string]struct {
		to    fact.Status
		setup func(w *world, r recorded) *world
		needs string // the read without which it cannot be known
	}{
		"reconcile: a ruling typed on the decision issue": {fact.Implemented, func(w *world, r recorded) *world {
			b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.DecisionIssue = 7 })
			r.issue(7, marker, comment(70, ada, w.at(1), "approve x/1 design"))
			r.merged(w.deliver(b, builder), "")
			return w
		}, "comments"},
		"feature merge: the ruling its record links": {fact.Implemented, func(w *world, r recorded) *world {
			w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.DecisionIssue, b.Ruling = 7, link })
			r.issue(7, marker, comment(70, ada, w.at(1), "approve x/1"))
			w = w.branch()
			w.push(builder, "app/main.go")
			w.add(w.ByID["x/1"], fact.Event{Kind: fact.KDelivery, By: builder, Delivery: &fact.Delivery{}}, builder)
			return w
		}, "comments"},
		"feature merge: a design record that comes with it": {fact.InProgress, func(w *world, r recorded) *world {
			w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.Authored, b.Design = t0, "DR-a" })
			r.issue(7, "", comment(70, ada, w.at(1), "approve DR-a"))
			w = w.branch()
			w.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md", Fields: map[string]any{"decided-by": "human:ada", "ruling": link}}}
			return w
		}, "comments"},
		"sign-off: a typed line": {fact.Done, func(w *world, r recorded) *world {
			b := w.brief("1", func(b *tree.Brief) { b.Gate, b.DecisionIssue = "human", 7 })
			r.merged(w.deliver(b, builder), "")
			w.pass(b)
			r.issue(7, marker, comment(70, ada, w.at(w.n+1), "approve x/1 delivery"))
			return w
		}, "comments"},
		"sign-off: the card closed by hand": {fact.Done, func(_ *world, r recorded) *world {
			w, _, card := closable()
			return closed(w, r, card)
		}, "issue-states"},
		"sign-off: a card that also asks what only a person can check": {fact.Done, func(_ *world, r recorded) *world {
			w, b, _ := closable()
			b.Checks = append(b.Checks, fact.Check{ID: "2", Class: "human", Text: "does it read well?"})
			w.fold()
			return closed(w, r, w.card(b))
		}, "issue-states"},
		"auto-flip: the review of the merged commit": {fact.Done, func(w *world, r recorded) *world {
			b := w.brief("1", nil)
			r.merged(w.deliver(b, builder), "")
			w.pass(b)
			return w
		}, "reviews"},
		"verifier: the author of a delivery that came with its change": {fact.Verified, func(w *world, r recorded) *world {
			w.brief("1", nil)
			w = w.branch()
			w.push(builder, "app/main.go")
			w.add(w.ByID["x/1"], fact.Event{Kind: fact.KDelivery, By: builder, Delivery: &fact.Delivery{}}, builder)
			w = w.land()
			r.merged(w.Git.ByHash[w.Base.Rev], "")
			b := w.ByID["x/1"]
			w.add(b, w.result(b, fact.Pass, w.Base.Rev), verifier)
			return w
		}, "commit"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRecorded()
			w := c.setup(newWorld(), r)
			id := w.Streams[0].Briefs[0].ID
			w.ask(r)
			allowed(t, w, id, c.to)
			if c.needs != "" {
				r.down = c.needs
				w.ask(r)
				if v := Decide(w.Tree, id, c.to); v.Result != fact.Unknown {
					t.Errorf("without its %s: %s %s", c.needs, v.Result, codes(v.Reasons))
				}
			}
		})
	}
}

// A word that comes with the number of an account and not with its name is not left out: it could be
// the one that takes back an earlier word of the same account.
func TestAWordOfAnAccountWithoutItsName(t *testing.T) {
	for name, c := range map[string]struct {
		first, then string // the second comes without the name
		ok          bool
	}{
		"approved":                               {"APPROVED", "", true},
		"approved, then changes asked for":       {"APPROVED", "CHANGES_REQUESTED", false},
		"approved, then dismissed":               {"APPROVED", "DISMISSED", false},
		"changes asked for, then approved":       {"CHANGES_REQUESTED", "APPROVED", false},
		"approved by nobody known, and no other": {"", "APPROVED", false},
	} {
		w, r := newWorld(), newRecorded()
		b := w.brief("1", nil)
		m := w.deliver(b, builder)
		r.merged(m, "")
		w.pass(b)
		var out []string
		for i, s := range []string{c.first, c.then} {
			if s != "" {
				out = append(out, fmt.Sprintf(`{"authorLogin":%q,"authorId":%d,"state":%q,"commitId":"head%d","submittedAt":%q}`,
					[]string{reviewer.Login, ""}[i], reviewer.UID, s, m.PR, m.At.Add(time.Duration(i-9)*time.Minute).Format(time.RFC3339)))
			}
		}
		r.items["reviews--change"][strconv.Itoa(m.PR)] = `"reviews":[` + strings.Join(out, ",") + `]`
		w.ask(r)
		if v := Decide(w.Tree, b.ID, fact.Done); (v.Result == fact.Pass) != c.ok {
			t.Errorf("%s: %s %s", name, v.Result, codes(v.Reasons))
		}
	}

	nameless := fact.Actor{UID: ada.UID, Kind: ada.Kind}
	for name, c := range map[string]struct {
		by   [2]fact.Actor
		says string
		ok   bool
	}{
		"approved, then a remark":           {[2]fact.Actor{ada, ada}, "thanks", true},
		"approved, then taken back":         {[2]fact.Actor{ada, ada}, "reject x/1 design", false},
		"approved, then taken back by whom": {[2]fact.Actor{ada, nameless}, "reject x/1 design", false},
		"approved by whom":                  {[2]fact.Actor{nameless, ada}, "thanks", false},
	} {
		w, r := newWorld(), newRecorded()
		b := w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.DecisionIssue = 7 })
		r.issue(7, "<!-- decision-gate: x/1 -->", comment(70, c.by[0], w.at(1), "approve x/1 design")+","+comment(71, c.by[1], w.at(2), c.says))
		r.merged(w.deliver(b, builder), "")
		w.ask(r)
		if v := Decide(w.Tree, b.ID, fact.Implemented); (v.Result == fact.Pass) != c.ok {
			t.Errorf("%s: %s %s", name, v.Result, codes(v.Reasons))
		}
	}
}

// A list that stops before the oldest merge is the normal case, and must stop neither the job nor a
// pull request that it does have. What it lacks is not known to be missing.
func TestReconcileReadsAListThatIsCutOff(t *testing.T) {
	w := newWorld()
	b := w.brief("01", nil)
	m := w.push(builder, "app/main.go")
	m.PR = 30
	r := newRecorded()
	r.lists["changes"] = `"incomplete":true,"changes":[` + r.merged(m, "Brief: x/01") + `]`
	w.ask(r)
	events, skips := Reconcile(w.Tree, writer)
	if len(events) != 2 || events[0].Delivery == nil || events[0].Delivery.Merge != m.Hash || events[1].State.To != fact.Implemented || len(skips) != 0 {
		t.Errorf("events %+v, held %+v", events, skips)
	}
	r.items["change-trust--change"]["30"] = `"trust":{"bodyHistoryKnown":true,"bodyEditedAt":"` + w.at(50).Format(time.RFC3339) + `"}`
	w.ask(r)
	if events, _ := Reconcile(w.Tree, writer); len(events) != 0 {
		t.Errorf("a claim written after the merge moved the brief: %+v", events)
	}
	r.lists["changes"] = `"incomplete":true,"changes":[]`
	w.ask(r)
	if v := Decide(w.Tree, b.ID, fact.Implemented); v.Result != fact.Unknown || w.Forge.Missing["prs"] != "" {
		t.Errorf("an older merge may name it: %s %s, missing %v", v.Result, codes(v.Reasons), w.Forge.Missing)
	}
	r.lists["changes"] = `"incomplete":false,"changes":[]`
	w.ask(r)
	refused(t, w, b.ID, fact.Implemented, "no-delivery")
}

// A brief that a change deletes is judged by what people said on its issue and where its work came in.
func TestADeliveredBriefMayBeDropped(t *testing.T) {
	w := newWorld()
	c := w.deliver(w.brief("1", func(b *tree.Brief) { guardedBrief(b); b.DecisionIssue = 7 }), builder)
	w = w.branch()
	w.Streams[0].Briefs = nil
	clear(w.ByID)
	r := newRecorded()
	r.issue(7, "<!-- decision-gate: x/1 -->", comment(70, ada, w.at(20), "approve x/1 drop"))
	r.merged(c, "")
	w.ask(r)
	clean(t, w)
	r.add(strconv.Itoa(c.PR), 71, ada, w, "hold x/1")
	w.ask(r)
	stopped(t, w, "approval-refused")
}

// Of the conversion it is read who wrote it, where its reviewer stands in for the owner.
func TestWhoWroteTheConversionIsRead(t *testing.T) {
	for _, reader := range []string{"", "agent two"} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, ada)
		w.pass(b)
		wrote, merge := w.push(writer, "docs/streams/x/records/1/import.jsonl"), w.push(ada)
		merge.Parents, merge.PR = []string{wrote.Parents[0], wrote.Hash}, 60
		w.Git.Converted, w.Git.Landing = merge, map[*tree.Commit]*tree.Commit{wrote: merge}
		b.Events = append(b.Events, fact.Event{V: 1, Brief: b.ID, Kind: fact.KApproval, Basis: fact.Imported,
			Approval: &fact.Approval{Scope: scopeCheckChange, Verdict: fact.Pass, Compared: &fact.Compared{List: "read.json", Reader: reader, Checks: Asked(b.Checks)}}})
		if got := slices.Contains(forge.NeedOf(w.Tree, nil).Commits, wrote.Hash); got != (reader != "") {
			t.Errorf("reader %q: asked for its author: %v", reader, got)
		}
	}
}

// Who changed the file of a rewritten check is read for its brief alone as for the whole board, so the answer
// is the same.
func TestWhoRewroteACheckIsReadForItsBriefAlone(t *testing.T) {
	const file = "docs/streams/x/records/1/import.jsonl"
	for name, c := range map[string]struct {
		later func(w *world) *tree.Commit
		want  string
	}{
		"a commit of another":      {func(w *world) *tree.Commit { return w.push(builder, file) }, ""},
		"a commit of the approver": {func(w *world) *tree.Commit { return w.push(reviewer, file) }, "change-unproven,own-approval"},
		"a merge inside of a landing": {func(w *world) *tree.Commit {
			inner := &tree.Commit{Hash: "inner", Parents: []string{w.Git.Head, w.Git.Commits[len(w.Git.Commits)-1].Hash}, Author: reviewer}
			m := w.push(ada)
			w.Git.ByHash["inner"], w.Git.Commits, w.Git.Landing[inner] = inner, append(w.Git.Commits, inner), m
			m.Parents, m.Net = append(m.Parents, "inner"), []string{file}
			w.RemadeBy(func(sha string) (sides, _ []string, _ error) {
				if sha == "inner" {
					return nil, []string{file}, errors.New("the merge holds something of its own")
				}
				return w.made(sha)
			})
			return inner
		}, "change-unproven,own-approval"},
	} {
		t.Run(name, func(t *testing.T) {
			w, b, _ := rewritten()
			other := w.brief("2", nil)
			later := c.later(w)
			w.Git.Delivered[other.ID] = []*tree.Commit{later} // the whole board asks about it for this one too
			w.Git.Converted, b.DecisionIssue = nil, 7
			r := newRecorded()
			r.issue(7, "<!-- decision-gate: x/1 -->", comment(70, reviewer, w.at(900), "approve x/1 check-change "+ChecksDigest(b.Checks)))
			r.merged(w.Git.Delivered[b.ID][0], "")
			r.git, r.main, r.held = w.Git, w.Landed(), map[string]string{"inner": "61"}
			for which, need := range map[string]forge.Need{
				"the whole board": forge.NeedOf(w.Tree, nil),
				"it alone":        forge.NeedOf(w.Tree, func(x *tree.Brief) bool { return x == b }, b),
			} {
				need.Run = r.run
				w.Forge = forge.Load(context.Background(), need)
				if got := codes(New(w.Tree).subject(b).amended(rewriting(b))); got != c.want {
					t.Errorf("%s: %q, want %q", which, got, c.want)
				}
			}
			rewriting(b).Commit = "older" // then it is proven by who approved that commit
			if slices.Contains(forge.NeedOf(w.Tree, func(x *tree.Brief) bool { return x == b }, b).Commits, later.Hash) {
				t.Error("nobody needs to know who changed the file later")
			}
		})
	}
}

// What a change does to a brief in the archive is judged like any other change, so what was said about it
// is read as well. A brief that the change leaves alone is not asked about.
func TestAChangeOfAnArchivedBriefIsRead(t *testing.T) {
	away := map[string]func(*tree.Tree){
		"archive": func(t *tree.Tree) { t.Streams, t.Archived = nil, t.Streams },
		"done":    func(t *tree.Tree) { t.Streams[0].Briefs = nil }, // only ByID holds it
	}
	for name, c := range map[string]struct {
		says []fact.Actor
		down string
		code string // "": the change is clean
	}{
		"approved":                       {says: []fact.Actor{reviewer}},
		"not approved":                   {code: "needs-second"},
		"approved by who wrote it":       {says: []fact.Actor{builder}, code: "own-approval"},
		"the comments cannot be read":    {says: []fact.Actor{reviewer}, down: "comments", code: "forge-unread"},
		"who made it is not known":       {says: []fact.Actor{reviewer}, down: "commit", code: "runner-unread"},
		"approved, and a person says no": {says: []fact.Actor{reviewer, ada}, code: "approval-refused"},
	} {
		for where, put := range away {
			w := newWorld()
			b, still := w.brief("1", nil), w.brief("2", nil)
			merge, other := w.deliver(b, builder), w.deliver(still, builder)
			w = w.branch()
			b = w.ByID["x/1"]
			for _, side := range []*tree.Tree{w.Tree, w.Base} {
				for _, b := range side.ByID {
					b.Archived = true
				}
			}
			old := b.Checks[0].Hash()
			b.Checks[0].Run = "go test ./app"
			w.push(builder, b.Path)
			w.add(b, fact.Event{Kind: fact.KCheckChange, By: builder, Change: &fact.CheckChange{Check: "1", Old: old, New: b.Checks[0].Hash(), Why: "it moved"}}, builder)
			put(w.Tree)
			put(w.Base)
			r := newRecorded()
			r.merged(merge, "")
			r.merged(other, "")
			for i, by := range c.says {
				r.add(strconv.Itoa(merge.PR), 70+i, by, w, map[bool]string{true: "hold x/1", false: "approve x/1 check-change " + ChecksDigest(b.Checks)}[by == ada])
			}
			r.down = c.down
			t.Run(name+", in "+where, func(t *testing.T) {
				w.ask(r)
				if c.code == "" {
					clean(t, w)
				} else {
					stopped(t, w, c.code)
				}
				if n := forge.NeedOf(w.Tree, New(w.Tree).Hinges); slices.Contains(n.Merges, other.PR) || !slices.Contains(n.Merges, merge.PR) {
					t.Errorf("asks about the pull requests %v, want %d and not %d", n.Merges, merge.PR, other.PR)
				}
			})
		}
	}
}

// A design record without a link of its own rests on what was said to any brief that cites it. A command that
// names one of these briefs reads that too, wherever the other one is, and judges as if it had read everything.
func TestTheRulingOnAnotherBriefIsRead(t *testing.T) {
	before, after := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for where, archived := range map[string][]fact.ID{"on the board": nil, "in the archive": {"x/1", "x/2"}, "the other in the archive": {"x/2"}} {
		for _, by := range []string{"human:<name>", "human:gone", "human:ada", ""} {
			for says, yes := range map[string][2]bool{ // whether that approves the record, before and after the cutover
				"approve DR-a": {true, true}, "approve x/2 design": {true, false}, "x/2: yes\nRuling-Subject: x/2@1 card=none": {true, true}, "decline DR-a": {}, "good": {},
			} {
				for i, when := range []time.Time{before, after} {
					w, r := newWorld(), newRecorded()
					for n, said := range map[int]string{1: comment(71, ada, after, "approve x/1"), 2: comment(72, ada, when, says)} { // the first says nothing of a design
						k := strconv.Itoa(n)
						b := w.brief(k, guardedBrief)
						b.Design, b.Authored, b.DecisionIssue, b.Ruling = "DR-a", t0, n, "https://github.com/"+repo+"/issues/"+k+"#issuecomment-7"+k
						r.issue(n, "<!-- decision-gate: x/"+k+" -->", said)
					}
					w.Reg.Decisions = []tree.Record{{ID: "DR-a", Fields: map[string]any{"decided-by": by}}}
					past := &tree.Stream{Name: "x"}
					for _, id := range archived {
						b := w.ByID[id]
						b.Archived, past.Briefs = true, append(past.Briefs, b)
					}
					w.Streams[0].Briefs = slices.DeleteFunc(w.Streams[0].Briefs, func(b *tree.Brief) bool { return b.Archived })
					w.Archived = []*tree.Stream{past}
					judge := func(named ...*tree.Brief) Verdict {
						need := forge.NeedOf(w.Tree, func(b *tree.Brief) bool { return slices.Contains(named, b) }, named...)
						need.Run = r.run
						w.Forge = forge.Load(context.Background(), need)
						return New(w.Tree).Ruled("x/1")
					}
					got, all := judge(w.ByID["x/1"]), judge(w.ByID["x/1"], w.ByID["x/2"])
					if !reflect.DeepEqual(got, all) {
						t.Errorf("%s, decided by %q, %q in %s: %v; with everything read %v", where, by, says, when.Month(), got, all)
					}
					if by == "human:<name>" && (got.Result == fact.Pass) != yes[i] {
						t.Errorf("%s, %q in %s: %v", where, says, when.Month(), got)
					}
				}
			}
		}
	}
}

// So does a change that brings such a record in, or changes it, and touches none of the briefs.
func TestAChangedRecordIsJudgedByTheRulingOnABrief(t *testing.T) {
	for name, says := range map[string]string{"approved": "approve DR-a", "not approved": "good"} {
		w, r := newWorld(), newRecorded()
		b := w.brief("1", guardedBrief)
		b.Design, b.Authored, b.DecisionIssue, b.Ruling = "DR-a", t0, 7, "https://github.com/"+repo+"/issues/7#issuecomment-70"
		w = w.branch()
		w.Reg.Decisions = []tree.Record{{ID: "DR-a", Path: "docs/streams/decisions/DR-a.md", Fields: map[string]any{"decided-by": "human:ada"}}}
		r.issue(7, "<!-- decision-gate: x/1 -->", comment(70, ada, w.at(1), says))
		w.ask(r)
		if says == "good" {
			stopped(t, w, "needs-design")
		} else {
			clean(t, w)
		}
		if t.Failed() {
			t.Fatal(name)
		}
	}
}
