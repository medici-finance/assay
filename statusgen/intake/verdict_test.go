package intake

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/deskcore/verdict"
	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/tree"
)

var (
	head  = strings.Repeat("ab", 20)
	path1 = "docs/streams/a/brief-01-x.md"
)

func newKey(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return k, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func signed(t *testing.T, k *rsa.PrivateKey, role string, m map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	can, err := verdict.CanonicalizeJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(can)
	sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("Verdict\n\n```verdict-payload\n%s\n```\n<!-- deskverdict-signature role=%s sig=%s -->\n", raw, role, base64.StdEncoding.EncodeToString(sig))
}

func row(n int) map[string]any {
	return map[string]any{"brief": path1, "row": n, "class": "ci", "result": "PASS", "evidence": "ran it, exit 0", "session": map[string]any{"transcript_sha256": strings.Repeat("0", 64)}}
}

func message(rows ...any) map[string]any {
	return map[string]any{"schema": "verdict-v1", "repo": "o/n", "ts": ago(2).Format(time.RFC3339), "head": head, "entries": rows}
}

// briefs is a native stream with one brief: check 1 runs without a network, check 2 needs a host.
func briefs(irreversible, run string) files {
	return files{
		rulings:                                  "## R-6 — verdicts\n**Sign-off:** https://github.com/o/n/issues/1#issuecomment-5\n",
		"docs/streams/a/README.md":               "---\nstream: a\nstatus: active\n---\n# a\n\n## Briefs\n\n| # | Brief | Wave | Effort | Status | Verified | Reviewed |\n|---|---|---|---|---|---|---|\n| 01 | [X](./brief-01-x.md) | 0 | S | todo | — | — |\n",
		"docs/streams/a/records/01/import.jsonl": "",
		"docs/streams/issue-flow/README.md":      "---\nstream: issue-flow\nstatus: active\n---\n# issue-flow\n",
		"docs/streams/graph-repos.yaml":          "schema: graph-repos-v1\ncell: c\nrepos:\n  self: {cell: c, repo: o/n}\n",
		path1: "---\nschema: brief-v2\nbrief: c:self:a:01\ntitle: X\nwhy: because\nwave: 0\neffort: S\ngate: model\ndepends: []\nunblocks: []\nissues: []\nauthored: 2026-11-01 by x\nsources:\n  - s\nrisk: {regulatory: no, customer: no, irreversible: " + irreversible + ", sensitive-data: no}\nchecks:\n" +
			"  - {id: \"1\", class: ci, run: \"" + run + "\", expect: [{kind: exit, op: \"==\", value: \"0\"}]}\n" +
			"  - {id: \"2\", class: host, run: \"true\", expect: [{kind: exit, op: \"==\", value: \"0\"}]}\n---\n# x\n",
	}
}

func TestVerdict(t *testing.T) {
	key, pub := newKey(t)
	other, _ := newKey(t)
	tr := board(t, briefs("no", "true"))
	b := tr.ByID["a/01"]
	if b == nil || !b.Stream.Native || len(b.Checks) != 2 {
		t.Fatalf("the fixture reads as %+v", b)
	}
	rerun := func(r fact.Result) []fact.Event {
		return []fact.Event{{V: 1, Kind: fact.KRun, Brief: "a/01", Commit: head, Run: &fact.Run{Checks: []fact.CheckResult{{ID: "1", Hash: b.Checks[0].Hash(), Result: r}}}}}
	}
	type world struct {
		t    *tree.Tree
		i    *tree.Issue
		v    Verdicts
		body map[string]any
		role string
		key  *rsa.PrivateKey
	}
	run := func(change func(*world)) (tree.Plan, Owed) {
		w := world{t: tr, i: issue(9, verifier), body: message(row(1), row(2)), role: "verifier", key: key,
			v: Verdicts{SignOff: &SignOff{By: boss, Body: "R-6 signed"}, Key: pub, Trees: map[string]*tree.Tree{head: tr}, Runs: rerun(fact.Pass)}}
		if change != nil {
			change(&w)
		}
		if w.i.Body == "" {
			w.i.Body = signed(t, w.key, w.role, w.body)
		}
		if w.v.Home == nil {
			w.v.Home = forge(w.i)
		}
		return Transcribe(w.t, w.v)
	}

	p, owed := run(nil)
	if len(p.Events) != 1 || p.Exit != OK || len(owed.Runs)+len(owed.Trees)+len(owed.Issues) != 0 {
		t.Fatalf("exit %d, owed %+v\n%q", p.Exit, owed, p.Lines)
	}
	e := p.Events[0]
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	st := fact.Reduce(b.Checks, p.Events)
	if e.Kind != fact.KRun || e.By != verifier || e.Commit != head || !e.At.Equal(ago(2)) || st.Result["1"].Result != fact.Pass || st.Result["2"].Result != fact.Pass || len(p.Files) != 0 {
		t.Errorf("recorded %+v", e)
	}

	fs := briefs("no", "true")
	raw, _ := json.Marshal(e)
	fs[recordPath(e)] = string(raw)
	after := board(t, fs)
	if err := Recorded(after, p); err != nil {
		t.Error(err)
	}
	if Recorded(tr, p) == nil {
		t.Error("a record that never landed was confirmed")
	}
	if p, _ := run(func(w *world) { w.t = after }); len(p.Events) != 0 || !strings.Contains(strings.Join(p.Lines, "\n"), "CONSUME o/n#9") {
		t.Errorf("a verdict on record was written again: %q", p.Lines)
	}
	if p, _ := run(func(w *world) { w.v.Key = []byte(base64.StdEncoding.EncodeToString(pub)) }); len(p.Events) != 1 {
		t.Errorf("a base64 key: %q", p.Lines)
	}

	field := func(k string, v any) func(*world) {
		return func(w *world) { r := row(2); r[k] = v; w.body = message(row(1), r) }
	}
	top := func(k string, v any) func(*world) { return func(w *world) { w.body[k] = v } }
	changed := board(t, briefs("no", "false"))
	for name, c := range map[string]struct {
		change func(*world)
		clause string
	}{
		"another author":           {func(w *world) { w.i.Author = worker }, "clause-1"},
		"the login, another id":    {func(w *world) { w.i.Author.UID = 50 }, "clause-1"},
		"the login, no id":         {func(w *world) { w.i.Author.UID = 0 }, "clause-1"},
		"a person with that login": {func(w *world) { w.i.Author.Kind = "human" }, "clause-1"},
		"signed with another key":  {func(w *world) { w.key = other }, "clause-2 (signature)"},
		"signed in another role":   {func(w *world) { w.role = "issue-loop" }, "clause-2 (signature)"},
		"no key here":              {func(w *world) { w.v.KeyMissing = "not set" }, "clause-2 (signature)"},
		"a broken key":             {func(w *world) { w.v.Key = []byte("???") }, "clause-2 (signature)"},
		"text changed after signing": {func(w *world) {
			w.i.Body = strings.Replace(signed(t, key, "verifier", w.body), `"row":2`, `"row":1`, 1)
		}, "clause-2 (signature)"},
		"no signature":                 {func(w *world) { w.i.Body = "```verdict-payload\n{}\n```\n" }, "clause-2 (signature)"},
		"an edited body":               {func(w *world) { w.i.BodyEdited = ago(1) }, "clause-2 (timeline)"},
		"edits not known":              {func(w *world) { w.i.History = false }, "clause-2 (timeline)"},
		"another schema":               {top("schema", "verdict-v2"), "clause-2 (schema)"},
		"another repository":           {top("repo", "o/other"), "clause-2 (repo)"},
		"a time to come":               {top("ts", now.Add(time.Hour).Format(time.RFC3339)), "clause-2 (payload)"},
		"no time":                      {top("ts", "today"), "clause-2 (payload)"},
		"a short commit":               {top("head", "abcdef1"), "clause-2 (payload)"},
		"an option as commit":          {top("head", "--"+head[2:]), "clause-2 (payload)"},
		"no entries":                   {top("entries", []any{}), "clause-2 (payload)"},
		"a brief that is not there":    {field("brief", "docs/streams/a/brief-09-x.md"), "clause-4"},
		"a path out of the tree":       {field("brief", "docs/streams/a/../a/brief-01-x.md"), "clause-4"},
		"no evidence":                  {field("evidence", " \n"), "clause-4"},
		"too much evidence":            {field("evidence", strings.Repeat("x", 2049)), "clause-4"},
		"evidence with a heading":      {field("evidence", "ok\n  ## Review"), "clause-4"},
		"evidence that names a person": {field("evidence", "ok, Human: boss"), "clause-5 (human-stamp)"},
		"a row that is not there":      {field("row", 3), "clause-6 (row)"},
		"one row twice":                {field("row", 1), "clause-6 (row)"},
		"one failure":                  {field("result", "FAIL"), "clause-8"},
		"one row held":                 {field("result", "could-not-check"), "clause-8"},
		"no output of a ci check":      {func(w *world) { r := row(1); delete(r, "session"); w.body = message(r) }, "clause-6 (check:ci)"},
		"it cannot be undone":          {func(w *world) { w.t = board(t, briefs("yes", "true")) }, "clause-5 (irreversible)"},
		"risk not answered":            {func(w *world) { w.t = board(t, briefs("maybe", "true")) }, "clause-5 (irreversible)"},
		"the check changed since":      {func(w *world) { w.t = changed }, "clause-6 (row)"},
		"the check changed after head": {func(w *world) { w.v.Trees[head] = changed }, "clause-6 (row)"},
		"the commit is not there":      {func(w *world) { w.v.Trees[head] = nil }, "clause-6 (row)"},
		"it fails when run again":      {func(w *world) { w.v.Runs = rerun(fact.Fail) }, "clause-6 (check:ci)"},
		"it cannot be run again":       {func(w *world) { w.v.Runs = rerun(fact.Unknown) }, "clause-6 (check:ci)"},
	} {
		p, _ := run(c.change)
		if len(p.Events) != 0 || !slices.ContainsFunc(p.Lines, func(l string) bool { return strings.HasPrefix(l, "transcribe-verdict: REFUSE o/n#9 — "+c.clause) }) {
			t.Errorf("%s: %d records, want a refusal by %s\n%q", name, len(p.Events), c.clause, p.Lines)
		}
	}

	if p, owed := run(func(w *world) { w.v.Trees = nil }); len(p.Events) != 0 || !slices.Equal(owed.Trees, []string{head}) {
		t.Errorf("the tree at the commit: %+v", owed)
	}
	if p, owed := run(func(w *world) { w.v.Runs[0].Run.Checks[0].Hash = "0" }); len(p.Events) != 0 || len(owed.Runs) != 1 {
		t.Errorf("the answer of another check was taken: %+v", owed)
	}
	if p, owed := run(func(w *world) { w.v.Runs = nil }); len(p.Events) != 0 || len(owed.Runs) != 1 || !slices.Equal(owed.Runs[0].Checks, []string{"1"}) {
		t.Errorf("the ci check must be run again, and not the other: %+v", owed)
	}
	if p, owed := run(func(w *world) {
		w.i.History = false
		w.i.Body = " "
		w.v.Home = forge(&tree.Issue{Number: 9, Author: verifier})
	}); len(p.Events) != 0 || !slices.Equal(owed.Issues["o/n"], []int{9}) {
		t.Errorf("an issue to read: %+v", owed)
	}

	failure := issue(10, worker)
	failure.Title, failure.Created = "ci-failure: main", ago(1)
	unread := forge()
	unread.Missing["issues"] = "no answer"
	for name, c := range map[string]struct {
		change func(*world)
		exit   int
		line   string
	}{
		"main is red":          {func(w *world) { w.i.Body = signed(t, key, "verifier", w.body); w.v.Home = forge(w.i, failure) }, OK, "HELD"},
		"main is not known":    {func(w *world) { w.v.Home = unread }, OK, "HELD"},
		"not signed off":       {func(w *world) { w.v.SignOff.Body = "R-7 signed" }, OK, "INERT"},
		"signed off by a copy": {func(w *world) { w.v.SignOff.By.UID = 9 }, OK, "INERT"},
		"the shared checkout":  {func(w *world) { w.v.Shared = true }, Refused, ""},
		"no verifier is named": {func(w *world) { w.t = noVerifier(tr) }, Refused, ""},
		"nobody is configured": {func(w *world) { c := *tr; c.Config = nil; w.t = &c }, Refused, ""},
		"a flood of verdicts": {func(w *world) {
			var is []*tree.Issue
			for n := range verdictFlood + 1 {
				i := issue(n+20, verifier)
				i.Body = signed(t, key, "verifier", w.body)
				is = append(is, i)
			}
			w.v.Home = forge(is...)
		}, Flood, "FLOOD"},
	} {
		if p, _ := run(c.change); p.Exit != c.exit || len(p.Events) != 0 || !strings.Contains(strings.Join(p.Lines, "\n"), c.line) {
			t.Errorf("%s: exit %d, %d records, %q", name, p.Exit, len(p.Events), p.Lines)
		}
	}
}

func noVerifier(t *tree.Tree) *tree.Tree {
	c, cfg := *t, *t.Config
	cfg.Bots = nil
	c.Config = &cfg
	return &c
}
