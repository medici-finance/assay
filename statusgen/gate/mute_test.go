package gate

import (
	"fmt"
	"strings"
	"testing"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

// TestAForgeThatSignsNothing: where the forge never says who made a commit, as on GitLab, a typed
// address only names who is meant. The runner's own comment proves it, on the pull request that
// delivered the work, since most briefs have no issue of their own.
func TestAForgeThatSignsNothing(t *testing.T) {
	const line = "approve x/1 run %s"
	for name, c := range map[string]struct {
		by   fact.Actor // who comments
		body string
		do   func(w *world, r *recorded, pr string)
		code string
	}{
		"the runner says so":            {verifier, line, nil, ""},
		"a mapped person says so":       {ada, line, nil, ""},
		"nobody says so":                {verifier, "looks good", nil, "runner-unconfirmed"},
		"another account says so":       {builder, line, nil, "runner-unconfirmed"},
		"a stranger says so":            {mallory, line, nil, "runner-unconfirmed"},
		"of another record":             {verifier, "approve x/1 run " + strings.Repeat("0", 40), nil, "runner-unconfirmed"},
		"of another brief":              {verifier, "approve x/2 run %s", nil, "runner-unconfirmed"},
		"a person takes it back":        {verifier, line, func(w *world, r *recorded, pr string) { r.add(pr, 71, ada, w, "reject x/1 run") }, "approval-refused"},
		"the comments were not read":    {verifier, line, func(_ *world, r *recorded, pr string) { delete(r.items["comments--change"], pr) }, "forge-unread"},
		"the runner opened the change":  {verifier, line, func(_ *world, r *recorded, _ string) { r.opener = verifier }, "own-work"},
		"the merge wrote no commit":     {verifier, line, func(w *world, r *recorded, pr string) { r.forward(w, pr) }, ""},
		"nobody knows who opened it":    {verifier, line, func(_ *world, r *recorded, _ string) { r.opener = fact.Actor{Login: "gone-login", Kind: "human"} }, "actor-unknown"},
		"the list of changes is unread": {verifier, line, func(_ *world, r *recorded, _ string) { r.down = "commit" }, "actor-unknown"},
		"the parts were not read":       {verifier, line, func(_ *world, r *recorded, _ string) { r.down = "change-commits" }, "actor-unknown"},
	} {
		w, r := newWorld(), newRecorded()
		r.mute, r.opener = true, builder
		b := w.brief("1", nil)
		m := w.deliver(b, builder)
		w.pass(b)
		list := r.merged(m, "Brief: x/1")
		r.lists["changes"] = `"incomplete":true,"changes":[` + list + `]`
		pr, body := fmt.Sprint(m.PR), c.body
		if strings.Contains(body, "%s") {
			body = fmt.Sprintf(body, recordDigest(&b.Events[len(b.Events)-1]))
		}
		r.add(pr, 70, c.by, w, body)
		if c.do != nil {
			c.do(w, &r, pr)
		}
		w.ask(r)
		if t.Run(name, func(t *testing.T) {
			if c.code == "" {
				allowed(t, w, b.ID, fact.Verified)
			} else {
				refused(t, w, b.ID, fact.Verified, c.code)
			}
		}); c.code == "runner-unconfirmed" && !strings.Contains(Decide(w.Tree, b.ID, fact.Verified).Reasons[0].Detail, "approve x/1 run ") {
			t.Errorf("%s: the refusal does not name the way out", name)
		}
	}
}

// forward makes the pull request one whose commit landed as it was: the forge ties it to the merge
// only when it is asked about the commit, and nothing in the history or the record gives its number.
func (r *recorded) forward(w *world, pr string) {
	b := w.ByID["x/1"]
	c := w.Git.Delivered[b.ID][0]
	r.held = map[string]string{c.Hash: pr}
	c.PR, b.Events[0].Delivery.PR = 0, 0
	r.lists["changes"] = `"incomplete":true,"changes":[]`
	r.items["change--change"][pr] = strings.Replace(r.items["change--change"][pr], `"mergeCommitSha":"`+c.Hash+`"`, `"mergeCommitSha":""`, 1)
}

// A foreign address typed into the record's commit makes nobody its runner.
func TestATypedAddressRunsNothing(t *testing.T) {
	for name, c := range map[string]struct {
		typed fact.Actor // the address in the commit of the record
		says  fact.Actor
		code  string
	}{
		"typed by the worker, who says so himself": {verifier, builder, "runner-unconfirmed"},
		"the commit names another account":         {builder, verifier, "actor-forged"},
		"the commit names nobody":                  {fact.Actor{Login: "x@example.org"}, verifier, "actor-unnamed"},
	} {
		w := newWorld()
		b := w.brief("1", nil)
		w.deliver(b, builder)
		w.add(b, w.result(b, fact.Pass, w.Git.Head), c.typed)
		*w.Forge.Commits[w.Git.Head] = tree.Signed{SHA: w.Git.Head, Mute: true, Author: c.typed, Changes: tree.Read(tree.Change{Number: 8, Opener: builder})}
		w.say(b, c.says, "approve x/1 run "+recordDigest(&b.Events[len(b.Events)-1]))
		t.Run(name, func(t *testing.T) { refused(t, w, b.ID, fact.Verified, c.code) })
	}
}
