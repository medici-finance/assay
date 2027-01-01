package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/medici-finance/assay/statusgen/fact"
	"github.com/medici-finance/assay/statusgen/needs"
)

// The code under test can write the pod's file as it likes. Whatever no honest run writes is refused
// as a whole, and what names the run comes from the order.
func TestAccept(t *testing.T) {
	zero, out := 0, "sha256:"+someImage[len(someImage)-64:]
	box := Sealed{someImage}.Name()
	check := func(id, class string) Ordered {
		c := fact.Check{ID: id, Class: class, Run: "true", Expect: []fact.Expect{{Kind: "exit", Value: "0"}}}
		return Ordered{Check: c, Hash: "as the host has it " + id}
	}
	o := Order{V: 1, ID: "once", At: time.Unix(1e9, 0).UTC(), By: fact.Actor{Login: "vera", UID: 7}, Tier: "strong", Brief: "a/01",
		Commit: "c1", Tree: "t1", Image: someImage, Main: "m1", Name: "app", Checks: []Ordered{check("c1", "ci"), check("c2", "human"), check("c3", "ci")}}
	o.Checks[2].Check.Repos = []string{"lib"}
	order, _ := json.Marshal(o)
	good := func() Answer {
		waits := &fact.Blocker{Kind: BlockHuman, Ref: "a human\nanswers  this"}
		return Answer{V: 1, Order: fingerprint(order), Commit: "c1", Tree: "t1", Image: someImage, Tool: "statusgen v9", Checks: []fact.CheckResult{
			{ID: "c1", Hash: o.Checks[0].Check.Hash(), Result: fact.Pass, Exit: &zero, Output: out, Sandbox: box},
			{ID: "c2", Hash: o.Checks[1].Check.Hash(), Result: fact.Held, Blocker: waits},
			{ID: "c3", Hash: o.Checks[2].Check.Hash(), Result: fact.Held, Blocker: &fact.Blocker{Kind: BlockEnvironment, Ref: "needs lib"}}}}
	}
	body, _ := json.Marshal(good())
	_, e, err := Accept(order, body, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r := e.Run; e.By != o.By || !e.At.Equal(o.At) || !r.Started.Equal(o.At) || e.Commit != "c1" || r.Order != "once" || r.Tier != "strong" || r.Main != "m1" || r.Verdict != fact.Held ||
		r.Checks[0].Hash != o.Checks[0].Hash || r.Blocker == nil || r.Checks[1].Blocker.Ref != "a human answers this" {
		t.Errorf("%+v", e)
	}
	for name, change := range map[string]func(*Answer){
		"another order":            func(a *Answer) { a.Order = out },
		"another commit":           func(a *Answer) { a.Commit = "c2" },
		"another tree":             func(a *Answer) { a.Tree = "t2" },
		"another image":            func(a *Answer) { a.Image = "x" },
		"a tool with a line break": func(a *Answer) { a.Tool = "statusgen\nv9" },
		"a missing check":          func(a *Answer) { a.Checks = a.Checks[:2] },
		"one check twice":          func(a *Answer) { a.Checks[1] = a.Checks[0] },
		"another wording":          func(a *Answer) { a.Checks[0].Hash = o.Checks[0].Hash },
		"a pass of a person's check": func(a *Answer) {
			h := a.Checks[1].Hash
			a.Checks[1] = a.Checks[0]
			a.Checks[1].ID, a.Checks[1].Hash = "c2", h
		},
		"a pass beside a neighbour": func(a *Answer) {
			h := a.Checks[2].Hash
			a.Checks[2] = a.Checks[0]
			a.Checks[2].ID, a.Checks[2].Hash = "c3", h
		},
		"a pass without an exit":     func(a *Answer) { a.Checks[0].Exit = nil },
		"a pass without output":      func(a *Answer) { a.Checks[0].Output = "" },
		"output that is no digest":   func(a *Answer) { a.Checks[0].Output = "all fine" },
		"a pass on the open host":    func(a *Answer) { a.Checks[0].Sandbox = "none" },
		"a pass with a reason":       func(a *Answer) { a.Checks[0].Blocker = a.Checks[1].Blocker },
		"no answer and no reason":    func(a *Answer) { a.Checks[1].Blocker = nil },
		"a reason of no kind":        func(a *Answer) { a.Checks[1].Blocker.Kind = "mood" },
		"a base nobody ordered":      func(a *Answer) { a.Checks[0].Base = fact.Fail },
		"a neighbour it cannot have": func(a *Answer) { a.Checks[0].Repos = []fact.Beside{{Repo: "lib"}} },
		"words for a command":        func(a *Answer) { a.Checks[0].Answer = &fact.Answer{Asked: "x"} },
		"words by the pod":           func(a *Answer) { a.Checks[1].Answer = &fact.Answer{Asked: "x"} },
		"files of another commit":    func(a *Answer) { a.Checks[0].Main = "m1" },
		"a check known by number":    func(a *Answer) { a.Checks[0].ByNumber = true },
	} {
		a := good()
		change(&a)
		b, _ := json.Marshal(a)
		if _, _, err := Accept(order, b, nil); err == nil {
			t.Error("accepted:", name)
		}
	}
	for name, b := range map[string]string{"a name in it": `{"by":"vera",` + string(body[1:]), "a second answer": string(body) + "{}", "nothing": "", "null": "null"} {
		if _, _, err := Accept(order, []byte(b), nil); err == nil {
			t.Error("accepted:", name)
		}
	}
}

// A pod is given a database at most, so what it says of anything else is made up, whatever the class.
func TestAPodAnswersOnlyForWhatItHas(t *testing.T) {
	one, out := 1, "sha256:"+someImage[len(someImage)-64:]
	for _, class := range []string{"ci", "host", "service", "cluster", "model"} {
		for _, thing := range append(needs.Things(), "") {
			c := fact.Check{ID: "c", Class: class, Run: "bash probe.sh", Text: "is it so?"}
			if thing != "" {
				c.Needs = []string{thing}
			}
			why := Order{Image: someImage}.impossible(Ordered{Check: c}, fact.CheckResult{ID: "c", Hash: c.Hash(), Result: fact.Fail, Exit: &one, Output: out, Sandbox: Sealed{someImage}.Name()})
			if can := class != "cluster" && (thing == "" || thing == needs.Database); (why == "") != can {
				t.Errorf("%s that needs %q: %q", class, thing, why)
			}
		}
	}
}

func TestTheOrderNamesWhatWasBefore(t *testing.T) {
	rp := newRepo(t)
	first := rp.commit(map[string]string{"f": "older"})
	rp.commit(map[string]string{"f": "old"})
	head := rp.commit(map[string]string{"f": "new"})
	r := testRunner(t, rp)
	o, err := r.Order(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{one("1", "ci", "true")}, Commit: head, Delivery: head, Base: []string{"1"}, By: verifier}, someImage)
	if err != nil || o.Before != rp.git("rev-parse", head+"^") {
		t.Fatalf("%+v %v", o, err)
	}
	for _, before := range []string{first, ""} {
		o.Before = before
		raw, _ := json.Marshal(o)
		if a, _, err := r.Fill(t.Context(), raw); err == nil {
			t.Errorf("%q was not before the delivery: %+v", before, a)
		}
	}
}

// The pod's clone is only where the commits come from. Without its own look at each object the run
// would take what stands under the right name for the right thing.
func TestAPodReadsOnlyWhatWasOrdered(t *testing.T) {
	for _, what := range []string{"HEAD:f", "HEAD^:f"} { // the work, and what was there before it
		rp := newRepo(t)
		rp.commit(map[string]string{"f": "old", "g": "other"})
		head := rp.commit(map[string]string{"f": "new"})
		r := testRunner(t, rp)
		o, err := r.Order(t.Context(), Request{Brief: "s/01", Checks: []fact.Check{one("1", "ci", "true")}, Commit: head, Delivery: head, Base: []string{"1"}, By: verifier}, someImage)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.Fill(t.Context(), raw); err != nil {
			t.Fatal(err)
		}
		at := func(name string) string {
			id := rp.git("rev-parse", name)
			return filepath.Join(rp.dir, ".git", "objects", id[:2], id[2:])
		}
		if err := errors.Join(os.Remove(at(what)), os.Link(at("HEAD:g"), at(what))); err != nil {
			t.Fatal(err)
		}
		if a, _, err := r.Fill(t.Context(), raw); err == nil {
			t.Errorf("%s was exchanged: %+v", what, a.Checks)
		}
	}
}

// The conversion kept the host class on journal checks. Preserve their hashes
// and start a fresh database for each execution, including the parent.
func TestOrderedHostWithDisposablePostgres(t *testing.T) {
	const dsn = "ASSAY_TEST_POSTGRES_DSN"
	rp := newRepo(t)
	rp.commit(map[string]string{"f": "old"})
	head := rp.commit(map[string]string{"f": "new"})
	db := one("1", "host", "test -n \"$ASSAY_TEST_POSTGRES_DSN\"")
	db.Env = "service:disposable-postgres:" + dsn
	tree := one("7", "host", "env -u ASSAY_TEST_POSTGRES_DSN true")
	tree.Env = ""
	r := testRunner(t, rp)
	starts, stops := 0, 0
	r.Lanes["service"] = Lane{Target: "disposable-postgres", Fresh: func(context.Context) (string, func() error, error) {
		if starts != stops {
			t.Fatal("previous database is still running")
		}
		starts++
		return "fixture", func() error { stops++; return nil }, nil
	}}
	r.Grant = []string{dsn}
	req := Request{Brief: "s/01", Checks: []fact.Check{db, tree}, Commit: head, Delivery: head, Base: []string{"1"}, By: verifier}
	order, err := r.Order(t.Context(), req, someImage)
	if err != nil {
		t.Fatal(err)
	}
	fill := func(o Order) Answer {
		t.Helper()
		raw, err := json.Marshal(o)
		if err != nil {
			t.Fatal(err)
		}
		a, _, err := r.Fill(t.Context(), raw)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	// Outside a network-isolated pod the sealed sandbox refuses to execute.
	// The hook still starts and stops around each attempt.
	a := fill(order)
	box := (Sealed{someImage}).Name()
	if starts != 2 || stops != 2 || a.Checks[0].Hash != db.Hash() || a.Checks[1].Hash != tree.Hash() ||
		a.Checks[0].Sandbox != box || a.Checks[1].Sandbox != box {
		t.Fatalf("starts %d stops %d results %+v", starts, stops, a.Checks)
	}
	// The host reads the answer against its own order, even if the pod
	// reports an execution it could not have started.
	exit := 0
	answered := fact.CheckResult{ID: db.ID, Hash: db.Hash(), Result: fact.Pass, Exit: &exit, Sandbox: box, Output: "sha256:" + someImage[len(someImage)-64:]}
	// A converted host check runs only with the fresh database. Its answer
	// must account for that input, never a value inherited from the host.
	for _, inputs := range [][]string{nil, {dsn + "=inherited"}, {"OTHER=generated"}, {dsn + "=generated", dsn + "=generated"}} {
		answered.Inputs = inputs
		if order.impossible(order.Checks[0], answered) == "" {
			t.Errorf("accepted host database answer with inputs %v", inputs)
		}
	}
	answered.Inputs = []string{dsn + "=generated"}
	if why := order.impossible(order.Checks[0], answered); why != "" {
		t.Fatal(why)
	}
	for _, change := range []func(*Order){
		func(o *Order) { o.Grant = nil },
		func(o *Order) { o.Service = "lab" },
		func(o *Order) { o.Grant = []string{dsn, "OTHER"} },
		func(o *Order) { o.Checks[0].Check.Target = "lab" },
		func(o *Order) { o.Checks[0].Check.Env = "host:disposable-postgres:" + dsn },
		func(o *Order) { o.Checks[0].Check.Env = "service:disposable-postgres:OTHER" },
		func(o *Order) { o.Checks[0].Check.Needs = []string{needs.Cluster} },
	} {
		o := order
		o.Checks = []Ordered{order.Checks[0]}
		change(&o)
		want := o.Checks[0]
		forged := answered
		forged.Hash = want.Check.Hash()
		if o.impossible(want, forged) == "" {
			t.Errorf("accepted an impossible service result for %+v", want.Check)
		}
		res := fill(o).Checks[0]
		if starts != 2 || res.Result == fact.Pass || res.Result == fact.Fail || res.Base == fact.Fail {
			t.Errorf("unexpected execution with target %q grant %v: %+v", o.Service, o.Grant, res)
		}
	}
	r.Lanes["service"] = Lane{Fresh: func(context.Context) (string, func() error, error) {
		return "", nil, errors.New("could not start")
	}}
	if got := fill(order).Checks[0]; got.Result != fact.Unknown || got.Base != fact.Unknown {
		t.Errorf("service unavailable: %+v", got)
	}
	r.Host = append(r.Host, dsn+"=ambient")
	r.Lanes["service"] = Lane{}
	if got := fill(order).Checks[0]; got.Result != fact.Held || got.Base != fact.Unknown {
		t.Errorf("no service hook: %+v", got)
	}
}

// regression: #10162
func TestPodInputOrigins(t *testing.T) {
	const key = "ASSAY_TEST_POSTGRES_DSN"
	c := in(one("1", "service", "true"), "service:pg:"+key)
	o := Order{Service: "pg", Image: someImage, Grant: []string{key}}
	zero := 0
	res := fact.CheckResult{ID: c.ID, Hash: c.Hash(), Result: fact.Pass, Exit: &zero, Output: Outcome{}.Digest(), Sandbox: Sealed{someImage}.Name()}
	for _, v := range []string{"", "=inherited", "=generated", "=generated\nextra", "=dir:<input-root>/path", "=other"} {
		res.Inputs = nil
		if v != "" {
			res.Inputs = []string{key + v}
		}
		ok := v == "=inherited" || v == "=generated"
		if why := o.impossible(Ordered{Check: c}, res); (why == "") != ok || !ok && !strings.Contains(why, "origins") {
			t.Errorf("origin %q: %q", v, why)
		}
	}
	res.Inputs = []string{key + "=inherited"}
	o.Service = "other"
	if o.impossible(Ordered{Check: c}, res) == "" {
		t.Error("accepted an input of another service")
	}
	o.Service = "pg"
	o.Grant = nil
	if o.impossible(Ordered{Check: c}, res) == "" {
		t.Error("accepted a variable that was never granted")
	}
}
